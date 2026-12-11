package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/engine"
	"macaron/pkg/io"
	"macaron/pkg/lang"
	"macaron/pkg/mesh"
)

func (v *ViewerTool) Init(ctx *engine.Context) error {
	v.ShowOutliner = true
	v.ShowInspector = true
	v.ShowCodeRef = false
	v.ShowIndexProbe = true
	v.HoveredEdge = -1
	v.HoveredVert = -1
	v.ShadingIdx = 0
	v.ShowBones = true
	v.ActiveAnimIdx = -1
	v.Playing = false
	v.AnimTime = 0
	v.PlaybackSpeed = 1.0
	v.LoopAnim = true
	v.SelectedRig = -1
	v.SelectedBone = -1

	if v.ScriptOverride != "" {
		v.ScriptPath = v.ScriptOverride
	} else {
		scriptName := "scene.mac"
		if ctx.Project != nil && ctx.Project.Manifest.Script != "" {
			scriptName = ctx.Project.Manifest.Script
		}
		if ctx.Project != nil {
			v.ScriptPath = filepath.Join(ctx.Project.Root, scriptName)
		} else {
			v.ScriptPath = scriptName
		}
	}

	v.reloadScript(ctx, true, true)
	return nil
}

func (v *ViewerTool) Update(ctx *engine.Context, dt float32) {
	ctx.AllowFaceHover = true

	if v.BannerTimer > 0 {
		v.BannerTimer -= dt
	}

	// Hot reload: polling is deliberately tiny and cheap. A timestamp/size
	// check keeps the viewer independent from fsnotify while still feeling
	// instant when saving from VS Code.
	v.PollTimer += dt
	if v.PollTimer >= 0.15 {
		v.PollTimer = 0
		if st, err := os.Stat(v.ScriptPath); err == nil {
			if !st.ModTime().Equal(v.LastModTime) || st.Size() != v.LastSize {
				v.reloadScript(ctx, false, false)
			}
		} else if v.CompileError == "" {
			v.CompileError = fmt.Sprintf("Script not found: %s", v.ScriptPath)
			ctx.SetStatus("Scene script not found")
		}
	}

	allowMouse := !imgui.CurrentIO().WantCaptureMouse()
	allowKey := !imgui.CurrentIO().WantCaptureKeyboard()

	if allowKey && !ctx.WasShortcutConsumed() {
		switch {
		case rl.IsKeyPressed(rl.KeyF5):
			v.reloadScript(ctx, false, false)
		case ctx.IsKeyTriggered(rl.KeyZ):
			v.ShadingIdx = (v.ShadingIdx + 1) % 3
			switch v.ShadingIdx {
			case 0:
				ctx.RenderMode = engine.RenderModeDefault
				v.showBanner("Shading: Studio shaded")
			case 1:
				ctx.RenderMode = engine.RenderModeWireframe
				v.showBanner("Shading: Wireframe")
			case 2:
				ctx.RenderMode = engine.RenderModeXRay
				v.showBanner("Shading: X-Ray")
			}
		case ctx.IsKeyTriggered(rl.KeyI):
			v.ShowIndexProbe = !v.ShowIndexProbe
			v.showBanner(fmt.Sprintf("Index probe: %v", v.ShowIndexProbe))
		case ctx.IsKeyTriggered(rl.KeyN):
			v.ShowNormals = !v.ShowNormals
			v.showBanner(fmt.Sprintf("Vertex normals: %v", v.ShowNormals))
		case ctx.IsKeyTriggered(rl.KeyG):
			ctx.ShowAxisUnits = !ctx.ShowAxisUnits
		case ctx.IsKeyTriggered(rl.KeyF):
			v.focusCamera(ctx)
		case ctx.IsKeyTriggered(rl.KeyB):
			v.ShowBones = !v.ShowBones
			v.showBanner(fmt.Sprintf("Bones: %v", v.ShowBones))
		case ctx.IsKeyTriggered(rl.KeySpace):
			v.Playing = !v.Playing
			if v.ActiveAnimIdx < 0 && len(ctx.Anims) > 0 {
				v.ActiveAnimIdx = 0
				v.AnimTime = 0
			}
			v.showBanner(fmt.Sprintf("Playback: %v", v.Playing))
		case ctx.IsKeyTriggered(rl.KeyLeftBracket):
			v.cycleAnim(ctx, -1)
		case ctx.IsKeyTriggered(rl.KeyRightBracket):
			v.cycleAnim(ctx, 1)
		case ctx.IsKeyTriggered(rl.KeyTab):
			v.toggleZenMode()
		}
	}

	v.HoveredEdge = -1
	v.HoveredVert = -1
	if allowMouse && v.ShowIndexProbe {
		if obj := ctx.ActiveObject(); obj != nil {
			mouse := rl.GetMousePosition()
			v.HoveredEdge = findClosestEdge(ctx, obj, mouse)
			v.HoveredVert = findClosestVert(ctx, obj, mouse)
		}
	}

	if allowMouse && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !ctx.AltDown() {
		v.pickObject(ctx)
	}

	v.updateSkinning(ctx, dt)
}

