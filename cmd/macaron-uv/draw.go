package main

import (
	"fmt"

	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/render"
)

const uvFontSpacing = float32(0.4)

var (
	colBg      = rl.NewColor(0x12, 0x15, 0x1c, 0xff)
	colBar     = rl.NewColor(0x10, 0x14, 0x1c, 0xff)
	colPanel   = rl.NewColor(0x15, 0x19, 0x22, 0xff)
	colBorder  = rl.NewColor(0x28, 0x31, 0x42, 0xff)
	colBtn     = rl.NewColor(0x1d, 0x25, 0x34, 0xff)
	colBtnHov  = rl.NewColor(0x2a, 0x36, 0x4d, 0xff)
	colBtnAct  = rl.NewColor(0x24, 0x4d, 0x7a, 0xff)
	colAccent  = rl.NewColor(0x4b, 0xe8, 0xff, 0xff)
	colGold    = rl.NewColor(0xff, 0xcc, 0x66, 0xff)
	colText    = rl.NewColor(0xe6, 0xed, 0xf3, 0xff)
	colTextDim = rl.NewColor(0x8b, 0x98, 0xa8, 0xff)
)

func (a *UVApp) drawText(txt string, x, y, size float32, col rl.Color) {
	if a.HasCustomFont && a.Font.Texture.ID != 0 {
		rl.DrawTextEx(a.Font, txt, rl.Vector2{X: x, Y: y}, size, uvFontSpacing, col)
		return
	}
	rl.DrawText(txt, int32(x), int32(y), int32(size), col)
}

func (a *UVApp) measureText(txt string, size float32) float32 {
	if a.HasCustomFont && a.Font.Texture.ID != 0 {
		return rl.MeasureTextEx(a.Font, txt, size, uvFontSpacing).X
	}
	return float32(rl.MeasureText(txt, int32(size)))
}

func (a *UVApp) Draw() {
	sw := float32(rl.GetScreenWidth())
	sh := float32(rl.GetScreenHeight())
	vpRect, cRect := a.layoutRects(sw, sh)

	a.render3DToTarget(int32(vpRect.Width), int32(vpRect.Height))

	rl.ClearBackground(colBg)

	// Blit 2x supersampled 3D render texture with smooth bilinear downsampling.
	if a.RT.ID != 0 {
		src := rl.Rectangle{X: 0, Y: 0, Width: float32(a.RT.Texture.Width), Height: -float32(a.RT.Texture.Height)}
		dst := rl.Rectangle{X: vpRect.X, Y: vpRect.Y, Width: vpRect.Width, Height: vpRect.Height}
		rl.DrawTexturePro(a.RT.Texture, src, dst, rl.Vector2{}, 0, rl.White)
	}
	// Small 3D hover badge.
	if a.HasHoverUV {
		info := fmt.Sprintf("Face %d  UV (%.2f, %.2f)", a.HoveredFace, a.HoveredUV.X, a.HoveredUV.Y)
		tw := a.measureText(info, 13)
		rl.DrawRectangle(int32(vpRect.X+10), int32(vpRect.Y+10), int32(tw+16), 23, rl.NewColor(16, 20, 28, 215))
		a.drawText(info, vpRect.X+18, vpRect.Y+15, 13, colAccent)
	}

	if a.ShowCanvas {
		a.drawCanvasPanel(cRect)
	}
	a.drawLeftSidebar(sh)
	a.drawTopBar(sw)
	a.drawStatusBar(sw, sh)
	if a.TexMenu {
		a.drawTextureMenu()
	}
}

