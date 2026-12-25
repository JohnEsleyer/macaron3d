package lang

import (
	"fmt"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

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
