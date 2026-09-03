package mesh

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// ExtrudeFace extrudes the given face along its normal by the specified distance
func (m *Data) ExtrudeFace(faceIdx int, distance float32) int {
	if faceIdx < 0 || faceIdx >= len(m.Faces) {
		return -1
	}

	origFace := m.Faces[faceIdx]
	origIndices := origFace.Indices
	numVerts := len(origIndices)
	if numVerts < 3 {
		return -1
	}

	norm := origFace.Normal
	if rl.Vector3Length(norm) < 0.0001 {
		norm = rl.Vector3{Y: 1}
	}
	offset := rl.Vector3Scale(norm, distance)

	newIndices := make([]int, numVerts)
	for i, oldIdx := range origIndices {
		oldV := m.Vertices[oldIdx]
		newPos := rl.Vector3Add(oldV.Position, offset)
		newIndices[i] = len(m.Vertices)
		m.Vertices = append(m.Vertices, Vertex{
			Position: newPos,
			Normal:   oldV.Normal,
			UV:       oldV.UV,
		})
	}

	for i := 0; i < numVerts; i++ {
		next := (i + 1) % numVerts
		vBottom1 := origIndices[i]
		vBottom2 := origIndices[next]
		vTop2 := newIndices[next]
		vTop1 := newIndices[i]

		m.Faces = append(m.Faces, Face{
			Indices: []int{vBottom1, vBottom2, vTop2, vTop1},
			UVs: []rl.Vector2{
				{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0},
			},
		})
	}

	m.Faces[faceIdx] = Face{
		Indices: newIndices,
		UVs:     origFace.UVs,
	}

	m.RebuildEdges()
	m.RecalculateNormals()
	return faceIdx
}

// InsetFace creates an inner polygon inside the face scaled down towards its center
func (m *Data) InsetFace(faceIdx int, factor float32) int {
	if faceIdx < 0 || faceIdx >= len(m.Faces) || factor <= 0 {
		return -1
	}
	if factor >= 0.99 {
		factor = 0.99
	}

	center := m.GetFaceCenter(faceIdx)
	origFace := m.Faces[faceIdx]
	origIndices := origFace.Indices
	numVerts := len(origIndices)
	if numVerts < 3 {
		return -1
	}

	insetIndices := make([]int, numVerts)
	for i, oldIdx := range origIndices {
		p := m.Vertices[oldIdx].Position
		dir := rl.Vector3Subtract(center, p)
		insetPos := rl.Vector3Add(p, rl.Vector3Scale(dir, factor))

		insetIndices[i] = len(m.Vertices)
		m.Vertices = append(m.Vertices, Vertex{
			Position: insetPos,
			Normal:   origFace.Normal,
			UV:       m.Vertices[oldIdx].UV,
		})
	}

	for i := 0; i < numVerts; i++ {
		next := (i + 1) % numVerts
		m.Faces = append(m.Faces, Face{
			Indices: []int{origIndices[i], origIndices[next], insetIndices[next], insetIndices[i]},
			UVs: []rl.Vector2{
				{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0},
			},
		})
	}

	m.Faces[faceIdx] = Face{
		Indices: insetIndices,
		UVs:     origFace.UVs,
	}

	m.RebuildEdges()
	m.RecalculateNormals()
	return faceIdx
}

// SubdivideFace splits a face into smaller quads/triangles
func (m *Data) SubdivideFace(faceIdx int) {
	if faceIdx < 0 || faceIdx >= len(m.Faces) {
		return
	}
	f := m.Faces[faceIdx]
	n := len(f.Indices)
	if n < 3 {
		return
	}

	centerPos := m.GetFaceCenter(faceIdx)
	centerIdx := len(m.Vertices)
	m.Vertices = append(m.Vertices, Vertex{
		Position: centerPos,
		Normal:   f.Normal,
		UV:       rl.Vector2{X: 0.5, Y: 0.5},
	})

	midIndices := make([]int, n)
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		p1 := m.Vertices[f.Indices[i]].Position
		p2 := m.Vertices[f.Indices[next]].Position
		midPos := rl.Vector3Scale(rl.Vector3Add(p1, p2), 0.5)

		midIndices[i] = len(m.Vertices)
		m.Vertices = append(m.Vertices, Vertex{
			Position: midPos,
			Normal:   f.Normal,
		})
	}

	newFaces := make([]Face, n)
	for i := 0; i < n; i++ {
		prevMid := (i - 1 + n) % n
		newFaces[i] = Face{
			Indices: []int{f.Indices[i], midIndices[i], centerIdx, midIndices[prevMid]},
			UVs: []rl.Vector2{
				{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			},
		}
	}

	m.Faces[faceIdx] = newFaces[0]
	m.Faces = append(m.Faces, newFaces[1:]...)
	m.RebuildEdges()
	m.RecalculateNormals()
}

