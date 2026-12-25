package render

import (
	"fmt"
	"math"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// WorldLighting controls the ambient, key, fill, and rim lighting of the 3D viewport.
type WorldLighting struct {
	Enabled       bool       // false renders flat / unlit base colors
	Ambient       float32    // ambient strength (0..1.5)
	AmbientColor  [3]float32 // ambient tint (RGB 0..1)
	KeyDir        rl.Vector3 // world-space direction toward key light
	KeyIntensity  float32    // key light strength (0..2.0)
	KeyColor      [3]float32 // key light color (RGB 0..1)
	FillDir       rl.Vector3 // world-space direction toward fill/bounce light
	FillIntensity float32    // fill light strength (0..1.5)
	FillColor     [3]float32 // fill light color (RGB 0..1)
	Fresnel       float32    // rim/fresnel highlight intensity (0..1.0)
	Exposure      float32    // final light ceiling / multiplier (default 1.25)
}

// DefaultWorldLighting returns the standard neutral studio lighting rig.
func DefaultWorldLighting() WorldLighting {
	return WorldLighting{
		Enabled:       true,
		Ambient:       0.38,
		AmbientColor:  [3]float32{1, 1, 1},
		KeyDir:        rl.Vector3Normalize(rl.Vector3{X: 0.45, Y: 0.85, Z: 0.55}),
		KeyIntensity:  0.55,
		KeyColor:      [3]float32{1, 1, 1},
		FillDir:       rl.Vector3Normalize(rl.Vector3{X: -0.5, Y: -0.3, Z: -0.6}),
		FillIntensity: 0.20,
		FillColor:     [3]float32{1, 1, 1},
		Fresnel:       0.22,
		Exposure:      1.25,
	}
}

// PresetLighting returns a named world lighting preset.
func PresetLighting(name string) WorldLighting {
	switch name {
	case "Daylight":
		return WorldLighting{
			Enabled:       true,
			Ambient:       0.46,
			AmbientColor:  [3]float32{0.82, 0.91, 1.0},
			KeyDir:        rl.Vector3Normalize(rl.Vector3{X: 0.55, Y: 0.90, Z: 0.35}),
			KeyIntensity:  0.78,
			KeyColor:      [3]float32{1.0, 0.96, 0.88},
			FillDir:       rl.Vector3Normalize(rl.Vector3{X: -0.5, Y: 0.25, Z: -0.6}),
			FillIntensity: 0.26,
			FillColor:     [3]float32{0.68, 0.84, 1.0},
			Fresnel:       0.14,
			Exposure:      1.35,
		}
	case "Warm":
		return WorldLighting{
			Enabled:       true,
			Ambient:       0.34,
			AmbientColor:  [3]float32{1.0, 0.86, 0.72},
			KeyDir:        rl.Vector3Normalize(rl.Vector3{X: 0.75, Y: 0.50, Z: 0.45}),
			KeyIntensity:  0.72,
			KeyColor:      [3]float32{1.0, 0.80, 0.58},
			FillDir:       rl.Vector3Normalize(rl.Vector3{X: -0.6, Y: -0.1, Z: -0.5}),
			FillIntensity: 0.24,
			FillColor:     [3]float32{0.72, 0.78, 1.0},
			Fresnel:       0.26,
			Exposure:      1.30,
		}
	case "Cool":
		return WorldLighting{
			Enabled:       true,
			Ambient:       0.34,
			AmbientColor:  [3]float32{0.70, 0.82, 1.0},
			KeyDir:        rl.Vector3Normalize(rl.Vector3{X: -0.4, Y: 0.82, Z: 0.6}),
			KeyIntensity:  0.68,
			KeyColor:      [3]float32{0.80, 0.93, 1.0},
			FillDir:       rl.Vector3Normalize(rl.Vector3{X: 0.6, Y: -0.2, Z: -0.6}),
			FillIntensity: 0.28,
			FillColor:     [3]float32{0.58, 0.66, 0.98},
			Fresnel:       0.32,
			Exposure:      1.30,
		}
	case "Dramatic":
		return WorldLighting{
			Enabled:       true,
			Ambient:       0.14,
			AmbientColor:  [3]float32{0.62, 0.68, 0.85},
			KeyDir:        rl.Vector3Normalize(rl.Vector3{X: 0.80, Y: 0.55, Z: 0.35}),
			KeyIntensity:  1.05,
			KeyColor:      [3]float32{1.0, 0.94, 0.84},
			FillDir:       rl.Vector3Normalize(rl.Vector3{X: -0.7, Y: 0.1, Z: -0.7}),
			FillIntensity: 0.16,
			FillColor:     [3]float32{0.40, 0.62, 1.0},
			Fresnel:       0.42,
			Exposure:      1.35,
		}
	case "Flat":
		l := DefaultWorldLighting()
		l.Enabled = false
		return l
	default:
		return DefaultWorldLighting()
	}
}

// StudioLighting calculates high-visibility studio lighting using default settings.
func StudioLighting(baseColor [4]float32, normal rl.Vector3, viewDir rl.Vector3, isHovered, isSelected bool) rl.Color {
	return StudioLightingWithSettings(baseColor, normal, viewDir, isHovered, isSelected, DefaultWorldLighting())
}

// StudioLightingWithSettings computes lit surface color using configurable world lighting.
func StudioLightingWithSettings(baseColor [4]float32, normal rl.Vector3, viewDir rl.Vector3, isHovered, isSelected bool, lighting WorldLighting) rl.Color {
	var r, g, b float32
	if !lighting.Enabled {
		r, g, b = baseColor[0], baseColor[1], baseColor[2]
	} else {
		nLen := rl.Vector3Length(normal)
		if nLen > 0.0001 {
			normal = rl.Vector3Scale(normal, 1.0/nLen)
		} else {
			normal = rl.Vector3{Y: 1}
		}

		vLen := rl.Vector3Length(viewDir)
		if vLen > 0.0001 {
			viewDir = rl.Vector3Scale(viewDir, 1.0/vLen)
		} else {
			viewDir = rl.Vector3{Z: 1}
		}

		keyDir := lighting.KeyDir
		if rl.Vector3Length(keyDir) < 0.0001 {
			keyDir = rl.Vector3{X: 0.45, Y: 0.85, Z: 0.55}
		}
		keyDir = rl.Vector3Normalize(keyDir)
		keyDot := float32(math.Max(0.0, float64(rl.Vector3DotProduct(normal, keyDir))))
		keyAmt := keyDot * lighting.KeyIntensity

		fillDir := lighting.FillDir
		if rl.Vector3Length(fillDir) < 0.0001 {
			fillDir = rl.Vector3{X: -0.5, Y: -0.3, Z: -0.6}
		}
		fillDir = rl.Vector3Normalize(fillDir)
		fillDot := float32(math.Max(0.0, float64(rl.Vector3DotProduct(normal, fillDir))))
		fillAmt := fillDot * lighting.FillIntensity

		fresnel := float32(math.Pow(math.Max(0.0, float64(1.0-rl.Vector3DotProduct(normal, viewDir))), 2.5)) * lighting.Fresnel

		lr := lighting.Ambient*lighting.AmbientColor[0] + keyAmt*lighting.KeyColor[0] + fillAmt*lighting.FillColor[0] + fresnel
		lg := lighting.Ambient*lighting.AmbientColor[1] + keyAmt*lighting.KeyColor[1] + fillAmt*lighting.FillColor[1] + fresnel
		lb := lighting.Ambient*lighting.AmbientColor[2] + keyAmt*lighting.KeyColor[2] + fillAmt*lighting.FillColor[2] + fresnel

		maxLight := lighting.Exposure
		if maxLight <= 0 {
			maxLight = 1.25
		}
		if lr > maxLight {
			lr = maxLight
		}
		if lg > maxLight {
			lg = maxLight
		}
		if lb > maxLight {
			lb = maxLight
		}

		r = baseColor[0] * lr
		g = baseColor[1] * lg
		b = baseColor[2] * lb
	}

	if isHovered {
		r = r*0.4 + 1.0*0.6
		g = g*0.4 + 0.85*0.6
		b = b*0.4 + 0.35*0.6
	} else if isSelected {
		r = r*0.85 + 1.0*0.15
		g = g*0.85 + 0.65*0.15
		b = b*0.85 + 0.25*0.15
	}

	clampByte := func(val float32) uint8 {
		if val > 1.0 {
			val = 1.0
		}
		if val < 0.0 {
			val = 0.0
		}
		return uint8(val * 255.0)
	}

	return rl.NewColor(clampByte(r), clampByte(g), clampByte(b), 255)
}

// MeshDrawOptions controls the universal textured mesh pass.
type MeshDrawOptions struct {
	HoveredFace int  // face index to highlight, -1 for none
	AllowHover  bool // whether hover highlight applies
	Selected    bool // object-level selection tint (object mode)
	// AlphaOverride replaces the computed alpha when > 0 (e.g. X-Ray).
	AlphaOverride uint8
	// Lighting overrides the default studio lighting when non-nil.
	Lighting *WorldLighting
}

// DrawObjectMesh renders any mesh — solid, vertex-colored, textured, or
// image plane — with studio lighting and UV mapping in a single pass.
// It binds the material texture (when present) and emits UV-mapped
// triangles via rlgl immediate mode, so textures ride on real geometry
// and follow every transform (G/R/S), modifier, and edit op. Opacity <= 0
// or > 1 is treated as fully opaque (legacy materials leave it at 0).
func DrawObjectMesh(o *mesh.Object, m *mesh.Data, viewDir rl.Vector3, objects []mesh.Object, opts MeshDrawOptions) {
	mat := o.Material
	hasTex := mat.HasTexture && mat.Texture.ID > 0
	if hasTex {
		rl.SetTexture(mat.Texture.ID)
	}

	opacity := mat.Opacity
	if opacity <= 0 || opacity > 1 {
		opacity = 1
	}

	lighting := DefaultWorldLighting()
	if opts.Lighting != nil {
		lighting = *opts.Lighting
	}

	rl.Begin(rl.Triangles)
	for fi, f := range m.Faces {
		if len(f.Indices) < 3 {
			continue
		}
		isHov := opts.AllowHover && fi == opts.HoveredFace
		col := StudioLightingWithSettings(mat.Color, f.Normal, viewDir, isHov, opts.Selected, lighting)
		col.A = uint8(float32(col.A) * opacity)
		if opts.AlphaOverride > 0 {
			col.A = opts.AlphaOverride
		}

		p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, objects)
		uv0 := f.GetUV(0, m.Vertices[f.Indices[0]].UV)

		// Fan triangulation for convex polygons (triangles, quads, n-gons).
		for j := 1; j < len(f.Indices)-1; j++ {
			p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, objects)
			p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, objects)
			uv1 := f.GetUV(j, m.Vertices[f.Indices[j]].UV)
			uv2 := f.GetUV(j+1, m.Vertices[f.Indices[j+1]].UV)

			emit := func(p rl.Vector3, uv rl.Vector2) {
				rl.Color4ub(col.R, col.G, col.B, col.A)
				rl.TexCoord2f(uv.X, uv.Y)
				rl.Vertex3f(p.X, p.Y, p.Z)
			}
			emit(p0, uv0)
			emit(p1, uv1)
			emit(p2, uv2)

			// Backface pass for double-sided materials (image planes).
			if mat.DoubleSided {
				emit(p0, uv0)
				emit(p2, uv2)
				emit(p1, uv1)
			}
		}
	}
	rl.End()

	if hasTex {
		rl.SetTexture(0)
	}
}

