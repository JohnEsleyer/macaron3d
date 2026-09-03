package main

import (
	"fmt"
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

// computeKnifeCursorAndSnaps calculates magnetic vertex/edge/midpoint snaps and angle constraints
func (t *EditTool) computeKnifeCursorAndSnaps(ctx *engine.Context, mousePos rl.Vector2) (rl.Vector3, int, int) {
	obj := ctx.ActiveObject()
	t.KnifeSnapType = SnapNone
	t.KnifeSnapInfo = ""
	t.KnifeSnapPercent = 0

	var bestPos rl.Vector3
	bestVert := -1
	bestFace := ctx.HoveredFace
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) || t.KnifeAngleLocked

	// 1. Check Vertex Magnetic Snapping (< 22px)
	if obj != nil {
		bestDist := float32(22.0)
		for vi, v := range obj.Mesh.Vertices {
			wp := obj.TransformPointWorld(v.Position, ctx.Objects)
			sp := rl.GetWorldToScreen(wp, ctx.Camera.Camera)
			d := rl.Vector2Distance(mousePos, sp)
			if d < bestDist {
				bestDist = d
				bestPos = wp
				bestVert = vi
				t.KnifeSnapType = SnapVertex
				t.KnifeSnapInfo = fmt.Sprintf("Vertex #%d", vi)
			}
		}
	}

	// 2. Check Edge Magnetic & Midpoint Snapping (< 16px)
	if t.KnifeSnapType == SnapNone && obj != nil {
		bestEdgeDist := float32(16.0)
		for _, e := range obj.Mesh.Edges {
			if e.V1 < len(obj.Mesh.Vertices) && e.V2 < len(obj.Mesh.Vertices) {
				wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
				wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
				sp1 := rl.GetWorldToScreen(wp1, ctx.Camera.Camera)
				sp2 := rl.GetWorldToScreen(wp2, ctx.Camera.Camera)

				l2 := rl.Vector2DistanceSqr(sp1, sp2)
				if l2 > 0 {
					tVal := ((mousePos.X-sp1.X)*(sp2.X-sp1.X) + (mousePos.Y-sp1.Y)*(sp2.Y-sp1.Y)) / l2
					if tVal >= 0.0 && tVal <= 1.0 {
						proj := rl.Vector2{X: sp1.X + tVal*(sp2.X-sp1.X), Y: sp1.Y + tVal*(sp2.Y-sp1.Y)}
						d := rl.Vector2Distance(mousePos, proj)
						if d < bestEdgeDist {
							bestEdgeDist = d
							fac := tVal

							// Midpoint Snap: within 8% of center OR holding Ctrl
							if (fac >= 0.42 && fac <= 0.58) || (ctrl && fac >= 0.35 && fac <= 0.65) {
								fac = 0.5
								t.KnifeSnapType = SnapEdgeMidpoint
								t.KnifeSnapInfo = "Midpoint (50.0%)"
							} else if ctrl {
								// Incremental snap (25%, 75%)
								if fac < 0.35 {
									fac = 0.25
								} else {
									fac = 0.75
								}
								t.KnifeSnapType = SnapEdgePercent
								t.KnifeSnapInfo = fmt.Sprintf("Edge (%.1f%%)", fac*100)
							} else {
								t.KnifeSnapType = SnapEdgePercent
								t.KnifeSnapInfo = fmt.Sprintf("Edge (%.1f%%)", fac*100)
							}

							t.KnifeSnapPercent = fac
							bestPos = rl.Vector3Add(wp1, rl.Vector3Scale(rl.Vector3Subtract(wp2, wp1), fac))
						}
					}
				}
			}
		}
	}

	// 3. Fallback: Raycast hit on mesh face or screen-ray plane
	if t.KnifeSnapType == SnapNone {
		if ctx.RayHit {
			bestPos = ctx.HitPos
		} else {
			mouseRay := rl.GetMouseRay(mousePos, ctx.Camera.Camera)
			bestPos = t.getRayPlaneIntersection(mouseRay, ctx.Camera.Camera)
		}
	}

	// 4. Angle Constraint (15 / 45 / 90 degrees relative to previous point in screen space)
	if shift && len(t.KnifeChain) > 0 {
		lastP := t.KnifeChain[len(t.KnifeChain)-1].PosWorld
		spPrev := rl.GetWorldToScreen(lastP, ctx.Camera.Camera)
		spCur := rl.GetWorldToScreen(bestPos, ctx.Camera.Camera)
		dx := spCur.X - spPrev.X
		dy := spCur.Y - spPrev.Y
		angle := float32(math.Atan2(float64(dy), float64(dx)))
		snapAngle := float32(math.Round(float64(angle)/(math.Pi/4.0))) * (math.Pi / 4.0)
		dist := rl.Vector2Distance(spPrev, spCur)
		newSp := rl.Vector2{
			X: spPrev.X + float32(math.Cos(float64(snapAngle)))*dist,
			Y: spPrev.Y + float32(math.Sin(float64(snapAngle)))*dist,
		}
		mouseRay := rl.GetMouseRay(newSp, ctx.Camera.Camera)
		if ctx.RayHit {
			bestPos = ctx.HitPos
		} else {
			bestPos = t.getRayPlaneIntersection(mouseRay, ctx.Camera.Camera)
		}
	}

	return bestPos, bestFace, bestVert
}

