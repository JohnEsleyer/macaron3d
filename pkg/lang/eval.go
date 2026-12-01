package lang

import (
	"fmt"
	"math"
	"strings"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// SceneResult is the compiled output of a .mac script.
type SceneResult struct {
	SceneName  string
	ShowGrid   bool
	HasGridSet bool
	Objects    []mesh.Object
	Materials  map[string]mesh.Material

	HasCamera bool
	CamPos    rl.Vector3
	CamTarget rl.Vector3
	CamFOV    float32

	HasBgColor bool
	BgColor    [4]float32

	Warnings []string
}

type valKind int

const (
	valNil valKind = iota
	valNum
	valStr
	valBool
	valList
	valMesh
	valMat
	valFn
)

type Value struct {
	Kind valKind
	Num  float64
	Str  string
	Bool bool
	List []Value
	Mesh mesh.Data
	Mat  mesh.Material
	Fn   *FnStmt
	Env  *env
}

type boundArg struct {
	Name string
	Val  Value
}

func (v Value) Stringify() string {
	switch v.Kind {
	case valNum:
		if v.Num == float64(int64(v.Num)) {
			return fmt.Sprintf("%d", int64(v.Num))
		}
		return fmt.Sprintf("%g", v.Num)
	case valStr:
		return v.Str
	case valBool:
		if v.Bool {
			return "true"
		}
		return "false"
	case valList:
		parts := make([]string, len(v.List))
		for i, e := range v.List {
			parts[i] = e.Stringify()
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case valMesh:
		return fmt.Sprintf("<mesh %d verts, %d faces>", len(v.Mesh.Vertices), len(v.Mesh.Faces))
	case valMat:
		return "<material>"
	case valFn:
		return "<function>"
	default:
		return "<nil>"
	}
}

func (v Value) asVec3() (rl.Vector3, bool) {
	if v.Kind != valList || len(v.List) != 3 {
		return rl.Vector3{}, false
	}
	for _, e := range v.List {
		if e.Kind != valNum {
			return rl.Vector3{}, false
		}
	}
	return rl.Vector3{X: float32(v.List[0].Num), Y: float32(v.List[1].Num), Z: float32(v.List[2].Num)}, true
}

func (v Value) asVec2() (rl.Vector2, bool) {
	if v.Kind != valList || len(v.List) != 2 {
		return rl.Vector2{}, false
	}
	if v.List[0].Kind != valNum || v.List[1].Kind != valNum {
		return rl.Vector2{}, false
	}
	return rl.Vector2{X: float32(v.List[0].Num), Y: float32(v.List[1].Num)}, true
}

func (v Value) asColor() ([4]float32, bool) {
	if v.Kind != valList || (len(v.List) != 3 && len(v.List) != 4) {
		return [4]float32{}, false
	}
	for _, e := range v.List {
		if e.Kind != valNum {
			return [4]float32{}, false
		}
	}
	a := float32(1.0)
	if len(v.List) == 4 {
		a = float32(v.List[3].Num)
	}
	return [4]float32{float32(v.List[0].Num), float32(v.List[1].Num), float32(v.List[2].Num), a}, true
}

type env struct {
	vars   map[string]Value
	parent *env
}

func newEnv(parent *env) *env {
	return &env{vars: make(map[string]Value), parent: parent}
}

func (e *env) get(name string) (Value, bool) {
	if v, ok := e.vars[name]; ok {
		return v, true
	}
	if e.parent != nil {
		return e.parent.get(name)
	}
	return Value{}, false
}

func (e *env) set(name string, v Value) bool {
	if _, ok := e.vars[name]; ok {
		e.vars[name] = v
		return true
	}
	if e.parent != nil {
		return e.parent.set(name, v)
	}
	return false
}

type returnSignal struct {
	val Value
}

type Evaluator struct {
	res       *SceneResult
	nextID    int
	global    *env
	curObjIdx int
	parentID  int
	callDepth int
}

// Compile lexes, parses, and evaluates a .mac script into a SceneResult.
func Compile(src string) (*SceneResult, error) {
	tokens, err := NewLexer(src).Tokenize()
	if err != nil {
		return nil, err
	}
	prog, err := NewParser(tokens).Parse()
	if err != nil {
		return nil, err
	}
	return Eval(prog)
}

func Eval(prog *Program) (*SceneResult, error) {
	g := newEnv(nil)
	g.vars["PI"] = Value{Kind: valNum, Num: math.Pi}
	g.vars["TAU"] = Value{Kind: valNum, Num: math.Pi * 2}
	g.vars["X"] = Value{Kind: valNum, Num: 0}
	g.vars["Y"] = Value{Kind: valNum, Num: 1}
	g.vars["Z"] = Value{Kind: valNum, Num: 2}

	ev := &Evaluator{
		res: &SceneResult{
			SceneName: "Untitled",
			ShowGrid:  true,
			Materials: make(map[string]mesh.Material),
		},
		global:    g,
		curObjIdx: -1,
	}
	for _, st := range prog.Stmts {
		if _, err := ev.execStmt(st, g); err != nil {
			return nil, err
		}
	}
	return ev.res, nil
}

func (ev *Evaluator) execBlock(stmts []Stmt, scope *env) (*returnSignal, error) {
	for _, st := range stmts {
		sig, err := ev.execStmt(st, scope)
		if err != nil {
			return nil, err
		}
		if sig != nil {
			return sig, nil
		}
	}
	return nil, nil
}

func (ev *Evaluator) execStmt(st Stmt, scope *env) (*returnSignal, error) {
	switch s := st.(type) {
	case SceneStmt:
		ev.res.SceneName = s.Name
		for _, pr := range s.Props {
			v, err := ev.evalExpr(pr.Val, scope)
			if err != nil {
				return nil, err
			}
			switch pr.Name {
			case "grid":
				if v.Kind != valBool {
					return nil, fmt.Errorf("%d:%d: scene.grid must be true or false", pr.Line, pr.Col)
				}
				ev.res.ShowGrid = v.Bool
				ev.res.HasGridSet = true
			case "bg", "background":
				col, ok := v.asColor()
				if !ok {
					return nil, fmt.Errorf("%d:%d: scene.%s must be a color", pr.Line, pr.Col, pr.Name)
				}
				ev.res.BgColor = col
				ev.res.HasBgColor = true
			default:
				return nil, fmt.Errorf("%d:%d: unknown scene property %q", pr.Line, pr.Col, pr.Name)
			}
		}

	case CameraStmt:
		ev.res.HasCamera = true
		ev.res.CamPos = rl.Vector3{X: 6, Y: 4, Z: 6}
		ev.res.CamTarget = rl.Vector3{X: 0, Y: 1, Z: 0}
		ev.res.CamFOV = 45
		for _, pr := range s.Props {
			v, err := ev.evalExpr(pr.Val, scope)
			if err != nil {
				return nil, err
			}
			switch pr.Name {
			case "pos", "at":
				vec, ok := v.asVec3()
				if !ok {
					return nil, fmt.Errorf("%d:%d: camera.%s must be [x, y, z]", pr.Line, pr.Col, pr.Name)
				}
				ev.res.CamPos = vec
			case "target", "look_at":
				vec, ok := v.asVec3()
				if !ok {
					return nil, fmt.Errorf("%d:%d: camera.%s must be [x, y, z]", pr.Line, pr.Col, pr.Name)
				}
				ev.res.CamTarget = vec
			case "fov":
				if v.Kind != valNum {
					return nil, fmt.Errorf("%d:%d: camera.fov must be a number", pr.Line, pr.Col)
				}
				ev.res.CamFOV = float32(v.Num)
			default:
				return nil, fmt.Errorf("%d:%d: unknown camera property %q", pr.Line, pr.Col, pr.Name)
			}
		}

	case MatStmt:
		mat := mesh.Material{
			Color:     [4]float32{0.82, 0.82, 0.84, 1.0},
			Roughness: 0.4,
			Metallic:  0.1,
			Opacity:   1.0,
		}
		for _, pr := range s.Props {
			v, err := ev.evalExpr(pr.Val, scope)
			if err != nil {
				return nil, err
			}
			switch pr.Name {
			case "color":
				col, ok := v.asColor()
				if !ok {
					return nil, fmt.Errorf("%d:%d: mat.color must be a hex color or [r, g, b(, a)]", pr.Line, pr.Col)
				}
				mat.Color = col
			case "roughness":
				if v.Kind != valNum {
					return nil, fmt.Errorf("%d:%d: mat.roughness must be a number", pr.Line, pr.Col)
				}
				mat.Roughness = float32(v.Num)
			case "metallic":
				if v.Kind != valNum {
					return nil, fmt.Errorf("%d:%d: mat.metallic must be a number", pr.Line, pr.Col)
				}
				mat.Metallic = float32(v.Num)
			case "opacity":
				if v.Kind != valNum {
					return nil, fmt.Errorf("%d:%d: mat.opacity must be a number", pr.Line, pr.Col)
				}
				mat.Opacity = float32(v.Num)
			case "double_sided":
				if v.Kind != valBool {
					return nil, fmt.Errorf("%d:%d: mat.double_sided must be true or false", pr.Line, pr.Col)
				}
				mat.DoubleSided = v.Bool
			case "texture":
				if v.Kind != valStr {
					return nil, fmt.Errorf("%d:%d: mat.texture must be a path string", pr.Line, pr.Col)
				}
				mat.TexturePath = v.Str
			default:
				return nil, fmt.Errorf("%d:%d: unknown material property %q", pr.Line, pr.Col, pr.Name)
			}
		}
		ev.res.Materials[s.Name] = mat
		scope.vars[s.Name] = Value{Kind: valMat, Mat: mat}

	case ObjStmt:
		nv, err := ev.evalExpr(s.Name, scope)
		if err != nil {
			return nil, err
		}
		name := nv.Stringify()
		var data mesh.Data
		if s.MeshExpr != nil {
			mv, err := ev.evalExpr(s.MeshExpr, scope)
			if err != nil {
				return nil, err
			}
			if mv.Kind != valMesh {
				return nil, fmt.Errorf("%d:%d: obj %q initializer must produce a mesh", s.Line, s.Col, name)
			}
			data = cloneMeshData(mv.Mesh)
		}
		ev.nextID++
		obj := mesh.Object{
			ID:         ev.nextID,
			Name:       name,
			ParentID:   ev.parentID,
			Scale:      rl.Vector3{X: 1, Y: 1, Z: 1},
			Visible:    true,
			Selectable: true,
			Mesh:       data,
			Material: mesh.Material{
				Color:     [4]float32{0.82, 0.82, 0.84, 1.0},
				Roughness: 0.4,
				Metallic:  0.1,
				Opacity:   1.0,
			},
			IsDirty: true,
		}
		ev.res.Objects = append(ev.res.Objects, obj)
		objIdx := len(ev.res.Objects) - 1

		prevObjIdx := ev.curObjIdx
		prevParent := ev.parentID
		ev.curObjIdx = objIdx
		ev.parentID = obj.ID
		objScope := newEnv(scope)
		sig, err := ev.execBlock(s.Body, objScope)
		ev.curObjIdx = prevObjIdx
		ev.parentID = prevParent
		if err != nil {
			return nil, err
		}
		if sig != nil {
			return sig, nil
		}

	case PropStmt:
		if ev.curObjIdx < 0 || ev.curObjIdx >= len(ev.res.Objects) {
			return nil, fmt.Errorf("%d:%d: property %q is only valid inside obj or group", s.Prop.Line, s.Prop.Col, s.Prop.Name)
		}
		v, err := ev.evalExpr(s.Prop.Val, scope)
		if err != nil {
			return nil, err
		}
		if err := ev.applyObjProp(&ev.res.Objects[ev.curObjIdx], s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
			return nil, err
		}

	case LetStmt:
		v, err := ev.evalExpr(s.Val, scope)
		if err != nil {
			return nil, err
		}
		scope.vars[s.Name] = v

	case AssignStmt:
		v, err := ev.evalExpr(s.Val, scope)
		if err != nil {
			return nil, err
		}
		if !scope.set(s.Name, v) {
			return nil, fmt.Errorf("%d:%d: undefined variable %q", s.Line, s.Col, s.Name)
		}

	case FnStmt:
		fnCopy := s
		scope.vars[s.Name] = Value{Kind: valFn, Fn: &fnCopy, Env: scope}

	case ReturnStmt:
		var v Value
		if s.Val != nil {
			var err error
			v, err = ev.evalExpr(s.Val, scope)
			if err != nil {
				return nil, err
			}
		}
		return &returnSignal{val: v}, nil

	case ForStmt:
		if r, ok := s.Iterable.(RangeExpr); ok {
			sv, err := ev.evalExpr(r.Start, scope)
			if err != nil {
				return nil, err
			}
			evVal, err := ev.evalExpr(r.End, scope)
			if err != nil {
				return nil, err
			}
			if sv.Kind != valNum || evVal.Kind != valNum {
				return nil, fmt.Errorf("%d:%d: range bounds must be numbers", s.Line, s.Col)
			}
			startI, endI := int(sv.Num), int(evVal.Num)
			if endI < startI {
				endI = startI
			}
			for i := startI; i < endI; i++ {
				loopScope := newEnv(scope)
				loopScope.vars[s.Var] = Value{Kind: valNum, Num: float64(i)}
				sig, err := ev.execBlock(s.Body, loopScope)
				if err != nil {
					return nil, err
				}
				if sig != nil {
					return sig, nil
				}
			}
		} else {
			lv, err := ev.evalExpr(s.Iterable, scope)
			if err != nil {
				return nil, err
			}
			if lv.Kind != valList {
				return nil, fmt.Errorf("%d:%d: for loop requires a range (0..N) or a list", s.Line, s.Col)
			}
			for _, item := range lv.List {
				loopScope := newEnv(scope)
				loopScope.vars[s.Var] = item
				sig, err := ev.execBlock(s.Body, loopScope)
				if err != nil {
					return nil, err
				}
				if sig != nil {
					return sig, nil
				}
			}
		}

	case IfStmt:
		cv, err := ev.evalExpr(s.Cond, scope)
		if err != nil {
			return nil, err
		}
		if cv.Kind != valBool {
			return nil, fmt.Errorf("%d:%d: if condition must be true or false", s.Line, s.Col)
		}
		branchScope := newEnv(scope)
		if cv.Bool {
			return ev.execBlock(s.Then, branchScope)
		}
		if len(s.Else) > 0 {
			return ev.execBlock(s.Else, branchScope)
		}

	case ExprStmt:
		if _, err := ev.evalExpr(s.Expr, scope); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (ev *Evaluator) applyObjProp(obj *mesh.Object, name string, v Value, line, col int) error {
	switch name {
	case "at", "pos", "position":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: %s must be [x, y, z]", line, col, name)
		}
		obj.Position = vec
	case "rot", "rotation":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: %s must be [rx, ry, rz] in degrees", line, col, name)
		}
		obj.Rotation = vec
	case "scale":
		if v.Kind == valNum {
			s := float32(v.Num)
			obj.Scale = rl.Vector3{X: s, Y: s, Z: s}
			return nil
		}
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: scale must be a number or [sx, sy, sz]", line, col)
		}
		obj.Scale = vec
	case "material", "mat":
		if v.Kind == valMat {
			obj.Material = v.Mat
			return nil
		}
		if v.Kind == valStr {
			if m, ok := ev.res.Materials[v.Str]; ok {
				obj.Material = m
				return nil
			}
			return fmt.Errorf("%d:%d: unknown material %q", line, col, v.Str)
		}
		return fmt.Errorf("%d:%d: material must be a material reference", line, col)
	case "color":
		c, ok := v.asColor()
		if !ok {
			return fmt.Errorf("%d:%d: color must be a hex color or [r, g, b(, a)]", line, col)
		}
		obj.Material.Color = c
	case "roughness":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: roughness must be a number", line, col)
		}
		obj.Material.Roughness = float32(v.Num)
	case "metallic":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: metallic must be a number", line, col)
		}
		obj.Material.Metallic = float32(v.Num)
	case "opacity":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: opacity must be a number", line, col)
		}
		obj.Material.Opacity = float32(v.Num)
	case "texture":
		if v.Kind != valStr {
			return fmt.Errorf("%d:%d: texture must be a path string", line, col)
		}
		obj.Material.TexturePath = v.Str
	case "double_sided":
		if v.Kind != valBool {
			return fmt.Errorf("%d:%d: double_sided must be true or false", line, col)
		}
		obj.Material.DoubleSided = v.Bool
	case "visible":
		if v.Kind != valBool {
			return fmt.Errorf("%d:%d: visible must be true or false", line, col)
		}
		obj.Visible = v.Bool
	case "wireframe":
		if v.Kind != valBool {
			return fmt.Errorf("%d:%d: wireframe must be true or false", line, col)
		}
		obj.Wireframe = v.Bool
	default:
		return fmt.Errorf("%d:%d: unknown object property %q", line, col, name)
	}
	return nil
}