// DrawSelectionBox draws a world-space bounding-box outline around an
// object. Used as the selection indicator for textured objects (where
// per-edge highlights would fight the texture) and image planes.
func DrawSelectionBox(o *mesh.Object, m *mesh.Data, objects []mesh.Object, col rl.Color) {
	bb := m.GetBoundingBox()
	corners := [8]rl.Vector3{
		{X: bb.Min.X, Y: bb.Min.Y, Z: bb.Min.Z},
		{X: bb.Max.X, Y: bb.Min.Y, Z: bb.Min.Z},
		{X: bb.Max.X, Y: bb.Max.Y, Z: bb.Min.Z},
		{X: bb.Min.X, Y: bb.Max.Y, Z: bb.Min.Z},
		{X: bb.Min.X, Y: bb.Min.Y, Z: bb.Max.Z},
		{X: bb.Max.X, Y: bb.Min.Y, Z: bb.Max.Z},
		{X: bb.Max.X, Y: bb.Max.Y, Z: bb.Max.Z},
		{X: bb.Min.X, Y: bb.Max.Y, Z: bb.Max.Z},
	}
	var w [8]rl.Vector3
	for i, c := range corners {
		w[i] = o.TransformPointWorld(c, objects)
	}
	edges := [][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 0},
		{4, 5}, {5, 6}, {6, 7}, {7, 4},
		{0, 4}, {1, 5}, {2, 6}, {3, 7},
	}
	for _, e := range edges {
		rl.DrawLine3D(w[e[0]], w[e[1]], col)
	}
}

