package main

import (
	"io"
	"os"
	"path/filepath"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"
	"macaron/pkg/render"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func (t *EditTool) importReferenceFile(ctx *engine.Context, srcPath string, plane render.AxisPlane) {
	if _, err := os.Stat(srcPath); err != nil {
		t.showBanner("File not found: " + srcPath)
		return
	}

	refDir := filepath.Join(ctx.Project.Root, "references")
	_ = os.MkdirAll(refDir, 0755)
	destPath := filepath.Join(refDir, filepath.Base(srcPath))

	if srcPath != destPath {
		in, err := os.Open(srcPath)
		if err == nil {
			defer in.Close()
			out, err := os.Create(destPath)
			if err == nil {
				defer out.Close()
				_, _ = io.Copy(out, in)
			}
		}
	}

	ctx.References.LoadImage(destPath, plane)
	t.showBanner("Loaded reference into project: " + filepath.Base(destPath))
}

func (t *EditTool) duplicateSelection(ctx *engine.Context) {
	if t.Mode == ModeObject || t.ViewMode == ViewObject {
		var newObjs []mesh.Object
		newSelMap := make(map[int]bool)
		for id := range t.SelectedObjects {
			for _, o := range ctx.Objects {
				if o.ID == id {
					ctx.NextID++
					dup := o
					dup.ID = ctx.NextID
					dup.Name = o.Name + ".Copy"
					dup.Position = rl.Vector3Add(o.Position, rl.Vector3{X: 1, Z: 1})
					dup.Mesh.Vertices = append([]mesh.Vertex(nil), o.Mesh.Vertices...)
					dup.Mesh.Faces = make([]mesh.Face, len(o.Mesh.Faces))
					for fi, f := range o.Mesh.Faces {
						dup.Mesh.Faces[fi] = f
						dup.Mesh.Faces[fi].Indices = append([]int(nil), f.Indices...)
					}
					dup.Mesh.Edges = append([]mesh.Edge(nil), o.Mesh.Edges...)
					newObjs = append(newObjs, dup)
					newSelMap[dup.ID] = true
				}
			}
		}
		if len(newObjs) > 0 {
			ctx.Objects = append(ctx.Objects, newObjs...)
			ctx.SelID = newObjs[0].ID
			t.SelectedObjects = newSelMap
			ctx.History.Save(ctx.Objects, ctx.SelID)
			t.startModal(ctx, OpGrab)
			t.showBanner("Duplicated object(s) -> Grab mode")
		}
	}
}

func (t *EditTool) joinSelectedObjects(ctx *engine.Context) {
	if len(t.SelectedObjects) < 2 {
		t.showBanner("Join: Select at least 2 objects with Shift+Click")
		return
	}
	var toMerge []*mesh.Object
	var remaining []mesh.Object

	for i := range ctx.Objects {
		if t.SelectedObjects[ctx.Objects[i].ID] {
			toMerge = append(toMerge, &ctx.Objects[i])
		} else {
			remaining = append(remaining, ctx.Objects[i])
		}
	}

	mergedMesh := mesh.MergeObjects(toMerge)
	ctx.NextID++
	joinedObj := mesh.Object{
		ID:       ctx.NextID,
		Name:     toMerge[0].Name + ".Joined",
		Position: rl.Vector3{},
		Scale:    rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible:  true,
		Mesh:     mergedMesh,
		Material: toMerge[0].Material,
		IsDirty:  true,
	}
	ctx.Objects = append(remaining, joinedObj)
	ctx.SelID = joinedObj.ID
	t.SelectedObjects = map[int]bool{ctx.SelID: true}
	ctx.History.Save(ctx.Objects, ctx.SelID)
	t.showBanner("Joined objects into single mesh")
}

func (t *EditTool) separateSelection(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil || len(t.SelectedFaces) == 0 {
		t.showBanner("Separate: Select faces in Face mode to separate")
		return
	}
	sepMesh := obj.Mesh.SeparateSelectedFaces(t.SelectedFaces)
	if len(sepMesh.Faces) > 0 {
		ctx.NextID++
		newObj := mesh.Object{
			ID:       ctx.NextID,
			Name:     obj.Name + ".Part",
			Position: obj.Position,
			Rotation: obj.Rotation,
			Scale:    obj.Scale,
			Visible:  true,
			Mesh:     sepMesh,
			Material: obj.Material,
			IsDirty:  true,
		}
		ctx.Objects = append(ctx.Objects, newObj)
		t.clearSubSelections()
		ctx.History.Save(ctx.Objects, ctx.SelID)
		t.showBanner("Separated faces into new object")
	}
}

func (t *EditTool) dissolveSelection(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}
	if t.Mode == ModeEdge && len(t.SelectedEdges) > 0 {
		for ei := range t.SelectedEdges {
			if obj.Mesh.DissolveEdge(ei) {
				t.showBanner("Dissolved edge")
			} else {
				t.showBanner("Could not dissolve boundary edge")
			}
			break
		}
		t.SelectedEdges = make(map[int]bool)
		ctx.History.Save(ctx.Objects, ctx.SelID)
	} else if t.Mode == ModeVertex && len(t.SelectedVerts) > 0 {
		for vi := range t.SelectedVerts {
			obj.Mesh.DissolveOrDeleteVertex(vi)
			t.showBanner("Dissolved vertex")
			break
		}
		t.SelectedVerts = make(map[int]bool)
		ctx.History.Save(ctx.Objects, ctx.SelID)
	}
}

