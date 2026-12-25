package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/camera"
	"macaron/pkg/io"
	"macaron/pkg/lang"
	"macaron/pkg/mesh"
	"macaron/pkg/project"
	"macaron/pkg/render"
)

type ToolKind int

const (
	ToolBrush ToolKind = iota
	ToolPencil
	ToolEraser
	ToolFill
	ToolFaceFill
	ToolLine
	ToolRect
	ToolRectFill
	ToolCircle
	ToolCircleFill
	ToolPicker
	ToolSelectFace
)

func (t ToolKind) Label() string {
	switch t {
	case ToolBrush:
		return "Brush"
	case ToolPencil:
		return "Pencil"
	case ToolEraser:
		return "Eraser"
	case ToolFill:
		return "Bucket"
	case ToolFaceFill:
		return "FaceFill"
	case ToolLine:
		return "Line"
	case ToolRect:
		return "Rect"
	case ToolRectFill:
		return "FRect"
	case ToolCircle:
		return "Circle"
	case ToolCircleFill:
		return "FCircle"
	case ToolPicker:
		return "Pick"
	case ToolSelectFace:
		return "SelFace"
	default:
		return "Brush"
	}
}

var resolutionPresets = []int{16, 32, 64, 128, 256, 512, 1024}

var defaultPalette = []color.NRGBA{
	{255, 255, 255, 255}, {210, 218, 226, 255}, {120, 130, 145, 255}, {43, 48, 58, 255}, {14, 16, 22, 255}, {0, 0, 0, 255},
	{255, 85, 85, 255}, {235, 64, 52, 255}, {255, 143, 171, 255}, {255, 184, 108, 255}, {255, 214, 102, 255}, {241, 250, 140, 255},
	{166, 226, 46, 255}, {22, 184, 72, 255}, {46, 204, 113, 255}, {59, 232, 255, 255}, {59, 123, 224, 255}, {122, 162, 247, 255},
	{189, 147, 249, 255}, {155, 77, 202, 255}, {124, 74, 38, 255}, {176, 122, 74, 255}, {244, 190, 150, 255}, {255, 121, 198, 255},
}

type objTexState struct {
	canvas    *PaintCanvas
	gpuTex    rl.Texture2D
	hasGPU    bool
	gpuVer    int
	pixelArt  bool
	savedPath string // project-relative path under textures/
}

// UVApp holds all state for the macaron-uv material, UV & pixel texture editor.
type UVApp struct {
	ProjectRoot string
	SourcePath  string
	Proj        *project.Project

	Objects  []mesh.Object
	Rigs     []mesh.Skeleton
	Anims    []mesh.AnimationClip
	ActiveID int

	SelectedFaces map[int]bool // face indices on active object
	HoveredFace   int
	HoveredUV     rl.Vector2
	HasHoverUV    bool

	TexStates map[int]*objTexState // keyed by Object.ID
	AvailTex  []string
	TexMenu   bool

	// 3D viewport state.
	Cam       camera.Viewport
	RT        rl.RenderTexture2D
	RTW, RTH  int32
	Lighting  render.WorldLighting
	Wireframe bool
	ShowGrid  bool

	// 2D UV Canvas state.
	ShowCanvas   bool
	CanvasZoom   float32
	CanvasPanX   float32
	CanvasPanY   float32
	ShowUVWire   bool
	ShowPxGrid   bool
	ClipToFace   bool
	DefaultRes   int
	NearestScale bool

	// Drawing tool state.
	Tool        ToolKind
	BrushSize   int
	BrushHard   bool
	Opacity     float32
	Tolerance   int
	MirrorX     bool
	MirrorY     bool
	PaintColor  color.NRGBA
	RecentCols  []color.NRGBA
	Hue, Sat, V float32 // HSV backing active color picker

	// Active stroke state.
	Painting2D  bool
	Painting3D  bool
	Panning2D   bool
	LastPxX     int
	LastPxY     int
	ShapeStartX int
	ShapeStartY int
	ShapeCurX   int
	ShapeCurY   int
	HasShape    bool
	DragSV      bool
	DragHue     bool
	DragSlider  string

	// Smooth UI font & embedded textures.
	Font          rl.Font
	HasCustomFont bool
	EmbeddedTex   []rl.Texture2D

	// Layout & status.
	LeftW       float32
	CanvasW     float32
	StatusMsg   string
	StatusTimer float32
}

var uiFontCandidates = []string{
	"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
	"/usr/share/fonts/truetype/ubuntu/Ubuntu-R.ttf",
	"/usr/share/fonts/truetype/noto/NotoSans-Regular.ttf",
	"/usr/share/fonts/truetype/freefont/FreeSans.ttf",
	"/usr/share/fonts/TTF/DejaVuSans.ttf",
	"/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Regular.ttf",
	"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
	"/System/Library/Fonts/Supplemental/Arial.ttf",
	"/System/Library/Fonts/SFNS.ttf",
	"C:\\Windows\\Fonts\\segoeui.ttf",
}

func (a *UVApp) loadFont() {
	for _, p := range uiFontCandidates {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		f := rl.LoadFontEx(p, 48, nil, 0)
		if f.Texture.ID != 0 && f.BaseSize > 0 {
			rl.GenTextureMipmaps(&f.Texture)
			rl.SetTextureFilter(f.Texture, rl.FilterTrilinear)
			a.Font = f
			a.HasCustomFont = true
			return
		}
	}
	a.Font = rl.GetFontDefault()
	a.HasCustomFont = false
}

