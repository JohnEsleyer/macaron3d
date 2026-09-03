package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
)

// DrawStage3DOverlays draws viewport visuals tailored to the active stage.
func (t *UVTool) DrawStage3DOverlays(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}
	m := obj.GetActiveMesh()

	switch t.CurrentStage {
	case StageRetopo:
		// Draw non-manifold edges in bright crimson
		for _, edgeIndices := range t.Retopo.Diagnostics.NonManifoldEdges {
			if edgeIndices[0] < len(m.Vertices) && edgeIndices[1] < len(m.Vertices) {
				p1 := obj.TransformPointWorld(m.Vertices[edgeIndices[0]].Position, ctx.Objects)
				p2 := obj.TransformPointWorld(m.Vertices[edgeIndices[1]].Position, ctx.Objects)
				rl.DrawLine3D(p1, p2, rl.Red)
			}
		}

	case StageUnwrap:
		// Draw UV seams in thick crimson with junction nodes
		for seamEdge := range t.Unwrap.Seams {
			if seamEdge[0] < len(m.Vertices) && seamEdge[1] < len(m.Vertices) {
				p1 := obj.TransformPointWorld(m.Vertices[seamEdge[0]].Position, ctx.Objects)
				p2 := obj.TransformPointWorld(m.Vertices[seamEdge[1]].Position, ctx.Objects)
				rl.DrawLine3D(p1, p2, rl.NewColor(255, 45, 45, 255))
				rl.DrawSphere(p1, 0.022, rl.NewColor(255, 60, 60, 240))
				rl.DrawSphere(p2, 0.022, rl.NewColor(255, 60, 60, 240))
			}
		}

		// Draw Hovered Edge highlight
		if t.HoveredEdge >= 0 && t.HoveredEdge < len(m.Edges) {
			he := m.Edges[t.HoveredEdge]
			if he.V1 < len(m.Vertices) && he.V2 < len(m.Vertices) {
				p1 := obj.TransformPointWorld(m.Vertices[he.V1].Position, ctx.Objects)
				p2 := obj.TransformPointWorld(m.Vertices[he.V2].Position, ctx.Objects)
				k := [2]int{he.V1, he.V2}
				if he.V1 > he.V2 {
					k = [2]int{he.V2, he.V1}
				}
				isSeam := t.Unwrap.Seams[k]
				var hCol rl.Color
				if isSeam {
					hCol = rl.NewColor(255, 170, 0, 255) // Orange: click clears seam
				} else {
					hCol = rl.NewColor(0, 230, 255, 255) // Cyan: click marks seam
				}
				rl.DrawLine3D(p1, p2, hCol)
				rl.DrawSphere(p1, 0.035, hCol)
				rl.DrawSphere(p2, 0.035, hCol)
			}
		}

	case StagePack:
		// Highlight selected UV faces in gold
		for fi := range t.Canvas.SelectedFaces {
			if fi < 0 || fi >= len(m.Faces) {
				continue
			}
			f := m.Faces[fi]
			if len(f.Indices) < 3 {
				continue
			}
			p0 := obj.TransformPointWorld(m.Vertices[f.Indices[0]].Position, ctx.Objects)
			for j := 1; j < len(f.Indices)-1; j++ {
				p1 := obj.TransformPointWorld(m.Vertices[f.Indices[j]].Position, ctx.Objects)
				p2 := obj.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, ctx.Objects)
				rl.DrawTriangle3D(p0, p1, p2, rl.NewColor(255, 215, 0, 90))
				rl.DrawTriangle3D(p0, p2, p1, rl.NewColor(255, 215, 0, 90))
			}
		}

	case StageSmoothing:
		// Draw normal rays if toggled
		if t.Smoothing.ShowNormals {
			rayLen := float32(0.15)
			for _, v := range m.Vertices {
				p1 := obj.TransformPointWorld(v.Position, ctx.Objects)
				p2 := rl.Vector3Add(p1, rl.Vector3Scale(v.Normal, rayLen))
				rl.DrawLine3D(p1, p2, rl.NewColor(80, 230, 255, 200))
			}
		}

	case StageBakePrep:
		// Render cage mesh wireframe in yellow
		if t.BakePrep.ShowCage && len(t.BakePrep.CageMesh.Vertices) > 0 {
			cageCol := rl.NewColor(255, 220, 40, 180)
			for _, e := range t.BakePrep.CageMesh.Edges {
				if e.V1 < len(t.BakePrep.CageMesh.Vertices) && e.V2 < len(t.BakePrep.CageMesh.Vertices) {
					p1 := obj.TransformPointWorld(t.BakePrep.CageMesh.Vertices[e.V1].Position, ctx.Objects)
					p2 := obj.TransformPointWorld(t.BakePrep.CageMesh.Vertices[e.V2].Position, ctx.Objects)
					rl.DrawLine3D(p1, p2, cageCol)
				}
			}
		}

	case StageMaterialID:
		// Render solid ID colors on 3D faces
		for fi, f := range m.Faces {
			if len(f.Indices) < 3 {
				continue
			}
			colorIdx, hasID := t.MaterialID.FaceIDMap[fi]
			if !hasID {
				continue
			}
			if colorIdx < 0 || colorIdx >= len(t.MaterialID.Palette) {
				continue
			}
			col := t.MaterialID.Palette[colorIdx].Color
			rlCol := rl.NewColor(
				uint8(col[0]*255),
				uint8(col[1]*255),
				uint8(col[2]*255),
				160,
			)
			p0 := obj.TransformPointWorld(m.Vertices[f.Indices[0]].Position, ctx.Objects)
			for j := 1; j < len(f.Indices)-1; j++ {
				p1 := obj.TransformPointWorld(m.Vertices[f.Indices[j]].Position, ctx.Objects)
				p2 := obj.TransformPointWorld(m.Vertices[f.Indices[j+1]].Position, ctx.Objects)
				rl.DrawTriangle3D(p0, p1, p2, rlCol)
				rl.DrawTriangle3D(p0, p2, p1, rlCol)
			}
		}
	}
}
