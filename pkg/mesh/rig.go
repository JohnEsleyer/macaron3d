package mesh

import (
	"fmt"
	"math"
	"sort"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Bone represents a single joint in a skeletal armature.
type Bone struct {
	Name   string
	Parent int // -1 for root bones

	// Bind-pose endpoints in rig/model space.
	Head rl.Vector3
	Tail rl.Vector3
	Roll float32 // degrees around the bone's Y axis

	// Auto-skinning parameters.
	Radius float32 // 0 = automatic from bone length
	Weight float32 // influence multiplier (<= 0 treated as 1.0)
	Deform bool    // whether auto-skinning considers this bone

	// Precomputed bind-pose transforms (populated by ComputeBindPose).
	Length         float32
	RestWorld      rl.Matrix
	RestLocal      rl.Matrix
	InverseBind    rl.Matrix
	RestLocalPos   rl.Vector3
	RestLocalRot   rl.Quaternion
	RestLocalScale rl.Vector3
}

// Skeleton holds an ordered hierarchy of bones.
type Skeleton struct {
	Name  string
	Bones []Bone
}

func (s *Skeleton) FindBone(name string) int {
	for i := range s.Bones {
		if s.Bones[i].Name == name {
			return i
		}
	}
	return -1
}

func (s *Skeleton) AddBone(b Bone) int {
	if b.Weight == 0 {
		b.Weight = 1.0
	}
	s.Bones = append(s.Bones, b)
	return len(s.Bones) - 1
}

// Validate checks the skeleton for common game-engine export problems
// (duplicate names, cyclic/invalid parents, zero-length bones).
func (s *Skeleton) Validate() []string {
	var issues []string
	seen := make(map[string]int, len(s.Bones))
	for i, b := range s.Bones {
		if b.Name == "" {
			issues = append(issues, fmt.Sprintf("rig %q: bone %d has empty name", s.Name, i))
		} else if prev, dup := seen[b.Name]; dup {
			issues = append(issues, fmt.Sprintf("rig %q: duplicate bone name %q (indices %d and %d)", s.Name, b.Name, prev, i))
		} else {
			seen[b.Name] = i
		}
		if b.Parent >= len(s.Bones) || b.Parent < -1 {
			issues = append(issues, fmt.Sprintf("rig %q: bone %q has out-of-range parent index %d", s.Name, b.Name, b.Parent))
		}
		if rl.Vector3Distance(b.Head, b.Tail) < 1e-5 {
			issues = append(issues, fmt.Sprintf("rig %q: bone %q has zero length", s.Name, b.Name))
		}
		// Cycle check.
		cur := b.Parent
		steps := 0
		for cur >= 0 && cur < len(s.Bones) {
			if cur == i {
				issues = append(issues, fmt.Sprintf("rig %q: bone %q has cyclic parent chain", s.Name, b.Name))
				break
			}
			cur = s.Bones[cur].Parent
			steps++
			if steps > len(s.Bones) {
				issues = append(issues, fmt.Sprintf("rig %q: bone %q has cyclic ancestor", s.Name, b.Name))
				break
			}
		}
	}
	return issues
}

// ValidateRigBindings checks that objects reference known rigs and that every
// vertex of a rigged mesh has usable skin weights and bone indices.
func ValidateRigBindings(objects []Object, rigs []Skeleton) []string {
	var issues []string
	byName := make(map[string]*Skeleton, len(rigs))
	for i := range rigs {
		byName[rigs[i].Name] = &rigs[i]
	}
	for oi := range objects {
		o := &objects[oi]
		if o.RigName == "" {
			continue
		}
		skel, ok := byName[o.RigName]
		if !ok {
			issues = append(issues, fmt.Sprintf("object %q references unknown rig %q", o.Name, o.RigName))
			continue
		}
		if !o.Mesh.HasSkinWeights() {
			issues = append(issues, fmt.Sprintf("object %q is rigged to %q but has no skin weights", o.Name, o.RigName))
			continue
		}
		for vi := range o.Mesh.Vertices {
			v := &o.Mesh.Vertices[vi]
			if !v.HasWeights {
				issues = append(issues, fmt.Sprintf("object %q vertex %d is unweighted", o.Name, vi))
				continue
			}
			for k := 0; k < 4; k++ {
				if v.BoneWeights[k] <= 0 {
					continue
				}
				bi := int(v.BoneIndices[k])
				if bi < 0 || bi >= len(skel.Bones) {
					issues = append(issues, fmt.Sprintf("object %q vertex %d has out-of-range bone index %d", o.Name, vi, bi))
					break
				}
			}
		}
	}
	return issues
}

// QuatFromEulerXYZDeg builds a quaternion matching rl.MatrixRotateXYZ (X -> Y -> Z).
func QuatFromEulerXYZDeg(rx, ry, rz float32) rl.Quaternion {
	qx := rl.QuaternionFromAxisAngle(rl.Vector3{X: 1}, rx*rl.Deg2rad)
	qy := rl.QuaternionFromAxisAngle(rl.Vector3{Y: 1}, ry*rl.Deg2rad)
	qz := rl.QuaternionFromAxisAngle(rl.Vector3{Z: 1}, rz*rl.Deg2rad)
	return rl.QuaternionNormalize(rl.QuaternionMultiply(qz, rl.QuaternionMultiply(qy, qx)))
}

// MatFromTRS builds a raylib matrix applying Scale -> Rotate -> Translate.
func MatFromTRS(pos rl.Vector3, rot rl.Quaternion, scale rl.Vector3) rl.Matrix {
	ms := rl.MatrixScale(scale.X, scale.Y, scale.Z)
	mr := rl.QuaternionToMatrix(rl.QuaternionNormalize(rot))
	mt := rl.MatrixTranslate(pos.X, pos.Y, pos.Z)
	return rl.MatrixMultiply(rl.MatrixMultiply(ms, mr), mt)
}

func boneBasisMatrix(head, tail rl.Vector3, rollDeg float32) (rl.Matrix, float32) {
	diff := rl.Vector3Subtract(tail, head)
	length := rl.Vector3Length(diff)
	var yAxis rl.Vector3
	if length < 1e-5 {
		yAxis = rl.Vector3{Y: 1}
		length = 0.2
	} else {
		yAxis = rl.Vector3Scale(diff, 1.0/length)
	}

	ref := rl.Vector3{Z: 1}
	if math.Abs(float64(rl.Vector3DotProduct(yAxis, ref))) > 0.999 {
		ref = rl.Vector3{X: 1}
	}
	xAxis := rl.Vector3Normalize(rl.Vector3CrossProduct(yAxis, ref))
	zAxis := rl.Vector3Normalize(rl.Vector3CrossProduct(xAxis, yAxis))

	if rollDeg != 0 {
		qr := rl.QuaternionFromAxisAngle(yAxis, rollDeg*rl.Deg2rad)
		xAxis = rl.Vector3RotateByQuaternion(xAxis, qr)
		zAxis = rl.Vector3RotateByQuaternion(zAxis, qr)
	}

	mat := rl.MatrixIdentity()
	mat.M0, mat.M1, mat.M2, mat.M3 = xAxis.X, xAxis.Y, xAxis.Z, 0
	mat.M4, mat.M5, mat.M6, mat.M7 = yAxis.X, yAxis.Y, yAxis.Z, 0
	mat.M8, mat.M9, mat.M10, mat.M11 = zAxis.X, zAxis.Y, zAxis.Z, 0
	mat.M12, mat.M13, mat.M14, mat.M15 = head.X, head.Y, head.Z, 1
	return mat, length
}

// ComputeBindPose calculates RestWorld, InverseBind, RestLocal, and local TRS for all bones.
func (s *Skeleton) ComputeBindPose() {
	for i := range s.Bones {
		b := &s.Bones[i]
		if b.Weight <= 0 {
			b.Weight = 1.0
		}
		rw, length := boneBasisMatrix(b.Head, b.Tail, b.Roll)
		b.Length = length
		b.RestWorld = rw
		b.InverseBind = rl.MatrixInvert(rw)
		b.RestLocalScale = rl.Vector3{X: 1, Y: 1, Z: 1}
	}

	computed := make([]bool, len(s.Bones))
	var resolveLocal func(i int)
	resolveLocal = func(i int) {
		if computed[i] {
			return
		}
		b := &s.Bones[i]
		if b.Parent >= 0 && b.Parent < len(s.Bones) && b.Parent != i {
			resolveLocal(b.Parent)
			parentInv := rl.MatrixInvert(s.Bones[b.Parent].RestWorld)
			b.RestLocal = rl.MatrixMultiply(b.RestWorld, parentInv)
		} else {
			b.RestLocal = b.RestWorld
		}
		b.RestLocalPos = rl.Vector3{X: b.RestLocal.M12, Y: b.RestLocal.M13, Z: b.RestLocal.M14}
		b.RestLocalRot = rl.QuaternionNormalize(rl.QuaternionFromMatrix(b.RestLocal))
		computed[i] = true
	}
	for i := range s.Bones {
		resolveLocal(i)
	}
}

// MirrorBones duplicates all bones whose names contain fromSuffix (e.g. "_L")
// across the given axis (0=X, 1=Y, 2=Z), replacing the suffix with toSuffix ("_R").
func (s *Skeleton) MirrorBones(fromSuffix, toSuffix string, axis int) int {
	if fromSuffix == "" || toSuffix == "" || fromSuffix == toSuffix {
		return 0
	}
	mirrorVec := func(v rl.Vector3) rl.Vector3 {
		switch axis {
		case 0:
			v.X = -v.X
		case 1:
			v.Y = -v.Y
		case 2:
			v.Z = -v.Z
		}
		return v
	}

	origLen := len(s.Bones)
	created := make(map[int]int)
	for i := 0; i < origLen; i++ {
		src := s.Bones[i]
		if !strings.Contains(src.Name, fromSuffix) {
			continue
		}
		newName := strings.Replace(src.Name, fromSuffix, toSuffix, 1)
		if s.FindBone(newName) >= 0 {
			continue
		}
		nb := src
		nb.Name = newName
		nb.Head = mirrorVec(src.Head)
		nb.Tail = mirrorVec(src.Tail)
		nb.Roll = -src.Roll
		newIdx := s.AddBone(nb)
		created[i] = newIdx
	}

	for srcIdx, newIdx := range created {
		origParent := s.Bones[srcIdx].Parent
		if origParent >= 0 {
			if mirroredParent, ok := created[origParent]; ok {
				s.Bones[newIdx].Parent = mirroredParent
			} else {
				s.Bones[newIdx].Parent = origParent
			}
		}
	}
	s.ComputeBindPose()
	return len(created)
}

// ---- Skinning ----

func closestPointOnSegment(p, a, b rl.Vector3) rl.Vector3 {
	ab := rl.Vector3Subtract(b, a)
	lenSq := rl.Vector3DotProduct(ab, ab)
	if lenSq < 1e-8 {
		return a
	}
	t := rl.Vector3DotProduct(rl.Vector3Subtract(p, a), ab) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return rl.Vector3Add(a, rl.Vector3Scale(ab, t))
}

func (m *Data) HasSkinWeights() bool {
	for _, v := range m.Vertices {
		if v.HasWeights {
			return true
		}
	}
	return false
}

// NormalizeSkinWeights ensures every weighted vertex has weights summing to 1.0.
func (m *Data) NormalizeSkinWeights() {
	for i := range m.Vertices {
		v := &m.Vertices[i]
		if !v.HasWeights {
			continue
		}
		sum := v.BoneWeights[0] + v.BoneWeights[1] + v.BoneWeights[2] + v.BoneWeights[3]
		if sum <= 1e-6 {
			v.BoneWeights[0] = 1
			v.BoneWeights[1], v.BoneWeights[2], v.BoneWeights[3] = 0, 0, 0
			continue
		}
		inv := 1.0 / sum
		for k := 0; k < 4; k++ {
			v.BoneWeights[k] *= inv
		}
	}
}

// PruneSkinWeights drops tiny weights below minWeight (keeping at least the
// dominant influence per weighted vertex) and renormalizes to sum to 1.0.
func (m *Data) PruneSkinWeights(minWeight float32) {
	if minWeight <= 0 {
		m.NormalizeSkinWeights()
		return
	}
	for i := range m.Vertices {
		v := &m.Vertices[i]
		if !v.HasWeights {
			continue
		}
		bestK := 0
		for k := 1; k < 4; k++ {
			if v.BoneWeights[k] > v.BoneWeights[bestK] {
				bestK = k
			}
		}
		for k := 0; k < 4; k++ {
			if k != bestK && v.BoneWeights[k] < minWeight {
				v.BoneWeights[k] = 0
				v.BoneIndices[k] = 0
			}
		}
	}
	m.NormalizeSkinWeights()
}

// SmoothSkinWeights runs Laplacian smoothing of vertex weights across connected
// mesh edges, preserving at most 4 strongest influences per vertex.
func (m *Data) SmoothSkinWeights(iterations int, factor float32) {
	if iterations <= 0 || len(m.Vertices) == 0 {
		return
	}
	if factor <= 0 {
		factor = 0.5
	}
	if factor > 1 {
		factor = 1
	}

	adj := make([][]int, len(m.Vertices))
	if len(m.Edges) > 0 {
		for _, e := range m.Edges {
			if e.V1 >= 0 && e.V1 < len(m.Vertices) && e.V2 >= 0 && e.V2 < len(m.Vertices) && e.V1 != e.V2 {
				adj[e.V1] = append(adj[e.V1], e.V2)
				adj[e.V2] = append(adj[e.V2], e.V1)
			}
		}
	} else {
		for _, f := range m.Faces {
			n := len(f.Indices)
			for i := 0; i < n; i++ {
				a, b := f.Indices[i], f.Indices[(i+1)%n]
				if a >= 0 && a < len(m.Vertices) && b >= 0 && b < len(m.Vertices) && a != b {
					adj[a] = append(adj[a], b)
					adj[b] = append(adj[b], a)
				}
			}
		}
	}

	type bw struct {
		bone uint16
		w    float32
	}

	nextIdx := make([][4]uint16, len(m.Vertices))
	nextWts := make([][4]float32, len(m.Vertices))
	nextHas := make([]bool, len(m.Vertices))

	for iter := 0; iter < iterations; iter++ {
		for vi, v := range m.Vertices {
			if !v.HasWeights || len(adj[vi]) == 0 {
				nextIdx[vi] = v.BoneIndices
				nextWts[vi] = v.BoneWeights
				nextHas[vi] = v.HasWeights
				continue
			}

			accum := make(map[uint16]float32, 8)
			for k := 0; k < 4; k++ {
				if v.BoneWeights[k] > 0 {
					accum[v.BoneIndices[k]] += v.BoneWeights[k] * (1.0 - factor)
				}
			}

			nbCount := 0
			for _, ni := range adj[vi] {
				if m.Vertices[ni].HasWeights {
					nbCount++
				}
			}
			if nbCount == 0 {
				nextIdx[vi] = v.BoneIndices
				nextWts[vi] = v.BoneWeights
				nextHas[vi] = v.HasWeights
				continue
			}

			nbScale := factor / float32(nbCount)
			for _, ni := range adj[vi] {
				nv := m.Vertices[ni]
				if !nv.HasWeights {
					continue
				}
				for k := 0; k < 4; k++ {
					if nv.BoneWeights[k] > 0 {
						accum[nv.BoneIndices[k]] += nv.BoneWeights[k] * nbScale
					}
				}
			}

			cands := make([]bw, 0, len(accum))
			for b, w := range accum {
				if w > 1e-5 {
					cands = append(cands, bw{bone: b, w: w})
				}
			}
			sort.Slice(cands, func(i, j int) bool { return cands[i].w > cands[j].w })

			var idx [4]uint16
			var wts [4]float32
			n := len(cands)
			if n > 4 {
				n = 4
			}
			for k := 0; k < n; k++ {
				idx[k] = cands[k].bone
				wts[k] = cands[k].w
			}
			nextIdx[vi] = idx
			nextWts[vi] = wts
			nextHas[vi] = n > 0
		}

		for vi := range m.Vertices {
			m.Vertices[vi].BoneIndices = nextIdx[vi]
			m.Vertices[vi].BoneWeights = nextWts[vi]
			m.Vertices[vi].HasWeights = nextHas[vi]
		}
		m.NormalizeSkinWeights()
	}
}

// AttachToBone assigns 100% weight to a single named bone for all vertices.
func (m *Data) AttachToBone(skel *Skeleton, boneName string) bool {
	if skel == nil {
		return false
	}
	bi := skel.FindBone(boneName)
	if bi < 0 {
		return false
	}
	for i := range m.Vertices {
		m.Vertices[i].BoneIndices = [4]uint16{uint16(bi), 0, 0, 0}
		m.Vertices[i].BoneWeights = [4]float32{1, 0, 0, 0}
		m.Vertices[i].HasWeights = true
	}
	return true
}

// AutoSkin computes bone weights per vertex using segment distance.
// mode: "rigid" (1 influence, hard assignment) or "smooth" (up to maxInfluences).
func (m *Data) AutoSkin(skel *Skeleton, mode string, falloff float32, maxInfluences int) bool {
	if skel == nil || len(skel.Bones) == 0 {
		return false
	}
	if falloff <= 0 {
		falloff = 2.5
	}
	if maxInfluences < 1 {
		maxInfluences = 1
	}
	if maxInfluences > 4 {
		maxInfluences = 4
	}
	if strings.EqualFold(mode, "rigid") {
		maxInfluences = 1
	}

	var deformBones []int
	for bi, b := range skel.Bones {
		if b.Deform {
			deformBones = append(deformBones, bi)
		}
	}
	if len(deformBones) == 0 {
		for bi := range skel.Bones {
			deformBones = append(deformBones, bi)
		}
	}

	type cand struct {
		bone int
		w    float32
	}

	for vi := range m.Vertices {
		p := m.Vertices[vi].Position
		cands := make([]cand, 0, len(deformBones))

		for _, bi := range deformBones {
			b := skel.Bones[bi]
			cp := closestPointOnSegment(p, b.Head, b.Tail)
			d := rl.Vector3Distance(p, cp)

			// Envelope shaping when bone radius is explicitly provided.
			if b.Radius > 1e-4 {
				if d <= b.Radius {
					d *= 0.5
				} else if maxInfluences > 1 {
					d = b.Radius*0.5 + (d-b.Radius)*2.5
				}
			}
			mult := b.Weight
			if mult <= 0 {
				mult = 1.0
			}
			w := mult / float32(math.Pow(float64(d+0.015), float64(falloff)))
			cands = append(cands, cand{bone: bi, w: w})
		}

		sort.Slice(cands, func(i, j int) bool { return cands[i].w > cands[j].w })

		var idx [4]uint16
		var wts [4]float32
		n := maxInfluences
		if n > len(cands) {
			n = len(cands)
		}
		for k := 0; k < n; k++ {
			idx[k] = uint16(cands[k].bone)
			wts[k] = cands[k].w
		}
		m.Vertices[vi].BoneIndices = idx
		m.Vertices[vi].BoneWeights = wts
		m.Vertices[vi].HasWeights = true
	}

	m.NormalizeSkinWeights()
	if maxInfluences > 1 {
		m.PruneSkinWeights(0.01)
	}
	return true
}

// PaintBoneWeight blends vertex weights toward boneName inside a sphere of radius around center.
func (m *Data) PaintBoneWeight(skel *Skeleton, boneName string, center rl.Vector3, radius, strength float32) bool {
	if skel == nil {
		return false
	}
	bi := skel.FindBone(boneName)
	if bi < 0 || radius <= 0 {
		return false
	}
	if strength <= 0 {
		strength = 1.0
	}
	for i := range m.Vertices {
		v := &m.Vertices[i]
		d := rl.Vector3Distance(v.Position, center)
		if d >= radius {
			continue
		}
		fall := (1.0 - d/radius) * strength
		if fall > 1.0 {
			fall = 1.0
		}
		if !v.HasWeights {
			v.BoneIndices[0] = uint16(bi)
			v.BoneWeights[0] = 1.0
			v.HasWeights = true
			continue
		}
		slot := -1
		minSlot := 0
		for k := 0; k < 4; k++ {
			if int(v.BoneIndices[k]) == bi && v.BoneWeights[k] > 0 {
				slot = k
				break
			}
			if v.BoneWeights[k] < v.BoneWeights[minSlot] {
				minSlot = k
			}
		}
		if slot < 0 {
			slot = minSlot
			v.BoneIndices[slot] = uint16(bi)
			v.BoneWeights[slot] = 0
		}
		for k := 0; k < 4; k++ {
			if k == slot {
				v.BoneWeights[k] = v.BoneWeights[k]*(1-fall) + fall
			} else {
				v.BoneWeights[k] *= (1 - fall)
			}
		}
	}
	m.NormalizeSkinWeights()
	return true
}

// ---- Animation & Posing ----

type BoneKeyframe struct {
	BoneName  string
	HasPos    bool
	PosOffset rl.Vector3 // delta in local bone space relative to RestLocalPos
	HasRot    bool
	RotOffset rl.Quaternion // delta in local bone space relative to RestLocalRot
	HasScale  bool
	Scale     rl.Vector3 // multiplier on RestLocalScale (default 1,1,1)
}

type IKTarget struct {
	BoneName string
	Target   rl.Vector3
	Pole     rl.Vector3
	HasPole  bool
	ChainLen int
	UseHead  bool
}

type AnimKeyframe struct {
	Time  float32
	Ease  string // "linear", "smooth", "step"
	Bones []BoneKeyframe
	IKs   []IKTarget
}

type AnimationClip struct {
	Name      string
	RigName   string
	FPS       float32
	Duration  float32
	Loop      bool
	Keyframes []AnimKeyframe
}

type BonePose struct {
	PosOffset rl.Vector3
	RotOffset rl.Quaternion
	Scale     rl.Vector3
	WorldMat  rl.Matrix
	HeadWorld rl.Vector3
	TailWorld rl.Vector3
}

type SkeletonPose struct {
	Bones []BonePose
}

func NewRestPose(skel *Skeleton) *SkeletonPose {
	p := &SkeletonPose{Bones: make([]BonePose, len(skel.Bones))}
	for i := range p.Bones {
		p.Bones[i] = BonePose{
			RotOffset: rl.QuaternionIdentity(),
			Scale:     rl.Vector3{X: 1, Y: 1, Z: 1},
		}
	}
	UpdatePoseWorld(skel, p)
	return p
}

// UpdatePoseWorld computes WorldMat, HeadWorld, and TailWorld for every bone in p.
func UpdatePoseWorld(skel *Skeleton, p *SkeletonPose) {
	computed := make([]bool, len(skel.Bones))
	var eval func(i int)
	eval = func(i int) {
		if computed[i] {
			return
		}
		b := &skel.Bones[i]
		bp := &p.Bones[i]

		localPos := rl.Vector3Add(b.RestLocalPos, bp.PosOffset)
		localRot := rl.QuaternionNormalize(rl.QuaternionMultiply(b.RestLocalRot, bp.RotOffset))
		localScale := rl.Vector3{
			X: b.RestLocalScale.X * bp.Scale.X,
			Y: b.RestLocalScale.Y * bp.Scale.Y,
			Z: b.RestLocalScale.Z * bp.Scale.Z,
		}
		localMat := MatFromTRS(localPos, localRot, localScale)

		if b.Parent >= 0 && b.Parent < len(skel.Bones) && b.Parent != i {
			eval(b.Parent)
			bp.WorldMat = rl.MatrixMultiply(localMat, p.Bones[b.Parent].WorldMat)
		} else {
			bp.WorldMat = localMat
		}
		bp.HeadWorld = rl.Vector3Transform(rl.Vector3{}, bp.WorldMat)
		bp.TailWorld = rl.Vector3Transform(rl.Vector3{Y: b.Length}, bp.WorldMat)
		computed[i] = true
	}
	for i := range skel.Bones {
		eval(i)
	}
}

func applyEase(t float32, ease string) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	switch strings.ToLower(ease) {
	case "step":
		return 0
	case "ease_in", "in":
		return t * t
	case "ease_out", "out":
		return 1 - (1-t)*(1-t)
	case "smooth", "ease", "ease_in_out":
		return t * t * (3 - 2*t)
	default:
		return t
	}
}

