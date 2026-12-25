package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/lang"
)

func (e *Editor) drawText(txt string, x, y float32, size float32, col rl.Color) {
	rl.DrawTextEx(e.Font, txt, rl.Vector2{X: x, Y: y}, size, fontSpacing, col)
}

func (e *Editor) Draw() {
	th := vividTheme
	sw := float32(rl.GetScreenWidth())
	sh := float32(rl.GetScreenHeight())

	rl.ClearBackground(th.bg)
	e.ensureHighlights()

	e.drawSidebar(sw, sh)
	e.drawCodeArea(sw, sh)
	e.drawTopBar(sw)
	e.drawStatusBar(sw, sh)
}

func (e *Editor) drawMacaronBadge(cx, cy int32) {
	// Crisp mini macaron mark drawn purely with raylib primitives.
	rl.DrawCircle(cx, cy-3, 8, vividTheme.accentPink)
	rl.DrawRectangle(cx-8, cy-2, 16, 4, rl.NewColor(0xff, 0xd1, 0x66, 0xff))
	rl.DrawCircle(cx, cy+3, 8, rl.NewColor(0xdd, 0x4f, 0x7f, 0xff))
	rl.DrawRectangle(cx-8, cy-2, 16, 4, rl.NewColor(0xff, 0xf2, 0xb2, 0xff))
	rl.DrawCircleLines(cx, cy-3, 8, rl.NewColor(0x7a, 0x28, 0x48, 0xff))
}

func (e *Editor) drawTopBar(sw float32) {
	th := vividTheme
	mp := rl.GetMousePosition()

	rl.DrawRectangle(0, 0, int32(sw), int32(topBarHeight), th.barBg)
	rl.DrawLine(0, int32(topBarHeight)-1, int32(sw), int32(topBarHeight)-1, th.gutterBorder)

	e.drawMacaronBadge(22, int32(topBarHeight/2))
	name := filepath.Base(e.FilePath)
	if len(name) > 20 {
		name = name[:17] + "..."
	}
	e.drawText(name, 40, (topBarHeight-15)*0.5, 15, th.text)
	if e.Buf.Dirty {
		nw := rl.MeasureTextEx(e.Font, name, 15, fontSpacing).X
		rl.DrawCircle(int32(48+nw), int32(topBarHeight/2), 4, th.warnAmber)
	}

	// Action buttons.
	for _, b := range e.toolbarButtons(sw) {
		hovered := mp.X >= b.x && mp.X <= b.x+b.w && mp.Y >= b.y && mp.Y <= b.y+b.h
		bg := th.btnBg
		if b.accent {
			bg = rl.NewColor(0x20, 0x3b, 0x5c, 0xff)
		}
		if hovered {
			bg = th.btnHover
		}
		bord := th.btnBorder
		if b.accent {
			bord = th.accent
		}
		rl.DrawRectangle(int32(b.x), int32(b.y), int32(b.w), int32(b.h), bg)
		rl.DrawRectangleLines(int32(b.x), int32(b.y), int32(b.w), int32(b.h), bord)
		tw := rl.MeasureTextEx(e.Font, b.label, 13, fontSpacing).X
		e.drawText(b.label, b.x+(b.w-tw)*0.5, b.y+(b.h-13)*0.5, 13, th.text)
	}

	// Right-aligned live compile pill.
	pillText := "OK"
	pillCol := th.okGreen
	if !e.CompileOK {
		if e.ErrLine >= 0 {
			pillText = fmt.Sprintf("ERR L%d", e.ErrLine+1)
		} else {
			pillText = "ERROR"
		}
		pillCol = th.errRed
	} else if e.Warnings > 0 {
		pillText = fmt.Sprintf("WARN %d", e.Warnings)
		pillCol = th.warnAmber
	}
	pw := rl.MeasureTextEx(e.Font, pillText, 13, fontSpacing).X + 26
	px := sw - pw - 12
	py := float32(7)
	rl.DrawRectangle(int32(px), int32(py), int32(pw), 24, rl.NewColor(0x16, 0x1b, 0x24, 0xff))
	rl.DrawRectangleLines(int32(px), int32(py), int32(pw), 24, pillCol)
	rl.DrawCircle(int32(px+10), int32(py+12), 3.5, pillCol)
	e.drawText(pillText, px+18, py+5, 13, pillCol)
}

