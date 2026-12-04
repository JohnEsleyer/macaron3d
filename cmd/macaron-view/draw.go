package main

import (
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"
)

func (v *ViewerTool) Draw3D(ctx *engine.Context) {
	if v.ShowBones && len(ctx.Rigs) > 0 {
		var clip *mesh.AnimationClip
		if v.ActiveAnimIdx >= 0 && v.ActiveAnimIdx < len(ctx.Anims) {
			clip = &ctx.Anims[v.ActiveAnimIdx]
		}
		for ri := range ctx.Rigs {
			rig := &ctx.Rigs[ri]
			var pose *mesh.SkeletonPose
			if clip != nil && clip.RigName == rig.Name {
				pose = mesh.EvaluatePose(rig, clip, v.AnimTime)
			} else {
				pose = mesh.NewRestPose(rig)
			}
			for bi := range rig.Bones {
				col := rl.NewColor(90, 225, 210, 235)
				name := rig.Bones[bi].Name
				if strings.Contains(name, "_L") {
					col = rl.NewColor(85, 175, 255, 235)
				} else if strings.Contains(name, "_R") {
					col = rl.NewColor(255, 110, 100, 235)
				}
				if ri == v.SelectedRig && bi == v.SelectedBone {
					col = rl.NewColor(255, 205, 55, 255)
				}
				if bi < len(pose.Bones) {
					h := pose.Bones[bi].HeadWorld
					t := pose.Bones[bi].TailWorld
					rl.DrawLine3D(h, t, col)
					rl.DrawSphere(h, 0.035, col)
					rl.DrawSphere(t, 0.025, col)
					pIdx := rig.Bones[bi].Parent
					if pIdx >= 0 && pIdx < len(pose.Bones) {
						ph := pose.Bones[pIdx].TailWorld
						if rl.Vector3Distance(ph, h) > 1e-3 {
							rl.DrawLine3D(ph, h, rl.NewColor(col.R, col.G, col.B, 95))
						}
					}
				}
			}
		}
	}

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
