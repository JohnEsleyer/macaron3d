package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

func objectDepth(o *mesh.Object, objects []mesh.Object) int {
	depth := 0
	pid := o.ParentID
	for pid > 0 && depth < 32 {
		found := false
		for i := range objects {
			if objects[i].ID == pid {
				depth++
				pid = objects[i].ParentID
				found = true
				break
			}
		}
		if !found {
			break
		}
	}
	return depth
}

func imRGBA(r, g, b, a float32) uint32 {
	return imgui.ColorConvertFloat4ToU32(imgui.NewVec4(r, g, b, a))
}

func drawColorSwatchRow(label string, rgb [3]float32) {
	pos := imgui.CursorScreenPos()
	dl := imgui.WindowDrawList()
	p2 := imgui.NewVec2(pos.X+42, pos.Y+14)
	dl.AddRectFilledV(pos, p2, imRGBA(rgb[0], rgb[1], rgb[2], 1.0), 3, 0)
	dl.AddRectV(pos, p2, imRGBA(0.8, 0.85, 0.92, 0.65), 3, 1.0, 0)
	imgui.Dummy(imgui.NewVec2(48, 16))
	imgui.SameLine()
	imgui.TextDisabled(fmt.Sprintf("%s (%.2f, %.2f, %.2f)", label, rgb[0], rgb[1], rgb[2]))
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
			if imgui.MenuItemBool("Export GLB") {
				_ = v.OnExportGLB(ctx)
			}
			imgui.Separator()
			wireOn := v.ShadingIdx == 1
			if imgui.MenuItemBoolPtr("Wireframe (W)", "", &wireOn) {
				if wireOn {
					v.setShadingMode(ctx, 1)
				} else {
					v.setShadingMode(ctx, 0)
				}
			}
			imgui.MenuItemBoolPtr("Face/Edge/Vertex Index Probe (I)", "", &v.ShowIndexProbe)
			imgui.MenuItemBoolPtr("Vertex Normals (N)", "", &v.ShowNormals)
			if imgui.MenuItemBoolPtr("Skeleton / Bones (B)", "", &v.ShowBones) {
				if !v.ShowBones && v.BonesOnly {
					v.BonesOnly = false
					ctx.HideMeshes = false
				}
			}
			if imgui.MenuItemBoolPtr("Bones Only (O)", "", &v.BonesOnly) {
				v.setBonesOnly(ctx, v.BonesOnly)
			}
			imgui.EndMenu()
		}
		if imgui.BeginMenu("Window") {
			imgui.MenuItemBoolPtr("Scene Outliner", "", &v.ShowOutliner)
			imgui.MenuItemBoolPtr("Object Inspector", "", &v.ShowInspector)
			imgui.MenuItemBoolPtr("World Lighting (L)", "", &v.ShowLighting)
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
			imgui.SameLine()
			if imgui.Button("Export GLB") {
				_ = v.OnExportGLB(ctx)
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
				if depth := objectDepth(o, ctx.Objects); depth > 0 {
					label = strings.Repeat("  ", depth) + "└ " + label
				}
				if imgui.Button(label) {
					ctx.SelID = o.ID
				}
				imgui.PopStyleColor()
			}
			if len(ctx.Objects) == 0 {
				imgui.TextDisabled("No objects — declare an obj in scene.mac")
			}

			if len(ctx.Rigs) > 0 {
				imgui.Separator()
				if imgui.CollapsingHeaderTreeNodeFlags("Rigs") {
					for ri := range ctx.Rigs {
						rig := &ctx.Rigs[ri]
						label := fmt.Sprintf("%s (%d bones)##rig_%d", rig.Name, len(rig.Bones), ri)
						if imgui.SelectableBool(label) {
							v.SelectedRig = ri
							v.SelectedBone = -1
						}
						if v.SelectedRig == ri {
							for bi := range rig.Bones {
								boneLabel := fmt.Sprintf("  %s##bone_%d_%d", rig.Bones[bi].Name, ri, bi)
								if imgui.SelectableBool(boneLabel) {
									v.SelectedBone = bi
								}
							}
						}
					}
				}
			}

			if len(ctx.Anims) > 0 {
				imgui.Separator()
				if imgui.CollapsingHeaderTreeNodeFlags("Animations") {
					if imgui.SelectableBool("Bind Pose") {
						v.ActiveAnimIdx = -1
						v.AnimTime = 0
						v.Playing = false
					}
					for ai := range ctx.Anims {
						clip := &ctx.Anims[ai]
						label := fmt.Sprintf("%s (%.1fs)##anim_%d", clip.Name, clip.Duration, ai)
						if imgui.SelectableBool(label) {
							v.ActiveAnimIdx = ai
							v.AnimTime = 0
							v.Playing = true
						}
					}
				}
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
			wireOn := v.ShadingIdx == 1
			if imgui.Checkbox("Wireframe [W]", &wireOn) {
				if wireOn {
					v.setShadingMode(ctx, 1)
				} else {
					v.setShadingMode(ctx, 0)
				}
			}
			imgui.SameLine()
			if imgui.Button("X-Ray") {
				if v.ShadingIdx == 2 {
					v.setShadingMode(ctx, 0)
				} else {
					v.setShadingMode(ctx, 2)
				}
			}
			imgui.Checkbox("Index Probe [I]", &v.ShowIndexProbe)
			imgui.Checkbox("Show Normals [N]", &v.ShowNormals)
			if imgui.Checkbox("Show Bones [B]", &v.ShowBones) {
				if !v.ShowBones && v.BonesOnly {
					v.BonesOnly = false
					ctx.HideMeshes = false
				}
			}
			imgui.SameLine()
			if imgui.Checkbox("Bones Only [O]", &v.BonesOnly) {
				v.setBonesOnly(ctx, v.BonesOnly)
			}
			if imgui.Button("World Lighting [L]") {
				v.ShowLighting = !v.ShowLighting
			}
			if len(ctx.Rigs) == 0 {
				imgui.TextDisabled("No rigs in scene — add a rig block to enable skeleton overlay")
			}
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
				if obj.RigName != "" {
					weighted := 0
					for _, vx := range obj.Mesh.Vertices {
						if vx.HasWeights {
							weighted++
						}
					}
					imgui.TextColored(imgui.NewVec4(0.55, 0.9, 1.0, 1.0), "Rig: "+obj.RigName)
					imgui.Text(fmt.Sprintf("Weighted verts: %d / %d", weighted, len(obj.Mesh.Vertices)))
					if obj.AttachedBone != "" {
						imgui.Text("Attached bone: " + obj.AttachedBone)
					}
				}
				if v.SelectedRig >= 0 && v.SelectedRig < len(ctx.Rigs) {
					rig := &ctx.Rigs[v.SelectedRig]
					if v.SelectedBone >= 0 && v.SelectedBone < len(rig.Bones) {
						b := rig.Bones[v.SelectedBone]
						parent := "(root)"
						if b.Parent >= 0 && b.Parent < len(rig.Bones) {
							parent = rig.Bones[b.Parent].Name
						}
						imgui.Separator()
						imgui.TextColored(imgui.NewVec4(1.0, 0.82, 0.28, 1.0), "Bone: "+b.Name)
						imgui.Text("Parent: " + parent)
						imgui.Text(fmt.Sprintf("Length: %.3f", b.Length))
						imgui.Text(fmt.Sprintf("Head: [%.3f, %.3f, %.3f]", b.Head.X, b.Head.Y, b.Head.Z))
						imgui.Text(fmt.Sprintf("Tail: [%.3f, %.3f, %.3f]", b.Tail.X, b.Tail.Y, b.Tail.Z))
					}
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

	if v.ShowLighting {
		imgui.SetNextWindowPosV(imgui.NewVec2(displaySize.X-340, 238), imgui.CondFirstUseEver, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(324, 460), imgui.CondFirstUseEver)
		if imgui.BeginV("World Lighting##viewLighting", &v.ShowLighting, imgui.WindowFlagsNoCollapse) {
			imgui.Checkbox("Enable Lighting (uncheck for Flat)", &ctx.Lighting.Enabled)
			imgui.TextDisabled("Presets:")
			for i, pName := range []string{"Studio", "Daylight", "Warm", "Cool", "Dramatic", "Flat"} {
				if i%3 != 0 {
					imgui.SameLine()
				}
				active := v.LightPreset == pName
				if active {
					imgui.PushStyleColorVec4(imgui.ColButton, imgui.NewVec4(0.24, 0.45, 0.82, 1.0))
				}
				if imgui.Button(pName) {
					v.applyLightingPreset(ctx, pName)
				}
				if active {
					imgui.PopStyleColor()
				}
			}
			imgui.Separator()

			imgui.SliderFloat("Exposure", &ctx.Lighting.Exposure, 0.5, 2.5)

			imgui.Separator()
			imgui.TextColored(imgui.NewVec4(0.65, 0.85, 1.0, 1.0), "Ambient Light")
			imgui.SliderFloat("Strength##amb", &ctx.Lighting.Ambient, 0.0, 1.2)
			imgui.SliderFloat("R##ambR", &ctx.Lighting.AmbientColor[0], 0.0, 1.0)
			imgui.SliderFloat("G##ambG", &ctx.Lighting.AmbientColor[1], 0.0, 1.0)
			imgui.SliderFloat("B##ambB", &ctx.Lighting.AmbientColor[2], 0.0, 1.0)
			drawColorSwatchRow("Ambient Tint", ctx.Lighting.AmbientColor)

			imgui.Separator()
			imgui.TextColored(imgui.NewVec4(1.0, 0.86, 0.45, 1.0), "Key Light")
			imgui.SliderFloat("Intensity##key", &ctx.Lighting.KeyIntensity, 0.0, 2.0)
			if imgui.SliderFloat("Azimuth##keyAz", &v.KeyAzimuth, -180.0, 180.0) {
				v.syncLightingDirs(ctx)
			}
			if imgui.SliderFloat("Elevation##keyEl", &v.KeyElevation, -85.0, 85.0) {
				v.syncLightingDirs(ctx)
			}
			imgui.SliderFloat("R##keyR", &ctx.Lighting.KeyColor[0], 0.0, 1.0)
			imgui.SliderFloat("G##keyG", &ctx.Lighting.KeyColor[1], 0.0, 1.0)
			imgui.SliderFloat("B##keyB", &ctx.Lighting.KeyColor[2], 0.0, 1.0)
			drawColorSwatchRow("Key Tint", ctx.Lighting.KeyColor)

			imgui.Separator()
			imgui.TextColored(imgui.NewVec4(0.60, 0.78, 1.0, 1.0), "Fill Light")
			imgui.SliderFloat("Intensity##fill", &ctx.Lighting.FillIntensity, 0.0, 1.5)
			if imgui.SliderFloat("Azimuth##fillAz", &v.FillAzimuth, -180.0, 180.0) {
				v.syncLightingDirs(ctx)
			}
			if imgui.SliderFloat("Elevation##fillEl", &v.FillElev, -85.0, 85.0) {
				v.syncLightingDirs(ctx)
			}
			imgui.SliderFloat("R##fillR", &ctx.Lighting.FillColor[0], 0.0, 1.0)
			imgui.SliderFloat("G##fillG", &ctx.Lighting.FillColor[1], 0.0, 1.0)
			imgui.SliderFloat("B##fillB", &ctx.Lighting.FillColor[2], 0.0, 1.0)
			drawColorSwatchRow("Fill Tint", ctx.Lighting.FillColor)

			imgui.Separator()
			imgui.SliderFloat("Rim / Fresnel", &ctx.Lighting.Fresnel, 0.0, 1.0)
			if imgui.Button("Reset Studio Defaults") {
				v.applyLightingPreset(ctx, "Studio")
			}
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
			imgui.TextColored(imgui.NewVec4(1.0, 0.55, 0.85, 1.0), "Rigging & Animation:")
			imgui.TextWrapped("rig \"Name\" { bone \"Root\" { head:[0,0,0] tail:[0,1,0] } mirror_bones(from:\"_L\", to:\"_R\", axis:X) }\nobj { rig: Name  skin(mode:\"smooth\", falloff:2.5)  attach(bone:\"Head\")  weight(bone:\"Arm\", center:[...], radius:0.4) }\nanim \"Clip\" { rig: Name  fps: 30  duration: 1.0  loop: true  key 0.5 { pose \"Bone\" { rot:[x,y,z] } ik \"Shin_L\" { target:[...], pole:[...], chain:2 } } }")
			imgui.Spacing()
			imgui.TextColored(imgui.NewVec4(0.5, 0.9, 0.5, 1.0), "Structure:")
			imgui.TextWrapped("scene, camera, mat, obj, child, group\nlet, fn, for, in, if, else, return\nColors: #RGB, #RRGGBB, #RRGGBBAA")
		}
		imgui.End()
	}

	if len(ctx.Anims) > 0 {
		barW := float32(810)
		if barW > displaySize.X-40 {
			barW = displaySize.X - 40
		}
		barX := (displaySize.X - barW) * 0.5
		barY := displaySize.Y - 104
		imgui.SetNextWindowPosV(imgui.NewVec2(barX, barY), imgui.CondAlways, imgui.NewVec2(0, 0))
		imgui.SetNextWindowSizeV(imgui.NewVec2(barW, 66), imgui.CondAlways)
		barFlags := imgui.WindowFlagsNoTitleBar |
			imgui.WindowFlagsNoResize |
			imgui.WindowFlagsNoMove |
			imgui.WindowFlagsNoSavedSettings |
			imgui.WindowFlagsNoCollapse
		if imgui.BeginV("##AnimationTransport", nil, barFlags) {
			playLabel := "Play [Space]"
			if v.Playing {
				playLabel = "Pause [Space]"
			}
			if imgui.Button(playLabel) {
				v.Playing = !v.Playing
				if v.ActiveAnimIdx < 0 && len(ctx.Anims) > 0 {
					v.ActiveAnimIdx = 0
					v.AnimTime = 0
				}
			}
			imgui.SameLine()
			if imgui.Button("[") {
				v.cycleAnim(ctx, -1)
			}
			imgui.SameLine()
			preview := "Bind Pose"
			if v.ActiveAnimIdx >= 0 && v.ActiveAnimIdx < len(ctx.Anims) {
				preview = ctx.Anims[v.ActiveAnimIdx].Name
			}
			imgui.SetNextItemWidth(170)
			if imgui.BeginCombo("##clip", preview) {
				if imgui.SelectableBool("Bind Pose") {
					v.ActiveAnimIdx = -1
					v.AnimTime = 0
					v.Playing = false
				}
				for ai := range ctx.Anims {
					if imgui.SelectableBool(ctx.Anims[ai].Name) {
						v.ActiveAnimIdx = ai
						v.AnimTime = 0
						v.Playing = true
					}
				}
				imgui.EndCombo()
			}
			imgui.SameLine()
			if imgui.Button("]") {
				v.cycleAnim(ctx, 1)
			}
			imgui.SameLine()
			imgui.SetNextItemWidth(110)
			imgui.SliderFloat("##speed", &v.PlaybackSpeed, 0.25, 2.0)
			imgui.SameLine()
			if imgui.Checkbox("Bones [B]", &v.ShowBones) {
				if !v.ShowBones && v.BonesOnly {
					v.BonesOnly = false
					ctx.HideMeshes = false
				}
			}
			imgui.SameLine()
			if imgui.Checkbox("Only [O]", &v.BonesOnly) {
				v.setBonesOnly(ctx, v.BonesOnly)
			}

			maxDur := float32(1)
			if v.ActiveAnimIdx >= 0 && v.ActiveAnimIdx < len(ctx.Anims) {
				c := &ctx.Anims[v.ActiveAnimIdx]
				maxDur = c.Duration
				if maxDur <= 0 && len(c.Keyframes) > 0 {
					maxDur = c.Keyframes[len(c.Keyframes)-1].Time
				}
				if maxDur <= 0 {
					maxDur = 1
				}
			}
			imgui.SetNextItemWidth(barW - 130)
			imgui.SliderFloat("##time", &v.AnimTime, 0, maxDur)
			imgui.SameLine()
			imgui.Text(fmt.Sprintf("%.2fs", v.AnimTime))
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
