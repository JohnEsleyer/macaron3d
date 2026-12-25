package lang

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type Evaluator struct {
	baseDir    string
	sourceFile string
	res        *SceneResult
	nextID     *int
	global     *env
	curObjIdx  int
	parentID   int
	callDepth  int

	rigByName  map[string]int
	curRigIdx  int
	curBoneIdx int
	curAnimIdx int
	curKeyIdx  int
	curPose    *mesh.BoneKeyframe
	curIK      *mesh.IKTarget

	boneHeadSet bool
	boneTailSet bool
	boneLenHint float32

	pendingSkin []skinOpRequest

	// Multi-file import & composition tracking.
	deps        map[string]bool
	importStack map[string]bool
	moduleCache map[string]*ModuleData
	slotNames   map[int]string
}

func newBuiltinEnv() *env {
	g := newEnv(nil)
	g.vars["PI"] = Value{Kind: valNum, Num: math.Pi}
	g.vars["TAU"] = Value{Kind: valNum, Num: math.Pi * 2}
	g.vars["X"] = Value{Kind: valNum, Num: 0}
	g.vars["Y"] = Value{Kind: valNum, Num: 1}
	g.vars["Z"] = Value{Kind: valNum, Num: 2}
	return g
}

// Compile lexes, parses, and evaluates a .mac script into a SceneResult.
func Compile(src string) (*SceneResult, error) {
	return CompileWithDir(src, "")
}

// CompileWithDir lexes, parses, and evaluates a .mac script with a base directory for relative imports/assets.
func CompileWithDir(src, baseDir string) (*SceneResult, error) {
	tokens, err := NewLexer(src).Tokenize()
	if err != nil {
		return nil, err
	}
	prog, err := NewParser(tokens).Parse()
	if err != nil {
		return nil, err
	}
	return evalWithSource(prog, baseDir, "")
}

// CompileFile reads, parses, and evaluates a .mac file, tracking its absolute path for cycle detection and hot reload.
func CompileFile(path string) (*SceneResult, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	tokens, err := NewLexer(string(data)).Tokenize()
	if err != nil {
		return nil, err
	}
	prog, err := NewParser(tokens).Parse()
	if err != nil {
		return nil, err
	}
	return evalWithSource(prog, filepath.Dir(absPath), absPath)
}

func Eval(prog *Program) (*SceneResult, error) {
	return EvalWithDir(prog, "")
}

func EvalWithDir(prog *Program, baseDir string) (*SceneResult, error) {
	return evalWithSource(prog, baseDir, "")
}

