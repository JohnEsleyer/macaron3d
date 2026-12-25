package lang

import (
	"fmt"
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

	Rigs  []mesh.Skeleton
	Anims []mesh.AnimationClip

	// Dependencies lists absolute paths of all transitively imported .mac files.
	Dependencies []string
	Warnings     []string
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
	valComponent
	valPrefab
	valModule
)

// PrefabData holds an isolated object hierarchy in its own (0,0,0) coordinate frame.
type PrefabData struct {
	Name      string
	Objects   []mesh.Object
	Rigs      []mesh.Skeleton
	Anims     []mesh.AnimationClip
	SlotNames map[int]string // maps local object ID -> declared slot name
}

// ModuleData holds an imported .mac file's exported symbols and scene prefab.
type ModuleData struct {
	Name      string
	Path      string
	Exports   map[string]Value
	Materials map[string]mesh.Material
	Prefab    PrefabData
}

type Value struct {
	Kind    valKind
	Num     float64
	Str     string
	Bool    bool
	List    []Value
	Mesh    mesh.Data
	Mat     mesh.Material
	Fn      *FnStmt
	Comp    *ComponentStmt
	Env     *env
	RigName string
	Prefab  *PrefabData
	Module  *ModuleData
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
	case valComponent:
		if v.Comp != nil {
			return "<component " + v.Comp.Name + ">"
		}
		return "<component>"
	case valPrefab:
		if v.Prefab != nil {
			return fmt.Sprintf("<prefab %q (%d objs)>", v.Prefab.Name, len(v.Prefab.Objects))
		}
		return "<prefab>"
	case valModule:
		if v.Module != nil {
			return "<module " + v.Module.Name + ">"
		}
		return "<module>"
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

func cloneObject(o mesh.Object) mesh.Object {
	cp := o
	cp.Mesh = cloneMeshData(o.Mesh)
	cp.DerivedMesh = mesh.Data{}
	cp.SkinnedMesh = mesh.Data{}
	return cp
}