// DeleteFace removes a face by index
func (m *Data) DeleteFace(faceIdx int) {
	if faceIdx < 0 || faceIdx >= len(m.Faces) {
		return
	}
	m.Faces = append(m.Faces[:faceIdx], m.Faces[faceIdx+1:]...)
	m.RebuildEdges()
	m.RecalculateNormals()
}

// DeleteEdge removes an edge and all adjacent faces
func (m *Data) DeleteEdge(edgeIdx int) {
	if edgeIdx < 0 || edgeIdx >= len(m.Edges) {
		return
	}
	edge := m.Edges[edgeIdx]
	var remainingFaces []Face
	for _, f := range m.Faces {
		hasEdge := false
		n := len(f.Indices)
		for i := 0; i < n; i++ {
			v1, v2 := f.Indices[i], f.Indices[(i+1)%n]
			if (v1 == edge.V1 && v2 == edge.V2) || (v1 == edge.V2 && v2 == edge.V1) {
				hasEdge = true
				break
			}
		}
		if !hasEdge {
			remainingFaces = append(remainingFaces, f)
		}
	}
	m.Faces = remainingFaces
	m.RebuildEdges()
	m.RecalculateNormals()
}

// DissolveEdge dissolves the edge between two faces, merging them into a single polygon
func (m *Data) DissolveEdge(edgeIdx int) bool {
	if edgeIdx < 0 || edgeIdx >= len(m.Edges) {
		return false
	}
	edge := m.Edges[edgeIdx]

	var incidentFaces []int
	for fi, f := range m.Faces {
		n := len(f.Indices)
		for i := 0; i < n; i++ {
			v1, v2 := f.Indices[i], f.Indices[(i+1)%n]
			if (v1 == edge.V1 && v2 == edge.V2) || (v1 == edge.V2 && v2 == edge.V1) {
				incidentFaces = append(incidentFaces, fi)
				break
			}
		}
	}

	if len(incidentFaces) != 2 {
		return false
	}

	faIdx, fbIdx := incidentFaces[0], incidentFaces[1]
	fa, fb := m.Faces[faIdx], m.Faces[fbIdx]

	var newIndices []int
	na := len(fa.Indices)
	var edgePosA int
	for i := 0; i < na; i++ {
		v1, v2 := fa.Indices[i], fa.Indices[(i+1)%na]
		if (v1 == edge.V1 && v2 == edge.V2) || (v1 == edge.V2 && v2 == edge.V1) {
			edgePosA = i
			break
		}
	}

	nb := len(fb.Indices)
	var edgePosB int
	for i := 0; i < nb; i++ {
		v1, v2 := fb.Indices[i], fb.Indices[(i+1)%nb]
		if (v1 == edge.V1 && v2 == edge.V2) || (v1 == edge.V2 && v2 == edge.V1) {
			edgePosB = i
			break
		}
	}

	for i := 0; i <= edgePosA; i++ {
		newIndices = append(newIndices, fa.Indices[i])
	}
	for i := 2; i < nb; i++ {
		newIndices = append(newIndices, fb.Indices[(edgePosB+i)%nb])
	}
	for i := edgePosA + 2; i < na; i++ {
		newIndices = append(newIndices, fa.Indices[i])
	}

	if len(newIndices) < 3 {
		return false
	}

	if faIdx > fbIdx {
		faIdx, fbIdx = fbIdx, faIdx
	}

	m.Faces[faIdx] = Face{Indices: newIndices}
	m.Faces = append(m.Faces[:fbIdx], m.Faces[fbIdx+1:]...)
	m.RebuildEdges()
	m.RecalculateNormals()
	return true
}

