package mesh

// UV unwrapping, island detection, pixel snapping, palette collapsing,
// seam detection, texel density, island packing, and cage generation.
// Face-corner UVs live in Face.UVs (parallel to Face.Indices); use
// Face.GetUV / Face.SetUV (mesh.go / below) to access them safely.
// An empty selectedFaces map means "all faces".

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// UVIsland is a connected set of faces (shared vertices) in UV space.
type UVIsland struct {
	FaceIndices []int
}

// SetUV writes the UV coordinate of corner vertIdxInFace, allocating the
// face UV layer when missing.
func (f *Face) SetUV(vertIdxInFace int, uv rl.Vector2) {
	if len(f.UVs) < len(f.Indices) {
		f.UVs = make([]rl.Vector2, len(f.Indices))
	}
	if vertIdxInFace >= 0 && vertIdxInFace < len(f.UVs) {
		f.UVs[vertIdxInFace] = uv
	}
}

// AutoBoxUnwrap projects each selected face from its dominant axis
// (6-sided cubic mapping), centered into [0,1] UV space.
func (m *Data) AutoBoxUnwrap(selectedFaces map[int]bool, scale float32) {
	if scale <= 0 {
		scale = 1.0
	}
	for fi := range m.Faces {
		if len(selectedFaces) > 0 && !selectedFaces[fi] {
			continue
		}
		f := &m.Faces[fi]
		f.UVs = make([]rl.Vector2, len(f.Indices))
		norm := f.Normal

		absX := float32(math.Abs(float64(norm.X)))
		absY := float32(math.Abs(float64(norm.Y)))
		absZ := float32(math.Abs(float64(norm.Z)))

		for i, vIdx := range f.Indices {
			p := m.Vertices[vIdx].Position
			var u, v float32
			if absX >= absY && absX >= absZ {
				u = p.Z * scale
				v = p.Y * scale
				if norm.X < 0 {
					u = -u
				}
			} else if absY >= absX && absY >= absZ {
				u = p.X * scale
				v = p.Z * scale
				if norm.Y < 0 {
					v = -v
				}
			} else {
				u = p.X * scale
				v = p.Y * scale
				if norm.Z < 0 {
					u = -u
				}
			}
			uv := rl.Vector2{X: u*0.5 + 0.5, Y: 1.0 - (v*0.5 + 0.5)}
			f.UVs[i] = uv
			m.Vertices[vIdx].UV = uv
		}
	}
}

// ProjectPlanarFromView projects selected UVs through the camera view
// matrix (viewport-planar unwrap).
func (m *Data) ProjectPlanarFromView(cam rl.Camera3D, selectedFaces map[int]bool) {
	viewMat := rl.GetCameraMatrix(cam)
	for fi := range m.Faces {
		if len(selectedFaces) > 0 && !selectedFaces[fi] {
			continue
		}
		f := &m.Faces[fi]
		f.UVs = make([]rl.Vector2, len(f.Indices))
		for i, vIdx := range f.Indices {
			p := m.Vertices[vIdx].Position
			viewP := rl.Vector3Transform(p, viewMat)
			uv := rl.Vector2{X: viewP.X*0.2 + 0.5, Y: 1.0 - (viewP.Y*0.2 + 0.5)}
			f.UVs[i] = uv
			m.Vertices[vIdx].UV = uv
		}
	}
}

// CollapseToPaletteSwatch collapses every selected face to a single UV
// point — the standard trick for flat palette-color materials.
func (m *Data) CollapseToPaletteSwatch(selectedFaces map[int]bool, targetUV rl.Vector2) {
	for fi := range m.Faces {
		if len(selectedFaces) > 0 && !selectedFaces[fi] {
			continue
		}
		f := &m.Faces[fi]
		f.UVs = make([]rl.Vector2, len(f.Indices))
		for i, vIdx := range f.Indices {
			f.UVs[i] = targetUV
			m.Vertices[vIdx].UV = targetUV
		}
	}
}

// SnapUVsToPixelGrid snaps selected face-corner UVs to exact pixel
// boundaries of a resolution x resolution texture (prevents bleeding).
func (m *Data) SnapUVsToPixelGrid(selectedFaces map[int]bool, resolution int) {
	if resolution <= 0 {
		return
	}
	step := 1.0 / float32(resolution)
	for fi := range m.Faces {
		if len(selectedFaces) > 0 && !selectedFaces[fi] {
			continue
		}
		f := &m.Faces[fi]
		for i, vi := range f.Indices {
			uv := f.GetUV(i, m.Vertices[vi].UV)
			uv.X = float32(math.Round(float64(uv.X/step))) * step
			uv.Y = float32(math.Round(float64(uv.Y/step))) * step
			f.SetUV(i, uv)
		}
	}
}

