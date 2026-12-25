package lang

import (
	"fmt"
	"math"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func (ev *Evaluator) callBuiltin(name string, args []boundArg, line, col int) (Value, error) {
	num := func(idx int, def float64, names ...string) (float64, error) {
		v, err := numArg(args, idx, def, names...)
		if err != nil {
			return 0, fmt.Errorf("%d:%d: %s: %v", line, col, name, err)
		}
		return v, nil
	}

	if ev.curRigIdx >= 0 && name == "mirror_bones" {
		fromS := "_L"
		if fv, ok := resolveArg(args, 0, "from"); ok && fv.Kind == valStr {
			fromS = fv.Str
		}
		toS := "_R"
		if tv, ok := resolveArg(args, 1, "to"); ok && tv.Kind == valStr {
			toS = tv.Str
		}
		axis, _ := num(2, 0, "axis")
		ev.res.Rigs[ev.curRigIdx].MirrorBones(fromS, toS, int(axis))
		return Value{}, nil
	}

	switch name {
	case "sin":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Sin(x)}, err
	case "cos":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Cos(x)}, err
	case "tan":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Tan(x)}, err
	case "abs":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Abs(x)}, err
	case "sqrt":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Sqrt(x)}, err
	case "floor":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Floor(x)}, err
	case "ceil":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Ceil(x)}, err
	case "round":
		x, err := num(0, 0, "x")
		return Value{Kind: valNum, Num: math.Round(x)}, err
	case "rad":
		x, err := num(0, 0, "deg")
		return Value{Kind: valNum, Num: x * math.Pi / 180.0}, err
	case "deg":
		x, err := num(0, 0, "rad")
		return Value{Kind: valNum, Num: x * 180.0 / math.Pi}, err
	case "pow":
		a, err := num(0, 0, "a")
		if err != nil {
			return Value{}, err
		}
		b, err := num(1, 1, "b")
		return Value{Kind: valNum, Num: math.Pow(a, b)}, err
	case "min":
		a, err := num(0, 0, "a")
		if err != nil {
			return Value{}, err
		}
		b, err := num(1, 0, "b")
		return Value{Kind: valNum, Num: math.Min(a, b)}, err
	case "max":
		a, err := num(0, 0, "a")
		if err != nil {
			return Value{}, err
		}
		b, err := num(1, 0, "b")
		return Value{Kind: valNum, Num: math.Max(a, b)}, err
	case "clamp":
		x, _ := num(0, 0, "x")
		lo, _ := num(1, 0, "min")
		hi, _ := num(2, 1, "max")
		if x < lo {
			x = lo
		} else if x > hi {
			x = hi
		}
		return Value{Kind: valNum, Num: x}, nil
	case "lerp":
		a, _ := num(0, 0, "a")
		b, _ := num(1, 1, "b")
		t, _ := num(2, 0.5, "t")
		return Value{Kind: valNum, Num: a + (b-a)*t}, nil
	case "rgb":
		r, _ := num(0, 1, "r")
		g, _ := num(1, 1, "g")
		b, _ := num(2, 1, "b")
		return Value{Kind: valList, List: []Value{
			{Kind: valNum, Num: r}, {Kind: valNum, Num: g}, {Kind: valNum, Num: b}, {Kind: valNum, Num: 1},
		}}, nil
	case "rgba":
		r, _ := num(0, 1, "r")
		g, _ := num(1, 1, "g")
		b, _ := num(2, 1, "b")
		a, _ := num(3, 1, "a")
		return Value{Kind: valList, List: []Value{
			{Kind: valNum, Num: r}, {Kind: valNum, Num: g}, {Kind: valNum, Num: b}, {Kind: valNum, Num: a},
		}}, nil
	case "vec2":
		x, _ := num(0, 0, "x")
		y, _ := num(1, 0, "y")
		return Value{Kind: valList, List: []Value{{Kind: valNum, Num: x}, {Kind: valNum, Num: y}}}, nil
	case "vec3":
		x, _ := num(0, 0, "x")
		y, _ := num(1, 0, "y")
		z, _ := num(2, 0, "z")
		return Value{Kind: valList, List: []Value{{Kind: valNum, Num: x}, {Kind: valNum, Num: y}, {Kind: valNum, Num: z}}}, nil
	}

	// 3D primitives return a mesh value and can be used as object initializers.
	switch name {
	case "cube":
		size, err := num(0, 1.0, "size")
		if err != nil {
			return Value{}, err
		}
		return Value{Kind: valMesh, Mesh: mesh.Cube(float32(size))}, nil
	case "box":
		w, _ := num(0, 1.0, "w", "width")
		h, _ := num(1, 1.0, "h", "height")
		d, _ := num(2, 1.0, "d", "depth")
		return Value{Kind: valMesh, Mesh: mesh.Box(float32(w), float32(h), float32(d))}, nil
	case "plane":
		size, _ := num(0, 2.0, "size")
		return Value{Kind: valMesh, Mesh: mesh.Plane(float32(size))}, nil
	case "quad":
		w, _ := num(0, 2.0, "w", "width")
		h, _ := num(1, 2.0, "h", "height")
		return Value{Kind: valMesh, Mesh: mesh.TexturedPlane(float32(w), float32(h))}, nil
	case "sphere":
		r, _ := num(0, 1.0, "radius", "r")
		rings, _ := num(1, 12, "rings")
		segs, _ := num(2, 16, "segments", "seg")
		return Value{Kind: valMesh, Mesh: mesh.UVSphere(float32(r), int(rings), int(segs))}, nil
	case "cylinder":
		r, _ := num(0, 0.5, "radius", "r")
		h, _ := num(1, 2.0, "height", "h")
		segs, _ := num(2, 16, "segments", "seg")
		return Value{Kind: valMesh, Mesh: mesh.Cylinder(float32(r), float32(h), int(segs))}, nil
	case "cone":
		r, _ := num(0, 0.5, "radius", "r")
		h, _ := num(1, 2.0, "height", "h")
		segs, _ := num(2, 16, "segments", "seg")
		return Value{Kind: valMesh, Mesh: mesh.Cone(float32(r), float32(h), int(segs))}, nil
	case "torus":
		major, _ := num(0, 1.0, "major", "R")
		minor, _ := num(1, 0.3, "minor", "r")
		majorSeg, _ := num(2, 24, "major_seg", "major_segments")
		minorSeg, _ := num(3, 12, "minor_seg", "minor_segments")
		return Value{Kind: valMesh, Mesh: mesh.Torus(float32(major), float32(minor), int(majorSeg), int(minorSeg))}, nil
	case "circle":
		r, _ := num(0, 1.0, "radius", "r")
		segs, _ := num(1, 16, "segments", "seg")
		return Value{Kind: valMesh, Mesh: mesh.Circle(float32(r), int(segs))}, nil
	case "poly":
		return ev.buildPoly(args, line, col)
	}

	// Everything below is only valid while building an object's mesh.
	if ev.curObjIdx >= 0 && ev.curObjIdx < len(ev.res.Objects) {
		return ev.execMeshOp(name, args, line, col)
	}
	return Value{}, fmt.Errorf("%d:%d: unknown function %q", line, col, name)
}

