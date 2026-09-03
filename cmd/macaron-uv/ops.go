package main

import (
	"fmt"
	"math"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/engine"
	"macaron/pkg/mesh"
	"macaron/pkg/render"
)

func (t *UVTool) PreviousStage() {
	if t.CurrentStage > 0 {
		t.SetStage(t.CurrentStage - 1)
	}
}

func (t *UVTool) NextStage() {
	if t.CurrentStage < StageCount-1 {
		t.SetStage(t.CurrentStage + 1)
	}
}

func (t *UVTool) SetStage(st UVStage) {
	if st < 0 || st >= StageCount {
		return
	}
	t.CurrentStage = st
	t.showBanner(fmt.Sprintf("Entered Stage: %s", st.String()))
}

// overCanvas reports whether the cursor is inside the UV canvas window
// (one frame stale geometry at most).
func (t *UVTool) overCanvas() bool {
	if !t.ShowCanvas || !t.CanvasGeom.Valid {
		return false
	}
	p := rl.GetMousePosition()
	g := t.CanvasGeom
	return p.X >= g.WinPos.X && p.X <= g.WinPos.X+g.WinSize.X &&
		p.Y >= g.WinPos.Y && p.Y <= g.WinPos.Y+g.WinSize.Y
}

// cursorUV converts the cursor to canvas UV space using last frame's
// canvas geometry. ok=false when geometry is not ready yet.
func (t *UVTool) cursorUV() (u, v float32, ok bool) {
	if !t.ShowCanvas || !t.CanvasGeom.Valid || t.CanvasGeom.UVSize <= 0 {
		return 0, 0, false
	}
	p := rl.GetMousePosition()
	return (p.X - t.CanvasGeom.Origin.X) / t.CanvasGeom.UVSize,
		(p.Y - t.CanvasGeom.Origin.Y) / t.CanvasGeom.UVSize, true
}

func cloneSeams(m map[[2]int]bool) map[[2]int]bool {
	if m == nil {
		return make(map[[2]int]bool)
	}
	res := make(map[[2]int]bool, len(m))
	for k, v := range m {
		res[k] = v
	}
	return res
}

func (t *UVTool) saveUndoState(ctx *engine.Context) {
	ctx.History.SaveWithTag(ctx.Objects, ctx.SelID, cloneSeams(t.Unwrap.Seams))
}

func distToSegment2D(p, a, b rl.Vector2) float32 {
	ab := rl.Vector2Subtract(b, a)
	lenSq := ab.X*ab.X + ab.Y*ab.Y
	if lenSq < 1e-4 {
		return rl.Vector2Distance(p, a)
	}
	ap := rl.Vector2Subtract(p, a)
	tt := (ap.X*ab.X + ap.Y*ab.Y) / lenSq
	if tt < 0 {
		return rl.Vector2Distance(p, a)
	}
	if tt > 1 {
		return rl.Vector2Distance(p, b)
	}
	proj := rl.Vector2Add(a, rl.Vector2Scale(ab, tt))
	return rl.Vector2Distance(p, proj)
}

func (t *UVTool) findClosestEdge(ctx *engine.Context, mousePos rl.Vector2) int {
	obj := ctx.ActiveObject()
	if obj == nil {
		return -1
	}
	m := obj.GetActiveMesh()
	if len(m.Edges) == 0 || len(m.Vertices) == 0 {
		return -1
	}

	cam := ctx.Camera.Camera
	camPos := cam.Position
	camFwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))

	bestEdge := -1
	bestScore := float32(1e9)
	const pickRadiusPx = 14.0

	for ei, e := range m.Edges {
		if e.V1 < 0 || e.V1 >= len(m.Vertices) || e.V2 < 0 || e.V2 >= len(m.Vertices) {
			continue
		}
		p1 := obj.TransformPointWorld(m.Vertices[e.V1].Position, ctx.Objects)
		p2 := obj.TransformPointWorld(m.Vertices[e.V2].Position, ctx.Objects)

		v1ToCam := rl.Vector3Subtract(p1, camPos)
		v2ToCam := rl.Vector3Subtract(p2, camPos)
		if rl.Vector3DotProduct(v1ToCam, camFwd) <= 0.05 || rl.Vector3DotProduct(v2ToCam, camFwd) <= 0.05 {
			continue
		}

		s1 := rl.GetWorldToScreen(p1, cam)
		s2 := rl.GetWorldToScreen(p2, cam)

		dist := distToSegment2D(mousePos, s1, s2)
		if dist <= pickRadiusPx {
			depth := (rl.Vector3Length(v1ToCam) + rl.Vector3Length(v2ToCam)) * 0.5
			score := dist + depth*0.1
			if score < bestScore {
				bestScore = score
				bestEdge = ei
			}
		}
	}

	return bestEdge
}

