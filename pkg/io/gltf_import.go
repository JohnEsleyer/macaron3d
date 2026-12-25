package io

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// ImportGLB loads meshes, node transforms, and PBR base materials from a binary glTF 2.0 (.glb) file.
func ImportGLB(path string) ([]mesh.Object, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 20 {
		return nil, fmt.Errorf("%s: file too small for GLB", path)
	}
	if binary.LittleEndian.Uint32(raw[0:4]) != 0x46546C67 {
		return nil, fmt.Errorf("%s: invalid GLB magic", path)
	}

	var jsonChunk, binChunk []byte
	off := 12
	for off+8 <= len(raw) {
		chunkLen := int(binary.LittleEndian.Uint32(raw[off : off+4]))
		chunkType := binary.LittleEndian.Uint32(raw[off+4 : off+8])
		off += 8
		if off+chunkLen > len(raw) {
			break
		}
		payload := raw[off : off+chunkLen]
		switch chunkType {
		case 0x4E4F534A: // JSON
			jsonChunk = payload
		case 0x004E4942: // BIN
			binChunk = payload
		}
		off += chunkLen
	}
	if len(jsonChunk) == 0 {
		return nil, fmt.Errorf("%s: missing GLB JSON chunk", path)
	}

	var doc gltfDoc
	if err := json.Unmarshal(jsonChunk, &doc); err != nil {
		return nil, fmt.Errorf("%s: parse GLB JSON: %w", path, err)
	}

	readAccessorFloats := func(accIdx int) ([]float32, int) {
		if accIdx < 0 || accIdx >= len(doc.Accessors) {
			return nil, 0
		}
		acc := doc.Accessors[accIdx]
		if acc.BufferView < 0 || acc.BufferView >= len(doc.BufferViews) {
			return nil, 0
		}
		bv := doc.BufferViews[acc.BufferView]
		comps := 1
		switch acc.Type {
		case "VEC2":
			comps = 2
		case "VEC3":
			comps = 3
		case "VEC4":
			comps = 4
		}
		out := make([]float32, acc.Count*comps)
		start := bv.ByteOffset + acc.ByteOffset
		for i := 0; i < acc.Count*comps; i++ {
			pos := start + i*4
			if pos+4 > len(binChunk) {
				break
			}
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(binChunk[pos : pos+4]))
		}
		return out, comps
	}

	readAccessorIndices := func(accIdx int) []int {
		if accIdx < 0 || accIdx >= len(doc.Accessors) {
			return nil
		}
		acc := doc.Accessors[accIdx]
		if acc.BufferView < 0 || acc.BufferView >= len(doc.BufferViews) {
			return nil
		}
		bv := doc.BufferViews[acc.BufferView]
		start := bv.ByteOffset + acc.ByteOffset
		out := make([]int, acc.Count)
		switch acc.ComponentType {
		case compUShort:
			for i := 0; i < acc.Count; i++ {
				pos := start + i*2
				if pos+2 <= len(binChunk) {
					out[i] = int(binary.LittleEndian.Uint16(binChunk[pos : pos+2]))
				}
			}
		case compUInt:
			for i := 0; i < acc.Count; i++ {
				pos := start + i*4
				if pos+4 <= len(binChunk) {
					out[i] = int(binary.LittleEndian.Uint32(binChunk[pos : pos+4]))
				}
			}
		default:
			for i := 0; i < acc.Count; i++ {
				pos := start + i
				if pos < len(binChunk) {
					out[i] = int(binChunk[pos])
				}
			}
		}
		return out
	}

	// Build parent map from node.Children so hierarchy survives import.
	parentNode := make(map[int]int)
	for ni, n := range doc.Nodes {
		for _, child := range n.Children {
			parentNode[child] = ni
		}
	}

	var objects []mesh.Object
	nodeToObjID := make(map[int]int)
	nextID := 1

	for ni, n := range doc.Nodes {
		if n.Mesh == nil {
			continue
		}
		mi := *n.Mesh
		if mi < 0 || mi >= len(doc.Meshes) {
			continue
		}
		gm := doc.Meshes[mi]
		for pi, prim := range gm.Primitives {
			posData, _ := readAccessorFloats(prim.Attributes["POSITION"])
			if len(posData) < 3 {
				continue
			}
			normData, _ := readAccessorFloats(prim.Attributes["NORMAL"])
			uvData, _ := readAccessorFloats(prim.Attributes["TEXCOORD_0"])

			var md mesh.Data
			vertCount := len(posData) / 3
			md.Vertices = make([]mesh.Vertex, vertCount)
			for i := 0; i < vertCount; i++ {
				v := mesh.Vertex{
					Position: rl.Vector3{X: posData[i*3], Y: posData[i*3+1], Z: posData[i*3+2]},
				}
				if i*3+2 < len(normData) {
					v.Normal = rl.Vector3{X: normData[i*3], Y: normData[i*3+1], Z: normData[i*3+2]}
				}
				if i*2+1 < len(uvData) {
					v.UV = rl.Vector2{X: uvData[i*2], Y: uvData[i*2+1]}
				}
				md.Vertices[i] = v
			}

			inds := readAccessorIndices(prim.Indices)
			if len(inds) == 0 {
				for i := 0; i < vertCount; i++ {
					inds = append(inds, i)
				}
			}
			for i := 0; i+2 < len(inds); i += 3 {
				i0, i1, i2 := inds[i], inds[i+1], inds[i+2]
				md.Faces = append(md.Faces, mesh.Face{
					Indices: []int{i0, i1, i2},
					UVs:     []rl.Vector2{md.Vertices[i0].UV, md.Vertices[i1].UV, md.Vertices[i2].UV},
				})
			}
			md.RebuildEdges()
			if len(normData) == 0 {
				md.RecalculateNormals()
			} else {
				for fi := range md.Faces {
					f := &md.Faces[fi]
					p0 := md.Vertices[f.Indices[0]].Position
					p1 := md.Vertices[f.Indices[1]].Position
					p2 := md.Vertices[f.Indices[2]].Position
					c := rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0))
					if rl.Vector3Length(c) > 1e-6 {
						f.Normal = rl.Vector3Normalize(c)
					}
				}
			}

			mat := mesh.Material{
				Color:     [4]float32{0.85, 0.85, 0.88, 1.0},
				Roughness: 0.5,
				Metallic:  0.0,
				Opacity:   1.0,
			}
			if prim.Material != nil && *prim.Material >= 0 && *prim.Material < len(doc.Materials) {
				gmat := doc.Materials[*prim.Material]
				mat.Color = gmat.PBRMetallicRoughness.BaseColorFactor
				mat.Roughness = gmat.PBRMetallicRoughness.RoughnessFactor
				mat.Metallic = gmat.PBRMetallicRoughness.MetallicFactor
				mat.DoubleSided = gmat.DoubleSided
				if mat.Color[3] > 0 {
					mat.Opacity = mat.Color[3]
				}
			}

			pos := rl.Vector3{}
			if n.Translation != nil {
				pos = rl.Vector3{X: n.Translation[0], Y: n.Translation[1], Z: n.Translation[2]}
			}
			rot := rl.Vector3{}
			if n.Rotation != nil {
				rot = quatToEulerXYZDeg(n.Rotation[0], n.Rotation[1], n.Rotation[2], n.Rotation[3])
			}
			scale := rl.Vector3{X: 1, Y: 1, Z: 1}
			if n.Scale != nil {
				scale = rl.Vector3{X: n.Scale[0], Y: n.Scale[1], Z: n.Scale[2]}
			}

			name := n.Name
			if name == "" {
				name = gm.Name
			}
			if name == "" {
				name = filepath.Base(path)
			}
			if pi > 0 {
				name = fmt.Sprintf("%s_%d", name, pi)
			}

			id := nextID
			nextID++
			if pi == 0 {
				nodeToObjID[ni] = id
			}
			objects = append(objects, mesh.Object{
				ID:         id,
				Name:       name,
				Position:   pos,
				Rotation:   rot,
				Scale:      scale,
				Visible:    true,
				Selectable: true,
				Mesh:       md,
				Material:   mat,
				IsDirty:    true,
			})
		}
	}

	for ni, objID := range nodeToObjID {
		if pNode, ok := parentNode[ni]; ok {
			if pObjID, ok2 := nodeToObjID[pNode]; ok2 {
				for i := range objects {
					if objects[i].ID == objID {
						objects[i].ParentID = pObjID
						break
					}
				}
			}
		}
	}
	return objects, nil
}

