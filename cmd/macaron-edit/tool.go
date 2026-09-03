package main

import (
	"fmt"
	"path/filepath"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

func (t *EditTool) Name() string        { return "Macaron Edit" }
func (t *EditTool) Description() string { return "Polygonal modeling, non-destructive modifiers & 3D image planes" }

func (t *EditTool) Shortcuts() []engine.ShortcutHelp {
	return []engine.ShortcutHelp{
		{Key: "Ctrl + S", Description: "Save project geometry (mesh.obj) and materials (macaron.json)"},
		{Key: "1 / 2 / 3 / 4", Description: "Switch Mode: 1=Object, 2=Vertex, 3=Edge, 4=Face"},
		{Key: "K", Description: "Knife: Multi-cut chain (Click points -> [Space] to commit). Drag to Laser Slice"},
		{Key: "Ctrl (in Knife)", Description: "Snap to Edge Midpoint (50%) and 25%/75% increments"},
		{Key: "C (in Knife)", Description: "Toggle Cut-Through mode (bisect front + back faces)"},
		{Key: "PolyDraw", Description: "Click points in any view plane. [Space]=Close face, [Backspace]=Undo point"},
		{Key: "G / R / S", Description: "Grab / Rotate / Scale (In modal: [1]=X, [2]=Y, [3]=Z axis)"},
		{Key: "Alt + Z", Description: "Toggle X-Ray translucent shading"},
		{Key: "Z", Description: "Toggle Wireframe / Solid shading"},
		{Key: "E", Description: "Extrude selected faces along normal (Face mode)"},
		{Key: "I", Description: "Inset selected faces inward (Face mode)"},
		{Key: "Ctrl + R", Description: "Loop cut ring across quad faces"},
		{Key: "D / Shift+D", Description: "Duplicate selected objects or mesh faces"},
		{Key: "Ctrl + J", Description: "Join / Merge selected objects into one"},
		{Key: "P", Description: "Separate selected faces into a new object"},
		{Key: "X / Delete", Description: "Universal Delete: removes selected mesh elements"},
		{Key: "Esc / RMB", Description: "Cancel current operation / Knife tool"},
	}
}

func (t *EditTool) Init(ctx *engine.Context) error {
	t.Mode = ModeObject
	t.ViewMode = ViewEdit

	t.ShowTopBar = false
	t.ShowOutliner = false
	t.ShowInspector = false
	t.ShowModifiers = false
	t.ShowImagePlanes = false
	t.ShowToolSettings = false

	// Default Knife Configuration
	t.Knife = KnifeConfig{
		SingleFaceOnly:   false,
		CutThrough:       false,
		SnapVertices:     true,
		SnapMidpoints:    true,
		SnapIncrements:   true,
		AngleConstraint:  false,
		AllowLaserSlice:  true,
		SnapRadiusPixels: 24.0,
	}

	// Default PolyDraw Configuration
	t.PolyDraw = PolyDrawConfig{
		SnapToGrid:      false,
		GridStep:        1.0,
		SnapToSurface:   true,
		AutoExtrude:     false,
		ExtrudeDistance: 1.0,
	}

	// Default Loop Cut Configuration
	t.LoopCut = LoopCutConfig{NumCuts: 1, Slide: 0}
	t.ShowLoopCutPanel = false
	t.HoveredLoopEdge = -1

	t.HoveredVert = -1
	t.HoveredEdge = -1
	t.HoveredFace = -1
	t.HoveredObj = -1

	// Start with nothing selected.
	ctx.SelID = -1
	t.SelectedObjects = make(map[int]bool)
	t.SelectedVerts = make(map[int]bool)
	t.SelectedEdges = make(map[int]bool)
	t.SelectedFaces = make(map[int]bool)

	// Scaffold a default cube if the scene is empty, but do NOT select it.
	if len(ctx.Objects) == 0 {
		ctx.AddObject("SceneRoot", mesh.Cube(2))
		ctx.SelID = -1
		t.ClearAllSelections()
	}
	return nil
}

func (t *EditTool) OnSave(ctx *engine.Context) error {
	return t.saveProject(ctx)
}

func (t *EditTool) saveProject(ctx *engine.Context) error {
	if t.ActiveOp != OpNone {
		t.showBanner("Cannot save: finish or cancel operation first (Esc)")
		return fmt.Errorf("operation in progress")
	}
	if err := ctx.SaveProject(); err != nil {
		t.showBanner("Save failed: " + err.Error())
		ctx.SetStatus("Save failed: " + err.Error())
		return err
	}
	name := "mesh.obj"
	if ctx.Project != nil && ctx.Project.MeshPath != "" {
		name = filepath.Base(ctx.Project.MeshPath)
	}
	t.showBanner(fmt.Sprintf("Saved project: %s (%d object(s))", name, len(ctx.Objects)))
	ctx.SetStatus(fmt.Sprintf("Saved project to %s", ctx.Project.MeshPath))
	return nil
}

func (t *EditTool) showBanner(msg string) {
	t.BannerMsg = msg
	t.BannerTimer = 3.5
}

func (t *EditTool) clearSubSelections() {
	t.SelectedVerts = make(map[int]bool)
	t.SelectedEdges = make(map[int]bool)
	t.SelectedFaces = make(map[int]bool)
}

func (t *EditTool) ClearAllSelections() {
	t.SelectedObjects = make(map[int]bool)
	t.clearSubSelections()
}

func (t *EditTool) SetSelectionMode(m SelectMode) {
	t.Mode = m
	t.clearSubSelections()
}

func (t *EditTool) hasSelection(ctx *engine.Context) bool {
	if t.Mode == ModeObject || t.ViewMode == ViewObject {
		return len(t.SelectedObjects) > 0
	}
	if t.Mode == ModeVertex {
		return len(t.SelectedVerts) > 0
	}
	if t.Mode == ModeEdge {
		return len(t.SelectedEdges) > 0
	}
	if t.Mode == ModeFace {
		return len(t.SelectedFaces) > 0
	}
	return false
}

func (t *EditTool) isVertInSelectedEdges(obj *mesh.Object, vIdx int) bool {
	for ei := range t.SelectedEdges {
		if ei < len(obj.Mesh.Edges) {
			if obj.Mesh.Edges[ei].V1 == vIdx || obj.Mesh.Edges[ei].V2 == vIdx {
				return true
			}
		}
	}
	return false
}

func (t *EditTool) isVertInSelectedFaces(obj *mesh.Object, vIdx int) bool {
	for fi := range t.SelectedFaces {
		if fi < len(obj.Mesh.Faces) {
			for _, idx := range obj.Mesh.Faces[fi].Indices {
				if idx == vIdx {
					return true
				}
			}
		}
	}
	return false
}
