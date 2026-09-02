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

func (t *EditTool) Draw3D(ctx *engine.Context) {
	if t.ActiveOp == OpPolyDraw {
		for i, pt := range t.PolyDrawPoints {
			rl.DrawSphere(pt, 0.09, rl.Gold)
			if i > 0 {
				rl.DrawLine3D(t.PolyDrawPoints[i-1], pt, rl.Yellow)
			}
		}
		if len(t.PolyDrawPoints) > 0 {
			mouseRay := rl.GetMouseRay(rl.GetMousePosition(), ctx.Camera.Camera)
			var curPoint rl.Vector3
			if ctx.RayHit {
				curPoint = ctx.HitPos
			} else {
				tVal := (t.PolyDrawPlaneY - mouseRay.Position.Y) / mouseRay.Direction.Y
				if tVal > 0 {
					curPoint = rl.Vector3Add(mouseRay.Position, rl.Vector3Scale(mouseRay.Direction, tVal))
				}
			}
			rl.DrawLine3D(t.PolyDrawPoints[len(t.PolyDrawPoints)-1], curPoint, rl.Yellow)
			if len(t.PolyDrawPoints) >= 3 && rl.Vector3Distance(curPoint, t.PolyDrawPoints[0]) < 0.5 {
				rl.DrawSphere(t.PolyDrawPoints[0], 0.14, rl.Green)
			}
		}
	}

	if t.ActiveOp == OpKnife && ctx.ActiveObject() != nil {
		obj := ctx.ActiveObject()
		for vi, v := range obj.Mesh.Vertices {
			wp := obj.TransformPointWorld(v.Position, ctx.Objects)
			col := rl.NewColor(90, 200, 255, 200)
			radius := float32(0.05)
			if vi == t.KnifeVert1 {
				col = rl.Yellow
				radius = 0.10
			} else if vi == t.HoveredVert {
				col = rl.Green
				radius = 0.09
			}
			rl.DrawSphere(wp, radius, col)
		}
		if t.KnifeVert1 != -1 && t.KnifeVert1 < len(obj.Mesh.Vertices) {
			p1 := obj.TransformPointWorld(obj.Mesh.Vertices[t.KnifeVert1].Position, ctx.Objects)
			if t.HoveredVert != -1 && t.HoveredVert < len(obj.Mesh.Vertices) {
				p2 := obj.TransformPointWorld(obj.Mesh.Vertices[t.HoveredVert].Position, ctx.Objects)
				rl.DrawLine3D(p1, p2, rl.Green)
			}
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
					yellowTint := rl.NewColor(255, 220, 30, 130)
					for _, f := range m.Faces {
						if len(f.Indices) < 3 {
							continue
						}
						p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, ctx.Objects)
						for j := 1; j < len(f.Indices)-1; j++ {
							p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, ctx.Objects)
							rl.DrawTriangle3D(p0, p1, p2, yellowTint)
						}
					}
					t.drawSilhouetteOutline(ctx, &o, rl.Gold)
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
				radius = 0.08
			} else if vi == t.HoveredVert {
				col = rl.White
				radius = 0.06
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
				col := rl.NewColor(255, 220, 30, 160)
				if isHov && !isSel {
					col = rl.NewColor(255, 255, 255, 80)
				}

				p0 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[0]].Position, ctx.Objects)
				for j := 1; j < len(f.Indices)-1; j++ {
					p1 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[j]].Position, ctx.Objects)
					p2 := obj.TransformPointWorld(obj.Mesh.Vertices[f.Indices[j+1]].Position, ctx.Objects)
					rl.DrawTriangle3D(p0, p1, p2, col)
				}
			}
		}
	}
}

