package io

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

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

// ImportGLBMerged collapses all meshes in a .glb into a single Object for world-level instancing.
func ImportGLBMerged(path string) (mesh.Object, error) {
	parts, err := ImportGLB(path)
	if err != nil {
		return mesh.Object{}, err
	}
	if len(parts) == 0 {
		return mesh.Object{}, fmt.Errorf("%s: no meshes in GLB", path)
	}
	if len(parts) == 1 {
		o := parts[0]
		o.Position = rl.Vector3{}
		o.Rotation = rl.Vector3{}
		o.Scale = rl.Vector3{X: 1, Y: 1, Z: 1}
		return o, nil
	}
	ptrs := make([]*mesh.Object, len(parts))
	for i := range parts {
		ptrs[i] = &parts[i]
	}
	merged := mesh.MergeObjects(ptrs)
	return mesh.Object{
		Name:       filepath.Base(path),
		Scale:      rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible:    true,
		Selectable: true,
		Mesh:       merged,
		Material:   parts[0].Material,
		IsDirty:    true,
	}, nil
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
