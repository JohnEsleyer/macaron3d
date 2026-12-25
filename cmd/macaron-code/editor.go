package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/lang"
	"macaron/pkg/mesh"
)

const (
	topBarHeight    = float32(38)
	statusBarHeight = float32(26)
	sidebarWidthDef = float32(210)
	scrollBarSize   = float32(10)
	minFontSize     = float32(12)
	maxFontSize     = float32(28)
	defFontSize     = float32(16)
	fontSpacing     = float32(0.5)
	repeatDelay     = float32(0.40)
	repeatInterval  = float32(0.032)
)

type keyRepeatState struct {
	key   int32
	timer float32
	fired bool
}

type toolbarBtn struct {
	id     string
	label  string
	x, y   float32
	w, h   float32
	accent bool
}

type sidebarRow struct {
	isDir    bool
	name     string
	relPath  string
	depth    int
	expanded bool
}

type dirTreeNode struct {
	name    string
	relPath string
	dirs    []*dirTreeNode
	files   []string // relative slash paths
}

// Editor holds all UI, highlighting, diagnostic, and file state for macaron-code.
type Editor struct {
	ProjectRoot   string
	FilePath      string
	Files         []string
	SidebarRows   []sidebarRow
	CollapsedDirs map[string]bool
	SidebarScroll float32

	Buf           *Buffer
	Highlights    [][]lang.HighlightSpan
	HLVersion     int
	ShowSidebar   bool
	SidebarWidth  float32
	Font          rl.Font
	HasCustomFont bool
	FontSize      float32
	MonoStep      float32
	LineHeight    float32

	ScrollX     float32
	ScrollY     float32
	DragSelect  bool
	DragScrollV bool
	DragGrabY   float32
	LastClickT  float64
	LastClickP  Pos
	BlinkTimer  float32

	// Diagnostics from live .mac compilation.
	CompileDirty bool
	CompileTimer float32
	CompileOK    bool
	CompileErr   string
	ErrLine      int // -1 if none
	ErrCol       int // -1 if none
	Summary      string
	Warnings     int
	LastBuildMs  float64

	BannerMsg   string
	BannerTimer float32

	LastDiskMod  time.Time
	LastDiskSize int64
	PollTimer    float32
	ExtModified  bool

	repeats map[int32]*keyRepeatState
}

func NewEditor(projectRoot, filePath string) *Editor {
	e := &Editor{
		ProjectRoot:   projectRoot,
		FilePath:      filePath,
		CollapsedDirs: make(map[string]bool),
		Buf:           NewBuffer(),
		HLVersion:     -1,
		ShowSidebar:   true,
		SidebarWidth:  sidebarWidthDef,
		FontSize:      defFontSize,
		ErrLine:       -1,
		ErrCol:        -1,
		repeats:       make(map[int32]*keyRepeatState),
	}
	e.loadFont()
	e.recomputeMetrics()
	e.refreshFileList()
	e.loadCurrentFile(true)
	return e
}

func (e *Editor) Close() {
	if e.HasCustomFont && e.Font.Texture.ID != 0 {
		rl.UnloadFont(e.Font)
		e.HasCustomFont = false
	}
}

var monoFontCandidates = []string{
	"/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Regular.ttf",
	"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
	"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
	"/usr/share/fonts/truetype/ubuntu/UbuntuMono-R.ttf",
	"/usr/share/fonts/truetype/noto/NotoSansMono-Regular.ttf",
	"/usr/share/fonts/truetype/freefont/FreeMono.ttf",
	"/usr/share/fonts/TTF/JetBrainsMono-Regular.ttf",
	"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
	"/System/Library/Fonts/Menlo.ttc",
	"/System/Library/Fonts/Monaco.ttf",
	"C:\\Windows\\Fonts\\consola.ttf",
}

func (e *Editor) loadFont() {
	for _, p := range monoFontCandidates {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		f := rl.LoadFontEx(p, 48, nil, 0)
		if f.Texture.ID != 0 && f.BaseSize > 0 {
			rl.GenTextureMipmaps(&f.Texture)
			rl.SetTextureFilter(f.Texture, rl.FilterTrilinear)
			e.Font = f
			e.HasCustomFont = true
			return
		}
	}
	e.Font = rl.GetFontDefault()
	e.HasCustomFont = false
}

