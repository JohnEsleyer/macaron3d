package main

import (
	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

func (t *UVTool) Update(ctx *engine.Context, dt float32) {
	ctx.RenderMode = engine.RenderModeDefault
	ctx.AllowFaceHover = true

	if t.BannerTimer > 0 {
		t.BannerTimer -= dt
	}

	// ---- Undo / Redo Seam Sync ----
	if ctx.LastUndoTag != nil {
		if tagSeams, ok := ctx.LastUndoTag.(map[[2]int]bool); ok {
			t.Unwrap.Seams = cloneSeams(tagSeams)
		}
		ctx.LastUndoTag = nil
	}

	allowUI := !imgui.CurrentIO().WantCaptureMouse() && !imgui.CurrentIO().WantCaptureKeyboard()
	obj := ctx.ActiveObject()

	// ---- Active UV modal ----
	if t.ActiveOp != UVOpNone {
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) ||
			rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeySpace) {
			t.applyUVModal(ctx)
			return
		}
		if rl.IsMouseButtonPressed(rl.MouseButtonRight) || rl.IsKeyPressed(rl.KeyEscape) {
			t.cancelUVModal(ctx)
			return
		}
		t.updateUVModal(ctx)
		return
	}

	// ---- Zen Mode / Toggle All Panels (Tab) ----
	if allowUI && !ctx.WasShortcutConsumed() && ctx.IsKeyTriggered(rl.KeyTab) {
		t.ToggleZenMode()
		return
	}

	// ---- UV Checker Map Toggle (C) ----
	if allowUI && !ctx.WasShortcutConsumed() && ctx.IsKeyTriggered(rl.KeyC) {
		t.ToggleCheckerMap(ctx)
		return
	}

	// Keep checker attached to active object if active
	if t.Canvas.ShowCheckerMap {
		if obj != nil && t.CheckerAttachedObj != obj.ID {
			t.syncCheckerWithScene(ctx)
		}
	} else if t.CheckerAttachedObj != -1 {
		t.syncCheckerWithScene(ctx)
	}

	// ---- Explicit Save Hotkey (Ctrl+S) ----
	// Engine also intercepts Ctrl+S centrally; this is a fallback that only
	// fires when the engine did not already consume the chord.
	if allowUI && !ctx.WasShortcutConsumed() && ctx.CtrlDown() && rl.IsKeyPressed(rl.KeyS) && !ctx.ShiftDown() {
		t.saveCanonicalProject(ctx)
		return
	}

	// ---- Live Edge Hover in 3D Viewport ----
	t.HoveredEdge = -1
	if allowUI && !t.overCanvas() && ctx.IsIdle() {
		mousePos := rl.GetMousePosition()
		t.HoveredEdge = t.findClosestEdge(ctx, mousePos)
	}

	if !allowUI {
		return
	}

	// ---- Stage Switching Navigation ----
	if !ctx.WasShortcutConsumed() {
		if ctx.AltDown() {
			if rl.IsKeyPressed(rl.KeyOne) {
				t.SetStage(StageRetopo)
			} else if rl.IsKeyPressed(rl.KeyTwo) {
				t.SetStage(StageUnwrap)
			} else if rl.IsKeyPressed(rl.KeyThree) {
				t.SetStage(StagePack)
			} else if rl.IsKeyPressed(rl.KeyFour) {
				t.SetStage(StageSmoothing)
			} else if rl.IsKeyPressed(rl.KeyFive) {
				t.SetStage(StageBakePrep)
			} else if rl.IsKeyPressed(rl.KeySix) {
				t.SetStage(StageMaterialID)
			}
		} else {
			if ctx.IsKeyTriggered(rl.KeyQ) || ctx.IsKeyTriggered(rl.KeyLeftBracket) {
				t.PreviousStage()
			} else if ctx.IsKeyTriggered(rl.KeyE) || ctx.IsKeyTriggered(rl.KeyRightBracket) {
				t.NextStage()
			}
		}
	}

	// ---- Selection Mode Switching (1-4 only when not Alt-jumping stages) ----
	if !ctx.WasShortcutConsumed() && !ctx.AltDown() {
		if ctx.IsKeyTriggered(rl.KeyOne) {
			t.SelectMode = UVSelectVertex
			t.showBanner("UV Mode: Vertex [1]")
		} else if ctx.IsKeyTriggered(rl.KeyTwo) {
			t.SelectMode = UVSelectEdge
			t.showBanner("UV Mode: Edge [2]")
		} else if ctx.IsKeyTriggered(rl.KeyThree) {
			t.SelectMode = UVSelectFace
			t.showBanner("UV Mode: Face [3]")
		} else if ctx.IsKeyTriggered(rl.KeyFour) {
			t.SelectMode = UVSelectIsland
			t.showBanner("UV Mode: Island [4]")
		}
	}

	// ---- 3D Viewport Interaction ----
	if ctx.IsIdle() && !ctx.WasMouseConsumedThisFrame() &&
		rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !t.overCanvas() {
		alt := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)
		if !alt {
			if t.CurrentStage == StageUnwrap && t.HoveredEdge != -1 {
				t.toggleEdgeSeam(ctx, t.HoveredEdge)
			} else {
				t.pickViewportObject(ctx)
			}
		}
	}

	if obj == nil || !ctx.IsIdle() {
		return
	}

	// In Stage 1, keep diagnostics refreshed if dirty
	if t.CurrentStage == StageRetopo && obj.IsDirty {
		t.Retopo.Diagnostics = mesh.DiagnoseMesh(obj.GetActiveMesh())
	}

	// ---- UV Transform Hotkeys (G / R / S) ----
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	if ctx.IsKeyTriggered(rl.KeyG) {
		if t.startUVModal(ctx, UVOpGrab) {
			t.showBanner("UV Grab: move mouse, LMB=apply, RMB=cancel")
		}
	} else if ctx.IsKeyTriggered(rl.KeyR) {
		if t.startUVModal(ctx, UVOpRotate) {
			t.showBanner("UV Rotate: move mouse, LMB=apply, RMB=cancel")
		}
	} else if ctx.IsKeyTriggered(rl.KeyS) && !shift {
		if t.startUVModal(ctx, UVOpScale) {
			t.showBanner("UV Scale: move mouse, LMB=apply, RMB=cancel")
		}
	}

	// Flip UVs / snap
	if len(t.Canvas.SelectedFaces) > 0 {
		if shift && rl.IsKeyPressed(rl.KeyH) {
			t.flipSelectedUVs(obj, true, false)
			t.saveUndoState(ctx)
			t.showBanner("Flipped UVs horizontally")
		}
		if shift && rl.IsKeyPressed(rl.KeyV) {
			t.flipSelectedUVs(obj, false, true)
			t.saveUndoState(ctx)
			t.showBanner("Flipped UVs vertically")
		}
		if shift && rl.IsKeyPressed(rl.KeyS) {
			obj.Mesh.SnapUVsToPixelGrid(t.Canvas.SelectedFaces, int(t.Canvas.PixelGridSize))
			obj.IsDirty = true
			t.saveUndoState(ctx)
			t.showBanner("Snapped UVs to pixel grid")
		}
	}
}

func (t *UVTool) pickViewportObject(ctx *engine.Context) {
	mousePos := rl.GetMousePosition()
	bestDist := float32(1e9)
	bestID := -1
	for _, o := range ctx.Objects {
		if !o.Visible || !o.Selectable {
			continue
		}
		if hit, dist, _ := o.Raycast(rl.GetMouseRay(mousePos, ctx.Camera.Camera)); hit {
			if dist < bestDist {
				bestDist = dist
				bestID = o.ID
			}
		}
	}
	if bestID == -1 {
		return
	}
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	if !shift {
		t.Canvas.SelectedFaces = make(map[int]bool)
		t.Canvas.SelectedUVs = make(map[[2]int]bool)
	}
	ctx.SelID = bestID
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}
	if ctx.HoveredFace >= 0 && ctx.HoveredFace < len(obj.Mesh.Faces) {
		t.selectFaceUVs(obj, ctx.HoveredFace, 0)
		t.showBanner("Synced face to UV canvas")
	} else {
		t.showBanner("Selected object")
	}
}