func (t *EditTool) hasChildren(ctx *engine.Context, id int) bool {
	for _, o := range ctx.Objects {
		if o.ParentID == id {
			return true
		}
	}
	return false
}

func (t *EditTool) addChildObject(ctx *engine.Context, parentID int, name string, m mesh.Data) {
	ctx.NextID++
	newObj := mesh.Object{
		ID:       ctx.NextID,
		Name:     name,
		ParentID: parentID,
		Position: rl.Vector3{Y: 1.5},
		Scale:    rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible:  true,
		Mesh:     m,
		Material: mesh.Material{Color: [4]float32{0.75, 0.78, 0.82, 1.0}},
		IsDirty:  true,
	}
	ctx.Objects = append(ctx.Objects, newObj)
	ctx.SelID = newObj.ID
	t.SelectedObjects = map[int]bool{newObj.ID: true}
	t.clearSubSelections()
	ctx.History.Save(ctx.Objects, ctx.SelID)
	t.showBanner("Added child node to scene")
}

func (t *EditTool) addModifierToActive(ctx *engine.Context, mod mesh.ModifierItem) {
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}
	obj.Modifiers = append(obj.Modifiers, mod)
	obj.IsDirty = true
	ctx.History.Save(ctx.Objects, ctx.SelID)
	t.showBanner("Added " + mod.Type() + " modifier")
}

func (t *EditTool) drawSilhouetteOutline(ctx *engine.Context, o *mesh.Object, col rl.Color) {
	camPos := ctx.Camera.Camera.Position
	m := o.GetActiveMesh()

	type EdgeFaces struct {
		Faces  []int
		V1, V2 int
	}
	edgeMap := make(map[[2]int]*EdgeFaces)

	for fi, f := range m.Faces {
		n := len(f.Indices)
		for i := 0; i < n; i++ {
			v1, v2 := f.Indices[i], f.Indices[(i+1)%n]
			k := [2]int{v1, v2}
			if v1 > v2 {
				k = [2]int{v2, v1}
			}
			if ef, ok := edgeMap[k]; ok {
				ef.Faces = append(ef.Faces, fi)
			} else {
				edgeMap[k] = &EdgeFaces{Faces: []int{fi}, V1: v1, V2: v2}
			}
		}
	}

	originWorld := o.TransformPointWorld(rl.Vector3{}, ctx.Objects)

	for _, ef := range edgeMap {
		if ef.V1 >= len(m.Vertices) || ef.V2 >= len(m.Vertices) {
			continue
		}
		p1 := o.TransformPointWorld(m.Vertices[ef.V1].Position, ctx.Objects)
		p2 := o.TransformPointWorld(m.Vertices[ef.V2].Position, ctx.Objects)
		mid := rl.Vector3Scale(rl.Vector3Add(p1, p2), 0.5)
		viewVec := rl.Vector3Subtract(camPos, mid)

		isSilhouette := false
		if len(ef.Faces) == 1 {
			f1 := m.Faces[ef.Faces[0]]
			norm1World := rl.Vector3Normalize(rl.Vector3Subtract(o.TransformPointWorld(f1.Normal, ctx.Objects), originWorld))
			if rl.Vector3DotProduct(norm1World, viewVec) > 0 {
				isSilhouette = true
			}
		} else if len(ef.Faces) >= 2 {
			f1 := m.Faces[ef.Faces[0]]
			f2 := m.Faces[ef.Faces[1]]
			norm1World := rl.Vector3Normalize(rl.Vector3Subtract(o.TransformPointWorld(f1.Normal, ctx.Objects), originWorld))
			norm2World := rl.Vector3Normalize(rl.Vector3Subtract(o.TransformPointWorld(f2.Normal, ctx.Objects), originWorld))
			dot1 := rl.Vector3DotProduct(norm1World, viewVec)
			dot2 := rl.Vector3DotProduct(norm2World, viewVec)
			if (dot1 > 0 && dot2 <= 0) || (dot1 <= 0 && dot2 > 0) {
				isSilhouette = true
			}
		}

		if isSilhouette {
			rl.DrawLine3D(p1, p2, col)
		}
	}
}

func (t *EditTool) deleteObjectHierarchy(ctx *engine.Context, id int) {
	var remaining []mesh.Object
	for _, o := range ctx.Objects {
		if o.ID != id && o.ParentID != id {
			remaining = append(remaining, o)
		}
	}
	ctx.Objects = remaining
	if ctx.SelID == id && len(ctx.Objects) > 0 {
		ctx.SelID = ctx.Objects[0].ID
		t.SelectedObjects = map[int]bool{ctx.SelID: true}
	}
}

func (t *EditTool) findFaceContainingBothVerts(obj *mesh.Object, v1, v2 int) int {
	for fi, f := range obj.Mesh.Faces {
		has1, has2 := false, false
		for _, idx := range f.Indices {
			if idx == v1 {
				has1 = true
			}
			if idx == v2 {
				has2 = true
			}
		}
		if has1 && has2 {
			return fi
		}
	}
	return -1
}

func (t *EditTool) connectVerts(ctx *engine.Context, v1, v2 int) bool {
	obj := ctx.ActiveObject()
	if obj == nil {
		return false
	}
	faceIdx := t.findFaceContainingBothVerts(obj, v1, v2)
	if faceIdx == -1 {
		return false
	}
	return obj.Mesh.ConnectVerticesOnFace(faceIdx, v1, v2)
}
