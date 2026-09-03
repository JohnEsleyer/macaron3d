package main

import (
	"math"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func (t *EditTool) startModal(ctx *engine.Context, op ModalOp) bool {
	// Mutual exclusion: reject when another operation owns the engine lock.
	// Duplicate->Grab chaining owns the previous op, so allow transitions
	// out of OpGrab via ForceAcquire.
	if t.ActiveOp != OpNone {
		ctx.ForceAcquireOp(op.String())
	} else if !ctx.TryAcquireOp(op.String()) {
		t.showBanner("Busy: finish or cancel current operation first (Esc)")
		return false
	}

	// Cancel any ongoing drag selection
	t.IsDraggingBox = false
	t.PotentialBoxSelect = false

	t.ActiveOp = op

	t.ActiveAxis = AxisNone
	t.InitialMouse = rl.GetMousePosition()
	t.AccumDelta = rl.Vector2{}
	t.OriginalObjPos = make(map[int]rl.Vector3)
	t.OriginalObjRot = make(map[int]rl.Vector3)
	t.OriginalObjScal = make(map[int]rl.Vector3)

	obj := ctx.ActiveObject()
	if obj != nil {
		t.OriginalVerts = append([]mesh.Vertex(nil), obj.Mesh.Vertices...)
		t.OriginalFaces = append([]mesh.Face(nil), obj.Mesh.Faces...)
		t.OriginalEdges = append([]mesh.Edge(nil), obj.Mesh.Edges...)
	}

	var centerSum rl.Vector3
	count := 0

	if t.Mode == ModeObject || t.ViewMode == ViewObject {
		for id := range t.SelectedObjects {
			for _, o := range ctx.Objects {
				if o.ID == id {
					t.OriginalObjPos[id] = o.Position
					t.OriginalObjRot[id] = o.Rotation
					t.OriginalObjScal[id] = o.Scale
					centerSum = rl.Vector3Add(centerSum, o.Position)
					count++
				}
			}
		}
	} else if obj != nil {
		if t.Mode == ModeVertex {
			for vi := range t.SelectedVerts {
				centerSum = rl.Vector3Add(centerSum, obj.Mesh.Vertices[vi].Position)
				count++
			}
		} else if t.Mode == ModeEdge {
			for ei := range t.SelectedEdges {
				edge := obj.Mesh.Edges[ei]
				centerSum = rl.Vector3Add(centerSum, obj.Mesh.Vertices[edge.V1].Position)
				centerSum = rl.Vector3Add(centerSum, obj.Mesh.Vertices[edge.V2].Position)
				count += 2
			}
		} else if t.Mode == ModeFace {
			for fi := range t.SelectedFaces {
				centerSum = rl.Vector3Add(centerSum, obj.Mesh.GetFaceCenter(fi))
				count++
			}
		}
	}

	if count > 0 {
		t.ModalCenter = rl.Vector3Scale(centerSum, 1.0/float32(count))
	} else if obj != nil {
		t.ModalCenter = obj.Position
	}
	return true
}

func (t *EditTool) updateModalTransform(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	cam := ctx.Camera.Camera

	var screenCenter rl.Vector2
	if obj != nil {
		worldPivot := obj.TransformPointWorld(t.ModalCenter, ctx.Objects)
		screenCenter = rl.GetWorldToScreen(worldPivot, cam)
	} else {
		screenCenter = rl.GetWorldToScreen(t.ModalCenter, cam)
	}

	curMouse := rl.GetMousePosition()
	rawMouseDelta := rl.Vector2Subtract(curMouse, t.InitialMouse)
	mouseDelta := rl.Vector2Add(rawMouseDelta, t.AccumDelta)

	precision := float32(1.0)
	if rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) {
		precision = 0.12
	}
	snap := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)

	fwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	camRight := rl.Vector3Normalize(rl.Vector3CrossProduct(fwd, cam.Up))
	camUp := rl.Vector3CrossProduct(camRight, fwd)

	switch t.ActiveOp {
	case OpGrab:
		var moveVec rl.Vector3
		moveSpeed := ctx.Camera.Distance * 0.0018 * precision

		if t.ActiveAxis == AxisX {
			dist := mouseDelta.X * moveSpeed
			if snap {
				dist = float32(math.Round(float64(dist)))
			}
			moveVec = rl.Vector3{X: dist}
		} else if t.ActiveAxis == AxisY {
			dist := -mouseDelta.Y * moveSpeed
			if snap {
				dist = float32(math.Round(float64(dist)))
			}
			moveVec = rl.Vector3{Y: dist}
		} else if t.ActiveAxis == AxisZ {
			dist := mouseDelta.Y * moveSpeed
			if snap {
				dist = float32(math.Round(float64(dist)))
			}
			moveVec = rl.Vector3{Z: dist}
		} else {
			dx := mouseDelta.X * moveSpeed
			dy := -mouseDelta.Y * moveSpeed
			moveVec = rl.Vector3Add(rl.Vector3Scale(camRight, dx), rl.Vector3Scale(camUp, dy))
		}

		if t.Mode == ModeObject || t.ViewMode == ViewObject {
			for id, origPos := range t.OriginalObjPos {
				for i := range ctx.Objects {
					if ctx.Objects[i].ID == id {
						ctx.Objects[i].Position = rl.Vector3Add(origPos, moveVec)
					}
				}
			}
		} else if obj != nil {
			for i := range obj.Mesh.Vertices {
				if (t.Mode == ModeVertex && t.SelectedVerts[i]) ||
					(t.Mode == ModeEdge && t.isVertInSelectedEdges(obj, i)) ||
					(t.Mode == ModeFace && t.isVertInSelectedFaces(obj, i)) {
					obj.Mesh.Vertices[i].Position = rl.Vector3Add(t.OriginalVerts[i].Position, moveVec)
				}
			}
			obj.Mesh.RecalculateNormals()
			obj.IsDirty = true
		}

	case OpRotate:
		initVec := rl.Vector2Normalize(rl.Vector2Subtract(t.InitialMouse, screenCenter))
		curVec := rl.Vector2Normalize(rl.Vector2Subtract(curMouse, screenCenter))

		dot := rl.Vector2DotProduct(initVec, curVec)
		det := initVec.X*curVec.Y - initVec.Y*curVec.X
		angleRad := float32(math.Atan2(float64(det), float64(dot))) * precision
		angleDeg := angleRad * rl.Rad2deg

		if snap {
			angleDeg = float32(math.Round(float64(angleDeg)/5.0) * 5.0)
			angleRad = angleDeg * rl.Deg2rad
		}

		if t.Mode == ModeObject || t.ViewMode == ViewObject {
			for id, origRot := range t.OriginalObjRot {
				for i := range ctx.Objects {
					if ctx.Objects[i].ID == id {
						if t.ActiveAxis == AxisX {
							ctx.Objects[i].Rotation = rl.Vector3{X: origRot.X + angleDeg, Y: origRot.Y, Z: origRot.Z}
						} else if t.ActiveAxis == AxisY {
							ctx.Objects[i].Rotation = rl.Vector3{X: origRot.X, Y: origRot.Y + angleDeg, Z: origRot.Z}
						} else if t.ActiveAxis == AxisZ {
							ctx.Objects[i].Rotation = rl.Vector3{X: origRot.X, Y: origRot.Y, Z: origRot.Z + angleDeg}
						} else {
							ctx.Objects[i].Rotation = rl.Vector3{X: origRot.X, Y: origRot.Y + angleDeg, Z: origRot.Z}
						}
					}
				}
			}
		} else if obj != nil {
			cosA, sinA := float32(math.Cos(float64(angleRad))), float32(math.Sin(float64(angleRad)))
			for i := range obj.Mesh.Vertices {
				if (t.Mode == ModeVertex && t.SelectedVerts[i]) ||
					(t.Mode == ModeEdge && t.isVertInSelectedEdges(obj, i)) ||
					(t.Mode == ModeFace && t.isVertInSelectedFaces(obj, i)) {
					p := rl.Vector3Subtract(t.OriginalVerts[i].Position, t.ModalCenter)
					var rotP rl.Vector3
					if t.ActiveAxis == AxisX {
						rotP = rl.Vector3{X: p.X, Y: p.Y*cosA - p.Z*sinA, Z: p.Y*sinA + p.Z*cosA}
					} else if t.ActiveAxis == AxisZ {
						rotP = rl.Vector3{X: p.X*cosA - p.Y*sinA, Y: p.X*sinA + p.Y*cosA, Z: p.Z}
					} else {
						rotP = rl.Vector3{X: p.X*cosA + p.Z*sinA, Y: p.Y, Z: -p.X*sinA + p.Z*cosA}
					}
					obj.Mesh.Vertices[i].Position = rl.Vector3Add(t.ModalCenter, rotP)
				}
			}
			obj.Mesh.RecalculateNormals()
			obj.IsDirty = true
		}

	case OpScale:
		initDist := rl.Vector2Distance(screenCenter, t.InitialMouse)
		if initDist < 10 {
			initDist = 10
		}
		curDist := rl.Vector2Distance(screenCenter, curMouse)
		scaleFactor := (curDist / initDist)
		scaleFactor = 1.0 + (scaleFactor-1.0)*precision

		if snap {
			scaleFactor = float32(math.Round(float64(scaleFactor)*10.0) / 10.0)
		}
		if scaleFactor < 0.001 {
			scaleFactor = 0.001
		}

		if t.Mode == ModeObject || t.ViewMode == ViewObject {
			for id, origScal := range t.OriginalObjScal {
				for i := range ctx.Objects {
					if ctx.Objects[i].ID == id {
						if t.ActiveAxis == AxisX {
							ctx.Objects[i].Scale.X = origScal.X * scaleFactor
						} else if t.ActiveAxis == AxisY {
							ctx.Objects[i].Scale.Y = origScal.Y * scaleFactor
						} else if t.ActiveAxis == AxisZ {
							ctx.Objects[i].Scale.Z = origScal.Z * scaleFactor
						} else {
							ctx.Objects[i].Scale = rl.Vector3Scale(origScal, scaleFactor)
						}
					}
				}
			}
		} else if obj != nil {
			for i := range obj.Mesh.Vertices {
				if (t.Mode == ModeVertex && t.SelectedVerts[i]) ||
					(t.Mode == ModeEdge && t.isVertInSelectedEdges(obj, i)) ||
					(t.Mode == ModeFace && t.isVertInSelectedFaces(obj, i)) {
					diff := rl.Vector3Subtract(t.OriginalVerts[i].Position, t.ModalCenter)
					if t.ActiveAxis == AxisX {
						diff.X *= scaleFactor
					} else if t.ActiveAxis == AxisY {
						diff.Y *= scaleFactor
					} else if t.ActiveAxis == AxisZ {
						diff.Z *= scaleFactor
					} else {
						diff = rl.Vector3Scale(diff, scaleFactor)
					}
					obj.Mesh.Vertices[i].Position = rl.Vector3Add(t.ModalCenter, diff)
				}
			}
			obj.Mesh.RecalculateNormals()
			obj.IsDirty = true
		}

	case OpExtrude:
		if obj != nil {
			dist := (mouseDelta.X - mouseDelta.Y) * 0.015 * precision
			if snap {
				dist = float32(math.Round(float64(dist)*2.0) / 2.0)
			}
			for fi := range t.SelectedFaces {
				norm := obj.Mesh.Faces[fi].Normal
				if rl.Vector3Length(norm) < 0.001 {
					norm = rl.Vector3{Y: 1}
				}
				offsetVec := rl.Vector3Scale(norm, dist)
				for _, idx := range obj.Mesh.Faces[fi].Indices {
					obj.Mesh.Vertices[idx].Position = rl.Vector3Add(t.OriginalVerts[idx].Position, offsetVec)
				}
			}
			obj.Mesh.RecalculateNormals()
			obj.IsDirty = true
		}

	case OpInset:
		if obj != nil {
			factor := float32(math.Abs(float64((mouseDelta.X - mouseDelta.Y) * 0.008 * precision)))
			if factor > 0.95 {
				factor = 0.95
			}
			for fi := range t.SelectedFaces {
				fc := obj.Mesh.GetFaceCenter(fi)
				for _, idx := range obj.Mesh.Faces[fi].Indices {
					orig := t.OriginalVerts[idx].Position
					dir := rl.Vector3Subtract(fc, orig)
					obj.Mesh.Vertices[idx].Position = rl.Vector3Add(orig, rl.Vector3Scale(dir, factor))
				}
			}
			obj.Mesh.RecalculateNormals()
			obj.IsDirty = true
		}
	}
}

