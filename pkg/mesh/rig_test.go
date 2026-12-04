package mesh

import (
	"math"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func buildTestArmRig() Skeleton {
	var s Skeleton
	s.Name = "Arm"
	s.AddBone(Bone{Name: "Upper_L", Parent: -1, Head: rl.Vector3{X: 1, Y: 1, Z: 0}, Tail: rl.Vector3{X: 2, Y: 1, Z: 0}, Deform: true})
	s.AddBone(Bone{Name: "Fore_L", Parent: 0, Head: rl.Vector3{X: 2, Y: 1, Z: 0}, Tail: rl.Vector3{X: 3, Y: 1, Z: 0}, Deform: true})
	s.ComputeBindPose()
	return s
}

func TestSkeletonBindPoseIdentity(t *testing.T) {
	s := buildTestArmRig()
	for i, b := range s.Bones {
		prod := rl.MatrixMultiply(b.InverseBind, b.RestWorld)
		// Translation column must be ~0 and diagonal ~1.
		if math.Abs(float64(prod.M0-1)) > 1e-4 || math.Abs(float64(prod.M5-1)) > 1e-4 ||
			math.Abs(float64(prod.M10-1)) > 1e-4 || math.Abs(float64(prod.M12)) > 1e-4 {
			t.Fatalf("bone %d InverseBind * RestWorld != I: %+v", i, prod)
		}
	}
}

func TestMirrorBones(t *testing.T) {
	s := buildTestArmRig()
	n := s.MirrorBones("_L", "_R", 0)
	if n != 2 {
		t.Fatalf("expected 2 mirrored bones, got %d", n)
	}
	ur := s.FindBone("Upper_R")
	fr := s.FindBone("Fore_R")
	if ur < 0 || fr < 0 {
		t.Fatalf("mirrored bones missing")
	}
	if s.Bones[fr].Parent != ur {
		t.Fatalf("mirrored child parent mismatch: got %d want %d", s.Bones[fr].Parent, ur)
	}
	if s.Bones[ur].Head.X != -1 || s.Bones[fr].Tail.X != -3 {
		t.Fatalf("mirrored X positions wrong: %v %v", s.Bones[ur].Head, s.Bones[fr].Tail)
	}
}

func TestAutoSkinAndApplySkinning(t *testing.T) {
	s := buildTestArmRig()
	m := Box(2, 0.4, 0.4)
	for i := range m.Vertices {
		m.Vertices[i].Position.X += 2.0
		m.Vertices[i].Position.Y += 1.0
	}
	if !m.AutoSkin(&s, "smooth", 2.5, 4) {
		t.Fatal("AutoSkin failed")
	}
	for i, v := range m.Vertices {
		sum := v.BoneWeights[0] + v.BoneWeights[1] + v.BoneWeights[2] + v.BoneWeights[3]
		if math.Abs(float64(sum-1.0)) > 1e-4 {
			t.Fatalf("vert %d weights do not sum to 1: %v", i, sum)
		}
	}

	obj := Object{ID: 1, Name: "ArmMesh", Mesh: m, Scale: rl.Vector3{X: 1, Y: 1, Z: 1}}
	clip := AnimationClip{
		Name:     "Bend",
		RigName:  "Arm",
		Duration: 1.0,
		Keyframes: []AnimKeyframe{
			{Time: 0, Bones: []BoneKeyframe{{BoneName: "Fore_L", HasRot: true, RotOffset: rl.QuaternionIdentity()}}},
			{Time: 1, Bones: []BoneKeyframe{{BoneName: "Fore_L", HasRot: true, RotOffset: QuatFromEulerXYZDeg(0, 0, 90)}}},
		},
	}
	pose := EvaluatePose(&s, &clip, 1.0)
	obj.ApplySkinning(&s, pose)
	if !obj.HasSkinnedPose {
		t.Fatal("expected HasSkinnedPose")
	}
	// Tip of Fore_L should no longer lie at X=3.
	if rl.Vector3Distance(pose.Bones[1].TailWorld, rl.Vector3{X: 3, Y: 1, Z: 0}) < 0.2 {
		t.Fatalf("expected Fore_L tail to rotate, got %v", pose.Bones[1].TailWorld)
	}
}

func TestSolveTwoBoneIK(t *testing.T) {
	s := buildTestArmRig()
	pose := NewRestPose(&s)
	target := rl.Vector3{X: 2.0, Y: 2.2, Z: 0}
	SolveIK(&s, pose, IKTarget{
		BoneName: "Fore_L",
		Target:   target,
		Pole:     rl.Vector3{X: 1.5, Y: 2.5, Z: 1.0},
		HasPole:  true,
		ChainLen: 2,
	})
	dist := rl.Vector3Distance(pose.Bones[1].TailWorld, target)
	if dist > 0.05 {
		t.Fatalf("IK failed to reach target %v, landed at %v (dist=%v)", target, pose.Bones[1].TailWorld, dist)
	}
}

func TestSmoothAndPruneSkinWeights(t *testing.T) {
	s := buildTestArmRig()
	m := Box(2, 0.4, 0.4)
	for i := range m.Vertices {
		m.Vertices[i].Position.X += 2.0
		m.Vertices[i].Position.Y += 1.0
	}
	if !m.AutoSkin(&s, "smooth", 2.5, 4) {
		t.Fatal("AutoSkin failed")
	}
	m.SmoothSkinWeights(2, 0.5)
	m.PruneSkinWeights(0.05)
	for i, v := range m.Vertices {
		if !v.HasWeights {
			t.Fatalf("vert %d lost weights", i)
		}
		sum := v.BoneWeights[0] + v.BoneWeights[1] + v.BoneWeights[2] + v.BoneWeights[3]
		if math.Abs(float64(sum-1.0)) > 1e-4 {
			t.Fatalf("vert %d weights do not sum to 1: %v", i, sum)
		}
	}
}

func TestEvaluatePoseIndependentChannels(t *testing.T) {
	s := buildTestArmRig()
	clip := AnimationClip{
		Name:     "Mixed",
		RigName:  "Arm",
		Duration: 1.0,
		Loop:     false,
		Keyframes: []AnimKeyframe{
			{Time: 0, Bones: []BoneKeyframe{{BoneName: "Upper_L", HasRot: true, RotOffset: QuatFromEulerXYZDeg(0, 0, 45)}}},
			{Time: 1, Bones: []BoneKeyframe{{BoneName: "Upper_L", HasPos: true, PosOffset: rl.Vector3{Y: 0.5}}}},
		},
	}
	pose := EvaluatePose(&s, &clip, 1.0)
	// RotOffset from t=0 must persist at t=1 since t=1 only keyed position.
	wantRot := QuatFromEulerXYZDeg(0, 0, 45)
	dot := math.Abs(float64(
		pose.Bones[0].RotOffset.X*wantRot.X +
			pose.Bones[0].RotOffset.Y*wantRot.Y +
			pose.Bones[0].RotOffset.Z*wantRot.Z +
			pose.Bones[0].RotOffset.W*wantRot.W,
	))
	if dot < 0.999 {
		t.Fatalf("rotation was reset by position-only keyframe: got %v want %v", pose.Bones[0].RotOffset, wantRot)
	}
	if math.Abs(float64(pose.Bones[0].PosOffset.Y-0.5)) > 1e-4 {
		t.Fatalf("expected Y pos offset 0.5, got %v", pose.Bones[0].PosOffset.Y)
	}
}

func TestSkeletonValidate(t *testing.T) {
	s := buildTestArmRig()
	if issues := s.Validate(); len(issues) != 0 {
		t.Fatalf("valid skeleton reported issues: %v", issues)
	}
	s.AddBone(Bone{Name: "Upper_L", Parent: 99, Head: rl.Vector3{}, Tail: rl.Vector3{}})
	if issues := s.Validate(); len(issues) < 3 {
		t.Fatalf("expected duplicate, out-of-range parent, and zero-length issues; got %v", issues)
	}
}
