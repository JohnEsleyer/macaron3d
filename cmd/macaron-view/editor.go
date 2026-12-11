package main

import (
	"encoding/binary"
	"fmt"
	std_io "io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/engine"
	"macaron/pkg/io"
	"macaron/pkg/lang"
	"macaron/pkg/mesh"
	"macaron/pkg/render"
)

type transformKind int

const (
	opGrab transformKind = iota
	opRotate
	opScale
)

// TransformOp implements Blender-style modal G/R/S transforms with X/Y/Z axis
// locks, Shift snapping, and full Context.History undo/redo integration.
type TransformOp struct {
	kind      transformKind
	axisLock  int // -1 free, 0 X, 1 Y, 2 Z
	origPos   rl.Vector3
	origRot   rl.Vector3
	origScale rl.Vector3
	accum     rl.Vector2
}

func (op *TransformOp) Name() string {
	switch op.kind {
	case opRotate:
		return "Rotate"
	case opScale:
		return "Scale"
	default:
		return "Grab"
	}
}

func (op *TransformOp) OnStart(ctx *engine.Context) {
	op.axisLock = -1
	op.accum = rl.Vector2{}
	if o := ctx.ActiveObject(); o != nil {
		op.origPos = o.Position
		op.origRot = o.Rotation
		op.origScale = o.Scale
	}
}

func (op *TransformOp) Update(ctx *engine.Context, _ float32) (done bool, applied bool) {
	o := ctx.ActiveObject()
	if o == nil {
		return true, false
	}

	if rl.IsKeyPressed(rl.KeyX) {
		if op.axisLock == 0 {
			op.axisLock = -1
		} else {
			op.axisLock = 0
		}
	} else if rl.IsKeyPressed(rl.KeyY) {
		if op.axisLock == 1 {
			op.axisLock = -1
		} else {
			op.axisLock = 1
		}
	} else if rl.IsKeyPressed(rl.KeyZ) {
		if op.axisLock == 2 {
			op.axisLock = -1
		} else {
			op.axisLock = 2
		}
	}

	if rl.IsKeyPressed(rl.KeyEscape) || rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		return true, false
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		return true, true
	}

	d := rl.GetMouseDelta()
	op.accum.X += d.X
	op.accum.Y += d.Y
	snap := ctx.ShiftDown()

	cam := ctx.Camera.Camera
	fwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(fwd, cam.Up))
	up := rl.Vector3CrossProduct(right, fwd)

	switch op.kind {
	case opGrab:
		sens := ctx.Camera.Distance * 0.0022
		delta := rl.Vector3Add(rl.Vector3Scale(right, op.accum.X*sens), rl.Vector3Scale(up, -op.accum.Y*sens))
		if op.axisLock == 0 {
			delta = rl.Vector3{X: delta.X}
		} else if op.axisLock == 1 {
			delta = rl.Vector3{Y: delta.Y}
		} else if op.axisLock == 2 {
			delta = rl.Vector3{Z: delta.Z}
		}
		np := rl.Vector3Add(op.origPos, delta)
		if snap {
			np.X = float32(math.Round(float64(np.X)*2)) / 2
			np.Y = float32(math.Round(float64(np.Y)*2)) / 2
			np.Z = float32(math.Round(float64(np.Z)*2)) / 2
		}
		o.Position = np

	case opRotate:
		deg := op.accum.X * 0.5
		if snap {
			deg = float32(math.Round(float64(deg)/15.0)) * 15.0
		}
		nr := op.origRot
		switch op.axisLock {
		case 0:
			nr.X += deg
		case 2:
			nr.Z += deg
		default:
			nr.Y += deg
		}
		o.Rotation = nr

	case opScale:
		fac := float32(1.0) + (op.accum.X-op.accum.Y)*0.005
		if fac < 0.05 {
			fac = 0.05
		}
		if snap {
			fac = float32(math.Round(float64(fac)*4)) / 4
		}
		ns := op.origScale
		switch op.axisLock {
		case 0:
			ns.X *= fac
		case 1:
			ns.Y *= fac
		case 2:
			ns.Z *= fac
		default:
			ns = rl.Vector3Scale(ns, fac)
		}
		o.Scale = ns
	}
	return false, false
}

