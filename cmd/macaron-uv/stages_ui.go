package main

import (
	"fmt"

	"github.com/AllenDang/cimgui-go/imgui"
	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

// DrawStageHeader renders the top stage tab bar.
func (t *UVTool) DrawStageHeader(ctx *engine.Context, displayWidth float32) {
	if !t.ShowStageBar {
		return
	}

	imgui.SetNextWindowPosV(imgui.NewVec2(10, 26), imgui.CondAlways, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(imgui.NewVec2(displayWidth-20, 42), imgui.CondAlways)

	flags := imgui.WindowFlagsNoTitleBar | imgui.WindowFlagsNoResize | imgui.WindowFlagsNoMove | imgui.WindowFlagsNoScrollbar
	if imgui.BeginV("##StageHeaderBar", nil, flags) {
		if imgui.Button("< Prev [Q]") {
			t.PreviousStage()
		}
		imgui.SameLine()

		stageLabels := [StageCount]string{
			"1. Retopo",
			"2. Unwrap",
			"3. Pack",
			"4. Smoothing",
			"5. Bake Prep",
			"6. Material ID",
		}

		for i := 0; i < int(StageCount); i++ {
			st := UVStage(i)
			isActive := t.CurrentStage == st

			if isActive {
				imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.25, 0.45, 0.85, 1.0))
				imgui.PushStyleColorVec4(imgui.ColText, imgui.NewVec4(1, 1, 1, 1))
			} else {
				imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.18, 0.20, 0.26, 0.8))
				imgui.PushStyleColorVec4(imgui.ColText, imgui.NewVec4(0.75, 0.78, 0.85, 1.0))
			}

			if imgui.Button(stageLabels[i]) {
				t.SetStage(st)
			}
			imgui.PopStyleColorV(2)

			if i < int(StageCount)-1 {
				imgui.SameLine()
			}
		}

		imgui.SameLine()
		if imgui.Button("Next [E] >") {
			t.NextStage()
		}

		imgui.SameLine()
		imgui.TextDisabled("|")
		imgui.SameLine()

		// Undo / Redo controls
		if imgui.Button("Undo##topUndo") {
			ctx.Undo()
		}
		imgui.SameLine()
		if imgui.Button("Redo##topRedo") {
			ctx.Redo()
		}

		imgui.SameLine()
		imgui.TextDisabled("|")
		imgui.SameLine()

		// Save Project button in prominent green accent
		imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.20, 0.55, 0.35, 1.0))
		if imgui.Button("Save Project [Ctrl+S]") {
			t.saveCanonicalProject(ctx)
		}
		imgui.PopStyleColor()

		imgui.SameLine()
		imgui.TextDisabled("|")
		imgui.SameLine()

		// UV Checker Map Toggle button
		if t.Canvas.ShowCheckerMap {
			imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.85, 0.45, 0.15, 1.0))
		}
		if imgui.Button("Checker [C]") {
			t.ToggleCheckerMap(ctx)
		}
		if t.Canvas.ShowCheckerMap {
			imgui.PopStyleColor()
		}

		imgui.SameLine()
		imgui.TextDisabled("|")
		imgui.SameLine()

		// Panel toggles
		imgui.Checkbox("Inspector", &t.ShowInspector)
		imgui.SameLine()
		imgui.Checkbox("Canvas", &t.ShowCanvas)
		imgui.SameLine()
		imgui.Checkbox("Guide", &t.ShowMentor)

		imgui.SameLine()
		if imgui.Button("Zen [Tab]") {
			t.ToggleZenMode()
		}
	}
	imgui.End()
}