func loadProjectUpward(startDir string) *project.Project {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		dir = startDir
	}
	for i := 0; i < 6; i++ {
		if p, perr := project.Load(dir); perr == nil {
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil
}

func NewUVApp(target string) *UVApp {
	app := &UVApp{
		ActiveID:      -1,
		HoveredFace:   -1,
		SelectedFaces: make(map[int]bool),
		TexStates:     make(map[int]*objTexState),
		Cam:           camera.New(),
		Lighting:      render.DefaultWorldLighting(),
		ShowGrid:      true,
		ShowCanvas:    true,
		CanvasZoom:    1.0,
		ShowUVWire:    true,
		ShowPxGrid:    true,
		DefaultRes:    64,
		NearestScale:  true,
		Tool:          ToolPencil,
		BrushSize:     1,
		BrushHard:     true,
		Opacity:       1.0,
		Tolerance:     8,
		PaintColor:    color.NRGBA{R: 59, G: 232, B: 255, A: 255},
		LeftW:         256,
		CanvasW:       430,
	}
	app.loadFont()
	app.syncHSVFromColor()
	app.loadTarget(target)
	return app
}

func (a *UVApp) Close() {
	for _, ts := range a.TexStates {
		if ts.hasGPU && ts.gpuTex.ID != 0 {
			rl.UnloadTexture(ts.gpuTex)
			ts.hasGPU = false
		}
	}
	for _, t := range a.EmbeddedTex {
		if t.ID != 0 {
			rl.UnloadTexture(t)
		}
	}
	a.EmbeddedTex = nil
	if a.HasCustomFont && a.Font.Texture.ID != 0 {
		rl.UnloadFont(a.Font)
		a.HasCustomFont = false
	}
	if a.RT.ID != 0 {
		rl.UnloadRenderTexture(a.RT)
	}
}

func (a *UVApp) setStatus(msg string) {
	a.StatusMsg = msg
	a.StatusTimer = 3.0
}

func (a *UVApp) loadTarget(arg string) {
	if arg == "" {
		arg = "."
	}
	resolved := project.ResolveDir(arg)
	srcPath := ""
	rootDir := resolved

	if st, err := os.Stat(resolved); err == nil && !st.IsDir() {
		abs, _ := filepath.Abs(resolved)
		srcPath = abs
		rootDir = filepath.Dir(abs)
	} else {
		abs, _ := filepath.Abs(resolved)
		rootDir = abs
	}

	if p := loadProjectUpward(rootDir); p != nil {
		a.Proj = p
		rootDir = p.Root
		if srcPath == "" {
			script := p.Manifest.Script
			if script == "" {
				script = "scene.mac"
			}
			cand := filepath.Join(p.Root, script)
			if _, serr := os.Stat(cand); serr == nil {
				srcPath = cand
			} else if _, merr := os.Stat(p.MeshPath); merr == nil {
				srcPath = p.MeshPath
			}
		}
	}
	a.ProjectRoot = rootDir
	a.SourcePath = srcPath
	a.AvailTex = render.ScanAvailableTextures(rootDir)

	if srcPath == "" {
		// Create a starter cube so the user can immediately paint and experiment.
		m := mesh.Cube(1.4)
		m.AutoBoxUnwrap(nil, 0.5)
		m.PackIslands(0.04)
		a.Objects = []mesh.Object{{
			ID: 1, Name: "Cube", Position: rl.Vector3{Y: 0.7}, Scale: rl.Vector3{X: 1, Y: 1, Z: 1},
			Visible: true, Selectable: true, Mesh: m,
			Material: mesh.Material{Color: [4]float32{1, 1, 1, 1}, Roughness: 0.5, Opacity: 1},
		}}
		a.ActiveID = 1
		a.setStatus("Starter cube ready (open a .mac / .glb / project dir anytime)")
		a.ensureActiveTexture(a.DefaultRes, false)
		return
	}

	var embeddedGLBTex map[int]io.GLBTexture
	ext := strings.ToLower(filepath.Ext(srcPath))
	switch ext {
	case ".mac":
		res, err := lang.CompileFile(srcPath)
		if err != nil {
			a.setStatus("Compile error: " + err.Error())
			return
		}
		a.Objects = res.Objects
		a.Rigs = res.Rigs
		a.Anims = res.Anims
		if res.HasCamera {
			a.Cam.Target = res.CamTarget
			diff := rl.Vector3Subtract(res.CamPos, res.CamTarget)
			d := rl.Vector3Length(diff)
			if d > 0.01 {
				a.Cam.Distance = d
				a.Cam.Pitch = float32(math.Asin(float64(diff.Y/d))) * rl.Rad2deg
				a.Cam.Yaw = float32(math.Atan2(float64(diff.X), float64(diff.Z))) * rl.Rad2deg
			}
			a.Cam.Update()
		}
	case ".glb":
		gs, err := io.ImportGLBScene(srcPath)
		if err != nil {
			a.setStatus("GLB load error: " + err.Error())
			return
		}
		a.Objects = gs.Objects
		a.Rigs = gs.Rigs
		a.Anims = gs.Anims
		embeddedGLBTex = gs.Textures
	case ".obj":
		objs, err := io.ImportOBJ(srcPath)
		if err != nil {
			a.setStatus("OBJ load error: " + err.Error())
			return
		}
		for i := range objs {
			objs[i].ID = i + 1
			objs[i].Selectable = true
		}
		a.Objects = objs
	}

	// Pick first object with geometry.
	for i := range a.Objects {
		if len(a.Objects[i].Mesh.Faces) > 0 {
			a.ActiveID = a.Objects[i].ID
			break
		}
	}
	if a.ActiveID < 0 && len(a.Objects) > 0 {
		a.ActiveID = a.Objects[0].ID
	}

	// Load existing textures referenced by macaron.json.
	if a.Proj != nil {
		for i := range a.Objects {
			o := &a.Objects[i]
			if entry, ok := a.Proj.Manifest.Materials[o.Name]; ok {
				if entry.Color[0] > 0 || entry.Color[1] > 0 || entry.Color[2] > 0 || entry.Color[3] > 0 {
					o.Material.Color = entry.Color
				} else if entry.Texture != "" {
					o.Material.Color = [4]float32{1, 1, 1, 1}
				}
				if entry.Opacity > 0 {
					o.Material.Opacity = entry.Opacity
				}
				o.Material.DoubleSided = entry.DoubleSided
				if entry.Texture != "" {
					o.Material.TexturePath = entry.Texture
				}
			}
		}
	}
	for i := range a.Objects {
		o := &a.Objects[i]
		if o.Material.TexturePath != "" {
			full := o.Material.TexturePath
			if !filepath.IsAbs(full) {
				full = filepath.Join(a.ProjectRoot, full)
			}
			if cv, err := LoadCanvasImage(full); err == nil {
				ts := &objTexState{
					canvas:    cv,
					pixelArt:  cv.Width <= 128 && cv.Height <= 128,
					savedPath: filepath.ToSlash(o.Material.TexturePath),
				}
				a.TexStates[o.ID] = ts
				a.uploadTexture(o, ts)
				continue
			}
		}
		if emb, ok := embeddedGLBTex[o.ID]; ok && len(emb.Data) > 0 {
			if img, _, err := image.Decode(bytes.NewReader(emb.Data)); err == nil {
				b := img.Bounds()
				cv := NewPaintCanvas(b.Dx(), b.Dy(), color.NRGBA{})
				for y := 0; y < b.Dy(); y++ {
					for x := 0; x < b.Dx(); x++ {
						cv.Pixels[y*cv.Width+x] = color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
					}
				}
				cv.Dirty = false
				rel := filepath.ToSlash(filepath.Join("textures", safeFilename(o.Name)+".png"))
				ts := &objTexState{
					canvas:    cv,
					pixelArt:  cv.Width <= 128 && cv.Height <= 128,
					savedPath: rel,
				}
				a.TexStates[o.ID] = ts
				o.Material.TexturePath = rel
				a.uploadTexture(o, ts)
			}
		}
	}
	a.setStatus(fmt.Sprintf("Loaded %s (%d objects)", filepath.Base(srcPath), len(a.Objects)))
}

func (a *UVApp) activeObj() *mesh.Object {
	for i := range a.Objects {
		if a.Objects[i].ID == a.ActiveID {
			return &a.Objects[i]
		}
	}
	return nil
}

func (a *UVApp) activeTex() *objTexState {
	o := a.activeObj()
	if o == nil {
		return nil
	}
	return a.TexStates[o.ID]
}

func (a *UVApp) ensureActiveTexture(res int, overwrite bool) *objTexState {
	o := a.activeObj()
	if o == nil {
		return nil
	}
	if ts, ok := a.TexStates[o.ID]; ok && !overwrite {
		return ts
	}
	// Seed canvas with the object's current base color so it looks seamless on first paint.
	bg := color.NRGBA{
		R: uint8(clamp01(o.Material.Color[0]) * 255),
		G: uint8(clamp01(o.Material.Color[1]) * 255),
		B: uint8(clamp01(o.Material.Color[2]) * 255),
		A: 255,
	}
	if o.Material.Color[0] == 0 && o.Material.Color[1] == 0 && o.Material.Color[2] == 0 {
		bg = color.NRGBA{235, 235, 240, 255}
	}
	if old, ok := a.TexStates[o.ID]; ok && old.hasGPU && old.gpuTex.ID != 0 {
		rl.UnloadTexture(old.gpuTex)
	}
	cv := NewPaintCanvas(res, res, bg)
	rel := filepath.ToSlash(filepath.Join("textures", safeFilename(o.Name)+".png"))
	ts := &objTexState{
		canvas:    cv,
		pixelArt:  res <= 128,
		savedPath: rel,
	}
	a.TexStates[o.ID] = ts
	o.Material.TexturePath = rel
	// Set base color to white so the texture displays true colors without tinting.
	o.Material.Color = [4]float32{1, 1, 1, 1}
	a.uploadTexture(o, ts)
	a.setStatus(fmt.Sprintf("Created %dx%d texture for %s", res, res, o.Name))
	return ts
}

func (a *UVApp) assignExistingTexture(name string) {
	o := a.activeObj()
	if o == nil {
		return
	}
	rel := filepath.ToSlash(filepath.Join("textures", name))
	full := filepath.Join(a.ProjectRoot, rel)
	cv, err := LoadCanvasImage(full)
	if err != nil {
		a.setStatus("Load failed: " + err.Error())
		return
	}
	if old, ok := a.TexStates[o.ID]; ok && old.hasGPU && old.gpuTex.ID != 0 {
		rl.UnloadTexture(old.gpuTex)
	}
	ts := &objTexState{
		canvas:    cv,
		pixelArt:  cv.Width <= 128 && cv.Height <= 128,
		savedPath: rel,
	}
	a.TexStates[o.ID] = ts
	o.Material.TexturePath = rel
	o.Material.Color = [4]float32{1, 1, 1, 1}
	a.uploadTexture(o, ts)
	a.setStatus("Assigned " + rel)
}

func (a *UVApp) uploadTexture(o *mesh.Object, ts *objTexState) {
	if ts == nil || ts.canvas == nil {
		return
	}
	cols := ts.canvas.ToRLColors()
	if !ts.hasGPU || int(ts.gpuTex.Width) != ts.canvas.Width || int(ts.gpuTex.Height) != ts.canvas.Height {
		if ts.hasGPU && ts.gpuTex.ID != 0 {
			rl.UnloadTexture(ts.gpuTex)
		}
		img := rl.GenImageColor(ts.canvas.Width, ts.canvas.Height, rl.White)
		tex := rl.LoadTextureFromImage(img)
		rl.UnloadImage(img)
		ts.gpuTex = tex
		ts.hasGPU = true
		ts.gpuVer = -1
	}
	filter := rl.FilterBilinear
	if ts.pixelArt {
		filter = rl.FilterPoint
	}
	rl.SetTextureFilter(ts.gpuTex, filter)
	if ts.gpuVer != ts.canvas.Version {
		rl.UpdateTexture(ts.gpuTex, cols)
		ts.gpuVer = ts.canvas.Version
	}
	o.Material.Texture = ts.gpuTex
	o.Material.HasTexture = true
}

func (a *UVApp) applyClipToActiveCanvas() {
	ts := a.activeTex()
	o := a.activeObj()
	if ts == nil || o == nil {
		return
	}
	ts.canvas.MirrorX = a.MirrorX
	ts.canvas.MirrorY = a.MirrorY
	if !a.ClipToFace || len(a.SelectedFaces) == 0 {
		ts.canvas.ClipUVs = nil
		return
	}
	var polys [][]rl.Vector2
	m := o.GetActiveMesh()
	for fi := range a.SelectedFaces {
		if fi >= 0 && fi < len(m.Faces) {
			f := &m.Faces[fi]
			poly := make([]rl.Vector2, len(f.Indices))
			for ci, vi := range f.Indices {
				poly[ci] = f.GetUV(ci, m.Vertices[vi].UV)
			}
			polys = append(polys, poly)
		}
	}
	ts.canvas.ClipUVs = polys
}

func (a *UVApp) saveAll() {
	if a.Proj == nil {
		if p := loadProjectUpward(a.ProjectRoot); p != nil {
			a.Proj = p
			a.ProjectRoot = p.Root
		}
	}

	savedTex := 0
	for i := range a.Objects {
		o := &a.Objects[i]
		ts, ok := a.TexStates[o.ID]
		if !ok || ts.canvas == nil {
			continue
		}
		if ts.savedPath == "" {
			ts.savedPath = filepath.ToSlash(filepath.Join("textures", safeFilename(o.Name)+".png"))
		}
		full := ts.savedPath
		if !filepath.IsAbs(full) {
			full = filepath.Join(a.ProjectRoot, full)
		}
		if err := ts.canvas.SavePNG(full); err != nil {
			a.setStatus("Save PNG failed: " + err.Error())
			return
		}
		if rel, rerr := filepath.Rel(a.ProjectRoot, full); rerr == nil && !strings.HasPrefix(rel, "..") {
			ts.savedPath = filepath.ToSlash(rel)
		}
		o.Material.TexturePath = ts.savedPath
		savedTex++
	}

	if a.Proj == nil {
		a.AvailTex = render.ScanAvailableTextures(a.ProjectRoot)
		if savedTex > 0 {
			a.setStatus(fmt.Sprintf("Saved %d PNG(s) to textures/ (no macaron.json found)", savedTex))
		} else {
			a.setStatus("Nothing to save (no painted textures or macaron.json)")
		}
		return
	}

	if a.Proj.Manifest.Materials == nil {
		a.Proj.Manifest.Materials = make(map[string]project.MaterialEntry)
	}
	for i := range a.Objects {
		o := &a.Objects[i]
		if o.Material.TexturePath == "" {
			continue
		}
		col := o.Material.Color
		if col[0] == 0 && col[1] == 0 && col[2] == 0 && col[3] == 0 {
			col = [4]float32{1, 1, 1, 1}
		}
		op := o.Material.Opacity
		if op <= 0 {
			op = 1
		}
		a.Proj.Manifest.Materials[o.Name] = project.MaterialEntry{
			Texture:     filepath.ToSlash(o.Material.TexturePath),
			Color:       col,
			Opacity:     op,
			DoubleSided: o.Material.DoubleSided,
		}
	}
	if err := a.Proj.Save(); err != nil {
		a.setStatus("Manifest save failed: " + err.Error())
		return
	}
	if a.Proj.MeshPath != "" {
		if err := os.MkdirAll(filepath.Dir(a.Proj.MeshPath), 0755); err != nil {
			a.setStatus("Mesh dir failed: " + err.Error())
			return
		}
		ext := strings.ToLower(filepath.Ext(a.Proj.MeshPath))
		switch ext {
		case ".glb":
			if err := io.ExportGLB(a.Proj.MeshPath, a.Objects, a.Rigs, a.Anims, a.Proj.Root); err != nil {
				a.setStatus("GLB export failed: " + err.Error())
				return
			}
		case ".gltf":
			if err := io.ExportGLTF(a.Proj.MeshPath, a.Objects, a.Rigs, a.Anims, a.Proj.Root); err != nil {
				a.setStatus("glTF export failed: " + err.Error())
				return
			}
		default:
			if err := io.ExportOBJ(a.Proj.MeshPath, a.Objects); err != nil {
				a.setStatus("OBJ export failed: " + err.Error())
				return
			}
		}
	}
	a.AvailTex = render.ScanAvailableTextures(a.ProjectRoot)
	a.setStatus(fmt.Sprintf("Saved %d texture(s), macaron.json & %s", savedTex, filepath.Base(a.Proj.MeshPath)))
}

func (a *UVApp) focusActive() {
	if o := a.activeObj(); o != nil {
		bb := o.GetActiveMesh().GetBoundingBox()
		mid := rl.Vector3Scale(rl.Vector3Add(bb.Min, bb.Max), 0.5)
		a.Cam.Target = o.TransformPointWorld(mid, a.Objects)
		sz := rl.Vector3Length(rl.Vector3Subtract(bb.Max, bb.Min))
		if sz < 0.2 {
			sz = 1.0
		}
		a.Cam.Distance = sz * 2.1
		a.Cam.Update()
	}
}

func (a *UVApp) effectivePaintColor() color.NRGBA {
	return color.NRGBA{
		R: a.PaintColor.R,
		G: a.PaintColor.G,
		B: a.PaintColor.B,
		A: uint8(clamp01(a.Opacity) * 255),
	}
}

func (a *UVApp) rememberColor(c color.NRGBA) {
	c.A = 255
	for _, rc := range a.RecentCols {
		if rc == c {
			return
		}
	}
	a.RecentCols = append([]color.NRGBA{c}, a.RecentCols...)
	if len(a.RecentCols) > 8 {
		a.RecentCols = a.RecentCols[:8]
	}
}

func (a *UVApp) syncHSVFromColor() {
	r := float64(a.PaintColor.R) / 255.0
	g := float64(a.PaintColor.G) / 255.0
	b := float64(a.PaintColor.B) / 255.0
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	delta := maxC - minC
	var h float64
	if delta > 1e-6 {
		switch maxC {
		case r:
			h = 60 * math.Mod((g-b)/delta, 6)
		case g:
			h = 60 * ((b-r)/delta + 2)
		case b:
			h = 60 * ((r-g)/delta + 4)
		}
		if h < 0 {
			h += 360
		}
	}
	s := 0.0
	if maxC > 1e-6 {
		s = delta / maxC
	}
	a.Hue = float32(h)
	a.Sat = float32(s)
	a.V = float32(maxC)
}

func (a *UVApp) syncColorFromHSV() {
	c := hsvToNRGBA(a.Hue, a.Sat, a.V)
	c.A = a.PaintColor.A
	a.PaintColor = c
}

func hsvToNRGBA(h, s, v float32) color.NRGBA {
	hh := math.Mod(float64(h), 360)
	if hh < 0 {
		hh += 360
	}
	c := float64(v * s)
	x := c * (1 - math.Abs(math.Mod(hh/60.0, 2)-1))
	m := float64(v) - c
	var r, g, b float64
	switch {
	case hh < 60:
		r, g, b = c, x, 0
	case hh < 120:
		r, g, b = x, c, 0
	case hh < 180:
		r, g, b = 0, c, x
	case hh < 240:
		r, g, b = 0, x, c
	case hh < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return color.NRGBA{
		R: uint8(clamp01(float32(r+m)) * 255),
		G: uint8(clamp01(float32(g+m)) * 255),
		B: uint8(clamp01(float32(b+m)) * 255),
		A: 255,
	}
}

func (a *UVApp) layoutRects(sw, sh float32) (vp rl.Rectangle, canvas rl.Rectangle) {
	topH := float32(38)
	botH := float32(26)
	bodyH := sh - topH - botH
	cw := float32(0)
	if a.ShowCanvas {
		cw = a.CanvasW
		if cw > sw-a.LeftW-220 {
			cw = sw - a.LeftW - 220
		}
		if cw < 240 {
			cw = 240
		}
	}
	vp = rl.Rectangle{X: a.LeftW, Y: topH, Width: sw - a.LeftW - cw, Height: bodyH}
	canvas = rl.Rectangle{X: vp.X + vp.Width, Y: topH, Width: cw, Height: bodyH}
	return vp, canvas
}

func (a *UVApp) canvasDrawRect(panel rl.Rectangle) rl.Rectangle {
	ts := a.activeTex()
	pad := float32(18)
	availW := panel.Width - pad*2
	availH := panel.Height - 54
	if availW < 40 {
		availW = 40
	}
	if availH < 40 {
		availH = 40
	}
	side := availW
	if availH < side {
		side = availH
	}
	aspect := float32(1)
	if ts != nil && ts.canvas.Height > 0 {
		aspect = float32(ts.canvas.Width) / float32(ts.canvas.Height)
	}
	w := side * a.CanvasZoom
	h := (side / aspect) * a.CanvasZoom
	if aspect < 1 {
		w = side * aspect * a.CanvasZoom
		h = side * a.CanvasZoom
	}
	cx := panel.X + panel.Width*0.5 + a.CanvasPanX
	cy := panel.Y + 34 + (panel.Height-44)*0.5 + a.CanvasPanY
	return rl.Rectangle{X: cx - w*0.5, Y: cy - h*0.5, Width: w, Height: h}
}

func (a *UVApp) Update(dt float32) {
	if a.StatusTimer > 0 {
		a.StatusTimer -= dt
	}
	sw := float32(rl.GetScreenWidth())
	sh := float32(rl.GetScreenHeight())
	vpRect, cRect := a.layoutRects(sw, sh)
	mp := rl.GetMousePosition()

	a.handleHotkeys()

	inVP := mp.X >= vpRect.X && mp.X < vpRect.X+vpRect.Width && mp.Y >= vpRect.Y && mp.Y < vpRect.Y+vpRect.Height
	inCanvas := a.ShowCanvas && mp.X >= cRect.X && mp.X < cRect.X+cRect.Width && mp.Y >= cRect.Y && mp.Y < cRect.Y+cRect.Height

	// Camera orbit/pan/zoom only when mouse is inside the 3D viewport.
	a.Cam.WheelZoom = inVP
	if inVP {
		a.Cam.HandleInput(true)
	}

	// Update 3D raycast hover for active object.
	a.HoveredFace = -1
	a.HasHoverUV = false
	if inVP {
		if o := a.activeObj(); o != nil {
			ray := viewportRay(mp.X-vpRect.X, mp.Y-vpRect.Y, vpRect.Width, vpRect.Height, a.Cam.Camera)
			if hit, fi, uv := raycastObjectUV(o, ray, a.Objects); hit {
				a.HoveredFace = fi
				a.HoveredUV = uv
				a.HasHoverUV = true
			}
		}
	}

	// Handle UI clicks (top bar / left panel / canvas header).
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && a.handleUIClick(mp, sw, sh, cRect) {
		return
	}
	if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		if a.DragSV || a.DragHue || a.DragSlider != "" {
			a.updateColorDrag(mp)
			return
		}
	} else {
		a.DragSV = false
		a.DragHue = false
		a.DragSlider = ""
	}

	// 2D UV Canvas interaction.
	if a.ShowCanvas {
		a.handleCanvasInput(mp, inCanvas, cRect)
	}

	// 3D Viewport direct painting / face selection.
	if inVP && !rl.IsKeyDown(rl.KeyLeftAlt) && !rl.IsMouseButtonDown(rl.MouseButtonMiddle) {
		a.handleViewportInput(mp, vpRect)
	} else if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		a.Painting3D = false
	}

	// Ensure GPU textures reflect latest pixels.
	if o := a.activeObj(); o != nil {
		if ts, ok := a.TexStates[o.ID]; ok {
			a.uploadTexture(o, ts)
		}
	}
}

