package io

import (
	"bytes"
	"encoding/base64"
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

type gltfDoc struct {
	Asset       gltfAsset        `json:"asset"`
	Scene       int              `json:"scene"`
	Scenes      []gltfScene      `json:"scenes"`
	Nodes       []gltfNode       `json:"nodes"`
	Meshes      []gltfMesh       `json:"meshes,omitempty"`
	Materials   []gltfMaterial   `json:"materials,omitempty"`
	Textures    []gltfTexture    `json:"textures,omitempty"`
	Images      []gltfImage      `json:"images,omitempty"`
	Samplers    []gltfSampler    `json:"samplers,omitempty"`
	Skins       []gltfSkin       `json:"skins,omitempty"`
	Animations  []gltfAnimation  `json:"animations,omitempty"`
	Accessors   []gltfAccessor   `json:"accessors,omitempty"`
	BufferViews []gltfBufferView `json:"bufferViews,omitempty"`
	Buffers     []gltfBuffer     `json:"buffers"`
}

type gltfAsset struct {
	Version   string `json:"version"`
	Generator string `json:"generator"`
}

type gltfScene struct {
	Name  string `json:"name,omitempty"`
	Nodes []int  `json:"nodes"`
}

type gltfNode struct {
	Name        string      `json:"name,omitempty"`
	Children    []int       `json:"children,omitempty"`
	Mesh        *int        `json:"mesh,omitempty"`
	Skin        *int        `json:"skin,omitempty"`
	Translation *[3]float32 `json:"translation,omitempty"`
	Rotation    *[4]float32 `json:"rotation,omitempty"`
	Scale       *[3]float32 `json:"scale,omitempty"`
}

type gltfMesh struct {
	Name       string          `json:"name,omitempty"`
	Primitives []gltfPrimitive `json:"primitives"`
}

type gltfPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    int            `json:"indices"`
	Material   *int           `json:"material,omitempty"`
	Mode       int            `json:"mode,omitempty"`
}

type gltfMaterial struct {
	Name                 string  `json:"name,omitempty"`
	PBRMetallicRoughness gltfPBR `json:"pbrMetallicRoughness"`
	DoubleSided          bool    `json:"doubleSided,omitempty"`
	AlphaMode            string  `json:"alphaMode,omitempty"`
}

type gltfPBR struct {
	BaseColorFactor  [4]float32   `json:"baseColorFactor"`
	BaseColorTexture *gltfTexInfo `json:"baseColorTexture,omitempty"`
	MetallicFactor   float32      `json:"metallicFactor"`
	RoughnessFactor  float32      `json:"roughnessFactor"`
}

type gltfTexInfo struct {
	Index int `json:"index"`
}

type gltfTexture struct {
	Sampler int `json:"sampler"`
	Source  int `json:"source"`
}

type gltfImage struct {
	BufferView int    `json:"bufferView"`
	MimeType   string `json:"mimeType"`
	Name       string `json:"name,omitempty"`
}

type gltfSampler struct {
	MagFilter int `json:"magFilter"`
	MinFilter int `json:"minFilter"`
	WrapS     int `json:"wrapS"`
	WrapT     int `json:"wrapT"`
}

type gltfSkin struct {
	Name                string `json:"name,omitempty"`
	InverseBindMatrices int    `json:"inverseBindMatrices"`
	Skeleton            *int   `json:"skeleton,omitempty"`
	Joints              []int  `json:"joints"`
}

type gltfAnimation struct {
	Name     string            `json:"name,omitempty"`
	Channels []gltfAnimChannel `json:"channels"`
	Samplers []gltfAnimSampler `json:"samplers"`
}

type gltfAnimChannel struct {
	Sampler int            `json:"sampler"`
	Target  gltfAnimTarget `json:"target"`
}

type gltfAnimTarget struct {
	Node int    `json:"node"`
	Path string `json:"path"`
}

type gltfAnimSampler struct {
	Input         int    `json:"input"`
	Interpolation string `json:"interpolation"`
	Output        int    `json:"output"`
}

