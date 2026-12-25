package main

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const maxCanvasUndo = 32

// PaintCanvas is an RGBA pixel canvas independent of raylib so all drawing,
// resizing, flood-fill, UV polygon fill, and undo/redo operations are testable.
type PaintCanvas struct {
	Width   int
	Height  int
	Pixels  []color.NRGBA
	Dirty   bool
	Version int

	// Optional symmetry & polygon clipping.
	MirrorX bool
	MirrorY bool
	ClipUVs [][]rl.Vector2 // non-empty: only pixels inside at least one UV polygon are modified

	undoStack [][]color.NRGBA
	redoStack [][]color.NRGBA
}

func NewPaintCanvas(w, h int, bg color.NRGBA) *PaintCanvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	px := make([]color.NRGBA, w*h)
	for i := range px {
		px[i] = bg
	}
	return &PaintCanvas{
		Width:   w,
		Height:  h,
		Pixels:  px,
		Version: 1,
	}
}

func LoadCanvasImage(path string) (*PaintCanvas, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	c := NewPaintCanvas(w, h, color.NRGBA{})
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c.Pixels[y*w+x] = color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
		}
	}
	c.Dirty = false
	return c, nil
}

func (c *PaintCanvas) SavePNG(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	img := image.NewNRGBA(image.Rect(0, 0, c.Width, c.Height))
	for y := 0; y < c.Height; y++ {
		for x := 0; x < c.Width; x++ {
			img.SetNRGBA(x, y, c.Pixels[y*c.Width+x])
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return err
	}
	c.Dirty = false
	return nil
}

func (c *PaintCanvas) ToRLColors() []rl.Color {
	out := make([]rl.Color, len(c.Pixels))
	for i, p := range c.Pixels {
		out[i] = rl.Color{R: p.R, G: p.G, B: p.B, A: p.A}
	}
	return out
}

func (c *PaintCanvas) PushUndo() {
	snap := make([]color.NRGBA, len(c.Pixels))
	copy(snap, c.Pixels)
	c.undoStack = append(c.undoStack, snap)
	if len(c.undoStack) > maxCanvasUndo {
		c.undoStack = c.undoStack[len(c.undoStack)-maxCanvasUndo:]
	}
	c.redoStack = nil
}

func (c *PaintCanvas) Undo() bool {
	if len(c.undoStack) == 0 {
		return false
	}
	cur := make([]color.NRGBA, len(c.Pixels))
	copy(cur, c.Pixels)
	c.redoStack = append(c.redoStack, cur)
	prev := c.undoStack[len(c.undoStack)-1]
	c.undoStack = c.undoStack[:len(c.undoStack)-1]
	if len(prev) == len(c.Pixels) {
		copy(c.Pixels, prev)
	}
	c.Dirty = true
	c.Version++
	return true
}

func (c *PaintCanvas) Redo() bool {
	if len(c.redoStack) == 0 {
		return false
	}
	cur := make([]color.NRGBA, len(c.Pixels))
	copy(cur, c.Pixels)
	c.undoStack = append(c.undoStack, cur)
	nxt := c.redoStack[len(c.redoStack)-1]
	c.redoStack = c.redoStack[:len(c.redoStack)-1]
	if len(nxt) == len(c.Pixels) {
		copy(c.Pixels, nxt)
	}
	c.Dirty = true
	c.Version++
	return true
}

func (c *PaintCanvas) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.Width && y < c.Height
}

func (c *PaintCanvas) GetPixel(x, y int) color.NRGBA {
	if !c.InBounds(x, y) {
		return color.NRGBA{}
	}
	return c.Pixels[y*c.Width+x]
}

func (c *PaintCanvas) pointAllowed(x, y int) bool {
	if len(c.ClipUVs) == 0 {
		return true
	}
	u := (float32(x) + 0.5) / float32(c.Width)
	v := (float32(y) + 0.5) / float32(c.Height)
	for _, poly := range c.ClipUVs {
		if pointInPoly2D(u, v, poly) {
			return true
		}
	}
	return false
}