func (a *UVApp) handleHotkeys() {
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	if ctrl && rl.IsKeyPressed(rl.KeyS) {
		a.saveAll()
		return
	}
	if ctrl && rl.IsKeyPressed(rl.KeyZ) {
		if ts := a.activeTex(); ts != nil {
			if shift {
				ts.canvas.Redo()
			} else {
				ts.canvas.Undo()
			}
		}
		return
	}
	if ctrl && rl.IsKeyPressed(rl.KeyY) {
		if ts := a.activeTex(); ts != nil {
			ts.canvas.Redo()
		}
		return
	}
	if ctrl {
		return
	}
	switch {
	case rl.IsKeyPressed(rl.KeyB):
		a.Tool = ToolBrush
	case rl.IsKeyPressed(rl.KeyP):
		a.Tool = ToolPencil
	case rl.IsKeyPressed(rl.KeyE):
		a.Tool = ToolEraser
	case rl.IsKeyPressed(rl.KeyG):
		a.ShowGrid = !a.ShowGrid
	case rl.IsKeyPressed(rl.KeyZ):
		a.Wireframe = !a.Wireframe
	case rl.IsKeyPressed(rl.KeyF):
		a.focusActive()
	case rl.IsKeyPressed(rl.KeyTab):
		a.ShowCanvas = !a.ShowCanvas
	case rl.IsKeyPressed(rl.KeyI):
		a.Tool = ToolPicker
	case rl.IsKeyPressed(rl.KeyLeftBracket):
		if a.BrushSize > 1 {
			a.BrushSize--
		}
	case rl.IsKeyPressed(rl.KeyRightBracket):
		if a.BrushSize < 64 {
			a.BrushSize++
		}
	}
}

