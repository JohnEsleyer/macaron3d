package io

import (
	"archive/zip"
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// ExportMixamoZip exports the unposed bind-pose scene as a Mixamo-ready .zip
// containing model.obj + model.mtl with per-object material colors preserved.
func ExportMixamoZip(zipPath string, objects []mesh.Object) error {
	if err := os.MkdirAll(filepath.Dir(zipPath), 0755); err != nil {
		return err
	}
	var objBuf, mtlBuf bytes.Buffer
	ow := bufio.NewWriter(&objBuf)
	mw := bufio.NewWriter(&mtlBuf)

	fmt.Fprintln(ow, "# Macaron Mixamo Export (Bind Pose, Y-up, +Z forward)")
	fmt.Fprintln(ow, "mtllib model.mtl")
	fmt.Fprintln(mw, "# Macaron Mixamo Material Library")

	vo, to, no := 1, 1, 1
	matIdx := 0
	for oi := range objects {
		o := &objects[oi]
		if !o.Visible || len(o.Mesh.Faces) == 0 {
			continue
		}
		// Always export bind pose so Mixamo receives the clean T-pose.
		m := o.GetBindMesh()
		world := o.GetWorldMatrix(objects)

		matIdx++
		matName := fmt.Sprintf("mat_%d_%s", matIdx, sanitizeUbeIdent(o.Name))
		c := o.Material.Color
		if c[3] == 0 {
			c = [4]float32{0.8, 0.8, 0.8, 1}
		}
		fmt.Fprintf(mw, "newmtl %s\nKd %.4f %.4f %.4f\nKa 0.1 0.1 0.1\nd %.4f\n\n", matName, c[0], c[1], c[2], c[3])

		fmt.Fprintf(ow, "o %s\nusemtl %s\n", o.Name, matName)
		for _, v := range m.Vertices {
			p := rl.Vector3Transform(v.Position, world)
			fmt.Fprintf(ow, "v %.6f %.6f %.6f\n", p.X, p.Y, p.Z)
		}
		for _, face := range m.Faces {
			for i, idx := range face.Indices {
				uv := face.GetUV(i, m.Vertices[idx].UV)
				fmt.Fprintf(ow, "vt %.6f %.6f\n", uv.X, uv.Y)
			}
		}
		for _, v := range m.Vertices {
			p := rl.Vector3Transform(v.Position, world)
			nTip := rl.Vector3Transform(rl.Vector3Add(v.Position, v.Normal), world)
			n := rl.Vector3Normalize(rl.Vector3Subtract(nTip, p))
			fmt.Fprintf(ow, "vn %.6f %.6f %.6f\n", n.X, n.Y, n.Z)
		}
		corner := 0
		for _, face := range m.Faces {
			fmt.Fprint(ow, "f")
			for _, idx := range face.Indices {
				fmt.Fprintf(ow, " %d/%d/%d", vo+idx, to+corner, no+idx)
				corner++
			}
			fmt.Fprintln(ow)
		}
		vo += len(m.Vertices)
		to += corner
		no += len(m.Vertices)
	}
	_ = ow.Flush()
	_ = mw.Flush()

	zf, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer zf.Close()

	zw := zip.NewWriter(zf)
	for name, data := range map[string][]byte{"model.obj": objBuf.Bytes(), "model.mtl": mtlBuf.Bytes()} {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return zw.Close()
}

// canonicalHumanoidBone maps Mixamo, glTF humanoid, and Bot Buddy bone names
// onto a single canonical key for automatic retargeting.
func canonicalHumanoidBone(name string) string {
	s := strings.TrimSpace(name)
	s = strings.TrimPrefix(s, "mixamorig:")
	s = strings.TrimPrefix(s, "mixamorig")
	s = strings.TrimPrefix(s, ":")
	low := strings.ToLower(s)

	switch low {
	case "hips", "pelvis", "root":
		return "hips"
	case "spine":
		return "spine"
	case "spine1", "spine2", "chest", "upperchest":
		return "chest"
	case "neck":
		return "neck"
	case "head":
		return "head"

	case "leftshoulder", "shoulder_l", "clavicle_l":
		return "shoulder_l"
	case "leftarm", "upperarm_l":
		return "upperarm_l"
	case "leftforearm", "forearm_l":
		return "forearm_l"
	case "lefthand", "hand_l":
		return "hand_l"

	case "rightshoulder", "shoulder_r", "clavicle_r":
		return "shoulder_r"
	case "rightarm", "upperarm_r":
		return "upperarm_r"
	case "rightforearm", "forearm_r":
		return "forearm_r"
	case "righthand", "hand_r":
		return "hand_r"

	case "leftupleg", "thigh_l":
		return "thigh_l"
	case "leftleg", "shin_l":
		return "shin_l"
	case "leftfoot", "foot_l":
		return "foot_l"

	case "rightupleg", "thigh_r":
		return "thigh_r"
	case "rightleg", "shin_r":
		return "shin_r"
	case "rightfoot", "foot_r":
		return "foot_r"
	}
	return low
}

// RetargetClipToRig transfers an animation clip (e.g. imported from a Mixamo .glb)
// onto targetRig, adjusting for differing local bone rest orientations and root scale.
func RetargetClipToRig(clip mesh.AnimationClip, srcRig, targetRig *mesh.Skeleton) mesh.AnimationClip {
	out := mesh.AnimationClip{
		Name:     clip.Name,
		RigName:  targetRig.Name,
		FPS:      clip.FPS,
		Duration: clip.Duration,
		Loop:     clip.Loop,
	}

	targetByCanon := make(map[string]int, len(targetRig.Bones))
	for i, b := range targetRig.Bones {
		c := canonicalHumanoidBone(b.Name)
		if _, exists := targetByCanon[c]; !exists {
			targetByCanon[c] = i
		}
	}

	// Compute hip-height scale ratio so Mixamo root translation matches target character size.
	heightScale := float32(1.0)
	if srcRig != nil {
		var srcH, dstH float32
		for _, b := range srcRig.Bones {
			if canonicalHumanoidBone(b.Name) == "hips" {
				srcH = b.Head.Y
				break
			}
		}
		if ti, ok := targetByCanon["hips"]; ok {
			dstH = targetRig.Bones[ti].Head.Y
		}
		if srcH > 0.01 && dstH > 0.01 {
			heightScale = dstH / srcH
		}
	}

	for _, kf := range clip.Keyframes {
		nkf := mesh.AnimKeyframe{Time: kf.Time, Ease: kf.Ease}
		seenTarget := make(map[string]bool)
		for _, bk := range kf.Bones {
			ti := targetRig.FindBone(bk.BoneName)
			if ti < 0 {
				if cIdx, ok := targetByCanon[canonicalHumanoidBone(bk.BoneName)]; ok {
					ti = cIdx
				}
			}
			if ti < 0 {
				continue
			}
			tBone := &targetRig.Bones[ti]
			if seenTarget[tBone.Name] {
				continue
			}
			seenTarget[tBone.Name] = true

			nbk := mesh.BoneKeyframe{BoneName: tBone.Name, HasScale: bk.HasScale, Scale: bk.Scale}

			si := -1
			if srcRig != nil {
				si = srcRig.FindBone(bk.BoneName)
			}

			if bk.HasRot {
				if si >= 0 {
					sBone := &srcRig.Bones[si]
					rSrc := rl.QuaternionNormalize(rl.QuaternionFromMatrix(sBone.RestWorld))
					rDst := rl.QuaternionNormalize(rl.QuaternionFromMatrix(tBone.RestWorld))
					// World-space rotation delta: worldDelta = rSrc * delta_S * inv(rSrc)
					worldDelta := rl.QuaternionNormalize(rl.QuaternionMultiply(rSrc, rl.QuaternionMultiply(bk.RotOffset, rl.QuaternionInvert(rSrc))))
					// Express worldDelta in target bone's local rest frame: inv(rDst) * worldDelta * rDst
					nbk.HasRot = true
					nbk.RotOffset = rl.QuaternionNormalize(rl.QuaternionMultiply(rl.QuaternionInvert(rDst), rl.QuaternionMultiply(worldDelta, rDst)))
				} else {
					nbk.HasRot = true
					nbk.RotOffset = bk.RotOffset
				}
			}

			// Only transfer root hip translation to avoid stretching fixed-length child bones.
			if bk.HasPos && canonicalHumanoidBone(tBone.Name) == "hips" {
				if si >= 0 {
					sBone := &srcRig.Bones[si]
					pSrc := rl.QuaternionIdentity()
					if sBone.Parent >= 0 && sBone.Parent < len(srcRig.Bones) {
						pSrc = rl.QuaternionNormalize(rl.QuaternionFromMatrix(srcRig.Bones[sBone.Parent].RestWorld))
					}
					pDst := rl.QuaternionIdentity()
					if tBone.Parent >= 0 && tBone.Parent < len(targetRig.Bones) {
						pDst = rl.QuaternionNormalize(rl.QuaternionFromMatrix(targetRig.Bones[tBone.Parent].RestWorld))
					}
					worldPos := rl.Vector3RotateByQuaternion(rl.Vector3Scale(bk.PosOffset, heightScale), pSrc)
					nbk.HasPos = true
					nbk.PosOffset = rl.Vector3RotateByQuaternion(worldPos, rl.QuaternionInvert(pDst))
				} else {
					nbk.HasPos = true
					nbk.PosOffset = rl.Vector3Scale(bk.PosOffset, heightScale)
				}
			}

			nkf.Bones = append(nkf.Bones, nbk)
		}
		out.Keyframes = append(out.Keyframes, nkf)
	}
	return out
}

// ImportMixamoGLB loads a .glb (e.g. converted from Mixamo FBX) and retargets its
// animation clip onto targetRig.
func ImportMixamoGLB(glbPath, clipNameOverride string, targetRig *mesh.Skeleton) (mesh.AnimationClip, error) {
	scene, err := ImportGLBScene(glbPath)
	if err != nil {
		return mesh.AnimationClip{}, err
	}
	if len(scene.Anims) == 0 {
		return mesh.AnimationClip{}, fmt.Errorf("%s contains no animations", glbPath)
	}
	var srcRig *mesh.Skeleton
	if len(scene.Rigs) > 0 {
		srcRig = &scene.Rigs[0]
	}
	retargeted := RetargetClipToRig(scene.Anims[0], srcRig, targetRig)
	if clipNameOverride != "" {
		retargeted.Name = clipNameOverride
	} else if retargeted.Name == "" || retargeted.Name == "mixamo.com" {
		retargeted.Name = strings.TrimSuffix(filepath.Base(glbPath), filepath.Ext(glbPath))
	}
	return retargeted, nil
}

// ConvertFBXToGLB tries FBX2glTF or Blender on PATH to convert a Mixamo .fbx into .glb.
func ConvertFBXToGLB(fbxPath, glbPath string) error {
	if exe, err := exec.LookPath("FBX2glTF"); err == nil {
		cmd := exec.Command(exe, "--binary", "--input", fbxPath, "--output", glbPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("FBX2glTF failed: %v (%s)", err, string(out))
		}
		return nil
	}
	if blender, err := exec.LookPath("blender"); err == nil {
		py := fmt.Sprintf(
			"import bpy; bpy.ops.wm.read_factory_settings(use_empty=True); bpy.ops.import_scene.fbx(filepath=%q); bpy.ops.export_scene.gltf(filepath=%q, export_format='GLB')",
			fbxPath, glbPath,
		)
		cmd := exec.Command(blender, "--background", "--python-expr", py)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("blender conversion failed: %v (%s)", err, string(out))
		}
		return nil
	}
	return fmt.Errorf("cannot convert %s directly: install FBX2glTF or Blender on PATH, or convert the Mixamo .fbx to .glb in Blender first", filepath.Base(fbxPath))
}