func (v *ViewerTool) cycleAnim(ctx *engine.Context, dir int) {
	n := len(ctx.Anims)
	if n == 0 {
		v.ActiveAnimIdx = -1
		v.showBanner("No animation clips in scene")
		return
	}
	v.ActiveAnimIdx += dir
	if v.ActiveAnimIdx < -1 {
		v.ActiveAnimIdx = n - 1
	}
	if v.ActiveAnimIdx >= n {
		v.ActiveAnimIdx = -1
	}
	v.AnimTime = 0
	if v.ActiveAnimIdx < 0 {
		v.showBanner("Animation: Bind Pose")
	} else {
		v.showBanner("Animation: " + ctx.Anims[v.ActiveAnimIdx].Name)
	}
}

// updateSkinning advances the active clip and applies linear blend skinning
// to every rigged object. It runs every frame so the viewport and the
// exported asset always agree.
func (v *ViewerTool) updateSkinning(ctx *engine.Context, dt float32) {
	if len(ctx.Rigs) == 0 {
		return
	}
	var clip *mesh.AnimationClip
	if v.ActiveAnimIdx >= 0 && v.ActiveAnimIdx < len(ctx.Anims) {
		clip = &ctx.Anims[v.ActiveAnimIdx]
		dur := clip.Duration
		if dur <= 0 && len(clip.Keyframes) > 0 {
			dur = clip.Keyframes[len(clip.Keyframes)-1].Time
		}
		if v.Playing {
			v.AnimTime += dt * v.PlaybackSpeed
		}
		if dur > 0 {
			loop := v.LoopAnim || clip.Loop
			if v.AnimTime > dur {
				if loop {
					v.AnimTime = float32(math.Mod(float64(v.AnimTime), float64(dur)))
				} else {
					v.AnimTime = dur
					v.Playing = false
				}
			}
			if v.AnimTime < 0 {
				v.AnimTime = 0
			}
		}
	}

	for ri := range ctx.Rigs {
		rig := &ctx.Rigs[ri]
		var pose *mesh.SkeletonPose
		if clip != nil && clip.RigName == rig.Name {
			pose = mesh.EvaluatePose(rig, clip, v.AnimTime)
		} else {
			pose = mesh.NewRestPose(rig)
		}
		for oi := range ctx.Objects {
			o := &ctx.Objects[oi]
			if o.RigName == rig.Name {
				o.ApplySkinning(rig, pose)
			}
		}
	}
}

