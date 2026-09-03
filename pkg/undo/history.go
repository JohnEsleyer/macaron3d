package undo

import (
	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type State struct {
	Objects []mesh.Object
	SelID   int
	Tag     any
}

type Stack struct {
	States []State
	Index  int
}

func (s *Stack) CanUndo() bool {
	return s.Index > 0
}

func (s *Stack) CanRedo() bool {
	return s.Index < len(s.States)-1
}

func (s *Stack) CurrentTag() any {
	if s.Index >= 0 && s.Index < len(s.States) {
		return s.States[s.Index].Tag
	}
	return nil
}

func (s *Stack) Save(objs []mesh.Object, sel int) {
	s.SaveWithTag(objs, sel, nil)
}

func (s *Stack) SaveWithTag(objs []mesh.Object, sel int, tag any) {
	if s.Index < len(s.States)-1 {
		s.States = s.States[:s.Index+1]
	}
	cp := make([]mesh.Object, len(objs))
	for i, o := range objs {
		cp[i] = o
		cp[i].Mesh.Vertices = append([]mesh.Vertex(nil), o.Mesh.Vertices...)
		cp[i].Mesh.Faces = make([]mesh.Face, len(o.Mesh.Faces))
		for fi, f := range o.Mesh.Faces {
			cp[i].Mesh.Faces[fi] = f
			cp[i].Mesh.Faces[fi].Indices = append([]int(nil), f.Indices...)
			if len(f.UVs) > 0 {
				cp[i].Mesh.Faces[fi].UVs = append([]rl.Vector2(nil), f.UVs...)
			}
		}
		cp[i].Mesh.Edges = append([]mesh.Edge(nil), o.Mesh.Edges...)
		cp[i].DerivedMesh.Vertices = append([]mesh.Vertex(nil), o.DerivedMesh.Vertices...)
		cp[i].DerivedMesh.Faces = make([]mesh.Face, len(o.DerivedMesh.Faces))
		for fi, f := range o.DerivedMesh.Faces {
			cp[i].DerivedMesh.Faces[fi] = f
			cp[i].DerivedMesh.Faces[fi].Indices = append([]int(nil), f.Indices...)
			if len(f.UVs) > 0 {
				cp[i].DerivedMesh.Faces[fi].UVs = append([]rl.Vector2(nil), f.UVs...)
			}
		}
		cp[i].DerivedMesh.Edges = append([]mesh.Edge(nil), o.DerivedMesh.Edges...)
		if len(o.Modifiers) > 0 {
			cp[i].Modifiers = make([]mesh.ModifierItem, len(o.Modifiers))
			for mi, mod := range o.Modifiers {
				if mod != nil {
					cp[i].Modifiers[mi] = mod.Clone()
				}
			}
		}
		cp[i].IsDirty = true
	}
	s.States = append(s.States, State{Objects: cp, SelID: sel, Tag: tag})
	s.Index = len(s.States) - 1
}

func (s *Stack) Undo() (State, bool) {
	if s.Index > 0 {
		s.Index--
		return s.States[s.Index], true
	}
	return State{}, false
}

func (s *Stack) Redo() (State, bool) {
	if s.Index < len(s.States)-1 {
		s.Index++
		return s.States[s.Index], true
	}
	return State{}, false
}