func evalWithSource(prog *Program, baseDir, sourceFile string) (*SceneResult, error) {
	g := newBuiltinEnv()
	nextID := 0
	importStack := make(map[string]bool)
	if sourceFile != "" {
		importStack[sourceFile] = true
	}

	ev := &Evaluator{
		baseDir:    baseDir,
		sourceFile: sourceFile,
		res: &SceneResult{
			SceneName: "Untitled",
			ShowGrid:  true,
			Materials: make(map[string]mesh.Material),
		},
		nextID:      &nextID,
		global:      g,
		curObjIdx:   -1,
		rigByName:   make(map[string]int),
		curRigIdx:   -1,
		curBoneIdx:  -1,
		curAnimIdx:  -1,
		curKeyIdx:   -1,
		deps:        make(map[string]bool),
		importStack: importStack,
		moduleCache: make(map[string]*ModuleData),
		slotNames:   make(map[int]string),
	}
	for _, st := range prog.Stmts {
		if _, err := ev.execStmt(st, g); err != nil {
			return nil, err
		}
	}
	if len(ev.deps) > 0 {
		deps := make([]string, 0, len(ev.deps))
		for p := range ev.deps {
			if p != sourceFile {
				deps = append(deps, p)
			}
		}
		sort.Strings(deps)
		ev.res.Dependencies = deps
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

	case ImportStmt:
		if err := ev.execImport(s, scope); err != nil {
			return nil, err
		}

	case ComponentStmt:
		compCopy := s
		scope.vars[s.Name] = Value{Kind: valComponent, Comp: &compCopy, Env: scope}

	case SlotStmt:
		return ev.execSlot(s, scope)

	case ReplaceStmt:
		return ev.execReplace(s, scope)

	case RigStmt:
		nv, err := ev.evalExpr(s.Name, scope)
		if err != nil {
			return nil, err
		}
		name := nv.Stringify()
		ev.res.Rigs = append(ev.res.Rigs, mesh.Skeleton{Name: name})
		rigIdx := len(ev.res.Rigs) - 1
		ev.rigByName[name] = rigIdx
		rigVal := Value{Kind: valRig, RigName: name}
		scope.vars[name] = rigVal
		// Rigs declared inside loops/functions remain addressable by name.
		if ev.global != nil {
			ev.global.vars[name] = rigVal
		}

		prevRig := ev.curRigIdx
		ev.curRigIdx = rigIdx
		sig, err := ev.execBlock(s.Body, newEnv(scope))
		ev.curRigIdx = prevRig
		if err != nil {
			return nil, err
		}
		ev.res.Rigs[rigIdx].ComputeBindPose()
		if sig != nil {
			return sig, nil
		}

	case BoneStmt:
		if ev.curRigIdx < 0 {
			return nil, fmt.Errorf("%d:%d: bone is only valid inside rig", s.Line, s.Col)
		}
		nv, err := ev.evalExpr(s.Name, scope)
		if err != nil {
			return nil, err
		}
		skel := &ev.res.Rigs[ev.curRigIdx]
		boneIdx := skel.AddBone(mesh.Bone{
			Name:   nv.Stringify(),
			Parent: -1,
			Deform: true,
			Weight: 1.0,
		})

		prevBone := ev.curBoneIdx
		prevHeadSet, prevTailSet, prevLenHint := ev.boneHeadSet, ev.boneTailSet, ev.boneLenHint
		ev.curBoneIdx = boneIdx
		ev.boneHeadSet = false
		ev.boneTailSet = false
		ev.boneLenHint = 0
		sig, err := ev.execBlock(s.Body, newEnv(scope))
		headSet, tailSet, lenHint := ev.boneHeadSet, ev.boneTailSet, ev.boneLenHint
		ev.curBoneIdx = prevBone
		ev.boneHeadSet, ev.boneTailSet, ev.boneLenHint = prevHeadSet, prevTailSet, prevLenHint
		if err != nil {
			return nil, err
		}

		bp := &skel.Bones[boneIdx]
		if !headSet && bp.Parent >= 0 && bp.Parent < len(skel.Bones) {
			bp.Head = skel.Bones[bp.Parent].Tail
		}
		if !tailSet {
			length := lenHint
			if length <= 0 {
				length = 0.3
			}
			bp.Tail = rl.Vector3Add(bp.Head, rl.Vector3{Y: length})
		}
		if sig != nil {
			return sig, nil
		}

	case AnimStmt:
		nv, err := ev.evalExpr(s.Name, scope)
		if err != nil {
			return nil, err
		}
		ev.res.Anims = append(ev.res.Anims, mesh.AnimationClip{
			Name: nv.Stringify(),
			FPS:  30,
			Loop: true,
		})
		animIdx := len(ev.res.Anims) - 1
		prevAnim := ev.curAnimIdx
		ev.curAnimIdx = animIdx
		sig, err := ev.execBlock(s.Body, newEnv(scope))
		ev.curAnimIdx = prevAnim
		if err != nil {
			return nil, err
		}

		c := &ev.res.Anims[animIdx]
		sort.SliceStable(c.Keyframes, func(i, j int) bool {
			return c.Keyframes[i].Time < c.Keyframes[j].Time
		})
		if c.Duration <= 0 && len(c.Keyframes) > 0 {
			c.Duration = c.Keyframes[len(c.Keyframes)-1].Time
		}
		// Bake any IK targets in each keyframe into FK bone rotations.
		if ri, ok := ev.rigByName[c.RigName]; ok {
			skel := &ev.res.Rigs[ri]
			for ki := range c.Keyframes {
				kf := &c.Keyframes[ki]
				if len(kf.IKs) == 0 {
					continue
				}
				pose := mesh.EvaluatePose(skel, c, kf.Time)
				for _, ik := range kf.IKs {
					solved := mesh.SolveIK(skel, pose, ik)
					for _, sb := range solved {
						merged := false
						for bi := range kf.Bones {
							if kf.Bones[bi].BoneName == sb.BoneName {
								kf.Bones[bi].HasRot = true
								kf.Bones[bi].RotOffset = sb.RotOffset
								merged = true
								break
							}
						}
						if !merged {
							kf.Bones = append(kf.Bones, sb)
						}
					}
				}
			}
		}
		if sig != nil {
			return sig, nil
		}

	case KeyStmt:
		if ev.curAnimIdx < 0 {
			return nil, fmt.Errorf("%d:%d: key is only valid inside anim", s.Line, s.Col)
		}
		tv, err := ev.evalExpr(s.Time, scope)
		if err != nil {
			return nil, err
		}
		if tv.Kind != valNum {
			return nil, fmt.Errorf("%d:%d: key time must be a number", s.Line, s.Col)
		}
		c := &ev.res.Anims[ev.curAnimIdx]
		c.Keyframes = append(c.Keyframes, mesh.AnimKeyframe{Time: float32(tv.Num), Ease: "linear"})
		keyIdx := len(c.Keyframes) - 1
		prevKey := ev.curKeyIdx
		ev.curKeyIdx = keyIdx
		sig, err := ev.execBlock(s.Body, newEnv(scope))
		ev.curKeyIdx = prevKey
		if err != nil {
			return nil, err
		}
		if sig != nil {
			return sig, nil
		}

	case PoseStmt:
		if ev.curAnimIdx < 0 || ev.curKeyIdx < 0 {
			return nil, fmt.Errorf("%d:%d: pose is only valid inside a key", s.Line, s.Col)
		}
		nv, err := ev.evalExpr(s.Bone, scope)
		if err != nil {
			return nil, err
		}
		bk := &mesh.BoneKeyframe{BoneName: nv.Stringify()}
		prevPose := ev.curPose
		ev.curPose = bk
		sig, err := ev.execBlock(s.Body, newEnv(scope))
		ev.curPose = prevPose
		if err != nil {
			return nil, err
		}
		kf := &ev.res.Anims[ev.curAnimIdx].Keyframes[ev.curKeyIdx]
		kf.Bones = append(kf.Bones, *bk)
		if sig != nil {
			return sig, nil
		}

	case IKStmt:
		if ev.curAnimIdx < 0 || ev.curKeyIdx < 0 {
			return nil, fmt.Errorf("%d:%d: ik is only valid inside a key", s.Line, s.Col)
		}
		nv, err := ev.evalExpr(s.Bone, scope)
		if err != nil {
			return nil, err
		}
		ik := &mesh.IKTarget{BoneName: nv.Stringify(), ChainLen: 2}
		prevIK := ev.curIK
		ev.curIK = ik
		sig, err := ev.execBlock(s.Body, newEnv(scope))
		ev.curIK = prevIK
		if err != nil {
			return nil, err
		}
		kf := &ev.res.Anims[ev.curAnimIdx].Keyframes[ev.curKeyIdx]
		kf.IKs = append(kf.IKs, *ik)
		if sig != nil {
			return sig, nil
		}

	case ObjStmt:
		nv, err := ev.evalExpr(s.Name, scope)
		if err != nil {
			return nil, err
		}
		name := nv.Stringify()
		var data mesh.Data
		var prefab *PrefabData
		if s.MeshExpr != nil {
			mv, err := ev.evalExpr(s.MeshExpr, scope)
			if err != nil {
				return nil, err
			}
			switch mv.Kind {
			case valMesh:
				data = cloneMeshData(mv.Mesh)
			case valPrefab:
				prefab = mv.Prefab
			case valModule:
				if mv.Module != nil {
					prefab = &mv.Module.Prefab
				}
			default:
				return nil, fmt.Errorf("%d:%d: obj %q initializer must produce a mesh, component instance, or module", s.Line, s.Col, name)
			}
		}
		obj := mesh.Object{
			ID:         ev.allocID(),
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
		if prefab != nil {
			ev.instantiatePrefab(prefab, obj.ID)
		}

		prevObjIdx := ev.curObjIdx
		prevParent := ev.parentID
		prevPending := ev.pendingSkin
		ev.curObjIdx = objIdx
		ev.parentID = obj.ID
		ev.pendingSkin = nil
		objScope := newEnv(scope)
		sig, err := ev.execBlock(s.Body, objScope)

		// Re-resolve index in case a replace statement compacted descendants.
		if err == nil {
			if idx := ev.findObjIdx(obj.ID); idx >= 0 {
				err = ev.finalizeObject(&ev.res.Objects[idx], s.Line, s.Col)
			}
		}

		ev.curObjIdx = prevObjIdx
		ev.parentID = prevParent
		ev.pendingSkin = prevPending
		if err != nil {
			return nil, err
		}
		if sig != nil {
			return sig, nil
		}

	case PropStmt:
		v, err := ev.evalExpr(s.Prop.Val, scope)
		if err != nil {
			return nil, err
		}
		switch {
		case ev.curPose != nil:
			if err := ev.applyPoseProp(ev.curPose, s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
				return nil, err
			}
		case ev.curIK != nil:
			if err := ev.applyIKProp(ev.curIK, s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
				return nil, err
			}
		case ev.curBoneIdx >= 0:
			if err := ev.applyBoneProp(ev.curBoneIdx, s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
				return nil, err
			}
		case ev.curKeyIdx >= 0 && ev.curAnimIdx >= 0:
			if err := ev.applyKeyProp(&ev.res.Anims[ev.curAnimIdx].Keyframes[ev.curKeyIdx], s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
				return nil, err
			}
		case ev.curAnimIdx >= 0:
			if err := ev.applyAnimProp(&ev.res.Anims[ev.curAnimIdx], s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
				return nil, err
			}
		case ev.curObjIdx >= 0 && ev.curObjIdx < len(ev.res.Objects):
			if err := ev.applyObjProp(&ev.res.Objects[ev.curObjIdx], s.Prop.Name, v, s.Prop.Line, s.Prop.Col); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%d:%d: property %q is only valid inside obj, group, slot, rig, anim, key, pose or ik", s.Prop.Line, s.Prop.Col, s.Prop.Name)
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
				for i, el := range v.List {
					if el.Kind != valNum {
						return Value{}, fmt.Errorf("%d:%d: cannot negate a non-numeric list", x.Line, x.Col)
					}
					out[i] = Value{Kind: valNum, Num: -el.Num}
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
		if tv.Kind == valModule && tv.Module != nil {
			if val, ok := tv.Module.Exports[x.Field]; ok {
				return val, nil
			}
			return Value{}, fmt.Errorf("%d:%d: module %q has no export %q", x.Line, x.Col, tv.Module.Name, x.Field)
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
			if val, exists := scope.get(id.Name); exists {
				if val.Kind == valFn {
					return ev.callUserFn(val, args, x.Line, x.Col)
				}
				if val.Kind == valComponent {
					return ev.callComponent(val, args, x.Line, x.Col)
				}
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
		if callee.Kind == valComponent {
			return ev.callComponent(callee, args, x.Line, x.Col)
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

	fnScope, err := ev.bindParams("function", fn.Name, fn.Params, fn.ParamDefaults, args, fnVal.Env, line, col)
	if err != nil {
		return Value{}, err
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