func (a *UVApp) handleCanvasInput(mp rl.Vector2, inCanvas bool, cRect rl.Rectangle) {
	ts := a.activeTex()
	if inCanvas {
		if w := rl.GetMouseWheelMove(); w != 0 {
			a.CanvasZoom *= float32(math.Pow(1.18, float64(w)))
			if a.CanvasZoom < 0.25 {
				a.CanvasZoom = 0.25
			}
			if a.CanvasZoom > 32 {
				a.CanvasZoom = 32
			}
		}
	}

	panBtn := rl.IsMouseButtonDown(rl.MouseButtonMiddle) || (rl.IsKeyDown(rl.KeySpace) && rl.IsMouseButtonDown(rl.MouseButtonLeft))
	if panBtn && (inCanvas || a.Panning2D) {
		a.Panning2D = true
		d := rl.GetMouseDelta()
		a.CanvasPanX += d.X
		a.CanvasPanY += d.Y
		return
	}
	a.Panning2D = false

	if ts == nil {
		return
	}
	dr := a.canvasDrawRect(cRect)
	toTexel := func() (int, int) {
		u := (mp.X - dr.X) / dr.Width
		v := (mp.Y - dr.Y) / dr.Height
		tx := int(u * float32(ts.canvas.Width))
		ty := int(v * float32(ts.canvas.Height))
		return tx, ty
	}

	if inCanvas && mp.Y > cRect.Y+30 && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		tx, ty := toTexel()
		if !ts.canvas.InBounds(tx, ty) {
			return
		}
		a.applyClipToActiveCanvas()
		col := a.effectivePaintColor()
		switch a.Tool {
		case ToolPicker:
			pc := ts.canvas.GetPixel(tx, ty)
			if pc.A > 0 {
				a.PaintColor = pc
				a.syncHSVFromColor()
				a.setStatus(fmt.Sprintf("Picked #%02x%02x%02x", pc.R, pc.G, pc.B))
			}
		case ToolFill:
			ts.canvas.PushUndo()
			n := ts.canvas.FloodFill(tx, ty, col, a.Tolerance)
			a.rememberColor(col)
			a.setStatus(fmt.Sprintf("Filled %d px", n))
		case ToolFaceFill:
			if o := a.activeObj(); o != nil {
				u := (float32(tx) + 0.5) / float32(ts.canvas.Width)
				v := (float32(ty) + 0.5) / float32(ts.canvas.Height)
				m := o.GetActiveMesh()
				for fi := range m.Faces {
					poly := faceUVPoly(&m.Faces[fi], m)
					if pointInPoly2D(u, v, poly) {
						ts.canvas.PushUndo()
						ts.canvas.FillPolygonUV(poly, col)
						a.rememberColor(col)
						break
					}
				}
			}
		case ToolLine, ToolRect, ToolRectFill, ToolCircle, ToolCircleFill:
			a.ShapeStartX, a.ShapeStartY = tx, ty
			a.ShapeCurX, a.ShapeCurY = tx, ty
			a.HasShape = true
		case ToolBrush, ToolPencil, ToolEraser:
			ts.canvas.PushUndo()
			a.Painting2D = true
			a.LastPxX, a.LastPxY = tx, ty
			if a.Tool == ToolPencil {
				ts.canvas.StampPixel(tx, ty, a.BrushSize, col, false)
			} else if a.Tool == ToolEraser {
				ts.canvas.StampPixel(tx, ty, a.BrushSize, col, true)
			} else {
				ts.canvas.StampBrush(tx, ty, a.BrushSize, col, a.BrushHard, false)
			}
			a.rememberColor(col)
		}
	}

	if a.Painting2D {
		if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			tx, ty := toTexel()
			col := a.effectivePaintColor()
			pixel := a.Tool == ToolPencil || a.Tool == ToolEraser
			erase := a.Tool == ToolEraser
			ts.canvas.DrawLine(a.LastPxX, a.LastPxY, tx, ty, a.BrushSize, col, pixel, a.BrushHard, erase)
			a.LastPxX, a.LastPxY = tx, ty
		} else {
			a.Painting2D = false
		}
	}

	if a.HasShape {
		tx, ty := toTexel()
		a.ShapeCurX, a.ShapeCurY = tx, ty
		if rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
			col := a.effectivePaintColor()
			ts.canvas.PushUndo()
			switch a.Tool {
			case ToolLine:
				ts.canvas.DrawLine(a.ShapeStartX, a.ShapeStartY, tx, ty, a.BrushSize, col, true, true, false)
			case ToolRect:
				ts.canvas.DrawRect(a.ShapeStartX, a.ShapeStartY, tx, ty, a.BrushSize, col, false, true)
			case ToolRectFill:
				ts.canvas.DrawRect(a.ShapeStartX, a.ShapeStartY, tx, ty, a.BrushSize, col, true, true)
			case ToolCircle:
				ts.canvas.DrawCircle(a.ShapeStartX, a.ShapeStartY, tx, ty, a.BrushSize, col, false, true)
			case ToolCircleFill:
				ts.canvas.DrawCircle(a.ShapeStartX, a.ShapeStartY, tx, ty, a.BrushSize, col, true, true)
			}
			a.rememberColor(col)
			a.HasShape = false
		}
	}
}

