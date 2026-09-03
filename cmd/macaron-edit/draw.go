package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
	"macaron/pkg/mesh"
	"macaron/pkg/modifier"
	"macaron/pkg/render"
)

func imRGBA(r, g, b, a float32) uint32 {
	return imgui.ColorConvertFloat4ToU32(imgui.NewVec4(r, g, b, a))
}

func (t *EditTool) Draw3D(ctx *engine.Context) {
	if t.ActiveOp == OpPolyDraw {
		for i, pt := range t.PolyDrawPoints {
			rl.DrawSphere(pt, 0.08, rl.Gold)
			if i > 0 {
				rl.DrawLine3D(t.PolyDrawPoints[i-1], pt, rl.Yellow)
			}
		}

		if len(t.PolyDrawPoints) >= 3 {
			polyColor := rl.NewColor(255, 215, 0, 90)
			p0 := t.PolyDrawPoints[0]
			for j := 1; j < len(t.PolyDrawPoints)-1; j++ {
				p1 := t.PolyDrawPoints[j]
				p2 := t.PolyDrawPoints[j+1]
				rl.DrawTriangle3D(p0, p1, p2, polyColor)
				rl.DrawTriangle3D(p0, p2, p1, polyColor)
			}
		}

		if len(t.PolyDrawPoints) > 0 {
			curPoint := t.getPolyDrawRayIntersection(ctx, rl.GetMousePosition())
			lastPt := t.PolyDrawPoints[len(t.PolyDrawPoints)-1]
			rl.DrawLine3D(lastPt, curPoint, rl.Yellow)

			if len(t.PolyDrawPoints) >= 2 {
				rl.DrawLine3D(curPoint, t.PolyDrawPoints[0], rl.NewColor(255, 255, 100, 140))
			}

			if len(t.PolyDrawPoints) >= 3 {
				spStart := rl.GetWorldToScreen(t.PolyDrawPoints[0], ctx.Camera.Camera)
				spMouse := rl.GetMousePosition()
				if rl.Vector2Distance(spStart, spMouse) < 22.0 || rl.Vector3Distance(curPoint, t.PolyDrawPoints[0]) < 0.6 {
					rl.DrawSphere(t.PolyDrawPoints[0], 0.16, rl.Green)
				}
			}
		}
	}

	if t.ActiveOp == OpKnife {
		for i, kp := range t.KnifeChain {
			rl.DrawSphere(kp.PosWorld, 0.08, rl.Gold)
			if i > 0 {
				rl.DrawLine3D(t.KnifeChain[i-1].PosWorld, kp.PosWorld, rl.Yellow)
			}
		}

		if len(t.KnifeChain) > 0 {
			lastPos := t.KnifeChain[len(t.KnifeChain)-1].PosWorld
			lineCol := rl.Green
			if t.Knife.CutThrough {
				lineCol = rl.Magenta
			}
			rl.DrawLine3D(lastPos, t.KnifeCurPos, lineCol)
		}

		if t.KnifeSnapType == SnapVertex {
			rl.DrawSphere(t.KnifeCurPos, 0.11, rl.NewColor(0, 255, 255, 255))
			rl.DrawSphereWires(t.KnifeCurPos, 0.15, 8, 8, rl.White)
		} else if t.KnifeSnapType == SnapEdgeMidpoint {
			rl.DrawSphere(t.KnifeCurPos, 0.10, rl.Gold)
			rl.DrawCubeWires(t.KnifeCurPos, 0.16, 0.16, 0.16, rl.Yellow)
		} else if t.KnifeSnapType == SnapEdgePercent {
			rl.DrawSphere(t.KnifeCurPos, 0.08, rl.NewColor(255, 150, 0, 255))
		} else {
			rl.DrawSphere(t.KnifeCurPos, 0.06, rl.NewColor(0, 255, 200, 220))
		}
	}

	if t.ActiveOp == OpLoopCut && len(t.LoopCutLines) >= 1 {
		for _, lp := range t.LoopCutLines {
			rl.DrawLine3D(lp[0], lp[1], rl.Magenta)
		}
	}

	if t.Mode == ModeObject {
		for id := range t.SelectedObjects {
			for _, o := range ctx.Objects {
				if o.ID == id {
					m := o.GetActiveMesh()
					yellowFill := rl.NewColor(255, 215, 0, 110)
					for _, f := range m.Faces {
						if len(f.Indices) < 3 {
							continue
						}
						p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, ctx.Objects)
						for j := 1; j < len(f.Indices)-1; j++ {
							p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, ctx.Objects)
							rl.DrawTriangle3D(p0, p1, p2, yellowFill)
							rl.DrawTriangle3D(p0, p2, p1, yellowFill)
						}
					}
					for _, e := range m.Edges {
						if e.V1 < len(m.Vertices) && e.V2 < len(m.Vertices) {
							p1 := o.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
							rl.DrawLine3D(p1, p2, rl.NewColor(255, 185, 20, 255))
						}
					}
					t.drawSilhouetteOutline(ctx, &o, rl.Gold)
				}
			}
		}
		if t.HoveredObj != -1 && !t.SelectedObjects[t.HoveredObj] {
			for _, o := range ctx.Objects {
				if o.ID == t.HoveredObj {
					m := o.GetActiveMesh()
					hovFill := rl.NewColor(255, 255, 255, 45)
					for _, f := range m.Faces {
						if len(f.Indices) < 3 {
							continue
						}
						p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, ctx.Objects)
						for j := 1; j < len(f.Indices)-1; j++ {
							p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, ctx.Objects)
							rl.DrawTriangle3D(p0, p1, p2, hovFill)
							rl.DrawTriangle3D(p0, p2, p1, hovFill)
						}
					}
					for _, e := range m.Edges {
						if e.V1 < len(m.Vertices) && e.V2 < len(m.Vertices) {
							p1 := o.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
							rl.DrawLine3D(p1, p2, rl.NewColor(255, 255, 255, 200))
						}
					}
				}
			}
		}
		return
	}

	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}

	if t.Mode == ModeVertex || t.ViewMode == ViewWireframe {
		for vi, v := range obj.Mesh.Vertices {
			wp := obj.TransformPointWorld(v.Position, ctx.Objects)
			col := rl.NewColor(80, 180, 255, 255)
			radius := float32(0.045)
			if t.SelectedVerts[vi] {
				col = rl.Yellow
				radius = 0.09
			} else if vi == t.HoveredVert {
				col = rl.White
				radius = 0.08
			}
			rl.DrawSphere(wp, radius, col)
			if vi == t.HoveredVert {
				rl.DrawSphereWires(wp, radius+0.02, 8, 8, rl.NewColor(255, 255, 255, 220))
			}
		}
	}

	if t.Mode == ModeEdge {
		for ei, e := range obj.Mesh.Edges {
			if e.V1 >= len(obj.Mesh.Vertices) || e.V2 >= len(obj.Mesh.Vertices) {
				continue
			}
			wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
			wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
			if t.SelectedEdges[ei] {
				rl.DrawLine3D(wp1, wp2, rl.Yellow)
			} else if ei == t.HoveredEdge {
				rl.DrawLine3D(wp1, wp2, rl.White)
			}
		}
	} else if t.Mode == ModeFace {
		for fi, f := range obj.Mesh.Faces {
			if len(f.Indices) < 3 {
				continue
			}
			isSel := t.SelectedFaces[fi]
			isHov := (fi == t.HoveredFace) && (t.ActiveOp != OpLoopCut)

			if isSel || isHov {
				col := rl.NewColor(255, 220, 30, 170)
				edgeCol := rl.NewColor(255, 240, 50, 255)
				if isHov && !isSel {
					col = rl.NewColor(255, 255, 255, 110)
					edgeCol = rl.NewColor(255, 255, 255, 220)
				}

				p0 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[0]].Position, ctx.Objects)
				for j := 1; j < len(f.Indices)-1; j++ {
					p1 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[j]].Position, ctx.Objects)
					p2 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[j+1]].Position, ctx.Objects)
					rl.DrawTriangle3D(p0, p1, p2, col)
					rl.DrawTriangle3D(p0, p2, p1, col)
				}

				for j := 0; j < len(f.Indices); j++ {
					nextJ := (j + 1) % len(f.Indices)
					ep1 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[j]].Position, ctx.Objects)
					ep2 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[nextJ]].Position, ctx.Objects)
					rl.DrawLine3D(ep1, ep2, edgeCol)
				}
			}
		}
	}
}