func (ev *Evaluator) evalExpr(e Expr, scope *env) (Value, error) {
	switch x := e.(type) {
	case NumberLit:
		return Value{Kind: valNum, Num: x.Val}, nil
	case StringLit:
		return Value{Kind: valStr, Str: x.Val}, nil
	case BoolLit:
		return Value{Kind: valBool, Bool: x.Val}, nil
	case ColorLit:
		return Value{Kind: valList, List: []Value{
			{Kind: valNum, Num: float64(x.RGBA[0])},
			{Kind: valNum, Num: float64(x.RGBA[1])},
			{Kind: valNum, Num: float64(x.RGBA[2])},
			{Kind: valNum, Num: float64(x.RGBA[3])},
		}}, nil
	case ListLit:
		out := make([]Value, len(x.Elems))
		for i, el := range x.Elems {
			v, err := ev.evalExpr(el, scope)
			if err != nil {
				return Value{}, err
			}
			out[i] = v
		}
		return Value{Kind: valList, List: out}, nil
	case IdentExpr:
		if v, ok := scope.get(x.Name); ok {
			return v, nil
		}
		return Value{}, fmt.Errorf("%d:%d: undefined identifier %q", x.Line, x.Col, x.Name)
	case UnaryExpr:
		v, err := ev.evalExpr(x.Val, scope)
		if err != nil {
			return Value{}, err
		}
		switch x.Op {
		case "-":
			if v.Kind == valNum {
				return Value{Kind: valNum, Num: -v.Num}, nil
			}
			if v.Kind == valList {
				out := make([]Value, len(v.List))
				for i, e := range v.List {
					if e.Kind != valNum {
						return Value{}, fmt.Errorf("%d:%d: cannot negate a non-numeric list", x.Line, x.Col)
					}
					out[i] = Value{Kind: valNum, Num: -e.Num}
				}
				return Value{Kind: valList, List: out}, nil
			}
			return Value{}, fmt.Errorf("%d:%d: unary '-' requires a number or vector", x.Line, x.Col)
		case "!":
			if v.Kind != valBool {
				return Value{}, fmt.Errorf("%d:%d: '!' requires true or false", x.Line, x.Col)
			}
			return Value{Kind: valBool, Bool: !v.Bool}, nil
		}

	case BinaryExpr:
		if x.Op == "&&" {
			lv, err := ev.evalExpr(x.Left, scope)
			if err != nil {
				return Value{}, err
			}
			if lv.Kind != valBool {
				return Value{}, fmt.Errorf("%d:%d: '&&' requires true or false", x.Line, x.Col)
			}
			if !lv.Bool {
				return Value{Kind: valBool, Bool: false}, nil
			}
			rv, err := ev.evalExpr(x.Right, scope)
			if err != nil {
				return Value{}, err
			}
			if rv.Kind != valBool {
				return Value{}, fmt.Errorf("%d:%d: '&&' requires true or false", x.Line, x.Col)
			}
			return Value{Kind: valBool, Bool: rv.Bool}, nil
		}
		if x.Op == "||" {
			lv, err := ev.evalExpr(x.Left, scope)
			if err != nil {
				return Value{}, err
			}
			if lv.Kind != valBool {
				return Value{}, fmt.Errorf("%d:%d: '||' requires true or false", x.Line, x.Col)
			}
			if lv.Bool {
				return Value{Kind: valBool, Bool: true}, nil
			}
			rv, err := ev.evalExpr(x.Right, scope)
			if err != nil {
				return Value{}, err
			}
			if rv.Kind != valBool {
				return Value{}, fmt.Errorf("%d:%d: '||' requires true or false", x.Line, x.Col)
			}
			return Value{Kind: valBool, Bool: rv.Bool}, nil
		}
		lv, err := ev.evalExpr(x.Left, scope)
		if err != nil {
			return Value{}, err
		}
		rv, err := ev.evalExpr(x.Right, scope)
		if err != nil {
			return Value{}, err
		}
		return evalBinary(x.Op, lv, rv, x.Line, x.Col)

	case IndexExpr:
		tv, err := ev.evalExpr(x.Target, scope)
		if err != nil {
			return Value{}, err
		}
		iv, err := ev.evalExpr(x.Index, scope)
		if err != nil {
			return Value{}, err
		}
		if tv.Kind != valList || iv.Kind != valNum {
			return Value{}, fmt.Errorf("%d:%d: index requires a list and an integer", x.Line, x.Col)
		}
		idx := int(iv.Num)
		if idx < 0 || idx >= len(tv.List) {
			return Value{}, fmt.Errorf("%d:%d: index %d out of range (0..%d)", x.Line, x.Col, idx, len(tv.List)-1)
		}
		return tv.List[idx], nil

	case MemberExpr:
		tv, err := ev.evalExpr(x.Target, scope)
		if err != nil {
			return Value{}, err
		}
		if tv.Kind == valList {
			switch x.Field {
			case "x", "r":
				if len(tv.List) >= 1 {
					return tv.List[0], nil
				}
			case "y", "g":
				if len(tv.List) >= 2 {
					return tv.List[1], nil
				}
			case "z", "b":
				if len(tv.List) >= 3 {
					return tv.List[2], nil
				}
			case "w", "a":
				if len(tv.List) >= 4 {
					return tv.List[3], nil
				}
			case "len":
				return Value{Kind: valNum, Num: float64(len(tv.List))}, nil
			}
		}
		return Value{}, fmt.Errorf("%d:%d: unknown field %q", x.Line, x.Col, x.Field)

	case CallExpr:
		args := make([]boundArg, len(x.Args))
		for i, a := range x.Args {
			av, err := ev.evalExpr(a.Val, scope)
			if err != nil {
				return Value{}, err
			}
			args[i] = boundArg{Name: a.Name, Val: av}
		}
		if id, ok := x.Callee.(IdentExpr); ok {
			if fnVal, exists := scope.get(id.Name); exists && fnVal.Kind == valFn {
				return ev.callUserFn(fnVal, args, x.Line, x.Col)
			}
			return ev.callBuiltin(id.Name, args, x.Line, x.Col)
		}
		callee, err := ev.evalExpr(x.Callee, scope)
		if err != nil {
			return Value{}, err
		}
		if callee.Kind == valFn {
			return ev.callUserFn(callee, args, x.Line, x.Col)
		}
		return Value{}, fmt.Errorf("%d:%d: expression is not callable", x.Line, x.Col)
	}
	return Value{}, nil
}