// DrawStageInspector renders the left panel containing controls for the active stage.
func (t *UVTool) DrawStageInspector(ctx *engine.Context, posX, posY, width, height float32) {
	if !t.ShowInspector {
		return
	}

	imgui.SetNextWindowPosV(imgui.NewVec2(posX, posY), imgui.CondAlways, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(imgui.NewVec2(width, height), imgui.CondAlways)

	title := fmt.Sprintf("Stage Inspector: %s##inspWin", t.CurrentStage.String())
	if imgui.BeginV(title, &t.ShowInspector, imgui.WindowFlagsNoCollapse) {
		obj := ctx.ActiveObject()

		switch t.CurrentStage {
		case StageRetopo:
			t.drawRetopoInspector(ctx, obj)
		case StageUnwrap:
			t.drawUnwrapInspector(ctx, obj)
		case StagePack:
			t.drawPackInspector(ctx, obj)
		case StageSmoothing:
			t.drawSmoothingInspector(ctx, obj)
		case StageBakePrep:
			t.drawBakePrepInspector(ctx, obj)
		case StageMaterialID:
			t.drawMaterialIDInspector(ctx, obj)
		}
	}
	imgui.End()
}

func (t *UVTool) drawRetopoInspector(ctx *engine.Context, obj *mesh.Object) {
	imgui.TextColored(imgui.NewVec4(0.9, 0.8, 0.3, 1.0), "Geometry Health Assessment")
	imgui.Separator()

	if obj == nil {
		imgui.TextDisabled("Select a 3D object in viewport")
		return
	}

	d := t.Retopo.Diagnostics
	imgui.Text(fmt.Sprintf("Vertices: %d   Edges: %d   Faces: %d", d.VertCount, d.EdgeCount, d.FaceCount))
	imgui.Text(fmt.Sprintf("Triangles: %d   Quads: %d   N-Gons: %d", d.TriCount, d.QuadCount, d.NgonCount))
	imgui.Spacing()

	if d.NonManifoldEdgeCount > 0 {
		imgui.TextColored(imgui.NewVec4(0.95, 0.25, 0.25, 1.0), fmt.Sprintf("! Non-Manifold Edges: %d", d.NonManifoldEdgeCount))
	} else {
		imgui.TextColored(imgui.NewVec4(0.25, 0.85, 0.35, 1.0), "v Mesh is fully 2-Manifold")
	}

	if d.LooseVertCount > 0 {
		imgui.TextColored(imgui.NewVec4(0.95, 0.6, 0.2, 1.0), fmt.Sprintf("! Loose Vertices: %d", d.LooseVertCount))
	} else {
		imgui.TextColored(imgui.NewVec4(0.25, 0.85, 0.35, 1.0), "v No loose vertices found")
	}

	imgui.Separator()
	imgui.Text("Clean-Up Operations:")

	if imgui.Button("Remove Loose Vertices") {
		removed := mesh.RemoveLooseVertices(&obj.Mesh)
		obj.IsDirty = true
		t.Retopo.Diagnostics = mesh.DiagnoseMesh(&obj.Mesh)
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Removed %d loose vertices", removed))
	}

	if imgui.Button("Triangulate N-Gons (>4 sides)") {
		split := mesh.TriangulateNgons(&obj.Mesh)
		obj.IsDirty = true
		t.Retopo.Diagnostics = mesh.DiagnoseMesh(&obj.Mesh)
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Triangulated %d n-gon faces", split))
	}

	if imgui.Button("Recalculate Normals Outside") {
		obj.Mesh.RecalculateNormals()
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner("Recalculated outward normals")
	}

	imgui.SliderFloat("Weld Tolerance", &t.Retopo.WeldTolerance, 0.0001, 0.05)
	if imgui.Button("Weld Double Vertices") {
		welded := mesh.WeldDoubleVertices(&obj.Mesh, t.Retopo.WeldTolerance)
		obj.IsDirty = true
		t.Retopo.Diagnostics = mesh.DiagnoseMesh(&obj.Mesh)
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Welded %d duplicate vertices", welded))
	}
}

func (t *UVTool) drawUnwrapInspector(ctx *engine.Context, obj *mesh.Object) {
	imgui.TextColored(imgui.NewVec4(0.9, 0.8, 0.3, 1.0), "Seam Cutting & Projection")
	imgui.Separator()

	if obj == nil {
		imgui.TextDisabled("Select an object to unwrap")
		return
	}

	imgui.Checkbox("Mark Seams in Viewport (Click Edge)", &t.Unwrap.SeamClickMode)
	imgui.Text(fmt.Sprintf("Active UV Seams: %d edges", len(t.Unwrap.Seams)))
	if t.HoveredEdge >= 0 {
		imgui.TextColored(imgui.NewVec4(0.2, 0.9, 1.0, 1.0), fmt.Sprintf("Hovered Edge: #%d", t.HoveredEdge))
	}

	if imgui.Button("Auto-Detect Seams from UVs") {
		t.Unwrap.Seams = obj.Mesh.DetectUVSeams()
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Detected %d seam edges", len(t.Unwrap.Seams)))
	}
	imgui.SameLine()
	if imgui.Button("Clear All Seams") {
		t.Unwrap.Seams = make(map[[2]int]bool)
		t.saveUndoState(ctx)
		t.showBanner("Cleared all seams")
	}

	imgui.Separator()
	imgui.Text("Unwrap Operations:")

	if imgui.Button("Auto Box Unwrap (6-Sided)") {
		obj.Mesh.AutoBoxUnwrap(t.Canvas.SelectedFaces, 1.0)
		t.Unwrap.Seams = obj.Mesh.DetectUVSeams()
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner("Applied 6-sided auto box unwrap")
	}

	if imgui.Button("Unwrap Along Seams") {
		obj.Mesh.UnwrapFromSeams(t.Unwrap.Seams)
		t.Unwrap.Seams = obj.Mesh.DetectUVSeams()
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner("Unwrapped charts along seams")
	}

	if imgui.Button("Project Planar from View") {
		obj.Mesh.ProjectPlanarFromView(ctx.Camera.Camera, t.Canvas.SelectedFaces)
		t.Unwrap.Seams = obj.Mesh.DetectUVSeams()
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner("Projected planar UVs from viewport")
	}

	imgui.Separator()
	imgui.Text("Distortion Inspector:")
	if imgui.Checkbox("UV Checker Map (3D & 2D) [C]", &t.Canvas.ShowCheckerMap) {
		t.syncCheckerWithScene(ctx)
	}
}

func (t *UVTool) drawPackInspector(ctx *engine.Context, obj *mesh.Object) {
	imgui.TextColored(imgui.NewVec4(0.9, 0.8, 0.3, 1.0), "UV Island Packing & Texel Density")
	imgui.Separator()

	if obj == nil {
		imgui.TextDisabled("Select an object to pack")
		return
	}

	resOptions := []string{"512 x 512", "1024 x 1024", "2048 x 2048", "4096 x 4096"}
	resVals := []int32{512, 1024, 2048, 4096}
	curResIdx := int32(2)
	for i, v := range resVals {
		if t.Pack.TargetResolution == v {
			curResIdx = int32(i)
		}
	}
	if imgui.ComboStrarr("Target Map Size", &curResIdx, resOptions, int32(len(resOptions))) {
		t.Pack.TargetResolution = resVals[curResIdx]
	}

	marginOptions := []string{"2 px", "4 px", "8 px", "16 px"}
	marginVals := []int32{2, 4, 8, 16}
	curMargIdx := int32(1)
	for i, v := range marginVals {
		if t.Pack.PaddingPixels == v {
			curMargIdx = int32(i)
		}
	}
	if imgui.ComboStrarr("Island Padding", &curMargIdx, marginOptions, int32(len(marginOptions))) {
		t.Pack.PaddingPixels = marginVals[curMargIdx]
	}

	imgui.Spacing()
	if imgui.Button("Calculate Texel Density") {
		avg, minD, maxD := obj.Mesh.CalculateTexelDensity(int(t.Pack.TargetResolution))
		t.Pack.AvgDensity = avg
		t.showBanner(fmt.Sprintf("Density: Avg %.1f px/unit (Min %.1f, Max %.1f)", avg, minD, maxD))
	}
	if t.Pack.AvgDensity > 0 {
		imgui.Text(fmt.Sprintf("Average Texel Density: %.1f px/unit", t.Pack.AvgDensity))
	}

	if imgui.Button("Equalize Island Density") {
		obj.Mesh.EqualizeTexelDensity()
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner("Equalized UV island scales proportionally")
	}

	imgui.Separator()
	if imgui.Button("Auto Pack Islands") {
		marginNormalized := float32(t.Pack.PaddingPixels) / float32(t.Pack.TargetResolution)
		if marginNormalized < 0.005 {
			marginNormalized = 0.005
		}
		obj.Mesh.PackIslands(marginNormalized)
		t.Pack.OverlapCount = obj.Mesh.CountUVOverlaps()
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Packed islands with %dpx margin", t.Pack.PaddingPixels))
	}

	if imgui.Button("Scan Overlaps") {
		t.Pack.OverlapCount = obj.Mesh.CountUVOverlaps()
		t.showBanner(fmt.Sprintf("Overlap scan: %d pairs", t.Pack.OverlapCount))
	}

	if t.Pack.OverlapCount > 0 {
		imgui.TextColored(imgui.NewVec4(0.95, 0.3, 0.2, 1.0), fmt.Sprintf("! Overlapping Islands: %d", t.Pack.OverlapCount))
	} else {
		imgui.TextColored(imgui.NewVec4(0.25, 0.85, 0.35, 1.0), "v Zero overlapping islands")
	}
}

func (t *UVTool) drawSmoothingInspector(ctx *engine.Context, obj *mesh.Object) {
	imgui.TextColored(imgui.NewVec4(0.9, 0.8, 0.3, 1.0), "Smoothing Groups & Split Normals")
	imgui.Separator()

	if obj == nil {
		imgui.TextDisabled("Select an object to configure smoothing")
		return
	}

	if imgui.SliderFloat("Crease Angle (deg)", &t.Smoothing.CreaseAngle, 10.0, 90.0) {
		obj.Mesh.CalculateAutoSmoothNormals(t.Smoothing.CreaseAngle)
		obj.IsDirty = true
	}

	imgui.Spacing()
	if imgui.Button("Sync Hard Edges to UV Seams") {
		if len(t.Unwrap.Seams) == 0 {
			t.Unwrap.Seams = obj.Mesh.DetectUVSeams()
		}
		obj.Mesh.SyncHardEdgesToSeams(t.Unwrap.Seams, t.Smoothing.CreaseAngle)
		t.Smoothing.HardSeamsSet = true
		obj.IsDirty = true
		t.saveUndoState(ctx)
		t.showBanner("Synchronized hard normal edges with UV seams")
	}

	imgui.Checkbox("Show Normal Rays in 3D", &t.Smoothing.ShowNormals)
}

func (t *UVTool) drawBakePrepInspector(ctx *engine.Context, obj *mesh.Object) {
	imgui.TextColored(imgui.NewVec4(0.9, 0.8, 0.3, 1.0), "High-to-Low Poly Baking Setup")
	imgui.Separator()

	if obj == nil {
		imgui.TextDisabled("Select low-poly base model")
		return
	}

	imgui.Text(fmt.Sprintf("Low-Poly Target: %s (ID %d)", obj.Name, obj.ID))
	t.BakePrep.LowPolyID = obj.ID

	imgui.Spacing()
	imgui.Checkbox("Show Cage Envelope", &t.BakePrep.ShowCage)

	if imgui.SliderFloat("Cage Expansion Distance", &t.BakePrep.CageDistance, 0.001, 0.5) {
		t.BakePrep.CageMesh = mesh.GenerateCageMesh(&obj.Mesh, t.BakePrep.CageDistance)
	}

	if imgui.Button("Regenerate Cage Hull") {
		t.BakePrep.CageMesh = mesh.GenerateCageMesh(&obj.Mesh, t.BakePrep.CageDistance)
		t.showBanner("Regenerated cage expansion hull")
	}
}

func (t *UVTool) drawMaterialIDInspector(ctx *engine.Context, obj *mesh.Object) {
	imgui.TextColored(imgui.NewVec4(0.9, 0.8, 0.3, 1.0), "Material ID Masking & Model Export")
	imgui.Separator()

	if obj == nil {
		imgui.TextDisabled("Select an object to assign material IDs")
		return
	}

	imgui.Text("Select Material ID Swatch:")
	for i, sw := range t.MaterialID.Palette {
		imgui.PushIDInt(int32(i))
		if t.MaterialID.SelectedColor == i {
			imgui.PushStyleColorVec4(imgui.ColBorder, imgui.NewVec4(1, 1, 1, 1))
		}
		if imgui.ColorButton(sw.Name, imgui.NewVec4(sw.Color[0], sw.Color[1], sw.Color[2], sw.Color[3])) {
			t.MaterialID.SelectedColor = i
		}
		if t.MaterialID.SelectedColor == i {
			imgui.PopStyleColor()
		}
		imgui.PopID()
		if (i+1)%4 != 0 {
			imgui.SameLine()
		}
	}

	imgui.Spacing()
	if imgui.Button("Assign ID to Selected Faces") {
		count := 0
		for fi := range t.Canvas.SelectedFaces {
			t.MaterialID.FaceIDMap[fi] = t.MaterialID.SelectedColor
			count++
		}
		t.showBanner(fmt.Sprintf("Assigned ID to %d faces", count))
	}

	imgui.SameLine()
	if imgui.Button("Assign to Entire Object") {
		for fi := range obj.Mesh.Faces {
			t.MaterialID.FaceIDMap[fi] = t.MaterialID.SelectedColor
		}
		t.showBanner("Assigned ID to entire mesh")
	}

	imgui.Separator()
	imgui.Text("Export Deliverables:")

	if imgui.Button("Bake Material ID PNG Map") {
		t.bakeMaterialIDTexture(ctx)
	}

	if imgui.Button("Save Canonical Model [Ctrl+S]") {
		t.saveCanonicalProject(ctx)
	}
}
