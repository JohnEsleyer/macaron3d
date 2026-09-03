package mesh

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestDiagnoseMeshCube(t *testing.T) {
	m := Cube(2)
	d := DiagnoseMesh(&m)
	if d.VertCount != 8 || d.FaceCount != 6 {
		t.Fatalf("unexpected cube diagnostics: %+v", d)
	}
	if d.QuadCount != 6 || d.TriCount != 0 || d.NgonCount != 0 {
		t.Errorf("cube should have 6 quads, got: %+v", d)
	}
	if d.NonManifoldEdgeCount != 0 {
		t.Errorf("cube should be manifold, got %d non-manifold edges", d.NonManifoldEdgeCount)
	}
	if d.LooseVertCount != 0 {
		t.Errorf("cube should have 0 loose verts, got %d", d.LooseVertCount)
	}
}

func TestRemoveLooseVertices(t *testing.T) {
	m := Cube(2)
	// Add an unreferenced vertex
	m.Vertices = append(m.Vertices, Vertex{})
	d1 := DiagnoseMesh(&m)
	if d1.LooseVertCount != 1 {
		t.Fatalf("expected 1 loose vertex, got %d", d1.LooseVertCount)
	}
	removed := RemoveLooseVertices(&m)
	if removed != 1 {
		t.Fatalf("expected 1 removed vertex, got %d", removed)
	}
	d2 := DiagnoseMesh(&m)
	if d2.LooseVertCount != 0 {
		t.Fatalf("expected 0 loose verts after cleanup, got %d", d2.LooseVertCount)
	}
}

func TestTriangulateNgons(t *testing.T) {
	var m Data
	m.Vertices = []Vertex{
		{Position: rl.Vector3{X: 0, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 1, Y: 0, Z: 0}},
		{Position: rl.Vector3{X: 1.5, Y: 1, Z: 0}},
		{Position: rl.Vector3{X: 0.5, Y: 1.5, Z: 0}},
		{Position: rl.Vector3{X: -0.5, Y: 1, Z: 0}},
	}
	m.Faces = []Face{{Indices: []int{0, 1, 2, 3, 4}}}
	m.RebuildEdges()

	d := DiagnoseMesh(&m)
	if d.NgonCount != 1 {
		t.Fatalf("expected 1 n-gon, got %d", d.NgonCount)
	}
	converted := TriangulateNgons(&m)
	if converted != 1 {
		t.Fatalf("expected 1 converted face, got %d", converted)
	}
	d2 := DiagnoseMesh(&m)
	if d2.NgonCount != 0 || d2.TriCount != 3 {
		t.Fatalf("expected 3 triangles and 0 n-gons, got %+v", d2)
	}
}
