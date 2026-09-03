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

func (t *EditTool) getPolyDrawRayIntersection(ctx *engine.Context, mousePos rl.Vector2) rl.Vector3 {
	cam := ctx.Camera.Camera
	mouseRay := rl.GetMouseRay(mousePos, cam)

	if t.PolyDraw.SnapToSurface && ctx.RayHit {
		return ctx.HitPos
	}

	fwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	absX := float32(math.Abs(float64(fwd.X)))
	absY := float32(math.Abs(float64(fwd.Y)))
	absZ := float32(math.Abs(float64(fwd.Z)))

	var planeNorm rl.Vector3
	var planePoint rl.Vector3

	if absY > absX && absY > absZ {
		planeNorm = rl.Vector3{Y: 1}
		planePoint = rl.Vector3{Y: cam.Target.Y}
	} else if absX > absY && absX > absZ {
		planeNorm = rl.Vector3{X: 1}
		planePoint = rl.Vector3{X: cam.Target.X}
	} else if absZ > absX && absZ > absY {
		planeNorm = rl.Vector3{Z: 1}
		planePoint = rl.Vector3{Z: cam.Target.Z}
	} else {
		planeNorm = fwd
		planePoint = cam.Target
	}

	denom := rl.Vector3DotProduct(planeNorm, mouseRay.Direction)
	var hitPos rl.Vector3
	if float32(math.Abs(float64(denom))) > 1e-5 {
		tVal := rl.Vector3DotProduct(rl.Vector3Subtract(planePoint, mouseRay.Position), planeNorm) / denom
		hitPos = rl.Vector3Add(mouseRay.Position, rl.Vector3Scale(mouseRay.Direction, tVal))
	} else {
		hitPos = rl.Vector3Add(mouseRay.Position, rl.Vector3Scale(mouseRay.Direction, 10.0))
	}

	if t.PolyDraw.SnapToGrid && t.PolyDraw.GridStep > 0 {
		step := t.PolyDraw.GridStep
		hitPos.X = float32(math.Round(float64(hitPos.X/step))) * step
		hitPos.Y = float32(math.Round(float64(hitPos.Y/step))) * step
		hitPos.Z = float32(math.Round(float64(hitPos.Z/step))) * step
	}

	return hitPos
}

