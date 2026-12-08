package io

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func sanitizeUbeIdent(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsLetter(r) || r == '_' || (i > 0 && unicode.IsDigit(r)) {
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "asset"
	}
	if r := rune(out[0]); unicode.IsDigit(r) {
		out = "a_" + out
	}
	return out
}

// ExportUbe writes a self-contained Ube module exporting triangulated meshes,
// math::AABB3D bounds, material tints and a scene_bounds() aggregate. It is the
// zero-external-file counterpart to ExportGLB for Groot projects that prefer
// compiling their geometry straight into the Wasm component.
func ExportUbe(path string, pkgName string, objects []mesh.Object) error {
	if pkgName == "" {
		pkgName = sanitizeUbeIdent(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)

	fmt.Fprintf(w, "package %s\n\n", pkgName)
	fmt.Fprintln(w, `import "github.com/JohnEsleyer/groot/math" as math`)
	fmt.Fprintln(w, `import "github.com/JohnEsleyer/groot/color" as color`)
	fmt.Fprintln(w, `import "github.com/JohnEsleyer/groot/platform3d" as platform3d`)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "pub struct AssetPart {")
	fmt.Fprintln(w, "    pub mesh_id: i32,")
	fmt.Fprintln(w, "    pub bounds:  math::AABB3D,")
	fmt.Fprintln(w, "    pub tint:    color::Color")
	fmt.Fprintln(w, "}")
	fmt.Fprintln(w)

	var partCalls []string
	usedNames := make(map[string]int)
	gMin := rl.Vector3{X: 1e9, Y: 1e9, Z: 1e9}
	gMax := rl.Vector3{X: -1e9, Y: -1e9, Z: -1e9}

	for oi := range objects {
		o := &objects[oi]
		if !o.Visible {
			continue
		}
		m := o.GetBindMesh()
		if len(m.Faces) == 0 || len(m.Vertices) == 0 {
			continue
		}

		fnBase := sanitizeUbeIdent(o.Name)
		if n, ok := usedNames[fnBase]; ok {
			usedNames[fnBase] = n + 1
			fnBase = fmt.Sprintf("%s_%d", fnBase, n+1)
		} else {
			usedNames[fnBase] = 1
		}
		world := o.GetWorldMatrix(objects)

		// Deduplicate (pos, normal, uv) corners in world/model space.
		type cornerKey struct {
			vi         int
			nx, ny, nz int32
			u, v       int32
		}
		q := func(v float32) int32 { return int32(math.Round(float64(v * 10000))) }
		vertMap := make(map[cornerKey]uint32)
		var verts []float32
		var indices []uint32

		minP := rl.Vector3{X: 1e9, Y: 1e9, Z: 1e9}
		maxP := rl.Vector3{X: -1e9, Y: -1e9, Z: -1e9}

		emitCorner := func(vi int, face mesh.Face, corner int) uint32 {
			vtx := m.Vertices[vi]
			p := rl.Vector3Transform(vtx.Position, world)
			nTip := rl.Vector3Transform(rl.Vector3Add(vtx.Position, vtx.Normal), world)
			n := rl.Vector3Normalize(rl.Vector3Subtract(nTip, p))
			if rl.Vector3Length(n) < 1e-5 {
				if rl.Vector3Length(face.Normal) > 1e-5 {
					nTip2 := rl.Vector3Transform(rl.Vector3Add(vtx.Position, face.Normal), world)
					n = rl.Vector3Normalize(rl.Vector3Subtract(nTip2, p))
				} else {
					n = rl.Vector3{Y: 1}
				}
			}
			uv := face.GetUV(corner, vtx.UV)
			k := cornerKey{vi: vi, nx: q(n.X), ny: q(n.Y), nz: q(n.Z), u: q(uv.X), v: q(uv.Y)}
			if id, ok := vertMap[k]; ok {
				return id
			}
			id := uint32(len(verts) / 8)
			vertMap[k] = id
			verts = append(verts, p.X, p.Y, p.Z, n.X, n.Y, n.Z, uv.X, uv.Y)

			minP.X = float32(math.Min(float64(minP.X), float64(p.X)))
			minP.Y = float32(math.Min(float64(minP.Y), float64(p.Y)))
			minP.Z = float32(math.Min(float64(minP.Z), float64(p.Z)))
			maxP.X = float32(math.Max(float64(maxP.X), float64(p.X)))
			maxP.Y = float32(math.Max(float64(maxP.Y), float64(p.Y)))
			maxP.Z = float32(math.Max(float64(maxP.Z), float64(p.Z)))
			return id
		}

		for _, face := range m.Faces {
			if len(face.Indices) < 3 {
				continue
			}
			i0 := emitCorner(face.Indices[0], face, 0)
			for j := 1; j < len(face.Indices)-1; j++ {
				i1 := emitCorner(face.Indices[j], face, j)
				i2 := emitCorner(face.Indices[j+1], face, j+1)
				indices = append(indices, i0, i1, i2)
			}
		}
		if len(verts) == 0 || len(indices) == 0 {
			continue
		}

		gMin.X = float32(math.Min(float64(gMin.X), float64(minP.X)))
		gMin.Y = float32(math.Min(float64(gMin.Y), float64(minP.Y)))
		gMin.Z = float32(math.Min(float64(gMin.Z), float64(minP.Z)))
		gMax.X = float32(math.Max(float64(gMax.X), float64(maxP.X)))
		gMax.Y = float32(math.Max(float64(gMax.Y), float64(maxP.Y)))
		gMax.Z = float32(math.Max(float64(gMax.Z), float64(maxP.Z)))

		fmt.Fprintf(w, "pub fn load_%s() -> AssetPart {\n", fnBase)
		fmt.Fprintln(w, "    let mut v = []f32{")
		for i := 0; i < len(verts); i += 8 {
			comma := ","
			if i+8 >= len(verts) {
				comma = ""
			}
			fmt.Fprintf(w, "        %.5f, %.5f, %.5f, %.5f, %.5f, %.5f, %.5f, %.5f%s\n",
				verts[i], verts[i+1], verts[i+2], verts[i+3], verts[i+4], verts[i+5], verts[i+6], verts[i+7], comma)
		}
		fmt.Fprintln(w, "    }")
		fmt.Fprintln(w, "    let mut idx = []u32{")
		for i := 0; i < len(indices); i += 12 {
			end := i + 12
			if end > len(indices) {
				end = len(indices)
			}
			fmt.Fprint(w, "        ")
			for j := i; j < end; j++ {
				if j+1 < len(indices) {
					fmt.Fprintf(w, "%d, ", indices[j])
				} else {
					fmt.Fprintf(w, "%d", indices[j])
				}
			}
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, "    }")
		c := o.Material.Color
		if c[3] == 0 {
			c[3] = 1
		}
		fmt.Fprintf(w, "    let bmin = math::vec3(%.5f, %.5f, %.5f)\n", minP.X, minP.Y, minP.Z)
		fmt.Fprintf(w, "    let bmax = math::vec3(%.5f, %.5f, %.5f)\n", maxP.X, maxP.Y, maxP.Z)
		fmt.Fprintln(w, "    return AssetPart{")
		fmt.Fprintln(w, "        mesh_id: platform3d::upload_mesh(v, idx),")
		fmt.Fprintln(w, "        bounds:  math::aabb3d(move bmin, move bmax),")
		fmt.Fprintf(w, "        tint:    color::rgba(%.4f, %.4f, %.4f, %.4f)\n", c[0], c[1], c[2], c[3])
		fmt.Fprintln(w, "    }")
		fmt.Fprintln(w, "}")
		fmt.Fprintln(w)
		partCalls = append(partCalls, fmt.Sprintf("    parts.push(load_%s())", fnBase))
	}

	fmt.Fprintln(w, "pub fn load_all() -> []AssetPart {")
	fmt.Fprintln(w, "    let mut parts = []AssetPart{}")
	for _, call := range partCalls {
		fmt.Fprintln(w, call)
	}
	fmt.Fprintln(w, "    return parts")
	fmt.Fprintln(w, "}")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "pub fn scene_bounds() -> math::AABB3D {")
	if gMin.X > gMax.X {
		fmt.Fprintln(w, "    return math::aabb3d(math::vec3(0.0, 0.0, 0.0), math::vec3(0.0, 0.0, 0.0))")
	} else {
		fmt.Fprintf(w, "    return math::aabb3d(math::vec3(%.5f, %.5f, %.5f), math::vec3(%.5f, %.5f, %.5f))\n",
			gMin.X, gMin.Y, gMin.Z, gMax.X, gMax.Y, gMax.Z)
	}
	fmt.Fprintln(w, "}")

	if err := w.Flush(); err != nil {
		return err
	}
	return f.Close()
}