func (a *UVApp) handleViewportInput(mp rl.Vector2, vpRect rl.Rectangle) {
	o := a.activeObj()
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		if o == nil || !a.HasHoverUV {
			ray := viewportRay(mp.X-vpRect.X, mp.Y-vpRect.Y, vpRect.Width, vpRect.Height, a.Cam.Camera)
			bestD := float32(1e9)
			bestID := -1
			for i := range a.Objects {
				cand := &a.Objects[i]
				if !cand.Visible || len(cand.Mesh.Faces) == 0 {
					continue
				}
				if hit, d, _ := cand.RaycastWorld(ray, a.Objects); hit && d < bestD {
					bestD = d
					bestID = cand.ID
				}
			}
			if bestID > 0 && bestID != a.ActiveID {
				a.ActiveID = bestID
				clear(a.SelectedFaces)
				a.setStatus("Selected object")
			}
			return
		}

		if a.Tool == ToolSelectFace {
			shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
			if !shift {
				clear(a.SelectedFaces)
			}
			if a.SelectedFaces[a.HoveredFace] && shift {
				delete(a.SelectedFaces, a.HoveredFace)
			} else {
				a.SelectedFaces[a.HoveredFace] = true
			}
			return
		}

		ts := a.ensureActiveTexture(a.DefaultRes, false)
		if ts == nil {
			return
		}
		a.applyClipToActiveCanvas()
		tx := clampInt(int(a.HoveredUV.X*float32(ts.canvas.Width)), 0, ts.canvas.Width-1)
		ty := clampInt(int(a.HoveredUV.Y*float32(ts.canvas.Height)), 0, ts.canvas.Height-1)
		col := a.effectivePaintColor()

		switch a.Tool {
		case ToolPicker:
			pc := ts.canvas.GetPixel(tx, ty)
			if pc.A > 0 {
				a.PaintColor = pc
				a.syncHSVFromColor()
				a.setStatus(fmt.Sprintf("Picked #%02x%02x%02x", pc.R, pc.G, pc.B))
			}
		case ToolFaceFill:
			m := o.GetActiveMesh()
			if a.HoveredFace >= 0 && a.HoveredFace < len(m.Faces) {
				ts.canvas.PushUndo()
				ts.canvas.FillPolygonUV(faceUVPoly(&m.Faces[a.HoveredFace], m), col)
				a.rememberColor(col)
				a.setStatus(fmt.Sprintf("Filled face #%d", a.HoveredFace))
			}
		case ToolFill:
			ts.canvas.PushUndo()
			ts.canvas.FloodFill(tx, ty, col, a.Tolerance)
			a.rememberColor(col)
		default:
			ts.canvas.PushUndo()
			a.Painting3D = true
			a.LastPxX, a.LastPxY = tx, ty
			if a.Tool == ToolPencil {
				ts.canvas.StampPixel(tx, ty, a.BrushSize, col, false)
			} else if a.Tool == ToolEraser {
				ts.canvas.StampPixel(tx, ty, a.BrushSize, col, true)
			} else {
				ts.canvas.StampBrush(tx, ty, a.BrushSize, col, a.BrushHard, false)
			}
			a.rememberColor(col)
		}
	}

	if a.Painting3D {
		if rl.IsMouseButtonDown(rl.MouseButtonLeft) && a.HasHoverUV {
			if ts := a.activeTex(); ts != nil {
				tx := clampInt(int(a.HoveredUV.X*float32(ts.canvas.Width)), 0, ts.canvas.Width-1)
				ty := clampInt(int(a.HoveredUV.Y*float32(ts.canvas.Height)), 0, ts.canvas.Height-1)
				col := a.effectivePaintColor()
				pixel := a.Tool == ToolPencil || a.Tool == ToolEraser
				erase := a.Tool == ToolEraser
				ts.canvas.DrawLine(a.LastPxX, a.LastPxY, tx, ty, a.BrushSize, col, pixel, a.BrushHard, erase)
				a.LastPxX, a.LastPxY = tx, ty
			}
		} else if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			a.Painting3D = false
		}
	}
}