func (t *EditTool) commitKnifeChain(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil || len(t.KnifeChain) < 2 {
		t.KnifeChain = nil
		t.ActiveOp = OpNone
		t.showBanner("Knife: Cut cancelled (requires at least 2 points)")
		return
	}

	invMat := rl.MatrixInvert(obj.GetWorldMatrix(ctx.Objects))
	cutsMade := 0

	for i := 0; i < len(t.KnifeChain)-1; i++ {
		p1World := t.KnifeChain[i].PosWorld
		p2World := t.KnifeChain[i+1].PosWorld
		p1Local := rl.Vector3Transform(p1World, invMat)
		p2Local := rl.Vector3Transform(p2World, invMat)

		targetFace := t.KnifeChain[i+1].FaceIdx
		if targetFace == -1 {
			targetFace = t.KnifeChain[i].FaceIdx
		}

		if targetFace != -1 && targetFace < len(obj.Mesh.Faces) {
			if obj.Mesh.KnifeCut(targetFace, p1Local, p2Local) {
				cutsMade++
			}
		} else {
			v1 := len(obj.Mesh.Vertices)
			obj.Mesh.Vertices = append(obj.Mesh.Vertices, mesh.Vertex{Position: p1Local, Normal: rl.Vector3{Y: 1}})
			v2 := len(obj.Mesh.Vertices)
			obj.Mesh.Vertices = append(obj.Mesh.Vertices, mesh.Vertex{Position: p2Local, Normal: rl.Vector3{Y: 1}})
			obj.Mesh.Edges = append(obj.Mesh.Edges, mesh.Edge{V1: v1, V2: v2})
			cutsMade++
		}
	}

	obj.Mesh.RebuildEdges()
	obj.Mesh.RecalculateNormals()
	obj.IsDirty = true
	ctx.History.Save(ctx.Objects, ctx.SelID)

	t.showBanner(fmt.Sprintf("Knife: Committed %d cuts successfully! [Space]", cutsMade))
	t.KnifeChain = nil
	t.ActiveOp = OpNone
}

