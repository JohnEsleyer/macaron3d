package render

import (
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type ImagePlane struct {
	ID       int
	Name     string
	FilePath string
	Texture  rl.Texture2D
	Position rl.Vector3
	Rotation rl.Vector3
	Scale    rl.Vector2
	Opacity  float32
	Visible  bool
	Loaded   bool
}

type ImagePlaneManager struct {
	Images []ImagePlane
	NextID int
}

func NewImagePlaneManager() *ImagePlaneManager {
	return &ImagePlaneManager{
		Images: make([]ImagePlane, 0),
	}
}

// ScanAvailableTextures returns all image filenames found inside the textures/ folder
func ScanAvailableTextures(projectRoot string) []string {
	texDir := filepath.Join(projectRoot, "textures")
	entries, err := os.ReadDir(texDir)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".bmp" || ext == ".tga" {
			files = append(files, e.Name())
		}
	}
	return files
}

func (im *ImagePlaneManager) SummonImage(path string, pos rl.Vector3) int {
	tex := rl.LoadTexture(path)
	if tex.ID == 0 {
		return -1
	}
	im.NextID++
	name := filepath.Base(path)
	aspect := float32(tex.Height) / float32(tex.Width)
	if aspect == 0 {
		aspect = 1.0
	}
	baseWidth := float32(4.0)

	plane := ImagePlane{
		ID:       im.NextID,
		Name:     name,
		FilePath: path,
		Texture:  tex,
		Position: pos,
		Rotation: rl.Vector3{},
		Scale:    rl.Vector2{X: baseWidth, Y: baseWidth * aspect},
		Opacity:  0.85,
		Visible:  true,
		Loaded:   true,
	}
	im.Images = append(im.Images, plane)
	return plane.ID
}

func (im *ImagePlaneManager) RemoveImage(id int) {
	var remaining []ImagePlane
	for _, img := range im.Images {
		if img.ID == id {
			if img.Loaded {
				rl.UnloadTexture(img.Texture)
			}
		} else {
			remaining = append(remaining, img)
		}
	}
	im.Images = remaining
}

func (im *ImagePlaneManager) Draw3D() {
	for _, img := range im.Images {
		if !img.Visible || !img.Loaded || img.Opacity <= 0 {
			continue
		}

		alpha := uint8(img.Opacity * 255.0)
		tint := rl.NewColor(255, 255, 255, alpha)

		rl.PushMatrix()
		rl.Translatef(img.Position.X, img.Position.Y, img.Position.Z)
		rl.Rotatef(img.Rotation.Y, 0, 1, 0)
		rl.Rotatef(img.Rotation.X, 1, 0, 0)
		rl.Rotatef(img.Rotation.Z, 0, 0, 1)

		w := img.Scale.X
		h := img.Scale.Y
		hw := w * 0.5
		hh := h * 0.5

		rl.DrawTexturePro(
			img.Texture,
			rl.NewRectangle(0, 0, float32(img.Texture.Width), float32(img.Texture.Height)),
			rl.NewRectangle(-hw, -hh, w, h),
			rl.Vector2{},
			0,
			tint,
		)

		borderCol := rl.NewColor(100, 180, 255, uint8(img.Opacity*180))
		p0 := rl.Vector3{X: -hw, Y: -hh, Z: 0}
		p1 := rl.Vector3{X: hw, Y: -hh, Z: 0}
		p2 := rl.Vector3{X: hw, Y: hh, Z: 0}
		p3 := rl.Vector3{X: -hw, Y: hh, Z: 0}
		rl.DrawLine3D(p0, p1, borderCol)
		rl.DrawLine3D(p1, p2, borderCol)
		rl.DrawLine3D(p2, p3, borderCol)
		rl.DrawLine3D(p3, p0, borderCol)

		rl.PopMatrix()
	}
}