func pointInPoly2D(px, py float32, poly []rl.Vector2) bool {
	n := len(poly)
	if n < 3 {
		return false
	}
	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if (yi > py) != (yj > py) {
			t := (py - yi) / (yj - yi)
			if px < xi+t*(xj-xi) {
				inside = !inside
			}
		}
		j = i
	}
	return inside
}

func blendNRGBA(dst, src color.NRGBA, strength float32) color.NRGBA {
	sa := (float32(src.A) / 255.0) * strength
	if sa <= 0 {
		return dst
	}
	if sa >= 0.999 {
		return color.NRGBA{R: src.R, G: src.G, B: src.B, A: 255}
	}
	da := float32(dst.A) / 255.0
	oa := sa + da*(1-sa)
	if oa <= 1e-5 {
		return color.NRGBA{}
	}
	mix := func(sc, dc uint8) uint8 {
		v := (float32(sc)*sa + float32(dc)*da*(1-sa)) / oa
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	return color.NRGBA{
		R: mix(src.R, dst.R),
		G: mix(src.G, dst.G),
		B: mix(src.B, dst.B),
		A: uint8(math.Min(255, math.Max(0, float64(oa*255+0.5)))),
	}
}

func (c *PaintCanvas) setPixelRaw(x, y int, col color.NRGBA, strength float32, erase bool) {
	if !c.InBounds(x, y) || !c.pointAllowed(x, y) {
		return
	}
	idx := y*c.Width + x
	if erase {
		a := float32(col.A) / 255.0 * strength
		if a >= 0.999 {
			c.Pixels[idx] = color.NRGBA{}
		} else {
			rem := float32(c.Pixels[idx].A) * (1 - a)
			c.Pixels[idx].A = uint8(math.Max(0, float64(rem)))
		}
	} else {
		c.Pixels[idx] = blendNRGBA(c.Pixels[idx], col, strength)
	}
}

func (c *PaintCanvas) writeWithMirror(x, y int, col color.NRGBA, strength float32, erase bool) {
	c.setPixelRaw(x, y, col, strength, erase)
	mx := c.Width - 1 - x
	my := c.Height - 1 - y
	if c.MirrorX {
		c.setPixelRaw(mx, y, col, strength, erase)
	}
	if c.MirrorY {
		c.setPixelRaw(x, my, col, strength, erase)
	}
	if c.MirrorX && c.MirrorY {
		c.setPixelRaw(mx, my, col, strength, erase)
	}
}

func (c *PaintCanvas) Clear(col color.NRGBA) {
	c.PushUndo()
	for i := range c.Pixels {
		c.Pixels[i] = col
	}
	c.Dirty = true
	c.Version++
}

// Resize rescales the canvas to (newW, newH). nearest=true preserves crisp pixel art.
func (c *PaintCanvas) Resize(newW, newH int, nearest bool) {
	if newW < 1 || newH < 1 || (newW == c.Width && newH == c.Height) {
		return
	}
	c.undoStack = nil
	c.redoStack = nil
	next := make([]color.NRGBA, newW*newH)
	for y := 0; y < newH; y++ {
		for x := 0; x < newW; x++ {
			if nearest {
				sx := x * c.Width / newW
				sy := y * c.Height / newH
				if sx >= c.Width {
					sx = c.Width - 1
				}
				if sy >= c.Height {
					sy = c.Height - 1
				}
				next[y*newW+x] = c.Pixels[sy*c.Width+sx]
			} else {
				fx := (float32(x)+0.5)*float32(c.Width)/float32(newW) - 0.5
				fy := (float32(y)+0.5)*float32(c.Height)/float32(newH) - 0.5
				if fx < 0 {
					fx = 0
				}
				if fy < 0 {
					fy = 0
				}
				x0 := int(fx)
				y0 := int(fy)
				x1 := x0 + 1
				y1 := y0 + 1
				if x0 >= c.Width {
					x0 = c.Width - 1
				}
				if y0 >= c.Height {
					y0 = c.Height - 1
				}
				if x1 >= c.Width {
					x1 = c.Width - 1
				}
				if y1 >= c.Height {
					y1 = c.Height - 1
				}
				tx := fx - float32(x0)
				ty := fy - float32(y0)
				p00 := c.Pixels[y0*c.Width+x0]
				p10 := c.Pixels[y0*c.Width+x1]
				p01 := c.Pixels[y1*c.Width+x0]
				p11 := c.Pixels[y1*c.Width+x1]
				blerp := func(a, b, d, e uint8) uint8 {
					top := float32(a)*(1-tx) + float32(b)*tx
					bot := float32(d)*(1-tx) + float32(e)*tx
					return uint8(math.Min(255, math.Max(0, float64(top*(1-ty)+bot*ty+0.5))))
				}
				next[y*newW+x] = color.NRGBA{
					R: blerp(p00.R, p10.R, p01.R, p11.R),
					G: blerp(p00.G, p10.G, p01.G, p11.G),
					B: blerp(p00.B, p10.B, p01.B, p11.B),
					A: blerp(p00.A, p10.A, p01.A, p11.A),
				}
			}
		}
	}
	c.Width = newW
	c.Height = newH
	c.Pixels = next
	c.Dirty = true
	c.Version++
}

// StampPixel stamps a crisp square pixel brush (ideal for pixel art).
func (c *PaintCanvas) StampPixel(cx, cy, size int, col color.NRGBA, erase bool) {
	if size < 1 {
		size = 1
	}
	half := size / 2
	startX := cx - half
	startY := cy - half
	for dy := 0; dy < size; dy++ {
		for dx := 0; dx < size; dx++ {
			c.writeWithMirror(startX+dx, startY+dy, col, 1.0, erase)
		}
	}
	c.Dirty = true
	c.Version++
}

// StampBrush stamps a circular hard or soft brush dab.
func (c *PaintCanvas) StampBrush(cx, cy, size int, col color.NRGBA, hard, erase bool) {
	if size <= 1 {
		c.writeWithMirror(cx, cy, col, 1.0, erase)
		c.Dirty = true
		c.Version++
		return
	}
	rad := float32(size) * 0.5
	ri := int(math.Ceil(float64(rad)))
	for dy := -ri; dy <= ri; dy++ {
		for dx := -ri; dx <= ri; dx++ {
			dist := float32(math.Sqrt(float64(dx*dx + dy*dy)))
			if dist > rad {
				continue
			}
			str := float32(1.0)
			if !hard {
				t := dist / rad
				str = (1.0 - t*t)
			}
			c.writeWithMirror(cx+dx, cy+dy, col, str, erase)
		}
	}
	c.Dirty = true
	c.Version++
}

// DrawLine connects (x0, y0) to (x1, y1) with continuous brush or pixel stamps.
func (c *PaintCanvas) DrawLine(x0, y0, x1, y1, size int, col color.NRGBA, pixel, hard, erase bool) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	for {
		if pixel {
			c.StampPixel(x0, y0, size, col, erase)
		} else {
			c.StampBrush(x0, y0, size, col, hard, erase)
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func (c *PaintCanvas) DrawRect(x0, y0, x1, y1, size int, col color.NRGBA, filled, pixel bool) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if filled {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				c.writeWithMirror(x, y, col, 1.0, false)
			}
		}
		c.Dirty = true
		c.Version++
		return
	}
	c.DrawLine(x0, y0, x1, y0, size, col, pixel, true, false)
	c.DrawLine(x1, y0, x1, y1, size, col, pixel, true, false)
	c.DrawLine(x1, y1, x0, y1, size, col, pixel, true, false)
	c.DrawLine(x0, y1, x0, y0, size, col, pixel, true, false)
}