func (t *UVTool) toggleEdgeSeam(ctx *engine.Context, edgeIdx int) {
	obj := ctx.ActiveObject()
	if obj == nil || edgeIdx < 0 || edgeIdx >= len(obj.Mesh.Edges) {
		return
	}
	edge := obj.Mesh.Edges[edgeIdx]
	k := [2]int{edge.V1, edge.V2}
	if edge.V1 > edge.V2 {
		k = [2]int{edge.V2, edge.V1}
	}

	if t.Unwrap.Seams[k] {
		delete(t.Unwrap.Seams, k)
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Cleared seam on edge (%d, %d)", k[0], k[1]))
	} else {
		t.Unwrap.Seams[k] = true
		t.saveUndoState(ctx)
		t.showBanner(fmt.Sprintf("Marked seam on edge (%d, %d)", k[0], k[1]))
	}
}

func (t *UVTool) handleCanvasPick(ctx *engine.Context, u, v float32, shift bool) {
	obj := ctx.ActiveObject()
	if obj == nil {
		return
	}
	if !shift {
		t.Canvas.SelectedUVs = make(map[[2]int]bool)
		t.Canvas.SelectedFaces = make(map[int]bool)
	}

	bestDist := float32(0.04)
	hitFace := -1
	hitVertInFace := -1

	for fi, f := range obj.Mesh.Faces {
		for i, vIdx := range f.Indices {
			uv := f.GetUV(i, obj.Mesh.Vertices[vIdx].UV)
			du := uv.X - u
			dv := uv.Y - v
			dist := float32(math.Sqrt(float64(du*du + dv*dv)))
			if dist < bestDist {
				bestDist = dist
				hitFace = fi
				hitVertInFace = i
			}
		}
	}

	if hitFace == -1 {
		return
	}
	t.selectFaceUVs(obj, hitFace, hitVertInFace)
	t.showBanner("Selected UV element")
}

// selectFaceUVs applies the current SelectMode to a picked face/corner.
func (t *UVTool) selectFaceUVs(obj *mesh.Object, hitFace, hitCorner int) {
	if t.SelectMode == UVSelectIsland {
		for _, isl := range obj.Mesh.ExtractIslands() {
			hit := false
			for _, ifi := range isl.FaceIndices {
				if ifi == hitFace {
					hit = true
					break
				}
			}
			if hit {
				for _, ifi := range isl.FaceIndices {
					t.Canvas.SelectedFaces[ifi] = true
					for vi := range obj.Mesh.Faces[ifi].Indices {
						t.Canvas.SelectedUVs[[2]int{ifi, vi}] = true
					}
				}
				return
			}
		}
		return
	}
	if t.SelectMode == UVSelectFace {
		t.Canvas.SelectedFaces[hitFace] = true
		for vi := range obj.Mesh.Faces[hitFace].Indices {
			t.Canvas.SelectedUVs[[2]int{hitFace, vi}] = true
		}
		return
	}
	t.Canvas.SelectedUVs[[2]int{hitFace, hitCorner}] = true
	t.Canvas.SelectedFaces[hitFace] = true
}

// bakeMaterialIDTexture rasterizes face ID colors into a 2D PNG map.
func (t *UVTool) bakeMaterialIDTexture(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil || ctx.Project == nil {
		t.showBanner("No active object or project")
		return
	}

	res := int32(512)
	if t.MaterialID.BakeResolution > 0 {
		res = t.MaterialID.BakeResolution
	}

	img := rl.GenImageColor(int(res), int(res), rl.NewColor(30, 30, 35, 255))

	for fi, f := range obj.Mesh.Faces {
		if len(f.Indices) < 3 {
			continue
		}
		colorIdx := 0
		if v, ok := t.MaterialID.FaceIDMap[fi]; ok {
			colorIdx = v
		}
		if colorIdx < 0 || colorIdx >= len(t.MaterialID.Palette) {
			colorIdx = 0
		}
		palColor := t.MaterialID.Palette[colorIdx].Color
		rlColor := rl.NewColor(
			uint8(palColor[0]*255),
			uint8(palColor[1]*255),
			uint8(palColor[2]*255),
			255,
		)

		uv0 := f.GetUV(0, obj.Mesh.Vertices[f.Indices[0]].UV)
		for j := 1; j < len(f.Indices)-1; j++ {
			uv1 := f.GetUV(j, obj.Mesh.Vertices[f.Indices[j]].UV)
			uv2 := f.GetUV(j+1, obj.Mesh.Vertices[f.Indices[j+1]].UV)

			p0 := rl.Vector2{X: uv0.X * float32(res), Y: uv0.Y * float32(res)}
			p1 := rl.Vector2{X: uv1.X * float32(res), Y: uv1.Y * float32(res)}
			p2 := rl.Vector2{X: uv2.X * float32(res), Y: uv2.Y * float32(res)}

			rl.ImageDrawTriangle(img, p0, p1, p2, rlColor)
			rl.ImageDrawTriangle(img, p0, p2, p1, rlColor)
		}
	}

	relPath := filepath.Join("textures", "material_id.png")
	absPath := filepath.Join(ctx.Project.Root, relPath)
	if rl.ExportImage(*img, absPath) {
		if tex, ok := ctx.Textures.Reload(ctx.Project.Root, relPath); ok {
			obj.Material.Texture = tex
			obj.Material.HasTexture = true
			obj.Material.TexturePath = relPath
			obj.Material.Opacity = 1.0
			ctx.SyncMaterialsToManifest()
		}
		t.showBanner("Baked and saved textures/material_id.png")
	} else {
		t.showBanner("Failed to export material_id.png")
	}
	rl.UnloadImage(img)
}