func quatToEulerXYZDeg(x, y, z, w float32) rl.Vector3 {
	sinr := 2 * (float64(w)*float64(x) + float64(y)*float64(z))
	cosr := 1 - 2*(float64(x)*float64(x)+float64(y)*float64(y))
	rx := math.Atan2(sinr, cosr)

	sinp := 2 * (float64(w)*float64(y) - float64(z)*float64(x))
	var ry float64
	if math.Abs(sinp) >= 1 {
		ry = math.Copysign(math.Pi/2, sinp)
	} else {
		ry = math.Asin(sinp)
	}

	siny := 2 * (float64(w)*float64(z) + float64(x)*float64(y))
	cosy := 1 - 2*(float64(y)*float64(y)+float64(z)*float64(z))
	rz := math.Atan2(siny, cosy)

	const rad2deg = 180.0 / math.Pi
	return rl.Vector3{X: float32(rx * rad2deg), Y: float32(ry * rad2deg), Z: float32(rz * rad2deg)}
}

const compUByte = 5121

// GLBTexture holds raw encoded image bytes (PNG/JPEG) extracted from a GLB binary chunk.
type GLBTexture struct {
	Data []byte
	Mime string
}

// GLBScene holds meshes, skeletons, animation clips, and embedded base-color textures loaded from a .glb file.
type GLBScene struct {
	Objects  []mesh.Object
	Rigs     []mesh.Skeleton
	Anims    []mesh.AnimationClip
	Textures map[int]GLBTexture // keyed by Object.ID
}