func (a *UVApp) render3DToTarget(w, h int32) {
	if w < 16 {
		w = 16
	}
	if h < 16 {
		h = 16
	}
	// 2x supersampling (SSAA 4x equivalent) with bilinear downsample gives
	// crisp antialiased edges matching macaron-view's MSAA 4x look.
	ssW := w * 2
	ssH := h * 2
	if ssW > 2560 {
		ssW = 2560
	}
	if ssH > 2560 {
		ssH = 2560
	}
	if a.RT.ID == 0 || a.RTW != ssW || a.RTH != ssH {
		if a.RT.ID != 0 {
			rl.UnloadRenderTexture(a.RT)
		}
		a.RT = rl.LoadRenderTexture(ssW, ssH)
		rl.SetTextureFilter(a.RT.Texture, rl.FilterBilinear)
		a.RTW = ssW
		a.RTH = ssH
	}

	rl.BeginTextureMode(a.RT)
	rl.ClearBackground(rl.NewColor(0x18, 0x1c, 0x26, 0xff))
	rl.BeginMode3D(a.Cam.Camera)
	if a.ShowGrid {
		render.DrawStudioGrid(20, 1.0, false)
	}
	viewDir := rl.Vector3Subtract(a.Cam.Camera.Position, a.Cam.Camera.Target)
	for i := range a.Objects {
		o := &a.Objects[i]
		if !o.Visible {
			continue
		}
		m := o.GetActiveMesh()
		isAct := o.ID == a.ActiveID
		hov := -1
		if isAct && a.HoveredFace >= 0 {
			hov = a.HoveredFace
		}
		render.DrawObjectMesh(o, m, viewDir, a.Objects, render.MeshDrawOptions{
			HoveredFace: hov,
			AllowHover:  isAct && a.Tool == ToolSelectFace,
			Selected:    false,
			Lighting:    &a.Lighting,
		})
		if isAct && a.Wireframe {
			for _, e := range m.Edges {
				if e.V1 < len(m.Vertices) && e.V2 < len(m.Vertices) {
					p1 := o.TransformPointWorld(m.Vertices[e.V1].Position, a.Objects)
					p2 := o.TransformPointWorld(m.Vertices[e.V2].Position, a.Objects)
					rl.DrawLine3D(p1, p2, rl.NewColor(110, 210, 255, 160))
				}
			}
		}
		if isAct && len(a.SelectedFaces) > 0 {
			for fi := range a.SelectedFaces {
				if fi < 0 || fi >= len(m.Faces) {
					continue
				}
				f := m.Faces[fi]
				for k := 0; k < len(f.Indices); k++ {
					i1 := f.Indices[k]
					i2 := f.Indices[(k+1)%len(f.Indices)]
					p1 := o.TransformPointWorld(m.Vertices[i1].Position, a.Objects)
					p2 := o.TransformPointWorld(m.Vertices[i2].Position, a.Objects)
					rl.DrawLine3D(p1, p2, colGold)
				}
			}
		}
	}
	rl.EndMode3D()
	rl.EndTextureMode()
}

func (a *UVApp) drawTopBar(sw float32) {
	mp := rl.GetMousePosition()
	rl.DrawRectangle(0, 0, int32(sw), 38, colBar)
	rl.DrawLine(0, 37, int32(sw), 37, colBorder)
	rl.DrawCircle(18, 19, 7, rl.NewColor(0xff, 0x8f, 0xab, 0xff))
	rl.DrawRectangle(11, 18, 14, 3, colGold)
	a.drawText("Macaron UV", 32, 11, 16, colText)

	for _, b := range a.topButtons(sw) {
		hov := hitRect(mp, b.rect)
		bg := colBtn
		bord := colBorder
		if b.accent {
			bg = rl.NewColor(0x1f, 0x45, 0x6b, 0xff)
			bord = colAccent
		} else if b.active {
			bg = colBtnAct
			bord = colAccent
		} else if hov {
			bg = colBtnHov
		}
		rl.DrawRectangleRec(b.rect, bg)
		rl.DrawRectangleLinesEx(b.rect, 1, bord)
		tw := a.measureText(b.label, 13)
		a.drawText(b.label, b.rect.X+(b.rect.Width-tw)*0.5, b.rect.Y+(b.rect.Height-13)*0.5, 13, colText)
	}
}

func (a *UVApp) drawBtn(label string, r rl.Rectangle, active bool, mp rl.Vector2) {
	bg := colBtn
	bord := colBorder
	if active {
		bg = colBtnAct
		bord = colAccent
	} else if hitRect(mp, r) {
		bg = colBtnHov
	}
	rl.DrawRectangleRec(r, bg)
	rl.DrawRectangleLinesEx(r, 1, bord)
	tw := a.measureText(label, 12)
	a.drawText(label, r.X+(r.Width-tw)*0.5, r.Y+(r.Height-12)*0.5, 12, colText)
}

