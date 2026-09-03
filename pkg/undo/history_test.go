package undo

import (
	"testing"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestStackUVDeepCopy(t *testing.T) {
	var s Stack
	m := mesh.Cube(2)
	m.Faces[0].UVs = []rl.Vector2{{X: 0.1, Y: 0.2}, {X: 0.3, Y: 0.4}, {X: 0.5, Y: 0.6}, {X: 0.7, Y: 0.8}}
	objs := []mesh.Object{{ID: 1, Mesh: m}}

	s.SaveWithTag(objs, 1, "initial")

	// Mutate UV in place
	objs[0].Mesh.Faces[0].UVs[0] = rl.Vector2{X: 0.99, Y: 0.99}
	s.SaveWithTag(objs, 1, "mutated")

	if !s.CanUndo() {
		t.Fatalf("expected CanUndo to be true")
	}

	st, ok := s.Undo()
	if !ok {
		t.Fatalf("Undo failed")
	}
	if st.Tag != "initial" {
		t.Errorf("expected tag 'initial', got %v", st.Tag)
	}
	if st.Objects[0].Mesh.Faces[0].UVs[0].X != 0.1 {
		t.Errorf("expected restored UV X=0.1, got %v", st.Objects[0].Mesh.Faces[0].UVs[0].X)
	}

	if !s.CanRedo() {
		t.Fatalf("expected CanRedo to be true")
	}

	st2, ok := s.Redo()
	if !ok {
		t.Fatalf("Redo failed")
	}
	if st2.Tag != "mutated" {
		t.Errorf("expected tag 'mutated', got %v", st2.Tag)
	}
	if st2.Objects[0].Mesh.Faces[0].UVs[0].X != 0.99 {
		t.Errorf("expected redone UV X=0.99, got %v", st2.Objects[0].Mesh.Faces[0].UVs[0].X)
	}
}
