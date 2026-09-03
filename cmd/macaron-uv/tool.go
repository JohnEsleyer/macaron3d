package main

import (
	"fmt"

	"github.com/AllenDang/cimgui-go/imgui"
	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

func (t *UVTool) Name() string { return "Macaron UV" }
func (t *UVTool) Description() string {
	return "Guided 6-stage UV unwrapping & asset prep pipeline"
}

func (t *UVTool) Shortcuts() []engine.ShortcutHelp {
	return []engine.ShortcutHelp{
		{Key: "Tab", Description: "Toggle Zen Mode (Hide/Show All Panels)"},
		{Key: "C", Description: "Toggle UV Checker Map (3D & 2D)"},
		{Key: "Ctrl + S", Description: "Save Project (mesh.obj + macaron.json)"},
		{Key: "Ctrl + Z / Y", Description: "Undo / Redo UV and Seam edits"},
		{Key: "Q / E (or [ / ])", Description: "Navigate to Previous / Next Stage"},
		{Key: "Alt + 1 .. 6", Description: "Jump directly to Stage 1 .. 6"},
		{Key: "1 / 2 / 3 / 4", Description: "UV Selection Mode: Vertex, Edge, Face, Island"},
		{Key: "G / R / S", Description: "Grab / Rotate / Scale selected UVs"},
		{Key: "Shift + S", Description: "Snap selected UVs to pixel grid"},
		{Key: "Shift + H / V", Description: "Flip selected UVs horizontally / vertically"},
		{Key: "LMB (Stage 2)", Description: "Click highlighted edge to mark/clear seam"},
		{Key: "MMB / Alt+LMB", Description: "Pan UV canvas | Wheel = zoom"},
	}
}

func (t *UVTool) Init(ctx *engine.Context) error {
	t.CurrentStage = StageRetopo
	t.SelectMode = UVSelectFace
	t.ActiveOp = UVOpNone
	t.ShowInspector = true
	t.ShowCanvas = true
	t.ShowMentor = false
	t.ShowStageBar = true
	t.HoveredEdge = -1
	t.CheckerAttachedObj = -1

	t.Canvas.Zoom = 1.0
	t.Canvas.PixelGridSize = 32
	t.Canvas.ShowPixelGrid = true
	t.Canvas.SelectedUVs = make(map[[2]int]bool)
	t.Canvas.SelectedFaces = make(map[int]bool)
	t.Canvas.ShowCheckerMap = false
	t.Canvas.CheckerDensity = 16

	// Stage 1 Retopo
	t.Retopo.WeldTolerance = 0.001
	if obj := ctx.ActiveObject(); obj != nil {
		t.Retopo.Diagnostics = mesh.DiagnoseMesh(obj.GetActiveMesh())
	}

	// Stage 2 Unwrap
	t.Unwrap.Seams = make(map[[2]int]bool)
	t.Unwrap.SeamClickMode = true
	t.Unwrap.CheckerScale = 8.0
	if obj := ctx.ActiveObject(); obj != nil {
		t.Unwrap.Seams = obj.GetActiveMesh().DetectUVSeams()
	}

	// Stage 3 Pack
	t.Pack.TargetResolution = 2048
	t.Pack.PaddingPixels = 4

	// Stage 4 Smoothing
	t.Smoothing.CreaseAngle = 45.0

	// Stage 5 Bake Prep
	t.BakePrep.CageDistance = 0.04
	t.BakePrep.ShowCage = true
	if obj := ctx.ActiveObject(); obj != nil {
		t.BakePrep.CageMesh = mesh.GenerateCageMesh(obj.GetActiveMesh(), t.BakePrep.CageDistance)
	}

	// Stage 6 Material ID
	t.MaterialID.FaceIDMap = make(map[int]int)
	t.MaterialID.BakeResolution = 512
	t.MaterialID.Palette = []MaterialIDColor{
		{Name: "Red", Color: [4]float32{0.90, 0.15, 0.15, 1}},
		{Name: "Green", Color: [4]float32{0.15, 0.85, 0.20, 1}},
		{Name: "Blue", Color: [4]float32{0.15, 0.40, 0.95, 1}},
		{Name: "Yellow", Color: [4]float32{0.95, 0.85, 0.15, 1}},
		{Name: "Cyan", Color: [4]float32{0.15, 0.85, 0.85, 1}},
		{Name: "Magenta", Color: [4]float32{0.90, 0.20, 0.85, 1}},
		{Name: "Orange", Color: [4]float32{0.95, 0.50, 0.10, 1}},
		{Name: "White", Color: [4]float32{0.90, 0.90, 0.90, 1}},
	}

	t.loadProjectTextures(ctx)
	// Seed undo so Ctrl+Z has a baseline state.
	ctx.History.SaveWithTag(ctx.Objects, ctx.SelID, cloneSeams(t.Unwrap.Seams))
	return nil
}

func (t *UVTool) ToggleZenMode() {
	if t.ShowInspector || t.ShowCanvas || t.ShowMentor || t.ShowStageBar {
		t.SavedInspector = t.ShowInspector
		t.SavedCanvas = t.ShowCanvas
		t.SavedMentor = t.ShowMentor
		t.SavedStageBar = t.ShowStageBar
		t.ShowInspector = false
		t.ShowCanvas = false
		t.ShowMentor = false
		t.ShowStageBar = false
		t.ZenSaved = true
		t.showBanner("Zen Mode: All panels hidden (Press Tab to restore)")
	} else {
		if t.ZenSaved {
			t.ShowInspector = t.SavedInspector
			t.ShowCanvas = t.SavedCanvas
			t.ShowMentor = t.SavedMentor
			t.ShowStageBar = t.SavedStageBar
		} else {
			t.ShowInspector = true
			t.ShowCanvas = true
			t.ShowMentor = false
			t.ShowStageBar = true
		}
		t.showBanner("Restored panels")
	}
}

func (t *UVTool) ResetLayout() {
	t.ShowInspector = true
	t.ShowCanvas = true
	t.ShowMentor = false
	t.ShowStageBar = true
	t.ResetCanvasPos = true
	t.showBanner("Reset window layout")
}

func (t *UVTool) OnSave(ctx *engine.Context) error {
	wasChecker := t.Canvas.ShowCheckerMap
	if wasChecker {
		t.Canvas.ShowCheckerMap = false
		t.syncCheckerWithScene(ctx)
	}
	t.saveCanonicalProject(ctx)
	if wasChecker {
		t.Canvas.ShowCheckerMap = true
		t.syncCheckerWithScene(ctx)
	}
	return nil
}

func (t *UVTool) showBanner(msg string) {
	t.BannerMsg = msg
	t.BannerTimer = 3.0
}

func (t *UVTool) Draw3D(ctx *engine.Context) {
	t.DrawStage3DOverlays(ctx)
}

func (t *UVTool) DrawUI(ctx *engine.Context) {
	io := imgui.CurrentIO()
	displaySize := io.DisplaySize()

	if imgui.BeginMainMenuBar() {
		if imgui.BeginMenu("File") {
			if imgui.MenuItemBool("Save Project (Ctrl+S)") {
				t.saveCanonicalProject(ctx)
			}
			imgui.EndMenu()
		}
		if imgui.BeginMenu("Edit") {
			if imgui.MenuItemBool("Undo (Ctrl+Z)") {
				ctx.Undo()
			}
			if imgui.MenuItemBool("Redo (Ctrl+Y / Ctrl+Shift+Z)") {
				ctx.Redo()
			}
			imgui.EndMenu()
		}
		if imgui.BeginMenu("View") {
			if imgui.MenuItemBoolPtr("UV Checker Map (C)", "", &t.Canvas.ShowCheckerMap) {
				t.syncCheckerWithScene(ctx)
			}
			imgui.EndMenu()
		}
		if imgui.BeginMenu("Stages") {
			for i := 0; i < int(StageCount); i++ {
				st := UVStage(i)
				if imgui.MenuItemBool(st.String()) {
					t.SetStage(st)
				}
			}
			imgui.EndMenu()
		}
		if imgui.BeginMenu("Window") {
			imgui.MenuItemBoolPtr("Stage Inspector", "", &t.ShowInspector)
			imgui.MenuItemBoolPtr("2D UV & Texture Editor", "", &t.ShowCanvas)
			imgui.MenuItemBoolPtr("Pipeline Mentor Guide", "", &t.ShowMentor)
			imgui.MenuItemBoolPtr("Stage Navigation Bar", "", &t.ShowStageBar)
			imgui.Separator()
			if imgui.MenuItemBool("Toggle Zen Mode (Tab)") {
				t.ToggleZenMode()
			}
			if imgui.MenuItemBool("Reset Window Layout") {
				t.ResetLayout()
			}
			imgui.EndMenu()
		}
		imgui.EndMainMenuBar()
	}

	// 1. Top Stage Bar
	topOffset := float32(26.0)
	if t.ShowStageBar {
		t.DrawStageHeader(ctx, displaySize.X)
		topOffset = 72.0
	}

	// 2. Dynamic Left Panels (Inspector + Mentor)
	leftWidth := float32(380.0)
	bottomHeight := float32(32.0)
	availH := displaySize.Y - topOffset - bottomHeight

	if t.ShowInspector && t.ShowMentor {
		inspectorH := availH * 0.52
		t.DrawStageInspector(ctx, 10, topOffset, leftWidth, inspectorH)
		mentorY := topOffset + inspectorH + 6
		mentorH := availH - inspectorH - 6
		t.DrawStageMentor(ctx, 10, mentorY, leftWidth, mentorH)
	} else if t.ShowInspector {
		t.DrawStageInspector(ctx, 10, topOffset, leftWidth, availH)
	} else if t.ShowMentor {
		t.DrawStageMentor(ctx, 10, topOffset, leftWidth, availH)
	}

	// 3. Right 2D UV Canvas
	if t.ShowCanvas {
		t.Draw2DUVCanvas(ctx)
	} else {
		t.CanvasGeom.Valid = false
		t.CanvasGeom.WinPos = imgui.NewVec2(-1000, -1000)
		t.CanvasGeom.WinSize = imgui.NewVec2(0, 0)
	}

	// 4. Hover Edge Tooltip (Stage 2)
	if t.CurrentStage == StageUnwrap && t.HoveredEdge >= 0 && !t.overCanvas() && !io.WantCaptureMouse() {
		mPos := io.MousePos()
		imgui.SetNextWindowPosV(imgui.NewVec2(mPos.X+16, mPos.Y+12), imgui.CondAlways, imgui.NewVec2(0, 0))
		ttFlags := imgui.WindowFlagsNoDecoration | imgui.WindowFlagsAlwaysAutoResize | imgui.WindowFlagsNoInputs | imgui.WindowFlagsNoNav
		if imgui.BeginV("##EdgeHoverTip", nil, ttFlags) {
			if obj := ctx.ActiveObject(); obj != nil && t.HoveredEdge < len(obj.Mesh.Edges) {
				he := obj.Mesh.Edges[t.HoveredEdge]
				k := [2]int{he.V1, he.V2}
				if he.V1 > he.V2 {
					k = [2]int{he.V2, he.V1}
				}
				if t.Unwrap.Seams[k] {
					imgui.TextColored(imgui.NewVec4(1.0, 0.65, 0.2, 1.0), fmt.Sprintf("Edge #%d (Click: Clear Seam)", t.HoveredEdge))
				} else {
					imgui.TextColored(imgui.NewVec4(0.2, 0.9, 1.0, 1.0), fmt.Sprintf("Edge #%d (Click: Mark Seam)", t.HoveredEdge))
				}
			}
		}
		imgui.End()
	}

	// 5. Zen mode summon button if all panels hidden
	if !t.ShowStageBar && !t.ShowInspector && !t.ShowCanvas && !t.ShowMentor {
		imgui.SetNextWindowPosV(imgui.NewVec2(16, 32), imgui.CondAlways, imgui.NewVec2(0, 0))
		flags := imgui.WindowFlagsNoDecoration | imgui.WindowFlagsAlwaysAutoResize | imgui.WindowFlagsNoBackground
		if imgui.BeginV("##ZenSummon", nil, flags) {
			if imgui.Button("Summon UI [Tab]") {
				t.ToggleZenMode()
			}
		}
		imgui.End()
	}

	// 6. Banner overlay
	if t.BannerTimer > 0 {
		imgui.SetNextWindowPosV(imgui.NewVec2(0, 0), imgui.CondAlways, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(displaySize, imgui.CondAlways)
		overlayFlags := imgui.WindowFlagsNoDecoration |
			imgui.WindowFlagsNoBackground |
			imgui.WindowFlagsNoMove |
			imgui.WindowFlagsNoSavedSettings |
			imgui.WindowFlagsNoFocusOnAppearing |
			imgui.WindowFlagsNoNav |
			imgui.WindowFlagsNoInputs
		if imgui.BeginV("##UVBannerOverlay", nil, overlayFlags) {
			drawList := imgui.WindowDrawList()
			banY := displaySize.Y - 58.0
			banW := float32(len(t.BannerMsg)*7 + 28)
			if banW < 220 {
				banW = 220
			}
			bn1 := imgui.NewVec2(16.0, banY)
			bn2 := imgui.NewVec2(16.0+banW, banY+28.0)
			drawList.AddRectFilledV(bn1, bn2, imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.12, 0.16, 0.22, 0.92)), 4, 0)
			drawList.AddRectV(bn1, bn2, imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.35, 0.75, 1.0, 0.90)), 4, 1.0, 0)
			drawList.AddTextVec2(imgui.NewVec2(26.0, banY+6.0), imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1, 1, 1, 1)), t.BannerMsg)
		}
		imgui.End()
	}
}