func (ev *Evaluator) callUserFn(fnVal Value, args []boundArg, line, col int) (Value, error) {
	fn := fnVal.Fn
	if fn == nil {
		return Value{}, fmt.Errorf("%d:%d: invalid function value", line, col)
	}
	if ev.callDepth > 64 {
		return Value{}, fmt.Errorf("%d:%d: max recursion depth exceeded in %q", line, col, fn.Name)
	}
	ev.callDepth++
	defer func() { ev.callDepth-- }()

	parent := fnVal.Env
	if parent == nil {
		parent = ev.global
	}
	fnScope := newEnv(parent)

	posIdx := 0
	for _, a := range args {
		if a.Name != "" {
			continue
		}
		if posIdx >= len(fn.Params) {
			return Value{}, fmt.Errorf("%d:%d: too many arguments for function %q", line, col, fn.Name)
		}
		fnScope.vars[fn.Params[posIdx]] = a.Val
		posIdx++
	}
	for _, a := range args {
		if a.Name == "" {
			continue
		}
		known := false
		for _, pName := range fn.Params {
			if pName == a.Name {
				fnScope.vars[pName] = a.Val
				known = true
				break
			}
		}
		if !known {
			return Value{}, fmt.Errorf("%d:%d: unknown argument %q for function %q", line, col, a.Name, fn.Name)
		}
	}
	for _, pName := range fn.Params {
		if _, ok := fnScope.vars[pName]; !ok {
			return Value{}, fmt.Errorf("%d:%d: missing argument %q for function %q", line, col, pName, fn.Name)
		}
	}
	sig, err := ev.execBlock(fn.Body, fnScope)
	if err != nil {
		return Value{}, err
	}
	if sig != nil {
		return sig.val, nil
	}
	return Value{}, nil
}