func (e *Editor) recomputeMetrics() {
	// Derive exact advance step from 10 monospace glyphs so caret, selections,
	// and token spans align identically without cumulative drift.
	w10 := rl.MeasureTextEx(e.Font, "MMMMMMMMMM", e.FontSize, fontSpacing).X
	e.MonoStep = (w10 + fontSpacing) / 10.0
	if e.MonoStep < 4 {
		e.MonoStep = e.FontSize * 0.6
	}
	e.LineHeight = e.FontSize * 1.45
}

func (e *Editor) setFontSize(size float32) {
	if size < minFontSize {
		size = minFontSize
	}
	if size > maxFontSize {
		size = maxFontSize
	}
	e.FontSize = size
	e.recomputeMetrics()
}

func (e *Editor) refreshFileList() {
	e.Files = nil
	if e.ProjectRoot == "" {
		e.rebuildSidebarRows()
		return
	}
	var macFiles []string
	var otherFiles []string
	_ = filepath.WalkDir(e.ProjectRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if path != e.ProjectRoot && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(e.ProjectRoot, path)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(rel))
		switch {
		case ext == ".mac":
			macFiles = append(macFiles, rel)
		case rel == "macaron.json":
			otherFiles = append(otherFiles, rel)
		}
		return nil
	})
	sort.Strings(macFiles)
	sort.Strings(otherFiles)
	e.Files = append(macFiles, otherFiles...)
	e.rebuildSidebarRows()
}

func (e *Editor) rebuildSidebarRows() {
	if e.CollapsedDirs == nil {
		e.CollapsedDirs = make(map[string]bool)
	}
	root := &dirTreeNode{}
	dirMap := map[string]*dirTreeNode{"": root}

	var getDir func(relDir string) *dirTreeNode
	getDir = func(relDir string) *dirTreeNode {
		if n, ok := dirMap[relDir]; ok {
			return n
		}
		parentDir := filepath.ToSlash(filepath.Dir(relDir))
		if parentDir == "." {
			parentDir = ""
		}
		parent := getDir(parentDir)
		n := &dirTreeNode{name: filepath.Base(relDir), relPath: relDir}
		parent.dirs = append(parent.dirs, n)
		dirMap[relDir] = n
		return n
	}

	for _, rel := range e.Files {
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = ""
		}
		node := getDir(dir)
		node.files = append(node.files, rel)
	}

	var rows []sidebarRow
	var flatten func(n *dirTreeNode, depth int)
	flatten = func(n *dirTreeNode, depth int) {
		sort.Slice(n.dirs, func(i, j int) bool {
			return strings.ToLower(n.dirs[i].name) < strings.ToLower(n.dirs[j].name)
		})
		sort.Slice(n.files, func(i, j int) bool {
			return strings.ToLower(filepath.Base(n.files[i])) < strings.ToLower(filepath.Base(n.files[j]))
		})
		for _, d := range n.dirs {
			expanded := !e.CollapsedDirs[d.relPath]
			rows = append(rows, sidebarRow{
				isDir:    true,
				name:     d.name,
				relPath:  d.relPath,
				depth:    depth,
				expanded: expanded,
			})
			if expanded {
				flatten(d, depth+1)
			}
		}
		for _, f := range n.files {
			rows = append(rows, sidebarRow{
				isDir:   false,
				name:    filepath.Base(f),
				relPath: f,
				depth:   depth,
			})
		}
	}
	flatten(root, 0)
	e.SidebarRows = rows
}

func (e *Editor) toggleDir(relPath string) {
	if e.CollapsedDirs == nil {
		e.CollapsedDirs = make(map[string]bool)
	}
	e.CollapsedDirs[relPath] = !e.CollapsedDirs[relPath]
	e.rebuildSidebarRows()
}

