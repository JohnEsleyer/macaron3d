package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var builtinConstNames = map[string]bool{
	"PI": true, "TAU": true, "X": true, "Y": true, "Z": true,
}

func (ev *Evaluator) allocID() int {
	*ev.nextID++
	return *ev.nextID
}

func (ev *Evaluator) findObjIdx(id int) int {
	for i := range ev.res.Objects {
		if ev.res.Objects[i].ID == id {
			return i
		}
	}
	return -1
}

func (ev *Evaluator) newSubEvaluator(baseDir, sourceFile string) *Evaluator {
	g := newBuiltinEnv()
	return &Evaluator{
		baseDir:     baseDir,
		sourceFile:  sourceFile,
		res:         &SceneResult{SceneName: "Untitled", ShowGrid: true, Materials: make(map[string]mesh.Material)},
		nextID:      ev.nextID,
		global:      g,
		curObjIdx:   -1,
		callDepth:   ev.callDepth,
		rigByName:   make(map[string]int),
		curRigIdx:   -1,
		curBoneIdx:  -1,
		curAnimIdx:  -1,
		curKeyIdx:   -1,
		deps:        ev.deps,
		importStack: ev.importStack,
		moduleCache: ev.moduleCache,
		slotNames:   make(map[int]string),
	}
}

func (ev *Evaluator) resolveImportPath(rawPath string) (string, error) {
	candidate := rawPath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(ev.baseDir, rawPath)
	}
	if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
		return filepath.Abs(candidate)
	}
	if filepath.Ext(candidate) == "" {
		withExt := candidate + ".mac"
		if st, err := os.Stat(withExt); err == nil && !st.IsDir() {
			return filepath.Abs(withExt)
		}
	}
	return "", fmt.Errorf("cannot find imported file %q", rawPath)
}

func (ev *Evaluator) loadModule(rawPath string, line, col int) (*ModuleData, bool, error) {
	absPath, err := ev.resolveImportPath(rawPath)
	if err != nil {
		return nil, false, fmt.Errorf("%d:%d: %v", line, col, err)
	}
	ev.deps[absPath] = true

	if mod, ok := ev.moduleCache[absPath]; ok {
		return mod, true, nil
	}
	if ev.importStack[absPath] {
		return nil, false, fmt.Errorf("%d:%d: circular import detected: %s", line, col, absPath)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, false, fmt.Errorf("%d:%d: read import %q: %v", line, col, rawPath, err)
	}
	tokens, err := NewLexer(string(data)).Tokenize()
	if err != nil {
		return nil, false, fmt.Errorf("%s:%v", absPath, err)
	}
	prog, err := NewParser(tokens).Parse()
	if err != nil {
		return nil, false, fmt.Errorf("%s:%v", absPath, err)
	}

	ev.importStack[absPath] = true
	defer delete(ev.importStack, absPath)

	sub := ev.newSubEvaluator(filepath.Dir(absPath), absPath)
	for _, st := range prog.Stmts {
		if _, err := sub.execStmt(st, sub.global); err != nil {
			return nil, false, fmt.Errorf("%s:%v", absPath, err)
		}
	}

	exports := make(map[string]Value)
	for k, v := range sub.global.vars {
		if builtinConstNames[k] {
			continue
		}
		exports[k] = v
	}
	modName := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	mod := &ModuleData{
		Name:      modName,
		Path:      absPath,
		Exports:   exports,
		Materials: sub.res.Materials,
		Prefab: PrefabData{
			Name:      modName,
			Objects:   sub.res.Objects,
			Rigs:      sub.res.Rigs,
			Anims:     sub.res.Anims,
			SlotNames: sub.slotNames,
		},
	}
	ev.moduleCache[absPath] = mod
	return mod, false, nil
}

