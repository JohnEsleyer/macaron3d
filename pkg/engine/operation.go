package engine

// Operation is the contract for an exclusive modal operation.
// Only one Operation may run at a time; the Context enforces
// mutual exclusion via StartOp / ApplyActiveOp / CancelActiveOp.
type Operation interface {
	Name() string
	OnStart(ctx *Context)
	// Update runs each frame while the op is active.
	// Returns (done, applied): done=true ends the op,
	// applied=true means commit, false means cancel/reject.
	Update(ctx *Context, dt float32) (done bool, applied bool)
	Draw3D(ctx *Context)
	OnCancel(ctx *Context)
	OnApply(ctx *Context)
}