func (e *Editor) sidebarToggleRect() (x, y, w, h float32) {
	if e.ShowSidebar {
		return e.SidebarWidth - 28, topBarHeight + 3, 22, 20
	}
	return 0, topBarHeight + 6, 18, 28
}

func (e *Editor) sidebarScrollMax(sh float32) float32 {
	rowH := float32(24)
	viewH := sh - topBarHeight - statusBarHeight - 32
	contentH := float32(len(e.SidebarRows))*rowH + 8
	if contentH > viewH {
		return contentH - viewH
	}
	return 0
}

func (e *Editor) loadCurrentFile(quiet bool) {
	if err := e.Buf.LoadFile(e.FilePath); err != nil {
		if os.IsNotExist(err) {
			e.Buf.LoadString("// New Macaron scene\nscene \"Untitled\" {\n    grid: true\n    bg: #12151c\n}\n\nobj \"Box\" = box(1, 1, 1) {\n    at: [0, 0.5, 0]\n    color: #4be8ff\n}\n")
			e.Buf.Dirty = true
			e.showBanner("New file (Ctrl+S to create " + filepath.Base(e.FilePath) + ")")
		} else {
			e.showBanner("Open failed: " + err.Error())
		}
	} else if !quiet {
		e.showBanner("Reloaded " + filepath.Base(e.FilePath))
	}
	e.recordDiskStat()
	e.ExtModified = false
	e.ScrollX = 0
	e.ScrollY = 0
	e.ensureHighlights()
	e.runCheck()
	e.updateWindowTitle()
}

func (e *Editor) openFile(path string) {
	if path == e.FilePath {
		return
	}
	if e.Buf.Dirty {
		if err := e.Buf.SaveFile(e.FilePath); err == nil {
			e.recordDiskStat()
		}
	}
	e.FilePath = path
	e.loadCurrentFile(false)
}

func (e *Editor) saveFile() {
	if err := os.MkdirAll(filepath.Dir(e.FilePath), 0755); err != nil {
		e.showBanner("Save failed: " + err.Error())
		return
	}
	if err := e.Buf.SaveFile(e.FilePath); err != nil {
		e.showBanner("Save failed: " + err.Error())
		return
	}
	e.recordDiskStat()
	e.ExtModified = false
	e.refreshFileList()
	e.runCheck()
	e.updateWindowTitle()
	e.showBanner("Saved " + filepath.Base(e.FilePath))
}

func (e *Editor) recordDiskStat() {
	if st, err := os.Stat(e.FilePath); err == nil {
		e.LastDiskMod = st.ModTime()
		e.LastDiskSize = st.Size()
	}
}

func (e *Editor) updateWindowTitle() {
	prefix := ""
	if e.Buf.Dirty {
		prefix = "* "
	}
	rl.SetWindowTitle(fmt.Sprintf("%s%s - Macaron Code", prefix, filepath.Base(e.FilePath)))
}

func (e *Editor) showBanner(msg string) {
	e.BannerMsg = msg
	e.BannerTimer = 2.6
}

func (e *Editor) ensureHighlights() {
	if e.HLVersion == e.Buf.Version() {
		return
	}
	e.Highlights = lang.HighlightLines(e.Buf.Lines)
	e.HLVersion = e.Buf.Version()
}

func (e *Editor) runCheck() {
	e.CompileDirty = false
	if !strings.HasSuffix(strings.ToLower(e.FilePath), ".mac") {
		e.CompileOK = true
		e.CompileErr = ""
		e.ErrLine = -1
		e.ErrCol = -1
		e.Warnings = 0
		e.Summary = filepath.Base(e.FilePath)
		return
	}

	start := time.Now()
	res, err := lang.CompileWithDir(e.Buf.Text(), filepath.Dir(e.FilePath))
	e.LastBuildMs = float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		e.CompileOK = false
		e.CompileErr = err.Error()
		e.ErrLine, e.ErrCol, _ = parseErrorLocation(e.CompileErr)
		e.Warnings = 0
		e.Summary = ""
		return
	}

	verts, faces := 0, 0
	for _, o := range res.Objects {
		verts += len(o.Mesh.Vertices)
		faces += len(o.Mesh.Faces)
	}
	warns := 0
	for _, r := range res.Rigs {
		warns += len(r.Validate())
	}
	warns += len(mesh.ValidateRigBindings(res.Objects, res.Rigs))

	e.CompileOK = true
	e.CompileErr = ""
	e.ErrLine = -1
	e.ErrCol = -1
	e.Warnings = warns
	e.Summary = fmt.Sprintf("OK  %q: %d objs, %d verts, %d faces, %d rigs, %d anims (%.1fms)",
		res.SceneName, len(res.Objects), verts, faces, len(res.Rigs), len(res.Anims), e.LastBuildMs)
}