// DissolveOrDeleteVertex dissolves valence-2 vertices or deletes vertex and incident faces
func (m *Data) DissolveOrDeleteVertex(vertIdx int) {
	if vertIdx < 0 || vertIdx >= len(m.Vertices) {
		return
	}

	neighbors := make([]int, 0)
	for _, e := range m.Edges {
		if e.V1 == vertIdx {
			neighbors = append(neighbors, e.V2)
		} else if e.V2 == vertIdx {
			neighbors = append(neighbors, e.V1)
		}
	}

	if len(neighbors) == 2 {
		for fi := range m.Faces {
			f := &m.Faces[fi]
			newIndices := make([]int, 0, len(f.Indices))
			for _, idx := range f.Indices {
				if idx != vertIdx {
					newIndices = append(newIndices, idx)
				}
			}
			f.Indices = newIndices
		}
		var validFaces []Face
		for _, f := range m.Faces {
			if len(f.Indices) >= 3 {
				validFaces = append(validFaces, f)
			}
		}
		m.Faces = validFaces
	} else {
		var validFaces []Face
		for _, f := range m.Faces {
			contains := false
			for _, idx := range f.Indices {
				if idx == vertIdx {
					contains = true
					break
				}
			}
			if !contains {
				validFaces = append(validFaces, f)
			}
		}
		m.Faces = validFaces
	}

	m.Vertices = append(m.Vertices[:vertIdx], m.Vertices[vertIdx+1:]...)

	for fi := range m.Faces {
		for ii := range m.Faces[fi].Indices {
			if m.Faces[fi].Indices[ii] > vertIdx {
				m.Faces[fi].Indices[ii]--
			}
		}
	}
	for ei := range m.Edges {
		if m.Edges[ei].V1 > vertIdx {
			m.Edges[ei].V1--
		}
		if m.Edges[ei].V2 > vertIdx {
			m.Edges[ei].V2--
		}
	}

	m.RebuildEdges()
	m.RecalculateNormals()
}

// LoopCut performs a loop cut through connected quads along an initial edge
func (m *Data) LoopCut(startEdgeIdx int, factor float32) bool {
	if startEdgeIdx < 0 || startEdgeIdx >= len(m.Edges) {
		return false
	}
	if factor <= 0.01 {
		factor = 0.01
	}
	if factor >= 0.99 {
		factor = 0.99
	}

	visitedFaces := make(map[int]bool)
	type CutQuad struct {
		FaceIdx   int
		EdgeStart int
		EdgeOpp   int
	}

	var cuts []CutQuad
	curEdge := m.Edges[startEdgeIdx]

	findOppositeInQuad := func(fi int, vA, vB int) (oppVA, oppVB int, ok bool) {
		f := m.Faces[fi]
		if len(f.Indices) != 4 {
			return 0, 0, false
		}
		for i := 0; i < 4; i++ {
			c1, c2 := f.Indices[i], f.Indices[(i+1)%4]
			if (c1 == vA && c2 == vB) || (c1 == vB && c2 == vA) {
				opp1, opp2 := f.Indices[(i+2)%4], f.Indices[(i+3)%4]
				return opp1, opp2, true
			}
		}
		return 0, 0, false
	}

	edgeMidpointVert := make(map[[2]int]int)
	getOrAddSplitVert := func(v1, v2 int, fac float32) int {
		k := [2]int{v1, v2}
		if v1 > v2 {
			k = [2]int{v2, v1}
			fac = 1.0 - fac
		}
		if idx, ok := edgeMidpointVert[k]; ok {
			return idx
		}
		p1 := m.Vertices[v1].Position
		p2 := m.Vertices[v2].Position
		newPos := rl.Vector3Add(p1, rl.Vector3Scale(rl.Vector3Subtract(p2, p1), fac))
		newIdx := len(m.Vertices)
		m.Vertices = append(m.Vertices, Vertex{Position: newPos, Normal: m.Vertices[v1].Normal})
		edgeMidpointVert[k] = newIdx
		return newIdx
	}

	queue := [][3]int{{curEdge.V1, curEdge.V2, -1}}
	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		vA, vB, prevFace := item[0], item[1], item[2]

		for fi, f := range m.Faces {
			if fi == prevFace || visitedFaces[fi] || len(f.Indices) != 4 {
				continue
			}
			hasEdge := false
			for i := 0; i < 4; i++ {
				c1, c2 := f.Indices[i], f.Indices[(i+1)%4]
				if (c1 == vA && c2 == vB) || (c1 == vB && c2 == vA) {
					hasEdge = true
					break
				}
			}
			if hasEdge {
				visitedFaces[fi] = true
				oppA, oppB, ok := findOppositeInQuad(fi, vA, vB)
				if ok {
					nv1 := getOrAddSplitVert(vA, vB, factor)
					nv2 := getOrAddSplitVert(oppA, oppB, factor)
					cuts = append(cuts, CutQuad{
						FaceIdx: fi, EdgeStart: nv1, EdgeOpp: nv2,
					})
					queue = append(queue, [3]int{oppA, oppB, fi})
				}
				break
			}
		}
	}

	if len(cuts) == 0 {
		return false
	}

	for _, cut := range cuts {
		f := m.Faces[cut.FaceIdx]
		if len(f.Indices) != 4 {
			continue
		}
		nv1, nv2 := cut.EdgeStart, cut.EdgeOpp
		v0, v1, v2, v3 := f.Indices[0], f.Indices[1], f.Indices[2], f.Indices[3]

		q1 := Face{Indices: []int{v0, nv1, nv2, v3}}
		q2 := Face{Indices: []int{nv1, v1, v2, nv2}}
		m.Faces[cut.FaceIdx] = q1
		m.Faces = append(m.Faces, q2)
	}

	m.RebuildEdges()
	m.RecalculateNormals()
	return true
}