func (a *UVApp) drawSliderRow(label string, y float32, norm float32, valText string) {
	a.drawText(label, 12, y+1, 12, colTextDim)
	rl.DrawRectangle(62, int32(y+4), 150, 8, rl.NewColor(0x0d, 0x10, 0x16, 0xff))
	rl.DrawRectangle(62, int32(y+4), int32(150*clamp01(norm)), 8, colAccent)
	rl.DrawRectangleLines(62, int32(y+4), 150, 8, colBorder)
	a.drawText(valText, 218, y+1, 12, colText)
}

func (a *UVApp) drawLeftSidebar(sh float32) {
	mp := rl.GetMousePosition()
	rl.DrawRectangle(0, 38, int32(a.LeftW), int32(sh-64), colPanel)
	rl.DrawLine(int32(a.LeftW)-1, 38, int32(a.LeftW)-1, int32(sh-26), colBorder)

	// Active object switcher.
	a.drawBtn("<", rl.Rectangle{X: 12, Y: 46, Width: 26, Height: 22}, false, mp)
	a.drawBtn(">", rl.Rectangle{X: a.LeftW - 38, Y: 46, Width: 26, Height: 22}, false, mp)
	name := "(none)"
	if o := a.activeObj(); o != nil {
		name = o.Name
		if len(name) > 20 {
			name = name[:17] + "..."
		}
	}
	tw := a.measureText(name, 14)
	a.drawText(name, (a.LeftW-tw)*0.5, 50, 14, colGold)

	// Tool grid (3x4).
	tools := []ToolKind{
		ToolBrush, ToolPencil, ToolEraser,
		ToolFill, ToolFaceFill, ToolPicker,
		ToolLine, ToolRect, ToolRectFill,
		ToolCircle, ToolCircleFill, ToolSelectFace,
	}
	for i, t := range tools {
		col := float32(i % 3)
		row := float32(i / 3)
		a.drawBtn(t.Label(), rl.Rectangle{X: 12 + col*78, Y: 82 + row*26, Width: 74, Height: 22}, a.Tool == t, mp)
	}

	// Brush sliders.
	a.drawSliderRow("Size", 196, float32(a.BrushSize-1)/63.0, fmt.Sprintf("%d", a.BrushSize))
	a.drawSliderRow("Alpha", 218, a.Opacity, fmt.Sprintf("%d%%", int(a.Opacity*100)))
	a.drawSliderRow("Tol", 240, float32(a.Tolerance)/64.0, fmt.Sprintf("%d", a.Tolerance))

	// Brush flags.
	hardLbl := "Soft"
	if a.BrushHard {
		hardLbl = "Hard"
	}
	a.drawBtn(hardLbl, rl.Rectangle{X: 12, Y: 264, Width: 56, Height: 22}, a.BrushHard, mp)
	a.drawBtn("Clip", rl.Rectangle{X: 72, Y: 264, Width: 56, Height: 22}, a.ClipToFace, mp)
	a.drawBtn("MirX", rl.Rectangle{X: 132, Y: 264, Width: 52, Height: 22}, a.MirrorX, mp)
	a.drawBtn("MirY", rl.Rectangle{X: 188, Y: 264, Width: 52, Height: 22}, a.MirrorY, mp)

	// Texture resolution / detail level.
	curRes := a.DefaultRes
	pixelOn := a.NearestScale
	if ts := a.activeTex(); ts != nil {
		curRes = ts.canvas.Width
		pixelOn = ts.pixelArt
	}
	a.drawText(fmt.Sprintf("Texture Detail (%dpx)", curRes), 12, 291, 12, colTextDim)
	for i, res := range resolutionPresets {
		r := rl.Rectangle{X: 12 + float32(i%4)*58, Y: 308 + float32(i/4)*24, Width: 54, Height: 20}
		a.drawBtn(fmt.Sprintf("%d", res), r, curRes == res, mp)
	}
	filtLbl := "Smooth"
	if pixelOn {
		filtLbl = "Pixel"
	}
	a.drawBtn(filtLbl, rl.Rectangle{X: 186, Y: 332, Width: 56, Height: 20}, pixelOn, mp)

	// Quick fill / clear / reset texture buttons.
	a.drawBtn("FillFace", rl.Rectangle{X: 12, Y: 360, Width: 74, Height: 22}, false, mp)
	a.drawBtn("Clear", rl.Rectangle{X: 90, Y: 360, Width: 74, Height: 22}, false, mp)
	a.drawBtn("New Tex", rl.Rectangle{X: 168, Y: 360, Width: 74, Height: 22}, false, mp)

	// HSV Sat/Val square + Hue bar.
	svR := rl.Rectangle{X: 12, Y: 392, Width: 196, Height: 108}
	hueCol := hsvToNRGBA(a.Hue, 1, 1)
	rl.DrawRectangleGradientH(int32(svR.X), int32(svR.Y), int32(svR.Width), int32(svR.Height), rl.White, rl.NewColor(hueCol.R, hueCol.G, hueCol.B, 255))
	rl.DrawRectangleGradientV(int32(svR.X), int32(svR.Y), int32(svR.Width), int32(svR.Height), rl.NewColor(0, 0, 0, 0), rl.Black)
	rl.DrawRectangleLinesEx(svR, 1, colBorder)
	kx := svR.X + a.Sat*svR.Width
	ky := svR.Y + (1-a.V)*svR.Height
	rl.DrawCircleLines(int32(kx), int32(ky), 5, rl.White)
	rl.DrawCircleLines(int32(kx), int32(ky), 6, rl.Black)

	hueR := rl.Rectangle{X: 216, Y: 392, Width: 26, Height: 108}
	steps := 24
	stepH := hueR.Height / float32(steps)
	for i := 0; i < steps; i++ {
		c := hsvToNRGBA(float32(i)*360/float32(steps), 1, 1)
		rl.DrawRectangle(int32(hueR.X), int32(hueR.Y+float32(i)*stepH), int32(hueR.Width), int32(stepH+1), rl.NewColor(c.R, c.G, c.B, 255))
	}
	rl.DrawRectangleLinesEx(hueR, 1, colBorder)
	hy := hueR.Y + (a.Hue/360)*hueR.Height
	rl.DrawRectangle(int32(hueR.X-2), int32(hy-2), int32(hueR.Width+4), 4, rl.White)

	// Active color swatch readout.
	ac := a.PaintColor
	rl.DrawRectangle(12, 506, 48, 18, rl.NewColor(ac.R, ac.G, ac.B, 255))
	rl.DrawRectangleLines(12, 506, 48, 18, colTextDim)
	a.drawText(fmt.Sprintf("#%02X%02X%02X  RGB(%d,%d,%d)", ac.R, ac.G, ac.B, ac.R, ac.G, ac.B), 68, 508, 12, colText)

	// Palette grid (6x4).
	for i, c := range defaultPalette {
		r := rl.Rectangle{X: 12 + float32(i%6)*38, Y: 530 + float32(i/6)*24, Width: 34, Height: 20}
		rl.DrawRectangleRec(r, rl.NewColor(c.R, c.G, c.B, 255))
		bord := colBorder
		if c.R == a.PaintColor.R && c.G == a.PaintColor.G && c.B == a.PaintColor.B {
			bord = rl.White
		}
		rl.DrawRectangleLinesEx(r, 1, bord)
	}

	// Recent colors.
	for i, c := range a.RecentCols {
		r := rl.Rectangle{X: 12 + float32(i)*28, Y: 632, Width: 24, Height: 18}
		rl.DrawRectangleRec(r, rl.NewColor(c.R, c.G, c.B, 255))
		rl.DrawRectangleLinesEx(r, 1, colBorder)
	}

	// UV Quick Operations.
	a.drawText("UV Unwrap & Layout", 12, 655, 12, colTextDim)
	a.drawBtn("Unw+Pack", rl.Rectangle{X: 12, Y: 672, Width: 72, Height: 22}, false, mp)
	a.drawBtn("Box", rl.Rectangle{X: 88, Y: 672, Width: 48, Height: 22}, false, mp)
	a.drawBtn("Pack", rl.Rectangle{X: 140, Y: 672, Width: 48, Height: 22}, false, mp)
	a.drawBtn("Snap", rl.Rectangle{X: 192, Y: 672, Width: 50, Height: 22}, false, mp)

	if len(a.SelectedFaces) > 0 {
		a.drawText(fmt.Sprintf("Selected faces: %d", len(a.SelectedFaces)), 12, 700, 12, colGold)
	}
}

