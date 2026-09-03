package main

import (
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

func (t *EditTool) handleMouseWrapping() rl.Vector2 {
	screenW := float32(rl.GetScreenWidth())
	screenH := float32(rl.GetScreenHeight())
	pos := rl.GetMousePosition()
	margin := float32(3)

	wrapOffset := rl.Vector2{}

	if pos.X <= margin {
		rl.SetMousePosition(int(screenW-margin-3), int(pos.Y))
		wrapOffset.X = -(screenW - margin*2)
	} else if pos.X >= screenW-margin {
		rl.SetMousePosition(int(margin+3), int(pos.Y))
		wrapOffset.X = (screenW - margin*2)
	}

	if pos.Y <= margin {
		rl.SetMousePosition(int(pos.X), int(screenH-margin-3))
		wrapOffset.Y = -(screenH - margin*2)
	} else if pos.Y >= screenH-margin {
		rl.SetMousePosition(int(pos.X), int(margin+3))
		wrapOffset.Y = (screenH - margin*2)
	}

	return wrapOffset
}

func (t *EditTool) completePolyDraw(ctx *engine.Context) {
	if len(t.PolyDrawPoints) < 3 {
		t.PolyDrawPoints = nil
		t.ActiveOp = OpNone
		t.showBanner("PolyDraw cancelled (needs at least 3 points)")
		return
	}

	obj := ctx.ActiveObject()
	if obj == nil {
		ctx.AddObject("PolyMesh", mesh.Data{})
		obj = ctx.ActiveObject()
	}

	invMat := rl.MatrixInvert(obj.GetWorldMatrix(ctx.Objects))
	var indices []int
	for _, pt := range t.PolyDrawPoints {
		localPt := rl.Vector3Transform(pt, invMat)
		ni := len(obj.Mesh.Vertices)
		obj.Mesh.Vertices = append(obj.Mesh.Vertices, mesh.Vertex{
			Position: localPt,
			Normal:   rl.Vector3{Y: 1},
		})
		indices = append(indices, ni)
	}

	obj.Mesh.CreateFaceFromLoop(indices)
	obj.Mesh.AutoGeneratePlanarUVs()
	obj.Mesh.RecalculateNormals()
	obj.IsDirty = true

	t.ClearAllSelections()
	t.SelectedObjects[obj.ID] = true
	ctx.SelID = obj.ID

	ctx.History.Save(ctx.Objects, ctx.SelID)
	t.showBanner("Created polygon face mesh!")
	t.PolyDrawPoints = nil
	t.ActiveOp = OpNone
}

func (t *EditTool) getRayPlaneIntersection(ray rl.Ray, cam rl.Camera3D) rl.Vector3 {
	camDir := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	planeNormal := camDir
	planePoint := cam.Target

	absX := float32(math.Abs(float64(camDir.X)))
	absY := float32(math.Abs(float64(camDir.Y)))
	absZ := float32(math.Abs(float64(camDir.Z)))

	if absY > absX && absY > absZ {
		planeNormal = rl.Vector3{Y: 1}
		planePoint = rl.Vector3{Y: t.PolyDrawPlaneY}
	} else if absX > absY && absX > absZ {
		planeNormal = rl.Vector3{X: 1}
		planePoint = rl.Vector3{X: 0}
	} else if absZ > absX && absZ > absY {
		planeNormal = rl.Vector3{Z: 1}
		planePoint = rl.Vector3{X: 0}
	}

	denom := rl.Vector3DotProduct(planeNormal, ray.Direction)
	if float32(math.Abs(float64(denom))) > 1e-5 {
		tVal := rl.Vector3DotProduct(rl.Vector3Subtract(planePoint, ray.Position), planeNormal) / denom
		if tVal > 0 {
			return rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, tVal))
		}
	}
	return rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, 10.0))
}