// LoopCutRingSegment is one quad of a continuous edge loop: the entry
// edge (EdgeStart) the loop arrived on and the opposite edge (EdgeOpp)
// it exits through.
type LoopCutRingSegment struct {
	FaceIdx   int
	EdgeStart [2]int
	EdgeOpp   [2]int
}

// GetLoopCutRing walks the continuous quad-only edge loop through
// startEdgeIdx, returning one segment per visited quad face. Stops at
// triangles, n-gons, boundaries, or already-visited faces. Empty (nil)
// when no quad ring exists.
func (m *Data) GetLoopCutRing(startEdgeIdx int) []LoopCutRingSegment {
	if startEdgeIdx < 0 || startEdgeIdx >= len(m.Edges) {
		return nil
	}
	curEdge := m.Edges[startEdgeIdx]
	visitedFaces := make(map[int]bool)
	var ring []LoopCutRingSegment

	findOppositeInQuad := func(fi int, vA, vB int) (oppVA, oppVB int, ok bool) {
		f := m.Faces[fi]
		if len(f.Indices) != 4 {
			return 0, 0, false
		}
		for i := 0; i < 4; i++ {
			c1, c2 := f.Indices[i], f.Indices[(i+1)%4]
			if (c1 == vA && c2 == vB) || (c1 == vB && c2 == vA) {
				opp1, opp2 := f.Indices[(i+2)%4], f.Indices[(i+3)%4]
				return opp1, opp2, true
			}
		}
		return 0, 0, false
	}

	queue := [][3]int{{curEdge.V1, curEdge.V2, -1}}
	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		vA, vB, prevFace := item[0], item[1], item[2]

		for fi, f := range m.Faces {
			if fi == prevFace || visitedFaces[fi] || len(f.Indices) != 4 {
				continue
			}
			hasEdge := false
			for i := 0; i < 4; i++ {
				c1, c2 := f.Indices[i], f.Indices[(i+1)%4]
				if (c1 == vA && c2 == vB) || (c1 == vB && c2 == vA) {
					hasEdge = true
					break
				}
			}
			if hasEdge {
				visitedFaces[fi] = true
				oppA, oppB, ok := findOppositeInQuad(fi, vA, vB)
				if ok {
					ring = append(ring, LoopCutRingSegment{
						FaceIdx:   fi,
						EdgeStart: [2]int{vA, vB},
						EdgeOpp:   [2]int{oppA, oppB},
					})
					queue = append(queue, [3]int{oppA, oppB, fi})
				}
				break
			}
		}
	}
	return ring
}