func (op *TransformOp) Draw3D(ctx *engine.Context) {
	render.DrawTransformAxes3D(ctx.ActiveObject(), ctx.Objects, op.axisLock)
}

func (op *TransformOp) OnCancel(ctx *engine.Context) {
	if o := ctx.ActiveObject(); o != nil {
		o.Position = op.origPos
		o.Rotation = op.origRot
		o.Scale = op.origScale
	}
}

func (op *TransformOp) OnApply(ctx *engine.Context) {
	ctx.History.Save(ctx.Objects, ctx.SelID)
	ctx.SetStatus(op.Name() + " applied")
}

// EditorTool turns Macaron into an interactive 3D world editor for Groot
// (.groot.json levels, .mac scenes with non-destructive .layout.json overrides,
// or live snapshots pulled from groot-host).
type EditorTool struct {
	TargetPath    string // .groot.json or .mac
	AssetDir      string // Groot assets folder for .glb resolution
	WorldName     string
	IsMacSource   bool
	ShowBounds    bool
	ShowGameCam   bool
	ShowLight     bool
	LastModTime   int64
	Light         io.GrootLight
	GameCamPos    rl.Vector3
	GameCamTarget rl.Vector3
	GameCamFOV    float32
	ClearColor    [4]float32
	LiveSocket    string
	LiveStatus    string
	BannerMsg     string
	BannerTimer   float32
	NewAssetInput string
}

func (e *EditorTool) Name() string        { return "Macaron Groot World Editor" }
func (e *EditorTool) Description() string { return "Optional 3D level editor & live world inspector for Groot" }

func (e *EditorTool) Shortcuts() []engine.ShortcutHelp {
	return []engine.ShortcutHelp{
		{Key: "LMB (Viewport)", Description: "Select object"},
		{Key: "G / R / S", Description: "Grab / Rotate / Scale (+ X/Y/Z lock, Shift snap)"},
		{Key: "Shift + D", Description: "Duplicate selected object"},
		{Key: "X", Description: "Delete selected object"},
		{Key: "Ctrl + Z / Y", Description: "Undo / Redo"},
		{Key: "Ctrl + S", Description: "Save world / layout overrides"},
		{Key: "F", Description: "Focus camera on selected object"},
		{Key: "B", Description: "Toggle AABB3D bounds overlay"},
	}
}

func (e *EditorTool) Init(ctx *engine.Context) error {
	e.ShowBounds = true
	e.ShowGameCam = true
	e.ShowLight = true
	e.Light = io.GrootLight{
		Dir:       [3]float32{0.3, -1.0, 0.5},
		Color:     [4]float32{1, 1, 1, 1},
		Intensity: 1.0,
	}
	e.GameCamPos = rl.Vector3{X: 0, Y: 8, Z: 18}
	e.GameCamTarget = rl.Vector3{X: 0, Y: 0, Z: 0}
	e.GameCamFOV = 45
	e.ClearColor = [4]float32{0.08, 0.10, 0.14, 1.0}
	e.WorldName = "groot_world"

	if e.TargetPath == "" && ctx.Project != nil {
		cand := filepath.Join(ctx.Project.Root, "world.groot.json")
		if _, err := os.Stat(cand); err == nil {
			e.TargetPath = cand
		} else {
			e.TargetPath = filepath.Join(ctx.Project.Root, ctx.Project.Manifest.Script)
		}
	}
	if e.AssetDir == "" && ctx.Project != nil {
		e.AssetDir = filepath.Join(ctx.Project.Root, "assets")
		if _, err := os.Stat(e.AssetDir); err != nil {
			e.AssetDir = ctx.Project.Root
		}
	}

	if strings.HasSuffix(strings.ToLower(e.TargetPath), ".mac") {
		e.IsMacSource = true
		e.loadMacWithOverrides(ctx)
	} else if e.TargetPath != "" {
		if _, err := os.Stat(e.TargetPath); err == nil {
			e.loadGrootWorld(ctx)
		}
	}

	if len(ctx.Objects) == 0 {
		// Starter ground + cube so an empty editor opens with a usable scene.
		e.spawnPrimitive(ctx, "plane", rl.Vector3{X: 0, Y: 0, Z: 0}, rl.Vector3{X: 20, Y: 1, Z: 20}, [4]float32{0.25, 0.28, 0.34, 1})
		e.spawnPrimitive(ctx, "cube", rl.Vector3{X: 0, Y: 0.5, Z: 0}, rl.Vector3{X: 1, Y: 1, Z: 1}, [4]float32{0.2, 0.75, 0.95, 1})
	}
	ctx.History.Save(ctx.Objects, ctx.SelID)
	return nil
}

