package render

import (
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type AxisPlane int

const (
	PlaneFront  AxisPlane = iota
	PlaneBack
	PlaneRight
	PlaneLeft
	PlaneTop
	PlaneBottom
)

func (p AxisPlane) String() string {
	switch p {
	case PlaneFront:
		return "Front (Num 1)"
	case PlaneBack:
		return "Back (Ctrl+Num 1)"
	case PlaneRight:
		return "Right (Num 3)"
	case PlaneLeft:
		return "Left (Ctrl+Num 3)"
	case PlaneTop:
		return "Top (Num 7)"
	case PlaneBottom:
		return "Bottom (Ctrl+Num 7)"
	default:
		return "Custom"
	}
}

type ReferenceImage struct {
	ID        int
	Name      string
	FilePath  string
	Texture   rl.Texture2D
	Plane     AxisPlane
	Opacity   float32
	Offset    rl.Vector2
	Scale     float32
	DepthMode int
	Visible   bool
	Loaded    bool
}

type ReferenceManager struct {
	Images []ReferenceImage
	NextID int
}

func NewReferenceManager() *ReferenceManager {
	return &ReferenceManager{
		Images: make([]ReferenceImage, 0),
	}
}

func (rm *ReferenceManager) LoadImage(path string, plane AxisPlane) int {
	tex := rl.LoadTexture(path)
	if tex.ID == 0 {
		return -1
	}
	rm.NextID++
	name := filepath.Base(path)
	ref := ReferenceImage{
		ID:       rm.NextID,
		Name:     name,
		FilePath: path,
		Texture:  tex,
		Plane:    plane,
		Opacity:  0.65,
		Scale:    10.0,
		Visible:  true,
		Loaded:   true,
	}
	rm.Images = append(rm.Images, ref)
	return ref.ID
}

func (rm *ReferenceManager) RemoveImage(id int) {
	var remaining []ReferenceImage
	for _, img := range rm.Images {
		if img.ID == id {
			if img.Loaded {
				rl.UnloadTexture(img.Texture)
			}
		} else {
			remaining = append(remaining, img)
		}
	}
	rm.Images = remaining
}

func (rm *ReferenceManager) Draw3D() {
	for _, img := range rm.Images {
		if !img.Visible || !img.Loaded || img.Opacity <= 0 {
			continue
		}

		alpha := uint8(img.Opacity * 255.0)
		tint := rl.NewColor(255, 255, 255, alpha)
		w := img.Scale
		h := img.Scale * (float32(img.Texture.Height) / float32(img.Texture.Width))

		rl.PushMatrix()
		switch img.Plane {
		case PlaneFront:
			rl.DrawBillboardRec(
				rl.Camera3D{Position: rl.Vector3{Z: 100}},
				img.Texture,
				rl.NewRectangle(0, 0, float32(img.Texture.Width), float32(img.Texture.Height)),
				rl.Vector3{X: img.Offset.X, Y: img.Offset.Y, Z: 0},
				rl.NewVector2(w, h), tint,
			)
		case PlaneRight:
			rl.Rotatef(90, 0, 1, 0)
			rl.DrawBillboardRec(
				rl.Camera3D{Position: rl.Vector3{X: 100}},
				img.Texture,
				rl.NewRectangle(0, 0, float32(img.Texture.Width), float32(img.Texture.Height)),
				rl.Vector3{X: 0, Y: img.Offset.Y, Z: img.Offset.X},
				rl.NewVector2(w, h), tint,
			)
		case PlaneTop:
			rl.Rotatef(90, 1, 0, 0)
			rl.DrawBillboardRec(
				rl.Camera3D{Position: rl.Vector3{Y: 100}},
				img.Texture,
				rl.NewRectangle(0, 0, float32(img.Texture.Width), float32(img.Texture.Height)),
				rl.Vector3{X: img.Offset.X, Y: 0, Z: img.Offset.Y},
				rl.NewVector2(w, h), tint,
			)
		}
		rl.PopMatrix()
	}
}
