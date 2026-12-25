package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"macaron/pkg/camera"
	"macaron/pkg/io"
	"macaron/pkg/mesh"
	"macaron/pkg/project"
	"macaron/pkg/render"
	"macaron/pkg/undo"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type RenderMode int

const (
	RenderModeDefault RenderMode = iota
	RenderModeWireframe
	RenderModeObject
	RenderModeXRay
	RenderModeCustom
)

type OpState int

const (
	StateIdle OpState = iota
	StateModalActive
	// StateModalFinishing is a 1+ frame cooldown after an op ends.
	// It swallows leftover click/release events so they cannot leak
	// into box selection or pick logic.
	StateModalFinishing
)

type Context struct {
	Project    *project.Project
	Camera     *camera.Viewport
	Objects    []mesh.Object
	Rigs       []mesh.Skeleton
	Anims      []mesh.AnimationClip
	NextID     int
	SelID      int
	RenderMode RenderMode

	History undo.Stack

	// LastUndoTag carries tool-specific metadata from the last undo/redo step.
	LastUndoTag any

	// Shared per-project texture cache. Initialized by Launch; tools
	// resolve project-relative texture paths through it so every tool
	// sees the same GPU textures for the same files.
	Textures *TextureManager

	RayHit      bool
	HitPos      rl.Vector3
	HitNormal   rl.Vector3
	HoveredFace int
	HoveredVert int

	StatusMsg   string
	StatusTimer float32

	ShowAxisUnits  bool
	AllowFaceHover bool
	HideMeshes     bool

	// Configurable 3D viewport world lighting.
	Lighting render.WorldLighting

	// Optional scene-defined viewport background (0..1 RGBA).
	HasBackground   bool
	BackgroundColor [4]float32

	// Engine-level mutual exclusion lock for active modal operations.
	// IsOperationBusy is kept for backwards compatibility and is
	// always kept in sync with OpState (busy <=> StateModalActive).
	IsOperationBusy bool

	// Exclusive modal operation state machine.
	CurrentOp  Operation
	OpState    OpState
	opName     string
	finishCool int

	// Input swallowing: set when a modal completes/cancels or a
	// system shortcut is consumed, so idle selection logic skips
	// the leftover press/release on the current/previous frame.
	swallowMouse bool

	// Set when engine consumed a system chord (Ctrl+Z, Ctrl+Shift+Z,
	// Ctrl+Y) this frame. Tools must skip bare-key handling then.
	shortcutConsumed bool
}

// ---- Modifier queries (single source of truth) ----

func (c *Context) CtrlDown() bool {
	return rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
}

func (c *Context) AltDown() bool {
	return rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)
}

func (c *Context) ShiftDown() bool {
	return rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
}

func (c *Context) AnyModifierDown() bool { return c.CtrlDown() || c.AltDown() || c.ShiftDown() }

// IsKeyTriggered reports a bare key press: pressed AND no modifiers held.
// Use for all single-letter hotkeys (Z, G, R, S, E, ...) so that
// Ctrl+Z / Alt+Z / Ctrl+R etc. can never trigger the bare-key action.
func (c *Context) IsKeyTriggered(key int32) bool {
	return rl.IsKeyPressed(key) && !c.AnyModifierDown()
}

// WasShortcutConsumed reports whether the engine consumed a system-level
// chord (Undo/Redo) on this frame. Tools should skip hotkey handling
// that could conflict when this is true.
func (c *Context) WasShortcutConsumed() bool { return c.shortcutConsumed }

func (c *Context) ConsumeShortcut() { c.shortcutConsumed = true }

// ---- Mouse swallowing ----

// ConsumeMouseClick marks the current click/release as consumed by a modal.
// Box selection / picking must check WasMouseConsumedThisFrame first.
func (c *Context) ConsumeMouseClick() {
	c.swallowMouse = true
	if c.finishCool < 2 {
		c.finishCool = 2
	}
}

func (c *Context) WasMouseConsumedThisFrame() bool { return c.swallowMouse }

// ---- Modal state machine / mutual exclusion ----

func (c *Context) IsIdle() bool { return c.OpState == StateIdle }

func (c *Context) ActiveOpName() string { return c.opName }

// StartOp attempts to start an exclusive Operation.
// Returns false if another operation is already running.
func (c *Context) StartOp(op Operation) bool {
	if c.OpState != StateIdle {
		return false
	}
	c.CurrentOp = op
	c.OpState = StateModalActive
	c.IsOperationBusy = true
	if op != nil {
		c.opName = op.Name()
		op.OnStart(c)
	}
	return true
}

// TryAcquireOp is a lightweight mutual-exclusion lock for tools that
// manage their own operation state. Returns false when another operation
// is already active.
func (c *Context) TryAcquireOp(name string) bool {
	if c.OpState != StateIdle {
		return false
	}
	c.OpState = StateModalActive
	c.IsOperationBusy = true
	c.opName = name
	return true
}