// saveCanonicalProject saves geometry to mesh.obj and writes macaron.json.
func (t *UVTool) saveCanonicalProject(ctx *engine.Context) {
	if ctx.Project == nil {
		t.showBanner("No project directory loaded")
		return
	}
	ctx.SyncMaterialsToManifest()
	if err := ctx.SaveProject(); err != nil {
		msg := "Failed to save: " + err.Error()
		ctx.SetStatus(msg)
		t.showBanner(msg)
		return
	}
	ctx.SetStatus("Saved canonical mesh.obj & macaron.json")
	t.showBanner("Saved canonical mesh.obj & macaron.json")
}

func (t *UVTool) loadProjectTextures(ctx *engine.Context) {
	if ctx.Project == nil {
		return
	}
	available := render.ScanAvailableTextures(ctx.Project.Root)
	if len(available) == 0 {
		return
	}
	relPath := filepath.Join("textures", available[0])
	if tex, ok := ctx.Textures.Get(ctx.Project.Root, relPath); ok {
		t.Canvas.Texture = tex
		t.Canvas.HasTexture = true
		t.Canvas.TexturePath = relPath
	}
}

func (t *UVTool) flipSelectedUVs(obj *mesh.Object, flipH, flipV bool) {
	minU, maxU, minV, maxV := float32(1e9), float32(-1e9), float32(1e9), float32(-1e9)
	for fi := range t.Canvas.SelectedFaces {
		if fi < 0 || fi >= len(obj.Mesh.Faces) {
			continue
		}
		f := &obj.Mesh.Faces[fi]
		for i, vIdx := range f.Indices {
			uv := f.GetUV(i, obj.Mesh.Vertices[vIdx].UV)
			if uv.X < minU {
				minU = uv.X
			}
			if uv.X > maxU {
				maxU = uv.X
			}
			if uv.Y < minV {
				minV = uv.Y
			}
			if uv.Y > maxV {
				maxV = uv.Y
			}
		}
	}
	if minU > maxU {
		return
	}
	midU := (minU + maxU) * 0.5
	midV := (minV + maxV) * 0.5

	for fi := range t.Canvas.SelectedFaces {
		if fi < 0 || fi >= len(obj.Mesh.Faces) {
			continue
		}
		f := &obj.Mesh.Faces[fi]
		if len(f.UVs) < len(f.Indices) {
			f.UVs = make([]rl.Vector2, len(f.Indices))
			for i, vIdx := range f.Indices {
				f.UVs[i] = obj.Mesh.Vertices[vIdx].UV
			}
		}
		for i := range f.UVs {
			if flipH {
				f.UVs[i].X = midU - (f.UVs[i].X - midU)
			}
			if flipV {
				f.UVs[i].Y = midV - (f.UVs[i].Y - midV)
			}
		}
	}
	obj.IsDirty = true
}

// ---- UV transform modal (snapshot -> preview -> commit) ----