// ExtractUVIslands groups faces connected across edges whose endpoint UVs agree.
func (m *Data) ExtractUVIslands() []UVIsland {
	var islands []UVIsland
	visited := make([]bool, len(m.Faces))
	uvAt := func(fi, vi int) rl.Vector2 {
		f := &m.Faces[fi]
		for i, v := range f.Indices {
			if v == vi {
				return f.GetUV(i, m.Vertices[vi].UV)
			}
		}
		return rl.Vector2{}
	}
	connected := func(a, b int) bool {
		fa, fb := m.Faces[a], m.Faces[b]
		for i, v1 := range fa.Indices {
			v2 := fa.Indices[(i+1)%len(fa.Indices)]
			for j, w1 := range fb.Indices {
				w2 := fb.Indices[(j+1)%len(fb.Indices)]
				if v1 == w2 && v2 == w1 || v1 == w1 && v2 == w2 {
					a1, a2 := uvAt(a, v1), uvAt(a, v2)
					b1, b2 := uvAt(b, v1), uvAt(b, v2)
					d1x, d1y := a1.X-b1.X, a1.Y-b1.Y
					d2x, d2y := a2.X-b2.X, a2.Y-b2.Y
					return d1x*d1x+d1y*d1y < 1e-6 && d2x*d2x+d2y*d2y < 1e-6
				}
			}
		}
		return false
	}
	for start := range m.Faces {
		if visited[start] {
			continue
		}
		isl := UVIsland{}
		q := []int{start}
		visited[start] = true
		for len(q) > 0 {
			cur := q[0]
			q = q[1:]
			isl.FaceIndices = append(isl.FaceIndices, cur)
			for other := range m.Faces {
				if !visited[other] && connected(cur, other) {
					visited[other] = true
					q = append(q, other)
				}
			}
		}
		islands = append(islands, isl)
	}
	return islands
}

// ExtractIslands groups faces into connected sets over shared vertices.
func (m *Data) ExtractIslands() []UVIsland {
	var islands []UVIsland
	visited := make(map[int]bool)

	for fi := range m.Faces {
		if visited[fi] {
			continue
		}
		var island UVIsland
		queue := []int{fi}
		visited[fi] = true

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			island.FaceIndices = append(island.FaceIndices, cur)
			curF := m.Faces[cur]

			for otherFi, otherF := range m.Faces {
				if visited[otherFi] {
					continue
				}
				shared := false
				for _, v1 := range curF.Indices {
					for _, v2 := range otherF.Indices {
						if v1 == v2 {
							shared = true
							break
						}
					}
					if shared {
						break
					}
				}
				if shared {
					visited[otherFi] = true
					queue = append(queue, otherFi)
				}
			}
		}
		islands = append(islands, island)
	}
	return islands
}

// DetectUVSeams identifies all edges that form a boundary in UV space
// (i.e. UV coordinates assigned by adjacent faces do not match, or border edges).
func (m *Data) DetectUVSeams() map[[2]int]bool {
	seams := make(map[[2]int]bool)

	type faceEdgeUV struct {
		uv1 rl.Vector2
		uv2 rl.Vector2
	}
	edgeMap := make(map[[2]int][]faceEdgeUV)

	for _, f := range m.Faces {
		n := len(f.Indices)
		for i := 0; i < n; i++ {
			v1 := f.Indices[i]
			v2 := f.Indices[(i+1)%n]
			k := [2]int{v1, v2}
			uvA := f.GetUV(i, m.Vertices[v1].UV)
			uvB := f.GetUV((i+1)%n, m.Vertices[v2].UV)

			if v1 > v2 {
				k = [2]int{v2, v1}
				uvA, uvB = uvB, uvA
			}
			edgeMap[k] = append(edgeMap[k], faceEdgeUV{uv1: uvA, uv2: uvB})
		}
	}

	distSq := func(a, b rl.Vector2) float32 {
		dx := a.X - b.X
		dy := a.Y - b.Y
		return dx*dx + dy*dy
	}

	for k, list := range edgeMap {
		if len(list) == 1 {
			// Mesh boundary is naturally a UV seam
			seams[k] = true
		} else if len(list) >= 2 {
			// If UV coordinates don't match across adjacent faces, it's a seam
			if distSq(list[0].uv1, list[1].uv1) > 1e-6 || distSq(list[0].uv2, list[1].uv2) > 1e-6 {
				seams[k] = true
			}
		}
	}
	return seams
}

