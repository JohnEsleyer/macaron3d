package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/engine"
)

func (v *ViewerTool) Draw3D(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}
	m := obj.GetActiveMesh()

	if v.ShowNormals {
		for _, vertex := range m.Vertices {
			p1 := obj.TransformPointWorld(vertex.Position, ctx.Objects)
			tip := rl.Vector3Add(vertex.Position, vertex.Normal)
			p2 := obj.TransformPointWorld(tip, ctx.Objects)
			dir := rl.Vector3Subtract(p2, p1)
			if rl.Vector3Length(dir) > 1e-5 {
				p2 = rl.Vector3Add(p1, rl.Vector3Scale(rl.Vector3Normalize(dir), 0.18))
				rl.DrawLine3D(p1, p2, rl.NewColor(80, 230, 255, 210))
			}
		}
	}

	if !v.ShowIndexProbe {
		return
	}
	if v.HoveredEdge >= 0 && v.HoveredEdge < len(m.Edges) {
		e := m.Edges[v.HoveredEdge]
		if e.V1 >= 0 && e.V1 < len(m.Vertices) && e.V2 >= 0 && e.V2 < len(m.Vertices) {
			p1 := obj.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
			p2 := obj.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)
			rl.DrawLine3D(p1, p2, rl.NewColor(0, 235, 255, 255))
		}
	}
	if v.HoveredVert >= 0 && v.HoveredVert < len(m.Vertices) {
		pv := obj.TransformPointWorld(m.Vertices[v.HoveredVert].Position, ctx.Objects)
		rl.DrawSphere(pv, 0.045, rl.NewColor(255, 220, 40, 255))
	}
}