func (t *EditTool) DrawUI(ctx *engine.Context) {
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
		imgui.SetNextWindowSizeV(imgui.NewVec2(760, 70), imgui.CondFirstUseEver)
		if imgui.BeginV("Controls##topbar", &t.ShowTopBar, imgui.WindowFlagsNoResize) {
			modes := []string{"Object (G/R/S)", "Vertex", "Edge", "Face"}
			curMode := int32(t.Mode)
			imgui.SetNextItemWidth(130)
			if imgui.BeginComboV("Mode", modes[curMode], 0) {
				for i, m := range modes {
					if imgui.SelectableBoolV(m, i == int(curMode), 0, imgui.NewVec2(0, 0)) {
						t.Mode = SelectMode(i)
						t.clearSubSelections()
					}
				}
				imgui.EndCombo()
			}

			imgui.SameLine()
			views := []string{"Edit View", "Wireframe [Z]", "Object View", "X-Ray [Alt+Z]"}
			curView := int32(t.ViewMode)
			imgui.SetNextItemWidth(130)
			if imgui.BeginComboV("View", views[curView], 0) {
				for i, v := range views {
					if imgui.SelectableBoolV(v, i == int(curView), 0, imgui.NewVec2(0, 0)) {
						t.ViewMode = ViewMode(i)
					}
				}
				imgui.EndCombo()
			}

			imgui.SameLine()
			if imgui.Button("Draw Face (Poly)") {
				t.ActiveOp = OpPolyDraw
				t.PolyDrawPoints = nil
				t.showBanner("PolyDraw: Click to place vertices -> close on start point to create face")
			}
			imgui.SameLine()
			if imgui.Button("Loop Cut [Ctrl+R]") {
				t.ActiveOp = OpLoopCut
				t.showBanner("Loop Cut: Hover edge ring & Click to apply")
			}
			imgui.SameLine()
			if imgui.Button("Knife [K]") {
				t.ActiveOp = OpKnife
				t.KnifeVert1 = -1
				t.KnifeVert2 = -1
				t.showBanner("Knife: Pick 1st vertex then 2nd vertex to connect edge")
			}
		}
		imgui.End()
	}

	if t.ShowOutliner {
		imgui.SetNextWindowPosV(imgui.NewVec2(10, 115), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(320, 390), imgui.CondFirstUseEver)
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
		imgui.SetNextWindowPosV(imgui.NewVec2(1040, 35), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 380), imgui.CondFirstUseEver)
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
		imgui.SetNextWindowPosV(imgui.NewVec2(1040, 425), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(310, 270), imgui.CondFirstUseEver)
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

	if t.IsDraggingBox {
		minX := int32(math.Min(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
		maxX := int32(math.Max(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
		minY := int32(math.Min(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))
		maxY := int32(math.Max(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))
		w, h := maxX-minX, maxY-minY

		rl.DrawRectangle(minX, minY, w, h, rl.NewColor(0, 140, 255, 45))
		rl.DrawRectangleLines(minX, minY, w, h, rl.NewColor(0, 180, 255, 220))
	}

	screenH := float32(rl.GetScreenHeight())
	hudBadgeY := int32(screenH) - 62
	var modeLabel string
	var badgeColor rl.Color

	if t.ActiveOp == OpKnife {
		modeLabel = "KNIFE MODE (PICK 2 VERTICES)"
		badgeColor = rl.NewColor(40, 140, 240, 240)
	} else if t.ActiveOp == OpLoopCut {
		modeLabel = "EDGE LOOP CUT MODE"
		badgeColor = rl.NewColor(210, 40, 180, 240)
	} else if t.ActiveOp == OpPolyDraw {
		modeLabel = "POLY DRAW (VERTEX-TO-FACE CREATOR)"
		badgeColor = rl.NewColor(240, 160, 20, 240)
	} else {
		switch t.Mode {
		case ModeObject:
			modeLabel = "OBJECT MODE"
			badgeColor = rl.NewColor(240, 180, 30, 240)
		case ModeVertex:
			modeLabel = "VERTEX EDIT"
			badgeColor = rl.NewColor(40, 170, 240, 240)
		case ModeEdge:
			modeLabel = "EDGE EDIT"
			badgeColor = rl.NewColor(40, 210, 140, 240)
		case ModeFace:
			modeLabel = "FACE EDIT"
			badgeColor = rl.NewColor(230, 120, 40, 240)
		}
	}

	textW := rl.MeasureText(modeLabel, 20)
	rl.DrawRectangle(16, hudBadgeY, textW+32, 36, rl.NewColor(18, 20, 26, 230))
	rl.DrawRectangle(16, hudBadgeY, 6, 36, badgeColor)
	rl.DrawRectangleLines(16, hudBadgeY, textW+32, 36, rl.NewColor(60, 65, 75, 255))
	rl.DrawText(modeLabel, 30, hudBadgeY+8, 20, rl.White)

	if t.BannerTimer > 0 {
		rl.DrawRectangle(16, hudBadgeY-44, 600, 32, rl.NewColor(220, 60, 50, 240))
		rl.DrawText(t.BannerMsg, 26, hudBadgeY-36, 12, rl.White)
	}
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
					t.SelectedObjects = make(map[int]bool)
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
				t.clearSubSelections()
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
