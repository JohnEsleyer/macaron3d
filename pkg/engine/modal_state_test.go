package engine

// Regression tests for the engine-level modal state machine:
// mutual exclusion, input swallowing on completion, and frame aging.
// These tests only touch pure state (no raylib window calls).

import "testing"

func TestTryAcquireMutualExclusion(t *testing.T) {
	ctx := &Context{}
	if !ctx.IsIdle() {
		t.Fatal("fresh context must be idle")
	}
	if !ctx.TryAcquireOp("Knife") {
		t.Fatal("first acquire must succeed")
	}
	if ctx.IsIdle() {
		t.Fatal("context must be busy after acquire")
	}
	if !ctx.IsOperationBusy {
		t.Fatal("IsOperationBusy must sync with lock")
	}
	if ctx.TryAcquireOp("Grab") {
		t.Fatal("second acquire while busy must be rejected")
	}
	if ctx.ActiveOpName() != "Knife" {
		t.Fatalf("op name must stay Knife, got %q", ctx.ActiveOpName())
	}
	ctx.ReleaseOp()
	if ctx.IsIdle() {
		t.Fatal("must be finishing (not idle) immediately after release")
	}
	if !ctx.WasMouseConsumedThisFrame() {
		t.Fatal("mouse must be swallowed right after release")
	}
	// Age the 2-frame cooldown.
	ctx.BeginFrame()
	if ctx.IsIdle() {
		t.Fatal("must still be finishing after 1 frame")
	}
	if !ctx.WasMouseConsumedThisFrame() {
		t.Fatal("mouse must still be swallowed after 1 frame")
	}
	ctx.BeginFrame()
	if !ctx.IsIdle() {
		t.Fatal("must be idle after cooldown")
	}
	if ctx.WasMouseConsumedThisFrame() {
		t.Fatal("swallow must clear after cooldown")
	}
	if !ctx.TryAcquireOp("Grab") {
		t.Fatal("acquire must succeed again once idle")
	}
	ctx.CancelOp()
	if ctx.IsIdle() {
		t.Fatal("cancel must also enter finishing cooldown")
	}
}

func TestConsumeMouseClickSwallowAges(t *testing.T) {
	ctx := &Context{}
	ctx.ConsumeMouseClick()
	if !ctx.WasMouseConsumedThisFrame() {
		t.Fatal("consume must set swallow flag")
	}
	ctx.BeginFrame()
	if !ctx.WasMouseConsumedThisFrame() {
		t.Fatal("swallow must survive at least one frame")
	}
	ctx.BeginFrame()
	if ctx.WasMouseConsumedThisFrame() {
		t.Fatal("swallow must clear after aging")
	}
}

func TestStartOpRejectsWhileBusy(t *testing.T) {
	ctx := &Context{}
	if !ctx.TryAcquireOp("PolyDraw") {
		t.Fatal("acquire must succeed")
	}
	if ctx.StartOp(nil) {
		t.Fatal("StartOp must fail while TryAcquire lock held")
	}
	ctx.ReleaseOp()
	ctx.BeginFrame()
	ctx.BeginFrame()
	if !ctx.StartOp(nil) {
		t.Fatal("StartOp must succeed once idle")
	}
	ctx.CancelActiveOp()
}