func (e *Editor) drawSidebar(sw, sh float32) {
	th := vividTheme
	mp := rl.GetMousePosition()

	// Collapsed state: draw a sleek '>' expand tab at the left edge.
	if !e.ShowSidebar {
		tx, ty, tw, thH := e.sidebarToggleRect()
		hov := mp.X >= tx && mp.X <= tx+tw && mp.Y >= ty && mp.Y <= ty+thH
		bg := th.sidebarBg
		if hov {
			bg = th.sidebarHover
		}
		rl.DrawRectangle(int32(tx), int32(ty), int32(tw), int32(thH), bg)
		rl.DrawRectangleLines(int32(tx), int32(ty), int32(tw), int32(thH), th.gutterBorder)
		e.drawText(">", tx+5, ty+7, 13, th.accent)
		return
	}

	sbH := sh - topBarHeight - statusBarHeight
	rl.DrawRectangle(0, int32(topBarHeight), int32(e.SidebarWidth), int32(sbH), th.sidebarBg)
	rl.DrawLine(int32(e.SidebarWidth)-1, int32(topBarHeight), int32(e.SidebarWidth)-1, int32(sh-statusBarHeight), th.gutterBorder)

	projName := strings.ToUpper(filepath.Base(e.ProjectRoot))
	if len(projName) > 18 {
		projName = projName[:15] + "..."
	}
	e.drawText(projName, 12, topBarHeight+8, 12, th.textDim)

	// '<' collapse toggle button in the sidebar header.
	tx, ty, tw, thH := e.sidebarToggleRect()
	hovToggle := mp.X >= tx && mp.X <= tx+tw && mp.Y >= ty && mp.Y <= ty+thH
	tBg := th.btnBg
	if hovToggle {
		tBg = th.btnHover
	}
	rl.DrawRectangle(int32(tx), int32(ty), int32(tw), int32(thH), tBg)
	rl.DrawRectangleLines(int32(tx), int32(ty), int32(tw), int32(thH), th.btnBorder)
	e.drawText("<", tx+7, ty+3, 13, th.text)

	rl.DrawLine(10, int32(topBarHeight+26), int32(e.SidebarWidth)-10, int32(topBarHeight+26), th.gutterBorder)

	listTop := topBarHeight + 30
	listH := sh - statusBarHeight - listTop
	if listH < 10 {
		return
	}
	rowH := float32(24)
	curRel := ""
	if rel, err := filepath.Rel(e.ProjectRoot, e.FilePath); err == nil {
		curRel = filepath.ToSlash(rel)
	}

	rl.BeginScissorMode(0, int32(listTop), int32(e.SidebarWidth)-1, int32(listH))
	for i, row := range e.SidebarRows {
		ry := listTop + float32(i)*rowH - e.SidebarScroll
		if ry+rowH < listTop {
			continue
		}
		if ry > sh-statusBarHeight {
			break
		}
		isActive := !row.isDir && row.relPath == curRel
		isHover := mp.X >= 0 && mp.X < e.SidebarWidth && mp.Y >= listTop && mp.Y < sh-statusBarHeight && mp.Y >= ry && mp.Y < ry+rowH
		if isActive {
			rl.DrawRectangle(0, int32(ry), int32(e.SidebarWidth)-1, int32(rowH), th.sidebarAct)
			rl.DrawRectangle(0, int32(ry), 3, int32(rowH), th.accent)
		} else if isHover {
			rl.DrawRectangle(0, int32(ry), int32(e.SidebarWidth)-1, int32(rowH), th.sidebarHover)
		}

		// Subtle vertical indent guide lines.
		for d := 0; d < row.depth; d++ {
			gx := int32(14 + d*14)
			rl.DrawLine(gx, int32(ry), gx, int32(ry+rowH), th.gutterBorder)
		}

		baseX := float32(10 + row.depth*14)
		cy := ry + rowH*0.5

		if row.isDir {
			// Crisp vector fold chevron (no font-glyph dependency).
			if row.expanded {
				rl.DrawTriangle(
					rl.Vector2{X: baseX, Y: cy - 3},
					rl.Vector2{X: baseX + 4, Y: cy + 3},
					rl.Vector2{X: baseX + 8, Y: cy - 3},
					th.textDim,
				)
			} else {
				rl.DrawTriangle(
					rl.Vector2{X: baseX + 2, Y: cy - 4},
					rl.Vector2{X: baseX + 2, Y: cy + 4},
					rl.Vector2{X: baseX + 7, Y: cy},
					th.textDim,
				)
			}
			// Mini folder icon.
			fx := int32(baseX + 12)
			fy := int32(cy - 4)
			rl.DrawRectangle(fx, fy-2, 5, 2, th.warnAmber)
			rl.DrawRectangle(fx, fy, 11, 8, th.warnAmber)
			label := row.name
			if len(label) > 18 {
				label = label[:15] + "..."
			}
			e.drawText(label, baseX+28, ry+5, 13, th.text)
		} else {
			dotCol := th.accentPink
			if strings.ToLower(filepath.Ext(row.name)) != ".mac" {
				dotCol = th.textDim
			}
			rl.DrawCircle(int32(baseX+10), int32(cy), 3.2, dotCol)
			label := row.name
			if len(label) > 19 {
				label = label[:16] + "..."
			}
			txtCol := th.text
			if !isActive {
				txtCol = th.textDim
			}
			e.drawText(label, baseX+20, ry+5, 13, txtCol)
		}
	}
	rl.EndScissorMode()

	// Subtle sidebar scrollbar when overflowing.
	if maxSB := e.sidebarScrollMax(sh); maxSB > 0 {
		trackX := int32(e.SidebarWidth - 5)
		contentH := float32(len(e.SidebarRows))*rowH + 8
		thumbH := listH * (listH / contentH)
		if thumbH < 20 {
			thumbH = 20
		}
		thumbY := listTop + (e.SidebarScroll/maxSB)*(listH-thumbH)
		rl.DrawRectangle(trackX, int32(thumbY), 3, int32(thumbH), th.scrollThumb)
	}
}