func parseErrorLocation(msg string) (line, col int, clean string) {
	line, col, clean = -1, -1, msg
	parts := strings.SplitN(msg, ":", 3)
	if len(parts) < 2 {
		return
	}
	ln, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err1 != nil || ln <= 0 {
		return
	}
	line = ln - 1
	if len(parts) >= 3 {
		if cl, err2 := strconv.Atoi(strings.TrimSpace(parts[1])); err2 == nil && cl > 0 {
			col = cl - 1
			clean = strings.TrimSpace(parts[2])
			return
		}
		clean = strings.TrimSpace(parts[1] + ":" + parts[2])
		return
	}
	clean = strings.TrimSpace(parts[1])
	return
}

func (e *Editor) launchViewer() {
	if e.Buf.Dirty {
		e.saveFile()
	}
	name := "macaron-view"
	if exe, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(sibling); err == nil {
			name = sibling
		}
	}
	target := e.FilePath
	if filepath.Base(e.FilePath) == "scene.mac" {
		target = e.ProjectRoot
	}
	cmd := exec.Command(name, target)
	if err := cmd.Start(); err != nil {
		e.showBanner("Failed to launch macaron-view: " + err.Error())
		return
	}
	go func() { _ = cmd.Wait() }()
	e.showBanner("Launched macaron-view")
}

// Layout helpers shared by input handling and rendering.
func (e *Editor) sidebarW() float32 {
	if !e.ShowSidebar {
		return 0
	}
	return e.SidebarWidth
}

func (e *Editor) gutterW() float32 {
	digits := len(strconv.Itoa(e.Buf.LineCount()))
	if digits < 3 {
		digits = 3
	}
	return float32(digits+2)*e.MonoStep + 14
}

func (e *Editor) editorRect(sw, sh float32) (x, y, w, h float32) {
	sx := e.sidebarW()
	return sx, topBarHeight, sw - sx, sh - topBarHeight - statusBarHeight
}

func (e *Editor) codeOrigin(sw float32) (x, y float32) {
	return e.sidebarW() + e.gutterW() + 10, topBarHeight + 8
}

func (e *Editor) toolbarButtons(sw float32) []toolbarBtn {
	y := float32(6)
	h := float32(26)
	x := float32(12) + 28 + 190
	// Compact buttons kept clear of the right-side status pill.
	btns := []toolbarBtn{
		{id: "files", label: "Files", x: x, y: y, w: 54, h: h},
		{id: "save", label: "Save", x: x + 60, y: y, w: 52, h: h, accent: true},
		{id: "reload", label: "Reload", x: x + 118, y: y, w: 62, h: h},
		{id: "check", label: "Check", x: x + 186, y: y, w: 56, h: h},
		{id: "preview", label: "Preview", x: x + 248, y: y, w: 68, h: h},
		{id: "zoom_out", label: "-", x: x + 324, y: y, w: 28, h: h},
		{id: "zoom_in", label: "+", x: x + 356, y: y, w: 28, h: h},
	}
	if sw < 680 {
		// Hide buttons that would collide with the right status pill.
		var kept []toolbarBtn
		for _, b := range btns {
			if b.x+b.w < sw-120 {
				kept = append(kept, b)
			}
		}
		return kept
	}
	return btns
}

