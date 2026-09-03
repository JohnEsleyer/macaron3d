package mesh

// Regression tests for first-class textured meshes: TexturedPlane must
// expose upright OpenGL-convention UVs (+Y -> V=0) with a +Z normal, and
// Face.GetUV must fall back safely when faces carry no UV layer.

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestTexturedPlaneUprightUVs(t *testing.T) {
	m := TexturedPlane(4, 2)
	if len(m.Vertices) != 4 || len(m.Faces) != 1 {
		t.Fatalf("expected 4 verts / 1 face, got %d / %d", len(m.Vertices), len(m.Faces))
	}
	// Mesh top (+Y) maps to image top (V=0); mesh bottom (-Y) to V=1.
	for i, v := range m.Vertices {
		var wantY float32 = 1
		if v.Position.Y > 0 {
			wantY = 0
		}
		if v.UV.Y != wantY {
			t.Errorf("vert %d: Y=%v want V=%v, got V=%v", i, v.Position.Y, wantY, v.UV.Y)
		}
	}
	f := m.Faces[0]
	if len(f.UVs) != 4 {
		t.Fatalf("face must carry 4 corner UVs, got %d", len(f.UVs))
	}
	for i, idx := range f.Indices {
		if f.UVs[i] != m.Vertices[idx].UV {
			t.Errorf("corner %d: face UV %v != vertex UV %v", i, f.UVs[i], m.Vertices[idx].UV)
		}
	}
	if m.Faces[0].Normal.Z < 0.99 {
		t.Errorf("plane normal must face +Z, got %v", m.Faces[0].Normal)
	}
	if len(m.Edges) != 4 {
		t.Errorf("quad must rebuild 4 edges, got %d", len(m.Edges))
	}
}

func TestFaceGetUVFallback(t *testing.T) {
	f := Face{Indices: []int{0, 1, 2}}
	fb := rl.Vector2{X: 0.25, Y: 0.75}
	if got := f.GetUV(1, fb); got != fb {
		t.Errorf("missing UV layer must return fallback, got %v", got)
	}
	f.UVs = []rl.Vector2{{X: 0, Y: 0}, {X: 1, Y: 0}}
	if got := f.GetUV(1, fb); got.X != 1 || got.Y != 0 {
		t.Errorf("present UV must win over fallback, got %v", got)
	}
	if got := f.GetUV(5, fb); got != fb {
		t.Errorf("out-of-range corner must return fallback, got %v", got)
	}
}
