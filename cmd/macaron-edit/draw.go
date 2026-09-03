package main

import (
	"fmt"
	"math"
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
			mouseRay := rl.GetMouseRay(rl.GetMousePosition(), ctx.Camera.Camera)
			var curPoint rl.Vector3
			if ctx.RayHit {
				curPoint = ctx.HitPos
			} else {
				curPoint = t.getRayPlaneIntersection(mouseRay, ctx.Camera.Camera)
			}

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

	if t.ActiveOp == OpKnife && ctx.ActiveObject() != nil {
		obj := ctx.ActiveObject()
		for vi, v := range obj.Mesh.Vertices {
			wp := obj.TransformPointWorld(v.Position, ctx.Objects)
			col := rl.NewColor(50, 200, 255, 230)
			radius := float32(0.06)
			if vi == t.KnifeVert1 {
				col = rl.Gold
				radius = 0.12
			} else if vi == t.HoveredVert {
				col = rl.Green
				radius = 0.10
			}
			rl.DrawSphere(wp, radius, col)
		}
		if t.KnifeVert1 != -1 && t.KnifeVert1 < len(obj.Mesh.Vertices) {
			p1 := obj.TransformPointWorld(obj.Mesh.Vertices[t.KnifeVert1].Position, ctx.Objects)
			var p2 rl.Vector3
			if t.HoveredVert != -1 && t.HoveredVert < len(obj.Mesh.Vertices) {
				p2 = obj.TransformPointWorld(obj.Mesh.Vertices[t.HoveredVert].Position, ctx.Objects)
			} else if ctx.RayHit {
				p2 = ctx.HitPos
			} else {
				mouseRay := rl.GetMouseRay(rl.GetMousePosition(), ctx.Camera.Camera)
				p2 = t.getRayPlaneIntersection(mouseRay, ctx.Camera.Camera)
			}
			rl.DrawLine3D(p1, p2, rl.Green)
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
					hovFill := rl.NewColor(255, 255, 255, 30)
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
							rl.DrawLine3D(p1, p2, rl.NewColor(255, 255, 255, 180))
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
			col := rl.NewColor(90, 190, 255, 255)
			radius := float32(0.04)
			if t.SelectedVerts[vi] {
				col = rl.Yellow
				radius = 0.09
			} else if vi == t.HoveredVert {
				col = rl.White
				radius = 0.07
			}
			rl.DrawSphere(wp, radius, col)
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
			imgui.MenuItemBoolPtr("Show Distance Units on Axis", "", &t.ShowAxisUnits)
			imgui.EndMenu()
		}

		if imgui.BeginMenu("Window") {
			imgui.MenuItemBoolPtr("Controls Top Bar", "", &t.ShowTopBar)
			imgui.MenuItemBoolPtr("Outliner (Collections)", "", &t.ShowOutliner)
			imgui.MenuItemBoolPtr("Modifier Stack", "", &t.ShowModifiers)
			imgui.MenuItemBoolPtr("Reference Sheets", "", &t.ShowReferences)
			imgui.MenuItemBoolPtr("Object Inspector", "", &t.ShowInspector)
			imgui.EndMenu()
		}
		imgui.EndMainMenuBar()
	}

	if t.ShowTopBar {
		imgui.SetNextWindowPosV(imgui.NewVec2(10, 35), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(640, 95), imgui.CondFirstUseEver)
		if imgui.BeginV("Controls##topbar", &t.ShowTopBar, imgui.WindowFlagsHorizontalScrollbar) {
			modes := []string{"[1] Object Selection", "[2] Face Selection", "[3] Edge Selection", "[4] Vertex Selection"}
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
				t.ActiveOp = OpPolyDraw
				t.PolyDrawPoints = nil
				t.showBanner("PolyDraw: Click points -> press [Space] to complete face, [Esc] to cancel")
			}
			imgui.SameLine()
			if imgui.Button("Knife [K]") {
				t.ActiveOp = OpKnife
				t.KnifeVert1 = -1
				t.KnifeVert2 = -1
				t.showBanner("Knife: Click 1st vertex then 2nd vertex (no Shift needed)")
			}
			imgui.SameLine()
			if imgui.Button("Loop Cut [Ctrl+R]") {
				t.ActiveOp = OpLoopCut
				t.showBanner("Loop Cut: Hover edge ring & Click to apply")
			}
		}
		imgui.End()
	}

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
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-330, 140), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 360), imgui.CondFirstUseEver)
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
				imgui.TextDisabled("Select an object to add modifiers")
			}
		}
		imgui.End()
	}

	if t.ShowReferences {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-330, 515), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 260), imgui.CondFirstUseEver)
		if imgui.BeginV("Reference Sheets", &t.ShowReferences, imgui.WindowFlagsNone) {
			imgui.InputTextWithHint("##refpath", "Path (e.g. front.png)", &t.ManualRefPath, 0, nil)
			planes := []string{"Front (Num 1)", "Back (Ctrl+1)", "Right (Num 3)", "Left (Ctrl+3)", "Top (Num 7)", "Bottom (Ctrl+7)"}
			imgui.ComboStrarr("Plane", &t.ManualRefPlane, planes, int32(len(planes)))
			if imgui.Button("Import / Load Reference") && t.ManualRefPath != "" {
				t.importReferenceFile(ctx, t.ManualRefPath, render.AxisPlane(t.ManualRefPlane))
			}
			imgui.Separator()

			for i := range ctx.References.Images {
				ref := &ctx.References.Images[i]
				if imgui.TreeNodeExStrV(fmt.Sprintf("%s##%d", ref.Name, ref.ID), imgui.TreeNodeFlagsDefaultOpen) {
					imgui.Checkbox("Visible", &ref.Visible)
					imgui.SliderFloat("Opacity", &ref.Opacity, 0.05, 1.0)
					imgui.SliderFloat("Scale", &ref.Scale, 1.0, 50.0)
					off := [2]float32{ref.Offset.X, ref.Offset.Y}
					if imgui.DragFloat2("Offset", &off) {
						ref.Offset = rl.Vector2{X: off[0], Y: off[1]}
					}
					if imgui.SmallButton("Remove") {
						ctx.References.RemoveImage(ref.ID)
						imgui.TreePop()
						break
					}
					imgui.TreePop()
				}
			}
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
			} else {
				imgui.TextDisabled("No active object selected")
			}
		}
		imgui.End()
	}

	var modeLabel string
	var badgeColor [4]float32

	if t.ActiveOp == OpKnife {
		modeLabel = "KNIFE MODE (CLICK 2 VERTICES)"
		badgeColor = [4]float32{0.20, 0.60, 0.95, 1.0}
	} else if t.ActiveOp == OpLoopCut {
		modeLabel = "EDGE LOOP CUT MODE"
		badgeColor = [4]float32{0.85, 0.20, 0.75, 1.0}
	} else if t.ActiveOp == OpPolyDraw {
		modeLabel = "POLY DRAW ([SPACE] APPLY, [ESC] CANCEL)"
		badgeColor = [4]float32{0.95, 0.65, 0.15, 1.0}
	} else {
		switch t.Mode {
		case ModeObject:
			modeLabel = "OBJECT SELECTION"
			badgeColor = [4]float32{0.95, 0.75, 0.15, 1.0}
		case ModeFace:
			modeLabel = "FACE SELECTION"
			badgeColor = [4]float32{0.90, 0.50, 0.18, 1.0}
		case ModeEdge:
			modeLabel = "EDGE SELECTION"
			badgeColor = [4]float32{0.20, 0.85, 0.55, 1.0}
		case ModeVertex:
			modeLabel = "VERTEX SELECTION"
			badgeColor = [4]float32{0.20, 0.70, 0.95, 1.0}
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

		// 1. Box Selection Rectangle
		if t.IsDraggingBox {
			minX := float32(math.Min(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
			maxX := float32(math.Max(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
			minY := float32(math.Min(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))
			maxY := float32(math.Max(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))

			drawList.AddRectFilled(imgui.NewVec2(minX, minY), imgui.NewVec2(maxX, maxY), imRGBA(0, 0.55, 1.0, 0.20))
			drawList.AddRect(imgui.NewVec2(minX, minY), imgui.NewVec2(maxX, maxY), imRGBA(0, 0.75, 1.0, 0.85))
		}

		// 2. Top-Right Mode Indicator anchored directly under gizmo
		topRightText := "MODE: " + modeLabel
		pillWidth := float32(len(topRightText)*7 + 24)
		topRightX := displaySize.X - pillWidth - 16.0
		topRightY := float32(148.0)

		p1 := imgui.NewVec2(topRightX, topRightY)
		p2 := imgui.NewVec2(topRightX+pillWidth, topRightY+24.0)

		drawList.AddRectFilledV(p1, p2, imRGBA(0.08, 0.10, 0.14, 0.90), 4, 0)
		drawList.AddRectV(p1, p2, imRGBA(badgeColor[0], badgeColor[1], badgeColor[2], 0.95), 4, 1.5, 0)
		drawList.AddTextVec2(imgui.NewVec2(topRightX+12, topRightY+5), imRGBA(1, 1, 1, 1), topRightText)

		// 3. Bottom-Left Modal Badge
		hudBadgeY := displaySize.Y - 56.0
		hudBadgeWidth := float32(len(modeLabel)*8 + 36)
		b1 := imgui.NewVec2(16.0, hudBadgeY)
		b2 := imgui.NewVec2(16.0+hudBadgeWidth, hudBadgeY+34.0)

		drawList.AddRectFilledV(b1, b2, imRGBA(0.08, 0.10, 0.14, 0.92), 4, 0)
		drawList.AddRectFilledV(b1, imgui.NewVec2(22.0, hudBadgeY+34.0), imRGBA(badgeColor[0], badgeColor[1], badgeColor[2], 1.0), 4, 0)
		drawList.AddRectV(b1, b2, imRGBA(0.28, 0.32, 0.40, 0.90), 4, 1.0, 0)
		drawList.AddTextVec2(imgui.NewVec2(30.0, hudBadgeY+9.0), imRGBA(1, 1, 1, 1), modeLabel)

		// 4. Temporary Notification Banner
		if t.BannerTimer > 0 {
			banY := hudBadgeY - 38.0
			banW := float32(len(t.BannerMsg)*7 + 28)
			if banW < 220 {
				banW = 220
			}
			bn1 := imgui.NewVec2(16.0, banY)
			bn2 := imgui.NewVec2(16.0+banW, banY+28.0)

			drawList.AddRectFilledV(bn1, bn2, imRGBA(0.85, 0.22, 0.20, 0.92), 4, 0)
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

			isOpen := imgui.TreeNodeExStrV(fmt.Sprintf("%s##%d", o.Name, o.ID), flags)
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
