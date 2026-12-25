package main

import (
	"image/color"
	"path/filepath"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestPaintCanvasDrawToolsAndUndo(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}

	c := NewPaintCanvas(16, 16, white)
	c.PushUndo()
	c.StampPixel(4, 4, 1, red, false)
	if c.GetPixel(4, 4) != red {
		t.Fatalf("expected red pixel at (4,4), got %+v", c.GetPixel(4, 4))
	}
	if !c.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	if c.GetPixel(4, 4) != white {
		t.Fatalf("expected Undo to restore white, got %+v", c.GetPixel(4, 4))
	}
	if !c.Redo() {
		t.Fatal("expected Redo to succeed")
	}
	if c.GetPixel(4, 4) != red {
		t.Fatalf("expected Redo to restore red, got %+v", c.GetPixel(4, 4))
	}

	c.DrawRect(0, 0, 7, 7, 1, blue, true, true)
	if c.GetPixel(2, 2) != blue || c.GetPixel(10, 10) != white {
		t.Fatal("filled rect bounds mismatch")
	}

	n := c.FloodFill(12, 12, red, 0)
	if n == 0 || c.GetPixel(15, 15) != red || c.GetPixel(2, 2) != blue {
		t.Fatalf("flood fill unexpected: n=%d (15,15)=%+v (2,2)=%+v", n, c.GetPixel(15, 15), c.GetPixel(2, 2))
	}
}

func TestPaintCanvasUVFillResizeAndPNG(t *testing.T) {
	bg := color.NRGBA{R: 20, G: 20, B: 24, A: 255}
	green := color.NRGBA{R: 22, G: 184, B: 72, A: 255}

	c := NewPaintCanvas(32, 32, bg)
	filled := c.FillPolygonUV([]rl.Vector2{
		{X: 0.25, Y: 0.25},
		{X: 0.75, Y: 0.25},
		{X: 0.75, Y: 0.75},
		{X: 0.25, Y: 0.75},
	}, green)
	if filled == 0 {
		t.Fatal("expected FillPolygonUV to fill texels")
	}
	if c.GetPixel(16, 16) != green || c.GetPixel(1, 1) != bg {
		t.Fatal("UV polygon fill missed expected pixels")
	}

	c.Resize(16, 16, true)
	if c.Width != 16 || c.Height != 16 || c.GetPixel(8, 8) != green {
		t.Fatalf("nearest resize failed: %dx%d center=%+v", c.Width, c.Height, c.GetPixel(8, 8))
	}

	out := filepath.Join(t.TempDir(), "face.png")
	if err := c.SavePNG(out); err != nil {
		t.Fatalf("SavePNG failed: %v", err)
	}
	loaded, err := LoadCanvasImage(out)
	if err != nil {
		t.Fatalf("LoadCanvasImage failed: %v", err)
	}
	if loaded.Width != 16 || loaded.Height != 16 || loaded.GetPixel(8, 8) != green {
		t.Fatalf("PNG round-trip mismatch: %dx%d center=%+v", loaded.Width, loaded.Height, loaded.GetPixel(8, 8))
	}
}