func (e *Editor) measurePrefix(runes []rune, col int) float32 {
	if col <= 0 {
		return 0
	}
	if col > len(runes) {
		col = len(runes)
	}
	if e.HasCustomFont {
		return float32(col) * e.MonoStep
	}
	return rl.MeasureTextEx(e.Font, string(runes[:col]), e.FontSize, fontSpacing).X + fontSpacing
}

func (e *Editor) screenToPos(mx, my, sw float32) Pos {
	ox, oy := e.codeOrigin(sw)
	line := int((my - oy + e.ScrollY) / e.LineHeight)
	if line < 0 {
		line = 0
	}
	if line >= e.Buf.LineCount() {
		line = e.Buf.LineCount() - 1
	}
	r := e.Buf.lineRunes(line)
	relX := mx - ox + e.ScrollX
	if relX <= 0 {
		return Pos{Line: line, Col: 0}
	}
	if e.HasCustomFont {
		col := int((relX + e.MonoStep*0.5) / e.MonoStep)
		if col > len(r) {
			col = len(r)
		}
		return Pos{Line: line, Col: col}
	}
	bestCol := len(r)
	for c := 0; c <= len(r); c++ {
		if e.measurePrefix(r, c) >= relX {
			bestCol = c
			if c > 0 {
				prev := e.measurePrefix(r, c-1)
				curr := e.measurePrefix(r, c)
				if relX-prev < curr-relX {
					bestCol = c - 1
				}
			}
			break
		}
	}
	return Pos{Line: line, Col: bestCol}
}

func (e *Editor) maxScroll(sw, sh float32) (maxX, maxY float32) {
	_, _, ew, eh := e.editorRect(sw, sh)
	contentH := float32(e.Buf.LineCount())*e.LineHeight + 36
	if contentH > eh {
		maxY = contentH - eh
	}
	maxCols := 0
	for _, line := range e.Buf.Lines {
		if l := len([]rune(line)); l > maxCols {
			maxCols = l
		}
	}
	contentW := float32(maxCols)*e.MonoStep + 120
	viewW := ew - e.gutterW() - scrollBarSize - 10
	if contentW > viewW {
		maxX = contentW - viewW
	}
	return maxX, maxY
}

func (e *Editor) clampScroll(sw, sh float32) {
	maxX, maxY := e.maxScroll(sw, sh)
	if e.ScrollX < 0 {
		e.ScrollX = 0
	}
	if e.ScrollX > maxX {
		e.ScrollX = maxX
	}
	if e.ScrollY < 0 {
		e.ScrollY = 0
	}
	if e.ScrollY > maxY {
		e.ScrollY = maxY
	}
}

func (e *Editor) ensureCursorVisible(sw, sh float32) {
	_, _, ew, eh := e.editorRect(sw, sh)
	viewH := eh - 16 - scrollBarSize
	viewW := ew - e.gutterW() - 28 - scrollBarSize

	cy := float32(e.Buf.Cursor.Line) * e.LineHeight
	if cy < e.ScrollY {
		e.ScrollY = cy
	} else if cy+e.LineHeight > e.ScrollY+viewH {
		e.ScrollY = cy + e.LineHeight - viewH
	}

	cx := e.measurePrefix(e.Buf.lineRunes(e.Buf.Cursor.Line), e.Buf.Cursor.Col)
	if cx < e.ScrollX {
		e.ScrollX = cx
	} else if cx+e.MonoStep > e.ScrollX+viewW {
		e.ScrollX = cx + e.MonoStep - viewW
	}
	e.clampScroll(sw, sh)
}

func (e *Editor) keyTriggered(key int32, dt float32) bool {
	if rl.IsKeyPressed(key) {
		e.repeats[key] = &keyRepeatState{key: key, timer: repeatDelay}
		return true
	}
	if rl.IsKeyDown(key) {
		st, ok := e.repeats[key]
		if !ok {
			e.repeats[key] = &keyRepeatState{key: key, timer: repeatDelay}
			return false
		}
		st.timer -= dt
		if st.timer <= 0 {
			st.timer = repeatInterval
			st.fired = true
			return true
		}
		return false
	}
	delete(e.repeats, key)
	return false
}

