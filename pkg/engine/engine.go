package engine

import (
	"fmt"
	"os"
	"path/filepath"

	"macaron/pkg/camera"
	"macaron/pkg/io"
	"macaron/pkg/mesh"
	"macaron/pkg/project"
	"macaron/pkg/render"

	"github.com/AllenDang/cimgui-go/backend"
	"github.com/AllenDang/cimgui-go/backend/raylibbackend"
	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var showAboutDialog bool = false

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

	vp := camera.New()
	refMgr := render.NewReferenceManager()

	frontPath := filepath.Join(proj.Root, "references", "front.png")
	if _, err := os.Stat(frontPath); err == nil {
		refMgr.LoadImage(frontPath, render.PlaneFront)
	}
	sidePath := filepath.Join(proj.Root, "references", "side.png")
	if _, err := os.Stat(sidePath); err == nil {
		refMgr.LoadImage(sidePath, render.PlaneRight)
	}
	topPath := filepath.Join(proj.Root, "references", "top.png")
	if _, err := os.Stat(topPath); err == nil {
		refMgr.LoadImage(topPath, render.PlaneTop)
	}

	ctx := &Context{
		Project:     proj,
		Camera:      &vp,
		References:  refMgr,
		HoveredFace: -1,
		HoveredVert: -1,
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
			if len(ctx.Objects) > 0 {
				ctx.SelID = ctx.Objects[0].ID
			}
		}
	}
	if len(ctx.Objects) == 0 {
		ctx.AddObject("Cube", mesh.Cube(2))
	}

	ctx.History.Save(ctx.Objects, ctx.SelID)
	_ = tool.Init(ctx)

	be.SetBeforeImGuiRenderHook(func() {
		dt := rl.GetFrameTime()
		if ctx.StatusTimer > 0 {
			ctx.StatusTimer -= dt
		}
		allow := !imgui.CurrentIO().WantCaptureMouse() && !imgui.CurrentIO().WantCaptureKeyboard()
		vp.HandleInput(allow)

		if allow {
			ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
			shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
			if ctrl && rl.IsKeyPressed(rl.KeyZ) {
				if shift {
					if state, ok := ctx.History.Redo(); ok {
						ctx.Objects = state.Objects
						ctx.SelID = state.SelID
						ctx.SetStatus("Redo")
					}
				} else {
					if state, ok := ctx.History.Undo(); ok {
						ctx.Objects = state.Objects
						ctx.SelID = state.SelID
						ctx.SetStatus("Undo")
					}
				}
			} else if ctrl && rl.IsKeyPressed(rl.KeyY) {
				if state, ok := ctx.History.Redo(); ok {
					ctx.Objects = state.Objects
					ctx.SelID = state.SelID
					ctx.SetStatus("Redo")
				}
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

		// Raycast BEFORE tool.Update so hover state is fresh for tools like Knife
		ctx.RayHit = false
		ctx.HoveredFace = -1
		if obj := ctx.ActiveObject(); obj != nil && allow {
			ray := rl.GetMouseRay(rl.GetMousePosition(), vp.Camera)
			if hit, dist, fi := obj.Raycast(ray); hit {
				ctx.RayHit = true
				ctx.HitPos = rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, dist))
				m := obj.GetActiveMesh()
				if fi >= 0 && fi < len(m.Faces) {
					ctx.HitNormal = m.Faces[fi].Normal
				}
				ctx.HoveredFace = fi
			}
		}

		tool.Update(ctx, dt)

		rl.BeginMode3D(vp.Camera)
		render.DrawStudioGrid(32, 1.0, ctx.ShowAxisUnits)
		ctx.References.Draw3D()

		viewDir := rl.Vector3Subtract(vp.Camera.Position, vp.Camera.Target)

		if ctx.RenderMode != RenderModeCustom {
			for i := range ctx.Objects {
				o := &ctx.Objects[i]
				if !o.Visible {
					continue
				}
				o.EvaluateModifiers()
				m := o.GetActiveMesh()
				sel := o.ID == ctx.SelID

				if ctx.RenderMode == RenderModeDefault || ctx.RenderMode == RenderModeObject || ctx.RenderMode == RenderModeXRay {
					for fi, f := range m.Faces {
						if len(f.Indices) < 3 {
							continue
						}
						isHov := (ctx.RenderMode == RenderModeDefault) && sel && fi == ctx.HoveredFace
						// Only tint entire object yellow in Object mode
						objSel := sel && ctx.RenderMode == RenderModeObject
						col := render.StudioLighting(o.Material.Color, f.Normal, viewDir, isHov, objSel)
						if ctx.RenderMode == RenderModeXRay {
							col.A = 100
						}
						p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, ctx.Objects)
						for j := 1; j < len(f.Indices)-1; j++ {
							p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, ctx.Objects)
							p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, ctx.Objects)
							rl.DrawTriangle3D(p0, p1, p2, col)
							rl.DrawTriangle3D(p0, p2, p1, col) // backface
						}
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
		rl.EndMode3D()
	})

	be.Run(func() {
		imgui.ClearSizeCallbackPool()

		if snapView := render.DrawNavigationGizmo(&vp); snapView != "" {
			vp.Snap(snapView)
		}

		if imgui.BeginMainMenuBar() {
			if imgui.BeginMenu("View") {
				for _, v := range []string{"Front", "Back", "Right", "Left", "Top", "Bottom", "Iso"} {
					vv := v
					if imgui.MenuItemBool(vv) {
						vp.Snap(vv)
					}
				}
				if imgui.MenuItemBool("Toggle Ortho (Numpad 5)") {
					vp.ToggleOrtho()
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

		if showAboutDialog {
			imgui.SetNextWindowPosV(imgui.NewVec2(340, 140), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
			imgui.SetNextWindowSizeV(imgui.NewVec2(680, 490), imgui.CondFirstUseEver)
			if imgui.BeginV("About — "+tool.Name(), &showAboutDialog, imgui.WindowFlagsNoCollapse) {
				imgui.Text(tool.Name())
				imgui.TextDisabled(tool.Description())
				imgui.Separator()

				imgui.TextWrapped("Zen startup mode: Viewport panels are collapsed. Summon Outliner, Modifiers, Reference Manager, and Inspector anytime from the 'Window' top menu.")
				imgui.Spacing()

				imgui.Text("Specialized Keybindings & Modal Controls:")
				imgui.Separator()
				for _, sc := range tool.Shortcuts() {
					imgui.BulletText(fmt.Sprintf("%-18s : %s", sc.Key, sc.Description))
				}

				imgui.Spacing()
				imgui.Text("Standard Viewport Controls & Blueprint Navigation:")
				imgui.Separator()
				imgui.BulletText("Top-Right Gizmo : Hover & click colored axes to snap orthographic views")
				imgui.BulletText("MMB / Shift+MMB : Orbit / Pan Camera")
				imgui.BulletText("Alt + Z         : Toggle X-Ray Translucency for tracing reference sheets")
				imgui.BulletText("Ctrl + Z / Y    : Universal Undo / Redo")
				imgui.BulletText("Numpad 1 / 3 / 7: Front / Right / Top View (Auto-snaps Ortho)")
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