func (e *EditorTool) layoutOverridePath() string {
	return strings.TrimSuffix(e.TargetPath, filepath.Ext(e.TargetPath)) + ".layout.json"
}

func (e *EditorTool) loadMacWithOverrides(ctx *engine.Context) {
	src, err := os.ReadFile(e.TargetPath)
	if err != nil {
		e.banner("Read failed: " + err.Error())
		return
	}
	res, err := lang.Compile(string(src))
	if err != nil {
		e.banner("Compile error: " + err.Error())
		return
	}
	e.WorldName = res.SceneName
	for i := range res.Objects {
		res.Objects[i].SourceKind = "mac"
	}
	_ = io.ApplyLayoutOverrides(e.layoutOverridePath(), res.Objects)
	ctx.Objects = res.Objects
	ctx.Rigs = res.Rigs
	ctx.Anims = res.Anims
	ctx.NextID = len(res.Objects)
	if res.HasCamera {
		e.GameCamPos = res.CamPos
		e.GameCamTarget = res.CamTarget
		if res.CamFOV > 0 {
			e.GameCamFOV = res.CamFOV
		}
	}
	if res.HasBgColor {
		e.ClearColor = res.BgColor
		ctx.HasBackground = true
		ctx.BackgroundColor = res.BgColor
	}
}

func (e *EditorTool) loadGrootWorld(ctx *engine.Context) {
	w, objs, err := io.ImportGrootWorld(e.TargetPath, e.AssetDir)
	if err != nil {
		e.banner("Load world failed: " + err.Error())
		return
	}
	e.WorldName = w.Name
	e.Light = w.Light
	e.ClearColor = w.ClearColor
	ctx.HasBackground = true
	ctx.BackgroundColor = w.ClearColor
	e.GameCamPos = rl.Vector3{X: w.Camera.Pos[0], Y: w.Camera.Pos[1], Z: w.Camera.Pos[2]}
	e.GameCamTarget = rl.Vector3{X: w.Camera.Target[0], Y: w.Camera.Target[1], Z: w.Camera.Target[2]}
	if w.Camera.FOVDeg > 0 {
		e.GameCamFOV = w.Camera.FOVDeg
	}
	ctx.Objects = objs
	ctx.NextID = len(objs)
}

func (e *EditorTool) Update(ctx *engine.Context, dt float32) {
	ctx.AllowFaceHover = false
	if e.BannerTimer > 0 {
		e.BannerTimer -= dt
	}

	if !ctx.IsIdle() {
		return
	}
	allowMouse := !imgui.CurrentIO().WantCaptureMouse()
	allowKey := !imgui.CurrentIO().WantCaptureKeyboard()

	if allowKey && !ctx.WasShortcutConsumed() {
		switch {
		case ctx.ShiftDown() && rl.IsKeyPressed(rl.KeyD):
			e.duplicateSelected(ctx)
		case ctx.IsKeyTriggered(rl.KeyG) && ctx.ActiveObject() != nil:
			ctx.StartOp(&TransformOp{kind: opGrab})
		case ctx.IsKeyTriggered(rl.KeyR) && ctx.ActiveObject() != nil:
			ctx.StartOp(&TransformOp{kind: opRotate})
		case ctx.IsKeyTriggered(rl.KeyS) && ctx.ActiveObject() != nil:
			ctx.StartOp(&TransformOp{kind: opScale})
		case ctx.IsKeyTriggered(rl.KeyX) && ctx.ActiveObject() != nil:
			e.deleteSelected(ctx)
		case ctx.IsKeyTriggered(rl.KeyB):
			e.ShowBounds = !e.ShowBounds
		case ctx.IsKeyTriggered(rl.KeyF):
			if o := ctx.ActiveObject(); o != nil {
				w := o.GetWorldMatrix(ctx.Objects)
				ctx.Camera.Target = rl.Vector3{X: w.M12, Y: w.M13, Z: w.M14}
				ctx.Camera.Update()
			}
		}
	}

	if allowMouse && !ctx.WasMouseConsumedThisFrame() && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !ctx.AltDown() {
		ray := rl.GetMouseRay(rl.GetMousePosition(), ctx.Camera.Camera)
		bestDist := float32(1e9)
		bestID := -1
		for i := range ctx.Objects {
			o := &ctx.Objects[i]
			if !o.Visible || !o.Selectable {
				continue
			}
			if hit, dist, _ := o.RaycastWorld(ray, ctx.Objects); hit && dist < bestDist {
				bestDist = dist
				bestID = o.ID
			}
		}
		ctx.SelID = bestID
	}
}