// LoopCutMulti inserts numCuts parallel cuts across the quad edge loop
// through startEdgeIdx, each offset by slide (-0.95..0.95) along the cut
// direction. Every resulting face stays a quad with vertex-UV-derived
// corner UVs, so textures survive the cut. Returns false when no quad
// ring exists (triangles/n-gons stop the loop).
func (m *Data) LoopCutMulti(startEdgeIdx int, numCuts int, slide float32) bool {
	if numCuts < 1 {
		numCuts = 1
	}
	if slide < -0.95 {
		slide = -0.95
	}
	if slide > 0.95 {
		slide = 0.95
	}
	ring := m.GetLoopCutRing(startEdgeIdx)
	if len(ring) == 0 {
		return false
	}

	lerp := func(a, b float32, t float32) float32 { return a + (b-a)*t }

	type splitKey struct {
		edge [2]int
		cut  int
	}
	splitCache := make(map[splitKey]int)
	getOrAddSplitVert := func(v1, v2 int, fac float32, cutIdx int) int {
		k := splitKey{edge: [2]int{v1, v2}, cut: cutIdx}
		ordered := k.edge
		f := fac
		if v1 > v2 {
			ordered = [2]int{v2, v1}
			f = 1.0 - fac
			k.edge = ordered
		}
		if idx, ok := splitCache[k]; ok {
			return idx
		}
		p1 := m.Vertices[v1].Position
		p2 := m.Vertices[v2].Position
		newPos := rl.Vector3Add(p1, rl.Vector3Scale(rl.Vector3Subtract(p2, p1), f))
		u1 := m.Vertices[v1].UV
		u2 := m.Vertices[v2].UV
		newUV := rl.Vector2{X: lerp(u1.X, u2.X, f), Y: lerp(u1.Y, u2.Y, f)}
		newIdx := len(m.Vertices)
		m.Vertices = append(m.Vertices, Vertex{Position: newPos, Normal: m.Vertices[v1].Normal, UV: newUV})
		splitCache[k] = newIdx
		return newIdx
	}

	uvOf := func(vi int) rl.Vector2 {
		if vi >= 0 && vi < len(m.Vertices) {
			return m.Vertices[vi].UV
		}
		return rl.Vector2{}
	}

	for _, seg := range ring {
		f := m.Faces[seg.FaceIdx]
		if len(f.Indices) != 4 {
			continue
		}
		// Order corners so e0->e1 is the entry edge in face order.
		e := [4]int{f.Indices[0], f.Indices[1], f.Indices[2], f.Indices[3]}
		base := -1
		for i := 0; i < 4; i++ {
			c1, c2 := e[i], e[(i+1)%4]
			if (c1 == seg.EdgeStart[0] && c2 == seg.EdgeStart[1]) ||
				(c1 == seg.EdgeStart[1] && c2 == seg.EdgeStart[0]) {
				base = i
				break
			}
		}
		if base == -1 {
			continue
		}
		e0, e1 := e[base], e[(base+1)%4]
		e2, e3 := e[(base+2)%4], e[(base+3)%4]

		startSplits := make([]int, numCuts)
		oppSplits := make([]int, numCuts)
		for c := 0; c < numCuts; c++ {
			t := (float32(c) + 1.0) / float32(numCuts+1)
			t += slide * (1.0 / float32(numCuts+2))
			if t < 0.02 {
				t = 0.02
			}
			if t > 0.98 {
				t = 0.98
			}
			startSplits[c] = getOrAddSplitVert(e0, e1, t, c)
			oppSplits[c] = getOrAddSplitVert(e3, e2, t, c)
		}

		mkFace := func(indices []int) Face {
			uvs := make([]rl.Vector2, len(indices))
			for i, vi := range indices {
				uvs[i] = uvOf(vi)
			}
			return Face{Indices: indices, UVs: uvs, Normal: f.Normal}
		}

		m.Faces[seg.FaceIdx] = mkFace([]int{e0, startSplits[0], oppSplits[0], e3})
		for c := 0; c < numCuts-1; c++ {
			m.Faces = append(m.Faces, mkFace([]int{
				startSplits[c], startSplits[c+1], oppSplits[c+1], oppSplits[c],
			}))
		}
		m.Faces = append(m.Faces, mkFace([]int{
			startSplits[numCuts-1], e1, e2, oppSplits[numCuts-1],
		}))
	}

	m.RebuildEdges()
	m.RecalculateNormals()
	return true
}

// KnifeCut splits a face across two arbitrary points with topology preservation
func (m *Data) KnifeCut(faceIdx int, p1, p2 rl.Vector3) bool {
	if faceIdx < 0 || faceIdx >= len(m.Faces) {
		return false
	}
	f := m.Faces[faceIdx]
	if len(f.Indices) < 3 {
		return false
	}

	// Check if points are already close to existing vertices
	findOrAddVert := func(p rl.Vector3) int {
		for _, vi := range f.Indices {
			if rl.Vector3Distance(m.Vertices[vi].Position, p) < 0.05 {
				return vi
			}
		}
		idx := len(m.Vertices)
		m.Vertices = append(m.Vertices, Vertex{Position: p, Normal: f.Normal})
		return idx
	}

	idx1 := findOrAddVert(p1)
	idx2 := findOrAddVert(p2)
	if idx1 == idx2 {
		return false
	}

	findClosestEdge := func(p rl.Vector3) int {
		bestEdge := 0
		bestDist := float32(1e9)
		for i := 0; i < len(f.Indices); i++ {
			next := (i + 1) % len(f.Indices)
			a := m.Vertices[f.Indices[i]].Position
			b := m.Vertices[f.Indices[next]].Position
			mid := rl.Vector3Scale(rl.Vector3Add(a, b), 0.5)
			d := rl.Vector3Distance(p, mid)
			if d < bestDist {
				bestDist = d
				bestEdge = i
			}
		}
		return bestEdge
	}

	e1 := findClosestEdge(p1)
	e2 := findClosestEdge(p2)
	if e1 == e2 {
		e2 = (e1 + len(f.Indices)/2) % len(f.Indices)
	}
	if e1 > e2 {
		e1, e2 = e2, e1
		idx1, idx2 = idx2, idx1
	}

	var poly1 []int
	for i := 0; i <= e1; i++ {
		poly1 = append(poly1, f.Indices[i])
	}
	if poly1[len(poly1)-1] != idx1 {
		poly1 = append(poly1, idx1)
	}
	poly1 = append(poly1, idx2)
	for i := e2 + 1; i < len(f.Indices); i++ {
		poly1 = append(poly1, f.Indices[i])
	}

	var poly2 []int
	poly2 = append(poly2, idx1)
	for i := e1 + 1; i <= e2; i++ {
		poly2 = append(poly2, f.Indices[i])
	}
	if poly2[len(poly2)-1] != idx2 {
		poly2 = append(poly2, idx2)
	}

	if len(poly1) >= 3 && len(poly2) >= 3 {
		m.Faces[faceIdx] = Face{Indices: poly1}
		m.Faces = append(m.Faces, Face{Indices: poly2})
		m.RebuildEdges()
		m.RecalculateNormals()
		return true
	}
	return false
}