type gltfAccessor struct {
	BufferView    int       `json:"bufferView"`
	ByteOffset    int       `json:"byteOffset,omitempty"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Type          string    `json:"type"`
	Max           []float32 `json:"max,omitempty"`
	Min           []float32 `json:"min,omitempty"`
}

type gltfBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	Target     int `json:"target,omitempty"`
}

type gltfBuffer struct {
	ByteLength int    `json:"byteLength"`
	URI        string `json:"uri,omitempty"`
}

const (
	compUShort = 5123
	compUInt   = 5125
	compFloat  = 5126

	targetArray   = 34962
	targetElement = 34963
)

func buildGLTFDoc(objects []mesh.Object, rigs []mesh.Skeleton, anims []mesh.AnimationClip, assetRoot string) (gltfDoc, []byte, error) {
	var bin bytes.Buffer
	doc := gltfDoc{
		Asset: gltfAsset{Version: "2.0", Generator: "Macaron 3D"},
		Scene: 0,
		Scenes: []gltfScene{{
			Name: "Scene",
		}},
	}

	pad4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}

	appendView := func(raw []byte, target int) int {
		pad4()
		off := bin.Len()
		bin.Write(raw)
		idx := len(doc.BufferViews)
		doc.BufferViews = append(doc.BufferViews, gltfBufferView{
			Buffer:     0,
			ByteOffset: off,
			ByteLength: len(raw),
			Target:     target,
		})
		return idx
	}

	appendFloat32Slice := func(vals []float32, accType string, target int, minV, maxV []float32) int {
		var b bytes.Buffer
		b.Grow(len(vals) * 4)
		for _, v := range vals {
			_ = binary.Write(&b, binary.LittleEndian, v)
		}
		bv := appendView(b.Bytes(), target)
		elemSize := 1
		switch accType {
		case "VEC2":
			elemSize = 2
		case "VEC3":
			elemSize = 3
		case "VEC4":
			elemSize = 4
		case "MAT4":
			elemSize = 16
		}
		idx := len(doc.Accessors)
		doc.Accessors = append(doc.Accessors, gltfAccessor{
			BufferView:    bv,
			ComponentType: compFloat,
			Count:         len(vals) / elemSize,
			Type:          accType,
			Min:           minV,
			Max:           maxV,
		})
		return idx
	}

	appendUInt16Vec4Slice := func(vals [][4]uint16) int {
		var b bytes.Buffer
		b.Grow(len(vals) * 8)
		for _, v := range vals {
			_ = binary.Write(&b, binary.LittleEndian, v[0])
			_ = binary.Write(&b, binary.LittleEndian, v[1])
			_ = binary.Write(&b, binary.LittleEndian, v[2])
			_ = binary.Write(&b, binary.LittleEndian, v[3])
		}
		bv := appendView(b.Bytes(), targetArray)
		idx := len(doc.Accessors)
		doc.Accessors = append(doc.Accessors, gltfAccessor{
			BufferView:    bv,
			ComponentType: compUShort,
			Count:         len(vals),
			Type:          "VEC4",
		})
		return idx
	}

	appendUInt32Indices := func(vals []uint32) int {
		var b bytes.Buffer
		b.Grow(len(vals) * 4)
		for _, v := range vals {
			_ = binary.Write(&b, binary.LittleEndian, v)
		}
		bv := appendView(b.Bytes(), targetElement)
		idx := len(doc.Accessors)
		doc.Accessors = append(doc.Accessors, gltfAccessor{
			BufferView:    bv,
			ComponentType: compUInt,
			Count:         len(vals),
			Type:          "SCALAR",
		})
		return idx
	}

	// Texture cache by path.
	texIndexByPath := make(map[string]int)
	getOrAddTexture := func(texPath string) *gltfTexInfo {
		if texPath == "" {
			return nil
		}
		if ti, ok := texIndexByPath[texPath]; ok {
			return &gltfTexInfo{Index: ti}
		}
		full := texPath
		if !filepath.IsAbs(full) && assetRoot != "" {
			full = filepath.Join(assetRoot, texPath)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return nil
		}
		mime := "image/png"
		ext := strings.ToLower(filepath.Ext(full))
		if ext == ".jpg" || ext == ".jpeg" {
			mime = "image/jpeg"
		}
		bv := appendView(data, 0)
		imgIdx := len(doc.Images)
		doc.Images = append(doc.Images, gltfImage{
			BufferView: bv,
			MimeType:   mime,
			Name:       filepath.Base(texPath),
		})
		if len(doc.Samplers) == 0 {
			doc.Samplers = append(doc.Samplers, gltfSampler{
				MagFilter: 9729, // LINEAR
				MinFilter: 9987, // LINEAR_MIPMAP_LINEAR
				WrapS:     10497,
				WrapT:     10497,
			})
		}
		texIdx := len(doc.Textures)
		doc.Textures = append(doc.Textures, gltfTexture{
			Sampler: 0,
			Source:  imgIdx,
		})
		texIndexByPath[texPath] = texIdx
		return &gltfTexInfo{Index: texIdx}
	}

	// 1. Export rigs -> skeleton bone nodes + skins.
	rigSkinIdx := make(map[string]int)
	rigBoneNodes := make(map[string][]int)

	for ri := range rigs {
		skel := &rigs[ri]
		if len(skel.Bones) == 0 {
			continue
		}
		skel.ComputeBindPose()

		armaNodeIdx := len(doc.Nodes)
		doc.Nodes = append(doc.Nodes, gltfNode{
			Name: skel.Name + "_Armature",
		})
		doc.Scenes[0].Nodes = append(doc.Scenes[0].Nodes, armaNodeIdx)

		jointNodes := make([]int, len(skel.Bones))
		for bi, b := range skel.Bones {
			nIdx := len(doc.Nodes)
			jointNodes[bi] = nIdx
			pos := [3]float32{b.RestLocalPos.X, b.RestLocalPos.Y, b.RestLocalPos.Z}
			rot := [4]float32{b.RestLocalRot.X, b.RestLocalRot.Y, b.RestLocalRot.Z, b.RestLocalRot.W}
			doc.Nodes = append(doc.Nodes, gltfNode{
				Name:        b.Name,
				Translation: &pos,
				Rotation:    &rot,
			})
		}
		for bi, b := range skel.Bones {
			if b.Parent >= 0 && b.Parent < len(jointNodes) && b.Parent != bi {
				pNode := jointNodes[b.Parent]
				doc.Nodes[pNode].Children = append(doc.Nodes[pNode].Children, jointNodes[bi])
			} else {
				doc.Nodes[armaNodeIdx].Children = append(doc.Nodes[armaNodeIdx].Children, jointNodes[bi])
			}
		}

		// Column-major MAT4 inverse bind matrices.
		ibm := make([]float32, 0, len(skel.Bones)*16)
		for _, b := range skel.Bones {
			m := b.InverseBind
			ibm = append(ibm,
				m.M0, m.M1, m.M2, m.M3,
				m.M4, m.M5, m.M6, m.M7,
				m.M8, m.M9, m.M10, m.M11,
				m.M12, m.M13, m.M14, m.M15,
			)
		}
		ibmAcc := appendFloat32Slice(ibm, "MAT4", 0, nil, nil)
		skinIdx := len(doc.Skins)
		doc.Skins = append(doc.Skins, gltfSkin{
			Name:                skel.Name,
			InverseBindMatrices: ibmAcc,
			Skeleton:            &armaNodeIdx,
			Joints:              jointNodes,
		})
		rigSkinIdx[skel.Name] = skinIdx
		rigBoneNodes[skel.Name] = jointNodes
	}

	// 2. Export objects (meshes, materials, hierarchy, skin references).
	objIDToNode := make(map[int]int)
	for oi := range objects {
		o := &objects[oi]
		if !o.Visible {
			continue
		}
		m := o.GetBindMesh()

		var meshPtr *int
		var skinPtr *int
		if len(m.Faces) > 0 && len(m.Vertices) > 0 {
			matIdx := len(doc.Materials)
			opacity := o.Material.Opacity
			if opacity <= 0 || opacity > 1 {
				opacity = 1
			}
			col := o.Material.Color
			if col[3] == 0 {
				col[3] = 1
			}
			clamp01 := func(x float32) float32 {
				if x < 0 {
					return 0
				}
				if x > 1 {
					return 1
				}
				return x
			}
			col = [4]float32{clamp01(col[0]), clamp01(col[1]), clamp01(col[2]), clamp01(col[3] * opacity)}
			alphaMode := ""
			if col[3] < 0.999 {
				alphaMode = "BLEND"
			}
			texInfo := getOrAddTexture(o.Material.TexturePath)
			doc.Materials = append(doc.Materials, gltfMaterial{
				Name: o.Name + "_Mat",
				PBRMetallicRoughness: gltfPBR{
					BaseColorFactor:  col,
					BaseColorTexture: texInfo,
					MetallicFactor:   clamp01(o.Material.Metallic),
					RoughnessFactor:  clamp01(o.Material.Roughness),
				},
				DoubleSided: o.Material.DoubleSided,
				AlphaMode:   alphaMode,
			})

			// Split/weld per unique (vertIdx, quantized normal, quantized UV).
			type cornerKey struct {
				vi         int
				nx, ny, nz int32
				u, v       int32
			}
			vertMap := make(map[cornerKey]uint32)
			var positions []float32
			var normals []float32
			var uvs []float32
			var joints [][4]uint16
			var weights [][4]float32
			var indices []uint32

			minP := [3]float32{1e9, 1e9, 1e9}
			maxP := [3]float32{-1e9, -1e9, -1e9}
			_, hasValidSkin := rigSkinIdx[o.RigName]
			hasSkin := hasValidSkin && m.HasSkinWeights()

			q := func(f float32) int32 { return int32(math.Round(float64(f * 10000))) }

			emitCorner := func(vi int, f mesh.Face, corner int) uint32 {
				vtx := m.Vertices[vi]
				n := vtx.Normal
				if rl.Vector3Length(n) < 1e-5 {
					n = f.Normal
				}
				if rl.Vector3Length(n) < 1e-5 {
					n = rl.Vector3{Y: 1}
				} else {
					n = rl.Vector3Normalize(n)
				}
				uv := f.GetUV(corner, vtx.UV)
				k := cornerKey{vi: vi, nx: q(n.X), ny: q(n.Y), nz: q(n.Z), u: q(uv.X), v: q(uv.Y)}
				if id, ok := vertMap[k]; ok {
					return id
				}
				id := uint32(len(positions) / 3)
				vertMap[k] = id
				p := vtx.Position
				positions = append(positions, p.X, p.Y, p.Z)
				normals = append(normals, n.X, n.Y, n.Z)
				uvs = append(uvs, uv.X, uv.Y)
				if p.X < minP[0] {
					minP[0] = p.X
				}
				if p.Y < minP[1] {
					minP[1] = p.Y
				}
				if p.Z < minP[2] {
					minP[2] = p.Z
				}
				if p.X > maxP[0] {
					maxP[0] = p.X
				}
				if p.Y > maxP[1] {
					maxP[1] = p.Y
				}
				if p.Z > maxP[2] {
					maxP[2] = p.Z
				}
				if hasSkin {
					if vtx.HasWeights {
						w := vtx.BoneWeights
						sum := w[0] + w[1] + w[2] + w[3]
						if sum > 1e-6 {
							inv := 1.0 / sum
							w = [4]float32{w[0] * inv, w[1] * inv, w[2] * inv, w[3] * inv}
						} else {
							w = [4]float32{1, 0, 0, 0}
						}
						joints = append(joints, vtx.BoneIndices)
						weights = append(weights, w)
					} else {
						joints = append(joints, [4]uint16{0, 0, 0, 0})
						weights = append(weights, [4]float32{1, 0, 0, 0})
					}
				}
				return id
			}

			for _, f := range m.Faces {
				if len(f.Indices) < 3 {
					continue
				}
				i0 := emitCorner(f.Indices[0], f, 0)
				for j := 1; j < len(f.Indices)-1; j++ {
					i1 := emitCorner(f.Indices[j], f, j)
					i2 := emitCorner(f.Indices[j+1], f, j+1)
					indices = append(indices, i0, i1, i2)
				}
			}

			if len(indices) > 0 {
				attrs := map[string]int{
					"POSITION":   appendFloat32Slice(positions, "VEC3", targetArray, minP[:], maxP[:]),
					"NORMAL":     appendFloat32Slice(normals, "VEC3", targetArray, nil, nil),
					"TEXCOORD_0": appendFloat32Slice(uvs, "VEC2", targetArray, nil, nil),
				}
				if hasSkin {
					attrs["JOINTS_0"] = appendUInt16Vec4Slice(joints)
					attrs["WEIGHTS_0"] = appendFloat32Slice(flattenVec4(weights), "VEC4", targetArray, nil, nil)
					if si, ok := rigSkinIdx[o.RigName]; ok {
						sCopy := si
						skinPtr = &sCopy
					}
				}
				idxAcc := appendUInt32Indices(indices)
				mi := len(doc.Meshes)
				mCopy := matIdx
				doc.Meshes = append(doc.Meshes, gltfMesh{
					Name: o.Name,
					Primitives: []gltfPrimitive{{
						Attributes: attrs,
						Indices:    idxAcc,
						Material:   &mCopy,
						Mode:       4, // TRIANGLES
					}},
				})
				meshPtr = &mi
			}
		}

		nodeIdx := len(doc.Nodes)
		node := gltfNode{
			Name: o.Name,
			Mesh: meshPtr,
			Skin: skinPtr,
		}
		// Per glTF 2.0 spec, skinned mesh nodes keep identity transform.
		if skinPtr == nil {
			if o.Position.X != 0 || o.Position.Y != 0 || o.Position.Z != 0 {
				pos := [3]float32{o.Position.X, o.Position.Y, o.Position.Z}
				node.Translation = &pos
			}
			if o.Rotation.X != 0 || o.Rotation.Y != 0 || o.Rotation.Z != 0 {
				qq := mesh.QuatFromEulerXYZDeg(o.Rotation.X, o.Rotation.Y, o.Rotation.Z)
				rot := [4]float32{qq.X, qq.Y, qq.Z, qq.W}
				node.Rotation = &rot
			}
			if o.Scale.X != 1 || o.Scale.Y != 1 || o.Scale.Z != 1 {
				sc := [3]float32{o.Scale.X, o.Scale.Y, o.Scale.Z}
				node.Scale = &sc
			}
		}
		doc.Nodes = append(doc.Nodes, node)
		objIDToNode[o.ID] = nodeIdx
	}

	for oi := range objects {
		o := &objects[oi]
		nIdx, ok := objIDToNode[o.ID]
		if !ok {
			continue
		}
		if o.ParentID > 0 {
			if pIdx, ok2 := objIDToNode[o.ParentID]; ok2 {
				doc.Nodes[pIdx].Children = append(doc.Nodes[pIdx].Children, nIdx)
				continue
			}
		}
		doc.Scenes[0].Nodes = append(doc.Scenes[0].Nodes, nIdx)
	}

	// 3. Export animations (convert local delta TRS -> full local TRS for glTF nodes).
	rigByName := make(map[string]*mesh.Skeleton)
	for ri := range rigs {
		rigByName[rigs[ri].Name] = &rigs[ri]
	}

	for _, clip := range anims {
		skel := rigByName[clip.RigName]
		boneNodes := rigBoneNodes[clip.RigName]
		if skel == nil || len(boneNodes) == 0 || len(clip.Keyframes) == 0 {
			continue
		}

		type trackKey struct {
			boneIdx int
			path    string // "rotation" | "translation" | "scale"
		}
		type trackSample struct {
			t    float32
			vec3 [3]float32
			vec4 [4]float32
			step bool
		}
		tracks := make(map[trackKey][]trackSample)

		for _, kf := range clip.Keyframes {
			isStep := strings.EqualFold(kf.Ease, "step")
			for _, bk := range kf.Bones {
				bi := skel.FindBone(bk.BoneName)
				if bi < 0 || bi >= len(boneNodes) {
					continue
				}
				b := skel.Bones[bi]
				if bk.HasRot {
					qq := rl.QuaternionNormalize(rl.QuaternionMultiply(b.RestLocalRot, bk.RotOffset))
					tracks[trackKey{bi, "rotation"}] = append(tracks[trackKey{bi, "rotation"}], trackSample{
						t: kf.Time, vec4: [4]float32{qq.X, qq.Y, qq.Z, qq.W}, step: isStep,
					})
				}
				if bk.HasPos {
					p := rl.Vector3Add(b.RestLocalPos, bk.PosOffset)
					tracks[trackKey{bi, "translation"}] = append(tracks[trackKey{bi, "translation"}], trackSample{
						t: kf.Time, vec3: [3]float32{p.X, p.Y, p.Z}, step: isStep,
					})
				}
				if bk.HasScale {
					sc := rl.Vector3{
						X: b.RestLocalScale.X * bk.Scale.X,
						Y: b.RestLocalScale.Y * bk.Scale.Y,
						Z: b.RestLocalScale.Z * bk.Scale.Z,
					}
					tracks[trackKey{bi, "scale"}] = append(tracks[trackKey{bi, "scale"}], trackSample{
						t: kf.Time, vec3: [3]float32{sc.X, sc.Y, sc.Z}, step: isStep,
					})
				}
			}
		}

		if len(tracks) == 0 {
			continue
		}
		anim := gltfAnimation{Name: clip.Name}
		keys := make([]trackKey, 0, len(tracks))
		for tk := range tracks {
			keys = append(keys, tk)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].boneIdx != keys[j].boneIdx {
				return keys[i].boneIdx < keys[j].boneIdx
			}
			return keys[i].path < keys[j].path
		})

		for _, tk := range keys {
			rawSamples := tracks[tk]
			sort.SliceStable(rawSamples, func(i, j int) bool {
				return rawSamples[i].t < rawSamples[j].t
			})
			// Deduplicate identical timestamps (last sample wins) so input times
			// are strictly increasing, as required by glTF validators and engines.
			samples := make([]trackSample, 0, len(rawSamples))
			for _, s := range rawSamples {
				if len(samples) > 0 && math.Abs(float64(s.t-samples[len(samples)-1].t)) < 1e-6 {
					samples[len(samples)-1] = s
				} else {
					samples = append(samples, s)
				}
			}

			times := make([]float32, len(samples))
			minT, maxT := samples[0].t, samples[0].t
			for i, s := range samples {
				times[i] = s.t
				if s.t < minT {
					minT = s.t
				}
				if s.t > maxT {
					maxT = s.t
				}
			}
			inAcc := appendFloat32Slice(times, "SCALAR", 0, []float32{minT}, []float32{maxT})
			var outAcc int
			if tk.path == "rotation" {
				vals := make([]float32, 0, len(samples)*4)
				for _, s := range samples {
					q := rl.QuaternionNormalize(rl.Quaternion{X: s.vec4[0], Y: s.vec4[1], Z: s.vec4[2], W: s.vec4[3]})
					vals = append(vals, q.X, q.Y, q.Z, q.W)
				}
				outAcc = appendFloat32Slice(vals, "VEC4", 0, nil, nil)
			} else {
				vals := make([]float32, 0, len(samples)*3)
				for _, s := range samples {
					vals = append(vals, s.vec3[0], s.vec3[1], s.vec3[2])
				}
				outAcc = appendFloat32Slice(vals, "VEC3", 0, nil, nil)
			}
			interp := "LINEAR"
			if samples[0].step {
				interp = "STEP"
			}
			sIdx := len(anim.Samplers)
			anim.Samplers = append(anim.Samplers, gltfAnimSampler{
				Input:         inAcc,
				Interpolation: interp,
				Output:        outAcc,
			})
			anim.Channels = append(anim.Channels, gltfAnimChannel{
				Sampler: sIdx,
				Target: gltfAnimTarget{
					Node: boneNodes[tk.boneIdx],
					Path: tk.path,
				},
			})
		}
		doc.Animations = append(doc.Animations, anim)
	}

	pad4()
	doc.Buffers = []gltfBuffer{{ByteLength: bin.Len()}}
	return doc, bin.Bytes(), nil
}

func flattenVec4(vs [][4]float32) []float32 {
	out := make([]float32, 0, len(vs)*4)
	for _, v := range vs {
		out = append(out, v[0], v[1], v[2], v[3])
	}
	return out
}

// ExportGLB writes a single-file binary glTF 2.0 (.glb) asset ready for game engines.
func ExportGLB(path string, objects []mesh.Object, rigs []mesh.Skeleton, anims []mesh.AnimationClip, assetRoot string) error {
	doc, binBytes, err := buildGLTFDoc(objects, rigs, anims, assetRoot)
	if err != nil {
		return err
	}
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	for len(binBytes)%4 != 0 {
		binBytes = append(binBytes, 0)
	}

	totalLen := uint32(12 + 8 + len(jsonBytes) + 8 + len(binBytes))
	var out bytes.Buffer
	out.Grow(int(totalLen))

	// GLB Header: magic "glTF", version 2, totalLength
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, totalLen)

	// Chunk 0: JSON
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jsonBytes)

	// Chunk 1: BIN
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(binBytes)

	if err := os.WriteFile(path, out.Bytes(), 0644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// ExportGLTF writes a self-contained embedded-URI glTF 2.0 (.gltf) JSON asset.
func ExportGLTF(path string, objects []mesh.Object, rigs []mesh.Skeleton, anims []mesh.AnimationClip, assetRoot string) error {
	doc, binBytes, err := buildGLTFDoc(objects, rigs, anims, assetRoot)
	if err != nil {
		return err
	}
	doc.Buffers[0].URI = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(binBytes)
	jsonBytes, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, jsonBytes, 0644)
}