func (a *UVApp) fillSelectedFaces() {
	o := a.activeObj()
	if o == nil {
		return
	}
	ts := a.ensureActiveTexture(a.DefaultRes, false)
	if ts == nil {
		return
	}
	m := o.GetActiveMesh()
	col := a.effectivePaintColor()
	ts.canvas.PushUndo()
	if len(a.SelectedFaces) == 0 {
		for fi := range m.Faces {
			ts.canvas.FillPolygonUV(faceUVPoly(&m.Faces[fi], m), col)
		}
		a.setStatus("Filled all faces")
	} else {
		for fi := range a.SelectedFaces {
			if fi >= 0 && fi < len(m.Faces) {
				ts.canvas.FillPolygonUV(faceUVPoly(&m.Faces[fi], m), col)
			}
		}
		a.setStatus(fmt.Sprintf("Filled %d selected face(s)", len(a.SelectedFaces)))
	}
	a.rememberColor(col)
}

func (a *UVApp) setActiveResolution(res int) {
	a.DefaultRes = res
	ts := a.activeTex()
	if ts == nil {
		a.ensureActiveTexture(res, false)
		return
	}
	ts.canvas.Resize(res, res, a.NearestScale)
	ts.pixelArt = res <= 128
	if o := a.activeObj(); o != nil {
		a.uploadTexture(o, ts)
	}
	a.setStatus(fmt.Sprintf("Texture resized to %dx%d", res, res))
}

func (a *UVApp) updateColorDrag(mp rl.Vector2) {
	svR := rl.Rectangle{X: 12, Y: 392, Width: 196, Height: 108}
	hueR := rl.Rectangle{X: 216, Y: 392, Width: 26, Height: 108}
	if a.DragSV {
		a.Sat = clamp01((mp.X - svR.X) / svR.Width)
		a.V = 1 - clamp01((mp.Y-svR.Y)/svR.Height)
		a.syncColorFromHSV()
	}
	if a.DragHue {
		a.Hue = clamp01((mp.Y-hueR.Y)/hueR.Height) * 360
		a.syncColorFromHSV()
	}
	sliderX := float32(62)
	sliderW := float32(150)
	t := clamp01((mp.X - sliderX) / sliderW)
	switch a.DragSlider {
	case "size":
		a.BrushSize = 1 + int(t*63+0.5)
	case "opacity":
		a.Opacity = t
	case "tol":
		a.Tolerance = int(t*64 + 0.5)
	}
}

func hitRect(mp rl.Vector2, r rl.Rectangle) bool {
	return mp.X >= r.X && mp.X <= r.X+r.Width && mp.Y >= r.Y && mp.Y <= r.Y+r.Height
}

