package io

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func ExportOBJ(path string, objects []mesh.Object) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	fmt.Fprintf(w, "# macaron OBJ export — %d objects\n", len(objects))
	vo, to, no := 1, 1, 1
	for oi := range objects {
		o := &objects[oi]
		m := o.GetActiveMesh()
		world := o.GetWorldMatrix(objects)
		fmt.Fprintf(w, "o %s\n", o.Name)
		for _, v := range m.Vertices {
			p := rl.Vector3Transform(v.Position, world)
			fmt.Fprintf(w, "v %.6f %.6f %.6f\n", p.X, p.Y, p.Z)
		}
		for _, face := range m.Faces {
			for i, idx := range face.Indices {
				uv := face.GetUV(i, m.Vertices[idx].UV)
				fmt.Fprintf(w, "vt %.6f %.6f\n", uv.X, uv.Y)
			}
		}
		for _, v := range m.Vertices {
			p := rl.Vector3Transform(v.Position, world)
			nTip := rl.Vector3Transform(rl.Vector3Add(v.Position, v.Normal), world)
			n := rl.Vector3Normalize(rl.Vector3Subtract(nTip, p))
			fmt.Fprintf(w, "vn %.6f %.6f %.6f\n", n.X, n.Y, n.Z)
		}
		corner := 0
		for _, face := range m.Faces {
			fmt.Fprint(w, "f")
			for _, idx := range face.Indices {
				fmt.Fprintf(w, " %d/%d/%d", vo+idx, to+corner, no+idx)
				corner++
			}
			fmt.Fprintln(w)
		}
		vo += len(m.Vertices)
		to += corner
		no += len(m.Vertices)
	}
	return w.Flush()
}

func objIndex(s string, n int) int {
	i, err := strconv.Atoi(s)
	if err != nil || i == 0 {
		return -1
	}
	if i < 0 {
		return n + i
	}
	return i - 1
}

func ImportOBJ(path string) ([]mesh.Object, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var objects []mesh.Object
	var verts []rl.Vector3
	var tex []rl.Vector2
	var norms []rl.Vector3
	var cur mesh.Data
	var name = "Imported"
	remap := map[int]int{}
	flush := func() {
		if len(cur.Faces) > 0 {
			authoredNormals := make([]rl.Vector3, len(cur.Vertices))
			for i := range cur.Vertices {
				authoredNormals[i] = cur.Vertices[i].Normal
			}
			cur.RebuildEdges()
			cur.RecalculateNormals()
			for i, n := range authoredNormals {
				if rl.Vector3Length(n) > 1e-6 {
					cur.Vertices[i].Normal = rl.Vector3Normalize(n)
				}
			}
			objects = append(objects, mesh.Object{Name: name, Position: rl.Vector3{}, Scale: rl.Vector3{X: 1, Y: 1, Z: 1}, Visible: true, Mesh: cur, Material: mesh.Material{Color: [4]float32{.8, .8, .8, 1}}})
		}
		cur = mesh.Data{}
		remap = map[int]int{}
	}
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.Fields(line)
		switch p[0] {
		case "o", "g":
			if len(cur.Faces) > 0 {
				flush()
			}
			if len(p) > 1 {
				name = p[1]
			}
		case "v":
			if len(p) < 4 {
				continue
			}
			x, _ := strconv.ParseFloat(p[1], 32)
			y, _ := strconv.ParseFloat(p[2], 32)
			z, _ := strconv.ParseFloat(p[3], 32)
			verts = append(verts, rl.Vector3{X: float32(x), Y: float32(y), Z: float32(z)})
		case "vt":
			if len(p) < 3 {
				continue
			}
			u, _ := strconv.ParseFloat(p[1], 32)
			v, _ := strconv.ParseFloat(p[2], 32)
			tex = append(tex, rl.Vector2{X: float32(u), Y: float32(v)})
		case "vn":
			if len(p) < 4 {
				continue
			}
			x, _ := strconv.ParseFloat(p[1], 32)
			y, _ := strconv.ParseFloat(p[2], 32)
			z, _ := strconv.ParseFloat(p[3], 32)
			norms = append(norms, rl.Vector3{X: float32(x), Y: float32(y), Z: float32(z)})
		case "f":
			var ids []int
			var uvs []rl.Vector2
			hasUV := true
			for _, c := range p[1:] {
				q := strings.Split(c, "/")
				vi := objIndex(q[0], len(verts))
				if vi < 0 || vi >= len(verts) {
					continue
				}
				li, ok := remap[vi]
				if !ok {
					li = len(cur.Vertices)
					remap[vi] = li
					cur.Vertices = append(cur.Vertices, mesh.Vertex{Position: verts[vi]})
				}
				ids = append(ids, li)
				if len(q) > 1 && q[1] != "" {
					ti := objIndex(q[1], len(tex))
					if ti >= 0 && ti < len(tex) {
						uvs = append(uvs, tex[ti])
						cur.Vertices[li].UV = tex[ti]
					} else {
						hasUV = false
					}
				} else {
					hasUV = false
				}
				if len(q) > 2 && q[2] != "" {
					ni := objIndex(q[2], len(norms))
					if ni >= 0 && ni < len(norms) {
						cur.Vertices[li].Normal = norms[ni]
					}
				}
			}
			if len(ids) >= 3 {
				face := mesh.Face{Indices: ids}
				if hasUV && len(uvs) == len(ids) {
					face.UVs = uvs
				}
				cur.Faces = append(cur.Faces, face)
			}
		}
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	flush()
	return objects, nil
}