func (e *EditorTool) Draw3D(ctx *engine.Context) {
	if sel := ctx.ActiveObject(); sel != nil && ctx.CurrentOp == nil {
		render.DrawTransformAxes3D(sel, ctx.Objects, -1)
	}
	if e.ShowBounds {
		for i := range ctx.Objects {
			o := &ctx.Objects[i]
			if !o.Visible {
				continue
			}
			col := rl.NewColor(90, 210, 255, 160)
			if o.ID == ctx.SelID {
				col = rl.NewColor(255, 215, 0, 255)
			}
			render.DrawSelectionBox(o, o.GetActiveMesh(), ctx.Objects, col)
		}
	}
	if e.ShowGameCam {
		render.DrawCameraFrustum(e.GameCamPos, e.GameCamTarget, e.GameCamFOV, 16.0/9.0, 0.3, 6.0, rl.NewColor(255, 190, 60, 220))
	}
	if e.ShowLight {
		render.DrawDirectionalLightGizmo(rl.Vector3{Y: 6}, rl.Vector3{X: e.Light.Dir[0], Y: e.Light.Dir[1], Z: e.Light.Dir[2]}, e.Light.Color)
	}
}

func (e *EditorTool) DrawUI(ctx *engine.Context) {
	ioUI := imgui.CurrentIO()
	ds := ioUI.DisplaySize()

	if imgui.BeginMainMenuBar() {
		if imgui.BeginMenu("Groot World") {
			if imgui.MenuItemBool("Save (Ctrl+S)") {
				_ = e.OnSave(ctx)
			}
			if imgui.MenuItemBool("Export .ube World Module") {
				e.exportUbe(ctx)
			}
			if imgui.MenuItemBool("Export .groot.json") {
				e.saveAsGrootJSON(ctx)
			}
			imgui.Separator()
			if imgui.MenuItemBool("Add Cube") {
				e.spawnPrimitive(ctx, "cube", rl.Vector3{Y: 0.5}, rl.Vector3{X: 1, Y: 1, Z: 1}, [4]float32{0.3, 0.8, 1.0, 1.0})
			}
			if imgui.MenuItemBool("Add Plane") {
				e.spawnPrimitive(ctx, "plane", rl.Vector3{}, rl.Vector3{X: 10, Y: 1, Z: 10}, [4]float32{0.35, 0.38, 0.44, 1.0})
			}
			if e.LiveSocket != "" && imgui.MenuItemBool("Sync Snapshot from Running Groot") {
				e.pullLiveSnapshot(ctx)
			}
			imgui.Separator()
			imgui.MenuItemBoolPtr("Show AABB3D Bounds (B)", "", &e.ShowBounds)
			imgui.MenuItemBoolPtr("Show Game Camera Frustum", "", &e.ShowGameCam)
			imgui.MenuItemBoolPtr("Show Directional Light", "", &e.ShowLight)
			imgui.EndMenu()
		}
		imgui.EndMainMenuBar()
	}

	// Outliner
	imgui.SetNextWindowPosV(imgui.NewVec2(12, 34), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(imgui.NewVec2(280, ds.Y*0.42), imgui.CondFirstUseEver)
	if imgui.BeginV("World Outliner##grootOutliner", nil, imgui.WindowFlagsNoCollapse) {
		imgui.TextColored(imgui.NewVec4(0.45, 0.85, 1.0, 1.0), fmt.Sprintf("World: %s (%d)", e.WorldName, len(ctx.Objects)))
		if imgui.Button("+ Cube") {
			e.spawnPrimitive(ctx, "cube", rl.Vector3{Y: 0.5}, rl.Vector3{X: 1, Y: 1, Z: 1}, [4]float32{0.3, 0.8, 1.0, 1.0})
		}
		imgui.SameLine()
		if imgui.Button("+ Plane") {
			e.spawnPrimitive(ctx, "plane", rl.Vector3{}, rl.Vector3{X: 10, Y: 1, Z: 10}, [4]float32{0.35, 0.38, 0.44, 1.0})
		}
		imgui.SameLine()
		if imgui.Button("Save") {
			_ = e.OnSave(ctx)
		}
		if e.LiveSocket != "" {
			if imgui.Button("Pull Live Groot Frame") {
				e.pullLiveSnapshot(ctx)
			}
			if e.LiveStatus != "" {
				imgui.TextDisabled(e.LiveStatus)
			}
		}
		imgui.Separator()
		for i := range ctx.Objects {
			o := &ctx.Objects[i]
			if o.ID == ctx.SelID {
				imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.24, 0.45, 0.82, 1.0))
			} else {
				imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.18, 0.20, 0.25, 0.7))
			}
			label := fmt.Sprintf("%s [%s]##ed_%d", o.Name, o.SourceKind, o.ID)
			if imgui.Button(label) {
				ctx.SelID = o.ID
			}
			imgui.PopStyleColor()
		}
	}
	imgui.End()

	// Inspector
	imgui.SetNextWindowPosV(imgui.NewVec2(12, ds.Y*0.48+18), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(imgui.NewVec2(280, ds.Y*0.45), imgui.CondFirstUseEver)
	if imgui.BeginV("Object & Environment##grootInsp", nil, imgui.WindowFlagsNoCollapse) {
		if o := ctx.ActiveObject(); o != nil {
			imgui.TextColored(imgui.NewVec4(1.0, 0.85, 0.3, 1.0), o.Name)
			pos := [3]float32{o.Position.X, o.Position.Y, o.Position.Z}
			if imgui.DragFloat3V("Pos", &pos, 0.05, -500, 500, "%.2f", 0) {
				o.Position = rl.Vector3{X: pos[0], Y: pos[1], Z: pos[2]}
			}
			rot := [3]float32{o.Rotation.X, o.Rotation.Y, o.Rotation.Z}
			if imgui.DragFloat3V("Rot (deg)", &rot, 0.5, -360, 360, "%.1f", 0) {
				o.Rotation = rl.Vector3{X: rot[0], Y: rot[1], Z: rot[2]}
			}
			sc := [3]float32{o.Scale.X, o.Scale.Y, o.Scale.Z}
			if imgui.DragFloat3V("Scale", &sc, 0.05, 0.01, 200, "%.2f", 0) {
				o.Scale = rl.Vector3{X: sc[0], Y: sc[1], Z: sc[2]}
			}
			col := o.Material.Color
			if imgui.ColorEdit4("Tint", &col) {
				o.Material.Color = col
			}
			imgui.SliderFloat("Roughness", &o.Material.Roughness, 0.04, 1.0)
			imgui.SliderFloat("Metallic", &o.Material.Metallic, 0.0, 1.0)
			imgui.Checkbox("Visible", &o.Visible)
			if imgui.Button("Duplicate [Shift+D]") {
				e.duplicateSelected(ctx)
			}
			imgui.SameLine()
			if imgui.Button("Delete [X]") {
				e.deleteSelected(ctx)
			}
		} else {
			imgui.TextDisabled("Click an object to edit transform & tint.")
		}

		imgui.Separator()
		if imgui.CollapsingHeaderTreeNodeFlags("Groot Camera & Light") {
			gpos := [3]float32{e.GameCamPos.X, e.GameCamPos.Y, e.GameCamPos.Z}
			if imgui.DragFloat3V("Cam Pos", &gpos, 0.2, -500, 500, "%.2f", 0) {
				e.GameCamPos = rl.Vector3{X: gpos[0], Y: gpos[1], Z: gpos[2]}
			}
			gtgt := [3]float32{e.GameCamTarget.X, e.GameCamTarget.Y, e.GameCamTarget.Z}
			if imgui.DragFloat3V("Cam Target", &gtgt, 0.2, -500, 500, "%.2f", 0) {
				e.GameCamTarget = rl.Vector3{X: gtgt[0], Y: gtgt[1], Z: gtgt[2]}
			}
			imgui.SliderFloat("Cam FOV", &e.GameCamFOV, 15, 110)
			if imgui.Button("Copy Viewport -> Game Cam") {
				e.GameCamPos = ctx.Camera.Camera.Position
				e.GameCamTarget = ctx.Camera.Target
				e.GameCamFOV = ctx.Camera.FOV
			}
			imgui.DragFloat3V("Light Dir", &e.Light.Dir, 0.02, -1, 1, "%.2f", 0)
			imgui.ColorEdit4("Light Color", &e.Light.Color)
			imgui.SliderFloat("Light Intensity", &e.Light.Intensity, 0, 3.0)
			if imgui.ColorEdit4("Clear Color", &e.ClearColor) {
				ctx.HasBackground = true
				ctx.BackgroundColor = e.ClearColor
			}
		}

		// Quick .glb spawner from GROOT_ASSET_DIR
		if entries, err := os.ReadDir(e.AssetDir); err == nil {
			imgui.Separator()
			if imgui.CollapsingHeaderTreeNodeFlags("Assets (.glb)") {
				for _, ent := range entries {
					if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".glb") {
						if imgui.Button("+ " + ent.Name()) {
							e.spawnGLB(ctx, ent.Name())
						}
					}
				}
			}
		}
	}
	imgui.End()

	if e.BannerTimer > 0 {
		imgui.SetNextWindowPosV(imgui.NewVec2(16, ds.Y-56), imgui.CondAlways, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(float32(len(e.BannerMsg)*7+28), 28), imgui.CondAlways)
		flags := imgui.WindowFlagsNoTitleBar | imgui.WindowFlagsNoResize | imgui.WindowFlagsNoMove | imgui.WindowFlagsNoInputs
		if imgui.BeginV("##edBanner", nil, flags) {
			imgui.Text(e.BannerMsg)
		}
		imgui.End()
	}
}