func (t *EditTool) DrawUI(ctx *engine.Context) {
	io := imgui.CurrentIO()
	displaySize := io.DisplaySize()

	if imgui.BeginMainMenuBar() {
		if imgui.BeginMenu("Add") {
			if imgui.BeginMenu("Mesh") {
				if imgui.MenuItemBool("Cube") {
					ctx.AddObject("Cube", mesh.Cube(2))
					t.showBanner("Added Cube")
				}
				if imgui.MenuItemBool("Plane") {
					ctx.AddObject("Plane", mesh.Plane(4))
					t.showBanner("Added Plane")
				}
				if imgui.MenuItemBool("Circle") {
					ctx.AddObject("Circle", mesh.Circle(2, 24))
					t.showBanner("Added Circle")
				}
				if imgui.MenuItemBool("UV Sphere") {
					ctx.AddObject("Sphere", mesh.UVSphere(1.2, 12, 20))
					t.showBanner("Added UV Sphere")
				}
				if imgui.MenuItemBool("Cylinder") {
					ctx.AddObject("Cylinder", mesh.Cylinder(1.0, 2.5, 20))
					t.showBanner("Added Cylinder")
				}
				if imgui.MenuItemBool("Cone") {
					ctx.AddObject("Cone", mesh.Cone(1.2, 2.5, 20))
					t.showBanner("Added Cone")
				}
				if imgui.MenuItemBool("Torus") {
					ctx.AddObject("Torus", mesh.Torus(1.5, 0.4, 20, 12))
					t.showBanner("Added Torus")
				}
				imgui.EndMenu()
			}
			imgui.EndMenu()
		}

		if imgui.BeginMenu("Overlays") {
			imgui.MenuItemBoolPtr("Axis Grid Numbers", "", &ctx.ShowAxisUnits)
			imgui.EndMenu()
		}

		if imgui.BeginMenu("Window") {
			imgui.MenuItemBoolPtr("Controls Top Bar", "", &t.ShowTopBar)
			imgui.MenuItemBoolPtr("Outliner (Scene)", "", &t.ShowOutliner)
			imgui.MenuItemBoolPtr("Tool & Operation Settings", "", &t.ShowToolSettings)
			imgui.MenuItemBoolPtr("Modifier Stack", "", &t.ShowModifiers)
			imgui.MenuItemBoolPtr("3D Image Planes", "", &t.ShowImagePlanes)
			imgui.MenuItemBoolPtr("Object Inspector", "", &t.ShowInspector)
			imgui.MenuItemBoolPtr("Loop Cut Settings", "", &t.ShowLoopCutPanel)
			imgui.EndMenu()
		}
		imgui.EndMainMenuBar()
	}

	if t.ShowTopBar {
		imgui.SetNextWindowPosV(imgui.NewVec2(10, 35), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(780, 95), imgui.CondFirstUseEver)
		if imgui.BeginV("Controls##topbar", &t.ShowTopBar, imgui.WindowFlagsHorizontalScrollbar) {
			modes := []string{"[1] Object Mode", "[2] Vertex Mode", "[3] Edge Mode", "[4] Face Mode"}
			curMode := int32(t.Mode)
			imgui.SetNextItemWidth(170)
			if imgui.BeginComboV("Mode", modes[curMode], 0) {
				for i, m := range modes {
					if imgui.SelectableBoolV(m, i == int(curMode), 0, imgui.NewVec2(0, 0)) {
						t.SetSelectionMode(SelectMode(i))
					}
				}
				imgui.EndCombo()
			}

			imgui.SameLine()
			views := []string{"Edit View", "Wireframe [Z]", "Object View", "X-Ray [Alt+Z]"}
			curView := int32(t.ViewMode)
			imgui.SetNextItemWidth(140)
			if imgui.BeginComboV("View", views[curView], 0) {
				for i, v := range views {
					if imgui.SelectableBoolV(v, i == int(curView), 0, imgui.NewVec2(0, 0)) {
						t.ViewMode = ViewMode(i)
					}
				}
				imgui.EndCombo()
			}

			if imgui.Button("Draw Face (Poly)") {
				if t.ActiveOp == OpNone && ctx.TryAcquireOp(OpPolyDraw.String()) {
					t.ActiveOp = OpPolyDraw
					t.PolyDrawPoints = nil
					t.showBanner("PolyDraw: Click points -> press [Space] to complete, [Backspace]=Undo")
				} else {
					t.showBanner("Busy: finish or cancel current operation first (Esc)")
				}
			}
			imgui.SameLine()
			if imgui.Button("Knife [K]") {
				if t.ActiveOp == OpNone && ctx.TryAcquireOp(OpKnife.String()) {
					t.ActiveOp = OpKnife
					t.KnifeChain = nil
					t.KnifeIsLaserDrag = false
					t.showBanner("Knife: Click chain points (or Drag to Laser Slice) | [Space]=Commit")
				} else {
					t.showBanner("Busy: finish or cancel current operation first (Esc)")
				}
			}
			imgui.SameLine()
			if imgui.Button("Loop Cut [Ctrl+R]") {
				if t.ActiveOp == OpNone && ctx.TryAcquireOp(OpLoopCut.String()) {
					t.ActiveOp = OpLoopCut
					t.LoopCutLines = nil
					t.HoveredLoopEdge = -1
					t.ShowLoopCutPanel = true
					ctx.Camera.WheelZoom = false
					t.showBanner("Loop Cut: hover a ring, scroll = cuts, LMB = commit")
				} else {
					t.showBanner("Busy: finish or cancel current operation first (Esc)")
				}
			}
			imgui.SameLine()
			if imgui.Button("Save Project [Ctrl+S]") {
				t.saveProject(ctx)
			}
		}
		imgui.End()
	}

	// ----------------------------------------------------
	// TOOL SETTINGS & OPERATIONS CONFIGURATION WINDOW
	// ----------------------------------------------------
	if t.ShowToolSettings {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-330, 35), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(320, 380), imgui.CondFirstUseEver)
		if imgui.BeginV("Tool Settings##settingsWindow", &t.ShowToolSettings, imgui.WindowFlagsNone) {
			if imgui.CollapsingHeaderTreeNodeFlagsV("Knife Tool Configuration", imgui.TreeNodeFlagsDefaultOpen) {
				imgui.Checkbox("Single Face Only (No Loop Cut)", &t.Knife.SingleFaceOnly)
				imgui.Checkbox("Cut-Through (Front + Back) [C]", &t.Knife.CutThrough)
				imgui.Checkbox("Magnetic Vertex Snap", &t.Knife.SnapVertices)
				imgui.Checkbox("Edge Midpoint Snap (50%)", &t.Knife.SnapMidpoints)
				imgui.Checkbox("Edge Grid Snap (25%/75%) [Ctrl]", &t.Knife.SnapIncrements)
				imgui.Checkbox("Angle Constraint (45°/90°)", &t.Knife.AngleConstraint)
				imgui.Checkbox("Allow Laser Drag Bisect", &t.Knife.AllowLaserSlice)
				imgui.SliderFloat("Snap Tolerance", &t.Knife.SnapRadiusPixels, 10.0, 50.0)
			}

			if imgui.CollapsingHeaderTreeNodeFlagsV("PolyDraw Configuration", imgui.TreeNodeFlagsDefaultOpen) {
				imgui.Checkbox("Snap to Grid", &t.PolyDraw.SnapToGrid)
				imgui.SliderFloat("Grid Step", &t.PolyDraw.GridStep, 0.1, 2.0)
				imgui.Checkbox("Snap to Surface Faces", &t.PolyDraw.SnapToSurface)
				imgui.Checkbox("Auto-Extrude to 3D", &t.PolyDraw.AutoExtrude)
				if t.PolyDraw.AutoExtrude {
					imgui.SliderFloat("Extrude Dist", &t.PolyDraw.ExtrudeDistance, 0.1, 5.0)
				}
			}
		}
		imgui.End()
	}

	// ----------------------------------------------------
	// OUTLINER (Scene Hierarchy with Image Planes)
	// ----------------------------------------------------
	if t.ShowOutliner {
		imgui.SetNextWindowPosV(imgui.NewVec2(10, 140), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(320, 365), imgui.CondFirstUseEver)
		if imgui.BeginV("Outliner", &t.ShowOutliner, imgui.WindowFlagsNone) {
			imgui.InputTextWithHint("##search", "Filter objects...", &t.OutlinerSearch, 0, nil)
			imgui.Separator()

			if imgui.TreeNodeExStrV("Scene Collection", imgui.TreeNodeFlagsDefaultOpen) {
				t.drawOutlinerNode(ctx, 0)
				imgui.TreePop()
			}
			imgui.Separator()

			if o := ctx.ActiveObject(); o != nil {
				if imgui.Button("+ Child Cube") {
					t.addChildObject(ctx, o.ID, "ChildCube", mesh.Cube(1.5))
				}
				imgui.SameLine()
				if imgui.Button("+ Child Sphere") {
					t.addChildObject(ctx, o.ID, "ChildSphere", mesh.UVSphere(1.0, 10, 14))
				}
			}
			if len(t.SelectedObjects) >= 2 {
				if imgui.Button("Join Objects [Ctrl+J]") {
					t.joinSelectedObjects(ctx)
				}
			}
			if t.Mode == ModeFace && len(t.SelectedFaces) > 0 {
				if imgui.Button("Separate Faces [P]") {
					t.separateSelection(ctx)
				}
			}
		}
		imgui.End()
	}

	if t.ShowModifiers {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-330, 425), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 240), imgui.CondFirstUseEver)
		if imgui.BeginV("Modifiers", &t.ShowModifiers, imgui.WindowFlagsNone) {
			obj := ctx.ActiveObject()
			if obj != nil {
				if imgui.BeginComboV("Add Modifier", "+ Add Modifier...", 0) {
					if imgui.SelectableBoolV("Mirror", false, 0, imgui.NewVec2(0, 0)) {
						t.addModifierToActive(ctx, modifier.NewMirrorModifier())
					}
					if imgui.SelectableBoolV("Solidify", false, 0, imgui.NewVec2(0, 0)) {
						t.addModifierToActive(ctx, modifier.NewSolidifyModifier())
					}
					imgui.EndCombo()
				}
				imgui.Separator()

				var toRemove int = -1
				var toApply int = -1

				for i, mod := range obj.Modifiers {
					if mod == nil {
						continue
					}
					enabled := mod.IsEnabled()
					headerOpen := imgui.CollapsingHeaderTreeNodeFlagsV(fmt.Sprintf("%s##%d", mod.Type(), i), imgui.TreeNodeFlagsDefaultOpen)

					imgui.SameLine()
					if imgui.Checkbox(fmt.Sprintf("##en%d", i), &enabled) {
						mod.SetEnabled(enabled)
						obj.IsDirty = true
					}
					imgui.SameLine()
					if imgui.SmallButton(fmt.Sprintf("X##%d", i)) {
						toRemove = i
					}

					if headerOpen {
						if mod.DrawUI() {
							obj.IsDirty = true
						}
						if imgui.Button(fmt.Sprintf("Apply##%d", i)) {
							toApply = i
						}
						imgui.Separator()
					}
				}

				if toApply != -1 {
					obj.EvaluateModifiers()
					obj.Mesh = obj.DerivedMesh
					obj.Modifiers = append(obj.Modifiers[:toApply], obj.Modifiers[toApply+1:]...)
					obj.IsDirty = true
					ctx.History.Save(ctx.Objects, ctx.SelID)
					t.showBanner("Baked modifier into geometry")
				} else if toRemove != -1 {
					obj.Modifiers = append(obj.Modifiers[:toRemove], obj.Modifiers[toRemove+1:]...)
					obj.IsDirty = true
					ctx.History.Save(ctx.Objects, ctx.SelID)
					t.showBanner("Removed modifier")
				}
			} else {
				imgui.TextDisabled("No active object selected")
			}
		}
		imgui.End()
	}

	// ----------------------------------------------------
	// 3D IMAGE PLANES (Textures folder -> Textured Plane Meshes)
	// ----------------------------------------------------
	if t.ShowImagePlanes {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-330, 515), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 290), imgui.CondFirstUseEver)
		if imgui.BeginV("3D Image Planes", &t.ShowImagePlanes, imgui.WindowFlagsNone) {
			imgui.TextDisabled("Detected in textures/ folder:")
			available := render.ScanAvailableTextures(ctx.Project.Root)

			if len(available) == 0 {
				imgui.TextWrapped("No images in textures/\nDrop .png or .jpg files into the textures/ folder.")
			} else {
				for _, filename := range available {
					imgui.BulletText(filename)
					imgui.SameLine()
					if imgui.SmallButton(fmt.Sprintf("+ Summon Plane##%s", filename)) {
						relPath := filepath.Join("textures", filename)
						if tex, ok := ctx.Textures.Get(ctx.Project.Root, relPath); ok {
							fullPath := filepath.Join(ctx.Project.Root, relPath)
							ctx.AddTexturedPlane(filename, tex, fullPath, rl.Vector3{Y: 1.5})
							t.showBanner("Created 3D Image Plane: " + filename)
						} else {
							t.showBanner("Could not load texture: " + filename)
						}
					}
				}
			}

			imgui.Separator()
			imgui.TextDisabled("Active Image Plane Objects in Scene:")

			for i := range ctx.Objects {
				o := &ctx.Objects[i]
				if o.Material.HasTexture {
					if imgui.TreeNodeExStrV(fmt.Sprintf("%s (ID %d)", o.Name, o.ID), imgui.TreeNodeFlagsDefaultOpen) {
						imgui.Checkbox("Visible", &o.Visible)
						imgui.SliderFloat("Opacity", &o.Material.Opacity, 0.05, 1.0)
						pos := [3]float32{o.Position.X, o.Position.Y, o.Position.Z}
						if imgui.DragFloat3("Position", &pos) {
							o.Position = rl.Vector3{X: pos[0], Y: pos[1], Z: pos[2]}
						}
						rot := [3]float32{o.Rotation.X, o.Rotation.Y, o.Rotation.Z}
						if imgui.DragFloat3("Rotation", &rot) {
							o.Rotation = rl.Vector3{X: rot[0], Y: rot[1], Z: rot[2]}
						}
						scal := [3]float32{o.Scale.X, o.Scale.Y, o.Scale.Z}
						if imgui.DragFloat3("Scale", &scal) {
							o.Scale = rl.Vector3{X: scal[0], Y: scal[1], Z: scal[2]}
						}
						imgui.TreePop()
					}
				}
			}
		}
		imgui.End()
	}

	// ----------------------------------------------------
	// LOOP CUT CONFIGURATION (auto-opens with the modal)
	// ----------------------------------------------------
	if t.ActiveOp == OpLoopCut || t.ShowLoopCutPanel {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-330, displaySize.Y-210), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 160), imgui.CondFirstUseEver)
		if imgui.BeginV("Loop Cut Configuration", &t.ShowLoopCutPanel, imgui.WindowFlagsNone) {
			imgui.SliderInt("Number of Cuts", &t.LoopCut.NumCuts, 1, 16)
			imgui.SliderFloat("Slide Offset", &t.LoopCut.Slide, -0.90, 0.90)
			imgui.TextDisabled("Hotkeys in viewport:")
			imgui.BulletText("Scroll wheel : change cut count")
			imgui.BulletText("LMB click    : commit cuts")
			imgui.BulletText("Esc / RMB    : cancel")
		}
		imgui.End()
	}

	if t.ShowInspector {
		imgui.SetNextWindowPosV(imgui.NewVec2(10, 515), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(320, 260), imgui.CondFirstUseEver)
		if imgui.BeginV("Inspector", &t.ShowInspector, imgui.WindowFlagsNone) {
			if o := ctx.ActiveObject(); o != nil {
				nameStr := o.Name
				if imgui.InputTextWithHint("Name", "", &nameStr, 0, nil) {
					o.Name = nameStr
				}
				pos := [3]float32{o.Position.X, o.Position.Y, o.Position.Z}
				if imgui.DragFloat3("Position", &pos) {
					o.Position = rl.Vector3{X: pos[0], Y: pos[1], Z: pos[2]}
				}
				rot := [3]float32{o.Rotation.X, o.Rotation.Y, o.Rotation.Z}
				if imgui.DragFloat3("Rotation", &rot) {
					o.Rotation = rl.Vector3{X: rot[0], Y: rot[1], Z: rot[2]}
				}
				scal := [3]float32{o.Scale.X, o.Scale.Y, o.Scale.Z}
				if imgui.DragFloat3("Scale", &scal) {
					o.Scale = rl.Vector3{X: scal[0], Y: scal[1], Z: scal[2]}
				}
				col := o.Material.Color
				if imgui.ColorEdit4("Color", &col) {
					o.Material.Color = col
				}
				if o.Material.HasTexture {
					imgui.SliderFloat("Opacity", &o.Material.Opacity, 0.05, 1.0)
					imgui.TextDisabled(fmt.Sprintf("Texture: %s", o.Material.TexturePath))
					if imgui.Button("Remove Texture") {
						o.Material.HasTexture = false
						o.Material.TexturePath = ""
						o.Material.Texture = rl.Texture2D{}
					}
				} else if imgui.BeginComboV("Assign Texture", "(none)", 0) {
					for _, filename := range render.ScanAvailableTextures(ctx.Project.Root) {
						if imgui.SelectableBoolV(filename, false, 0, imgui.NewVec2(0, 0)) {
							relPath := filepath.Join("textures", filename)
							if tex, ok := ctx.Textures.Get(ctx.Project.Root, relPath); ok {
								o.Material.Texture = tex
								o.Material.HasTexture = true
								o.Material.TexturePath = relPath
								ctx.SyncMaterialsToManifest()
								t.showBanner("Assigned texture: " + filename)
							} else {
								t.showBanner("Could not load texture: " + filename)
							}
						}
					}
					imgui.EndCombo()
				}
				if imgui.Checkbox("Double-Sided", &o.Material.DoubleSided) {
					o.IsDirty = true
				}
				imgui.Separator()
				if imgui.Button("Save Project [Ctrl+S]") {
					t.saveProject(ctx)
				}
			} else {
				imgui.TextDisabled("No active object selected")
			}
		}
		imgui.End()
	}

	var modeLabel string
	var badgeColor [4]float32

	if t.ActiveOp == OpKnife {
		modeLabel = fmt.Sprintf("KNIFE (%d POINTS) [SPACE]=APPLY [C]=CUT-THRU", len(t.KnifeChain))
		badgeColor = [4]float32{0.20, 0.60, 0.95, 1.0}
	} else if t.ActiveOp == OpLoopCut {
		modeLabel = "EDGE LOOP CUT MODE"
		badgeColor = [4]float32{0.85, 0.20, 0.75, 1.0}
	} else if t.ActiveOp == OpPolyDraw {
		modeLabel = fmt.Sprintf("POLY DRAW (%d POINTS) [SPACE]=CLOSE [BACKSPACE]=UNDO", len(t.PolyDrawPoints))
		badgeColor = [4]float32{0.95, 0.65, 0.15, 1.0}
	} else {
		switch t.Mode {
		case ModeObject:
			modeLabel = "OBJECT MODE [1]"
			badgeColor = [4]float32{0.95, 0.75, 0.15, 1.0}
		case ModeVertex:
			modeLabel = "VERTEX MODE [2]"
			badgeColor = [4]float32{0.20, 0.70, 0.95, 1.0}
		case ModeEdge:
			modeLabel = "EDGE MODE [3]"
			badgeColor = [4]float32{0.20, 0.85, 0.55, 1.0}
		case ModeFace:
			modeLabel = "FACE MODE [4]"
			badgeColor = [4]float32{0.90, 0.50, 0.18, 1.0}
		}
	}

	overlayFlags := imgui.WindowFlagsNoDecoration |
		imgui.WindowFlagsNoBackground |
		imgui.WindowFlagsNoMove |
		imgui.WindowFlagsNoSavedSettings |
		imgui.WindowFlagsNoFocusOnAppearing |
		imgui.WindowFlagsNoNav |
		imgui.WindowFlagsNoInputs

	imgui.SetNextWindowPosV(imgui.NewVec2(0, 0), imgui.CondAlways, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(displaySize, imgui.CondAlways)

	if imgui.BeginV("##GlobalViewportHUDOverlay", nil, overlayFlags) {
		drawList := imgui.WindowDrawList()

		if t.IsDraggingBox {
			minX := float32(math.Min(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
			maxX := float32(math.Max(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
			minY := float32(math.Min(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))
			maxY := float32(math.Max(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))

			drawList.AddRectFilled(imgui.NewVec2(minX, minY), imgui.NewVec2(maxX, maxY), imRGBA(0, 0.55, 1.0, 0.20))
			drawList.AddRect(imgui.NewVec2(minX, minY), imgui.NewVec2(maxX, maxY), imRGBA(0, 0.75, 1.0, 0.85))
		}

		if t.ActiveOp == OpKnife && t.KnifeIsLaserDrag {
			p1 := imgui.NewVec2(t.KnifeLaserStart.X, t.KnifeLaserStart.Y)
			p2 := imgui.NewVec2(t.KnifeLaserEnd.X, t.KnifeLaserEnd.Y)
			drawList.AddLineArgs(p1, p2, imRGBA(0.0, 1.0, 1.0, 0.95), 2.5)
			drawList.AddCircleFilledV(p1, 5, imRGBA(1.0, 0.8, 0.0, 1.0), 16)
			drawList.AddCircleFilledV(p2, 5, imRGBA(0.0, 1.0, 0.5, 1.0), 16)
			drawList.AddTextVec2(imgui.NewVec2(p2.X+12, p2.Y-6), imRGBA(0, 1, 1, 1), "LASER BISECT")
		}

		if t.ActiveOp == OpKnife && t.KnifeSnapInfo != "" {
			sp := rl.GetWorldToScreen(t.KnifeCurPos, ctx.Camera.Camera)
			tagPos := imgui.NewVec2(sp.X+14, sp.Y-10)
			tagW := float32(len(t.KnifeSnapInfo)*7 + 12)
			drawList.AddRectFilledV(tagPos, imgui.NewVec2(tagPos.X+tagW, tagPos.Y+18), imRGBA(0.10, 0.12, 0.16, 0.88), 3, 0)
			drawList.AddRectV(tagPos, imgui.NewVec2(tagPos.X+tagW, tagPos.Y+18), imRGBA(1.0, 0.85, 0.20, 0.90), 3, 1.0, 0)
			drawList.AddTextVec2(imgui.NewVec2(tagPos.X+6, tagPos.Y+2), imRGBA(1, 1, 1, 1), t.KnifeSnapInfo)
		}

		topRightText := "MODE: " + modeLabel
		pillWidth := float32(len(topRightText)*7 + 24)
		topRightX := displaySize.X - pillWidth - 16.0
		topRightY := float32(148.0)

		p1 := imgui.NewVec2(topRightX, topRightY)
		p2 := imgui.NewVec2(topRightX+pillWidth, topRightY+24.0)

		drawList.AddRectFilledV(p1, p2, imRGBA(0.08, 0.10, 0.14, 0.90), 4, 0)
		drawList.AddRectV(p1, p2, imRGBA(badgeColor[0], badgeColor[1], badgeColor[2], 0.95), 4, 1.5, 0)
		drawList.AddTextVec2(imgui.NewVec2(topRightX+12, topRightY+5), imRGBA(1, 1, 1, 1), topRightText)

		if t.BannerTimer > 0 {
			banY := displaySize.Y - 58.0
			banW := float32(len(t.BannerMsg)*7 + 28)
			if banW < 220 {
				banW = 220
			}
			bn1 := imgui.NewVec2(16.0, banY)
			bn2 := imgui.NewVec2(16.0+banW, banY+28.0)

			drawList.AddRectFilledV(bn1, bn2, imRGBA(0.12, 0.16, 0.22, 0.92), 4, 0)
			drawList.AddRectV(bn1, bn2, imRGBA(0.35, 0.75, 1.0, 0.90), 4, 1.0, 0)
			drawList.AddTextVec2(imgui.NewVec2(26.0, banY+6.0), imRGBA(1, 1, 1, 1), t.BannerMsg)
		}
	}
	imgui.End()
}

func (t *EditTool) drawOutlinerNode(ctx *engine.Context, parentID int) {
	for i := range ctx.Objects {
		o := &ctx.Objects[i]
		if o.ParentID == parentID {
			if t.OutlinerSearch != "" && !strings.Contains(strings.ToLower(o.Name), strings.ToLower(t.OutlinerSearch)) {
				continue
			}

			flags := imgui.TreeNodeFlagsOpenOnArrow | imgui.TreeNodeFlagsOpenOnDoubleClick
			if t.SelectedObjects[o.ID] {
				flags |= imgui.TreeNodeFlagsSelected
			}
			if !t.hasChildren(ctx, o.ID) {
				flags |= imgui.TreeNodeFlagsLeaf
			}

			label := o.Name
			if o.Material.HasTexture {
				label = fmt.Sprintf("[Image] %s", o.Name)
			}

			isOpen := imgui.TreeNodeExStrV(fmt.Sprintf("%s##%d", label, o.ID), flags)
			if imgui.IsItemClicked() {
				shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
				if !shift {
					t.ClearAllSelections()
				}
				if t.SelectedObjects[o.ID] {
					delete(t.SelectedObjects, o.ID)
				} else {
					t.SelectedObjects[o.ID] = true
				}
				if t.SelectedObjects[o.ID] {
					ctx.SelID = o.ID
				} else if len(t.SelectedObjects) > 0 {
					for id := range t.SelectedObjects {
						ctx.SelID = id
						break
					}
				}
			}

			imgui.SameLine()
			if imgui.SmallButton(fmt.Sprintf("V##vis%d", o.ID)) {
				o.Visible = !o.Visible
			}

			if isOpen {
				t.drawOutlinerNode(ctx, o.ID)
				imgui.TreePop()
			}
		}
	}
}