func (t *EditTool) completePolyDraw(ctx *engine.Context) {
	if len(t.PolyDrawPoints) < 3 {
		t.PolyDrawPoints = nil
		t.endModalLocked(ctx, true)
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

	if t.PolyDraw.AutoExtrude && t.PolyDraw.ExtrudeDistance > 0 {
		newFaceIdx := len(obj.Mesh.Faces) - 1
		obj.Mesh.ExtrudeFace(newFaceIdx, t.PolyDraw.ExtrudeDistance)
	}

	obj.IsDirty = true
	t.ClearAllSelections()
	t.SelectedObjects[obj.ID] = true
	ctx.SelID = obj.ID

	ctx.History.Save(ctx.Objects, ctx.SelID)
	t.showBanner("Created polygon face mesh!")
	t.PolyDrawPoints = nil
	t.endModalLocked(ctx, false)
}

func (t *EditTool) computeKnifeCursorAndSnaps(ctx *engine.Context, mousePos rl.Vector2) (rl.Vector3, int, int) {
	obj := ctx.ActiveObject()
	t.KnifeSnapType = SnapNone
	t.KnifeSnapInfo = ""
	t.KnifeSnapPercent = 0

	var bestPos rl.Vector3
	bestVert := -1
	bestFace := ctx.HoveredFace
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) || t.Knife.AngleConstraint

	snapRad := t.Knife.SnapRadiusPixels
	if snapRad <= 0 {
		snapRad = 24.0
	}

	if t.Knife.SnapVertices && obj != nil {
		bestDist := snapRad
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

	if t.KnifeSnapType == SnapNone && obj != nil && (t.Knife.SnapMidpoints || t.Knife.SnapIncrements) {
		bestEdgeDist := snapRad * 0.75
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

							if t.Knife.SnapMidpoints && ((fac >= 0.42 && fac <= 0.58) || (ctrl && fac >= 0.35 && fac <= 0.65)) {
								fac = 0.5
								t.KnifeSnapType = SnapEdgeMidpoint
								t.KnifeSnapInfo = "Midpoint (50.0%)"
							} else if t.Knife.SnapIncrements && ctrl {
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

	if t.KnifeSnapType == SnapNone {
		if ctx.RayHit {
			bestPos = ctx.HitPos
		} else {
			bestPos = t.getPolyDrawRayIntersection(ctx, mousePos)
		}
	}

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
		bestPos = t.getPolyDrawRayIntersection(ctx, newSp)
	}

	return bestPos, bestFace, bestVert
}

// findLoopCutHoverEdge returns the nearest mesh edge to the cursor in
// screen space (20px threshold), or -1. Used by the Loop Cut modal,
// which runs while the idle hover pass is suspended.
func (t *EditTool) findLoopCutHoverEdge(ctx *engine.Context, obj *mesh.Object, mousePos rl.Vector2) int {
	best := -1
	bestDist := float32(20.0)
	for i, e := range obj.Mesh.Edges {
		if e.V1 >= len(obj.Mesh.Vertices) || e.V2 >= len(obj.Mesh.Vertices) {
			continue
		}
		wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
		wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
		sp1 := rl.GetWorldToScreen(wp1, ctx.Camera.Camera)
		sp2 := rl.GetWorldToScreen(wp2, ctx.Camera.Camera)
		l2 := rl.Vector2DistanceSqr(sp1, sp2)
		if l2 <= 0 {
			continue
		}
		tVal := ((mousePos.X-sp1.X)*(sp2.X-sp1.X) + (mousePos.Y-sp1.Y)*(sp2.Y-sp1.Y)) / l2
		if tVal < 0 || tVal > 1 {
			continue
		}
		proj := rl.Vector2{X: sp1.X + tVal*(sp2.X-sp1.X), Y: sp1.Y + tVal*(sp2.Y-sp1.Y)}
		if d := rl.Vector2Distance(mousePos, proj); d < bestDist {
			bestDist = d
			best = i
		}
	}
	return best
}

func (t *EditTool) commitKnifeChain(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil || len(t.KnifeChain) < 2 {
		t.KnifeChain = nil
		t.endModalLocked(ctx, true)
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
		} else if !t.Knife.SingleFaceOnly {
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

	t.showBanner(fmt.Sprintf("Knife: Committed %d cuts successfully!", cutsMade))
	t.KnifeChain = nil
	t.endModalLocked(ctx, false)
}

func (t *EditTool) executeLaserSlice(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		t.endModalLocked(ctx, true)
		return
	}

	cam := ctx.Camera.Camera
	ray1 := rl.GetMouseRay(t.KnifeLaserStart, cam)
	ray2 := rl.GetMouseRay(t.KnifeLaserEnd, cam)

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
	cuts := obj.Mesh.BisectPlane(localPlanePoint, localPlaneNorm, t.Knife.CutThrough, viewDir)

	if cuts > 0 {
		obj.IsDirty = true
		ctx.History.Save(ctx.Objects, ctx.SelID)
		t.showBanner(fmt.Sprintf("Laser Slice: Bisected %d faces cleanly!", cuts))
	} else {
		t.showBanner("Laser Slice: No faces intersected")
	}

	t.KnifeChain = nil
	t.KnifeIsLaserDrag = false
	t.endModalLocked(ctx, false)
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

	// Empty selection (ctx.SelID == -1) is valid: never auto-reselect here.

	allowUI := !imgui.CurrentIO().WantCaptureMouse() && !imgui.CurrentIO().WantCaptureKeyboard()
	obj := ctx.ActiveObject()

	t.HoveredVert = -1
	t.HoveredEdge = -1
	t.HoveredFace = -1
	t.HoveredObj = -1

	// Hover detection: only when fully idle (no modal op running)
	if allowUI && t.ActiveOp == OpNone && ctx.IsIdle() {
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
			} else if t.Mode == ModeEdge {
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

	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	alt := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)

	// Explicit chord: Ctrl+S saves the project (mesh.obj and macaron.json).
	if allowUI && !ctx.WasShortcutConsumed() && ctrl && !alt && rl.IsKeyPressed(rl.KeyS) {
		t.saveProject(ctx)
	}

	// Shading toggles. The engine consumes Ctrl+Z / Ctrl+Shift+Z / Ctrl+Y
	// for Undo/Redo before tools run; skip bare-key handling that frame so
	// Ctrl+Z can never also toggle wireframe. Bare Z requires NO modifiers
	// (Ctrl, Alt, Shift) via ctx.IsKeyTriggered.
	if allowUI && !ctx.WasShortcutConsumed() {
		if alt && !ctrl && rl.IsKeyPressed(rl.KeyZ) {
			if t.ViewMode == ViewXRay {
				t.ViewMode = ViewEdit
				t.showBanner("Shading: Solid Edit View")
			} else {
				t.ViewMode = ViewXRay
				t.showBanner("Shading: X-Ray View")
			}
		} else if ctx.IsKeyTriggered(rl.KeyZ) {
			if t.ViewMode == ViewWireframe {
				t.ViewMode = ViewEdit
				t.showBanner("Shading: Solid Edit View")
			} else {
				t.ViewMode = ViewWireframe
				t.showBanner("Shading: Wireframe View")
			}
		}
	}

	// ----------------------------------------------------
	// 1. POLY DRAW (MUTUALLY EXCLUSIVE OPERATION)
	// ----------------------------------------------------
	if t.ActiveOp == OpPolyDraw {
		t.IsDraggingBox = false
		t.PotentialBoxSelect = false
		if ctx.IsIdle() {
			ctx.ForceAcquireOp(OpPolyDraw.String())
		}

		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.PolyDrawPoints = nil
			t.endModalLocked(ctx, true)
			t.showBanner("Cancelled PolyDraw")
			return
		}

		if rl.IsKeyPressed(rl.KeyBackspace) && len(t.PolyDrawPoints) > 0 {
			t.PolyDrawPoints = t.PolyDrawPoints[:len(t.PolyDrawPoints)-1]
			t.showBanner("PolyDraw: Removed last point")
		}

		if allowUI && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			clickPoint := t.getPolyDrawRayIntersection(ctx, rl.GetMousePosition())
			if len(t.PolyDrawPoints) >= 3 && rl.Vector3Distance(clickPoint, t.PolyDrawPoints[0]) < 0.5 {
				t.completePolyDraw(ctx)
				return
			}
			t.PolyDrawPoints = append(t.PolyDrawPoints, clickPoint)
			t.showBanner(fmt.Sprintf("PolyDraw: Point %d placed. [Space]=Complete, [Backspace]=Undo Point", len(t.PolyDrawPoints)))
		}
		if rl.IsKeyPressed(rl.KeySpace) || rl.IsKeyPressed(rl.KeyEnter) {
			t.completePolyDraw(ctx)
		}
		return
	}

	// ----------------------------------------------------
	// 2. KNIFE (MUTUALLY EXCLUSIVE OPERATION)
	// ----------------------------------------------------
	if t.ActiveOp == OpKnife {
		t.IsDraggingBox = false
		t.PotentialBoxSelect = false
		if ctx.IsIdle() {
			ctx.ForceAcquireOp(OpKnife.String())
		}

		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.KnifeChain = nil
			t.KnifeIsLaserDrag = false
			t.endModalLocked(ctx, true)
			t.showBanner("Knife tool cancelled")
			return
		}

		if ctx.IsKeyTriggered(rl.KeyC) {
			t.Knife.CutThrough = !t.Knife.CutThrough
			if t.Knife.CutThrough {
				t.showBanner("Knife: Cut-Through ON (Front + Back)")
			} else {
				t.showBanner("Knife: Cut-Through OFF (Visible faces only)")
			}
		}

		if rl.IsKeyPressed(rl.KeySpace) || rl.IsKeyPressed(rl.KeyEnter) {
			t.commitKnifeChain(ctx)
			return
		}

		mousePos := rl.GetMousePosition()
		curPos, curFace, curVert := t.computeKnifeCursorAndSnaps(ctx, mousePos)
		t.KnifeCurPos = curPos

		if t.Knife.AllowLaserSlice {
			if allowUI && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && len(t.KnifeChain) == 0 {
				t.KnifeLaserStart = mousePos
				t.KnifeLaserEnd = mousePos
				t.KnifeIsLaserDrag = false
			}
			if allowUI && rl.IsMouseButtonDown(rl.MouseButtonLeft) && len(t.KnifeChain) == 0 {
				t.KnifeLaserEnd = mousePos
				if rl.Vector2Distance(t.KnifeLaserStart, t.KnifeLaserEnd) > 18.0 {
					t.KnifeIsLaserDrag = true
				}
			}
			if allowUI && rl.IsMouseButtonReleased(rl.MouseButtonLeft) && t.KnifeIsLaserDrag {
				t.executeLaserSlice(ctx)
				return
			}
		}

		if allowUI && rl.IsMouseButtonReleased(rl.MouseButtonLeft) && !t.KnifeIsLaserDrag {
			t.KnifeChain = append(t.KnifeChain, KnifePoint{
				PosWorld: curPos,
				FaceIdx:  curFace,
				VertIdx:  curVert,
			})
			t.showBanner(fmt.Sprintf("Knife: Point %d placed. [Space]=Commit, [C]=Cut-Through", len(t.KnifeChain)))
		}
		return
	}

	// ----------------------------------------------------
	// 3. LOOP CUT (MUTUALLY EXCLUSIVE OPERATION)
	// Interactive multi-cut: wheel = cut count, panel = slide.
	// Edge hover is recomputed locally: the idle hover pass is
	// gated on ActiveOp == OpNone, so t.HoveredEdge is stale here.
	// ----------------------------------------------------
	if t.ActiveOp == OpLoopCut {
		t.IsDraggingBox = false
		t.PotentialBoxSelect = false
		if ctx.IsIdle() {
			ctx.ForceAcquireOp(OpLoopCut.String())
		}

		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.LoopCutLines = nil
			t.HoveredLoopEdge = -1
			t.endModalLocked(ctx, true)
			t.showBanner("Loop Cut cancelled")
			return
		}

		// Mouse wheel adjusts the cut count (camera wheel-zoom is
		// suppressed via WheelZoom while this op is active).
		if allowUI {
			if wheel := rl.GetMouseWheelMove(); wheel != 0 {
				t.LoopCut.NumCuts += int32(wheel)
				if t.LoopCut.NumCuts < 1 {
					t.LoopCut.NumCuts = 1
				}
				if t.LoopCut.NumCuts > 16 {
					t.LoopCut.NumCuts = 16
				}
				t.showBanner(fmt.Sprintf("Loop Cut: %d cut(s) — scroll to adjust, LMB to commit", t.LoopCut.NumCuts))
			}
		}

		t.LoopCutLines = nil
		t.HoveredLoopEdge = -1
		if allowUI && obj != nil {
			t.HoveredLoopEdge = t.findLoopCutHoverEdge(ctx, obj, rl.GetMousePosition())
		}
		if obj != nil && t.HoveredLoopEdge != -1 && t.HoveredLoopEdge < len(obj.Mesh.Edges) {
			ring := obj.Mesh.GetLoopCutRing(t.HoveredLoopEdge)
			numCuts := int(t.LoopCut.NumCuts)
			if numCuts < 1 {
				numCuts = 1
			}
			for _, seg := range ring {
				pA1 := obj.TransformPointWorld(obj.Mesh.Vertices[seg.EdgeStart[0]].Position, ctx.Objects)
				pA2 := obj.TransformPointWorld(obj.Mesh.Vertices[seg.EdgeStart[1]].Position, ctx.Objects)
				pB1 := obj.TransformPointWorld(obj.Mesh.Vertices[seg.EdgeOpp[0]].Position, ctx.Objects)
				pB2 := obj.TransformPointWorld(obj.Mesh.Vertices[seg.EdgeOpp[1]].Position, ctx.Objects)
				for c := 0; c < numCuts; c++ {
					fac := (float32(c) + 1.0) / float32(numCuts+1)
					fac += t.LoopCut.Slide * (1.0 / float32(numCuts+2))
					if fac < 0.02 {
						fac = 0.02
					}
					if fac > 0.98 {
						fac = 0.98
					}
					ptA := rl.Vector3Add(pA1, rl.Vector3Scale(rl.Vector3Subtract(pA2, pA1), fac))
					ptB := rl.Vector3Add(pB2, rl.Vector3Scale(rl.Vector3Subtract(pB1, pB2), fac))
					t.LoopCutLines = append(t.LoopCutLines, [2]rl.Vector3{ptA, ptB})
				}
			}

			if allowUI && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				if len(ring) == 0 {
					t.showBanner("Loop Cut: no quad ring here (stops at triangles/n-gons)")
				} else if obj.Mesh.LoopCutMulti(t.HoveredLoopEdge, numCuts, t.LoopCut.Slide) {
					obj.IsDirty = true
					ctx.History.Save(ctx.Objects, ctx.SelID)
					t.showBanner(fmt.Sprintf("Applied %d loop cut(s) across %d quad(s)", numCuts, len(ring)))
				} else {
					t.showBanner("Loop Cut failed")
				}
				t.LoopCutLines = nil
				t.HoveredLoopEdge = -1
				t.endModalLocked(ctx, false)
				return
			}
		}
		return
	}

	// ----------------------------------------------------
	// 4. MODAL TRANSFORMS: GRAB, ROTATE, SCALE, EXTRUDE, INSET
	// ----------------------------------------------------
	if t.ActiveOp != OpNone {
		// Disable box selection while transforming
		t.IsDraggingBox = false
		t.PotentialBoxSelect = false
		if ctx.IsIdle() {
			ctx.ForceAcquireOp(t.ActiveOp.String())
		}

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

	// Mode switching (only when fully idle; bare keys only)
	if !ctx.WasShortcutConsumed() {
		if ctx.IsKeyTriggered(rl.KeyOne) {
			t.SetSelectionMode(ModeObject)
			t.showBanner("Mode: Object Mode [1]")
		} else if ctx.IsKeyTriggered(rl.KeyTwo) {
			t.SetSelectionMode(ModeVertex)
			t.showBanner("Mode: Vertex Mode [2]")
		} else if ctx.IsKeyTriggered(rl.KeyThree) {
			t.SetSelectionMode(ModeEdge)
			t.showBanner("Mode: Edge Mode [3]")
		} else if ctx.IsKeyTriggered(rl.KeyFour) {
			t.SetSelectionMode(ModeFace)
			t.showBanner("Mode: Face Mode [4]")
		}
	}

	// ----------------------------------------------------
	// BOX SELECTION & CLICK PICKING (only when idle)
	// Strict gating: box selection may only initiate while the engine
	// is idle AND no modal consumed the mouse on this/previous frame.
	// A PotentialBoxSelect flag tracks press->drag->release so the
	// release of a modal-confirming click can never select.
	// ----------------------------------------------------
	mousePos := rl.GetMousePosition()
	isAlt := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)

	if ctx.IsIdle() && !ctx.WasMouseConsumedThisFrame() {
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !isAlt && t.ActiveOp == OpNone {
			t.DragStartPos = mousePos
			t.DragCurrentPos = mousePos
			t.IsDraggingBox = false
			t.PotentialBoxSelect = true
		}
	}

	if t.PotentialBoxSelect && rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		t.DragCurrentPos = mousePos
		if rl.Vector2Distance(t.DragStartPos, t.DragCurrentPos) > 6.0 {
			t.IsDraggingBox = true
		}
	}

	if rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		// Swallow the release of any modal-confirming/cancelling click.
		if ctx.WasMouseConsumedThisFrame() || !ctx.IsIdle() || !t.PotentialBoxSelect {
			t.IsDraggingBox = false
			t.PotentialBoxSelect = false
		} else if !isAlt && t.ActiveOp == OpNone {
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
			t.IsDraggingBox = false
			t.PotentialBoxSelect = false
		}
	}

	}
	// ----------------------------------------------------
	// NEW OPERATION GATEWAY (strictly idle only + mutual exclusion)
	// The engine lock guarantees no two ops run concurrently: every
	// entry path goes through ctx.TryAcquireOp / startModal, which
	// reject while another op (Knife, PolyDraw, modal, ...) is active.
	// ----------------------------------------------------
	if t.ActiveOp == OpNone && !t.IsDraggingBox && ctx.IsIdle() && !ctx.WasMouseConsumedThisFrame() {
		if ctx.IsKeyTriggered(rl.KeyG) {
			if t.hasSelection(ctx) {
				if t.startModal(ctx, OpGrab) {
					t.showBanner("Grab: [1]=X [2]=Y [3]=Z axis. Shift=Fine, Ctrl=Snap")
				}
			}
		}
		if ctx.IsKeyTriggered(rl.KeyR) {
			if t.hasSelection(ctx) {
				if t.startModal(ctx, OpRotate) {
					t.showBanner("Rotate: [1]=X [2]=Y [3]=Z axis. Shift=Fine, Ctrl=Snap")
				}
			}
		}
		if ctx.IsKeyTriggered(rl.KeyS) {
			if t.hasSelection(ctx) {
				if t.startModal(ctx, OpScale) {
					t.showBanner("Scale: [1]=X [2]=Y [3]=Z axis. Shift=Fine, Ctrl=Snap")
				}
			}
		}
		if ctx.IsKeyTriggered(rl.KeyD) {
			t.duplicateSelection(ctx)
		}
		if ctrl && rl.IsKeyPressed(rl.KeyR) {
			if ctx.TryAcquireOp(OpLoopCut.String()) {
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
		if ctx.IsKeyTriggered(rl.KeyK) {
			if ctx.TryAcquireOp(OpKnife.String()) {
				t.ActiveOp = OpKnife
				t.KnifeChain = nil
				t.KnifeIsLaserDrag = false
				t.showBanner("Knife Mode: Click chain points (or Drag to Laser Slice) | [Space]=Commit")
			} else {
				t.showBanner("Busy: finish or cancel current operation first (Esc)")
			}
		}
		if ctrl && rl.IsKeyPressed(rl.KeyJ) {
			t.joinSelectedObjects(ctx)
		}
		if ctx.IsKeyTriggered(rl.KeyP) {
			t.separateSelection(ctx)
		}
		if ctx.IsKeyTriggered(rl.KeyE) && t.Mode == ModeFace && len(t.SelectedFaces) > 0 && obj != nil {
			newFaces := make(map[int]bool)
			for fi := range t.SelectedFaces {
				if nfi := obj.Mesh.ExtrudeFace(fi, 0.0); nfi != -1 {
					newFaces[nfi] = true
				}
			}
			t.SelectedFaces = newFaces
			obj.IsDirty = true
			if t.startModal(ctx, OpExtrude) {
				t.showBanner("Extrude: Drag mouse. Shift=Fine, Ctrl=Snap")
			}
		}
		if ctx.IsKeyTriggered(rl.KeyI) && t.Mode == ModeFace && len(t.SelectedFaces) > 0 && obj != nil {
			newFaces := make(map[int]bool)
			for fi := range t.SelectedFaces {
				if nfi := obj.Mesh.InsetFace(fi, 0.0); nfi != -1 {
					newFaces[nfi] = true
				}
			}
			t.SelectedFaces = newFaces
			obj.IsDirty = true
			if t.startModal(ctx, OpInset) {
				t.showBanner("Inset: Drag mouse. Shift=Fine, Ctrl=Snap")
			}
		}
		if (ctx.IsKeyTriggered(rl.KeyX) || ctx.IsKeyTriggered(rl.KeyDelete)) {
			t.deleteSelection(ctx)
		}
	}
}