func evalBinary(op string, l, r Value, line, col int) (Value, error) {
	if op == "+" && (l.Kind == valStr || r.Kind == valStr) {
		return Value{Kind: valStr, Str: l.Stringify() + r.Stringify()}, nil
	}
	if l.Kind == valNum && r.Kind == valNum {
		switch op {
		case "+":
			return Value{Kind: valNum, Num: l.Num + r.Num}, nil
		case "-":
			return Value{Kind: valNum, Num: l.Num - r.Num}, nil
		case "*":
			return Value{Kind: valNum, Num: l.Num * r.Num}, nil
		case "/":
			if r.Num == 0 {
				return Value{}, fmt.Errorf("%d:%d: division by zero", line, col)
			}
			return Value{Kind: valNum, Num: l.Num / r.Num}, nil
		case "%":
			if int64(r.Num) == 0 {
				return Value{}, fmt.Errorf("%d:%d: modulo by zero", line, col)
			}
			return Value{Kind: valNum, Num: float64(int64(l.Num) % int64(r.Num))}, nil
		case "==":
			return Value{Kind: valBool, Bool: l.Num == r.Num}, nil
		case "!=":
			return Value{Kind: valBool, Bool: l.Num != r.Num}, nil
		case "<":
			return Value{Kind: valBool, Bool: l.Num < r.Num}, nil
		case "<=":
			return Value{Kind: valBool, Bool: l.Num <= r.Num}, nil
		case ">":
			return Value{Kind: valBool, Bool: l.Num > r.Num}, nil
		case ">=":
			return Value{Kind: valBool, Bool: l.Num >= r.Num}, nil
		}
	}
	if l.Kind == valStr && r.Kind == valStr {
		switch op {
		case "==":
			return Value{Kind: valBool, Bool: l.Str == r.Str}, nil
		case "!=":
			return Value{Kind: valBool, Bool: l.Str != r.Str}, nil
		}
	}
	if l.Kind == valList && r.Kind == valList && len(l.List) == len(r.List) {
		switch op {
		case "+", "-":
			out := make([]Value, len(l.List))
			for i := range l.List {
				if l.List[i].Kind != valNum || r.List[i].Kind != valNum {
					return Value{}, fmt.Errorf("%d:%d: vector operation requires numeric elements", line, col)
				}
				if op == "+" {
					out[i] = Value{Kind: valNum, Num: l.List[i].Num + r.List[i].Num}
				} else {
					out[i] = Value{Kind: valNum, Num: l.List[i].Num - r.List[i].Num}
				}
			}
			return Value{Kind: valList, List: out}, nil
		case "==", "!=":
			eq := true
			for i := range l.List {
				if !valuesEqual(l.List[i], r.List[i]) {
					eq = false
					break
				}
			}
			if op == "!=" {
				eq = !eq
			}
			return Value{Kind: valBool, Bool: eq}, nil
		}
	}
	if l.Kind == valList && r.Kind == valNum && (op == "*" || op == "/") {
		if op == "/" && r.Num == 0 {
			return Value{}, fmt.Errorf("%d:%d: division by zero", line, col)
		}
		out := make([]Value, len(l.List))
		for i := range l.List {
			if l.List[i].Kind != valNum {
				return Value{}, fmt.Errorf("%d:%d: vector scaling requires numeric elements", line, col)
			}
			if op == "*" {
				out[i] = Value{Kind: valNum, Num: l.List[i].Num * r.Num}
			} else {
				out[i] = Value{Kind: valNum, Num: l.List[i].Num / r.Num}
			}
		}
		return Value{Kind: valList, List: out}, nil
	}
	if l.Kind == valNum && r.Kind == valList && op == "*" {
		out := make([]Value, len(r.List))
		for i := range r.List {
			if r.List[i].Kind != valNum {
				return Value{}, fmt.Errorf("%d:%d: vector scaling requires numeric elements", line, col)
			}
			out[i] = Value{Kind: valNum, Num: l.Num * r.List[i].Num}
		}
		return Value{Kind: valList, List: out}, nil
	}
	if op == "==" || op == "!=" {
		eq := valuesEqual(l, r)
		if op == "!=" {
			eq = !eq
		}
		return Value{Kind: valBool, Bool: eq}, nil
	}
	return Value{}, fmt.Errorf("%d:%d: operator %q is not valid for these values", line, col, op)
}

