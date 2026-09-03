package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
)

// GenerateUVCheckerTexture creates a high-visibility 1024x1024 diagnostic UV pattern
// featuring alternating tiles, quadrant tints (to immediately reveal flipped UVs),
// and sub-grid markers for texel density inspection.
func GenerateUVCheckerTexture(width, height int32, numTiles int32) rl.Texture2D {
	img := rl.GenImageColor(int(width), int(height), rl.White)
	tileW := width / numTiles
	tileH := height / numTiles

	for ty := int32(0); ty < numTiles; ty++ {
		for tx := int32(0); tx < numTiles; tx++ {
			isDark := (tx+ty)%2 == 1
			var col rl.Color
			if isDark {
				col = rl.NewColor(48, 54, 68, 255)
			} else {
				col = rl.NewColor(234, 238, 246, 255)
			}

			// Quadrant tints: visually expose flipped/mirrored UV charts
			if tx < numTiles/2 && ty < numTiles/2 {
				// Top-Left: Cyan tint
				col.R = uint8(float32(col.R)*0.82 + 20)
				col.G = uint8(float32(col.G)*0.82 + 55)
				col.B = uint8(float32(col.B)*0.82 + 85)
			} else if tx >= numTiles/2 && ty < numTiles/2 {
				// Top-Right: Emerald tint
				col.R = uint8(float32(col.R)*0.82 + 20)
				col.G = uint8(float32(col.G)*0.82 + 80)
				col.B = uint8(float32(col.B)*0.82 + 35)
			} else if tx < numTiles/2 && ty >= numTiles/2 {
				// Bottom-Left: Amber tint
				col.R = uint8(float32(col.R)*0.82 + 85)
				col.G = uint8(float32(col.G)*0.82 + 55)
				col.B = uint8(float32(col.B)*0.82 + 15)
			} else {
				// Bottom-Right: Magenta tint
				col.R = uint8(float32(col.R)*0.82 + 80)
				col.G = uint8(float32(col.G)*0.82 + 25)
				col.B = uint8(float32(col.B)*0.82 + 75)
			}

			x := tx * tileW
			y := ty * tileH
			rl.ImageDrawRectangle(img, x, y, tileW, tileH, col)

			// Sub-tile center dot for multi-scale texel inspection
			innerW := tileW / 4
			innerH := tileH / 4
			innerCol := rl.NewColor(255-col.R, 255-col.G, 255-col.B, 160)
			rl.ImageDrawRectangle(img, x+tileW/2-innerW/2, y+tileH/2-innerH/2, innerW, innerH, innerCol)

			// Outline tile borders
			rl.ImageDrawRectangleLines(img, rl.Rectangle{X: float32(x), Y: float32(y), Width: float32(tileW), Height: float32(tileH)}, 1, rl.NewColor(25, 28, 36, 140))
		}
	}

	// Main U=0.5 and V=0.5 axis crosshair dividers
	rl.ImageDrawLine(img, width/2, 0, width/2, height, rl.NewColor(240, 60, 60, 255))
	rl.ImageDrawLine(img, 0, height/2, width, height/2, rl.NewColor(60, 140, 240, 255))

	tex := rl.LoadTextureFromImage(img)
	rl.UnloadImage(img)
	return tex
}

func (t *UVTool) ToggleCheckerMap(ctx *engine.Context) {
	t.Canvas.ShowCheckerMap = !t.Canvas.ShowCheckerMap
	t.syncCheckerWithScene(ctx)
	if t.Canvas.ShowCheckerMap {
		t.showBanner("Enabled UV Checker Map (Press C to toggle)")
	} else {
		t.showBanner("Disabled UV Checker Map")
	}
}

func (t *UVTool) syncCheckerWithScene(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}

	if t.Canvas.ShowCheckerMap {
		if !t.HasCheckerTex {
			density := t.Canvas.CheckerDensity
			if density <= 0 {
				density = 16
			}
			t.CheckerTex = GenerateUVCheckerTexture(1024, 1024, density)
			t.HasCheckerTex = true
		}
		if t.CheckerAttachedObj != obj.ID {
			// Restore the previously attached object before moving on,
			// so the diagnostic texture never leaks onto other objects.
			if t.CheckerAttachedObj != -1 {
				for i := range ctx.Objects {
					if ctx.Objects[i].ID == t.CheckerAttachedObj {
						ctx.Objects[i].Material.Texture = t.BackupTexture
						ctx.Objects[i].Material.HasTexture = t.BackupHasTexture
						ctx.Objects[i].Material.TexturePath = t.BackupTexturePath
						break
					}
				}
			}
			t.BackupTexture = obj.Material.Texture
			t.BackupHasTexture = obj.Material.HasTexture
			t.BackupTexturePath = obj.Material.TexturePath
			obj.Material.Texture = t.CheckerTex
			obj.Material.HasTexture = true
			t.CheckerAttachedObj = obj.ID
		}
	} else {
		if t.CheckerAttachedObj != -1 {
			for i := range ctx.Objects {
				if ctx.Objects[i].ID == t.CheckerAttachedObj {
					ctx.Objects[i].Material.Texture = t.BackupTexture
					ctx.Objects[i].Material.HasTexture = t.BackupHasTexture
					ctx.Objects[i].Material.TexturePath = t.BackupTexturePath
					break
				}
			}
			t.CheckerAttachedObj = -1
		}
	}
}