func (e *Editor) Update(dt float32) {
	sw := float32(rl.GetScreenWidth())
	sh := float32(rl.GetScreenHeight())
	e.BlinkTimer += dt
	if e.BannerTimer > 0 {
		e.BannerTimer -= dt
	}

	// Poll for external file edits.
	e.PollTimer += dt
	if e.PollTimer >= 0.5 {
		e.PollTimer = 0
		if st, err := os.Stat(e.FilePath); err == nil {
			if !st.ModTime().Equal(e.LastDiskMod) || st.Size() != e.LastDiskSize {
				if !e.Buf.Dirty {
					e.loadCurrentFile(true)
					e.showBanner("File reloaded from disk")
				} else {
					e.ExtModified = true
				}
			}
		}
	}

	prevVer := e.Buf.Version()
	prevDirty := e.Buf.Dirty
	moved := false

	e.handleMouse(sw, sh)
	moved = e.handleKeyboard(dt, sw, sh) || moved

	if e.Buf.Version() != prevVer {
		e.ensureHighlights()
		e.CompileDirty = true
		e.CompileTimer = 0.22
		e.BlinkTimer = 0
		moved = true
	}
	if e.Buf.Dirty != prevDirty {
		e.updateWindowTitle()
	}
	if moved {
		e.ensureCursorVisible(sw, sh)
	}

	if e.CompileDirty {
		e.CompileTimer -= dt
		if e.CompileTimer <= 0 {
			e.runCheck()
		}
	}
}

func (e *Editor) handleMouse(sw, sh float32) {
	mp := rl.GetMousePosition()
	ex, ey, ew, eh := e.editorRect(sw, sh)
	inCode := mp.X >= ex+e.gutterW() && mp.X < ex+ew-scrollBarSize && mp.Y >= ey && mp.Y < ey+eh-scrollBarSize
	inSidebar := e.ShowSidebar && mp.X >= 0 && mp.X < e.SidebarWidth && mp.Y >= topBarHeight && mp.Y < sh-statusBarHeight

	// Cursor hint.
	if inCode {
		rl.SetMouseCursor(rl.MouseCursorIBeam)
	} else {
		rl.SetMouseCursor(rl.MouseCursorDefault)
	}

	// Mouse wheel scrolling inside sidebar directory tree.
	if wheel := rl.GetMouseWheelMove(); wheel != 0 && inSidebar {
		e.SidebarScroll -= wheel * 48
		maxSB := e.sidebarScrollMax(sh)
		if e.SidebarScroll < 0 {
			e.SidebarScroll = 0
		}
		if e.SidebarScroll > maxSB {
			e.SidebarScroll = maxSB
		}
		return
	}

	// Mouse wheel scrolling inside editor.
	if wheel := rl.GetMouseWheelMove(); wheel != 0 && mp.X >= ex && mp.Y >= ey && mp.Y < ey+eh {
		shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
		if shift {
			e.ScrollX -= wheel * e.MonoStep * 6
		} else {
			e.ScrollY -= wheel * e.LineHeight * 3
		}
		e.clampScroll(sw, sh)
	}

	// Scrollbar vertical thumb dragging.
	_, maxY := e.maxScroll(sw, sh)
	trackX := ex + ew - scrollBarSize
	trackY := ey
	trackH := eh - scrollBarSize
	if maxY > 0 {
		contentH := float32(e.Buf.LineCount())*e.LineHeight + 36
		thumbH := trackH * (eh / contentH)
		if thumbH < 24 {
			thumbH = 24
		}
		thumbY := trackY + (e.ScrollY/maxY)*(trackH-thumbH)

		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && mp.X >= trackX && mp.X <= trackX+scrollBarSize && mp.Y >= trackY && mp.Y <= trackY+trackH {
			if mp.Y >= thumbY && mp.Y <= thumbY+thumbH {
				e.DragScrollV = true
				e.DragGrabY = mp.Y - thumbY
			} else {
				ratio := (mp.Y - trackY - thumbH*0.5) / (trackH - thumbH)
				e.ScrollY = ratio * maxY
				e.clampScroll(sw, sh)
			}
			return
		}
		if e.DragScrollV {
			if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
				denom := trackH - thumbH
				if denom > 0 {
					e.ScrollY = ((mp.Y - trackY - e.DragGrabY) / denom) * maxY
					e.clampScroll(sw, sh)
				}
				return
			}
			e.DragScrollV = false
		}
	} else {
		e.DragScrollV = false
	}

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		// Toolbar buttons.
		if mp.Y < topBarHeight {
			for _, b := range e.toolbarButtons(sw) {
				if mp.X >= b.x && mp.X <= b.x+b.w && mp.Y >= b.y && mp.Y <= b.y+b.h {
					e.handleToolbarAction(b.id)
					return
				}
			}
			return
		}

		// Sidebar collapse/expand toggle button ('<' inside header, '>' tab when collapsed).
		tx, ty, tw, th := e.sidebarToggleRect()
		if mp.X >= tx && mp.X <= tx+tw && mp.Y >= ty && mp.Y <= ty+th {
			e.ShowSidebar = !e.ShowSidebar
			return
		}

		// Sidebar directory tree row click.
		if inSidebar {
			listTop := topBarHeight + 30
			if mp.Y >= listTop {
				rowH := float32(24)
				idx := int((mp.Y - listTop + e.SidebarScroll) / rowH)
				if idx >= 0 && idx < len(e.SidebarRows) {
					row := e.SidebarRows[idx]
					if row.isDir {
						e.toggleDir(row.relPath)
						maxSB := e.sidebarScrollMax(sh)
						if e.SidebarScroll > maxSB {
							e.SidebarScroll = maxSB
						}
					} else {
						e.openFile(filepath.Join(e.ProjectRoot, filepath.FromSlash(row.relPath)))
					}
				}
			}
			return
		}

		// Click inside editor text.
		if inCode {
			p := e.screenToPos(mp.X, mp.Y, sw)
			shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
			now := rl.GetTime()
			if !shift && now-e.LastClickT < 0.32 && p == e.LastClickP {
				e.Buf.SelectWordAt(p)
				e.DragSelect = false
			} else {
				e.Buf.SetCursor(p, shift)
				e.DragSelect = true
			}
			e.LastClickT = now
			e.LastClickP = p
			e.BlinkTimer = 0
		}
	}

	if e.DragSelect {
		if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			p := e.screenToPos(mp.X, mp.Y, sw)
			e.Buf.SetCursor(p, true)
			e.ensureCursorVisible(sw, sh)
		} else {
			e.DragSelect = false
		}
	}
	if rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		e.DragSelect = false
		e.DragScrollV = false
	}
}