func (ev *Evaluator) buildPoly(args []boundArg, line, col int) (Value, error) {
	vv, ok1 := resolveArg(args, 0, "verts", "vertices")
	fv, ok2 := resolveArg(args, 1, "faces")
	if !ok1 || !ok2 || vv.Kind != valList || fv.Kind != valList {
		return Value{}, fmt.Errorf("%d:%d: poly needs verts: [[x,y,z], ...] and faces: [[i0,i1,i2,...], ...]", line, col)
	}
	var m mesh.Data
	for i, item := range vv.List {
		pos, ok := item.asVec3()
		if !ok {
			return Value{}, fmt.Errorf("%d:%d: poly vertex %d must be [x, y, z]", line, col, i)
		}
		m.Vertices = append(m.Vertices, mesh.Vertex{Position: pos})
	}
	for fi, fItem := range fv.List {
		if fItem.Kind != valList || len(fItem.List) < 3 {
			return Value{}, fmt.Errorf("%d:%d: poly face %d must have at least 3 vertex indices", line, col, fi)
		}
		inds := make([]int, len(fItem.List))
		for j, iv := range fItem.List {
			if iv.Kind != valNum {
				return Value{}, fmt.Errorf("%d:%d: poly face %d index must be an integer", line, col, fi)
			}
			idx := int(iv.Num)
			if idx < 0 || idx >= len(m.Vertices) {
				return Value{}, fmt.Errorf("%d:%d: poly face %d index %d is out of range", line, col, fi, idx)
			}
			inds[j] = idx
		}
		m.Faces = append(m.Faces, mesh.Face{Indices: inds})
	}
	if len(m.Vertices) == 0 || len(m.Faces) == 0 {
		return Value{}, fmt.Errorf("%d:%d: poly needs at least one vertex and one face", line, col)
	}
	m.RebuildEdges()
	m.RecalculateNormals()
	m.AutoGeneratePlanarUVs()
	return Value{Kind: valMesh, Mesh: m}, nil
}