func (c *PaintCanvas) DrawCircle(x0, y0, x1, y1, size int, col color.NRGBA, filled, pixel bool) {
	cx := float64(x0+x1) * 0.5
	cy := float64(y0+y1) * 0.5
	rx := math.Abs(float64(x1-x0)) * 0.5
	ry := math.Abs(float64(y1-y0)) * 0.5
	if rx < 0.5 && ry < 0.5 {
		c.StampPixel(x0, y0, size, col, false)
		return
	}
	if filled {
		minX, maxX := int(math.Floor(cx-rx)), int(math.Ceil(cx+rx))
		minY, maxY := int(math.Floor(cy-ry)), int(math.Ceil(cy+ry))
		for y := minY; y <= maxY; y++ {
			for x := minX; x <= maxX; x++ {
				nx := 0.0
				if rx > 0 {
					nx = (float64(x) - cx) / rx
				}
				ny := 0.0
				if ry > 0 {
					ny = (float64(y) - cy) / ry
				}
				if nx*nx+ny*ny <= 1.0 {
					c.writeWithMirror(x, y, col, 1.0, false)
				}
			}
		}
		c.Dirty = true
		c.Version++
		return
	}
	steps := int(math.Max(24, (rx+ry)*4))
	prevX, prevY := int(math.Round(cx+rx)), int(math.Round(cy))
	for i := 1; i <= steps; i++ {
		ang := 2 * math.Pi * float64(i) / float64(steps)
		px := int(math.Round(cx + math.Cos(ang)*rx))
		py := int(math.Round(cy + math.Sin(ang)*ry))
		c.DrawLine(prevX, prevY, px, py, size, col, pixel, true, false)
		prevX, prevY = px, py
	}
}