func (e *Editor) handleToolbarAction(id string) {
	switch id {
	case "files":
		e.ShowSidebar = !e.ShowSidebar
	case "save":
		e.saveFile()
	case "reload":
		e.loadCurrentFile(false)
	case "check":
		e.runCheck()
		if e.CompileOK {
			e.showBanner("Check OK")
		} else {
			e.showBanner("Check found an error")
		}
	case "preview":
		e.launchViewer()
	case "zoom_out":
		e.setFontSize(e.FontSize - 1)
	case "zoom_in":
		e.setFontSize(e.FontSize + 1)
	}
}

func (e *Editor) handleKeyboard(dt, sw, sh float32) bool {
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	alt := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)
	moved := false

	// Function keys.
	if rl.IsKeyPressed(rl.KeyF5) {
		e.loadCurrentFile(false)
		return true
	}
	if rl.IsKeyPressed(rl.KeyF6) {
		e.launchViewer()
		return false
	}

	// Ctrl shortcuts.
	if ctrl && !alt {
		switch {
		case rl.IsKeyPressed(rl.KeyS):
			e.saveFile()
			return false
		case rl.IsKeyPressed(rl.KeyR):
			e.loadCurrentFile(false)
			return true
		case rl.IsKeyPressed(rl.KeyP):
			e.launchViewer()
			return false
		case rl.IsKeyPressed(rl.KeyB):
			e.ShowSidebar = !e.ShowSidebar
			return false
		case rl.IsKeyPressed(rl.KeyA):
			e.Buf.SelectAll()
			return false
		case rl.IsKeyPressed(rl.KeyC):
			if sel := e.Buf.SelectedText(); sel != "" {
				rl.SetClipboardText(sel)
				e.showBanner("Copied selection")
			}
			return false
		case rl.IsKeyPressed(rl.KeyX):
			if sel := e.Buf.SelectedText(); sel != "" {
				rl.SetClipboardText(sel)
				e.Buf.DeleteSelection()
				return true
			}
			return false
		case rl.IsKeyPressed(rl.KeyV):
			if txt := rl.GetClipboardText(); txt != "" {
				e.Buf.InsertText(txt)
				return true
			}
			return false
		case rl.IsKeyPressed(rl.KeyZ):
			if shift {
				e.Buf.Redo()
			} else {
				e.Buf.Undo()
			}
			return true
		case rl.IsKeyPressed(rl.KeyY):
			e.Buf.Redo()
			return true
		case rl.IsKeyPressed(rl.KeyD):
			e.Buf.DuplicateLine()
			return true
		case rl.IsKeyPressed(rl.KeySlash):
			e.Buf.ToggleLineComment()
			return true
		case rl.IsKeyPressed(rl.KeyEqual), rl.IsKeyPressed(rl.KeyKpAdd):
			e.setFontSize(e.FontSize + 1)
			return true
		case rl.IsKeyPressed(rl.KeyMinus), rl.IsKeyPressed(rl.KeyKpSubtract):
			e.setFontSize(e.FontSize - 1)
			return true
		case rl.IsKeyPressed(rl.KeyZero), rl.IsKeyPressed(rl.KeyKp0):
			e.setFontSize(defFontSize)
			return true
		}
	}

	// Navigation & editing keys with smooth repeat.
	_, _, _, eh := e.editorRect(sw, sh)
	pageLines := int(eh/e.LineHeight) - 2
	if pageLines < 5 {
		pageLines = 5
	}

	if e.keyTriggered(rl.KeyLeft, dt) {
		e.Buf.MoveLeft(shift, ctrl)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyRight, dt) {
		e.Buf.MoveRight(shift, ctrl)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyUp, dt) {
		e.Buf.MoveUp(shift)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyDown, dt) {
		e.Buf.MoveDown(shift)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyHome, dt) {
		e.Buf.MoveHome(shift, ctrl)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyEnd, dt) {
		e.Buf.MoveEnd(shift, ctrl)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyPageUp, dt) {
		e.Buf.MovePage(-pageLines, shift)
		e.BlinkTimer = 0
		moved = true
	}
	if e.keyTriggered(rl.KeyPageDown, dt) {
		e.Buf.MovePage(pageLines, shift)
		e.BlinkTimer = 0
		moved = true
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		e.Buf.ClearSelection()
	}

	if e.keyTriggered(rl.KeyBackspace, dt) {
		if ctrl {
			e.Buf.DeleteWordBack()
		} else {
			e.Buf.Backspace()
		}
		moved = true
	}
	if e.keyTriggered(rl.KeyDelete, dt) {
		if ctrl {
			e.Buf.DeleteWordForward()
		} else {
			e.Buf.Delete()
		}
		moved = true
	}
	if e.keyTriggered(rl.KeyEnter, dt) || e.keyTriggered(rl.KeyKpEnter, dt) {
		e.Buf.InsertNewline()
		moved = true
	}
	if e.keyTriggered(rl.KeyTab, dt) {
		if shift {
			e.Buf.UnindentSelection()
		} else {
			e.Buf.IndentSelection()
		}
		moved = true
	}

	// Printable character input (skip while Ctrl is held).
	if !ctrl {
		for {
			ch := rl.GetCharPressed()
			if ch == 0 {
				break
			}
			if ch >= 32 {
				e.Buf.InsertChar(rune(ch))
				moved = true
			}
		}
	} else {
		// Drain char queue so Ctrl+key combos don't leave stray characters.
		for rl.GetCharPressed() != 0 {
		}
	}

	return moved
}
