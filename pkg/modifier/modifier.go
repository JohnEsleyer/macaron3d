package modifier

import (
	"github.com/AllenDang/cimgui-go/imgui"
	"macaron/pkg/mesh"
)

type MirrorModifier struct {
	Enabled   bool
	ShowEdit  bool
	Axis      int32
	Clipping  bool
	Threshold float32
}

func NewMirrorModifier() *MirrorModifier {
	return &MirrorModifier{Enabled: true, ShowEdit: true, Axis: 0, Clipping: true, Threshold: 0.01}
}

func (m *MirrorModifier) ID() string           { return "Mirror" }
func (m *MirrorModifier) Type() string         { return "Mirror" }
func (m *MirrorModifier) IsEnabled() bool      { return m.Enabled }
func (m *MirrorModifier) SetEnabled(v bool)    { m.Enabled = v }
func (m *MirrorModifier) ShowInEditMode() bool { return m.ShowEdit }
func (m *MirrorModifier) Clone() mesh.ModifierItem {
	cp := *m
	return &cp
}

func (m *MirrorModifier) Process(input *mesh.Data) mesh.Data {
	res := mesh.Data{
		Vertices: append([]mesh.Vertex(nil), input.Vertices...),
		Faces:    make([]mesh.Face, len(input.Faces)),
		Edges:    append([]mesh.Edge(nil), input.Edges...),
	}
	for i, f := range input.Faces {
		res.Faces[i] = f
		res.Faces[i].Indices = append([]int(nil), f.Indices...)
	}
	res.ApplyMirror(int(m.Axis), m.Threshold)
	return res
}

func (m *MirrorModifier) DrawUI() bool {
	changed := false
	axes := []string{"X Axis", "Y Axis", "Z Axis"}
	if imgui.ComboStrarr("Mirror Axis", &m.Axis, axes, int32(len(axes))) {
		changed = true
	}
	if imgui.Checkbox("Clipping", &m.Clipping) {
		changed = true
	}
	if imgui.SliderFloat("Merge Limit", &m.Threshold, 0.001, 0.5) {
		changed = true
	}
	return changed
}

type SolidifyModifier struct {
	Enabled   bool
	ShowEdit  bool
	Thickness float32
	Offset    float32
}

func NewSolidifyModifier() *SolidifyModifier {
	return &SolidifyModifier{Enabled: true, ShowEdit: true, Thickness: 0.15, Offset: -1.0}
}

func (m *SolidifyModifier) ID() string           { return "Solidify" }
func (m *SolidifyModifier) Type() string         { return "Solidify" }
func (m *SolidifyModifier) IsEnabled() bool      { return m.Enabled }
func (m *SolidifyModifier) SetEnabled(v bool)    { m.Enabled = v }
func (m *SolidifyModifier) ShowInEditMode() bool { return m.ShowEdit }
func (m *SolidifyModifier) Clone() mesh.ModifierItem {
	cp := *m
	return &cp
}

func (m *SolidifyModifier) Process(input *mesh.Data) mesh.Data {
	res := mesh.Data{
		Vertices: append([]mesh.Vertex(nil), input.Vertices...),
		Faces:    make([]mesh.Face, len(input.Faces)),
		Edges:    append([]mesh.Edge(nil), input.Edges...),
	}
	for i, f := range input.Faces {
		res.Faces[i] = f
		res.Faces[i].Indices = append([]int(nil), f.Indices...)
	}
	res.ApplySolidify(m.Thickness, m.Offset)
	return res
}

func (m *SolidifyModifier) DrawUI() bool {
	changed := false
	if imgui.SliderFloat("Thickness", &m.Thickness, 0.01, 2.0) {
		changed = true
	}
	if imgui.SliderFloat("Offset", &m.Offset, -1.0, 1.0) {
		changed = true
	}
	return changed
}
