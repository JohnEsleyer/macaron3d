package mesh

// Regression tests for the interactive Loop Cut engine: ring traversal
// must loop the cube (4 quads), and multi-cut must preserve all-quad
// topology with shared split vertices between adjacent faces.

import "testing"

func TestGetLoopCutRingCube(t *testing.T) {
	m := Cube(2)
	ring := m.GetLoopCutRing(0)
	if len(ring) != 4 {
		t.Fatalf("cube edge loop must visit 4 quads, got %d", len(ring))
	}
	seen := make(map[int]bool)
	for _, seg := range ring {
		if seen[seg.FaceIdx] {
			t.Fatalf("face %d visited twice", seg.FaceIdx)
		}
		seen[seg.FaceIdx] = true
		if len(m.Faces[seg.FaceIdx].Indices) != 4 {
			t.Fatalf("segment face %d is not a quad", seg.FaceIdx)
		}
	}
	if GetLoopCutRingInvalid := m.GetLoopCutRing(-1); GetLoopCutRingInvalid != nil {
		t.Errorf("invalid edge must yield nil ring")
	}
	if r := m.GetLoopCutRing(len(m.Edges)); r != nil {
		t.Errorf("out-of-range edge must yield nil ring")
	}
}

func TestLoopCutMultiPreservesQuads(t *testing.T) {
	for _, cuts := range []int{1, 2, 3} {
		m := Cube(2)
		nFaces := len(m.Faces)
		nVerts := len(m.Vertices)
		if !m.LoopCutMulti(0, cuts, 0) {
			t.Fatalf("LoopCutMulti(%d) must succeed on cube", cuts)
		}
		// Each of the 4 ring faces becomes (cuts+1) quads.
		if want := nFaces + 4*cuts; len(m.Faces) != want {
			t.Errorf("cuts=%d: want %d faces, got %d", cuts, want, len(m.Faces))
		}
		for i, f := range m.Faces {
			if len(f.Indices) != 4 {
				t.Errorf("cuts=%d: face %d has %d indices, want quad", cuts, i, len(f.Indices))
			}
			if len(f.UVs) != 4 {
				t.Errorf("cuts=%d: face %d must carry 4 UVs for textured rendering", cuts, i)
			}
		}
		if len(m.Vertices) <= nVerts {
			t.Errorf("cuts=%d: must add split vertices", cuts)
		}
	}

	// Slide clamps instead of failing.
	m := Cube(2)
	if !m.LoopCutMulti(0, 1, 5.0) {
		t.Errorf("oversized slide must clamp, not fail")
	}
	if m.LoopCutMulti(-1, 1, 0) {
		t.Errorf("invalid edge must fail")
	}
}