// EvaluatePose interpolates clip at timeSec per bone and per channel (pos/rot/scale)
// and updates world bone matrices. Keeping the channels independent means a
// keyframe that only animates position does not reset rotation (and vice versa).
func EvaluatePose(skel *Skeleton, clip *AnimationClip, timeSec float32) *SkeletonPose {
	pose := NewRestPose(skel)
	if clip == nil || len(clip.Keyframes) == 0 {
		return pose
	}
	dur := clip.Duration
	if dur <= 0 {
		dur = clip.Keyframes[len(clip.Keyframes)-1].Time
	}
	t := timeSec
	if dur > 0 {
		if clip.Loop {
			t = float32(math.Mod(float64(t), float64(dur)))
			if t < 0 {
				t += dur
			}
		} else {
			if t < 0 {
				t = 0
			} else if t > dur {
				t = dur
			}
		}
	}

	type v3Sample struct {
		time float32
		ease string
		val  rl.Vector3
	}
	type qSample struct {
		time float32
		ease string
		val  rl.Quaternion
	}

	posTracks := make(map[int][]v3Sample)
	rotTracks := make(map[int][]qSample)
	scaleTracks := make(map[int][]v3Sample)

	for _, kf := range clip.Keyframes {
		for _, bk := range kf.Bones {
			bi := skel.FindBone(bk.BoneName)
			if bi < 0 {
				continue
			}
			if bk.HasPos {
				posTracks[bi] = append(posTracks[bi], v3Sample{time: kf.Time, ease: kf.Ease, val: bk.PosOffset})
			}
			if bk.HasRot {
				rotTracks[bi] = append(rotTracks[bi], qSample{time: kf.Time, ease: kf.Ease, val: bk.RotOffset})
			}
			if bk.HasScale {
				scaleTracks[bi] = append(scaleTracks[bi], v3Sample{time: kf.Time, ease: kf.Ease, val: bk.Scale})
			}
		}
	}

	evalVec3 := func(samples []v3Sample) rl.Vector3 {
		idx := 0
		for idx+1 < len(samples) && samples[idx+1].time <= t {
			idx++
		}
		a := samples[idx]
		if t <= a.time {
			return a.val
		}
		if idx+1 >= len(samples) {
			// Loop wrap-around to the first sample.
			if clip.Loop && dur > a.time+1e-4 && len(samples) >= 1 {
				b := samples[0]
				span := (dur + b.time) - a.time
				if span > 1e-6 {
					alpha := applyEase((t-a.time)/span, a.ease)
					return rl.Vector3Lerp(a.val, b.val, alpha)
				}
			}
			return a.val
		}
		b := samples[idx+1]
		span := b.time - a.time
		alpha := float32(0)
		if span > 1e-6 {
			alpha = applyEase((t-a.time)/span, a.ease)
		}
		return rl.Vector3Lerp(a.val, b.val, alpha)
	}

	evalQuat := func(samples []qSample) rl.Quaternion {
		idx := 0
		for idx+1 < len(samples) && samples[idx+1].time <= t {
			idx++
		}
		a := samples[idx]
		if t <= a.time {
			return a.val
		}
		if idx+1 >= len(samples) {
			// Loop wrap-around to the first sample.
			if clip.Loop && dur > a.time+1e-4 && len(samples) >= 1 {
				b := samples[0]
				span := (dur + b.time) - a.time
				if span > 1e-6 {
					alpha := applyEase((t-a.time)/span, a.ease)
					return rl.QuaternionNormalize(rl.QuaternionSlerp(a.val, b.val, alpha))
				}
			}
			return a.val
		}
		b := samples[idx+1]
		span := b.time - a.time
		alpha := float32(0)
		if span > 1e-6 {
			alpha = applyEase((t-a.time)/span, a.ease)
		}
		return rl.QuaternionNormalize(rl.QuaternionSlerp(a.val, b.val, alpha))
	}

	for bi, s := range posTracks {
		pose.Bones[bi].PosOffset = evalVec3(s)
	}
	for bi, s := range rotTracks {
		pose.Bones[bi].RotOffset = evalQuat(s)
	}
	for bi, s := range scaleTracks {
		pose.Bones[bi].Scale = evalVec3(s)
	}

	UpdatePoseWorld(skel, pose)
	return pose
}

