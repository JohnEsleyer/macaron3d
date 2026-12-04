package io

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestExportGLBRiggedAndAnimated(t *testing.T) {
	var skel mesh.Skeleton
	skel.Name = "HeroRig"
	skel.AddBone(mesh.Bone{Name: "Root", Parent: -1, Head: rl.Vector3{}, Tail: rl.Vector3{Y: 1}, Deform: true})
	skel.AddBone(mesh.Bone{Name: "Top", Parent: 0, Head: rl.Vector3{Y: 1}, Tail: rl.Vector3{Y: 2}, Deform: true})
	skel.ComputeBindPose()

	m := mesh.Box(0.6, 2.0, 0.6)
	for i := range m.Vertices {
		m.Vertices[i].Position.Y += 1.0
	}
	m.AutoSkin(&skel, "smooth", 2.5, 4)

	obj := mesh.Object{
		ID:         1,
		Name:       "Hero",
		Scale:      rl.Vector3{X: 1, Y: 1, Z: 1},
		Visible:    true,
		Selectable: true,
		Mesh:       m,
		RigName:    "HeroRig",
		Material:   mesh.Material{Color: [4]float32{0.2, 0.6, 1.0, 1.0}, Roughness: 0.4, Metallic: 0.1, Opacity: 1.0},
	}

	clip := mesh.AnimationClip{
		Name:     "Sway",
		RigName:  "HeroRig",
		FPS:      30,
		Duration: 1.0,
		Loop:     true,
		Keyframes: []mesh.AnimKeyframe{
			{Time: 0, Bones: []mesh.BoneKeyframe{{BoneName: "Top", HasRot: true, RotOffset: rl.QuaternionIdentity()}}},
			{Time: 0.5, Bones: []mesh.BoneKeyframe{{BoneName: "Top", HasRot: true, RotOffset: mesh.QuatFromEulerXYZDeg(0, 0, 30)}}},
			{Time: 1.0, Bones: []mesh.BoneKeyframe{{BoneName: "Top", HasRot: true, RotOffset: rl.QuaternionIdentity()}}},
		},
	}

	outPath := filepath.Join(t.TempDir(), "hero.glb")
	if err := ExportGLB(outPath, []mesh.Object{obj}, []mesh.Skeleton{skel}, []mesh.AnimationClip{clip}, ""); err != nil {
		t.Fatalf("ExportGLB failed: %v", err)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 20 {
		t.Fatalf("GLB too small: %d bytes", len(raw))
	}
	magic := binary.LittleEndian.Uint32(raw[0:4])
	version := binary.LittleEndian.Uint32(raw[4:8])
	if magic != 0x46546C67 || version != 2 {
		t.Fatalf("invalid GLB header: magic=%#x version=%d", magic, version)
	}

	jsonLen := binary.LittleEndian.Uint32(raw[12:16])
	var doc gltfDoc
	if err := json.Unmarshal(raw[20:20+jsonLen], &doc); err != nil {
		t.Fatalf("invalid GLB JSON chunk: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Animations) != 1 {
		t.Fatalf("expected 1 mesh, 1 skin, 1 anim; got %d/%d/%d", len(doc.Meshes), len(doc.Skins), len(doc.Animations))
	}
	attrs := doc.Meshes[0].Primitives[0].Attributes
	if _, ok := attrs["JOINTS_0"]; !ok {
		t.Fatal("missing JOINTS_0 attribute")
	}
	if _, ok := attrs["WEIGHTS_0"]; !ok {
		t.Fatal("missing WEIGHTS_0 attribute")
	}
}
