package lang

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"macaron/pkg/io"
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

	Rigs  []mesh.Skeleton
	Anims []mesh.AnimationClip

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
	valRig
)

type Value struct {
	Kind    valKind
	Num     float64
	Str     string
	Bool    bool
	List    []Value
	Mesh    mesh.Data
	Mat     mesh.Material
	Fn      *FnStmt
	Env     *env
	RigName string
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
	case valRig:
		return "<rig " + v.RigName + ">"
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

type skinOpRequest struct {
	kind          string // "skin", "attach", "weight", "smooth_weights", "prune_weights", "normalize_weights"
	rigName       string
	mode          string
	falloff       float32
	maxInfluences int
	boneName      string
	center        rl.Vector3
	radius        float32
	strength      float32
	iterations    int
	factor        float32
	threshold     float32
	line, col     int
}

type Evaluator struct {
	baseDir   string
	res       *SceneResult
	nextID    int
	global    *env
	curObjIdx int
	parentID  int
	callDepth int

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
}

// Compile lexes, parses, and evaluates a .mac script into a SceneResult.
func Compile(src string) (*SceneResult, error) {
	return CompileWithDir(src, "")
}

// CompileWithDir lexes, parses, and evaluates a .mac script with a base directory for relative assets.
func CompileWithDir(src, baseDir string) (*SceneResult, error) {
	tokens, err := NewLexer(src).Tokenize()
	if err != nil {
		return nil, err
	}
	prog, err := NewParser(tokens).Parse()
	if err != nil {
		return nil, err
	}
	return EvalWithDir(prog, baseDir)
}

func Eval(prog *Program) (*SceneResult, error) {
	return EvalWithDir(prog, "")
}

func EvalWithDir(prog *Program, baseDir string) (*SceneResult, error) {
	g := newEnv(nil)
	g.vars["PI"] = Value{Kind: valNum, Num: math.Pi}
	g.vars["TAU"] = Value{Kind: valNum, Num: math.Pi * 2}
	g.vars["X"] = Value{Kind: valNum, Num: 0}
	g.vars["Y"] = Value{Kind: valNum, Num: 1}
	g.vars["Z"] = Value{Kind: valNum, Num: 2}

	ev := &Evaluator{
		baseDir: baseDir,
		res: &SceneResult{
			SceneName: "Untitled",
			ShowGrid:  true,
			Materials: make(map[string]mesh.Material),
		},
		global:     g,
		curObjIdx:  -1,
		rigByName:  make(map[string]int),
		curRigIdx:  -1,
		curBoneIdx: -1,
		curAnimIdx: -1,
		curKeyIdx:  -1,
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
		// Rigs declared inside loops/functions still need to be addressable by
		// name from later top-level objects and animation clips.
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
		// Bake any IK targets in each keyframe into FK bone rotations,
		// merging into existing bone entries so glTF timestamps stay unique.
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
		prevPending := ev.pendingSkin
		ev.curObjIdx = objIdx
		ev.parentID = obj.ID
		ev.pendingSkin = nil
		objScope := newEnv(scope)
		sig, err := ev.execBlock(s.Body, objScope)

		// Finalize this object: bake its local transform into rig space and
		// apply deferred skinning/attachment operations.
		if err == nil {
			if err = ev.finalizeObject(&ev.res.Objects[objIdx], s.Line, s.Col); err != nil {
				ev.curObjIdx = prevObjIdx
				ev.parentID = prevParent
				ev.pendingSkin = prevPending
				return nil, err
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
			return nil, fmt.Errorf("%d:%d: property %q is only valid inside obj, rig, anim, key, pose or ik", s.Prop.Line, s.Prop.Col, s.Prop.Name)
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

func (ev *Evaluator) applyPoseProp(bk *mesh.BoneKeyframe, name string, v Value, line, col int) error {
	switch name {
	case "rot", "rotation":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: pose.%s must be [rx, ry, rz] in degrees", line, col, name)
		}
		bk.HasRot = true
		bk.RotOffset = mesh.QuatFromEulerXYZDeg(vec.X, vec.Y, vec.Z)
	case "pos", "position":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: pose.%s must be [x, y, z]", line, col, name)
		}
		bk.HasPos = true
		bk.PosOffset = vec
	case "scale":
		if v.Kind == valNum {
			s := float32(v.Num)
			bk.HasScale = true
			bk.Scale = rl.Vector3{X: s, Y: s, Z: s}
			return nil
		}
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: pose.scale must be a number or [sx, sy, sz]", line, col)
		}
		bk.HasScale = true
		bk.Scale = vec
	default:
		return fmt.Errorf("%d:%d: unknown pose property %q", line, col, name)
	}
	return nil
}

func (ev *Evaluator) applyIKProp(ik *mesh.IKTarget, name string, v Value, line, col int) error {
	switch name {
	case "target":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: ik.target must be [x, y, z]", line, col)
		}
		ik.Target = vec
	case "pole":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: ik.pole must be [x, y, z]", line, col)
		}
		ik.Pole = vec
		ik.HasPole = true
	case "chain", "chain_len", "chainlen":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: ik.chain must be a number", line, col)
		}
		ik.ChainLen = int(v.Num)
	case "use_head":
		if v.Kind != valBool {
			return fmt.Errorf("%d:%d: ik.use_head must be true or false", line, col)
		}
		ik.UseHead = v.Bool
	default:
		return fmt.Errorf("%d:%d: unknown ik property %q", line, col, name)
	}
	return nil
}