// SolveIK modifies pose in-place so the bone chain reaches target (using FABRIK + pole hint)
// and returns the solved BoneKeyframes for the affected chain bones.
func SolveIK(skel *Skeleton, pose *SkeletonPose, ik IKTarget) []BoneKeyframe {
	endIdx := skel.FindBone(ik.BoneName)
	if endIdx < 0 {
		return nil
	}
	if ik.UseHead && skel.Bones[endIdx].Parent >= 0 {
		endIdx = skel.Bones[endIdx].Parent
	}
	chainLen := ik.ChainLen
	if chainLen < 1 {
		chainLen = 2
	}

	// Collect chain from tip back to root-of-chain, then reverse.
	var rev []int
	cur := endIdx
	for len(rev) < chainLen && cur >= 0 {
		rev = append(rev, cur)
		cur = skel.Bones[cur].Parent
	}
	if len(rev) == 0 {
		return nil
	}
	chain := make([]int, len(rev))
	for i := range rev {
		chain[i] = rev[len(rev)-1-i]
	}

	UpdatePoseWorld(skel, pose)

	// Joint world positions: joints[0..n-1] are bone heads, joints[n] is tip tail.
	n := len(chain)
	joints := make([]rl.Vector3, n+1)
	lengths := make([]float32, n)
	for i, bi := range chain {
		joints[i] = pose.Bones[bi].HeadWorld
		lengths[i] = skel.Bones[bi].Length
		if lengths[i] < 1e-4 {
			lengths[i] = 0.1
		}
	}
	joints[n] = pose.Bones[chain[n-1]].TailWorld

	rootPos := joints[0]
	totalLen := float32(0)
	for _, l := range lengths {
		totalLen += l
	}

	// Optional pole nudge for initial mid-joint bend direction.
	var poleN rl.Vector3
	hasValidPole := false
	if ik.HasPole && n >= 2 {
		axis := rl.Vector3Subtract(ik.Target, rootPos)
		if rl.Vector3Length(axis) > 1e-5 {
			axisN := rl.Vector3Normalize(axis)
			toPole := rl.Vector3Subtract(ik.Pole, rootPos)
			proj := rl.Vector3Scale(axisN, rl.Vector3DotProduct(toPole, axisN))
			bendDir := rl.Vector3Subtract(toPole, proj)
			if rl.Vector3Length(bendDir) > 1e-5 {
				poleN = rl.Vector3Normalize(bendDir)
				hasValidPole = true
				for i := 1; i < n; i++ {
					joints[i] = rl.Vector3Add(joints[i], rl.Vector3Scale(poleN, lengths[i-1]*0.5))
				}
			}
		}
	}

	if rl.Vector3Distance(rootPos, ik.Target) >= totalLen-1e-4 {
		dir := rl.Vector3Normalize(rl.Vector3Subtract(ik.Target, rootPos))
		for i := 0; i < n; i++ {
			joints[i+1] = rl.Vector3Add(joints[i], rl.Vector3Scale(dir, lengths[i]))
		}
	} else {
		for iter := 0; iter < 16; iter++ {
			// Backward pass (tip -> root)
			joints[n] = ik.Target
			for i := n - 1; i >= 0; i-- {
				d := rl.Vector3Normalize(rl.Vector3Subtract(joints[i], joints[i+1]))
				joints[i] = rl.Vector3Add(joints[i+1], rl.Vector3Scale(d, lengths[i]))
			}
			// Forward pass (root -> tip)
			joints[0] = rootPos
			for i := 0; i < n; i++ {
				d := rl.Vector3Normalize(rl.Vector3Subtract(joints[i+1], joints[i]))
				joints[i+1] = rl.Vector3Add(joints[i], rl.Vector3Scale(d, lengths[i]))
			}
			if rl.Vector3Distance(joints[n], ik.Target) < 1e-3 {
				break
			}
		}

		// Align interior joints onto the (root->tip, pole) plane so knees/elbows
		// always point cleanly toward the pole vector.
		if hasValidPole {
			axis := rl.Vector3Subtract(joints[n], joints[0])
			if rl.Vector3Length(axis) > 1e-5 {
				axisN := rl.Vector3Normalize(axis)
				for i := 1; i < n; i++ {
					v := rl.Vector3Subtract(joints[i], joints[0])
					along := rl.Vector3DotProduct(v, axisN)
					perp := rl.Vector3Subtract(v, rl.Vector3Scale(axisN, along))
					perpLen := rl.Vector3Length(perp)
					if perpLen > 1e-5 {
						joints[i] = rl.Vector3Add(
							joints[0],
							rl.Vector3Add(rl.Vector3Scale(axisN, along), rl.Vector3Scale(poleN, perpLen)),
						)
					}
				}
			}
		}
	}

	// Convert solved joint directions into local bone RotOffsets.
	out := make([]BoneKeyframe, 0, n)
	for i, bi := range chain {
		UpdatePoseWorld(skel, pose)
		curDir := rl.Vector3Normalize(rl.Vector3Subtract(pose.Bones[bi].TailWorld, pose.Bones[bi].HeadWorld))
		wantDir := rl.Vector3Normalize(rl.Vector3Subtract(joints[i+1], joints[i]))
		if rl.Vector3Length(curDir) < 1e-5 || rl.Vector3Length(wantDir) < 1e-5 {
			continue
		}
		qDeltaWorld := rl.QuaternionFromVector3ToVector3(curDir, wantDir)
		curWorldRot := rl.QuaternionNormalize(rl.QuaternionFromMatrix(pose.Bones[bi].WorldMat))
		newWorldRot := rl.QuaternionNormalize(rl.QuaternionMultiply(qDeltaWorld, curWorldRot))

		parentRot := rl.QuaternionIdentity()
		pIdx := skel.Bones[bi].Parent
		if pIdx >= 0 && pIdx < len(skel.Bones) && pIdx != bi {
			parentRot = rl.QuaternionNormalize(rl.QuaternionFromMatrix(pose.Bones[pIdx].WorldMat))
		}
		newLocalRot := rl.QuaternionNormalize(rl.QuaternionMultiply(rl.QuaternionInvert(parentRot), newWorldRot))
		rotOffset := rl.QuaternionNormalize(rl.QuaternionMultiply(rl.QuaternionInvert(skel.Bones[bi].RestLocalRot), newLocalRot))
		pose.Bones[bi].RotOffset = rotOffset

		out = append(out, BoneKeyframe{
			BoneName:  skel.Bones[bi].Name,
			HasRot:    true,
			RotOffset: rotOffset,
		})
	}
	UpdatePoseWorld(skel, pose)
	return out
}

