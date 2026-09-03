package mesh

// Regression tests for the UV unwrap engine: box unwrap coverage,
// palette collapse, pixel snapping, and island extraction.

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestAutoBoxUnwrapCube(t *testing.T) {
	m := Cube(2)
	m.AutoBoxUnwrap(nil, 1.0)
	for fi, f := range m.Faces {
		if len(f.UVs) != len(f.Indices) {
			t.Fatalf("face %d: want %d UVs, got %d", fi, len(f.Indices), len(f.UVs))
		}
		for i, uv := range f.UVs {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Errorf("face %d corner %d: UV %v outside [0,1]", fi, i, uv)
			}
		}
	}
	// Selected-only subset leaves other faces untouched.
	m2 := Cube(2)
	origUV := append([]rl.Vector2(nil), m2.Faces[1].UVs...)
	m2.AutoBoxUnwrap(map[int]bool{0: true}, 1.0)
	if len(m2.Faces[0].UVs) != len(m2.Faces[0].Indices) {
		t.Errorf("selected face must be unwrapped")
	}
	for i, uv := range m2.Faces[1].UVs {
		if uv != origUV[i] {
			t.Errorf("unselected face UV %d changed: %v -> %v", i, origUV[i], uv)
		}
	}
}

func TestCollapseToPaletteSwatch(t *testing.T) {
	m := Cube(2)
	target := rl.Vector2{X: 0.125, Y: 0.125}
	origUV := append([]rl.Vector2(nil), m.Faces[3].UVs...)
	m.CollapseToPaletteSwatch(map[int]bool{2: true}, target)
	for i, uv := range m.Faces[2].UVs {
		if uv != target {
			t.Errorf("corner %d: want %v, got %v", i, target, uv)
		}
	}
	for i, uv := range m.Faces[3].UVs {
		if uv != origUV[i] {
			t.Errorf("unselected face UV %d changed", i)
		}
	}
}

func TestSnapUVsToPixelGrid(t *testing.T) {
	m := Cube(2)
	m.Faces[0].UVs = []rl.Vector2{{X: 0.1, Y: 0.9}, {X: 0.4, Y: 0.6}, {X: 0.7, Y: 0.3}, {X: 0.9, Y: 0.12}}
	m.SnapUVsToPixelGrid(map[int]bool{0: true}, 16)
	for i, uv := range m.Faces[0].UVs {
		// 1/16 = 0.0625; values must land on exact multiples.
		if uv.X*16 != float32(int(uv.X*16)) || uv.Y*16 != float32(int(uv.Y*16)) {
			t.Errorf("corner %d: %v not on 16-grid", i, uv)
		}
	}
	m.SnapUVsToPixelGrid(nil, 0) // resolution <= 0 is a no-op, must not crash
}

func TestExtractIslands(t *testing.T) {
	m := Cube(2)
	islands := m.ExtractIslands()
	if len(islands) != 1 {
		t.Fatalf("cube must be a single island, got %d", len(islands))
	}
	if len(islands[0].FaceIndices) != 6 {
		t.Errorf("cube island must hold 6 faces, got %d", len(islands[0].FaceIndices))
	}

	// Two disconnected quads -> two islands.
	var d Data
	d.Vertices = []Vertex{
		{Position: rl.Vector3{X: 0, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 1, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 1, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 0, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 5, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 6, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 6, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 5, Y: 1, Z: 0}},
	}
	d.Faces = []Face{{Indices: []int{0, 1, 2, 3}}, {Indices: []int{4, 5, 6, 7}}}
	if islands := d.ExtractIslands(); len(islands) != 2 {
		t.Errorf("disconnected quads must yield 2 islands, got %d", len(islands))
	}
}

func TestFaceSetUV(t *testing.T) {
	var f Face
	f.Indices = []int{0, 1, 2}
	f.SetUV(1, rl.Vector2{X: 0.5, Y: 0.5})
	if len(f.UVs) != 3 {
		t.Fatalf("SetUV must allocate UV layer, got %d", len(f.UVs))
	}
	if f.UVs[1].X != 0.5 || f.UVs[1].Y != 0.5 {
		t.Errorf("SetUV value lost: %v", f.UVs[1])
	}
	f.SetUV(9, rl.Vector2{X: 1, Y: 1}) // out of range: no-op, no crash
}