func (e *Editor) drawCodeArea(sw, sh float32) {
	th := vividTheme
	ex, ey, ew, eh := e.editorRect(sw, sh)
	gw := e.gutterW()
	ox, oy := e.codeOrigin(sw)

	// Gutter background & divider.
	rl.DrawRectangle(int32(ex), int32(ey), int32(gw), int32(eh), th.gutterBg)
	rl.DrawLine(int32(ex+gw), int32(ey), int32(ex+gw), int32(ey+eh), th.gutterBorder)

	firstLine := int(e.ScrollY / e.LineHeight)
	if firstLine < 0 {
		firstLine = 0
	}
	visCount := int(eh/e.LineHeight) + 2
	lastLine := firstLine + visCount
	if lastLine > e.Buf.LineCount() {
		lastLine = e.Buf.LineCount()
	}

	selStart, selEnd, hasSel := e.Buf.SelectionRange()
	b1, b2, hasBracket := e.Buf.MatchBracket(e.Buf.Cursor)

	// 1. Gutter line numbers.
	rl.BeginScissorMode(int32(ex), int32(ey), int32(gw), int32(eh))
	for l := firstLine; l < lastLine; l++ {
		ly := oy + float32(l)*e.LineHeight - e.ScrollY
		if l == e.ErrLine {
			rl.DrawRectangle(int32(ex), int32(ly), int32(gw), int32(e.LineHeight), th.errLineBg)
			rl.DrawRectangle(int32(ex), int32(ly), 3, int32(e.LineHeight), th.errRed)
		} else if l == e.Buf.Cursor.Line {
			rl.DrawRectangle(int32(ex), int32(ly), int32(gw), int32(e.LineHeight), th.lineActiveBg)
		}
		numStr := fmt.Sprintf("%d", l+1)
		numCol := th.lineNum
		if l == e.ErrLine {
			numCol = th.errRed
		} else if l == e.Buf.Cursor.Line {
			numCol = th.lineNumAct
		}
		nw := float32(len(numStr)) * e.MonoStep
		e.drawText(numStr, ex+gw-nw-10, ly+(e.LineHeight-e.FontSize)*0.5, e.FontSize, numCol)
	}
	rl.EndScissorMode()

	// 2. Main code viewport (clipped cleanly).
	codeX := ex + gw + 1
	codeW := ew - gw - 1 - scrollBarSize
	codeH := eh - scrollBarSize
	if codeW < 10 {
		codeW = 10
	}
	if codeH < 10 {
		codeH = 10
	}

	rl.BeginScissorMode(int32(codeX), int32(ey), int32(codeW), int32(codeH))
	for l := firstLine; l < lastLine; l++ {
		ly := oy + float32(l)*e.LineHeight - e.ScrollY
		textY := ly + (e.LineHeight-e.FontSize)*0.5
		runes := []rune(e.Buf.Lines[l])

		// Active / error line background.
		if l == e.ErrLine {
			rl.DrawRectangle(int32(codeX), int32(ly), int32(codeW), int32(e.LineHeight), th.errLineBg)
		} else if l == e.Buf.Cursor.Line {
			rl.DrawRectangle(int32(codeX), int32(ly), int32(codeW), int32(e.LineHeight), th.lineActiveBg)
		}

		// Selection highlight.
		if hasSel && l >= selStart.Line && l <= selEnd.Line {
			c0 := 0
			c1 := len(runes)
			if l == selStart.Line {
				c0 = selStart.Col
			}
			if l == selEnd.Line {
				c1 = selEnd.Col
			}
			x0 := ox - e.ScrollX + e.measurePrefix(runes, c0)
			x1 := ox - e.ScrollX + e.measurePrefix(runes, c1)
			if l < selEnd.Line {
				x1 += e.MonoStep * 0.7
			}
			if x1 > x0 {
				rl.DrawRectangle(int32(x0), int32(ly), int32(x1-x0), int32(e.LineHeight), th.selectionBg)
			}
		}

		// Matching bracket highlight.
		if hasBracket {
			for _, bp := range []Pos{b1, b2} {
				if bp.Line == l && bp.Col < len(runes) {
					bx := ox - e.ScrollX + e.measurePrefix(runes, bp.Col)
					bw := e.MonoStep
					rl.DrawRectangle(int32(bx), int32(ly+1), int32(bw), int32(e.LineHeight-2), th.bracketBg)
					rl.DrawRectangleLines(int32(bx), int32(ly+1), int32(bw), int32(e.LineHeight-2), th.bracketBord)
				}
			}
		}

		// Syntax-highlighted spans.
		if l < len(e.Highlights) {
			var swatchCol rl.Color
			hasSwatch := false
			for _, sp := range e.Highlights[l] {
				if sp.Start >= sp.End || sp.End > len(runes) {
					continue
				}
				sx := ox - e.ScrollX + e.measurePrefix(runes, sp.Start)
				if sx > codeX+codeW {
					break
				}
				txt := string(runes[sp.Start:sp.End])
				col := th.tokenColor(sp.Kind)
				e.drawText(txt, sx, textY, e.FontSize, col)

				// Crisp color underline + right-edge swatch for #RGB/#RRGGBB/#RRGGBBAA literals.
				if sp.Kind == lang.HLColor && sp.HasColor {
					sc := rl.NewColor(
						uint8(clamp01(sp.Color[0])*255),
						uint8(clamp01(sp.Color[1])*255),
						uint8(clamp01(sp.Color[2])*255),
						255,
					)
					exSp := ox - e.ScrollX + e.measurePrefix(runes, sp.End)
					rl.DrawRectangle(int32(sx), int32(textY+e.FontSize+1), int32(exSp-sx), 3, sc)
					swatchCol = sc
					hasSwatch = true
				}
			}
			if hasSwatch {
				swX := codeX + codeW - 18
				swY := ly + (e.LineHeight-10)*0.5
				rl.DrawRectangle(int32(swX), int32(swY), 10, 10, swatchCol)
				rl.DrawRectangleLines(int32(swX), int32(swY), 10, 10, th.textDim)
			}
		}

		// Error column marker.
		if l == e.ErrLine {
			errCol := e.ErrCol
			if errCol < 0 {
				errCol = 0
			}
			if errCol > len(runes) {
				errCol = len(runes)
			}
			exMark := ox - e.ScrollX + e.measurePrefix(runes, errCol)
			wMark := e.MonoStep
			if wMark < 8 {
				wMark = 8
			}
			rl.DrawRectangle(int32(exMark), int32(ly+e.LineHeight-3), int32(wMark*2), 3, th.errRed)
		}

		// Blinking cursor caret.
		if l == e.Buf.Cursor.Line && math.Mod(float64(e.BlinkTimer), 1.0) < 0.56 {
			cx := ox - e.ScrollX + e.measurePrefix(runes, e.Buf.Cursor.Col)
			rl.DrawRectangle(int32(cx), int32(ly+2), 2, int32(e.LineHeight-4), th.cursor)
		}
	}
	rl.EndScissorMode()

	// 3. Scrollbars.
	maxX, maxY := e.maxScroll(sw, sh)
	trackX := ex + ew - scrollBarSize
	rl.DrawRectangle(int32(trackX), int32(ey), int32(scrollBarSize), int32(eh), th.scrollTrack)
	if maxY > 0 {
		trackH := eh - scrollBarSize
		contentH := float32(e.Buf.LineCount())*e.LineHeight + 36
		thumbH := trackH * (eh / contentH)
		if thumbH < 24 {
			thumbH = 24
		}
		thumbY := ey + (e.ScrollY/maxY)*(trackH-thumbH)
		rl.DrawRectangle(int32(trackX+2), int32(thumbY), int32(scrollBarSize-4), int32(thumbH), th.scrollThumb)
	}

	hTrackY := ey + eh - scrollBarSize
	rl.DrawRectangle(int32(codeX), int32(hTrackY), int32(codeW), int32(scrollBarSize), th.scrollTrack)
	if maxX > 0 {
		thumbW := codeW * (codeW / (codeW + maxX))
		if thumbW < 28 {
			thumbW = 28
		}
		thumbX := codeX + (e.ScrollX/maxX)*(codeW-thumbW)
		rl.DrawRectangle(int32(thumbX), int32(hTrackY+2), int32(thumbW), int32(scrollBarSize-4), th.scrollThumb)
	}
}