func (a *UVApp) handleUIClick(mp rl.Vector2, sw, sh float32, cRect rl.Rectangle) bool {
	// Top bar buttons.
	if mp.Y < 38 {
		btns := a.topButtons(sw)
		for _, b := range btns {
			if hitRect(mp, b.rect) {
				a.handleTopAction(b.id)
				return true
			}
		}
		return true
	}

	// Texture picker popup menu if open.
	if a.TexMenu {
		menuR := rl.Rectangle{X: a.LeftW + 4, Y: 40, Width: 220, Height: float32(28 + len(a.AvailTex)*24)}
		if len(a.AvailTex) == 0 {
			menuR.Height = 52
		}
		if hitRect(mp, menuR) {
			idx := int((mp.Y - menuR.Y - 26) / 24)
			if idx >= 0 && idx < len(a.AvailTex) {
				a.assignExistingTexture(a.AvailTex[idx])
			}
			a.TexMenu = false
			return true
		}
		a.TexMenu = false
	}

	// Canvas header buttons.
	if a.ShowCanvas && mp.X >= cRect.X && mp.Y < cRect.Y+30 {
		if hitRect(mp, rl.Rectangle{X: cRect.X + cRect.Width - 170, Y: cRect.Y + 4, Width: 50, Height: 22}) {
			a.ShowUVWire = !a.ShowUVWire
		} else if hitRect(mp, rl.Rectangle{X: cRect.X + cRect.Width - 116, Y: cRect.Y + 4, Width: 50, Height: 22}) {
			a.ShowPxGrid = !a.ShowPxGrid
		} else if hitRect(mp, rl.Rectangle{X: cRect.X + cRect.Width - 62, Y: cRect.Y + 4, Width: 54, Height: 22}) {
			a.CanvasZoom = 1.0
			a.CanvasPanX, a.CanvasPanY = 0, 0
		}
		return true
	}

	// Left sidebar.
	if mp.X < a.LeftW && mp.Y >= 38 && mp.Y < sh-26 {
		// Object selector prev/next
		if hitRect(mp, rl.Rectangle{X: 12, Y: 46, Width: 26, Height: 22}) {
			a.cycleObject(-1)
			return true
		}
		if hitRect(mp, rl.Rectangle{X: a.LeftW - 38, Y: 46, Width: 26, Height: 22}) {
			a.cycleObject(1)
			return true
		}

		// Tool grid (3 cols x 4 rows)
		tools := []ToolKind{
			ToolBrush, ToolPencil, ToolEraser,
			ToolFill, ToolFaceFill, ToolPicker,
			ToolLine, ToolRect, ToolRectFill,
			ToolCircle, ToolCircleFill, ToolSelectFace,
		}
		for i, t := range tools {
			col := float32(i % 3)
			row := float32(i / 3)
			r := rl.Rectangle{X: 12 + col*78, Y: 82 + row*26, Width: 74, Height: 22}
			if hitRect(mp, r) {
				a.Tool = t
				return true
			}
		}

		// Brush sliders
		if hitRect(mp, rl.Rectangle{X: 62, Y: 196, Width: 150, Height: 16}) {
			a.DragSlider = "size"
			a.updateColorDrag(mp)
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 62, Y: 218, Width: 150, Height: 16}) {
			a.DragSlider = "opacity"
			a.updateColorDrag(mp)
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 62, Y: 240, Width: 150, Height: 16}) {
			a.DragSlider = "tol"
			a.updateColorDrag(mp)
			return true
		}

		// Brush toggle flags row
		if hitRect(mp, rl.Rectangle{X: 12, Y: 264, Width: 56, Height: 22}) {
			a.BrushHard = !a.BrushHard
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 72, Y: 264, Width: 56, Height: 22}) {
			a.ClipToFace = !a.ClipToFace
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 132, Y: 264, Width: 52, Height: 22}) {
			a.MirrorX = !a.MirrorX
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 188, Y: 264, Width: 52, Height: 22}) {
			a.MirrorY = !a.MirrorY
			return true
		}

		// Resolution presets (detail level for pixel art!)
		for i, res := range resolutionPresets {
			r := rl.Rectangle{X: 12 + float32(i%4)*58, Y: 308 + float32(i/4)*24, Width: 54, Height: 20}
			if hitRect(mp, r) {
				a.setActiveResolution(res)
				return true
			}
		}
		// Pixel/Smooth filter toggle button
		if hitRect(mp, rl.Rectangle{X: 186, Y: 332, Width: 56, Height: 20}) {
			if ts := a.activeTex(); ts != nil {
				ts.pixelArt = !ts.pixelArt
				if o := a.activeObj(); o != nil {
					a.uploadTexture(o, ts)
				}
			}
			return true
		}

		// Fill / Clear buttons
		if hitRect(mp, rl.Rectangle{X: 12, Y: 360, Width: 74, Height: 22}) {
			a.fillSelectedFaces()
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 90, Y: 360, Width: 74, Height: 22}) {
			ts := a.ensureActiveTexture(a.DefaultRes, false)
			if ts != nil {
				ts.canvas.Clear(a.effectivePaintColor())
				a.setStatus("Cleared canvas")
			}
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 168, Y: 360, Width: 74, Height: 22}) {
			a.ensureActiveTexture(a.DefaultRes, true)
			return true
		}

		// HSV Color Picker
		if hitRect(mp, rl.Rectangle{X: 12, Y: 392, Width: 196, Height: 108}) {
			a.DragSV = true
			a.updateColorDrag(mp)
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 216, Y: 392, Width: 26, Height: 108}) {
			a.DragHue = true
			a.updateColorDrag(mp)
			return true
		}

		// Palette (6 cols x 4 rows)
		for i, c := range defaultPalette {
			col := float32(i % 6)
			row := float32(i / 6)
			r := rl.Rectangle{X: 12 + col*38, Y: 530 + row*24, Width: 34, Height: 20}
			if hitRect(mp, r) {
				a.PaintColor = c
				a.syncHSVFromColor()
				return true
			}
		}

		// Recent colors (8 swatches)
		for i, c := range a.RecentCols {
			r := rl.Rectangle{X: 12 + float32(i)*28, Y: 632, Width: 24, Height: 18}
			if hitRect(mp, r) {
				a.PaintColor = c
				a.syncHSVFromColor()
				return true
			}
		}

		// UV ops row
		if hitRect(mp, rl.Rectangle{X: 12, Y: 672, Width: 72, Height: 22}) {
			a.applyUVOp("unwrap_pack")
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 88, Y: 672, Width: 48, Height: 22}) {
			a.applyUVOp("box")
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 140, Y: 672, Width: 48, Height: 22}) {
			a.applyUVOp("pack")
			return true
		}
		if hitRect(mp, rl.Rectangle{X: 192, Y: 672, Width: 50, Height: 22}) {
			a.applyUVOp("snap")
			return true
		}
		return true
	}

	return false
}

type uiButton struct {
	id     string
	label  string
	rect   rl.Rectangle
	accent bool
	active bool
}