// ApplySkinning deforms o.Mesh into o.SkinnedMesh using Linear Blend Skinning.
func (o *Object) ApplySkinning(skel *Skeleton, pose *SkeletonPose) {
	if skel == nil || pose == nil || len(skel.Bones) == 0 || len(o.Mesh.Vertices) == 0 {
		o.HasSkinnedPose = false
		return
	}

	// Precompute skin matrix per bone: InverseBind applied first, then PoseWorld.
	nBones := len(skel.Bones)
	skinMats := make([]rl.Matrix, nBones)
	for i := 0; i < nBones && i < len(pose.Bones); i++ {
		skinMats[i] = rl.MatrixMultiply(skel.Bones[i].InverseBind, pose.Bones[i].WorldMat)
	}

	base := o.GetBindMesh()
	if len(o.SkinnedMesh.Vertices) != len(base.Vertices) {
		o.SkinnedMesh = Data{
			Vertices: make([]Vertex, len(base.Vertices)),
			Faces:    make([]Face, len(base.Faces)),
			Edges:    append([]Edge(nil), base.Edges...),
		}
		for fi, f := range base.Faces {
			o.SkinnedMesh.Faces[fi] = Face{
				Indices:  append([]int(nil), f.Indices...),
				UVs:      append([]rl.Vector2(nil), f.UVs...),
				Normal:   f.Normal,
				Selected: f.Selected,
			}
		}
	}

	for vi, v := range base.Vertices {
		outV := v
		if v.HasWeights {
			var skinnedPos rl.Vector3
			var skinnedNorm rl.Vector3
			totalW := float32(0)

			for k := 0; k < 4; k++ {
				w := v.BoneWeights[k]
				bi := int(v.BoneIndices[k])
				if w <= 0 || bi < 0 || bi >= nBones {
					continue
				}
				m := skinMats[bi]
				tp := rl.Vector3Transform(v.Position, m)
				skinnedPos.X += tp.X * w
				skinnedPos.Y += tp.Y * w
				skinnedPos.Z += tp.Z * w

				// Transform normal by upper 3x3 of skin matrix.
				nx := m.M0*v.Normal.X + m.M4*v.Normal.Y + m.M8*v.Normal.Z
				ny := m.M1*v.Normal.X + m.M5*v.Normal.Y + m.M9*v.Normal.Z
				nz := m.M2*v.Normal.X + m.M6*v.Normal.Y + m.M10*v.Normal.Z
				skinnedNorm.X += nx * w
				skinnedNorm.Y += ny * w
				skinnedNorm.Z += nz * w
				totalW += w
			}

			if totalW > 1e-6 {
				outV.Position = skinnedPos
				if rl.Vector3Length(skinnedNorm) > 1e-5 {
					outV.Normal = rl.Vector3Normalize(skinnedNorm)
				}
			}
		}
		o.SkinnedMesh.Vertices[vi] = outV
	}

	// Update face normals for studio shading.
	for fi := range o.SkinnedMesh.Faces {
		f := &o.SkinnedMesh.Faces[fi]
		if len(f.Indices) < 3 {
			continue
		}
		p0 := o.SkinnedMesh.Vertices[f.Indices[0]].Position
		p1 := o.SkinnedMesh.Vertices[f.Indices[1]].Position
		p2 := o.SkinnedMesh.Vertices[f.Indices[2]].Position
		cross := rl.Vector3CrossProduct(rl.Vector3Subtract(p1, p0), rl.Vector3Subtract(p2, p0))
		if rl.Vector3Length(cross) > 1e-6 {
			f.Normal = rl.Vector3Normalize(cross)
		}
	}
	o.HasSkinnedPose = true
}