func (e *EditorTool) OnSave(ctx *engine.Context) error {
	if e.IsMacSource {
		if err := io.SaveLayoutOverrides(e.layoutOverridePath(), ctx.Objects); err != nil {
			e.banner("Save failed: " + err.Error())
			return err
		}
		e.banner("Saved overrides to " + filepath.Base(e.layoutOverridePath()))
		return nil
	}
	return e.saveAsGrootJSON(ctx)
}

func (e *EditorTool) saveAsGrootJSON(ctx *engine.Context) error {
	out := e.TargetPath
	if out == "" || strings.HasSuffix(strings.ToLower(out), ".mac") {
		base := "world.groot.json"
		if ctx.Project != nil {
			out = filepath.Join(ctx.Project.Root, base)
		} else {
			out = base
		}
	}
	w := e.buildWorld(ctx)
	if err := io.ExportGrootWorld(out, w); err != nil {
		e.banner("Export failed: " + err.Error())
		return err
	}
	e.banner("Saved " + filepath.Base(out))
	return nil
}

func (e *EditorTool) exportUbe(ctx *engine.Context) {
	out := "world_gen.ube"
	if ctx.Project != nil {
		out = filepath.Join(ctx.Project.Root, "world_gen.ube")
	}
	w := e.buildWorld(ctx)
	if err := io.ExportGrootWorldUbe(out, "", w); err != nil {
		e.banner("Ube export failed: " + err.Error())
		return
	}
	e.banner("Exported " + filepath.Base(out))
}