func (ev *Evaluator) applyBoneProp(boneIdx int, name string, v Value, line, col int) error {
	if ev.curRigIdx < 0 || ev.curRigIdx >= len(ev.res.Rigs) {
		return fmt.Errorf("%d:%d: bone property %q outside rig", line, col, name)
	}
	skel := &ev.res.Rigs[ev.curRigIdx]
	if boneIdx < 0 || boneIdx >= len(skel.Bones) {
		return fmt.Errorf("%d:%d: invalid bone index", line, col)
	}
	b := &skel.Bones[boneIdx]
	switch name {
	case "parent":
		if v.Kind != valStr {
			return fmt.Errorf("%d:%d: bone.parent must be a bone name string", line, col)
		}
		pi := skel.FindBone(v.Str)
		if pi < 0 {
			return fmt.Errorf("%d:%d: bone.parent unknown bone %q", line, col, v.Str)
		}
		b.Parent = pi
	case "head":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: bone.head must be [x, y, z]", line, col)
		}
		b.Head = vec
		ev.boneHeadSet = true
	case "tail":
		vec, ok := v.asVec3()
		if !ok {
			return fmt.Errorf("%d:%d: bone.tail must be [x, y, z]", line, col)
		}
		b.Tail = vec
		ev.boneTailSet = true
	case "roll":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: bone.roll must be a number", line, col)
		}
		b.Roll = float32(v.Num)
	case "radius", "r":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: bone.radius must be a number", line, col)
		}
		b.Radius = float32(v.Num)
	case "weight":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: bone.weight must be a number", line, col)
		}
		b.Weight = float32(v.Num)
	case "deform":
		if v.Kind != valBool {
			return fmt.Errorf("%d:%d: bone.deform must be true or false", line, col)
		}
		b.Deform = v.Bool
	case "length":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: bone.length must be a number", line, col)
		}
		ev.boneLenHint = float32(v.Num)
	default:
		return fmt.Errorf("%d:%d: unknown bone property %q", line, col, name)
	}
	return nil
}

func (ev *Evaluator) applyKeyProp(kf *mesh.AnimKeyframe, name string, v Value, line, col int) error {
	switch name {
	case "ease", "interpolation", "interp":
		if v.Kind != valStr {
			return fmt.Errorf("%d:%d: key.ease must be a string", line, col)
		}
		kf.Ease = v.Str
	default:
		return fmt.Errorf("%d:%d: unknown key property %q", line, col, name)
	}
	return nil
}