func (ev *Evaluator) execImport(s ImportStmt, scope *env) error {
	mod, cached, err := ev.loadModule(s.Path, s.Line, s.Col)
	if err != nil {
		return err
	}

	// Aliased import: expose namespace + composable prefab without modifying caller scene.
	if s.Alias != "" {
		scope.vars[s.Alias] = Value{Kind: valModule, Module: mod}
		return nil
	}

	// Unaliased import: bring exports into scope; merge scene items once.
	for k, v := range mod.Exports {
		scope.vars[k] = v
		if v.Kind == valRig && ev.global != nil {
			ev.global.vars[k] = v
		}
	}
	for name, mat := range mod.Materials {
		ev.res.Materials[name] = mat
	}
	if !cached {
		ev.instantiatePrefab(&mod.Prefab, ev.parentID)
	} else {
		// Ensure rigs from cached imports stay visible inside this module's
		// evaluator so IK targets bake cleanly regardless of import order.
		for _, r := range mod.Prefab.Rigs {
			if _, exists := ev.rigByName[r.Name]; !exists {
				cp := r
				cp.Bones = append([]mesh.Bone(nil), r.Bones...)
				ev.res.Rigs = append(ev.res.Rigs, cp)
				ev.rigByName[cp.Name] = len(ev.res.Rigs) - 1
			}
		}
	}
	return nil
}