func TestDetectUVSeams(t *testing.T) {
	m := Cube(2)
	m.AutoBoxUnwrap(nil, 1.0)
	seams := m.DetectUVSeams()
	// Cube box unwrap assigns per-face UVs; shared edges should read as seams.
	if len(seams) == 0 {
		t.Errorf("expected seams on box-unwrapped cube, got 0")
	}
}

func TestCalculateTexelDensity(t *testing.T) {
	m := Cube(2)
	m.AutoBoxUnwrap(nil, 1.0)
	avg, minD, maxD := m.CalculateTexelDensity(1024)
	if avg <= 0 {
		t.Errorf("avg density must be > 0, got %v", avg)
	}
	if minD <= 0 || maxD < minD {
		t.Errorf("invalid min/max density: %v / %v", minD, maxD)
	}
	if _, _, _ = m.CalculateTexelDensity(0); true {
		// resolution <= 0 is a no-op returning zeros
		a, _, _ := m.CalculateTexelDensity(0)
		if a != 0 {
			t.Errorf("zero resolution must yield 0 density, got %v", a)
		}
	}
}

func TestEqualizeAndPack(t *testing.T) {
	var m Data
	m.Vertices = []Vertex{
		{Position: rl.Vector3{X: 0, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 1, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 1, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 0, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 5, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 6, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 6, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 5, Y: 1, Z: 0}},
	}
	m.Faces = []Face{
		{Indices: []int{0, 1, 2, 3}, UVs: []rl.Vector2{{X: 0, Y: 0}, {X: 2, Y: 0}, {X: 2, Y: 2}, {X: 0, Y: 2}}},
		{Indices: []int{4, 5, 6, 7}, UVs: []rl.Vector2{{X: 0, Y: 0}, {X: 0.1, Y: 0}, {X: 0.1, Y: 0.1}, {X: 0, Y: 0.1}}},
	}
	m.RebuildEdges()
	m.EqualizeTexelDensity() // must not crash; both islands rescaled toward uniform ratio
	m.PackIslands(0.02)
	for fi, f := range m.Faces {
		for i, uv := range f.UVs {
			if uv.X < -1e-4 || uv.X > 1+1e-4 || uv.Y < -1e-4 || uv.Y > 1+1e-4 {
				t.Errorf("face %d corner %d packed outside [0,1]: %v", fi, i, uv)
			}
		}
	}
	if n := m.CountUVOverlaps(); n != 0 {
		t.Errorf("packed islands must not overlap, got %d", n)
	}
}

func TestGenerateCageMesh(t *testing.T) {
	m := Cube(2)
	m.RecalculateNormals()
	cage := GenerateCageMesh(&m, 0.1)
	if len(cage.Vertices) != len(m.Vertices) || len(cage.Faces) != len(m.Faces) {
		t.Fatalf("cage must mirror mesh topology, got %d verts / %d faces", len(cage.Vertices), len(cage.Faces))
	}
	// Cage verts must be offset outward along normals.
	for i := range m.Vertices {
		dx := cage.Vertices[i].Position.X - m.Vertices[i].Position.X
		dy := cage.Vertices[i].Position.Y - m.Vertices[i].Position.Y
		dz := cage.Vertices[i].Position.Z - m.Vertices[i].Position.Z
		if dx*dx+dy*dy+dz*dz < 1e-8 {
			t.Errorf("cage vertex %d not offset from source", i)
			break
		}
	}
}

func TestUnwrapFromSeams(t *testing.T) {
	m := Cube(2)
	m.UnwrapFromSeams(map[[2]int]bool{})
	for fi, f := range m.Faces {
		if len(f.UVs) != len(f.Indices) {
			t.Fatalf("face %d: want %d UVs, got %d", fi, len(f.Indices), len(f.UVs))
		}
		for i, uv := range f.UVs {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Errorf("face %d corner %d: UV %v outside [0,1]", fi, i, uv)
			}
		}
	}
}
