package mesh

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// TexturedPlane creates a 3D rectangular plane mesh with 0..1 UV coordinates.
// Counter-clockwise quad facing +Z (Front view). UV mapping matches the
// OpenGL convention (V=0 at image top): +Y (mesh top) -> V=0, -Y -> V=1,
// so summoned images render right-side up via the UV-mapped renderer.
func TexturedPlane(width, height float32) Data {
	hw := width * 0.5
	hh := height * 0.5
	verts := []Vertex{
		// 0: Bottom-Left
		{Position: rl.Vector3{X: -hw, Y: -hh, Z: 0}, Normal: rl.Vector3{Z: 1}, UV: rl.Vector2{X: 0, Y: 1}},
		// 1: Bottom-Right
		{Position: rl.Vector3{X: hw, Y: -hh, Z: 0}, Normal: rl.Vector3{Z: 1}, UV: rl.Vector2{X: 1, Y: 1}},
		// 2: Top-Right
		{Position: rl.Vector3{X: hw, Y: hh, Z: 0}, Normal: rl.Vector3{Z: 1}, UV: rl.Vector2{X: 1, Y: 0}},
		// 3: Top-Left
		{Position: rl.Vector3{X: -hw, Y: hh, Z: 0}, Normal: rl.Vector3{Z: 1}, UV: rl.Vector2{X: 0, Y: 0}},
	}
	quadUVs := []rl.Vector2{
		{X: 0, Y: 1}, // Bottom-Left
		{X: 1, Y: 1}, // Bottom-Right
		{X: 1, Y: 0}, // Top-Right
		{X: 0, Y: 0}, // Top-Left
	}
	faces := []Face{
		{Indices: []int{0, 1, 2, 3}, UVs: quadUVs, Normal: rl.Vector3{Z: 1}},
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Box(width, height, depth float32) Data {
	hx, hy, hz := width/2, height/2, depth/2
	verts := []Vertex{
		{Position: rl.Vector3{X: -hx, Y: -hy, Z: hz}, UV: rl.Vector2{X: 0, Y: 0}},
		{Position: rl.Vector3{X: hx, Y: -hy, Z: hz}, UV: rl.Vector2{X: 1, Y: 0}},
		{Position: rl.Vector3{X: hx, Y: hy, Z: hz}, UV: rl.Vector2{X: 1, Y: 1}},
		{Position: rl.Vector3{X: -hx, Y: hy, Z: hz}, UV: rl.Vector2{X: 0, Y: 1}},
		{Position: rl.Vector3{X: -hx, Y: -hy, Z: -hz}, UV: rl.Vector2{X: 1, Y: 0}},
		{Position: rl.Vector3{X: hx, Y: -hy, Z: -hz}, UV: rl.Vector2{X: 0, Y: 0}},
		{Position: rl.Vector3{X: hx, Y: hy, Z: -hz}, UV: rl.Vector2{X: 0, Y: 1}},
		{Position: rl.Vector3{X: -hx, Y: hy, Z: -hz}, UV: rl.Vector2{X: 1, Y: 1}},
	}
	quadUVs := []rl.Vector2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	faces := []Face{
		{Indices: []int{0, 1, 2, 3}, UVs: quadUVs},
		{Indices: []int{5, 4, 7, 6}, UVs: quadUVs},
		{Indices: []int{4, 0, 3, 7}, UVs: quadUVs},
		{Indices: []int{1, 5, 6, 2}, UVs: quadUVs},
		{Indices: []int{3, 2, 6, 7}, UVs: quadUVs},
		{Indices: []int{4, 5, 1, 0}, UVs: quadUVs},
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Cube(size float32) Data {
	hs := size / 2
	verts := []Vertex{
		{Position: rl.Vector3{X: -hs, Y: -hs, Z: hs}, UV: rl.Vector2{X: 0, Y: 0}},
		{Position: rl.Vector3{X: hs, Y: -hs, Z: hs}, UV: rl.Vector2{X: 1, Y: 0}},
		{Position: rl.Vector3{X: hs, Y: hs, Z: hs}, UV: rl.Vector2{X: 1, Y: 1}},
		{Position: rl.Vector3{X: -hs, Y: hs, Z: hs}, UV: rl.Vector2{X: 0, Y: 1}},
		{Position: rl.Vector3{X: -hs, Y: -hs, Z: -hs}, UV: rl.Vector2{X: 1, Y: 0}},
		{Position: rl.Vector3{X: hs, Y: -hs, Z: -hs}, UV: rl.Vector2{X: 0, Y: 0}},
		{Position: rl.Vector3{X: hs, Y: hs, Z: -hs}, UV: rl.Vector2{X: 0, Y: 1}},
		{Position: rl.Vector3{X: -hs, Y: hs, Z: -hs}, UV: rl.Vector2{X: 1, Y: 1}},
	}
	quadUVs := []rl.Vector2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	faces := []Face{
		{Indices: []int{0, 1, 2, 3}, UVs: quadUVs},
		{Indices: []int{5, 4, 7, 6}, UVs: quadUVs},
		{Indices: []int{4, 0, 3, 7}, UVs: quadUVs},
		{Indices: []int{1, 5, 6, 2}, UVs: quadUVs},
		{Indices: []int{3, 2, 6, 7}, UVs: quadUVs},
		{Indices: []int{4, 5, 1, 0}, UVs: quadUVs},
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Plane(size float32) Data {
	hs := size / 2
	verts := []Vertex{
		{Position: rl.Vector3{X: -hs, Y: 0, Z: -hs}, UV: rl.Vector2{X: 0, Y: 0}},
		{Position: rl.Vector3{X: hs, Y: 0, Z: -hs}, UV: rl.Vector2{X: 1, Y: 0}},
		{Position: rl.Vector3{X: hs, Y: 0, Z: hs}, UV: rl.Vector2{X: 1, Y: 1}},
		{Position: rl.Vector3{X: -hs, Y: 0, Z: hs}, UV: rl.Vector2{X: 0, Y: 1}},
	}
	m := Data{Vertices: verts, Faces: []Face{{Indices: []int{0, 1, 2, 3}}}}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func UVSphere(radius float32, rings, segments int) Data {
	if rings < 2 {
		rings = 2
	}
	if segments < 3 {
		segments = 3
	}
	var verts []Vertex
	verts = append(verts, Vertex{Position: rl.Vector3{X: 0, Y: radius, Z: 0}, UV: rl.Vector2{X: 0.5, Y: 1}})
	for r := 1; r < rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		v := 1.0 - float32(r)/float32(rings)
		y := radius * float32(math.Cos(phi))
		ringR := radius * float32(math.Sin(phi))
		for s := 0; s < segments; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segments)
			u := float32(s) / float32(segments)
			x := ringR * float32(math.Cos(theta))
			z := ringR * float32(math.Sin(theta))
			verts = append(verts, Vertex{Position: rl.Vector3{X: x, Y: y, Z: z}, UV: rl.Vector2{X: u, Y: v}})
		}
	}
	botIdx := len(verts)
	verts = append(verts, Vertex{Position: rl.Vector3{X: 0, Y: -radius, Z: 0}, UV: rl.Vector2{X: 0.5, Y: 0}})
	var faces []Face
	for s := 0; s < segments; s++ {
		next := (s + 1) % segments
		faces = append(faces, Face{Indices: []int{0, 1 + next, 1 + s}})
	}
	for r := 0; r < rings-2; r++ {
		r1 := 1 + r*segments
		r2 := 1 + (r+1)*segments
		for s := 0; s < segments; s++ {
			next := (s + 1) % segments
			faces = append(faces, Face{Indices: []int{r1 + s, r1 + next, r2 + next, r2 + s}})
		}
	}
	last := 1 + (rings-2)*segments
	for s := 0; s < segments; s++ {
		next := (s + 1) % segments
		faces = append(faces, Face{Indices: []int{botIdx, last + s, last + next}})
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Circle(radius float32, segments int) Data {
	if segments < 3 {
		segments = 3
	}
	var verts []Vertex
	verts = append(verts, Vertex{Position: rl.Vector3{Y: 0}, UV: rl.Vector2{X: 0.5, Y: 0.5}})
	for s := 0; s < segments; s++ {
		theta := 2 * math.Pi * float64(s) / float64(segments)
		x := radius * float32(math.Cos(theta))
		z := radius * float32(math.Sin(theta))
		u := float32(math.Cos(theta))*0.5 + 0.5
		vv := float32(math.Sin(theta))*0.5 + 0.5
		verts = append(verts, Vertex{Position: rl.Vector3{X: x, Y: 0, Z: z}, UV: rl.Vector2{X: u, Y: vv}})
	}
	var faces []Face
	for s := 0; s < segments; s++ {
		next := (s + 1) % segments
		faces = append(faces, Face{Indices: []int{0, 1 + s, 1 + next}})
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Cylinder(radius, height float32, segments int) Data {
	if segments < 3 {
		segments = 3
	}
	hh := height / 2
	var verts []Vertex
	topCenter := len(verts)
	verts = append(verts, Vertex{Position: rl.Vector3{Y: hh}, UV: rl.Vector2{X: 0.5, Y: 1}})
	botCenter := len(verts)
	verts = append(verts, Vertex{Position: rl.Vector3{Y: -hh}, UV: rl.Vector2{X: 0.5, Y: 0}})
	topRingStart := len(verts)
	for s := 0; s < segments; s++ {
		theta := 2 * math.Pi * float64(s) / float64(segments)
		x := radius * float32(math.Cos(theta))
		z := radius * float32(math.Sin(theta))
		u := float32(s) / float32(segments)
		verts = append(verts, Vertex{Position: rl.Vector3{X: x, Y: hh, Z: z}, UV: rl.Vector2{X: u, Y: 1}})
	}
	botRingStart := len(verts)
	for s := 0; s < segments; s++ {
		theta := 2 * math.Pi * float64(s) / float64(segments)
		x := radius * float32(math.Cos(theta))
		z := radius * float32(math.Sin(theta))
		u := float32(s) / float32(segments)
		verts = append(verts, Vertex{Position: rl.Vector3{X: x, Y: -hh, Z: z}, UV: rl.Vector2{X: u, Y: 0}})
	}
	var faces []Face
	for s := 0; s < segments; s++ {
		next := (s + 1) % segments
		faces = append(faces, Face{Indices: []int{topCenter, topRingStart + next, topRingStart + s}})
		faces = append(faces, Face{Indices: []int{botCenter, botRingStart + s, botRingStart + next}})
		faces = append(faces, Face{Indices: []int{topRingStart + s, topRingStart + next, botRingStart + next, botRingStart + s}})
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Cone(radius, height float32, segments int) Data {
	if segments < 3 {
		segments = 3
	}
	hh := height / 2
	var verts []Vertex
	tipIdx := 0
	verts = append(verts, Vertex{Position: rl.Vector3{Y: hh}, UV: rl.Vector2{X: 0.5, Y: 1}})
	botCenter := len(verts)
	verts = append(verts, Vertex{Position: rl.Vector3{Y: -hh}, UV: rl.Vector2{X: 0.5, Y: 0}})
	botRingStart := len(verts)
	for s := 0; s < segments; s++ {
		theta := 2 * math.Pi * float64(s) / float64(segments)
		x := radius * float32(math.Cos(theta))
		z := radius * float32(math.Sin(theta))
		u := float32(s) / float32(segments)
		verts = append(verts, Vertex{Position: rl.Vector3{X: x, Y: -hh, Z: z}, UV: rl.Vector2{X: u, Y: 0}})
	}
	var faces []Face
	for s := 0; s < segments; s++ {
		next := (s + 1) % segments
		faces = append(faces, Face{Indices: []int{tipIdx, botRingStart + s, botRingStart + next}})
		faces = append(faces, Face{Indices: []int{botCenter, botRingStart + next, botRingStart + s}})
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}

func Torus(majorRadius, minorRadius float32, majorSeg, minorSeg int) Data {
	if majorSeg < 3 {
		majorSeg = 3
	}
	if minorSeg < 3 {
		minorSeg = 3
	}
	var verts []Vertex
	var faces []Face
	for i := 0; i < majorSeg; i++ {
		u := float32(i) / float32(majorSeg)
		theta := 2 * math.Pi * float64(i) / float64(majorSeg)
		cosT := float32(math.Cos(theta))
		sinT := float32(math.Sin(theta))
		for j := 0; j < minorSeg; j++ {
			v := float32(j) / float32(minorSeg)
			phi := 2 * math.Pi * float64(j) / float64(minorSeg)
			cosP := float32(math.Cos(phi))
			sinP := float32(math.Sin(phi))
			x := (majorRadius + minorRadius*cosP) * cosT
			y := minorRadius * sinP
			z := (majorRadius + minorRadius*cosP) * sinT
			verts = append(verts, Vertex{Position: rl.Vector3{X: x, Y: y, Z: z}, UV: rl.Vector2{X: u, Y: v}})
		}
	}
	for i := 0; i < majorSeg; i++ {
		nextI := (i + 1) % majorSeg
		for j := 0; j < minorSeg; j++ {
			nextJ := (j + 1) % minorSeg
			v00 := i*minorSeg + j
			v01 := i*minorSeg + nextJ
			v10 := nextI*minorSeg + j
			v11 := nextI*minorSeg + nextJ
			faces = append(faces, Face{Indices: []int{v00, v10, v11, v01}})
		}
	}
	m := Data{Vertices: verts, Faces: faces}
	m.RebuildEdges()
	m.RecalculateNormals()
	return m
}