func (ev *Evaluator) bindParams(kind, name string, params []string, defaults []Expr, args []boundArg, defEnv *env, line, col int) (*env, error) {
	parent := defEnv
	if parent == nil {
		parent = ev.global
	}
	scope := newEnv(parent)

	bound := make(map[string]bool, len(params))
	posIdx := 0
	for _, a := range args {
		if a.Name != "" {
			continue
		}
		if posIdx >= len(params) {
			return nil, fmt.Errorf("%d:%d: too many arguments for %s %q", line, col, kind, name)
		}
		scope.vars[params[posIdx]] = a.Val
		bound[params[posIdx]] = true
		posIdx++
	}
	for _, a := range args {
		if a.Name == "" {
			continue
		}
		known := false
		for _, pName := range params {
			if pName == a.Name {
				scope.vars[pName] = a.Val
				bound[pName] = true
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("%d:%d: unknown argument %q for %s %q", line, col, a.Name, kind, name)
		}
	}
	for i, pName := range params {
		if bound[pName] {
			continue
		}
		if i < len(defaults) && defaults[i] != nil {
			dv, err := ev.evalExpr(defaults[i], scope)
			if err != nil {
				return nil, err
			}
			scope.vars[pName] = dv
			continue
		}
		return nil, fmt.Errorf("%d:%d: missing argument %q for %s %q", line, col, pName, kind, name)
	}
	return scope, nil
}

// callComponent evaluates a parameterized component into an isolated PrefabData
// centered at (0,0,0) in its own local coordinate system.
func (ev *Evaluator) callComponent(compVal Value, args []boundArg, line, col int) (Value, error) {
	comp := compVal.Comp
	if comp == nil {
		return Value{}, fmt.Errorf("%d:%d: invalid component value", line, col)
	}
	if ev.callDepth > 64 {
		return Value{}, fmt.Errorf("%d:%d: max recursion depth exceeded in component %q", line, col, comp.Name)
	}
	ev.callDepth++
	defer func() { ev.callDepth-- }()

	compScope, err := ev.bindParams("component", comp.Name, comp.Params, comp.ParamDefaults, args, compVal.Env, line, col)
	if err != nil {
		return Value{}, err
	}

	sub := ev.newSubEvaluator(ev.baseDir, ev.sourceFile)
	// Preserve caller's scene materials map for name-based material lookups inside the component.
	for k, v := range ev.res.Materials {
		sub.res.Materials[k] = v
	}
	// Preserve caller's rigs so components can skin/attach to a shared rig
	// declared by the scene (for example a character assembled from parts).
	for _, r := range ev.res.Rigs {
		cp := r
		cp.Bones = append([]mesh.Bone(nil), r.Bones...)
		sub.res.Rigs = append(sub.res.Rigs, cp)
		sub.rigByName[cp.Name] = len(sub.res.Rigs) - 1
	}
	if _, err := sub.execBlock(comp.Body, compScope); err != nil {
		return Value{}, err
	}

	return Value{
		Kind: valPrefab,
		Prefab: &PrefabData{
			Name:      comp.Name,
			Objects:   sub.res.Objects,
			Rigs:      sub.res.Rigs,
			Anims:     sub.res.Anims,
			SlotNames: sub.slotNames,
		},
	}, nil
}

// instantiatePrefab clones a prefab's objects, rigs, anims, and slot markers
// as children of parentID, remapping all IDs to avoid collisions.
func (ev *Evaluator) instantiatePrefab(pf *PrefabData, parentID int) {
	if pf == nil {
		return
	}
	// Merge rigs and animations (deduplicated by rig name).
	for _, r := range pf.Rigs {
		if _, exists := ev.rigByName[r.Name]; !exists {
			ev.res.Rigs = append(ev.res.Rigs, r)
			ev.rigByName[r.Name] = len(ev.res.Rigs) - 1
			if ev.global != nil {
				ev.global.vars[r.Name] = Value{Kind: valRig, RigName: r.Name}
			}
		}
	}
	for _, a := range pf.Anims {
		ev.res.Anims = append(ev.res.Anims, a)
	}

	idMap := make(map[int]int, len(pf.Objects))
	for _, orig := range pf.Objects {
		idMap[orig.ID] = ev.allocID()
	}
	for _, orig := range pf.Objects {
		cp := cloneObject(orig)
		cp.ID = idMap[orig.ID]
		if orig.ParentID <= 0 {
			cp.ParentID = parentID
		} else if mapped, ok := idMap[orig.ParentID]; ok {
			cp.ParentID = mapped
		} else {
			cp.ParentID = parentID
		}
		ev.res.Objects = append(ev.res.Objects, cp)
		if slotName, ok := pf.SlotNames[orig.ID]; ok {
			ev.slotNames[cp.ID] = slotName
		}
	}
}

func (ev *Evaluator) execSlot(s SlotStmt, scope *env) (*returnSignal, error) {
	nv, err := ev.evalExpr(s.Name, scope)
	if err != nil {
		return nil, err
	}
	name := nv.Stringify()
	slotObj := mesh.Object{
		ID:         ev.allocID(),
		Name:       name,
		ParentID:   ev.parentID,
		Scale:      rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible:    true,
		Selectable: true,
		Material: mesh.Material{
			Color:     [4]float32{0.82, 0.82, 0.84, 1.0},
			Roughness: 0.4,
			Metallic:  0.1,
			Opacity:   1.0,
		},
		IsDirty: true,
	}
	ev.res.Objects = append(ev.res.Objects, slotObj)
	ev.slotNames[slotObj.ID] = name

	prevObjIdx := ev.curObjIdx
	prevParent := ev.parentID
	prevPending := ev.pendingSkin
	ev.curObjIdx = len(ev.res.Objects) - 1
	ev.parentID = slotObj.ID
	ev.pendingSkin = nil

	sig, err := ev.execBlock(s.Body, newEnv(scope))

	ev.curObjIdx = prevObjIdx
	ev.parentID = prevParent
	ev.pendingSkin = prevPending
	return sig, err
}

func (ev *Evaluator) collectDescendants(rootID int) map[int]bool {
	out := make(map[int]bool)
	queue := []int{rootID}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for i := range ev.res.Objects {
			o := &ev.res.Objects[i]
			if o.ParentID == pid && !out[o.ID] {
				out[o.ID] = true
				queue = append(queue, o.ID)
			}
		}
	}
	return out
}

func (ev *Evaluator) findReplaceTarget(rootID int, target string) int {
	if strings.Contains(target, ".") {
		parts := strings.Split(target, ".")
		curParent := rootID
		for _, part := range parts {
			nextID := ev.findDirectChildOrSlot(curParent, part)
			if nextID <= 0 {
				return -1
			}
			curParent = nextID
		}
		return curParent
	}

	// 1. Direct child slot, 2. Direct child object
	if id := ev.findDirectChildOrSlot(rootID, target); id > 0 {
		return id
	}

	// 3. Descendant slot, 4. Descendant object (breadth-first)
	queue := []int{rootID}
	firstObjMatch := -1
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for i := range ev.res.Objects {
			o := &ev.res.Objects[i]
			if o.ParentID != pid {
				continue
			}
			if ev.slotNames[o.ID] == target {
				return o.ID
			}
			if firstObjMatch < 0 && o.Name == target {
				firstObjMatch = o.ID
			}
			queue = append(queue, o.ID)
		}
	}
	return firstObjMatch
}

