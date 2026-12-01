package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"macaron/pkg/engine"
)

func imRGBA(r, g, b, a float32) uint32 {
	return imgui.ColorConvertFloat4ToU32(imgui.NewVec4(r, g, b, a))
}

func (v *ViewerTool) DrawUI(ctx *engine.Context) {
	io := imgui.CurrentIO()
	displaySize := io.DisplaySize()

	if imgui.BeginMainMenuBar() {
		if imgui.BeginMenu("Scene") {
			if imgui.MenuItemBool("Reload Script (F5)") {
				v.reloadScript(ctx, false, false)
			}
			if imgui.MenuItemBool("Export OBJ (Ctrl+S)") {
				_ = v.OnSave(ctx)
			}
			imgui.Separator()
			imgui.MenuItemBoolPtr("Face/Edge/Vertex Index Probe (I)", "", &v.ShowIndexProbe)
			imgui.MenuItemBoolPtr("Vertex Normals (N)", "", &v.ShowNormals)
			imgui.EndMenu()
		}
		if imgui.BeginMenu("Window") {
			imgui.MenuItemBoolPtr("Scene Outliner", "", &v.ShowOutliner)
			imgui.MenuItemBoolPtr("Object Inspector", "", &v.ShowInspector)
			imgui.MenuItemBoolPtr("Language Quick Reference", "", &v.ShowCodeRef)
			imgui.Separator()
			if imgui.MenuItemBool("Toggle Zen Mode (Tab)") {
				v.toggleZenMode()
			}
			imgui.EndMenu()
		}
		imgui.EndMainMenuBar()
	}

	if v.ShowOutliner {
		imgui.SetNextWindowPosV(imgui.NewVec2(12, 34), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		h := displaySize.Y * 0.45
		if h < 180 {
			h = 180
		}
		imgui.SetNextWindowSizeV(imgui.NewVec2(290, h), imgui.CondFirstUseEver)
		if imgui.BeginV("Scene Outliner##viewOutliner", &v.ShowOutliner, imgui.WindowFlagsNoCollapse) {
			imgui.TextColored(imgui.NewVec4(0.45, 0.80, 1.0, 1.0), fmt.Sprintf("Scene: %s", v.SceneName))
			imgui.TextDisabled(fmt.Sprintf("%s  |  %.1f ms", filepath.Base(v.ScriptPath), v.LastBuildMs))
			if imgui.Button("Reload [F5]") {
				v.reloadScript(ctx, false, false)
			}
			imgui.SameLine()
			if imgui.Button("Export OBJ") {
				_ = v.OnSave(ctx)
			}
			imgui.Separator()

			for i := range ctx.Objects {
				o := &ctx.Objects[i]
				isSel := o.ID == ctx.SelID
				if isSel {
					imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.24, 0.45, 0.82, 1.0))
				} else {
					imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.18, 0.20, 0.25, 0.7))
				}
				label := fmt.Sprintf("%s (%dv/%df)##obj_%d", o.Name, len(o.Mesh.Vertices), len(o.Mesh.Faces), o.ID)
				if o.ParentID > 0 {
					label = "  └ " + label
				}
				if imgui.Button(label) {
					ctx.SelID = o.ID
				}
				imgui.PopStyleColor()
			}
			if len(ctx.Objects) == 0 {
				imgui.TextDisabled("No objects — declare an obj in scene.mac")
			}
		}
		imgui.End()
	}

	if v.ShowInspector {
		y := displaySize.Y*0.50 + 18
		if y > displaySize.Y-180 {
			y = displaySize.Y - 180
		}
		imgui.SetNextWindowPosV(imgui.NewVec2(12, y), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		h := displaySize.Y*0.42 - 30
		if h < 180 {
			h = 180
		}
		imgui.SetNextWindowSizeV(imgui.NewVec2(290, h), imgui.CondFirstUseEver)
		if imgui.BeginV("Inspector & Index Probe##viewInsp", &v.ShowInspector, imgui.WindowFlagsNoCollapse) {
			imgui.Checkbox("Index Probe [I]", &v.ShowIndexProbe)
			imgui.Checkbox("Show Normals [N]", &v.ShowNormals)
			imgui.Separator()

			if obj := ctx.ActiveObject(); obj != nil {
				imgui.TextColored(imgui.NewVec4(1.0, 0.85, 0.3, 1.0), obj.Name)
				imgui.Text(fmt.Sprintf("Verts: %d  Edges: %d  Faces: %d",
					len(obj.Mesh.Vertices), len(obj.Mesh.Edges), len(obj.Mesh.Faces)))
				imgui.Text(fmt.Sprintf("at: [%.2f, %.2f, %.2f]", obj.Position.X, obj.Position.Y, obj.Position.Z))
				imgui.Text(fmt.Sprintf("rot: [%.1f, %.1f, %.1f]", obj.Rotation.X, obj.Rotation.Y, obj.Rotation.Z))
				imgui.Text(fmt.Sprintf("scale: [%.2f, %.2f, %.2f]", obj.Scale.X, obj.Scale.Y, obj.Scale.Z))
				imgui.Text(fmt.Sprintf("material: rgba(%.2f, %.2f, %.2f, %.2f)",
					obj.Material.Color[0], obj.Material.Color[1], obj.Material.Color[2], obj.Material.Color[3]))
				if obj.Material.TexturePath != "" {
					imgui.Text("texture: " + obj.Material.TexturePath)
				}
				imgui.Separator()
				imgui.TextColored(imgui.NewVec4(0.35, 0.85, 1.0, 1.0), "Hovered topology IDs:")
				imgui.Text(fmt.Sprintf("  Face: %d", ctx.HoveredFace))
				imgui.Text(fmt.Sprintf("  Edge: %d", v.HoveredEdge))
				imgui.Text(fmt.Sprintf("  Vert: %d", v.HoveredVert))
				imgui.TextDisabled("Use these IDs in extrude(face: ...),\ninset(face: ...), loopcut(edge: ...)")
			} else {
				imgui.TextDisabled("Click an object in the viewport\nor outliner to inspect it.")
			}
			imgui.Separator()
			imgui.TextDisabled("The .mac script owns the scene.\nThe viewer is read-only.")
		}
		imgui.End()
	}

	if v.ShowCodeRef {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-370, 210), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(350, 430), imgui.CondFirstUseEver)
		if imgui.BeginV(".mac Quick Reference", &v.ShowCodeRef, imgui.WindowFlagsNoCollapse) {
			imgui.TextColored(imgui.NewVec4(0.4, 0.85, 1.0, 1.0), "Primitives:")
			imgui.TextWrapped("cube(s)  box(w,h,d)  sphere(r, rings, segs)\ncylinder(r, h, segs)  cone(r, h, segs)\ntorus(R, r, major_seg, minor_seg)\nplane(s)  quad(w,h)  circle(r, segs)\npoly(verts: [[x,y,z], ...], faces: [[i,j,k], ...])")
			imgui.Spacing()
			imgui.TextColored(imgui.NewVec4(1.0, 0.75, 0.3, 1.0), "Mesh operations (inside obj):")
			imgui.TextWrapped("extrude(face: 4, dist: 0.5)\ninset(face: 4, factor: 0.2)\nsubdivide(face: 0)  loopcut(edge: 0, cuts: 2)\nmirror(axis: X)  solidify(thickness: 0.1)\nsmooth(angle: 45)  flat()\nuv_box(scale: 1)  uv_pack(margin: 0.02)\ntranslate(x,y,z)  rotate_mesh(x,y,z)\nscale_mesh(x,y,z)\nweld(tolerance: 0.001)  triangulate()")
			imgui.Spacing()
			imgui.TextColored(imgui.NewVec4(0.5, 0.9, 0.5, 1.0), "Structure:")
			imgui.TextWrapped("scene, camera, mat, obj, child, group\nlet, fn, for, in, if, else, return\nColors: #RGB, #RRGGBB, #RRGGBBAA")
		}
		imgui.End()
	}

	imgui.SetNextWindowPosV(imgui.NewVec2(0, 0), imgui.CondAlways, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(displaySize, imgui.CondAlways)
	hudFlags := imgui.WindowFlagsNoDecoration |
		imgui.WindowFlagsNoBackground |
		imgui.WindowFlagsNoMove |
		imgui.WindowFlagsNoSavedSettings |
		imgui.WindowFlagsNoFocusOnAppearing |
		imgui.WindowFlagsNoNav |
		imgui.WindowFlagsNoInputs
	if imgui.BeginV("##GlobalViewportHUDOverlay", nil, hudFlags) {
		dl := imgui.WindowDrawList()

		pillTxt := fmt.Sprintf("LIVE WATCH #%d (%.1fms)", v.CompileCount, v.LastBuildMs)
		pillBorder := imRGBA(0.25, 0.88, 0.45, 1.0)
		if v.CompileError != "" {
			pillTxt = "LIVE PREVIEW: COMPILE ERROR"
			pillBorder = imRGBA(0.95, 0.25, 0.25, 1.0)
		}
		pw := float32(len(pillTxt)*7 + 24)
		px := displaySize.X - pw - 16
		py := float32(204)
		dl.AddRectFilledV(imgui.NewVec2(px, py), imgui.NewVec2(px+pw, py+22), imRGBA(0.08, 0.10, 0.14, 0.88), 4, 0)
		dl.AddRectV(imgui.NewVec2(px, py), imgui.NewVec2(px+pw, py+22), pillBorder, 4, 1.5, 0)
		dl.AddTextVec2(imgui.NewVec2(px+12, py+4), imRGBA(1, 1, 1, 1), pillTxt)

		if v.ShowIndexProbe && (ctx.HoveredFace >= 0 || v.HoveredEdge >= 0 || v.HoveredVert >= 0) && !io.WantCaptureMouse() {
			mp := io.MousePos()
			tag := fmt.Sprintf("F:%d  E:%d  V:%d", ctx.HoveredFace, v.HoveredEdge, v.HoveredVert)
			tw := float32(len(tag)*7 + 16)
			p1 := imgui.NewVec2(mp.X+16, mp.Y+14)
			p2 := imgui.NewVec2(p1.X+tw, p1.Y+22)
			dl.AddRectFilledV(p1, p2, imRGBA(0.08, 0.10, 0.14, 0.92), 4, 0)
			dl.AddRectV(p1, p2, imRGBA(0.25, 0.85, 1.0, 0.95), 4, 1.2, 0)
			dl.AddTextVec2(imgui.NewVec2(p1.X+8, p1.Y+4), imRGBA(1, 1, 1, 1), tag)
		}

		if v.CompileError != "" {
			lines := strings.Split(v.CompileError, "\n")
			if len(lines) > 3 {
				lines = lines[:3]
			}
			cardW := float32(760)
			if cardW > displaySize.X-40 {
				cardW = displaySize.X - 40
			}
			cardH := float32(42 + len(lines)*18)
			cx := (displaySize.X - cardW) * 0.5
			cy := displaySize.Y - cardH - 36
			dl.AddRectFilledV(imgui.NewVec2(cx, cy), imgui.NewVec2(cx+cardW, cy+cardH), imRGBA(0.22, 0.06, 0.08, 0.95), 6, 0)
			dl.AddRectV(imgui.NewVec2(cx, cy), imgui.NewVec2(cx+cardW, cy+cardH), imRGBA(1.0, 0.3, 0.3, 1.0), 6, 2.0, 0)
			dl.AddTextVec2(imgui.NewVec2(cx+14, cy+10), imRGBA(1.0, 0.45, 0.45, 1.0), "COMPILE ERROR — fix scene.mac; the last good scene stays visible")
			for i, line := range lines {
				dl.AddTextVec2(imgui.NewVec2(cx+14, cy+32+float32(i*18)), imRGBA(1, 1, 1, 1), line)
			}
		} else if v.BannerTimer > 0 {
			banY := displaySize.Y - 56
			banW := float32(len(v.BannerMsg)*7 + 28)
			if banW < 220 {
				banW = 220
			}
			if banW > displaySize.X-32 {
				banW = displaySize.X - 32
			}
			bx := float32(16)
			dl.AddRectFilledV(imgui.NewVec2(bx, banY), imgui.NewVec2(bx+banW, banY+26), imRGBA(0.10, 0.14, 0.20, 0.92), 4, 0)
			dl.AddRectV(imgui.NewVec2(bx, banY), imgui.NewVec2(bx+banW, banY+26), imRGBA(0.35, 0.78, 1.0, 0.9), 4, 1.0, 0)
			dl.AddTextVec2(imgui.NewVec2(bx+12, banY+5), imRGBA(1, 1, 1, 1), v.BannerMsg)
		}
	}
	imgui.End()
}