// BisectPlane slices all intersected mesh faces along an infinite 3D cutting plane (Screen Laser Cut)
func (m *Data) BisectPlane(planePoint, planeNormal rl.Vector3, cutThrough bool, viewDir rl.Vector3) int {
	cutCount := 0
	origNumFaces := len(m.Faces)

	for fi := 0; fi < origNumFaces; fi++ {
		f := m.Faces[fi]
		if len(f.Indices) < 3 {
			continue
		}

		if !cutThrough && rl.Vector3DotProduct(f.Normal, viewDir) <= 0.0 {
			continue
		}

		// Check which vertices lie on which side of the plane
		dists := make([]float32, len(f.Indices))
		hasPos, hasNeg := false, false
		for i, vi := range f.Indices {
			d := rl.Vector3DotProduct(rl.Vector3Subtract(m.Vertices[vi].Position, planePoint), planeNormal)
			dists[i] = d
			if d > 0.001 {
				hasPos = true
			} else if d < -0.001 {
				hasNeg = true
			}
		}

		// Face intersects cutting plane
		if hasPos && hasNeg {
			var interPoints []rl.Vector3
			n := len(f.Indices)
			for i := 0; i < n; i++ {
				next := (i + 1) % n
				d1, d2 := dists[i], dists[next]
				if (d1 > 0 && d2 < 0) || (d1 < 0 && d2 > 0) {
					t := d1 / (d1 - d2)
					p1 := m.Vertices[f.Indices[i]].Position
					p2 := m.Vertices[f.Indices[next]].Position
					pt := rl.Vector3Add(p1, rl.Vector3Scale(rl.Vector3Subtract(p2, p1), t))
					interPoints = append(interPoints, pt)
				}
			}

			if len(interPoints) >= 2 {
				if m.KnifeCut(fi, interPoints[0], interPoints[1]) {
					cutCount++
				}
			}
		}
	}

	if cutCount > 0 {
		m.RebuildEdges()
		m.RecalculateNormals()
	}
	return cutCount
}

// SeparateSelectedFaces extracts the given faces into a new mesh and removes them from the caller
func (m *Data) SeparateSelectedFaces(selectedFaces map[int]bool) (separated Data) {
	if len(selectedFaces) == 0 {
		return Data{}
	}

	oldToNewVert := make(map[int]int)
	var newFaces []Face
	var remainingFaces []Face

	for fi, f := range m.Faces {
		if selectedFaces[fi] {
			var newInds []int
			for _, vi := range f.Indices {
				if nvi, ok := oldToNewVert[vi]; ok {
					newInds = append(newInds, nvi)
				} else {
					nvi = len(separated.Vertices)
					oldToNewVert[vi] = nvi
					separated.Vertices = append(separated.Vertices, m.Vertices[vi])
					newInds = append(newInds, nvi)
				}
			}
			newFaces = append(newFaces, Face{Indices: newInds, Normal: f.Normal})
		} else {
			remainingFaces = append(remainingFaces, f)
		}
	}

	separated.Faces = newFaces
	separated.RebuildEdges()
	separated.RecalculateNormals()

	m.Faces = remainingFaces
	m.RebuildEdges()
	m.RecalculateNormals()
	return separated
}

// MergeObjects merges multiple Objects into a single meshData with world coordinates baked in
func MergeObjects(objs []*Object) Data {
	var combined Data
	for _, o := range objs {
		mat := o.GetLocalMatrix()
		baseIdx := len(combined.Vertices)
		for _, v := range o.Mesh.Vertices {
			worldP := rl.Vector3Transform(v.Position, mat)
			worldN := rl.Vector3Normalize(rl.Vector3Transform(v.Normal, rl.MatrixRotateXYZ(rl.Vector3{
				X: o.Rotation.X * rl.Deg2rad,
				Y: o.Rotation.Y * rl.Deg2rad,
				Z: o.Rotation.Z * rl.Deg2rad,
			})))
			combined.Vertices = append(combined.Vertices, Vertex{
				Position: worldP,
				Normal:   worldN,
				UV:       v.UV,
			})
		}
		for _, f := range o.Mesh.Faces {
			var inds []int
			for _, idx := range f.Indices {
				inds = append(inds, baseIdx+idx)
			}
			combined.Faces = append(combined.Faces, Face{Indices: inds, Normal: f.Normal})
		}
	}
	combined.RebuildEdges()
	combined.RecalculateNormals()
	return combined
}

