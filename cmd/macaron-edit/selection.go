package main

import (
	"math"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func (t *EditTool) executeBoxSelection(ctx *engine.Context, shift bool) {
	minX := float32(math.Min(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
	maxX := float32(math.Max(float64(t.DragStartPos.X), float64(t.DragCurrentPos.X)))
	minY := float32(math.Min(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))
	maxY := float32(math.Max(float64(t.DragStartPos.Y), float64(t.DragCurrentPos.Y)))

	inRect := func(p rl.Vector2) bool {
		return p.X >= minX && p.X <= maxX && p.Y >= minY && p.Y <= maxY
	}

	viewDir := rl.Vector3Subtract(ctx.Camera.Camera.Position, ctx.Camera.Camera.Target)

	if t.Mode == ModeObject || t.ViewMode == ViewObject {
		if !shift {
			t.SelectedObjects = make(map[int]bool)
		}
		for _, o := range ctx.Objects {
			center := o.TransformPointWorld(rl.Vector3{}, ctx.Objects)
			sp := rl.GetWorldToScreen(center, ctx.Camera.Camera)
			if inRect(sp) {
				t.SelectedObjects[o.ID] = true
				ctx.SelID = o.ID
			} else {
				m := o.GetActiveMesh()
				for _, v := range m.Vertices {
					spV := rl.GetWorldToScreen(o.TransformPointWorld(v.Position, ctx.Objects), ctx.Camera.Camera)
					if inRect(spV) {
						t.SelectedObjects[o.ID] = true
						ctx.SelID = o.ID
						break
					}
				}
			}
		}
	} else if obj := ctx.ActiveObject(); obj != nil {
		if !shift {
			t.clearSubSelections()
		}
		if t.Mode == ModeVertex {
			for i, v := range obj.Mesh.Vertices {
				wp := obj.TransformPointWorld(v.Position, ctx.Objects)
				sp := rl.GetWorldToScreen(wp, ctx.Camera.Camera)
				if inRect(sp) {
					if t.ViewMode == ViewWireframe || t.ViewMode == ViewXRay || rl.Vector3DotProduct(v.Normal, viewDir) > -0.2 {
						t.SelectedVerts[i] = true
					}
				}
			}
		} else if t.Mode == ModeEdge {
			for i, e := range obj.Mesh.Edges {
				if e.V1 < len(obj.Mesh.Vertices) && e.V2 < len(obj.Mesh.Vertices) {
					wp1 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V1].Position, ctx.Objects)
					wp2 := obj.TransformPointWorld(obj.Mesh.Vertices[e.V2].Position, ctx.Objects)
					sp1 := rl.GetWorldToScreen(wp1, ctx.Camera.Camera)
					sp2 := rl.GetWorldToScreen(wp2, ctx.Camera.Camera)
					mid := rl.Vector2Scale(rl.Vector2Add(sp1, sp2), 0.5)

					if inRect(sp1) || inRect(sp2) || inRect(mid) {
						t.SelectedEdges[i] = true
					}
				}
			}
		} else if t.Mode == ModeFace {
			for i, f := range obj.Mesh.Faces {
				fc := obj.Mesh.GetFaceCenter(i)
				wp := obj.TransformPointWorld(fc, ctx.Objects)
				sp := rl.GetWorldToScreen(wp, ctx.Camera.Camera)
				if inRect(sp) {
					if t.ViewMode == ViewWireframe || t.ViewMode == ViewXRay || rl.Vector3DotProduct(f.Normal, viewDir) > 0.0 {
						t.SelectedFaces[i] = true
					}
				}
			}
		}
	}
}

func (t *EditTool) deleteSelection(ctx *engine.Context) {
	if (t.Mode == ModeObject || t.ViewMode == ViewObject) && len(t.SelectedObjects) > 0 {
		var remaining []mesh.Object
		for _, o := range ctx.Objects {
			if !t.SelectedObjects[o.ID] {
				if t.SelectedObjects[o.ParentID] {
					o.ParentID = 0
				}
				remaining = append(remaining, o)
			}
		}
		ctx.Objects = remaining
		t.SelectedObjects = make(map[int]bool)
		if len(ctx.Objects) > 0 {
			ctx.SelID = ctx.Objects[0].ID
			t.SelectedObjects[ctx.SelID] = true
		} else {
			ctx.SelID = -1
		}
		ctx.History.Save(ctx.Objects, ctx.SelID)
		t.showBanner("Deleted selected objects")
	} else if obj := ctx.ActiveObject(); obj != nil {
		if t.Mode == ModeVertex && len(t.SelectedVerts) > 0 {
			for vi := range t.SelectedVerts {
				obj.Mesh.DissolveOrDeleteVertex(vi)
				break
			}
			t.SelectedVerts = make(map[int]bool)
			obj.IsDirty = true
			ctx.History.Save(ctx.Objects, ctx.SelID)
			t.showBanner("Deleted vertex")
		} else if t.Mode == ModeEdge && len(t.SelectedEdges) > 0 {
			for ei := range t.SelectedEdges {
				obj.Mesh.DeleteEdge(ei)
				break
			}
			t.SelectedEdges = make(map[int]bool)
			obj.IsDirty = true
			ctx.History.Save(ctx.Objects, ctx.SelID)
			t.showBanner("Deleted edge")
		} else if t.Mode == ModeFace && len(t.SelectedFaces) > 0 {
			for fi := range t.SelectedFaces {
				obj.Mesh.DeleteFace(fi)
				break
			}
			t.SelectedFaces = make(map[int]bool)
			obj.IsDirty = true
			ctx.History.Save(ctx.Objects, ctx.SelID)
			t.showBanner("Deleted face")
		} else {
			t.showBanner("Nothing selected to delete")
		}
	} else {
		t.showBanner("Nothing selected to delete")
	}
}