func (v *ViewerTool) reloadScript(ctx *engine.Context, applyCamera, clearOnError bool) {
	st, err := os.Stat(v.ScriptPath)
	if err != nil {
		v.CompileError = fmt.Sprintf("Script not found: %s", v.ScriptPath)
		ctx.SetStatus("Scene script not found")
		if clearOnError {
			ctx.Objects = nil
			ctx.SelID = -1
			ctx.NextID = 0
		}
		return
	}
	v.LastModTime = st.ModTime()
	v.LastSize = st.Size()

	src, err := os.ReadFile(v.ScriptPath)
	if err != nil {
		v.CompileError = err.Error()
		ctx.SetStatus("Failed to read scene script")
		if clearOnError {
			ctx.Objects = nil
			ctx.SelID = -1
			ctx.NextID = 0
		}
		return
	}

	start := time.Now()
	var res *lang.SceneResult
	var elapsed float64
	if strings.HasSuffix(strings.ToLower(v.ScriptPath), ".glb") {
		gs, gerr := io.ImportGLBScene(v.ScriptPath)
		elapsed = float64(time.Since(start).Microseconds()) / 1000.0
		if gerr != nil {
			v.CompileError = gerr.Error()
			ctx.SetStatus("GLB load error")
			return
		}
		res = &lang.SceneResult{
			SceneName: filepath.Base(v.ScriptPath),
			Objects:   gs.Objects,
			Rigs:      gs.Rigs,
			Anims:     gs.Anims,
		}
	} else {
		res, err = lang.CompileWithDir(string(src), filepath.Dir(v.ScriptPath))
		elapsed = float64(time.Since(start).Microseconds()) / 1000.0
		if err != nil {
			v.CompileError = err.Error()
			ctx.SetStatus("Compile error — press F5 after fixing scene.mac")
			if clearOnError {
				ctx.Objects = nil
				ctx.SelID = -1
				ctx.NextID = 0
			}
			return
		}
	}

	v.CompileError = ""
	v.CompileCount++
	v.LastBuildMs = elapsed
	v.SceneName = res.SceneName

	prevSelName := ""
	if active := ctx.ActiveObject(); active != nil {
		prevSelName = active.Name
	}

	// Textures need a live raylib context, so they are resolved here after
	// compilation rather than inside the headless evaluator.
	if ctx.Textures != nil {
		root := ""
		if ctx.Project != nil {
			root = ctx.Project.Root
		}
		for i := range res.Objects {
			o := &res.Objects[i]
			if o.Material.TexturePath == "" {
				continue
			}
			if tex, ok := ctx.Textures.Get(root, o.Material.TexturePath); ok {
				o.Material.Texture = tex
				o.Material.HasTexture = true
			}
		}
	}

	ctx.Objects = res.Objects
	ctx.Rigs = res.Rigs
	ctx.Anims = res.Anims
	ctx.NextID = len(res.Objects)

	// Keep animation playback state coherent across hot reloads.
	if len(res.Anims) == 0 {
		v.ActiveAnimIdx = -1
		v.AnimTime = 0
		v.Playing = false
	} else {
		if v.ActiveAnimIdx < -1 || v.ActiveAnimIdx >= len(res.Anims) {
			v.ActiveAnimIdx = 0
			v.AnimTime = 0
		}
		if v.ActiveAnimIdx == -1 {
			v.ActiveAnimIdx = 0
			v.AnimTime = 0
			v.Playing = true
		}
	}
	if len(res.Rigs) == 0 {
		v.SelectedRig = -1
	} else if v.SelectedRig < 0 || v.SelectedRig >= len(res.Rigs) {
		v.SelectedRig = 0
	}
	v.SelectedBone = -1

	ctx.SelID = -1
	if prevSelName != "" {
		for _, o := range ctx.Objects {
			if o.Name == prevSelName {
				ctx.SelID = o.ID
				break
			}
		}
	}
	if ctx.SelID == -1 && len(ctx.Objects) > 0 {
		ctx.SelID = ctx.Objects[0].ID
	}

	if res.HasGridSet {
		ctx.ShowAxisUnits = res.ShowGrid
	}
	ctx.HasBackground = res.HasBgColor
	if res.HasBgColor {
		ctx.BackgroundColor = res.BgColor
	}
	if applyCamera && res.HasCamera {
		ctx.Camera.Target = res.CamTarget
		diff := rl.Vector3Subtract(res.CamPos, res.CamTarget)
		dist := rl.Vector3Length(diff)
		if dist > 0.001 {
			ctx.Camera.Distance = dist
			ctx.Camera.Pitch = float32(math.Asin(float64(diff.Y/dist))) * rl.Rad2deg
			ctx.Camera.Yaw = float32(math.Atan2(float64(diff.X), float64(diff.Z))) * rl.Rad2deg
		}
		if res.CamFOV > 0 {
			ctx.Camera.FOV = res.CamFOV
		}
		ctx.Camera.Update()
	}

	msg := fmt.Sprintf("Reloaded %s — %d objects in %.1f ms", filepath.Base(v.ScriptPath), len(ctx.Objects), elapsed)
	ctx.SetStatus(msg)
	v.showBanner(msg)
}

func (v *ViewerTool) OnExportMixamoZip(ctx *engine.Context) error {
	root := ""
	base := "bot_buddy"
	if ctx.Project != nil {
		root = ctx.Project.Root
		if ctx.Project.Manifest.Name != "" {
			base = ctx.Project.Manifest.Name
		}
	}
	out := filepath.Join(root, base+"_mixamo.zip")
	if err := io.ExportMixamoZip(out, ctx.Objects); err != nil {
		v.showBanner("Mixamo export failed: " + err.Error())
		return err
	}
	v.showBanner("Exported " + filepath.Base(out) + " for Mixamo")
	return nil
}

func (v *ViewerTool) OnSave(ctx *engine.Context) error {
	if err := ctx.SaveProject(); err != nil {
		v.showBanner("Export failed: " + err.Error())
		return err
	}
	v.showBanner("Exported mesh and macaron.json")
	return nil
}