func (ev *Evaluator) findDirectChildOrSlot(parentID int, name string) int {
	for i := range ev.res.Objects {
		o := &ev.res.Objects[i]
		if o.ParentID == parentID && ev.slotNames[o.ID] == name {
			return o.ID
		}
	}
	for i := range ev.res.Objects {
		o := &ev.res.Objects[i]
		if o.ParentID == parentID && o.Name == name {
			return o.ID
		}
	}
	return -1
}

func (ev *Evaluator) removeDescendants(anchorID int) {
	toRemove := ev.collectDescendants(anchorID)
	if len(toRemove) == 0 {
		return
	}
	kept := ev.res.Objects[:0]
	for _, o := range ev.res.Objects {
		if toRemove[o.ID] {
			delete(ev.slotNames, o.ID)
			continue
		}
		kept = append(kept, o)
	}
	ev.res.Objects = kept
}

func (ev *Evaluator) execReplace(s ReplaceStmt, scope *env) (*returnSignal, error) {
	tv, err := ev.evalExpr(s.Target, scope)
	if err != nil {
		return nil, err
	}
	targetName := tv.Stringify()

	anchorID := ev.findReplaceTarget(ev.parentID, targetName)
	if anchorID <= 0 {
		return nil, fmt.Errorf("%d:%d: replace: target slot or child %q not found", s.Line, s.Col, targetName)
	}

	// Preserve anchor node's local coordinate frame; remove its old mesh & children.
	ev.removeDescendants(anchorID)
	if aIdx := ev.findObjIdx(anchorID); aIdx >= 0 {
		ev.res.Objects[aIdx].Mesh = mesh.Data{}
		ev.res.Objects[aIdx].DerivedMesh = mesh.Data{}
		ev.res.Objects[aIdx].SkinnedMesh = mesh.Data{}
		ev.res.Objects[aIdx].HasSkinnedPose = false
		ev.res.Objects[aIdx].RigName = ""
		ev.res.Objects[aIdx].AttachedBone = ""
		ev.res.Objects[aIdx].IsDirty = true
	}

	// Keep curObjIdx valid for the enclosing object after compaction.
	if ev.parentID > 0 {
		ev.curObjIdx = ev.findObjIdx(ev.parentID)
	}

	if s.Val == nil && len(s.Body) == 0 {
		return nil, nil
	}

	// Create a replacement child rooted at the anchor's local (0,0,0).
	repName := targetName
	if idx := strings.LastIndex(repName, "."); idx >= 0 {
		repName = repName[idx+1:]
	}
	var data mesh.Data
	var prefab *PrefabData
	if s.Val != nil {
		mv, err := ev.evalExpr(s.Val, scope)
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
			return nil, fmt.Errorf("%d:%d: replace %q value must be a mesh, component instance, or module", s.Line, s.Col, targetName)
		}
	}

	repObj := mesh.Object{
		ID:         ev.allocID(),
		Name:       repName,
		ParentID:   anchorID,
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
	ev.res.Objects = append(ev.res.Objects, repObj)
	if prefab != nil {
		ev.instantiatePrefab(prefab, repObj.ID)
	}

	prevObjIdx := ev.curObjIdx
	prevParent := ev.parentID
	prevPending := ev.pendingSkin
	ev.curObjIdx = ev.findObjIdx(repObj.ID)
	ev.parentID = repObj.ID
	ev.pendingSkin = nil

	sig, err := ev.execBlock(s.Body, newEnv(scope))
	if err == nil {
		if rIdx := ev.findObjIdx(repObj.ID); rIdx >= 0 {
			err = ev.finalizeObject(&ev.res.Objects[rIdx], s.Line, s.Col)
		}
	}

	ev.curObjIdx = prevObjIdx
	ev.parentID = prevParent
	ev.pendingSkin = prevPending
	if ev.parentID > 0 {
		ev.curObjIdx = ev.findObjIdx(ev.parentID)
	}
	return sig, err
}