func valuesEqual(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case valNil:
		return true
	case valNum:
		return a.Num == b.Num
	case valStr:
		return a.Str == b.Str
	case valBool:
		return a.Bool == b.Bool
	case valList:
		if len(a.List) != len(b.List) {
			return false
		}
		for i := range a.List {
			if !valuesEqual(a.List[i], b.List[i]) {
				return false
			}
		}
		return true
	}
	return a.Stringify() == b.Stringify()
}

func resolveArg(args []boundArg, idx int, names ...string) (Value, bool) {
	for _, a := range args {
		for _, n := range names {
			if a.Name == n {
				return a.Val, true
			}
		}
	}
	posCount := 0
	for _, a := range args {
		if a.Name == "" {
			if posCount == idx {
				return a.Val, true
			}
			posCount++
		}
	}
	return Value{}, false
}

func numArg(args []boundArg, idx int, def float64, names ...string) (float64, error) {
	v, ok := resolveArg(args, idx, names...)
	if !ok {
		return def, nil
	}
	if v.Kind != valNum {
		name := fmt.Sprintf("argument %d", idx+1)
		if len(names) > 0 {
			name = names[0]
		}
		return 0, fmt.Errorf("%s must be a number", name)
	}
	return v.Num, nil
}

func (ev *Evaluator) callBuiltin(name string, args []boundArg, line, col int) (Value, error) {
	num := func(idx int, def float64, names ...string) (float64, error) {
		v, err := numArg(args, idx, def, names...)
		if err != nil {
			return 0, fmt.Errorf("%d:%d: %s: %v", line, col, name, err)
		}
		return v, nil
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
	}
	return Value{}, fmt.Errorf("%d:%d: unknown mesh operation or function %q", line, col, name)
}

func cloneMeshData(m mesh.Data) mesh.Data {
	cp := mesh.Data{
		Vertices: append([]mesh.Vertex(nil), m.Vertices...),
		Faces:    make([]mesh.Face, len(m.Faces)),
		Edges:    append([]mesh.Edge(nil), m.Edges...),
	}
	for i, f := range m.Faces {
		cp.Faces[i] = f
		cp.Faces[i].Indices = append([]int(nil), f.Indices...)
		if len(f.UVs) > 0 {
			cp.Faces[i].UVs = append([]rl.Vector2(nil), f.UVs...)
		}
	}
	return cp
}