func ImportGLBScene(path string) (*GLBScene, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 20 || binary.LittleEndian.Uint32(raw[0:4]) != 0x46546C67 {
		return nil, fmt.Errorf("%s: invalid GLB header", path)
	}

	var jsonChunk, binChunk []byte
	off := 12
	for off+8 <= len(raw) {
		chunkLen := int(binary.LittleEndian.Uint32(raw[off : off+4]))
		chunkType := binary.LittleEndian.Uint32(raw[off+4 : off+8])
		off += 8
		if off+chunkLen > len(raw) {
			break
		}
		switch chunkType {
		case 0x4E4F534A:
			jsonChunk = raw[off : off+chunkLen]
		case 0x004E4942:
			binChunk = raw[off : off+chunkLen]
		}
		off += chunkLen
	}
	if len(jsonChunk) == 0 {
		return nil, fmt.Errorf("%s: missing GLB JSON chunk", path)
	}

	var doc gltfDoc
	if err := json.Unmarshal(jsonChunk, &doc); err != nil {
		return nil, fmt.Errorf("%s: parse GLB JSON: %w", path, err)
	}

	readFloats := func(accIdx int) ([]float32, int) {
		if accIdx < 0 || accIdx >= len(doc.Accessors) {
			return nil, 0
		}
		acc := doc.Accessors[accIdx]
		if acc.BufferView < 0 || acc.BufferView >= len(doc.BufferViews) {
			return nil, 0
		}
		bv := doc.BufferViews[acc.BufferView]
		comps := 1
		switch acc.Type {
		case "VEC2":
			comps = 2
		case "VEC3":
			comps = 3
		case "VEC4":
			comps = 4
		case "MAT4":
			comps = 16
		}
		out := make([]float32, acc.Count*comps)
		start := bv.ByteOffset + acc.ByteOffset
		for i := 0; i < acc.Count*comps; i++ {
			pos := start + i*4
			if pos+4 > len(binChunk) {
				break
			}
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(binChunk[pos : pos+4]))
		}
		return out, comps
	}

	readJoints := func(accIdx int) [][4]uint16 {
		if accIdx < 0 || accIdx >= len(doc.Accessors) {
			return nil
		}
		acc := doc.Accessors[accIdx]
		if acc.BufferView < 0 || acc.BufferView >= len(doc.BufferViews) {
			return nil
		}
		bv := doc.BufferViews[acc.BufferView]
		start := bv.ByteOffset + acc.ByteOffset
		out := make([][4]uint16, acc.Count)
		if acc.ComponentType == compUByte {
			for i := 0; i < acc.Count; i++ {
				p := start + i*4
				if p+4 <= len(binChunk) {
					out[i] = [4]uint16{uint16(binChunk[p]), uint16(binChunk[p+1]), uint16(binChunk[p+2]), uint16(binChunk[p+3])}
				}
			}
			return out
		}
		for i := 0; i < acc.Count; i++ {
			p := start + i*8
			if p+8 <= len(binChunk) {
				out[i] = [4]uint16{
					binary.LittleEndian.Uint16(binChunk[p : p+2]),
					binary.LittleEndian.Uint16(binChunk[p+2 : p+4]),
					binary.LittleEndian.Uint16(binChunk[p+4 : p+6]),
					binary.LittleEndian.Uint16(binChunk[p+6 : p+8]),
				}
			}
		}
		return out
	}

	readIndices := func(accIdx int) []int {
		if accIdx < 0 || accIdx >= len(doc.Accessors) {
			return nil
		}
		acc := doc.Accessors[accIdx]
		if acc.BufferView < 0 || acc.BufferView >= len(doc.BufferViews) {
			return nil
		}
		bv := doc.BufferViews[acc.BufferView]
		start := bv.ByteOffset + acc.ByteOffset
		out := make([]int, acc.Count)
		switch acc.ComponentType {
		case compUShort:
			for i := 0; i < acc.Count; i++ {
				p := start + i*2
				if p+2 <= len(binChunk) {
					out[i] = int(binary.LittleEndian.Uint16(binChunk[p : p+2]))
				}
			}
		case compUInt:
			for i := 0; i < acc.Count; i++ {
				p := start + i*4
				if p+4 <= len(binChunk) {
					out[i] = int(binary.LittleEndian.Uint32(binChunk[p : p+4]))
				}
			}
		default:
			for i := 0; i < acc.Count; i++ {
				p := start + i
				if p < len(binChunk) {
					out[i] = int(binChunk[p])
				}
			}
		}
		return out
	}

	parentNode := make(map[int]int)
	for ni, n := range doc.Nodes {
		for _, ch := range n.Children {
			parentNode[ch] = ni
		}
	}

	nodeLocal := func(n gltfNode) (rl.Vector3, rl.Quaternion, rl.Vector3) {
		pos := rl.Vector3{}
		if n.Translation != nil {
			pos = rl.Vector3{X: n.Translation[0], Y: n.Translation[1], Z: n.Translation[2]}
		}
		rot := rl.QuaternionIdentity()
		if n.Rotation != nil {
			rot = rl.QuaternionNormalize(rl.Quaternion{X: n.Rotation[0], Y: n.Rotation[1], Z: n.Rotation[2], W: n.Rotation[3]})
		}
		sc := rl.Vector3{X: 1, Y: 1, Z: 1}
		if n.Scale != nil {
			sc = rl.Vector3{X: n.Scale[0], Y: n.Scale[1], Z: n.Scale[2]}
		}
		return pos, rot, sc
	}

	nodeWorld := make([]rl.Matrix, len(doc.Nodes))
	nodeDone := make([]bool, len(doc.Nodes))
	var evalNodeWorld func(ni int) rl.Matrix
	evalNodeWorld = func(ni int) rl.Matrix {
		if nodeDone[ni] {
			return nodeWorld[ni]
		}
		p, r, s := nodeLocal(doc.Nodes[ni])
		lm := mesh.MatFromTRS(p, r, s)
		if pn, ok := parentNode[ni]; ok {
			nodeWorld[ni] = rl.MatrixMultiply(lm, evalNodeWorld(pn))
		} else {
			nodeWorld[ni] = lm
		}
		nodeDone[ni] = true
		return nodeWorld[ni]
	}
	for i := range doc.Nodes {
		evalNodeWorld(i)
	}

	out := &GLBScene{Textures: make(map[int]GLBTexture)}
	readBaseColorTex := func(ti *gltfTexInfo) (GLBTexture, bool) {
		if ti == nil || ti.Index < 0 || ti.Index >= len(doc.Textures) {
			return GLBTexture{}, false
		}
		srcIdx := doc.Textures[ti.Index].Source
		if srcIdx < 0 || srcIdx >= len(doc.Images) {
			return GLBTexture{}, false
		}
		img := doc.Images[srcIdx]
		if img.BufferView < 0 || img.BufferView >= len(doc.BufferViews) {
			return GLBTexture{}, false
		}
		bv := doc.BufferViews[img.BufferView]
		if bv.ByteOffset < 0 || bv.ByteLength <= 0 || bv.ByteOffset+bv.ByteLength > len(binChunk) {
			return GLBTexture{}, false
		}
		cp := make([]byte, bv.ByteLength)
		copy(cp, binChunk[bv.ByteOffset:bv.ByteOffset+bv.ByteLength])
		mime := img.MimeType
		if mime == "" {
			mime = "image/png"
		}
		return GLBTexture{Data: cp, Mime: mime}, true
	}

	skinToRigName := make(map[int]string)
	nodeToRigBone := make(map[int]struct{ rigIdx, boneIdx int })

	buildRigFromNodes := func(name string, nodeList []int, ibms []float32) int {
		var skel mesh.Skeleton
		skel.Name = name
		nodeToJoint := make(map[int]int, len(nodeList))
		for ji, ni := range nodeList {
			nodeToJoint[ni] = ji
		}

		for ji, ni := range nodeList {
			n := doc.Nodes[ni]
			lPos, lRot, lScale := nodeLocal(n)
			pIdx := -1
			if pn, ok := parentNode[ni]; ok {
				if pj, ok2 := nodeToJoint[pn]; ok2 {
					pIdx = pj
				}
			}
			rw := nodeWorld[ni]
			ibm := rl.MatrixInvert(rw)
			if len(ibms) >= (ji+1)*16 {
				m := ibms[ji*16 : (ji+1)*16]
				ibm = rl.Matrix{
					M0: m[0], M1: m[4], M2: m[8], M3: m[12],
					M4: m[1], M5: m[5], M6: m[9], M7: m[13],
					M8: m[2], M9: m[6], M10: m[10], M11: m[14],
					M12: m[3], M13: m[7], M14: m[11], M15: m[15],
				}
			}
			bName := n.Name
			if bName == "" {
				bName = fmt.Sprintf("Bone_%d", ji)
			}
			head := rl.Vector3{X: rw.M12, Y: rw.M13, Z: rw.M14}
			skel.Bones = append(skel.Bones, mesh.Bone{
				Name:           bName,
				Parent:         pIdx,
				Head:           head,
				Tail:           rl.Vector3Add(head, rl.Vector3{Y: 0.15}),
				Deform:         true,
				Weight:         1.0,
				Length:         0.15,
				RestWorld:      rw,
				RestLocal:      mesh.MatFromTRS(lPos, lRot, lScale),
				InverseBind:    ibm,
				RestLocalPos:   lPos,
				RestLocalRot:   lRot,
				RestLocalScale: lScale,
			})
		}
		for bi := range skel.Bones {
			for ci, cb := range skel.Bones {
				if cb.Parent == bi {
					d := rl.Vector3Distance(skel.Bones[bi].Head, skel.Bones[ci].Head)
					if d > 1e-4 {
						skel.Bones[bi].Tail = skel.Bones[ci].Head
						skel.Bones[bi].Length = d
						break
					}
				}
			}
		}

		ri := len(out.Rigs)
		out.Rigs = append(out.Rigs, skel)
		for ji, ni := range nodeList {
			nodeToRigBone[ni] = struct{ rigIdx, boneIdx int }{ri, ji}
		}
		return ri
	}

	if len(doc.Skins) > 0 {
		for si, sk := range doc.Skins {
			rName := sk.Name
			if rName == "" {
				rName = fmt.Sprintf("GLBRig_%d", si)
			}
			ibms, _ := readFloats(sk.InverseBindMatrices)
			buildRigFromNodes(rName, sk.Joints, ibms)
			skinToRigName[si] = rName
		}
	} else if len(doc.Animations) > 0 {
		seen := make(map[int]bool)
		var nodes []int
		for _, a := range doc.Animations {
			for _, ch := range a.Channels {
				if ch.Target.Node >= 0 && ch.Target.Node < len(doc.Nodes) && !seen[ch.Target.Node] {
					seen[ch.Target.Node] = true
					nodes = append(nodes, ch.Target.Node)
				}
			}
		}
		sort.Ints(nodes)
		if len(nodes) > 0 {
			buildRigFromNodes(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+"_Rig", nodes, nil)
		}
	}

	nextID := 1
	nodeToObjID := make(map[int]int)
	for ni, n := range doc.Nodes {
		if n.Mesh == nil {
			continue
		}
		mi := *n.Mesh
		if mi < 0 || mi >= len(doc.Meshes) {
			continue
		}
		gm := doc.Meshes[mi]
		for pi, prim := range gm.Primitives {
			posData, _ := readFloats(prim.Attributes["POSITION"])
			if len(posData) < 3 {
				continue
			}
			normData, _ := readFloats(prim.Attributes["NORMAL"])
			uvData, _ := readFloats(prim.Attributes["TEXCOORD_0"])
			jointsData := readJoints(prim.Attributes["JOINTS_0"])
			weightsData, _ := readFloats(prim.Attributes["WEIGHTS_0"])

			var md mesh.Data
			vertCount := len(posData) / 3
			md.Vertices = make([]mesh.Vertex, vertCount)
			for i := 0; i < vertCount; i++ {
				v := mesh.Vertex{Position: rl.Vector3{X: posData[i*3], Y: posData[i*3+1], Z: posData[i*3+2]}}
				if i*3+2 < len(normData) {
					v.Normal = rl.Vector3{X: normData[i*3], Y: normData[i*3+1], Z: normData[i*3+2]}
				}
				if i*2+1 < len(uvData) {
					v.UV = rl.Vector2{X: uvData[i*2], Y: uvData[i*2+1]}
				}
				if i < len(jointsData) && i*4+3 < len(weightsData) {
					v.BoneIndices = jointsData[i]
					v.BoneWeights = [4]float32{weightsData[i*4], weightsData[i*4+1], weightsData[i*4+2], weightsData[i*4+3]}
					v.HasWeights = true
				}
				md.Vertices[i] = v
			}

			inds := readIndices(prim.Indices)
			if len(inds) == 0 {
				for i := 0; i < vertCount; i++ {
					inds = append(inds, i)
				}
			}
			for i := 0; i+2 < len(inds); i += 3 {
				i0, i1, i2 := inds[i], inds[i+1], inds[i+2]
				md.Faces = append(md.Faces, mesh.Face{
					Indices: []int{i0, i1, i2},
					UVs:     []rl.Vector2{md.Vertices[i0].UV, md.Vertices[i1].UV, md.Vertices[i2].UV},
				})
			}
			md.RebuildEdges()
			if len(normData) == 0 {
				md.RecalculateNormals()
			} else {
				for fi := range md.Faces {
					f := &md.Faces[fi]
					p0, p1, p2 := md.Vertices[f.Indices[0]].Position, md.Vertices[f.Indices[1]].Position, md.Vertices[f.Indices[2]].Position
					c := rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0))
					if rl.Vector3Length(c) > 1e-6 {
						f.Normal = rl.Vector3Normalize(c)
					}
				}
			}

			mat := mesh.Material{Color: [4]float32{0.85, 0.85, 0.88, 1}, Roughness: 0.5, Opacity: 1}
			var embTex GLBTexture
			hasEmbTex := false
			if prim.Material != nil && *prim.Material >= 0 && *prim.Material < len(doc.Materials) {
				gmMat := doc.Materials[*prim.Material]
				mat.Color = gmMat.PBRMetallicRoughness.BaseColorFactor
				if mat.Color[0] == 0 && mat.Color[1] == 0 && mat.Color[2] == 0 && mat.Color[3] == 0 {
					mat.Color = [4]float32{1, 1, 1, 1}
				}
				mat.Roughness = gmMat.PBRMetallicRoughness.RoughnessFactor
				mat.Metallic = gmMat.PBRMetallicRoughness.MetallicFactor
				mat.DoubleSided = gmMat.DoubleSided
				if mat.Color[3] > 0 {
					mat.Opacity = mat.Color[3]
				}
				embTex, hasEmbTex = readBaseColorTex(gmMat.PBRMetallicRoughness.BaseColorTexture)
			}

			rigName := ""
			if n.Skin != nil {
				rigName = skinToRigName[*n.Skin]
			}
			pos, rotQ, scale := nodeLocal(n)
			rotDeg := quatToEulerXYZDeg(rotQ.X, rotQ.Y, rotQ.Z, rotQ.W)
			if rigName != "" {
				pos = rl.Vector3{}
				rotDeg = rl.Vector3{}
				scale = rl.Vector3{X: 1, Y: 1, Z: 1}
			}

			name := n.Name
			if name == "" {
				name = gm.Name
			}
			if pi > 0 {
				name = fmt.Sprintf("%s_%d", name, pi)
			}
			id := nextID
			nextID++
			if pi == 0 {
				nodeToObjID[ni] = id
			}
			if hasEmbTex {
				out.Textures[id] = embTex
			}
			out.Objects = append(out.Objects, mesh.Object{
				ID:         id,
				Name:       name,
				Position:   pos,
				Rotation:   rotDeg,
				Scale:      scale,
				Visible:    true,
				Selectable: true,
				Mesh:       md,
				RigName:    rigName,
				Material:   mat,
				IsDirty:    true,
			})
		}
	}

	for ai, ga := range doc.Animations {
		rigIdx := -1
		kfMap := make(map[int]*mesh.AnimKeyframe)
		boneKeyMap := make(map[int]map[string]*mesh.BoneKeyframe)

		for _, ch := range ga.Channels {
			if ch.Sampler < 0 || ch.Sampler >= len(ga.Samplers) {
				continue
			}
			rb, ok := nodeToRigBone[ch.Target.Node]
			if !ok {
				continue
			}
			if rigIdx < 0 {
				rigIdx = rb.rigIdx
			}
			skel := &out.Rigs[rb.rigIdx]
			bone := &skel.Bones[rb.boneIdx]
			smp := ga.Samplers[ch.Sampler]
			times, _ := readFloats(smp.Input)
			vals, comps := readFloats(smp.Output)
			ease := "linear"
			if smp.Interpolation == "STEP" {
				ease = "step"
			}

			for ti, tSec := range times {
				tms := int(math.Round(float64(tSec * 10000)))
				kf, exists := kfMap[tms]
				if !exists {
					kf = &mesh.AnimKeyframe{Time: tSec, Ease: ease}
					kfMap[tms] = kf
					boneKeyMap[tms] = make(map[string]*mesh.BoneKeyframe)
				}
				bk, existsB := boneKeyMap[tms][bone.Name]
				if !existsB {
					bk = &mesh.BoneKeyframe{BoneName: bone.Name}
					boneKeyMap[tms][bone.Name] = bk
				}
				switch ch.Target.Path {
				case "translation":
					if ti*comps+2 < len(vals) {
						absPos := rl.Vector3{X: vals[ti*comps], Y: vals[ti*comps+1], Z: vals[ti*comps+2]}
						bk.HasPos = true
						bk.PosOffset = rl.Vector3Subtract(absPos, bone.RestLocalPos)
					}
				case "rotation":
					if ti*comps+3 < len(vals) {
						absQ := rl.QuaternionNormalize(rl.Quaternion{
							X: vals[ti*comps], Y: vals[ti*comps+1], Z: vals[ti*comps+2], W: vals[ti*comps+3],
						})
						bk.HasRot = true
						bk.RotOffset = rl.QuaternionNormalize(rl.QuaternionMultiply(rl.QuaternionInvert(bone.RestLocalRot), absQ))
					}
				case "scale":
					if ti*comps+2 < len(vals) {
						sx := vals[ti*comps]
						sy := vals[ti*comps+1]
						sz := vals[ti*comps+2]
						if bone.RestLocalScale.X != 0 {
							sx /= bone.RestLocalScale.X
						}
						if bone.RestLocalScale.Y != 0 {
							sy /= bone.RestLocalScale.Y
						}
						if bone.RestLocalScale.Z != 0 {
							sz /= bone.RestLocalScale.Z
						}
						bk.HasScale = true
						bk.Scale = rl.Vector3{X: sx, Y: sy, Z: sz}
					}
				}
			}
		}

		if rigIdx < 0 || len(kfMap) == 0 {
			continue
		}
		var keys []int
		for tms := range kfMap {
			keys = append(keys, tms)
		}
		sort.Ints(keys)

		clipName := ga.Name
		if clipName == "" {
			clipName = fmt.Sprintf("Anim_%d", ai)
		}
		clip := mesh.AnimationClip{
			Name:    clipName,
			RigName: out.Rigs[rigIdx].Name,
			FPS:     30,
			Loop:    true,
		}
		for _, tms := range keys {
			kf := kfMap[tms]
			for _, bk := range boneKeyMap[tms] {
				kf.Bones = append(kf.Bones, *bk)
			}
			clip.Keyframes = append(clip.Keyframes, *kf)
			if kf.Time > clip.Duration {
				clip.Duration = kf.Time
			}
		}
		out.Anims = append(out.Anims, clip)
	}

	return out, nil
}