func (a *UVApp) topButtons(sw float32) []uiButton {
	x := float32(148)
	y := float32(6)
	h := float32(26)
	mk := func(id, label string, w float32, accent, active bool) uiButton {
		b := uiButton{id: id, label: label, rect: rl.Rectangle{X: x, Y: y, Width: w, Height: h}, accent: accent, active: active}
		x += w + 6
		return b
	}
	ts := a.activeTex()
	pixelOn := ts != nil && ts.pixelArt
	return []uiButton{
		mk("save", "Save", 54, true, false),
		mk("new_tex", "New Tex", 68, false, false),
		mk("load_tex", "Assign Tex", 84, false, a.TexMenu),
		mk("undo", "Undo", 50, false, false),
		mk("redo", "Redo", 50, false, false),
		mk("wire", "Wire", 48, false, a.Wireframe),
		mk("grid", "Grid", 46, false, a.ShowGrid),
		mk("pixel", "Pixel", 48, false, pixelOn),
		mk("canvas", "2D UV", 56, false, a.ShowCanvas),
		mk("focus", "Focus", 52, false, false),
		mk("flat", "Unlit", 48, false, !a.Lighting.Enabled),
	}
}

func (a *UVApp) handleTopAction(id string) {
	switch id {
	case "save":
		a.saveAll()
	case "new_tex":
		a.ensureActiveTexture(a.DefaultRes, true)
	case "load_tex":
		a.AvailTex = render.ScanAvailableTextures(a.ProjectRoot)
		a.TexMenu = !a.TexMenu
	case "undo":
		if ts := a.activeTex(); ts != nil {
			ts.canvas.Undo()
		}
	case "redo":
		if ts := a.activeTex(); ts != nil {
			ts.canvas.Redo()
		}
	case "wire":
		a.Wireframe = !a.Wireframe
	case "grid":
		a.ShowGrid = !a.ShowGrid
	case "pixel":
		if ts := a.activeTex(); ts != nil {
			ts.pixelArt = !ts.pixelArt
			if o := a.activeObj(); o != nil {
				a.uploadTexture(o, ts)
			}
			if ts.pixelArt {
				a.setStatus("Filter: Crisp Pixel (Point)")
			} else {
				a.setStatus("Filter: Smooth (Bilinear)")
			}
		}
	case "canvas":
		a.ShowCanvas = !a.ShowCanvas
	case "focus":
		a.focusActive()
	case "flat":
		a.Lighting.Enabled = !a.Lighting.Enabled
	}
}

func (a *UVApp) cycleObject(dir int) {
	if len(a.Objects) == 0 {
		return
	}
	cur := 0
	for i := range a.Objects {
		if a.Objects[i].ID == a.ActiveID {
			cur = i
			break
		}
	}
	for step := 1; step <= len(a.Objects); step++ {
		ni := (cur + dir*step + len(a.Objects)*4) % len(a.Objects)
		if len(a.Objects[ni].Mesh.Faces) > 0 {
			a.ActiveID = a.Objects[ni].ID
			clear(a.SelectedFaces)
			return
		}
	}
}

func (a *UVApp) applyUVOp(op string) {
	o := a.activeObj()
	if o == nil {
		return
	}
	var sel map[int]bool
	if len(a.SelectedFaces) > 0 {
		sel = a.SelectedFaces
	}
	switch op {
	case "box":
		o.Mesh.AutoBoxUnwrap(sel, 0.5)
		a.setStatus("Applied Box UV unwrap")
	case "pack":
		o.Mesh.PackIslands(0.03)
		a.setStatus("Packed UV islands")
	case "unwrap_pack":
		o.Mesh.AutoBoxUnwrap(nil, 0.5)
		o.Mesh.PackIslands(0.03)
		a.setStatus("Box-unwrapped and packed UVs (zero overlap)")
	case "snap":
		res := a.DefaultRes
		if ts := a.activeTex(); ts != nil {
			res = ts.canvas.Width
		}
		o.Mesh.SnapUVsToPixelGrid(sel, res)
		a.setStatus(fmt.Sprintf("Snapped UVs to %dpx grid", res))
	}
	o.IsDirty = true
}

func faceUVPoly(f *mesh.Face, m *mesh.Data) []rl.Vector2 {
	out := make([]rl.Vector2, len(f.Indices))
	for i, vi := range f.Indices {
		out[i] = f.GetUV(i, m.Vertices[vi].UV)
	}
	return out
}

func viewportRay(localX, localY, vpW, vpH float32, cam rl.Camera3D) rl.Ray {
	if vpW < 1 {
		vpW = 1
	}
	if vpH < 1 {
		vpH = 1
	}
	fwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(fwd, cam.Up))
	up := rl.Vector3CrossProduct(right, fwd)
	aspect := vpW / vpH
	ndcX := (2.0*localX/vpW - 1.0) * aspect
	ndcY := 1.0 - 2.0*localY/vpH
	tanHalf := float32(math.Tan(float64(cam.Fovy) * math.Pi / 360.0))
	dir := rl.Vector3Normalize(rl.Vector3Add(
		fwd,
		rl.Vector3Add(rl.Vector3Scale(right, ndcX*tanHalf), rl.Vector3Scale(up, ndcY*tanHalf)),
	))
	return rl.Ray{Position: cam.Position, Direction: dir}
}

func raycastObjectUV(o *mesh.Object, ray rl.Ray, objects []mesh.Object) (hit bool, faceIdx int, uv rl.Vector2) {
	m := o.GetActiveMesh()
	bestD := float32(1e9)
	faceIdx = -1
	for fi, f := range m.Faces {
		if len(f.Indices) < 3 {
			continue
		}
		p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, objects)
		uv0 := f.GetUV(0, m.Vertices[f.Indices[0]].UV)
		for j := 1; j < len(f.Indices)-1; j++ {
			p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, objects)
			p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, objects)
			uv1 := f.GetUV(j, m.Vertices[f.Indices[j]].UV)
			uv2 := f.GetUV(j+1, m.Vertices[f.Indices[j+1]].UV)

			c := rl.GetRayCollisionTriangle(ray, p0, p1, p2)
			if !c.Hit && o.Material.DoubleSided {
				c = rl.GetRayCollisionTriangle(ray, p0, p2, p1)
				if c.Hit && c.Distance < bestD {
					bestD = c.Distance
					faceIdx = fi
					uv = baryUV(c.Point, p0, p2, p1, uv0, uv2, uv1)
					hit = true
				}
				continue
			}
			if c.Hit && c.Distance < bestD {
				bestD = c.Distance
				faceIdx = fi
				uv = baryUV(c.Point, p0, p1, p2, uv0, uv1, uv2)
				hit = true
			}
		}
	}
	return hit, faceIdx, uv
}

func baryUV(p, a, b, c rl.Vector3, ua, ub, uc rl.Vector2) rl.Vector2 {
	v0 := rl.Vector3Subtract(b, a)
	v1 := rl.Vector3Subtract(c, a)
	v2 := rl.Vector3Subtract(p, a)
	d00 := rl.Vector3DotProduct(v0, v0)
	d01 := rl.Vector3DotProduct(v0, v1)
	d11 := rl.Vector3DotProduct(v1, v1)
	d20 := rl.Vector3DotProduct(v2, v0)
	d21 := rl.Vector3DotProduct(v2, v1)
	denom := d00*d11 - d01*d01
	if math.Abs(float64(denom)) < 1e-8 {
		return ua
	}
	v := (d11*d20 - d01*d21) / denom
	w := (d00*d21 - d01*d20) / denom
	u := 1.0 - v - w
	return rl.Vector2{
		X: ua.X*u + ub.X*v + uc.X*w,
		Y: ua.Y*u + ub.Y*v + uc.Y*w,
	}
}

func safeFilename(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "texture"
	}
	return b.String()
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

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
