package mesh

import (
	rl "github.com/gen2brain/raylib-go/raylib"
)

type ModifierItem interface {
	ID() string
	Type() string
	IsEnabled() bool
	SetEnabled(v bool)
	ShowInEditMode() bool
	Process(input *Data) Data
	DrawUI() (changed bool)
	Clone() ModifierItem
}

type Material struct {
	Color       [4]float32
	Roughness   float32
	Metallic    float32
	Texture     rl.Texture2D
	HasTexture  bool
	TexturePath string
	Opacity     float32
	DoubleSided bool
}

type Object struct {
	ID             int
	Name           string
	ParentID       int
	Position       rl.Vector3
	Rotation       rl.Vector3
	Scale          rl.Vector3
	Visible        bool
	Selectable     bool
	Wireframe      bool
	Mesh           Data
	DerivedMesh    Data
	SkinnedMesh    Data
	HasSkinnedPose bool
	RigName        string
	AttachedBone   string
	Modifiers      []ModifierItem
	IsDirty        bool
	Material       Material

	// Optional Groot world-editor metadata (unused by .mac / .obj workflows).
	SourceKind string // "", "mac", "glb", "cube", "plane"
	SourcePath string // relative path in GROOT_ASSET_DIR (for "glb")
	Tag        string // optional gameplay tag ("wall", "spawn", "enemy", etc.)
}

func (o *Object) EvaluateModifiers() {
	if !o.IsDirty && len(o.DerivedMesh.Vertices) > 0 {
		return
	}
	res := o.Mesh
	for _, mod := range o.Modifiers {
		if mod != nil && mod.IsEnabled() {
			res = mod.Process(&res)
		}
	}
	o.DerivedMesh = res
	o.IsDirty = false
}

func (o *Object) GetBindMesh() *Data {
	if len(o.Modifiers) > 0 {
		o.EvaluateModifiers()
		return &o.DerivedMesh
	}
	return &o.Mesh
}

func (o *Object) GetActiveMesh() *Data {
	if o.HasSkinnedPose && len(o.SkinnedMesh.Vertices) > 0 {
		return &o.SkinnedMesh
	}
	return o.GetBindMesh()
}

func (o *Object) GetLocalMatrix() rl.Matrix {
	m := rl.MatrixScale(o.Scale.X, o.Scale.Y, o.Scale.Z)
	m = rl.MatrixMultiply(m, rl.MatrixRotateXYZ(rl.Vector3{
		X: o.Rotation.X * rl.Deg2rad,
		Y: o.Rotation.Y * rl.Deg2rad,
		Z: o.Rotation.Z * rl.Deg2rad,
	}))
	m = rl.MatrixMultiply(m, rl.MatrixTranslate(o.Position.X, o.Position.Y, o.Position.Z))
	return m
}

func (o *Object) GetWorldMatrix(objects []Object) rl.Matrix {
	local := o.GetLocalMatrix()
	if o.ParentID <= 0 {
		return local
	}
	for i := range objects {
		if objects[i].ID == o.ParentID {
			parentMat := objects[i].GetWorldMatrix(objects)
			return rl.MatrixMultiply(local, parentMat)
		}
	}
	return local
}

func (o *Object) TransformPoint(p rl.Vector3) rl.Vector3 {
	return rl.Vector3Transform(p, o.GetLocalMatrix())
}

func (o *Object) TransformPointWorld(p rl.Vector3, objects []Object) rl.Vector3 {
	return rl.Vector3Transform(p, o.GetWorldMatrix(objects))
}

func (o *Object) Raycast(ray rl.Ray) (hit bool, dist float32, faceIdx int) {
	m := o.GetActiveMesh()
	best := float32(1e9)
	hitIdx := -1
	for i, f := range m.Faces {
		if len(f.Indices) < 3 {
			continue
		}
		p0 := o.TransformPoint(m.Vertices[f.Indices[0]].Position)
		for j := 1; j < len(f.Indices)-1; j++ {
			p1 := o.TransformPoint(m.Vertices[f.Indices[j]].Position)
			p2 := o.TransformPoint(m.Vertices[f.Indices[j+1]].Position)
			c := rl.GetRayCollisionTriangle(ray, p0, p1, p2)
			if c.Hit && c.Distance < best {
				best = c.Distance
				hitIdx = i
			}
			c2 := rl.GetRayCollisionTriangle(ray, p0, p2, p1)
			if c2.Hit && c2.Distance < best {
				best = c2.Distance
				hitIdx = i
			}
		}
	}
	if hitIdx != -1 {
		return true, best, hitIdx
	}
	return false, 0, -1
}

func (o *Object) RaycastWorld(ray rl.Ray, objects []Object) (hit bool, dist float32, faceIdx int) {
	m := o.GetActiveMesh()
	best := float32(1e9)
	hitIdx := -1
	for i, f := range m.Faces {
		if len(f.Indices) < 3 {
			continue
		}
		p0 := o.TransformPointWorld(m.Vertices[f.Indices[0]].Position, objects)
		for j := 1; j < len(f.Indices)-1; j++ {
			p1 := o.TransformPointWorld(m.Vertices[f.Indices[j]].Position, objects)
			p2 := o.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, objects)
			c := rl.GetRayCollisionTriangle(ray, p0, p1, p2)
			if c.Hit && c.Distance < best {
				best = c.Distance
				hitIdx = i
			}
			c2 := rl.GetRayCollisionTriangle(ray, p0, p2, p1)
			if c2.Hit && c2.Distance < best {
				best = c2.Distance
				hitIdx = i
			}
		}
	}
	if hitIdx != -1 {
		return true, best, hitIdx
	}
	return false, 0, -1
}