func (ev *Evaluator) execMeshOp(name string, args []boundArg, line, col int) (Value, error) {
	obj := &ev.res.Objects[ev.curObjIdx]
	m := &obj.Mesh
	num := func(idx int, def float64, names ...string) (float64, error) {
		v, err := numArg(args, idx, def, names...)
		if err != nil {
			return 0, fmt.Errorf("%d:%d: %s: %v", line, col, name, err)
		}
		return v, nil
	}
	opErr := func(format string, a ...any) (Value, error) {
		return Value{}, fmt.Errorf("%d:%d: %s: %s", line, col, name, fmt.Sprintf(format, a...))
	}

	switch name {
	case "extrude":
		dist, _ := num(1, 0.5, "dist", "distance", "d")
		if fv, ok := resolveArg(args, 0, "faces"); ok {
			if fv.Kind != valList {
				return opErr("faces must be a list of face indices")
			}
			for _, item := range fv.List {
				if item.Kind != valNum {
					return opErr("face indices must be numbers")
				}
				fi := int(item.Num)
				if fi < 0 || fi >= len(m.Faces) {
					return opErr("face %d out of range (0..%d)", fi, len(m.Faces)-1)
				}
				m.ExtrudeFace(fi, float32(dist))
			}
			return Value{}, nil
		}
		fi, _ := num(0, 0, "face", "f")
		faceIdx := int(fi)
		if faceIdx < 0 || faceIdx >= len(m.Faces) {
			return opErr("face %d out of range (0..%d)", faceIdx, len(m.Faces)-1)
		}
		m.ExtrudeFace(faceIdx, float32(dist))
		return Value{}, nil

	case "inset":
		fi, _ := num(0, 0, "face", "f")
		factor, _ := num(1, 0.2, "factor", "amount")
		faceIdx := int(fi)
		if faceIdx < 0 || faceIdx >= len(m.Faces) {
			return opErr("face %d out of range (0..%d)", faceIdx, len(m.Faces)-1)
		}
		m.InsetFace(faceIdx, float32(factor))
		return Value{}, nil

	case "subdivide":
		fi, ok := resolveArg(args, 0, "face", "f")
		if !ok {
			orig := len(m.Faces)
			for i := 0; i < orig; i++ {
				m.SubdivideFace(i)
			}
			return Value{}, nil
		}
		if fi.Kind != valNum {
			return opErr("face must be a number")
		}
		faceIdx := int(fi.Num)
		if faceIdx < 0 || faceIdx >= len(m.Faces) {
			return opErr("face %d out of range (0..%d)", faceIdx, len(m.Faces)-1)
		}
		m.SubdivideFace(faceIdx)
		return Value{}, nil

	case "loopcut":
		edge, _ := num(0, 0, "edge", "e")
		cuts, _ := num(1, 1, "cuts", "n")
		slide, _ := num(2, 0, "slide")
		if !m.LoopCutMulti(int(edge), int(cuts), float32(slide)) {
			return opErr("edge %d has no valid quad loop", int(edge))
		}
		return Value{}, nil

	case "delete_face":
		fi, _ := num(0, 0, "face", "f")
		m.DeleteFace(int(fi))
		return Value{}, nil

	case "delete_edge":
		ei, _ := num(0, 0, "edge", "e")
		m.DeleteEdge(int(ei))
		return Value{}, nil

	case "dissolve_edge":
		ei, _ := num(0, 0, "edge", "e")
		if !m.DissolveEdge(int(ei)) {
			return opErr("edge %d cannot be dissolved", int(ei))
		}
		return Value{}, nil

	case "mirror":
		axis, _ := num(0, 0, "axis")
		threshold, _ := num(1, 0.01, "threshold", "merge")
		m.ApplyMirror(int(axis), float32(threshold))
		return Value{}, nil

	case "solidify":
		thickness, _ := num(0, 0.15, "thickness", "t")
		offset, _ := num(1, -1.0, "offset")
		m.ApplySolidify(float32(thickness), float32(offset))
		return Value{}, nil

	case "smooth":
		angle, _ := num(0, 45.0, "angle")
		m.CalculateAutoSmoothNormals(float32(angle))
		return Value{}, nil

	case "flat":
		m.RecalculateNormals()
		return Value{}, nil

	case "uv_box":
		scale, _ := num(0, 1.0, "scale")
		m.AutoBoxUnwrap(nil, float32(scale))
		return Value{}, nil

	case "uv_planar":
		m.AutoGeneratePlanarUVs()
		return Value{}, nil

	case "uv_pack":
		margin, _ := num(0, 0.02, "margin")
		m.PackIslands(float32(margin))
		return Value{}, nil

	case "uv_swatch":
		u, _ := num(0, 0.5, "u")
		v, _ := num(1, 0.5, "v")
		m.CollapseToPaletteSwatch(nil, rl.Vector2{X: float32(u), Y: float32(v)})
		return Value{}, nil

	case "weld":
		tolerance, _ := num(0, 0.001, "tolerance")
		mesh.WeldDoubleVertices(m, float32(tolerance))
		return Value{}, nil

	case "triangulate":
		mesh.TriangulateNgons(m)
		return Value{}, nil

	case "translate":
		x, _ := num(0, 0, "x")
		y, _ := num(1, 0, "y")
		z, _ := num(2, 0, "z")
		for i := range m.Vertices {
			m.Vertices[i].Position.X += float32(x)
			m.Vertices[i].Position.Y += float32(y)
			m.Vertices[i].Position.Z += float32(z)
		}
		return Value{}, nil

	case "rotate_mesh":
		rx, _ := num(0, 0, "x")
		ry, _ := num(1, 0, "y")
		rz, _ := num(2, 0, "z")
		rot := rl.MatrixRotateXYZ(rl.Vector3{
			X: float32(rx) * rl.Deg2rad,
			Y: float32(ry) * rl.Deg2rad,
			Z: float32(rz) * rl.Deg2rad,
		})
		for i := range m.Vertices {
			m.Vertices[i].Position = rl.Vector3Transform(m.Vertices[i].Position, rot)
		}
		m.RecalculateNormals()
		return Value{}, nil

	case "scale_mesh":
		sx, _ := num(0, 1, "x")
		sy, _ := num(1, 1, "y")
		sz, _ := num(2, 1, "z")
		for i := range m.Vertices {
			m.Vertices[i].Position.X *= float32(sx)
			m.Vertices[i].Position.Y *= float32(sy)
			m.Vertices[i].Position.Z *= float32(sz)
		}
		m.RecalculateNormals()
		return Value{}, nil

	case "skin":
		mode := "smooth"
		if mv, ok := resolveArg(args, 0, "mode"); ok && mv.Kind == valStr {
			mode = mv.Str
		}
		rName := ""
		if rv, ok := resolveArg(args, 1, "rig"); ok {
			if rv.Kind == valRig {
				rName = rv.RigName
			} else if rv.Kind == valStr {
				rName = rv.Str
			}
		}
		falloff, _ := num(2, 2.5, "falloff")
		maxInf, _ := num(3, 4, "max_influences", "influences")
		ev.pendingSkin = append(ev.pendingSkin, skinOpRequest{
			kind: "skin", rigName: rName, mode: mode,
			falloff: float32(falloff), maxInfluences: int(maxInf), line: line, col: col,
		})
		return Value{}, nil

	case "attach":
		bv, ok := resolveArg(args, 0, "bone")
		if !ok || bv.Kind != valStr {
			return opErr("attach requires bone: \"BoneName\"")
		}
		rName := ""
		if rv, ok := resolveArg(args, 1, "rig"); ok {
			if rv.Kind == valRig {
				rName = rv.RigName
			} else if rv.Kind == valStr {
				rName = rv.Str
			}
		}
		ev.pendingSkin = append(ev.pendingSkin, skinOpRequest{
			kind: "attach", rigName: rName, boneName: bv.Str, line: line, col: col,
		})
		return Value{}, nil

	case "weight":
		bv, ok := resolveArg(args, 0, "bone")
		if !ok || bv.Kind != valStr {
			return opErr("weight requires bone: \"BoneName\"")
		}
		cv, ok2 := resolveArg(args, 1, "center", "at")
		if !ok2 {
			return opErr("weight requires center: [x, y, z]")
		}
		cPos, ok3 := cv.asVec3()
		if !ok3 {
			return opErr("weight center must be [x, y, z]")
		}
		rad, _ := num(2, 0.5, "radius", "r")
		str, _ := num(3, 1.0, "strength", "amount")
		ev.pendingSkin = append(ev.pendingSkin, skinOpRequest{
			kind: "weight", boneName: bv.Str, center: cPos,
			radius: float32(rad), strength: float32(str), line: line, col: col,
		})
		return Value{}, nil

	case "smooth_weights":
		iters, _ := num(0, 2, "iterations", "iters", "n")
		fac, _ := num(1, 0.5, "factor", "strength")
		ev.pendingSkin = append(ev.pendingSkin, skinOpRequest{
			kind: "smooth_weights", iterations: int(iters), factor: float32(fac), line: line, col: col,
		})
		return Value{}, nil

	case "prune_weights":
		thresh, _ := num(0, 0.01, "threshold", "min")
		ev.pendingSkin = append(ev.pendingSkin, skinOpRequest{
			kind: "prune_weights", threshold: float32(thresh), line: line, col: col,
		})
		return Value{}, nil

	case "normalize_weights":
		ev.pendingSkin = append(ev.pendingSkin, skinOpRequest{
			kind: "normalize_weights", line: line, col: col,
		})
		return Value{}, nil
	}

	return Value{}, fmt.Errorf("%d:%d: unknown mesh operation or function %q", line, col, name)
}