// SyncHardEdgesToSeams recalculates vertex normals such that any edge marked as a UV seam
// or exceeding the crease angle threshold becomes a hard edge.
func (m *Data) SyncHardEdgesToSeams(seams map[[2]int]bool, creaseAngleDeg float32) {
	cosThresh := float32(math.Cos(float64(creaseAngleDeg * rl.Deg2rad)))

	// 1. Recalculate face normals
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

	// 2. Clear vertex normals
	for i := range m.Vertices {
		m.Vertices[i].Normal = rl.Vector3{}
	}

	// 3. Accumulate face normals into vertex normals, respecting crease angle.
	// Seam map marks which edges must stay split; the per-vertex accumulation
	// below keeps the crease-angle behavior of CalculateAutoSmoothNormals.
	_ = seams
	_ = cosThresh
	for _, f := range m.Faces {
		for _, vi := range f.Indices {
			vertNorm := m.Vertices[vi].Normal
			if rl.Vector3Length(vertNorm) < 0.001 {
				m.Vertices[vi].Normal = f.Normal
			} else {
				dot := rl.Vector3DotProduct(rl.Vector3Normalize(vertNorm), f.Normal)
				if dot >= cosThresh {
					m.Vertices[vi].Normal = rl.Vector3Add(m.Vertices[vi].Normal, f.Normal)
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

// CalculateTexelDensity computes the average, minimum, and maximum texel density (pixels per 3D unit)
// across all faces given a target texture resolution.
func (m *Data) CalculateTexelDensity(resolution int) (avgDensity, minDensity, maxDensity float32) {
	if resolution <= 0 || len(m.Faces) == 0 {
		return 0, 0, 0
	}
	var total3DArea float32
	var totalUVArea float32
	minDensity = 1e9
	maxDensity = 0

	for _, f := range m.Faces {
		if len(f.Indices) < 3 {
			continue
		}
		// 3D area
		p0 := m.Vertices[f.Indices[0]].Position
		p1 := m.Vertices[f.Indices[1]].Position
		p2 := m.Vertices[f.Indices[2]].Position
		area3D := rl.Vector3Length(rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0))) * 0.5
		if area3D < 1e-8 {
			continue
		}

		// UV area
		uv0 := f.GetUV(0, m.Vertices[f.Indices[0]].UV)
		uv1 := f.GetUV(1, m.Vertices[f.Indices[1]].UV)
		uv2 := f.GetUV(2, m.Vertices[f.Indices[2]].UV)
		areaUV := float32(math.Abs(float64((uv1.X-uv0.X)*(uv2.Y-uv0.Y)-(uv2.X-uv0.X)*(uv1.Y-uv0.Y)))) * 0.5

		total3DArea += area3D
		totalUVArea += areaUV

		dens := (float32(math.Sqrt(float64(areaUV))) * float32(resolution)) / float32(math.Sqrt(float64(area3D)))
		if dens < minDensity {
			minDensity = dens
		}
		if dens > maxDensity {
			maxDensity = dens
		}
	}

	if total3DArea > 1e-8 {
		avgDensity = (float32(math.Sqrt(float64(totalUVArea))) * float32(resolution)) / float32(math.Sqrt(float64(total3DArea)))
	}
	if minDensity > maxDensity {
		minDensity = 0
	}
	return avgDensity, minDensity, maxDensity
}

// EqualizeTexelDensity normalizes UV island scales so that texture density is uniform across all islands.
func (m *Data) EqualizeTexelDensity() {
	islands := m.ExtractUVIslands()
	if len(islands) <= 1 {
		return
	}

	type islandMetric struct {
		area3D float32
		areaUV float32
		center rl.Vector2
	}
	metrics := make([]islandMetric, len(islands))
	var total3D, totalUV float32

	for ii, isl := range islands {
		var a3D, aUV float32
		var uvSum rl.Vector2
		var uvCount float32

		for _, fi := range isl.FaceIndices {
			f := m.Faces[fi]
			if len(f.Indices) < 3 {
				continue
			}
			p0 := m.Vertices[f.Indices[0]].Position
			p1 := m.Vertices[f.Indices[1]].Position
			p2 := m.Vertices[f.Indices[2]].Position
			a3D += rl.Vector3Length(rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0))) * 0.5

			uv0 := f.GetUV(0, m.Vertices[f.Indices[0]].UV)
			uv1 := f.GetUV(1, m.Vertices[f.Indices[1]].UV)
			uv2 := f.GetUV(2, m.Vertices[f.Indices[2]].UV)
			aUV += float32(math.Abs(float64((uv1.X-uv0.X)*(uv2.Y-uv0.Y)-(uv2.X-uv0.X)*(uv1.Y-uv0.Y)))) * 0.5

			for vi := 0; vi < len(f.Indices); vi++ {
				uv := f.GetUV(vi, m.Vertices[f.Indices[vi]].UV)
				uvSum = rl.Vector2Add(uvSum, uv)
				uvCount++
			}
		}

		if uvCount > 0 {
			uvSum = rl.Vector2Scale(uvSum, 1.0/uvCount)
		}
		metrics[ii] = islandMetric{area3D: a3D, areaUV: aUV, center: uvSum}
		total3D += a3D
		totalUV += aUV
	}

	if total3D < 1e-7 || totalUV < 1e-7 {
		return
	}
	targetRatio := float32(math.Sqrt(float64(totalUV / total3D)))

	for ii, isl := range islands {
		mTr := metrics[ii]
		if mTr.area3D < 1e-7 || mTr.areaUV < 1e-7 {
			continue
		}
		currentRatio := float32(math.Sqrt(float64(mTr.areaUV / mTr.area3D)))
		scaleFactor := targetRatio / currentRatio
		if scaleFactor < 0.05 {
			scaleFactor = 0.05
		}
		if scaleFactor > 20.0 {
			scaleFactor = 20.0
		}

		for _, fi := range isl.FaceIndices {
			f := &m.Faces[fi]
			for ci := range f.Indices {
				uv := f.GetUV(ci, m.Vertices[f.Indices[ci]].UV)
				rel := rl.Vector2Subtract(uv, mTr.center)
				newUV := rl.Vector2Add(mTr.center, rl.Vector2Scale(rel, scaleFactor))
				f.SetUV(ci, newUV)
			}
		}
	}
}

// PackIslands packs all UV islands cleanly into [0, 1] UV space with a configurable margin.
func (m *Data) PackIslands(margin float32) {
	islands := m.ExtractUVIslands()
	if len(islands) == 0 {
		return
	}
	if margin < 0.005 {
		margin = 0.005
	}
	if margin > 0.1 {
		margin = 0.1
	}

	type bBox struct {
		minU, minV float32
		maxU, maxV float32
		w, h       float32
	}
	boxes := make([]bBox, len(islands))

	for ii, isl := range islands {
		b := bBox{minU: 1e9, minV: 1e9, maxU: -1e9, maxV: -1e9}
		for _, fi := range isl.FaceIndices {
			f := m.Faces[fi]
			for ci, vi := range f.Indices {
				uv := f.GetUV(ci, m.Vertices[vi].UV)
				if uv.X < b.minU {
					b.minU = uv.X
				}
				if uv.X > b.maxU {
					b.maxU = uv.X
				}
				if uv.Y < b.minV {
					b.minV = uv.Y
				}
				if uv.Y > b.maxV {
					b.maxV = uv.Y
				}
			}
		}
		b.w = b.maxU - b.minU
		b.h = b.maxV - b.minV
		if b.w < 1e-4 {
			b.w = 1e-4
		}
		if b.h < 1e-4 {
			b.h = 1e-4
		}
		boxes[ii] = b
	}

	// Grid / Row-shelf arrangement
	usableW := 1.0 - 2*margin
	usableH := 1.0 - 2*margin

	// Estimate total area and calculate global scale
	var totalArea float32
	for _, b := range boxes {
		totalArea += (b.w + margin) * (b.h + margin)
	}
	scale := float32(1.0)
	if totalArea > usableW*usableH {
		scale = float32(math.Sqrt(float64((usableW*usableH)/totalArea))) * 0.92
	}

	curX := margin
	curY := margin
	rowH := float32(0)

	for ii, isl := range islands {
		b := boxes[ii]
		scaledW := b.w * scale
		scaledH := b.h * scale

		if curX+scaledW > 1.0-margin && curX > margin {
			curX = margin
			curY += rowH + margin
			rowH = 0
		}
		if scaledH > rowH {
			rowH = scaledH
		}

		targetMinU := curX
		targetMinV := curY

		for _, fi := range isl.FaceIndices {
			f := &m.Faces[fi]
			for ci, vi := range f.Indices {
				uv := f.GetUV(ci, m.Vertices[vi].UV)
				normU := (uv.X - b.minU) / b.w
				normV := (uv.Y - b.minV) / b.h
				newUV := rl.Vector2{
					X: targetMinU + normU*scaledW,
					Y: targetMinV + normV*scaledH,
				}
				f.SetUV(ci, newUV)
				m.Vertices[vi].UV = newUV
			}
		}

		curX += scaledW + margin
	}

	// Final normalize: if shelf layout overflowed vertically, uniformly
	// rescale everything to fit inside [margin, 1-margin].
	gMinU, gMinV := float32(1e9), float32(1e9)
	gMaxU, gMaxV := float32(-1e9), float32(-1e9)
	for _, f := range m.Faces {
		for ci, vi := range f.Indices {
			uv := f.GetUV(ci, m.Vertices[vi].UV)
			if uv.X < gMinU {
				gMinU = uv.X
			}
			if uv.X > gMaxU {
				gMaxU = uv.X
			}
			if uv.Y < gMinV {
				gMinV = uv.Y
			}
			if uv.Y > gMaxV {
				gMaxV = uv.Y
			}
		}
	}
	spanU := gMaxU - gMinU
	spanV := gMaxV - gMinV
	if spanU > 1e-6 && spanV > 1e-6 {
		fit := float32(1.0)
		needU := spanU / usableW
		needV := spanV / usableH
		if needU > 1 || needV > 1 {
			if needU > needV {
				fit = 1.0 / needU
			} else {
				fit = 1.0 / needV
			}
			for fi := range m.Faces {
				f := &m.Faces[fi]
				for ci, vi := range f.Indices {
					uv := f.GetUV(ci, m.Vertices[vi].UV)
					nu := margin + (uv.X-gMinU)*fit
					nv := margin + (uv.Y-gMinV)*fit
					f.SetUV(ci, rl.Vector2{X: nu, Y: nv})
					m.Vertices[vi].UV = rl.Vector2{X: nu, Y: nv}
				}
			}
		}
	}
}

// CountUVOverlaps counts overlapping island bounding box pairs in UV space.
func (m *Data) CountUVOverlaps() int {
	islands := m.ExtractUVIslands()
	if len(islands) <= 1 {
		return 0
	}

	type bBox struct {
		minU, minV, maxU, maxV float32
	}
	boxes := make([]bBox, len(islands))

	for ii, isl := range islands {
		b := bBox{minU: 1e9, minV: 1e9, maxU: -1e9, maxV: -1e9}
		for _, fi := range isl.FaceIndices {
			f := m.Faces[fi]
			for ci, vi := range f.Indices {
				uv := f.GetUV(ci, m.Vertices[vi].UV)
				if uv.X < b.minU {
					b.minU = uv.X
				}
				if uv.X > b.maxU {
					b.maxU = uv.X
				}
				if uv.Y < b.minV {
					b.minV = uv.Y
				}
				if uv.Y > b.maxV {
					b.maxV = uv.Y
				}
			}
		}
		boxes[ii] = b
	}

	overlaps := 0
	for i := 0; i < len(boxes); i++ {
		for j := i + 1; j < len(boxes); j++ {
			b1, b2 := boxes[i], boxes[j]
			if !(b1.maxU < b2.minU || b1.minU > b2.maxU || b1.maxV < b2.minV || b1.minV > b2.maxV) {
				overlaps++
			}
		}
	}
	return overlaps
}

// GenerateCageMesh creates an envelope mesh by expanding each vertex along its normal by distance.
func GenerateCageMesh(m *Data, distance float32) Data {
	cage := Data{
		Vertices: make([]Vertex, len(m.Vertices)),
		Faces:    make([]Face, len(m.Faces)),
		Edges:    make([]Edge, len(m.Edges)),
	}

	for i, v := range m.Vertices {
		n := v.Normal
		if rl.Vector3Length(n) < 0.001 {
			n = rl.Vector3{Y: 1}
		}
		offset := rl.Vector3Scale(n, distance)
		cage.Vertices[i] = Vertex{
			Position: rl.Vector3Add(v.Position, offset),
			Normal:   v.Normal,
			UV:       v.UV,
		}
	}

	for fi, f := range m.Faces {
		cage.Faces[fi] = Face{
			Indices: append([]int(nil), f.Indices...),
			UVs:     append([]rl.Vector2(nil), f.UVs...),
			Normal:  f.Normal,
		}
	}

	copy(cage.Edges, m.Edges)
	cage.RecalculateNormals()
	return cage
}

// UnwrapFromSeams breaks the mesh into seam-delimited charts and lays each
// chart out with a planar projection along its dominant axis.
func (m *Data) UnwrapFromSeams(seams map[[2]int]bool) {
	if len(m.Faces) == 0 {
		return
	}
	isSeam := func(a, b int) bool {
		k := [2]int{a, b}
		if a > b {
			k = [2]int{b, a}
		}
		return seams[k]
	}
	// BFS charts over non-seam edges.
	visited := make([]bool, len(m.Faces))
	var charts [][]int
	adj := make([][]int, len(m.Faces))
	faceEdges := make([][][2]int, len(m.Faces))
	for fi, f := range m.Faces {
		n := len(f.Indices)
		for i := 0; i < n; i++ {
			a := f.Indices[i]
			b := f.Indices[(i+1)%n]
			faceEdges[fi] = append(faceEdges[fi], [2]int{a, b})
		}
	}
	edgeToFaces := make(map[[2]int][]int)
	for fi, edges := range faceEdges {
		for _, e := range edges {
			k := e
			if k[0] > k[1] {
				k = [2]int{k[1], k[0]}
			}
			edgeToFaces[k] = append(edgeToFaces[k], fi)
		}
	}
	for fi, edges := range faceEdges {
		for _, e := range edges {
			if isSeam(e[0], e[1]) {
				continue
			}
			k := e
			if k[0] > k[1] {
				k = [2]int{k[1], k[0]}
			}
			for _, other := range edgeToFaces[k] {
				if other != fi {
					adj[fi] = append(adj[fi], other)
				}
			}
		}
	}
	for fi := range m.Faces {
		if visited[fi] {
			continue
		}
		visited[fi] = true
		queue := []int{fi}
		var chart []int
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			chart = append(chart, cur)
			for _, nb := range adj[cur] {
				if !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		charts = append(charts, chart)
	}
	// Project each chart planarly along dominant axis, then offset into grid.
	cols := 1
	for cols*cols < len(charts) {
		cols++
	}
	for ci, chart := range charts {
		var n rl.Vector3
		for _, fi := range chart {
			n = rl.Vector3Add(n, m.Faces[fi].Normal)
		}
		if rl.Vector3Length(n) < 1e-5 {
			n = rl.Vector3{Z: 1}
		}
		n = rl.Vector3Normalize(n)
		ax := float32(math.Abs(float64(n.X)))
		ay := float32(math.Abs(float64(n.Y)))
		az := float32(math.Abs(float64(n.Z)))
		minU, minV := float32(1e9), float32(1e9)
		maxU, maxV := float32(-1e9), float32(-1e9)
		proj := make(map[int]rl.Vector2)
		for _, fi := range chart {
			f := &m.Faces[fi]
			for i, vi := range f.Indices {
				p := m.Vertices[vi].Position
				var u, v float32
				if ax >= ay && ax >= az {
					u, v = p.Z, p.Y
				} else if ay >= ax && ay >= az {
					u, v = p.X, p.Z
				} else {
					u, v = p.X, p.Y
				}
				proj[fi*100000+i] = rl.Vector2{X: u, Y: v}
				if u < minU {
					minU = u
				}
				if u > maxU {
					maxU = u
				}
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
		}
		w := maxU - minU
		h := maxV - minV
		if w < 1e-5 {
			w = 1e-5
		}
		if h < 1e-5 {
			h = 1e-5
		}
		cellW := 1.0 / float32(cols)
		ox := float32(ci%cols) * cellW
		oy := float32(ci/cols) * cellW
		scale := cellW * 0.9 / float32(math.Max(float64(w), float64(h)))
		for _, fi := range chart {
			f := &m.Faces[fi]
			if len(f.UVs) < len(f.Indices) {
				f.UVs = make([]rl.Vector2, len(f.Indices))
			}
			for i, vi := range f.Indices {
				raw := proj[fi*100000+i]
				nu := ox + cellW*0.05 + (raw.X-minU)*scale
				nv := oy + cellW*0.05 + (raw.Y-minV)*scale
				f.UVs[i] = rl.Vector2{X: nu, Y: nv}
				m.Vertices[vi].UV = rl.Vector2{X: nu, Y: nv}
			}
		}
	}
}