func (a *UVApp) drawCanvasPanel(panel rl.Rectangle) {
	mp := rl.GetMousePosition()
	rl.DrawRectangleRec(panel, rl.NewColor(0x0f, 0x12, 0x18, 0xff))
	rl.DrawLine(int32(panel.X), int32(panel.Y), int32(panel.X), int32(panel.Y+panel.Height), colBorder)

	// Header.
	rl.DrawRectangle(int32(panel.X), int32(panel.Y), int32(panel.Width), 30, colBar)
	rl.DrawLine(int32(panel.X), int32(panel.Y+30), int32(panel.X+panel.Width), int32(panel.Y+30), colBorder)
	title := "2D UV Canvas"
	if ts := a.activeTex(); ts != nil {
		title = fmt.Sprintf("2D UV (%dx%d  %.1fx)", ts.canvas.Width, ts.canvas.Height, a.CanvasZoom)
	}
	a.drawText(title, panel.X+10, panel.Y+8, 13, colText)
	a.drawBtn("UV", rl.Rectangle{X: panel.X + panel.Width - 170, Y: panel.Y + 4, Width: 50, Height: 22}, a.ShowUVWire, mp)
	a.drawBtn("Grid", rl.Rectangle{X: panel.X + panel.Width - 116, Y: panel.Y + 4, Width: 50, Height: 22}, a.ShowPxGrid, mp)
	a.drawBtn("Reset", rl.Rectangle{X: panel.X + panel.Width - 62, Y: panel.Y + 4, Width: 54, Height: 22}, false, mp)

	ts := a.activeTex()
	if ts == nil {
		msg := "Click 'New Tex' or paint on 3D model"
		tw := a.measureText(msg, 14)
		a.drawText(msg, panel.X+(panel.Width-tw)*0.5, panel.Y+panel.Height*0.5, 14, colTextDim)
		return
	}

	dr := a.canvasDrawRect(panel)
	rl.BeginScissorMode(int32(panel.X+1), int32(panel.Y+31), int32(panel.Width-1), int32(panel.Height-31))

	// Checkerboard background under texture.
	rl.DrawRectangleRec(dr, rl.NewColor(0x25, 0x29, 0x32, 0xff))
	step := float32(12)
	for y := dr.Y; y < dr.Y+dr.Height; y += step {
		for x := dr.X; x < dr.X+dr.Width; x += step {
			if (int((x-dr.X)/step)+int((y-dr.Y)/step))%2 == 0 {
				w := step
				if x+w > dr.X+dr.Width {
					w = dr.X + dr.Width - x
				}
				h := step
				if y+h > dr.Y+dr.Height {
					h = dr.Y + dr.Height - y
				}
				rl.DrawRectangle(int32(x), int32(y), int32(w), int32(h), rl.NewColor(0x32, 0x38, 0x45, 0xff))
			}
		}
	}

	if ts.hasGPU {
		src := rl.Rectangle{X: 0, Y: 0, Width: float32(ts.gpuTex.Width), Height: float32(ts.gpuTex.Height)}
		rl.DrawTexturePro(ts.gpuTex, src, dr, rl.Vector2{}, 0, rl.White)
	}
	rl.DrawRectangleLinesEx(dr, 1, colBorder)

	// Pixel grid overlay when zoomed in enough.
	pxW := dr.Width / float32(ts.canvas.Width)
	pxH := dr.Height / float32(ts.canvas.Height)
	if a.ShowPxGrid && pxW >= 5 && pxH >= 5 {
		gc := rl.NewColor(255, 255, 255, 32)
		for x := 1; x < ts.canvas.Width; x++ {
			sx := dr.X + float32(x)*pxW
			rl.DrawLine(int32(sx), int32(dr.Y), int32(sx), int32(dr.Y+dr.Height), gc)
		}
		for y := 1; y < ts.canvas.Height; y++ {
			sy := dr.Y + float32(y)*pxH
			rl.DrawLine(int32(dr.X), int32(sy), int32(dr.X+dr.Width), int32(sy), gc)
		}
	}

	// UV wireframe overlay.
	if a.ShowUVWire {
		if o := a.activeObj(); o != nil {
			m := o.GetActiveMesh()
			for fi := range m.Faces {
				f := &m.Faces[fi]
				col := rl.NewColor(75, 232, 255, 130)
				if a.SelectedFaces[fi] {
					col = colGold
				}
				n := len(f.Indices)
				for i := 0; i < n; i++ {
					u1 := f.GetUV(i, m.Vertices[f.Indices[i]].UV)
					u2 := f.GetUV((i+1)%n, m.Vertices[f.Indices[(i+1)%n]].UV)
					rl.DrawLine(
						int32(dr.X+u1.X*dr.Width), int32(dr.Y+u1.Y*dr.Height),
						int32(dr.X+u2.X*dr.Width), int32(dr.Y+u2.Y*dr.Height),
						col,
					)
				}
			}
		}
	}

	// Shape tool drag preview.
	if a.HasShape {
		x0 := dr.X + (float32(a.ShapeStartX)+0.5)*pxW
		y0 := dr.Y + (float32(a.ShapeStartY)+0.5)*pxH
		x1 := dr.X + (float32(a.ShapeCurX)+0.5)*pxW
		y1 := dr.Y + (float32(a.ShapeCurY)+0.5)*pxH
		pc := rl.NewColor(a.PaintColor.R, a.PaintColor.G, a.PaintColor.B, 220)
		switch a.Tool {
		case ToolLine:
			rl.DrawLine(int32(x0), int32(y0), int32(x1), int32(y1), pc)
		case ToolRect, ToolRectFill:
			rx, ry := x0, y0
			rw, rh := x1-x0, y1-y0
			if rw < 0 {
				rx += rw
				rw = -rw
			}
			if rh < 0 {
				ry += rh
				rh = -rh
			}
			rl.DrawRectangleLines(int32(rx), int32(ry), int32(rw), int32(rh), pc)
		case ToolCircle, ToolCircleFill:
			rl.DrawEllipseLines(int32((x0+x1)*0.5), int32((y0+y1)*0.5), float32(absF(x1-x0)*0.5), float32(absF(y1-y0)*0.5), pc)
		}
	}

	// Brush cursor preview on 2D canvas.
	if hitRect(mp, dr) {
		tx := int((mp.X - dr.X) / dr.Width * float32(ts.canvas.Width))
		ty := int((mp.Y - dr.Y) / dr.Height * float32(ts.canvas.Height))
		half := float32(a.BrushSize/2) * pxW
		rl.DrawRectangleLines(
			int32(dr.X+float32(tx)*pxW-half),
			int32(dr.Y+float32(ty)*pxH-float32(a.BrushSize/2)*pxH),
			int32(float32(a.BrushSize)*pxW),
			int32(float32(a.BrushSize)*pxH),
			rl.White,
		)
	}

	rl.EndScissorMode()
}