// DrawStudioGrid renders a clean viewport grid with X (Red) and Z (Blue) axes and unit ticks.
func DrawStudioGrid(slices int, spacing float32, showUnits bool) {
	halfSlices := slices / 2
	totalSize := float32(halfSlices) * spacing

	gridColor := rl.NewColor(60, 65, 75, 120)
	gridSubColor := rl.NewColor(45, 48, 56, 80)

	for i := -halfSlices; i <= halfSlices; i++ {
		pos := float32(i) * spacing
		c := gridSubColor
		if i%5 == 0 {
			c = gridColor
		}

		if i != 0 {
			rl.DrawLine3D(rl.Vector3{X: pos, Y: 0, Z: -totalSize}, rl.Vector3{X: pos, Y: 0, Z: totalSize}, c)
			rl.DrawLine3D(rl.Vector3{X: -totalSize, Y: 0, Z: pos}, rl.Vector3{X: totalSize, Y: 0, Z: pos}, c)
		}
	}

	// Colored Main Axes
	rl.DrawLine3D(rl.Vector3{X: -totalSize, Y: 0, Z: 0}, rl.Vector3{X: totalSize, Y: 0, Z: 0}, rl.NewColor(220, 60, 60, 220))  // X Axis
	rl.DrawLine3D(rl.Vector3{X: 0, Y: 0, Z: -totalSize}, rl.Vector3{X: 0, Y: 0, Z: totalSize}, rl.NewColor(60, 120, 240, 220)) // Z Axis

	if showUnits {
		for i := -halfSlices; i <= halfSlices; i++ {
			if i == 0 {
				continue
			}
			pos := float32(i) * spacing
			tickLen := float32(0.12)
			if i%5 == 0 {
				tickLen = 0.28
			}
			rl.DrawLine3D(rl.Vector3{X: pos, Y: 0, Z: -tickLen}, rl.Vector3{X: pos, Y: 0, Z: tickLen}, rl.NewColor(240, 90, 90, 230))
			rl.DrawLine3D(rl.Vector3{X: -tickLen, Y: 0, Z: pos}, rl.Vector3{X: tickLen, Y: 0, Z: pos}, rl.NewColor(90, 150, 255, 230))
		}
	}
}