func (t *UVTool) startUVModal(ctx *engine.Context, op UVModalOp) bool {
	obj := ctx.ActiveObject()
	if obj == nil || len(t.Canvas.SelectedUVs) == 0 {
		t.showBanner("Select UVs on the canvas first")
		return false
	}
	if t.ActiveOp != UVOpNone {
		return false
	}
	if !ctx.TryAcquireOp(op.String()) {
		t.showBanner("Busy: finish or cancel current operation first (Esc)")
		return false
	}
	t.ActiveOp = op
	t.ModalStartUV = make(map[[2]int]rl.Vector2)
	var sumU, sumV float32
	for key := range t.Canvas.SelectedUVs {
		fi, ci := key[0], key[1]
		if fi < 0 || fi >= len(obj.Mesh.Faces) {
			continue
		}
		f := &obj.Mesh.Faces[fi]
		if ci < 0 || ci >= len(f.Indices) {
			continue
		}
		uv := f.GetUV(ci, obj.Mesh.Vertices[f.Indices[ci]].UV)
		t.ModalStartUV[key] = uv
		sumU += uv.X
		sumV += uv.Y
	}
	if len(t.ModalStartUV) == 0 {
		t.ActiveOp = UVOpNone
		ctx.CancelOp()
		return false
	}
	n := float32(len(t.ModalStartUV))
	t.ModalCenter = rl.Vector2{X: sumU / n, Y: sumV / n}
	if u, v, ok := t.cursorUV(); ok {
		t.ModalGrabUV = rl.Vector2{X: u, Y: v}
		t.ModalGrabD = rl.Vector2Distance(rl.Vector2{X: u, Y: v}, t.ModalCenter)
	} else {
		t.ModalGrabUV = t.ModalCenter
		t.ModalGrabD = 1
	}
	if t.ModalGrabD < 1e-4 {
		t.ModalGrabD = 1e-4
	}
	return true
}

func (t *UVTool) updateUVModal(ctx *engine.Context) {
	obj := ctx.ActiveObject()
	if obj == nil {
		t.cancelUVModal(ctx)
		return
	}
	u, v, ok := t.cursorUV()
	if !ok {
		return
	}
	cur := rl.Vector2{X: u, Y: v}
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	fine := float32(1.0)
	if shift {
		fine = 0.12
	}

	switch t.ActiveOp {
	case UVOpGrab:
		d := rl.Vector2Scale(rl.Vector2Subtract(cur, t.ModalGrabUV), fine)
		for key, start := range t.ModalStartUV {
			t.writeCornerUV(obj, key, rl.Vector2Add(start, d))
		}
	case UVOpRotate:
		a0 := math.Atan2(float64(t.ModalGrabUV.Y-t.ModalCenter.Y), float64(t.ModalGrabUV.X-t.ModalCenter.X))
		a1 := math.Atan2(float64(cur.Y-t.ModalCenter.Y), float64(cur.X-t.ModalCenter.X))
		ang := float32(a1-a0) * fine
		cosA, sinA := float32(math.Cos(float64(ang))), float32(math.Sin(float64(ang)))
		for key, start := range t.ModalStartUV {
			dx, dy := start.X-t.ModalCenter.X, start.Y-t.ModalCenter.Y
			t.writeCornerUV(obj, key, rl.Vector2{
				X: t.ModalCenter.X + dx*cosA - dy*sinA,
				Y: t.ModalCenter.Y + dx*sinA + dy*cosA,
			})
		}
	case UVOpScale:
		d0 := t.ModalGrabD
		d1 := rl.Vector2Distance(cur, t.ModalCenter)
		s := float32(1.0)
		if d0 > 1e-4 {
			s = 1.0 + (d1/d0-1.0)*fine
		}
		if s < 0.001 {
			s = 0.001
		}
		for key, start := range t.ModalStartUV {
			t.writeCornerUV(obj, key, rl.Vector2{
				X: t.ModalCenter.X + (start.X-t.ModalCenter.X)*s,
				Y: t.ModalCenter.Y + (start.Y-t.ModalCenter.Y)*s,
			})
		}
	}
	obj.IsDirty = true
}

func (t *UVTool) writeCornerUV(obj *mesh.Object, key [2]int, uv rl.Vector2) {
	fi, ci := key[0], key[1]
	if fi < 0 || fi >= len(obj.Mesh.Faces) {
		return
	}
	obj.Mesh.Faces[fi].SetUV(ci, uv)
}

func (t *UVTool) applyUVModal(ctx *engine.Context) {
	if t.Canvas.SnapToPixels && t.Canvas.PixelGridSize > 0 {
		if obj := ctx.ActiveObject(); obj != nil {
			obj.Mesh.SnapUVsToPixelGrid(t.Canvas.SelectedFaces, int(t.Canvas.PixelGridSize))
		}
	}
	if obj := ctx.ActiveObject(); obj != nil {
		obj.IsDirty = true
	}
	t.saveUndoState(ctx)
	t.ActiveOp = UVOpNone
	t.ModalStartUV = nil
	ctx.ReleaseOp()
	ctx.ConsumeMouseClick()
	t.showBanner("Applied UV transform")
}

func (t *UVTool) cancelUVModal(ctx *engine.Context) {
	if obj := ctx.ActiveObject(); obj != nil {
		for key, start := range t.ModalStartUV {
			t.writeCornerUV(obj, key, start)
		}
		obj.IsDirty = true
	}
	t.ActiveOp = UVOpNone
	t.ModalStartUV = nil
	ctx.CancelOp()
	ctx.ConsumeMouseClick()
	t.showBanner("Cancelled UV transform")
}