func (e *Editor) drawStatusBar(sw, sh float32) {
	th := vividTheme
	y := sh - statusBarHeight
	rl.DrawRectangle(0, int32(y), int32(sw), int32(statusBarHeight), th.barBg)
	rl.DrawLine(0, int32(y), int32(sw), int32(y), th.gutterBorder)

	leftMsg := e.Summary
	leftCol := th.okGreen
	if e.ExtModified {
		leftMsg = "File changed on disk - press F5 to reload"
		leftCol = th.warnAmber
	} else if e.BannerTimer > 0 && e.BannerMsg != "" {
		leftMsg = e.BannerMsg
		leftCol = th.accent
	} else if !e.CompileOK && e.CompileErr != "" {
		leftMsg = strings.ReplaceAll(e.CompileErr, "\n", " ")
		leftCol = th.errRed
	} else if e.Warnings > 0 {
		leftMsg = fmt.Sprintf("%s  [%d warning(s)]", e.Summary, e.Warnings)
		leftCol = th.warnAmber
	}

	rightInfo := fmt.Sprintf("Ln %d, Col %d   %dpx   MAC   F6 Preview   Ctrl+S Save",
		e.Buf.Cursor.Line+1, e.Buf.Cursor.Col+1, int(e.FontSize))
	rw := rl.MeasureTextEx(e.Font, rightInfo, 12, fontSpacing).X
	maxLeftW := sw - rw - 36
	if maxLeftW < 60 {
		maxLeftW = 60
	}
	for len(leftMsg) > 4 && rl.MeasureTextEx(e.Font, leftMsg, 12, fontSpacing).X > maxLeftW {
		leftMsg = leftMsg[:len(leftMsg)-4] + "..."
	}
	e.drawText(leftMsg, 12, y+7, 12, leftCol)
	e.drawText(rightInfo, sw-rw-12, y+7, 12, th.textDim)
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