func (t *EditTool) Update(ctx *engine.Context, dt float32) {
	switch t.ViewMode {
	case ViewEdit:
		ctx.RenderMode = engine.RenderModeDefault
	case ViewWireframe:
		ctx.RenderMode = engine.RenderModeWireframe
	case ViewObject:
		ctx.RenderMode = engine.RenderModeObject
	case ViewXRay:
		ctx.RenderMode = engine.RenderModeXRay
	}

	if t.BannerTimer > 0 {
		t.BannerTimer -= dt
	}

	allowUI := !imgui.CurrentIO().WantCaptureMouse() && !imgui.CurrentIO().WantCaptureKeyboard()
	obj := ctx.ActiveObject()

	// Compute hovered vertex/edge BEFORE modal ops so Knife, LoopCut, etc. have fresh hover state
	t.HoveredVert = -1
	t.HoveredEdge = -1
	t.HoveredFace = ctx.HoveredFace
	t.HoveredObj = -1

	if allowUI {
		mousePos := rl.GetMousePosition()
		if t.Mode == ModeObject || t.ViewMode == ViewObject {
			bestDist := float32(1e9)
			bestID := -1
			for _, o := range ctx.Objects {
				if hit, dist, _ := o.Raycast(rl.GetMouseRay(mousePos, ctx.Camera.Camera)); hit {
					if dist < bestDist {
						bestDist = dist
						bestID = o.ID
					}
				}
			}
			t.HoveredObj = bestID
		} else if obj != nil {
			if t.Mode == ModeVertex || t.ActiveOp == OpKnife {
				bestDist := float32(20.0)
				for i, v := range obj.Mesh.Vertices {
					wp := obj.TransformPointWorld(v.Position, ctx.Objects)
					sp := rl.GetWorldToScreen(wp, ctx.Camera.Camera)
					d := rl.Vector2Distance(mousePos, sp)
					if d < bestDist {
						bestDist = d
						t.HoveredVert = i
					}
				}
			}
			if t.Mode == ModeEdge || t.ActiveOp == OpLoopCut {
				bestDist := float32(14.0)
				for i, e := range obj.Mesh.Edges {
					if e.V1 < len(obj.Mesh.Vertices) && e.V2 < len(obj.Mesh.Vertices) {
						wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
						wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
						sp1 := rl.GetWorldToScreen(wp1, ctx.Camera.Camera)
						sp2 := rl.GetWorldToScreen(wp2, ctx.Camera.Camera)

						l2 := rl.Vector2DistanceSqr(sp1, sp2)
						var d float32
						if l2 == 0 {
							d = rl.Vector2Distance(mousePos, sp1)
						} else {
							tVal := ((mousePos.X-sp1.X)*(sp2.X-sp1.X) + (mousePos.Y-sp1.Y)*(sp2.Y-sp1.Y)) / l2
							if tVal < 0 {
								d = rl.Vector2Distance(mousePos, sp1)
							} else if tVal > 1 {
								d = rl.Vector2Distance(mousePos, sp2)
							} else {
								proj := rl.Vector2{X: sp1.X + tVal*(sp2.X-sp1.X), Y: sp1.Y + tVal*(sp2.Y-sp1.Y)}
								d = rl.Vector2Distance(mousePos, proj)
							}
						}
						if d < bestDist {
							bestDist = d
							t.HoveredEdge = i
						}
					}
				}
			}
		}
	}

	if allowUI && (rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)) && rl.IsKeyPressed(rl.KeyZ) {
		if t.ViewMode == ViewXRay {
			t.ViewMode = ViewEdit
			t.showBanner("Shading: Solid Edit View")
		} else {
			t.ViewMode = ViewXRay
			t.showBanner("Shading: X-Ray Blueprint View")
		}
	} else if allowUI && rl.IsKeyPressed(rl.KeyZ) {
		if t.ViewMode == ViewWireframe {
			t.ViewMode = ViewEdit
			t.showBanner("Shading: Solid Edit View")
		} else {
			t.ViewMode = ViewWireframe
			t.showBanner("Shading: Wireframe View")
		}
	}

	if t.ActiveOp == OpPolyDraw {
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.ActiveOp = OpNone
			t.PolyDrawPoints = nil
			t.showBanner("Cancelled 2D PolyDraw")
			return
		}

		if allowUI && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			mouseRay := rl.GetMouseRay(rl.GetMousePosition(), ctx.Camera.Camera)
			var clickPoint rl.Vector3
			if ctx.RayHit {
				clickPoint = ctx.HitPos
			} else {
				tVal := (t.PolyDrawPlaneY - mouseRay.Position.Y) / mouseRay.Direction.Y
				if tVal > 0 {
					clickPoint = rl.Vector3Add(mouseRay.Position, rl.Vector3Scale(mouseRay.Direction, tVal))
				}
			}

			if len(t.PolyDrawPoints) >= 3 && rl.Vector3Distance(clickPoint, t.PolyDrawPoints[0]) < 0.5 {
				if obj == nil {
					ctx.AddObject("PolyMesh", mesh.Data{})
					obj = ctx.ActiveObject()
				}
				var indices []int
				for _, pt := range t.PolyDrawPoints {
					ni := len(obj.Mesh.Vertices)
					obj.Mesh.Vertices = append(obj.Mesh.Vertices, mesh.Vertex{Position: pt, Normal: rl.Vector3{Y: 1}})
					indices = append(indices, ni)
				}
				obj.Mesh.CreateFaceFromLoop(indices)
				obj.IsDirty = true
				ctx.History.Save(ctx.Objects, ctx.SelID)
				t.showBanner("Created polygon face from loop")
				t.PolyDrawPoints = nil
				t.ActiveOp = OpNone
				return
			}

			t.PolyDrawPoints = append(t.PolyDrawPoints, clickPoint)
			t.showBanner("PolyDraw: Click next vertex (or click start vertex to create face)")
		}
		return
	}

	if t.ActiveOp == OpKnife {
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.ActiveOp = OpNone
			t.KnifeVert1 = -1
			t.KnifeVert2 = -1
			t.showBanner("Knife tool cancelled")
			return
		}
		if obj != nil && t.HoveredVert != -1 && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			if t.KnifeVert1 == -1 {
				t.KnifeVert1 = t.HoveredVert
				t.showBanner("Knife: Click 2nd vertex to create edge")
			} else if t.KnifeVert1 != t.HoveredVert {
				t.KnifeVert2 = t.HoveredVert
				if t.connectVerts(ctx, t.KnifeVert1, t.KnifeVert2) {
					obj.IsDirty = true
					ctx.History.Save(ctx.Objects, ctx.SelID)
					t.showBanner("Connected vertices across face")
				} else {
					t.showBanner("Vertices must belong to the same face")
				}
				t.ActiveOp = OpNone
				t.KnifeVert1 = -1
				t.KnifeVert2 = -1
			}
		}
		return
	}

	if t.ActiveOp == OpLoopCut {
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.ActiveOp = OpNone
			t.LoopCutLines = nil
			t.showBanner("Loop Cut cancelled")
			return
		}

		t.LoopCutLines = nil
		if obj != nil && t.HoveredEdge != -1 && t.HoveredEdge < len(obj.Mesh.Edges) {
			e := obj.Mesh.Edges[t.HoveredEdge]
			if e.V1 < len(obj.Mesh.Vertices) && e.V2 < len(obj.Mesh.Vertices) {
				p1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
				p2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)

				if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
					if obj.Mesh.LoopCut(t.HoveredEdge, 0.5) {
						obj.IsDirty = true
						ctx.History.Save(ctx.Objects, ctx.SelID)
						t.showBanner("Loop cut applied across face ring")
					}
					t.ActiveOp = OpNone
					return
				}
				t.LoopCutLines = [][2]rl.Vector3{{p1, p2}}
			}
		}
		return
	}

	if t.ActiveOp != OpNone {
		wrapOff := t.handleMouseWrapping()
		t.AccumDelta = rl.Vector2Add(t.AccumDelta, wrapOff)

		if rl.IsKeyPressed(rl.KeyOne) {
			t.ActiveAxis = AxisX
		} else if rl.IsKeyPressed(rl.KeyTwo) {
			t.ActiveAxis = AxisY
		} else if rl.IsKeyPressed(rl.KeyThree) {
			t.ActiveAxis = AxisZ
		}

		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			t.applyModal(ctx)
			return
		}
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) {
			t.cancelModal(ctx)
			return
		}

		t.updateModalTransform(ctx)
		return
	}

	if !allowUI {
		return
	}

	mousePos := rl.GetMousePosition()
	isAlt := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !isAlt && t.ActiveOp == OpNone {
		t.DragStartPos = mousePos
		t.DragCurrentPos = mousePos
		t.IsDraggingBox = false
	}

	if rl.IsMouseButtonDown(rl.MouseButtonLeft) && !isAlt && t.ActiveOp == OpNone {
		t.DragCurrentPos = mousePos
		if rl.Vector2Distance(t.DragStartPos, t.DragCurrentPos) > 6.0 {
			t.IsDraggingBox = true
		}
	}

	if rl.IsMouseButtonReleased(rl.MouseButtonLeft) && !isAlt {
		shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
		if t.IsDraggingBox {
			t.executeBoxSelection(ctx, shift)
			t.IsDraggingBox = false
		} else {
			if t.Mode == ModeObject || t.ViewMode == ViewObject {
				if t.HoveredObj != -1 {
					if !shift {
						t.SelectedObjects = make(map[int]bool)
					}
					if t.SelectedObjects[t.HoveredObj] {
						delete(t.SelectedObjects, t.HoveredObj)
						if len(t.SelectedObjects) == 0 {
							t.SelectedObjects[t.HoveredObj] = true
							ctx.SelID = t.HoveredObj
						} else if !t.SelectedObjects[ctx.SelID] {
							for id := range t.SelectedObjects {
								ctx.SelID = id
								break
							}
						}
					} else {
						t.SelectedObjects[t.HoveredObj] = true
						ctx.SelID = t.HoveredObj
					}
				}
			} else {
				if !shift {
					t.clearSubSelections()
				}
				if t.Mode == ModeVertex && t.HoveredVert != -1 {
					if t.SelectedVerts[t.HoveredVert] {
						delete(t.SelectedVerts, t.HoveredVert)
					} else {
						t.SelectedVerts[t.HoveredVert] = true
					}
				} else if t.Mode == ModeEdge && t.HoveredEdge != -1 {
					if t.SelectedEdges[t.HoveredEdge] {
						delete(t.SelectedEdges, t.HoveredEdge)
					} else {
						t.SelectedEdges[t.HoveredEdge] = true
					}
				} else if t.Mode == ModeFace && t.HoveredFace != -1 {
					if t.SelectedFaces[t.HoveredFace] {
						delete(t.SelectedFaces, t.HoveredFace)
					} else {
						t.SelectedFaces[t.HoveredFace] = true
					}
				}
			}
		}
	}

	t.HoveredVert = -1
	t.HoveredEdge = -1
	t.HoveredFace = ctx.HoveredFace
	t.HoveredObj = -1

	if t.Mode == ModeObject || t.ViewMode == ViewObject {
		bestDist := float32(1e9)
		bestID := -1
		for _, o := range ctx.Objects {
			if hit, dist, _ := o.Raycast(rl.GetMouseRay(mousePos, ctx.Camera.Camera)); hit {
				if dist < bestDist {
					bestDist = dist
					bestID = o.ID
				}
			}
		}
		t.HoveredObj = bestID
	} else if obj != nil {
		if t.Mode == ModeVertex || t.ActiveOp == OpKnife {
			bestDist := float32(20.0)
			for i, v := range obj.Mesh.Vertices {
				wp := obj.TransformPointWorld(v.Position, ctx.Objects)
				sp := rl.GetWorldToScreen(wp, ctx.Camera.Camera)
				d := rl.Vector2Distance(mousePos, sp)
				if d < bestDist {
					bestDist = d
					t.HoveredVert = i
				}
			}
		}
		if t.Mode == ModeEdge || t.ActiveOp == OpLoopCut {
			bestDist := float32(14.0)
			for i, e := range obj.Mesh.Edges {
				if e.V1 < len(obj.Mesh.Vertices) && e.V2 < len(obj.Mesh.Vertices) {
					wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
					wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
					sp1 := rl.GetWorldToScreen(wp1, ctx.Camera.Camera)
					sp2 := rl.GetWorldToScreen(wp2, ctx.Camera.Camera)

					l2 := rl.Vector2DistanceSqr(sp1, sp2)
					var d float32
					if l2 == 0 {
						d = rl.Vector2Distance(mousePos, sp1)
					} else {
						tVal := ((mousePos.X-sp1.X)*(sp2.X-sp1.X) + (mousePos.Y-sp1.Y)*(sp2.Y-sp1.Y)) / l2
						if tVal < 0 {
							d = rl.Vector2Distance(mousePos, sp1)
						} else if tVal > 1 {
							d = rl.Vector2Distance(mousePos, sp2)
						} else {
							proj := rl.Vector2{X: sp1.X + tVal*(sp2.X-sp1.X), Y: sp1.Y + tVal*(sp2.Y-sp1.Y)}
							d = rl.Vector2Distance(mousePos, proj)
						}
					}
					if d < bestDist {
						bestDist = d
						t.HoveredEdge = i
					}
				}
			}
		}
	}

	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)

	if rl.IsKeyPressed(rl.KeyG) {
		if t.hasSelection(ctx) {
			t.startModal(ctx, OpGrab)
			t.showBanner("Grab: [1]=X [2]=Y [3]=Z axis. Shift=Fine, Ctrl=Snap")
		}
	}
	if rl.IsKeyPressed(rl.KeyR) && !ctrl {
		if t.hasSelection(ctx) {
			t.startModal(ctx, OpRotate)
			t.showBanner("Rotate: [1]=X [2]=Y [3]=Z axis. Shift=Fine, Ctrl=Snap")
		}
	}
	if rl.IsKeyPressed(rl.KeyS) {
		if t.hasSelection(ctx) {
			t.startModal(ctx, OpScale)
			t.showBanner("Scale: [1]=X [2]=Y [3]=Z axis. Shift=Fine, Ctrl=Snap")
		}
	}
	if rl.IsKeyPressed(rl.KeyD) {
		t.duplicateSelection(ctx)
	}
	if ctrl && rl.IsKeyPressed(rl.KeyR) {
		t.ActiveOp = OpLoopCut
		t.showBanner("Loop Cut Mode: Hover edge ring & Click to apply")
	}
	if rl.IsKeyPressed(rl.KeyK) {
		t.ActiveOp = OpKnife
		t.KnifeVert1 = -1
		t.KnifeVert2 = -1
		t.showBanner("Knife Mode: Click 1st vertex then 2nd vertex to connect edge")
	}
	if ctrl && rl.IsKeyPressed(rl.KeyJ) {
		t.joinSelectedObjects(ctx)
	}
	if rl.IsKeyPressed(rl.KeyP) {
		t.separateSelection(ctx)
	}
	if rl.IsKeyPressed(rl.KeyE) && t.Mode == ModeFace && len(t.SelectedFaces) > 0 && obj != nil {
		newFaces := make(map[int]bool)
		for fi := range t.SelectedFaces {
			if nfi := obj.Mesh.ExtrudeFace(fi, 0.0); nfi != -1 {
				newFaces[nfi] = true
			}
		}
		t.SelectedFaces = newFaces
		obj.IsDirty = true
		t.startModal(ctx, OpExtrude)
		t.showBanner("Extrude: Drag mouse. Shift=Fine, Ctrl=Snap")
	}
	if rl.IsKeyPressed(rl.KeyI) && t.Mode == ModeFace && len(t.SelectedFaces) > 0 && obj != nil {
		newFaces := make(map[int]bool)
		for fi := range t.SelectedFaces {
			if nfi := obj.Mesh.InsetFace(fi, 0.0); nfi != -1 {
				newFaces[nfi] = true
			}
		}
		t.SelectedFaces = newFaces
		obj.IsDirty = true
		t.startModal(ctx, OpInset)
		t.showBanner("Inset: Drag mouse. Shift=Fine, Ctrl=Snap")
	}
	if rl.IsKeyPressed(rl.KeyX) || rl.IsKeyPressed(rl.KeyDelete) {
		t.deleteSelection(ctx)
	}
}