func (e *EditorTool) buildWorld(ctx *engine.Context) *io.GrootWorld {
	w := io.BuildGrootWorld(e.WorldName, "assets", ctx.Camera, e.Light, e.ClearColor, ctx.Objects)
	w.Camera = io.GrootCamera{
		Pos:    [3]float32{e.GameCamPos.X, e.GameCamPos.Y, e.GameCamPos.Z},
		Target: [3]float32{e.GameCamTarget.X, e.GameCamTarget.Y, e.GameCamTarget.Z},
		FOVDeg: e.GameCamFOV,
		Near:   0.1,
		Far:    250.0,
	}
	return w
}

func (e *EditorTool) spawnPrimitive(ctx *engine.Context, kind string, pos, scale rl.Vector3, col [4]float32) {
	ctx.NextID++
	var md mesh.Data
	if kind == "plane" {
		md = mesh.Plane(1.0)
	} else {
		md = mesh.Cube(1.0)
		kind = "cube"
	}
	o := mesh.Object{
		ID:         ctx.NextID,
		Name:       fmt.Sprintf("%s_%d", kind, ctx.NextID),
		Position:   pos,
		Scale:      scale,
		Visible:    true,
		Selectable: true,
		Mesh:       md,
		Material:   mesh.Material{Color: col, Roughness: 0.5, Opacity: 1.0},
		SourceKind: kind,
		IsDirty:    true,
	}
	ctx.Objects = append(ctx.Objects, o)
	ctx.SelID = o.ID
	ctx.History.Save(ctx.Objects, ctx.SelID)
}