// OnExportGLB writes a game-ready binary glTF of the current scene next to
// the project manifest.
func (v *ViewerTool) OnExportGLB(ctx *engine.Context) error {
	root := ""
	base := "scene"
	if ctx.Project != nil {
		root = ctx.Project.Root
		if ctx.Project.Manifest.Mesh != "" {
			base = strings.TrimSuffix(ctx.Project.Manifest.Mesh, filepath.Ext(ctx.Project.Manifest.Mesh))
			if base == "" {
				base = "scene"
			}
		}
	}
	path := filepath.Join(root, base+".glb")
	if root == "" {
		path = base + ".glb"
	}
	if err := io.ExportGLB(path, ctx.Objects, ctx.Rigs, ctx.Anims, root); err != nil {
		v.showBanner("GLB export failed: " + err.Error())
		return err
	}
	v.showBanner("Exported " + filepath.Base(path))
	return nil
}

func (v *ViewerTool) focusCamera(ctx *engine.Context) {
	target := rl.Vector3{X: 0, Y: 1, Z: 0}
	if obj := ctx.ActiveObject(); obj != nil {
		target = rl.Vector3Transform(rl.Vector3{}, obj.GetWorldMatrix(ctx.Objects))
	}
	ctx.Camera.Target = target
	ctx.Camera.Update()
}

func (v *ViewerTool) toggleZenMode() {
	if v.ShowOutliner || v.ShowInspector || v.ShowCodeRef {
		v.SavedOutliner = v.ShowOutliner
		v.SavedInsp = v.ShowInspector
		v.SavedCodeRef = v.ShowCodeRef
		v.ShowOutliner = false
		v.ShowInspector = false
		v.ShowCodeRef = false
		v.ZenSaved = true
		return
	}
	if v.ZenSaved {
		v.ShowOutliner = v.SavedOutliner
		v.ShowInspector = v.SavedInsp
		v.ShowCodeRef = v.SavedCodeRef
		return
	}
	v.ShowOutliner = true
	v.ShowInspector = true
}

func (v *ViewerTool) showBanner(msg string) {
	v.BannerMsg = msg
	v.BannerTimer = 2.5
}

func (v *ViewerTool) pickObject(ctx *engine.Context) {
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

func distToSeg2D(p, a, b rl.Vector2) float32 {
	ab := rl.Vector2Subtract(b, a)
	lenSq := ab.X*ab.X + ab.Y*ab.Y
	if lenSq < 1e-4 {
		return rl.Vector2Distance(p, a)
	}
	t := rl.Vector2DotProduct(rl.Vector2Subtract(p, a), ab) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return rl.Vector2Distance(p, rl.Vector2Add(a, rl.Vector2Scale(ab, t)))
}

func findClosestEdge(ctx *engine.Context, obj *mesh.Object, mousePos rl.Vector2) int {
	m := obj.GetActiveMesh()
	cam := ctx.Camera.Camera
	camFwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	bestEdge := -1
	bestScore := float32(1e9)
	for ei, e := range m.Edges {
		if e.V1 < 0 || e.V1 >= len(m.Vertices) || e.V2 < 0 || e.V2 >= len(m.Vertices) {
			continue
		}
		p1 := obj.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
		p2 := obj.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
		v1 := rl.Vector3Subtract(p1, cam.Position)
		v2 := rl.Vector3Subtract(p2, cam.Position)
		if rl.Vector3DotProduct(v1, camFwd) <= 0.05 || rl.Vector3DotProduct(v2, camFwd) <= 0.05 {
			continue
		}
		s1 := rl.GetWorldToScreen(p1, cam)
		s2 := rl.GetWorldToScreen(p2, cam)
		d := distToSeg2D(mousePos, s1, s2)
		if d <= 12.0 {
			score := d + (rl.Vector3Length(v1)+rl.Vector3Length(v2))*0.05
			if score < bestScore {
				bestScore = score
				bestEdge = ei
			}
		}
	}
	return bestEdge
}

func findClosestVert(ctx *engine.Context, obj *mesh.Object, mousePos rl.Vector2) int {
	m := obj.GetActiveMesh()
	cam := ctx.Camera.Camera
	camFwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	bestVert := -1
	bestDist := float32(10.0)
	for vi, vertex := range m.Vertices {
		p := obj.TransformPointWorld(vertex.Position, ctx.Objects)
		if rl.Vector3DotProduct(rl.Vector3Subtract(p, cam.Position), camFwd) <= 0.05 {
			continue
		}
		sp := rl.GetWorldToScreen(p, cam)
		d := rl.Vector2Distance(mousePos, sp)
		if d < bestDist {
			bestDist = d
			bestVert = vi
		}
	}
	return bestVert
}
