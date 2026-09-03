package engine

import (
	"macaron/pkg/camera"
	"macaron/pkg/mesh"
	"macaron/pkg/project"
	"macaron/pkg/undo"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type RenderMode int

const (
	RenderModeDefault RenderMode = iota
	RenderModeWireframe
	RenderModeObject
	RenderModeXRay
	RenderModeCustom
)

type Context struct {
	Project    *project.Project
	Camera     *camera.Viewport
	Objects    []mesh.Object
	NextID     int
	SelID      int
	RenderMode RenderMode

	History undo.Stack

	RayHit      bool
	HitPos      rl.Vector3
	HitNormal   rl.Vector3
	HoveredFace int
	HoveredVert int

	StatusMsg   string
	StatusTimer float32

	ShowAxisUnits  bool
	AllowFaceHover bool

	// Engine-level mutual exclusion lock for active modal operations
	IsOperationBusy bool
}

func (c *Context) ActiveObject() *mesh.Object {
	for i := range c.Objects {
		if c.Objects[i].ID == c.SelID {
			return &c.Objects[i]
		}
	}
	return nil
}

func (c *Context) AddObject(name string, m mesh.Data) {
	c.NextID++
	o := mesh.Object{
		ID: c.NextID, Name: name, Position: rl.Vector3{Y: 1}, Scale: rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible: true, Selectable: true, Mesh: m, Material: mesh.Material{Color: [4]float32{0.82, 0.82, 0.84, 1}, Roughness: 0.4, Metallic: 0.1, Opacity: 1.0},
		IsDirty: true,
	}
	c.Objects = append(c.Objects, o)
	c.SelID = o.ID
	c.History.Save(c.Objects, c.SelID)
}

func (c *Context) AddTexturedPlane(name string, tex rl.Texture2D, texPath string, pos rl.Vector3) {
	c.NextID++
	aspect := float32(tex.Height) / float32(tex.Width)
	if aspect == 0 {
		aspect = 1.0
	}
	baseWidth := float32(4.0)
	baseHeight := baseWidth * aspect

	planeMesh := mesh.TexturedPlane(baseWidth, baseHeight)
	o := mesh.Object{
		ID: c.NextID, Name: name, Position: pos, Scale: rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible: true, Selectable: true, Mesh: planeMesh,
		Material: mesh.Material{
			Texture:     tex,
			HasTexture:  true,
			TexturePath: texPath,
			Opacity:     0.85,
			DoubleSided: true,
			Color:       [4]float32{1, 1, 1, 1},
		},
		IsDirty: true,
	}
	c.Objects = append(c.Objects, o)
	c.SelID = o.ID
	c.History.Save(c.Objects, c.SelID)
}

func (c *Context) SetStatus(s string) { c.StatusMsg = s; c.StatusTimer = 3 }