func (e *EditorTool) spawnGLB(ctx *engine.Context, relPath string) {
	full := filepath.Join(e.AssetDir, relPath)
	o, err := io.ImportGLBMerged(full)
	if err != nil {
		e.banner("GLB load failed: " + err.Error())
		return
	}
	ctx.NextID++
	o.ID = ctx.NextID
	o.Name = fmt.Sprintf("%s_%d", strings.TrimSuffix(filepath.Base(relPath), ".glb"), o.ID)
	o.SourceKind = "glb"
	o.SourcePath = relPath
	ctx.Objects = append(ctx.Objects, o)
	ctx.SelID = o.ID
	ctx.History.Save(ctx.Objects, ctx.SelID)
}

func (e *EditorTool) duplicateSelected(ctx *engine.Context) {
	sel := ctx.ActiveObject()
	if sel == nil {
		return
	}
	ctx.NextID++
	cp := *sel
	cp.ID = ctx.NextID
	cp.Name = fmt.Sprintf("%s_copy_%d", sel.Name, cp.ID)
	cp.Position.X += 1.0
	cp.Mesh.Vertices = append([]mesh.Vertex(nil), sel.Mesh.Vertices...)
	cp.Mesh.Faces = append([]mesh.Face(nil), sel.Mesh.Faces...)
	cp.Mesh.Edges = append([]mesh.Edge(nil), sel.Mesh.Edges...)
	ctx.Objects = append(ctx.Objects, cp)
	ctx.SelID = cp.ID
	ctx.History.Save(ctx.Objects, ctx.SelID)
}

func (e *EditorTool) deleteSelected(ctx *engine.Context) {
	for i := range ctx.Objects {
		if ctx.Objects[i].ID == ctx.SelID {
			ctx.Objects = append(ctx.Objects[:i], ctx.Objects[i+1:]...)
			ctx.SelID = -1
			ctx.History.Save(ctx.Objects, ctx.SelID)
			return
		}
	}
}

func (e *EditorTool) banner(msg string) {
	e.BannerMsg = msg
	e.BannerTimer = 2.5
}

func (e *EditorTool) pullLiveSnapshot(ctx *engine.Context) {
	conn, err := net.Dial("unix", e.LiveSocket)
	if err != nil {
		e.LiveStatus = "connect err: " + err.Error()
		return
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("world\n")); err != nil {
		e.LiveStatus = "write err: " + err.Error()
		return
	}
	var hdr [5]byte
	for {
		if _, err := std_io.ReadFull(conn, hdr[:]); err != nil {
			e.LiveStatus = "read err: " + err.Error()
			return
		}
		n := binary.LittleEndian.Uint32(hdr[1:5])
		// TelemetryServer streams 128-byte packets (type 0x01) concurrently; skip until MSG_CMD_REPLY (0x03).
		if hdr[0] == 0x01 {
			var skip [128]byte
			_, _ = std_io.ReadFull(conn, skip[:])
			continue
		}
		buf := make([]byte, n)
		if _, err := std_io.ReadFull(conn, buf); err != nil {
			e.LiveStatus = "payload err: " + err.Error()
			return
		}
		if hdr[0] == 0x03 {
			tmp := filepath.Join(os.TempDir(), "groot_live_snapshot.groot.json")
			if err := os.WriteFile(tmp, buf, 0644); err == nil {
				e.TargetPath = tmp
				e.IsMacSource = false
				e.loadGrootWorld(ctx)
				ctx.History.Save(ctx.Objects, ctx.SelID)
				e.LiveStatus = fmt.Sprintf("Synced %d live instances", len(ctx.Objects))
			}
			return
		}
	}
}