// ApplySolidify gives thickness to open or closed mesh geometry
func (m *Data) ApplySolidify(thickness float32, offset float32) {
	if len(m.Vertices) == 0 || thickness == 0 {
		return
	}
	origNumVerts := len(m.Vertices)
	origFaces := make([]Face, len(m.Faces))
	copy(origFaces, m.Faces)

	for i := 0; i < origNumVerts; i++ {
		v := m.Vertices[i]
		norm := v.Normal
		if rl.Vector3Length(norm) < 0.001 {
			norm = rl.Vector3{Y: 1}
		}
		offsetVec := rl.Vector3Scale(norm, -thickness*(1.0-offset))
		m.Vertices = append(m.Vertices, Vertex{
			Position: rl.Vector3Add(v.Position, offsetVec),
			Normal:   rl.Vector3Scale(norm, -1.0),
			UV:       v.UV,
		})
	}

	for i := 0; i < origNumVerts; i++ {
		norm := m.Vertices[i].Normal
		if rl.Vector3Length(norm) < 0.001 {
			norm = rl.Vector3{Y: 1}
		}
		m.Vertices[i].Position = rl.Vector3Add(m.Vertices[i].Position, rl.Vector3Scale(norm, thickness*offset))
	}

	for _, f := range origFaces {
		n := len(f.Indices)
		inverted := make([]int, n)
		for i := 0; i < n; i++ {
			inverted[i] = origNumVerts + f.Indices[n-1-i]
		}
		m.Faces = append(m.Faces, Face{Indices: inverted})
	}

	edgeCount := make(map[[2]int]int)
	for _, f := range origFaces {
		n := len(f.Indices)
		for i := 0; i < n; i++ {
			v1, v2 := f.Indices[i], f.Indices[(i+1)%n]
			k := [2]int{v1, v2}
			if v1 > v2 {
				k = [2]int{v2, v1}
			}
			edgeCount[k]++
		}
	}

	for k, count := range edgeCount {
		if count == 1 {
			v1, v2 := k[0], k[1]
			v1Ext := origNumVerts + v1
			v2Ext := origNumVerts + v2
			m.Faces = append(m.Faces, Face{Indices: []int{v1, v2, v2Ext, v1Ext}})
		}
	}

	m.RebuildEdges()
	m.RecalculateNormals()
}

// ApplyMirror mirrors mesh along the chosen axis (0=X, 1=Y, 2=Z) and merges near the center
func (m *Data) ApplyMirror(axis int, mergeThreshold float32) {
	if len(m.Vertices) == 0 {
		return
	}
	origNumVerts := len(m.Vertices)
	vertMap := make([]int, origNumVerts)

	for i := 0; i < origNumVerts; i++ {
		pos := m.Vertices[i].Position
		var val float32
		if axis == 0 {
			val = pos.X
		} else if axis == 1 {
			val = pos.Y
		} else {
			val = pos.Z
		}

		if float32(math.Abs(float64(val))) <= mergeThreshold {
			if axis == 0 {
				m.Vertices[i].Position.X = 0
			} else if axis == 1 {
				m.Vertices[i].Position.Y = 0
			} else {
				m.Vertices[i].Position.Z = 0
			}
			vertMap[i] = i
		} else {
			mirroredPos := pos
			mirroredNorm := m.Vertices[i].Normal
			if axis == 0 {
				mirroredPos.X = -mirroredPos.X
				mirroredNorm.X = -mirroredNorm.X
			} else if axis == 1 {
				mirroredPos.Y = -mirroredPos.Y
				mirroredNorm.Y = -mirroredNorm.Y
			} else {
				mirroredPos.Z = -mirroredPos.Z
				mirroredNorm.Z = -mirroredNorm.Z
			}
			newIdx := len(m.Vertices)
			m.Vertices = append(m.Vertices, Vertex{
				Position: mirroredPos,
				Normal:   mirroredNorm,
				UV:       m.Vertices[i].UV,
			})
			vertMap[i] = newIdx
		}
	}

	origNumFaces := len(m.Faces)
	for fi := 0; fi < origNumFaces; fi++ {
		f := m.Faces[fi]
		n := len(f.Indices)
		mirroredIndices := make([]int, n)
		for i := 0; i < n; i++ {
			mirroredIndices[i] = vertMap[f.Indices[n-1-i]]
		}
		m.Faces = append(m.Faces, Face{Indices: mirroredIndices})
	}

	m.RebuildEdges()
	m.RecalculateNormals()
}