// endModalLocked releases the engine lock, swallows the confirming click
// so it cannot leak into box selection, and resets drag state.
func (t *EditTool) endModalLocked(ctx *engine.Context, cancelled bool) {
	t.ActiveOp = OpNone
	if cancelled {
		ctx.CancelOp()
	} else {
		ctx.ReleaseOp()
	}
	// Swallow leftover press/release: box selection must ignore it.
	ctx.ConsumeMouseClick()
	t.IsDraggingBox = false
	t.PotentialBoxSelect = false
	// Restore camera wheel-zoom (suppressed by wheel-driven modals).
	ctx.Camera.WheelZoom = true
}

func (t *EditTool) applyModal(ctx *engine.Context) {
	if obj := ctx.ActiveObject(); obj != nil {
		obj.IsDirty = true
	}
	ctx.History.Save(ctx.Objects, ctx.SelID)

	t.endModalLocked(ctx, false)

	t.ActiveAxis = AxisNone
	t.OriginalVerts = nil
	t.OriginalFaces = nil
	t.OriginalEdges = nil
	t.OriginalObjPos = nil
	t.OriginalObjRot = nil
	t.OriginalObjScal = nil
	t.showBanner("Applied transform")
}

func (t *EditTool) cancelModal(ctx *engine.Context) {
	if t.Mode == ModeObject || t.ViewMode == ViewObject {
		for id, pos := range t.OriginalObjPos {
			for i := range ctx.Objects {
				if ctx.Objects[i].ID == id {
					ctx.Objects[i].Position = pos
					ctx.Objects[i].Rotation = t.OriginalObjRot[id]
					ctx.Objects[i].Scale = t.OriginalObjScal[id]
				}
			}
		}
	} else if obj := ctx.ActiveObject(); obj != nil && t.OriginalVerts != nil {
		obj.Mesh.Vertices = append([]mesh.Vertex(nil), t.OriginalVerts...)
		if t.OriginalFaces != nil {
			obj.Mesh.Faces = append([]mesh.Face(nil), t.OriginalFaces...)
		}
		if t.OriginalEdges != nil {
			obj.Mesh.Edges = append([]mesh.Edge(nil), t.OriginalEdges...)
		} else {
			obj.Mesh.RebuildEdges()
		}
		obj.Mesh.RecalculateNormals()
		obj.IsDirty = true
	}

	t.endModalLocked(ctx, true)

	t.ActiveAxis = AxisNone
	t.OriginalVerts = nil
	t.OriginalFaces = nil
	t.OriginalEdges = nil
	t.OriginalObjPos = nil
	t.OriginalObjRot = nil
	t.OriginalObjScal = nil
	t.showBanner("Cancelled operation")
}
