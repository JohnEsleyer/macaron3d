package engine

import (
	"fmt"
	"os"
	"path/filepath"

	"macaron/pkg/camera"
	"macaron/pkg/io"
	"macaron/pkg/project"
	"macaron/pkg/render"

	"github.com/AllenDang/cimgui-go/backend"
	"github.com/AllenDang/cimgui-go/backend/raylibbackend"
	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var showAboutDialog bool = false

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func Launch(targetDir string, tool Tool) {
	if st, err := os.Stat(targetDir); err == nil && !st.IsDir() {
		targetDir = filepath.Dir(targetDir)
	}
	proj, err := project.Load(targetDir)
	if err != nil {
		proj = &project.Project{
			Root:     targetDir,
			Manifest: project.DefaultManifest(filepath.Base(targetDir)),
			MeshPath: filepath.Join(targetDir, "mesh.obj"),
		}
	}

	be := raylibbackend.NewRaylibBackend()
	backend.CreateBackend[raylibbackend.RaylibBackendFlags](be)

	be.SetConfigFlags(
		raylibbackend.RaylibBackendFlagsMSAA4X,
		raylibbackend.RaylibBackendFlagsVsyncHint,
		raylibbackend.RaylibBackendFlagsResizable,
		raylibbackend.RaylibBackendFlagsHighDPI,
	)
	be.SetBgColor(imgui.NewVec4(0.13, 0.14, 0.17, 1.0))
	be.CreateWindow(tool.Name()+" — Macaron", 1360, 840)

	rl.SetExitKey(0)
	vp := camera.New()

	ctx := &Context{
		Project:        proj,
		Camera:         &vp,
		SelID:          -1, // No object selected by default.
		HoveredFace:    -1,
		HoveredVert:    -1,
		ShowAxisUnits:  true,
		AllowFaceHover: false,
		Lighting:       render.DefaultWorldLighting(),
		Textures:       NewTextureManager(),
	}

	if _, err := os.Stat(proj.MeshPath); err == nil {
		if objs, err := io.ImportOBJ(proj.MeshPath); err == nil {
			for _, o := range objs {
				ctx.NextID++
				o.ID = ctx.NextID
				o.Selectable = true
				o.IsDirty = true
				ctx.Objects = append(ctx.Objects, o)
			}
			// Empty selection is valid: do not force-select object 0.
			ctx.SelID = -1
		}
	}
	if len(ctx.Objects) == 0 {
		ctx.SelID = -1
	}
	// Resolve manifest material assignments (textures painted in any
	// tool) onto the loaded objects via the shared texture cache.
	ctx.ApplyProjectMaterials()

	ctx.History.Save(ctx.Objects, ctx.SelID)
	_ = tool.Init(ctx)

	be.SetBeforeImGuiRenderHook(func() {
		dt := rl.GetFrameTime()
		if ctx.HasBackground {
			c := ctx.BackgroundColor
			rl.ClearBackground(rl.NewColor(
				uint8(clamp01(c[0])*255),
				uint8(clamp01(c[1])*255),
				uint8(clamp01(c[2])*255),
				255,
			))
		}
		if ctx.StatusTimer > 0 {
			ctx.StatusTimer -= dt
		}
		// Age modal-finishing cooldown and clear per-frame flags.
		ctx.BeginFrame()

		allow := !imgui.CurrentIO().WantCaptureMouse() && !imgui.CurrentIO().WantCaptureKeyboard()
		vp.HandleInput(allow)

		// Central system-shortcut interception: consume Undo/Redo chords
		// BEFORE tools see them so bare-key actions (Z wireframe toggle)
		// can never fire on the same frame.
		if allow {
			ctrl := ctx.CtrlDown()
			shift := ctx.ShiftDown()
			if ctrl && rl.IsKeyPressed(rl.KeyZ) {
				ctx.ConsumeShortcut()
				if shift {
					ctx.Redo()
				} else {
					ctx.Undo()
				}
			} else if ctrl && rl.IsKeyPressed(rl.KeyY) {
				ctx.ConsumeShortcut()
				ctx.Redo()
			} else if ctrl && !shift && rl.IsKeyPressed(rl.KeyS) {
				ctx.ConsumeShortcut()
				_ = tool.OnSave(ctx)
			}

			if rl.IsKeyPressed(rl.KeyKp1) {
				if ctrl {
					vp.Snap("Back")
				} else {
					vp.Snap("Front")
				}
			} else if rl.IsKeyPressed(rl.KeyKp3) {
				if ctrl {
					vp.Snap("Left")
				} else {
					vp.Snap("Right")
				}
			} else if rl.IsKeyPressed(rl.KeyKp7) {
				if ctrl {
					vp.Snap("Bottom")
				} else {
					vp.Snap("Top")
				}
			} else if rl.IsKeyPressed(rl.KeyKp5) {
				vp.ToggleOrtho()
			}
		}

		ctx.RayHit = false
		ctx.HoveredFace = -1
		if obj := ctx.ActiveObject(); obj != nil && allow {
			ray := rl.GetMouseRay(rl.GetMousePosition(), vp.Camera)
			if hit, dist, fi := obj.RaycastWorld(ray, ctx.Objects); hit {
				ctx.RayHit = true
				ctx.HitPos = rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, dist))
				m := obj.GetActiveMesh()
				if fi >= 0 && fi < len(m.Faces) {
					ctx.HitNormal = m.Faces[fi].Normal
				}
				ctx.HoveredFace = fi
			}
		}

		// Drive exclusive engine-level Operation if one owns the frame.
		// Tools that use TryAcquireOp manage their own update path via
		// ctx.IsIdle(), so only CurrentOp holders run here.
		if ctx.CurrentOp != nil && ctx.OpState == StateModalActive {
			done, applied := ctx.CurrentOp.Update(ctx, dt)
			if done {
				if applied {
					ctx.ApplyActiveOp()
				} else {
					ctx.CancelActiveOp()
				}
			}
		} else {
			tool.Update(ctx, dt)
		}

		rl.BeginMode3D(vp.Camera)
		render.DrawStudioGrid(32, 1.0, ctx.ShowAxisUnits)

		viewDir := rl.Vector3Subtract(vp.Camera.Position, vp.Camera.Target)

		if !ctx.HideMeshes && ctx.RenderMode != RenderModeCustom {
			for i := range ctx.Objects {
				o := &ctx.Objects[i]
				if !o.Visible {
					continue
				}
				o.EvaluateModifiers()
				m := o.GetActiveMesh()
				sel := o.ID == ctx.SelID

				// Unified shaded pass: solid, textured, and image-plane objects
				// all render as UV-mapped geometry (see render.DrawObjectMesh),
				// so textures follow every transform, modifier, and edit op.
				// The old DrawTexturePro bypass is gone: it ignored G/R/S on
				// the mesh and rendered images upside-down.
				if ctx.RenderMode == RenderModeDefault || ctx.RenderMode == RenderModeObject || ctx.RenderMode == RenderModeXRay {
					isHov := ctx.AllowFaceHover && (ctx.RenderMode == RenderModeDefault) && sel
					opts := render.MeshDrawOptions{
						AllowHover: isHov,
						Selected:   sel && ctx.RenderMode == RenderModeObject,
						Lighting:   &ctx.Lighting,
					}
					if isHov {
						opts.HoveredFace = ctx.HoveredFace
					} else {
						opts.HoveredFace = -1
					}
					if ctx.RenderMode == RenderModeXRay {
						opts.AlphaOverride = 100
					}
					render.DrawObjectMesh(o, m, viewDir, ctx.Objects, opts)
					// Bounding-box selection indicator for textured objects,
					// where per-edge highlights would fight the texture.
					if sel && o.Material.HasTexture {
						render.DrawSelectionBox(o, m, ctx.Objects, rl.NewColor(255, 215, 0, 240))
					}
				}

				if ctx.RenderMode == RenderModeWireframe || ctx.RenderMode == RenderModeXRay {
					edgeCol := rl.NewColor(130, 145, 165, 200)
					if sel {
						edgeCol = rl.NewColor(255, 175, 40, 255)
					}
					for _, e := range m.Edges {
						if e.V1 < len(m.Vertices) && e.V2 < len(m.Vertices) {
							p1 := o.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
							rl.DrawLine3D(p1, p2, edgeCol)
						}
					}
				} else if ctx.RenderMode == RenderModeDefault {
					if sel {
						for _, e := range m.Edges {
							if e.V1 < len(m.Vertices) && e.V2 < len(m.Vertices) {
								p1 := o.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
								p2 := o.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
								rl.DrawLine3D(p1, p2, rl.NewColor(255, 175, 40, 240))
							}
						}
					} else {
						for _, e := range m.Edges {
							if e.V1 < len(m.Vertices) && e.V2 < len(m.Vertices) {
								p1 := o.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
								p2 := o.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
								rl.DrawLine3D(p1, p2, rl.NewColor(30, 32, 38, 80))
							}
						}
					}
				}
			}
		}

		tool.Draw3D(ctx)
		if ctx.CurrentOp != nil {
			ctx.CurrentOp.Draw3D(ctx)
		}
		rl.EndMode3D()

		if ctx.ShowAxisUnits {
			render.DrawAxisNumbers(vp.Camera, 32, 1.0)
		}
	})

	be.Run(func() {
		imgui.ClearSizeCallbackPool()

		if snapView := render.DrawNavigationGizmo(&vp); snapView != "" {
			vp.Snap(snapView)
		}

		if imgui.BeginMainMenuBar() {
			if imgui.BeginMenu("File") {
				if imgui.MenuItemBool("Save Project (Ctrl+S)") {
					_ = tool.OnSave(ctx)
				}
				imgui.EndMenu()
			}
			if imgui.BeginMenu("View") {
				if imgui.MenuItemBoolPtr("Orthographic (Numpad 5)", "", &vp.IsOrtho) {
					vp.Update()
				}
				if imgui.MenuItemBoolPtr("Auto-Ortho on Snap", "", &vp.AutoOrthoOnSnap) {
					// Persisted for the session; snaps honor it immediately.
				}
				imgui.Separator()
				for _, v := range []string{"Front", "Back", "Right", "Left", "Top", "Bottom", "Iso"} {
					vv := v
					if imgui.MenuItemBool(vv) {
						vp.Snap(vv)
					}
				}
				imgui.EndMenu()
			}
			if imgui.BeginMenu("Help") {
				if imgui.MenuItemBool("About " + tool.Name()) {
					showAboutDialog = true
				}
				imgui.EndMenu()
			}
			imgui.EndMainMenuBar()
		}

		// Top-right projection badge (below the nav gizmo, above the
		// tool mode pill): ORTHOGRAPHIC (gold) / PERSPECTIVE (blue).
		{
			io := imgui.CurrentIO()
			displaySize := io.DisplaySize()
			hudFlags := imgui.WindowFlagsNoDecoration |
				imgui.WindowFlagsNoBackground |
				imgui.WindowFlagsNoMove |
				imgui.WindowFlagsNoSavedSettings |
				imgui.WindowFlagsNoFocusOnAppearing |
				imgui.WindowFlagsNoNav |
				imgui.WindowFlagsNoInputs
			imgui.SetNextWindowPosV(imgui.NewVec2(0, 0), imgui.CondAlways, imgui.NewVec2(0, 0))
			imgui.SetNextWindowSizeV(displaySize, imgui.CondAlways)
			if imgui.BeginV("##EngineProjectionHUD", nil, hudFlags) {
				drawList := imgui.WindowDrawList()
				var projText string
				var badgeBorder uint32
				if vp.IsOrtho {
					projText = "ORTHOGRAPHIC [Numpad 5]"
					badgeBorder = imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1.0, 0.75, 0.20, 0.95))
				} else {
					projText = "PERSPECTIVE [Numpad 5]"
					badgeBorder = imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.35, 0.70, 1.0, 0.95))
				}
				badgeW := float32(len(projText)*7 + 24)
				badgeX := displaySize.X - badgeW - 16.0
				badgeY := float32(176.0)
				p1 := imgui.NewVec2(badgeX, badgeY)
				p2 := imgui.NewVec2(badgeX+badgeW, badgeY+22.0)
				bgCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.08, 0.10, 0.14, 0.88))
				txtCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1.0, 1.0, 1.0, 1.0))
				drawList.AddRectFilledV(p1, p2, bgCol, 4, 0)
				drawList.AddRectV(p1, p2, badgeBorder, 4, 1.5, 0)
				drawList.AddTextVec2(imgui.NewVec2(badgeX+12, badgeY+4), txtCol, projText)
			}
			imgui.End()
		}

		if showAboutDialog {
			imgui.SetNextWindowPosV(imgui.NewVec2(340, 140), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
			imgui.SetNextWindowSizeV(imgui.NewVec2(680, 490), imgui.CondFirstUseEver)
			if imgui.BeginV("About — "+tool.Name(), &showAboutDialog, imgui.WindowFlagsNoCollapse) {
				imgui.Text(tool.Name())
				imgui.TextDisabled(tool.Description())
				imgui.Separator()

				imgui.TextWrapped("Zen startup mode: Viewport panels are collapsible. Summon Outliner, Modifiers, Tool Settings, and Inspector anytime from the 'Window' top menu.")
				imgui.Spacing()

				imgui.Text("Specialized Keybindings & Modal Controls:")
				imgui.Separator()
				for _, sc := range tool.Shortcuts() {
					imgui.BulletText(fmt.Sprintf("%-18s : %s", sc.Key, sc.Description))
				}

				imgui.Spacing()
				imgui.Text("Standard Viewport Controls & Navigation:")
				imgui.Separator()
				imgui.BulletText("Top-Right Gizmo : Hover & click colored axes to snap orthographic views")
				imgui.BulletText("MMB / Shift+MMB : Orbit / Pan Camera")
				imgui.BulletText("Alt + Z         : Toggle X-Ray Translucency")
				imgui.BulletText("Ctrl + Z / Y    : Universal Undo / Redo")
				imgui.BulletText("Numpad 1 / 3 / 7: Front / Right / Top View (Auto-Ortho optional)")
			}
			imgui.End()
		}

		tool.DrawUI(ctx)

		io2 := imgui.CurrentIO()
		msg := tool.Name() + " — " + tool.Description()
		if ctx.StatusTimer > 0 {
			msg = ctx.StatusMsg + " | " + msg
		}
		imgui.SetNextWindowPosV(imgui.NewVec2(0, io2.DisplaySize().Y-20), imgui.CondAlways, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(io2.DisplaySize().X, 20), imgui.CondAlways)
		if imgui.BeginV("##status", nil, imgui.WindowFlagsNoTitleBar|imgui.WindowFlagsNoResize|imgui.WindowFlagsNoMove) {
			imgui.Text(msg)
		}
		imgui.End()
	})
}