func (ev *Evaluator) applyAnimProp(clip *mesh.AnimationClip, name string, v Value, line, col int) error {
	switch name {
	case "rig":
		if v.Kind == valRig {
			clip.RigName = v.RigName
			return nil
		}
		if v.Kind == valStr {
			clip.RigName = v.Str
			return nil
		}
		return fmt.Errorf("%d:%d: anim.rig must be a rig name", line, col)
	case "fps":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: anim.fps must be a number", line, col)
		}
		clip.FPS = float32(v.Num)
	case "duration":
		if v.Kind != valNum {
			return fmt.Errorf("%d:%d: anim.duration must be a number", line, col)
		}
		clip.Duration = float32(v.Num)
	case "loop":
		if v.Kind != valBool {
			return fmt.Errorf("%d:%d: anim.loop must be true or false", line, col)
		}
		clip.Loop = v.Bool
	default:
		return fmt.Errorf("%d:%d: unknown anim property %q", line, col, name)
	}
	return nil
}

func (ev *Evaluator) finalizeObject(built *mesh.Object, line, col int) error {
	reqs := ev.pendingSkin
	ev.pendingSkin = nil

	if built.RigName == "" && len(reqs) == 0 {
		return nil
	}

	// Bake object local transform into vertices so rig-space coordinates
	// and glTF 2.0 skinned-mesh rules match identically.
	identityPos := built.Position == (rl.Vector3{})
	identityRot := built.Rotation == (rl.Vector3{})
	identityScale := built.Scale == (rl.Vector3{X: 1, Y: 1, Z: 1})
	if !identityPos || !identityRot || !identityScale {
		mat := built.GetLocalMatrix()
		rotMat := rl.MatrixRotateXYZ(rl.Vector3{
			X: built.Rotation.X * rl.Deg2rad,
			Y: built.Rotation.Y * rl.Deg2rad,
			Z: built.Rotation.Z * rl.Deg2rad,
		})
		for vi := range built.Mesh.Vertices {
			built.Mesh.Vertices[vi].Position = rl.Vector3Transform(built.Mesh.Vertices[vi].Position, mat)
			n := rl.Vector3Transform(built.Mesh.Vertices[vi].Normal, rotMat)
			if rl.Vector3Length(n) > 1e-5 {
				built.Mesh.Vertices[vi].Normal = rl.Vector3Normalize(n)
			}
		}
		built.Mesh.RecalculateNormals()
		built.Position = rl.Vector3{}
		built.Rotation = rl.Vector3{}
		built.Scale = rl.Vector3{X: 1, Y: 1, Z: 1}
		built.IsDirty = true
	}

	if len(reqs) == 0 {
		reqs = append(reqs, skinOpRequest{
			kind: "skin", rigName: built.RigName, mode: "smooth", falloff: 2.5,
			maxInfluences: 4, line: line, col: col,
		})
	}

	for _, req := range reqs {
		rName := req.rigName
		if rName == "" {
			rName = built.RigName
		}
		ri, ok := ev.rigByName[rName]
		if !ok {
			return fmt.Errorf("%d:%d: unknown rig %q", req.line, req.col, rName)
		}
		if built.RigName == "" {
			built.RigName = rName
		}
		skel := &ev.res.Rigs[ri]
		switch req.kind {
		case "skin":
			built.Mesh.AutoSkin(skel, req.mode, req.falloff, req.maxInfluences)
		case "attach":
			if !built.Mesh.AttachToBone(skel, req.boneName) {
				return fmt.Errorf("%d:%d: attach: unknown bone %q in rig %q", req.line, req.col, req.boneName, rName)
			}
			built.AttachedBone = req.boneName
		case "weight":
			if !built.Mesh.PaintBoneWeight(skel, req.boneName, req.center, req.radius, req.strength) {
				return fmt.Errorf("%d:%d: weight: unknown bone %q in rig %q", req.line, req.col, req.boneName, rName)
			}
		case "smooth_weights":
			built.Mesh.SmoothSkinWeights(req.iterations, req.factor)
		case "prune_weights":
			built.Mesh.PruneSkinWeights(req.threshold)
		case "normalize_weights":
			built.Mesh.NormalizeSkinWeights()
		}
	}
	return nil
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
	case "rig":
		if v.Kind == valRig {
			obj.RigName = v.RigName
			return nil
		}
		if v.Kind == valStr {
			obj.RigName = v.Str
			return nil
		}
		return fmt.Errorf("%d:%d: rig must be a rig name", line, col)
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

	if name == "import_anim" {
		pv, ok := resolveArg(args, 0, "path", "file")
		if !ok || pv.Kind != valStr {
			return Value{}, fmt.Errorf("%d:%d: import_anim requires a .glb path string", line, col)
		}
		rName := ""
		if rv, ok := resolveArg(args, 1, "rig"); ok {
			if rv.Kind == valRig {
				rName = rv.RigName
			} else if rv.Kind == valStr {
				rName = rv.Str
			}
		}
		if rName == "" && len(ev.res.Rigs) > 0 {
			rName = ev.res.Rigs[0].Name
		}
		ri, ok := ev.rigByName[rName]
		if !ok {
			return Value{}, fmt.Errorf("%d:%d: import_anim: unknown rig %q", line, col, rName)
		}
		clipName := ""
		if nv, ok := resolveArg(args, 2, "name"); ok && nv.Kind == valStr {
			clipName = nv.Str
		}
		fullPath := pv.Str
		if !filepath.IsAbs(fullPath) && ev.baseDir != "" {
			fullPath = filepath.Join(ev.baseDir, fullPath)
		}
		clip, err := io.ImportMixamoGLB(fullPath, clipName, &ev.res.Rigs[ri])
		if err != nil {
			return Value{}, fmt.Errorf("%d:%d: import_anim: %v", line, col, err)
		}
		if lv, ok := resolveArg(args, 3, "loop"); ok && lv.Kind == valBool {
			clip.Loop = lv.Bool
		}
		ev.res.Anims = append(ev.res.Anims, clip)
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

	if name == "import_anim" {
		pv, ok := resolveArg(args, 0, "path", "file")
		if !ok || pv.Kind != valStr {
			return Value{}, fmt.Errorf("%d:%d: import_anim requires a .glb path string", line, col)
		}
		rName := ""
		if rv, ok := resolveArg(args, 1, "rig"); ok {
			if rv.Kind == valRig {
				rName = rv.RigName
			} else if rv.Kind == valStr {
				rName = rv.Str
			}
		}
		if rName == "" && len(ev.res.Rigs) > 0 {
			rName = ev.res.Rigs[0].Name
		}
		ri, ok := ev.rigByName[rName]
		if !ok {
			return Value{}, fmt.Errorf("%d:%d: import_anim: unknown rig %q", line, col, rName)
		}
		clipName := ""
		if nv, ok := resolveArg(args, 2, "name"); ok && nv.Kind == valStr {
			clipName = nv.Str
		}
		fullPath := pv.Str
		if !filepath.IsAbs(fullPath) && ev.baseDir != "" {
			fullPath = filepath.Join(ev.baseDir, fullPath)
		}
		clip, err := io.ImportMixamoGLB(fullPath, clipName, &ev.res.Rigs[ri])
		if err != nil {
			return Value{}, fmt.Errorf("%d:%d: import_anim: %v", line, col, err)
		}
		if lv, ok := resolveArg(args, 3, "loop"); ok && lv.Kind == valBool {
			clip.Loop = lv.Bool
		}
		ev.res.Anims = append(ev.res.Anims, clip)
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