// ForceAcquireOp acquires the lock even if busy (for duplicate->grab
// style chaining where the caller owns the previous op). Prefer
// TryAcquireOp for new user-initiated operations.
func (c *Context) ForceAcquireOp(name string) {
	c.OpState = StateModalActive
	c.IsOperationBusy = true
	c.opName = name
}

func (c *Context) CancelActiveOp() {
	if c.CurrentOp != nil {
		c.CurrentOp.OnCancel(c)
	}
	c.finishOp()
}

func (c *Context) ApplyActiveOp() {
	if c.CurrentOp != nil {
		c.CurrentOp.OnApply(c)
	}
	c.finishOp()
}

// ReleaseOp ends a TryAcquireOp-based operation as applied.
func (c *Context) ReleaseOp() { c.finishOp() }

// CancelOp ends a TryAcquireOp-based operation as cancelled.
func (c *Context) CancelOp() { c.finishOp() }

func (c *Context) finishOp() {
	c.CurrentOp = nil
	c.opName = ""
	c.OpState = StateModalFinishing
	c.IsOperationBusy = false
	// Swallow the confirming/cancelling click so it cannot leak into
	// box selection or picking on this and the next frame.
	c.swallowMouse = true
	c.finishCool = 2
}

// BeginFrame must be called at the start of each frame (engine does this).
// It ages the finishing cooldown; swallowMouse stays set while cooling.
func (c *Context) BeginFrame() {
	c.shortcutConsumed = false
	if c.OpState == StateModalFinishing {
		c.finishCool--
		if c.finishCool <= 0 {
			c.OpState = StateIdle
			c.swallowMouse = false
			c.finishCool = 0
		}
	} else if !c.swallowMouse {
		// nothing to age
	} else if c.finishCool > 0 {
		c.finishCool--
		if c.finishCool <= 0 {
			c.swallowMouse = false
		}
	} else {
		// One-frame swallow (e.g. ConsumeShortcut-adjacent): clear.
		c.swallowMouse = false
	}
}

func (c *Context) ActiveObject() *mesh.Object {
	for i := range c.Objects {
		if c.Objects[i].ID == c.SelID {
			return &c.Objects[i]
		}
	}
	return nil
}

func (c *Context) AddObject(name string, m mesh.Data) {
	c.NextID++
	o := mesh.Object{
		ID: c.NextID, Name: name, Position: rl.Vector3{Y: 1}, Scale: rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible: true, Selectable: true, Mesh: m, Material: mesh.Material{Color: [4]float32{0.82, 0.82, 0.84, 1}, Roughness: 0.4, Metallic: 0.1, Opacity: 1.0},
		IsDirty: true,
	}
	c.Objects = append(c.Objects, o)
	c.SelID = o.ID
	c.History.Save(c.Objects, c.SelID)
}

func (c *Context) AddTexturedPlane(name string, tex rl.Texture2D, texPath string, pos rl.Vector3) {
	c.NextID++
	aspect := float32(tex.Height) / float32(tex.Width)
	if aspect == 0 {
		aspect = 1.0
	}
	baseWidth := float32(4.0)
	baseHeight := baseWidth * aspect

	// Auto-align the plane with the matching orthographic preset based
	// on the file name (front/default faces +Z, side faces +X, top faces
	// -Y). The mesh itself is a first-class quad: fully grabbable,
	// rotatable, scalable, and editable like any other mesh.
	rot := rl.Vector3{}
	lowerName := strings.ToLower(name)
	switch {
	case strings.Contains(lowerName, "left"):
		rot = rl.Vector3{Y: -90} // Left view (Ctrl+Numpad 3)
	case strings.Contains(lowerName, "side") || strings.Contains(lowerName, "right"):
		rot = rl.Vector3{Y: 90} // Right view (Numpad 3)
	case strings.Contains(lowerName, "back"):
		rot = rl.Vector3{Y: 180} // Back view (Ctrl+Numpad 1)
	case strings.Contains(lowerName, "bottom"):
		rot = rl.Vector3{X: 90} // Bottom view (Ctrl+Numpad 7)
	case strings.Contains(lowerName, "top"):
		rot = rl.Vector3{X: -90} // Top view (Numpad 7)
	}

	planeMesh := mesh.TexturedPlane(baseWidth, baseHeight)
	o := mesh.Object{
		ID: c.NextID, Name: name, Position: pos, Rotation: rot, Scale: rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible: true, Selectable: true, Mesh: planeMesh,
		Material: mesh.Material{
			Texture:     tex,
			HasTexture:  true,
			TexturePath: texPath,
			Opacity:     0.85,
			DoubleSided: true,
			Color:       [4]float32{1, 1, 1, 1},
		},
		IsDirty: true,
	}
	c.Objects = append(c.Objects, o)
	c.SelID = o.ID
	if c.Textures != nil {
		c.Textures.Register(c.toRelPath(texPath), tex)
	}
	c.History.Save(c.Objects, c.SelID)
}

