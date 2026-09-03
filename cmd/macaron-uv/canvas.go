package main

import (
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
)

// CanvasGeom caches the last drawn canvas mapping so Update-side modals
// can convert screen pixels to UV space (one frame stale at most).
type CanvasGeom struct {
	Origin imgui.Vec2
	UVSize float32
	Valid  bool
	// Window rect, so viewport picking can ignore canvas clicks.
	WinPos  imgui.Vec2
	WinSize imgui.Vec2
}

// Draw2DUVCanvas renders the resizable, draggable texture & UV editor window.
func (t *UVTool) Draw2DUVCanvas(ctx *engine.Context) {
	if !t.ShowCanvas {
		t.CanvasGeom.Valid = false
		t.CanvasGeom.WinPos = imgui.NewVec2(-1000, -1000)
		t.CanvasGeom.WinSize = imgui.NewVec2(0, 0)
		return
	}

	io := imgui.CurrentIO()
	displaySize := io.DisplaySize()

	canvasWidth := float32(math.Max(440, float64(displaySize.X*0.42)))
	defaultPos := imgui.NewVec2(displaySize.X-canvasWidth-12, 36)
	defaultSize := imgui.NewVec2(canvasWidth, displaySize.Y-64)

	cond := imgui.CondFirstUseEver
	if t.ResetCanvasPos {
		cond = imgui.CondAlways
		t.ResetCanvasPos = false
	}

	imgui.SetNextWindowPosV(defaultPos, cond, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(defaultSize, cond)

	if imgui.BeginV("2D UV & Texture Editor", &t.ShowCanvas, imgui.WindowFlagsNoCollapse|imgui.WindowFlagsNoScrollbar) {
		t.CanvasGeom.WinPos = imgui.WindowPos()
		t.CanvasGeom.WinSize = imgui.WindowSize()

		modes := []string{"[1] Vertex", "[2] Edge", "[3] Face", "[4] Island"}
		curMode := int32(t.SelectMode)
		imgui.SetNextItemWidth(125)
		if imgui.ComboStrarr("##uvMode", &curMode, modes, int32(len(modes))) {
			t.SelectMode = UVSelectMode(curMode)
		}

		imgui.SameLine()
		if imgui.Checkbox("UV Checker [C]", &t.Canvas.ShowCheckerMap) {
			t.syncCheckerWithScene(ctx)
		}

		imgui.SameLine()
		imgui.Checkbox("Grid", &t.Canvas.ShowPixelGrid)
		if t.Canvas.ShowPixelGrid {
			imgui.SameLine()
			grids := []string{"16x16", "32x32", "64x64", "128x128", "256x256"}
			sizes := []int32{16, 32, 64, 128, 256}
			gridIdx := int32(1)
			for i, s := range sizes {
				if t.Canvas.PixelGridSize == s {
					gridIdx = int32(i)
				}
			}
			imgui.SetNextItemWidth(85)
			if imgui.ComboStrarr("##gridSize", &gridIdx, grids, int32(len(grids))) {
				t.Canvas.PixelGridSize = sizes[gridIdx]
			}
		}

		imgui.SameLine()
		imgui.Checkbox("Snap", &t.Canvas.SnapToPixels)

		imgui.Separator()

		canvasPos := imgui.CursorScreenPos()
		avail := imgui.ContentRegionAvail()
		if avail.X < 50 {
			avail.X = 50
		}
		if avail.Y < 50 {
			avail.Y = 50
		}

		drawList := imgui.WindowDrawList()
		drawList.PushClipRectV(canvasPos, imgui.NewVec2(canvasPos.X+avail.X, canvasPos.Y+avail.Y), true)

		drawList.AddRectFilled(canvasPos, imgui.NewVec2(canvasPos.X+avail.X, canvasPos.Y+avail.Y), imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.11, 0.12, 0.15, 1.0)))

		origin := imgui.NewVec2(canvasPos.X+t.Canvas.Pan.X+avail.X*0.08, canvasPos.Y+t.Canvas.Pan.Y+avail.Y*0.08)
		uvSize := float32(math.Min(float64(avail.X), float64(avail.Y))*0.84) * t.Canvas.Zoom
		t.CanvasGeom.Origin = origin
		t.CanvasGeom.UVSize = uvSize
		t.CanvasGeom.Valid = uvSize > 0

		uvToScreen := func(u, v float32) imgui.Vec2 {
			return imgui.NewVec2(origin.X+u*uvSize, origin.Y+v*uvSize)
		}
		screenToUV := func(p imgui.Vec2) (float32, float32) {
			return (p.X - origin.X) / uvSize, (p.Y - origin.Y) / uvSize
		}

		// [0,1] texture bound
		drawList.AddRectFilled(origin, imgui.NewVec2(origin.X+uvSize, origin.Y+uvSize), imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.18, 0.20, 0.25, 1.0)))
		drawList.AddRectV(origin, imgui.NewVec2(origin.X+uvSize, origin.Y+uvSize), imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.40, 0.45, 0.55, 1.0)), 0, 1.5, 0)

		// Bound texture image (Checker map preferred if active, object material next, canvas fallback)
		if tex, opacity, ok := t.canvasTexture(ctx); ok {
			ref := imgui.NewTextureRefTextureID(imgui.TextureID(tex.ID))
			drawList.AddImageV(*ref, origin, imgui.NewVec2(origin.X+uvSize, origin.Y+uvSize),
				imgui.NewVec2(0, 0), imgui.NewVec2(1, 1),
				imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1, 1, 1, opacity)))
		}

		if t.Canvas.ShowPixelGrid && t.Canvas.PixelGridSize > 0 {
			step := uvSize / float32(t.Canvas.PixelGridSize)
			gridCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.3, 0.35, 0.45, 0.25))
			for i := int32(0); i <= t.Canvas.PixelGridSize; i++ {
				x := origin.X + float32(i)*step
				y := origin.Y + float32(i)*step
				drawList.AddLine(imgui.NewVec2(x, origin.Y), imgui.NewVec2(x, origin.Y+uvSize), gridCol)
				drawList.AddLine(imgui.NewVec2(origin.X, y), imgui.NewVec2(origin.X+uvSize, y), gridCol)
			}
		}

		mousePos := io.MousePos()
		isHovered := mousePos.X >= canvasPos.X && mousePos.X <= canvasPos.X+avail.X &&
			mousePos.Y >= canvasPos.Y && mousePos.Y <= canvasPos.Y+avail.Y

		// Pan & zoom own the canvas; skip while a UV modal owns the cursor.
		if isHovered && t.ActiveOp == UVOpNone {
			if w := io.MouseWheel(); w != 0 {
				oldZoom := t.Canvas.Zoom
				t.Canvas.Zoom += w * 0.15 * t.Canvas.Zoom
				if t.Canvas.Zoom < 0.2 {
					t.Canvas.Zoom = 0.2
				}
				if t.Canvas.Zoom > 15.0 {
					t.Canvas.Zoom = 15.0
				}
				t.Canvas.Pan.X -= (mousePos.X - origin.X) * (t.Canvas.Zoom/oldZoom - 1.0)
				t.Canvas.Pan.Y -= (mousePos.Y - origin.Y) * (t.Canvas.Zoom/oldZoom - 1.0)
			}
			if imgui.IsMouseDragging(imgui.MouseButtonMiddle) ||
				(imgui.IsKeyDown(imgui.KeyLeftAlt) && imgui.IsMouseDragging(imgui.MouseButtonLeft)) {
				delta := io.MouseDelta()
				t.Canvas.Pan.X += delta.X
				t.Canvas.Pan.Y += delta.Y
			}
		}

		if obj := ctx.ActiveObject(); obj != nil {
			m := &obj.Mesh
			wireCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.85, 0.85, 0.90, 0.85))
			selFaceCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1.0, 0.80, 0.15, 0.35))
			selWireCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1.0, 0.85, 0.20, 1.0))

			for fi, f := range m.Faces {
				if len(f.Indices) < 3 {
					continue
				}
				isFaceSel := t.Canvas.SelectedFaces[fi]
				pts := make([]imgui.Vec2, len(f.Indices))
				for i, vIdx := range f.Indices {
					uv := f.GetUV(i, m.Vertices[vIdx].UV)
					pts[i] = uvToScreen(uv.X, uv.Y)
				}

				// Material ID tint (Stage 6): fill faces with assigned ID color.
				if idIdx, hasID := t.MaterialID.FaceIDMap[fi]; hasID && idIdx >= 0 && idIdx < len(t.MaterialID.Palette) {
					pal := t.MaterialID.Palette[idIdx].Color
					idCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(pal[0], pal[1], pal[2], 0.55))
					for j := 1; j < len(pts)-1; j++ {
						drawList.AddTriangleFilled(pts[0], pts[j], pts[j+1], idCol)
					}
				}

				if isFaceSel {
					for j := 1; j < len(pts)-1; j++ {
						drawList.AddTriangleFilled(pts[0], pts[j], pts[j+1], selFaceCol)
					}
				}

				c := wireCol
				thick := float32(1.0)
				if isFaceSel {
					c = selWireCol
					thick = 2.0
				}
				for i := 0; i < len(pts); i++ {
					drawList.AddLineArgs(pts[i], pts[(i+1)%len(pts)], c, thick)
				}

				for i, pt := range pts {
					isVertSel := t.Canvas.SelectedUVs[[2]int{fi, i}]
					handleCol := imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0.2, 0.7, 1.0, 1.0))
					rad := float32(3.5)
					if isVertSel {
						handleCol = imgui.ColorConvertFloat4ToU32(imgui.NewVec4(1.0, 0.9, 0.1, 1.0))
						rad = 5.0
					}
					drawList.AddCircleFilledV(pt, rad, handleCol, 12)
					drawList.AddCircleV(pt, rad, imgui.ColorConvertFloat4ToU32(imgui.NewVec4(0, 0, 0, 0.9)), 12, 1.0)
				}
			}

			if isHovered && t.ActiveOp == UVOpNone &&
				imgui.IsMouseClickedBool(imgui.MouseButtonLeft) &&
				!imgui.IsKeyDown(imgui.KeyLeftAlt) {
				u, v := screenToUV(mousePos)
				t.handleCanvasPick(ctx, u, v, io.KeyShift())
			}
		}

		drawList.PopClipRect()
	}
	imgui.End()
}

// canvasTexture resolves the texture shown on the canvas: the active
// checker texture first, the active object's material second, canvas texture as fallback.
func (t *UVTool) canvasTexture(ctx *engine.Context) (rl.Texture2D, float32, bool) {
	if t.Canvas.ShowCheckerMap && t.HasCheckerTex && t.CheckerTex.ID > 0 {
		return t.CheckerTex, 1.0, true
	}
	if obj := ctx.ActiveObject(); obj != nil && obj.Material.HasTexture && obj.Material.Texture.ID > 0 {
		opacity := obj.Material.Opacity
		if opacity <= 0 || opacity > 1 {
			opacity = 1
		}
		return obj.Material.Texture, opacity, true
	}
	if t.Canvas.HasTexture && t.Canvas.Texture.ID > 0 {
		return t.Canvas.Texture, 1, true
	}
	return rl.Texture2D{}, 0, false
}