// DrawAxisNumbers renders clear numeric coordinate labels directly on the grid axes.
func DrawAxisNumbers(cam rl.Camera3D, slices int, spacing float32) {
	screenW := float32(rl.GetScreenWidth())
	screenH := float32(rl.GetScreenHeight())
	halfSlices := slices / 2

	for i := -halfSlices; i <= halfSlices; i++ {
		if i == 0 || i%2 != 0 {
			continue
		}
		pos := float32(i) * spacing

		// X Axis Numbers (Red)
		spX := rl.GetWorldToScreen(rl.Vector3{X: pos, Y: 0, Z: 0}, cam)
		if spX.X > 20 && spX.X < screenW-20 && spX.Y > 20 && spX.Y < screenH-20 {
			txtX := fmt.Sprintf("%d", i)
			tw := rl.MeasureText(txtX, 10)
			rl.DrawRectangle(int32(spX.X)-tw/2-3, int32(spX.Y)-6, tw+6, 12, rl.NewColor(25, 28, 35, 200))
			rl.DrawText(txtX, int32(spX.X)-tw/2, int32(spX.Y)-5, 10, rl.NewColor(255, 120, 120, 255))
		}

		// Z Axis Numbers (Blue)
		spZ := rl.GetWorldToScreen(rl.Vector3{X: 0, Y: 0, Z: pos}, cam)
		if spZ.X > 20 && spZ.X < screenW-20 && spZ.Y > 20 && spZ.Y < screenH-20 {
			txtZ := fmt.Sprintf("%d", i)
			tw := rl.MeasureText(txtZ, 10)
			rl.DrawRectangle(int32(spZ.X)-tw/2-3, int32(spZ.Y)-6, tw+6, 12, rl.NewColor(25, 28, 35, 200))
			rl.DrawText(txtZ, int32(spZ.X)-tw/2, int32(spZ.Y)-5, 10, rl.NewColor(120, 180, 255, 255))
		}
	}
}