// CalculateAutoSmoothNormals groups adjacent face normals if angle <= thresholdAngleDeg
func (m *Data) CalculateAutoSmoothNormals(thresholdAngleDeg float32) {
	cosThresh := float32(math.Cos(float64(thresholdAngleDeg * rl.Deg2rad)))
	for i := range m.Faces {
		f := &m.Faces[i]
		if len(f.Indices) < 3 {
			continue
		}
		p0 := m.Vertices[f.Indices[0]].Position
		p1 := m.Vertices[f.Indices[1]].Position
		p2 := m.Vertices[f.Indices[2]].Position
		f.Normal = rl.Vector3Normalize(rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0)))
	}
	for i := range m.Vertices {
		m.Vertices[i].Normal = rl.Vector3{}
	}
	for _, f := range m.Faces {
		for _, idx := range f.Indices {
			vertNorm := m.Vertices[idx].Normal
			if rl.Vector3Length(vertNorm) < 0.001 {
				m.Vertices[idx].Normal = f.Normal
			} else {
				dot := rl.Vector3DotProduct(rl.Vector3Normalize(vertNorm), f.Normal)
				if dot >= cosThresh {
					m.Vertices[idx].Normal = rl.Vector3Add(m.Vertices[idx].Normal, f.Normal)
				}
			}
		}
	}
	for i := range m.Vertices {
		if rl.Vector3Length(m.Vertices[i].Normal) > 0.0001 {
			m.Vertices[i].Normal = rl.Vector3Normalize(m.Vertices[i].Normal)
		} else {
			m.Vertices[i].Normal = rl.Vector3{Y: 1}
		}
	}
}

// ConnectVerticesOnFace connects two vertices on the same face, splitting it into two
func (m *Data) ConnectVerticesOnFace(faceIdx, v1, v2 int) bool {
	if faceIdx < 0 || faceIdx >= len(m.Faces) {
		return false
	}
	f := m.Faces[faceIdx]
	if len(f.Indices) < 4 {
		return false
	}
	pos1, pos2 := -1, -1
	for i, idx := range f.Indices {
		if idx == v1 {
			pos1 = i
		}
		if idx == v2 {
			pos2 = i
		}
	}
	if pos1 == -1 || pos2 == -1 || pos1 == pos2 {
		return false
	}
	if pos1 > pos2 {
		pos1, pos2 = pos2, pos1
	}
	if pos2-pos1 == 1 || (pos1 == 0 && pos2 == len(f.Indices)-1) {
		return false
	}

	var poly1, poly2 []int
	for i := pos1; i <= pos2; i++ {
		poly1 = append(poly1, f.Indices[i])
	}
	for i := pos2; i < len(f.Indices); i++ {
		poly2 = append(poly2, f.Indices[i])
	}
	for i := 0; i <= pos1; i++ {
		poly2 = append(poly2, f.Indices[i])
	}

	if len(poly1) < 3 || len(poly2) < 3 {
		return false
	}

	m.Faces[faceIdx] = Face{Indices: poly1, UVs: f.UVs}
	m.Faces = append(m.Faces, Face{Indices: poly2, UVs: f.UVs})
	m.RebuildEdges()
	m.RecalculateNormals()
	return true
}

// CreateFaceFromLoop creates a new face from a loop of vertex indices
func (m *Data) CreateFaceFromLoop(indices []int) bool {
	if len(indices) < 3 {
		return false
	}
	for _, idx := range indices {
		if idx < 0 || idx >= len(m.Vertices) {
			return false
		}
	}
	m.Faces = append(m.Faces, Face{Indices: indices})
	m.RebuildEdges()
	m.RecalculateNormals()
	return true
}

// AutoGeneratePlanarUVs projects UVs based on face orientation
func (m *Data) AutoGeneratePlanarUVs() {
	for fi := range m.Faces {
		f := &m.Faces[fi]
		norm := f.Normal
		f.UVs = make([]rl.Vector2, len(f.Indices))

		absX := float32(math.Abs(float64(norm.X)))
		absY := float32(math.Abs(float64(norm.Y)))
		absZ := float32(math.Abs(float64(norm.Z)))

		for vi, idx := range f.Indices {
			p := m.Vertices[idx].Position
			var u, v float32
			if absX > absY && absX > absZ {
				u = p.Z
				v = p.Y
			} else if absY > absX && absY > absZ {
				u = p.X
				v = p.Z
			} else {
				u = p.X
				v = p.Y
			}
			u = u*0.5 + 0.5
			v = 1.0 - (v*0.5 + 0.5)
			f.UVs[vi] = rl.Vector2{X: u, Y: v}
			m.Vertices[idx].UV = f.UVs[vi]
		}
	}
}