func colorDist(a, b color.NRGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B)) + abs(int(a.A)-int(b.A))
}

// FloodFill performs a 4-connected BFS bucket fill starting at (sx, sy).
func (c *PaintCanvas) FloodFill(sx, sy int, col color.NRGBA, tolerance int) int {
	if !c.InBounds(sx, sy) || !c.pointAllowed(sx, sy) {
		return 0
	}
	target := c.GetPixel(sx, sy)
	if colorDist(target, col) == 0 {
		return 0
	}
	visited := make([]bool, c.Width*c.Height)
	type pt struct{ x, y int }
	queue := []pt{{sx, sy}}
	visited[sy*c.Width+sx] = true
	filled := 0
	tol := tolerance * 4

	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if !c.pointAllowed(p.x, p.y) {
			continue
		}
		idx := p.y*c.Width + p.x
		c.Pixels[idx] = col
		filled++

		for _, nb := range [4]pt{{p.x - 1, p.y}, {p.x + 1, p.y}, {p.x, p.y - 1}, {p.x, p.y + 1}} {
			if !c.InBounds(nb.x, nb.y) {
				continue
			}
			ni := nb.y*c.Width + nb.x
			if visited[ni] {
				continue
			}
			if colorDist(c.Pixels[ni], target) <= tol {
				visited[ni] = true
				queue = append(queue, nb)
			}
		}
	}
	if filled > 0 {
		c.Dirty = true
		c.Version++
	}
	return filled
}

// FillPolygonUV fills all texels covered by the given UV polygon (0..1 space).
func (c *PaintCanvas) FillPolygonUV(poly []rl.Vector2, col color.NRGBA) int {
	if len(poly) < 3 {
		return 0
	}
	minU, minV := poly[0].X, poly[0].Y
	maxU, maxV := poly[0].X, poly[0].Y
	for _, p := range poly[1:] {
		if p.X < minU {
			minU = p.X
		}
		if p.X > maxU {
			maxU = p.X
		}
		if p.Y < minV {
			minV = p.Y
		}
		if p.Y > maxV {
			maxV = p.Y
		}
	}
	x0 := int(math.Floor(float64(minU * float32(c.Width))))
	x1 := int(math.Ceil(float64(maxU * float32(c.Width))))
	y0 := int(math.Floor(float64(minV * float32(c.Height))))
	y1 := int(math.Ceil(float64(maxV * float32(c.Height))))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.Width {
		x1 = c.Width - 1
	}
	if y1 >= c.Height {
		y1 = c.Height - 1
	}
	count := 0
	for y := y0; y <= y1; y++ {
		v := (float32(y) + 0.5) / float32(c.Height)
		for x := x0; x <= x1; x++ {
			u := (float32(x) + 0.5) / float32(c.Width)
			if pointInPoly2D(u, v, poly) {
				c.Pixels[y*c.Width+x] = blendNRGBA(c.Pixels[y*c.Width+x], col, 1.0)
				count++
			}
		}
	}
	if count > 0 {
		c.Dirty = true
		c.Version++
	}
	return count
}