// toRelPath converts an absolute texture path inside the project into a
// project-relative path for manifest persistence and cache keys.
func (c *Context) toRelPath(texPath string) string {
	if texPath == "" || c.Project == nil {
		return texPath
	}
	if rel, err := filepath.Rel(c.Project.Root, texPath); err == nil && rel != "" && rel[0] != '.' {
		return rel
	}
	return texPath
}

// ApplyProjectMaterials resolves Manifest.Materials after geometry load:
// every object whose name has a material entry gets its color/opacity/
// double-sided flags plus its texture (loaded once via the shared cache).
// This is what makes a texture painted in one tool appear in all others.
func (c *Context) ApplyProjectMaterials() {
	if c.Project == nil || len(c.Project.Manifest.Materials) == 0 {
		return
	}
	for i := range c.Objects {
		o := &c.Objects[i]
		entry, ok := c.Project.Manifest.Materials[o.Name]
		if !ok {
			continue
		}
		if entry.Color[0] > 0 || entry.Color[1] > 0 || entry.Color[2] > 0 || entry.Color[3] > 0 {
			o.Material.Color = entry.Color
		} else if entry.Texture != "" {
			o.Material.Color = [4]float32{1, 1, 1, 1}
		}
		if entry.Opacity > 0 {
			o.Material.Opacity = entry.Opacity
		}
		o.Material.DoubleSided = entry.DoubleSided
		if entry.Texture != "" && c.Textures != nil {
			if tex, ok := c.Textures.Get(c.Project.Root, entry.Texture); ok {
				o.Material.Texture = tex
				o.Material.HasTexture = true
				o.Material.TexturePath = entry.Texture
			}
		}
	}
}

// SyncMaterialsToManifest writes current textured-object assignments back
// into Manifest.Materials (project-relative paths). Tools call this before
// saving the project so assignments persist across sessions and tools.
func (c *Context) SyncMaterialsToManifest() {
	if c.Project == nil {
		return
	}
	mats := make(map[string]project.MaterialEntry)
	for _, o := range c.Objects {
		if !o.Material.HasTexture && o.Material.TexturePath == "" {
			continue
		}
		mats[o.Name] = project.MaterialEntry{
			Texture:     c.toRelPath(o.Material.TexturePath),
			Color:       o.Material.Color,
			Opacity:     o.Material.Opacity,
			DoubleSided: o.Material.DoubleSided,
		}
	}
	c.Project.Manifest.Materials = mats
}

// SaveProject writes the active scene to the project's mesh.obj and
// updates macaron.json with current material assignments.
func (c *Context) SaveProject() error {
	if c.Project == nil {
		return fmt.Errorf("no project loaded")
	}
	c.SyncMaterialsToManifest()
	if err := c.Project.Save(); err != nil {
		return fmt.Errorf("failed to save manifest: %w", err)
	}
	if c.Project.MeshPath != "" {
		dir := filepath.Dir(c.Project.MeshPath)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create mesh directory: %w", err)
		}
		switch strings.ToLower(filepath.Ext(c.Project.MeshPath)) {
		case ".glb":
			if err := io.ExportGLB(c.Project.MeshPath, c.Objects, c.Rigs, c.Anims, c.Project.Root); err != nil {
				return fmt.Errorf("failed to export GLB: %w", err)
			}
		case ".gltf":
			if err := io.ExportGLTF(c.Project.MeshPath, c.Objects, c.Rigs, c.Anims, c.Project.Root); err != nil {
				return fmt.Errorf("failed to export glTF: %w", err)
			}
		default:
			if err := io.ExportOBJ(c.Project.MeshPath, c.Objects); err != nil {
				return fmt.Errorf("failed to export mesh: %w", err)
			}
		}
	}
	return nil
}

func (c *Context) Undo() bool {
	if state, ok := c.History.Undo(); ok {
		c.Objects = state.Objects
		c.SelID = state.SelID
		c.LastUndoTag = state.Tag
		c.SetStatus("Undo")
		return true
	}
	return false
}

func (c *Context) Redo() bool {
	if state, ok := c.History.Redo(); ok {
		c.Objects = state.Objects
		c.SelID = state.SelID
		c.LastUndoTag = state.Tag
		c.SetStatus("Redo")
		return true
	}
	return false
}

func (c *Context) SetStatus(s string) { c.StatusMsg = s; c.StatusTimer = 3 }
