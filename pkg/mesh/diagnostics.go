package mesh

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// MeshDiagnostics stores geometry health metrics for UV unwrapping preparation.
type MeshDiagnostics struct {
	VertCount            int
	EdgeCount            int
	FaceCount            int
	TriCount             int
	QuadCount            int
	NgonCount            int
	LooseVertCount       int
	NonManifoldEdgeCount int
	DegenerateFaceCount  int

	NonManifoldEdges [][2]int // edge vertex indices that share > 2 faces
	LooseVertices    []int    // vertex indices unreferenced by any face
}

// DiagnoseMesh evaluates the health of the mesh to identify topology issues.
func DiagnoseMesh(m *Data) MeshDiagnostics {
	d := MeshDiagnostics{
		VertCount: len(m.Vertices),
		EdgeCount: len(m.Edges),
		FaceCount: len(m.Faces),
	}

	vertUsage := make([]int, len(m.Vertices))
	edgeFaceMap := make(map[[2]int]int)

	for _, f := range m.Faces {
		n := len(f.Indices)
		switch {
		case n == 3:
			d.TriCount++
		case n == 4:
			d.QuadCount++
		case n > 4:
			d.NgonCount++
		}

		// Check for duplicate indices in face
		seenVerts := make(map[int]bool)
		isDegenerate := false
		for _, vi := range f.Indices {
			if vi >= 0 && vi < len(m.Vertices) {
				vertUsage[vi]++
			}
			if seenVerts[vi] {
				isDegenerate = true
			}
			seenVerts[vi] = true
		}

		// Degeneracy by area
		if !isDegenerate && n >= 3 {
			p0 := m.Vertices[f.Indices[0]].Position
			p1 := m.Vertices[f.Indices[1]].Position
			p2 := m.Vertices[f.Indices[2]].Position
			cross := rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0))
			area := rl.Vector3Length(cross) * 0.5
			if math.IsNaN(float64(area)) || area < 1e-7 {
				isDegenerate = true
			}
		}

		if isDegenerate {
			d.DegenerateFaceCount++
		}

		// Count edge shared faces
		for i := 0; i < n; i++ {
			v1 := f.Indices[i]
			v2 := f.Indices[(i+1)%n]
			k := [2]int{v1, v2}
			if v1 > v2 {
				k = [2]int{v2, v1}
			}
			edgeFaceMap[k]++
		}
	}

	for i, count := range vertUsage {
		if count == 0 {
			d.LooseVertCount++
			d.LooseVertices = append(d.LooseVertices, i)
		}
	}

	for k, count := range edgeFaceMap {
		if count > 2 {
			d.NonManifoldEdgeCount++
			d.NonManifoldEdges = append(d.NonManifoldEdges, k)
		}
	}

	return d
}

// RemoveLooseVertices eliminates vertices that are not referenced by any polygon.
func RemoveLooseVertices(m *Data) int {
	if len(m.Vertices) == 0 {
		return 0
	}
	referenced := make([]bool, len(m.Vertices))
	for _, f := range m.Faces {
		for _, vi := range f.Indices {
			if vi >= 0 && vi < len(m.Vertices) {
				referenced[vi] = true
			}
		}
	}

	remap := make([]int, len(m.Vertices))
	var newVerts []Vertex
	removed := 0

	for i, isRef := range referenced {
		if isRef {
			remap[i] = len(newVerts)
			newVerts = append(newVerts, m.Vertices[i])
		} else {
			remap[i] = -1
			removed++
		}
	}

	if removed == 0 {
		return 0
	}

	m.Vertices = newVerts
	for fi := range m.Faces {
		for ii := range m.Faces[fi].Indices {
			oldIdx := m.Faces[fi].Indices[ii]
			if oldIdx >= 0 && oldIdx < len(remap) {
				m.Faces[fi].Indices[ii] = remap[oldIdx]
			}
		}
	}

	m.RebuildEdges()
	m.RecalculateNormals()
	return removed
}

// TriangulateNgons splits all faces with > 4 vertices into triangles.
func TriangulateNgons(m *Data) int {
	converted := 0
	var newFaces []Face

	for _, f := range m.Faces {
		n := len(f.Indices)
		if n <= 4 {
			newFaces = append(newFaces, f)
			continue
		}

		converted++
		// Fan triangulation
		for i := 1; i < n-1; i++ {
			triIndices := []int{f.Indices[0], f.Indices[i], f.Indices[i+1]}
			var triUVs []rl.Vector2
			if len(f.UVs) >= n {
				triUVs = []rl.Vector2{f.UVs[0], f.UVs[i], f.UVs[i+1]}
			}
			newFaces = append(newFaces, Face{
				Indices: triIndices,
				UVs:     triUVs,
				Normal:  f.Normal,
			})
		}
	}

	if converted > 0 {
		m.Faces = newFaces
		m.RebuildEdges()
		m.RecalculateNormals()
	}
	return converted
}

// WeldDoubleVertices collapses vertices that are closer than the given tolerance distance.
func WeldDoubleVertices(m *Data, tolerance float32) int {
	if len(m.Vertices) < 2 || tolerance <= 0 {
		return 0
	}
	tolSq := tolerance * tolerance
	remap := make([]int, len(m.Vertices))
	for i := range remap {
		remap[i] = -1
	}

	var newVerts []Vertex
	welded := 0

	for i, v := range m.Vertices {
		found := -1
		for j, nv := range newVerts {
			dx := v.Position.X - nv.Position.X
			dy := v.Position.Y - nv.Position.Y
			dz := v.Position.Z - nv.Position.Z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq <= tolSq {
				found = j
				break
			}
		}
		if found != -1 {
			remap[i] = found
			welded++
		} else {
			remap[i] = len(newVerts)
			newVerts = append(newVerts, v)
		}
	}

	if welded == 0 {
		return 0
	}

	m.Vertices = newVerts
	for fi := range m.Faces {
		for ii, oldIdx := range m.Faces[fi].Indices {
			m.Faces[fi].Indices[ii] = remap[oldIdx]
		}
	}

	m.RebuildEdges()
	m.RecalculateNormals()
	return welded
}