func (t *EditTool) executeLaserSlice(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		t.ActiveOp = OpNone
		return
	}

	cam := ctx.Camera.Camera
	ray1 := rl.GetMouseRay(t.KnifeLaserStart, cam)
	ray2 := rl.GetMouseRay(t.KnifeLaserEnd, cam)

	// Plane defined by camera center and the two laser rays
	p1 := ray1.Position
	p2 := rl.Vector3Add(ray1.Position, ray1.Direction)
	p3 := rl.Vector3Add(ray2.Position, ray2.Direction)

	v1 := rl.Vector3Subtract(p2, p1)
	v2 := rl.Vector3Subtract(p3, p1)
	worldPlaneNorm := rl.Vector3Normalize(rl.Vector3CrossProduct(v1, v2))

	invMat := rl.MatrixInvert(obj.GetWorldMatrix(ctx.Objects))
	localPlanePoint := rl.Vector3Transform(p1, invMat)
	localPlaneNorm := rl.Vector3Normalize(rl.Vector3Transform(worldPlaneNorm, rl.MatrixTranspose(obj.GetWorldMatrix(ctx.Objects))))

	viewDir := rl.Vector3Subtract(cam.Position, cam.Target)
	cuts := obj.Mesh.BisectPlane(localPlanePoint, localPlaneNorm, t.KnifeCutThrough, viewDir)

	if cuts > 0 {
		obj.IsDirty = true
		ctx.History.Save(ctx.Objects, ctx.SelID)
		t.showBanner(fmt.Sprintf("Laser Slice: Bisected %d faces cleanly!", cuts))
	} else {
		t.showBanner("Laser Slice: No faces intersected")
	}

	t.KnifeChain = nil
	t.ActiveOp = OpNone
	t.KnifeIsLaserDrag = false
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

	ctx.AllowFaceHover = (t.Mode == ModeFace)

	if t.BannerTimer > 0 {
		t.BannerTimer -= dt
	}

	if ctx.ActiveObject() == nil && len(ctx.Objects) > 0 {
		ctx.SelID = ctx.Objects[0].ID
		t.SelectedObjects = map[int]bool{ctx.SelID: true}
	}

	allowUI := !imgui.CurrentIO().WantCaptureMouse() && !imgui.CurrentIO().WantCaptureKeyboard()
	obj := ctx.ActiveObject()

	t.HoveredVert = -1
	t.HoveredEdge = -1
	t.HoveredFace = -1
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
			if t.Mode == ModeVertex {
				bestDist := float32(28.0)
				for i, v := range obj.Mesh.Vertices {
					wp := obj.TransformPointWorld(v.Position, ctx.Objects)
					sp := rl.GetWorldToScreen(wp, ctx.Camera.Camera)
					d := rl.Vector2Distance(mousePos, sp)
					if d < bestDist {
						bestDist = d
						t.HoveredVert = i
					}
				}
			} else if t.Mode == ModeEdge || t.ActiveOp == OpLoopCut {
				bestDist := float32(20.0)
				for i, e := range obj.Mesh.Edges {
					if e.V1 < len(obj.Mesh.Vertices) && e.V2 < len(obj.Mesh.Vertices) {
						wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
						wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
						sp1 := rl.GetWorldToScreen(wp1, ctx.Camera.Camera)
						sp2 := rl.GetWorldToScreen(wp2, ctx.Camera.Camera)

						l2 := rl.Vector2DistanceSqr(sp1, sp2)
						if l2 > 0 {
							tVal := ((mousePos.X-sp1.X)*(sp2.X-sp1.X) + (mousePos.Y-sp1.Y)*(sp2.Y-sp1.Y)) / l2
							if tVal >= 0 && tVal <= 1 {
								proj := rl.Vector2{X: sp1.X + tVal*(sp2.X-sp1.X), Y: sp1.Y + tVal*(sp2.Y-sp1.Y)}
								d := rl.Vector2Distance(mousePos, proj)
								if d < bestDist {
									bestDist = d
									t.HoveredEdge = i
								}
							}
						}
					}
				}
			} else if t.Mode == ModeFace {
				t.HoveredFace = ctx.HoveredFace
			}
		}
	}

	if allowUI && (rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)) && rl.IsKeyPressed(rl.KeyZ) {
		if t.ViewMode == ViewXRay {
			t.ViewMode = ViewEdit
			t.showBanner("Shading: Solid Edit View")
		} else {
			t.ViewMode = ViewXRay
			t.showBanner("Shading: X-Ray View")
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
			t.showBanner("Cancelled PolyDraw")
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
				t.completePolyDraw(ctx)
				return
			}

			t.PolyDrawPoints = append(t.PolyDrawPoints, clickPoint)
			t.showBanner("PolyDraw: Click next vertex (or click start vertex / [Space] to create face)")
		}
		if rl.IsKeyPressed(rl.KeySpace) {
			t.completePolyDraw(ctx)
		}
		return
	}

	// ==========================================
	// ADVANCED KNIFE TOOL LOGIC
	// ==========================================
	if t.ActiveOp == OpKnife {
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.ActiveOp = OpNone
			t.KnifeChain = nil
			t.KnifeIsLaserDrag = false
			t.showBanner("Knife tool cancelled")
			return
		}

		// Cut-Through Mode Toggle ('C')
		if rl.IsKeyPressed(rl.KeyC) {
			t.KnifeCutThrough = !t.KnifeCutThrough
			if t.KnifeCutThrough {
				t.showBanner("Knife: Cut-Through Mode ON (Front + Back bisect)")
			} else {
				t.showBanner("Knife: Cut-Through Mode OFF (Visible faces only)")
			}
		}

		// Angle Constraint Toggle ('A')
		if rl.IsKeyPressed(rl.KeyA) {
			t.KnifeAngleLocked = !t.KnifeAngleLocked
			if t.KnifeAngleLocked {
				t.showBanner("Knife: Angle Lock ON (45° / 90° increments)")
			} else {
				t.showBanner("Knife: Angle Lock OFF")
			}
		}

		// Space or Enter: Commit multi-cut chain
		if rl.IsKeyPressed(rl.KeySpace) || rl.IsKeyPressed(rl.KeyEnter) {
			t.commitKnifeChain(ctx)
			return
		}

		mousePos := rl.GetMousePosition()
		curPos, curFace, curVert := t.computeKnifeCursorAndSnaps(ctx, mousePos)
		t.KnifeCurPos = curPos

		// Laser drag start
		if allowUI && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && len(t.KnifeChain) == 0 {
			t.KnifeLaserStart = mousePos
			t.KnifeLaserEnd = mousePos
			t.KnifeIsLaserDrag = false
		}

		// Laser drag track
		if allowUI && rl.IsMouseButtonDown(rl.MouseButtonLeft) && len(t.KnifeChain) == 0 {
			t.KnifeLaserEnd = mousePos
			if rl.Vector2Distance(t.KnifeLaserStart, t.KnifeLaserEnd) > 18.0 {
				t.KnifeIsLaserDrag = true
			}
		}

		// Laser drag release -> Execute Laser Bisect
		if allowUI && rl.IsMouseButtonReleased(rl.MouseButtonLeft) && t.KnifeIsLaserDrag {
			t.executeLaserSlice(ctx)
			return
		}

		// Single Click -> Add point to continuous knife chain
		if allowUI && rl.IsMouseButtonReleased(rl.MouseButtonLeft) && !t.KnifeIsLaserDrag {
			t.KnifeChain = append(t.KnifeChain, KnifePoint{
				PosWorld: curPos,
				FaceIdx:  curFace,
				VertIdx:  curVert,
			})
			t.showBanner(fmt.Sprintf("Knife: Added point %d. Press [Space]/[Enter] to commit, [C] Cut-Through", len(t.KnifeChain)))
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
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.cancelModal(ctx)
			return
		}

		t.updateModalTransform(ctx)
		return
	}

	if !allowUI {
		return
	}

	if rl.IsKeyPressed(rl.KeyOne) {
		t.SetSelectionMode(ModeObject)
		t.showBanner("Mode: Object Mode [1]")
	} else if rl.IsKeyPressed(rl.KeyTwo) {
		t.SetSelectionMode(ModeVertex)
		t.showBanner("Mode: Vertex Mode [2]")
	} else if rl.IsKeyPressed(rl.KeyThree) {
		t.SetSelectionMode(ModeEdge)
		t.showBanner("Mode: Edge Mode [3]")
	} else if rl.IsKeyPressed(rl.KeyFour) {
		t.SetSelectionMode(ModeFace)
		t.showBanner("Mode: Face Mode [4]")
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
							ctx.SelID = -1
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
				} else if !shift {
					t.SelectedObjects = make(map[int]bool)
					ctx.SelID = -1
				}
			} else {
				if t.Mode == ModeVertex {
					if t.HoveredVert != -1 {
						if !shift {
							t.clearSubSelections()
							t.SelectedVerts[t.HoveredVert] = true
						} else {
							if t.SelectedVerts[t.HoveredVert] {
								delete(t.SelectedVerts, t.HoveredVert)
							} else {
								t.SelectedVerts[t.HoveredVert] = true
							}
						}
					} else if !shift {
						t.clearSubSelections()
					}
				} else if t.Mode == ModeEdge {
					if t.HoveredEdge != -1 {
						if !shift {
							t.clearSubSelections()
							t.SelectedEdges[t.HoveredEdge] = true
						} else {
							if t.SelectedEdges[t.HoveredEdge] {
								delete(t.SelectedEdges, t.HoveredEdge)
							} else {
								t.SelectedEdges[t.HoveredEdge] = true
							}
						}
					} else if !shift {
						t.clearSubSelections()
					}
				} else if t.Mode == ModeFace {
					if t.HoveredFace != -1 {
						if !shift {
							t.clearSubSelections()
							t.SelectedFaces[t.HoveredFace] = true
						} else {
							if t.SelectedFaces[t.HoveredFace] {
								delete(t.SelectedFaces, t.HoveredFace)
							} else {
								t.SelectedFaces[t.HoveredFace] = true
							}
						}
					} else if !shift {
						t.clearSubSelections()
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
		t.KnifeChain = nil
		t.KnifeIsLaserDrag = false
		t.showBanner("Knife Mode: Click chain points (or Drag to Laser Slice) | [Space]=Commit [C]=Cut-Through")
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