func (a *UVApp) drawTextureMenu() {
	mp := rl.GetMousePosition()
	x := a.LeftW + 4
	y := float32(40)
	h := float32(28 + len(a.AvailTex)*24)
	if len(a.AvailTex) == 0 {
		h = 52
	}
	rl.DrawRectangle(int32(x), int32(y), 220, int32(h), colPanel)
	rl.DrawRectangleLines(int32(x), int32(y), 220, int32(h), colAccent)
	a.drawText("textures/ folder", x+10, y+6, 13, colGold)
	if len(a.AvailTex) == 0 {
		a.drawText("(empty)", x+10, y+28, 12, colTextDim)
		return
	}
	for i, name := range a.AvailTex {
		rr := rl.Rectangle{X: x + 4, Y: y + 26 + float32(i)*24, Width: 212, Height: 22}
		if hitRect(mp, rr) {
			rl.DrawRectangleRec(rr, colBtnHov)
		}
		a.drawText(name, rr.X+8, rr.Y+4, 13, colText)
	}
}

func (a *UVApp) drawStatusBar(sw, sh float32) {
	y := sh - 26
	rl.DrawRectangle(0, int32(y), int32(sw), 26, colBar)
	rl.DrawLine(0, int32(y), int32(sw), int32(y), colBorder)
	msg := a.StatusMsg
	if a.StatusTimer <= 0 {
		msg = fmt.Sprintf("Tool: %s   Size: %d   LMB Paint | MMB/Alt+LMB Orbit | Wheel Zoom | [ / ] Size | Ctrl+Z Undo | Ctrl+S Save", a.Tool.Label(), a.BrushSize)
	}
	a.drawText(msg, 12, y+6, 13, colTextDim)
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
