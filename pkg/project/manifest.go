package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// MaterialEntry persists a per-object material assignment in macaron.json.
// Texture is a project-relative path (e.g. "textures/front.png").
// It is keyed by object name in Manifest.Materials so every tool that
// opens the project resolves the same textures onto the same objects.
type MaterialEntry struct {
	Texture     string     `json:"texture,omitempty"`
	Color       [4]float32 `json:"color,omitempty"`
	Opacity     float32    `json:"opacity,omitempty"`
	DoubleSided bool       `json:"double_sided,omitempty"`
}

type Manifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Created string `json:"created"`
	Mesh    string `json:"mesh"`             // exported OBJ path, default mesh.obj
	Script  string `json:"script,omitempty"` // canonical .mac scene source, default scene.mac
	// Materials maps object name -> material assignment.
	Materials map[string]MaterialEntry `json:"materials,omitempty"`
}

func DefaultManifest(name string) Manifest {
	return Manifest{
		Name:    name,
		Version: "0.2.0",
		Created: time.Now().UTC().Format(time.RFC3339),
		Mesh:    "bot_buddy.glb",
		Script:  "scene.mac",
	}
}

// Project — loaded working directory
type Project struct {
	Root     string
	Manifest Manifest
	MeshPath string
}

func Init(dir, name string) (*Project, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	m := DefaultManifest(name)
	data, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "macaron.json"), data, 0644); err != nil {
		return nil, err
	}
	for _, sub := range []string{"textures", "references", "anims", ".macaron"} {
		_ = os.MkdirAll(filepath.Join(dir, sub), 0755)
	}
	_ = os.WriteFile(filepath.Join(dir, ".macaron", ".gitignore"), []byte("*\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".macaron/\n"), 0644)

	starter := `// Bot Buddy — Macaron default prototype character (T-pose, Mixamo-ready, facing +Z)
// Export for Mixamo:   macaron mixamo export .
// Import Mixamo anim:  import_anim("anims/Walk.glb", rig: BotRig, name: "Walk")
scene "` + name + `" {
    grid: true
    bg: #1c1d20
}

camera {
    pos: [0.0, 1.5, 3.8]
    target: [0.0, 1.05, 0.0]
    fov: 42
}

mat body_mat {
    color: #16b848
    roughness: 0.45
    metallic: 0.05
}

mat joint_mat {
    color: #2b303a
    roughness: 0.35
    metallic: 0.25
}

mat eye_mat {
    color: #0b0c0e
    roughness: 0.10
    metallic: 0.15
}

rig "BotRig" {
    bone "Pelvis" {
        head: [0, 0.86, 0]
        tail: [0, 1.10, 0]
    }
    bone "Chest" {
        parent: "Pelvis"
        head: [0, 1.10, 0]
        tail: [0, 1.54, 0]
    }
    bone "Neck" {
        parent: "Chest"
        head: [0, 1.54, 0]
        tail: [0, 1.74, 0]
    }
    bone "Head" {
        parent: "Neck"
        head: [0, 1.74, 0]
        tail: [0, 2.18, 0]
    }

    // Left Arm in canonical T-pose (+X), mirrored automatically to _R
    bone "Shoulder_L" {
        parent: "Chest"
        head: [0.25, 1.42, 0]
        tail: [0.38, 1.42, 0]
    }
    bone "UpperArm_L" {
        parent: "Shoulder_L"
        head: [0.38, 1.42, 0]
        tail: [0.70, 1.42, 0]
    }
    bone "ForeArm_L" {
        parent: "UpperArm_L"
        head: [0.70, 1.42, 0]
        tail: [1.02, 1.42, 0]
    }
    bone "Hand_L" {
        parent: "ForeArm_L"
        head: [1.02, 1.42, 0]
        tail: [1.16, 1.42, 0]
    }

    // Left Leg, mirrored automatically to _R
    bone "Thigh_L" {
        parent: "Pelvis"
        head: [0.13, 0.86, 0]
        tail: [0.13, 0.48, 0]
    }
    bone "Shin_L" {
        parent: "Thigh_L"
        head: [0.13, 0.48, 0]
        tail: [0.13, 0.10, 0]
    }
    bone "Foot_L" {
        parent: "Shin_L"
        head: [0.13, 0.10, 0]
        tail: [0.13, 0.02, 0.16]
    }

    mirror_bones(from: "_L", to: "_R", axis: X)
}

// Torso & Head
obj "Waist" = box(0.32, 0.30, 0.24) {
    at: [0, 0.99, -0.02]
    material: body_mat
    rig: BotRig
    attach(bone: "Pelvis")
}

obj "Chest" = box(0.50, 0.44, 0.34) {
    at: [0, 1.32, 0]
    material: body_mat
    rig: BotRig
    attach(bone: "Chest")
}

obj "NeckLower" = cone(0.145, 0.15, segments: 20) {
    at: [0, 1.59, 0]
    material: joint_mat
    smooth(angle: 60)
    rig: BotRig
    attach(bone: "Neck")
}

obj "NeckRing" = cylinder(0.088, 0.036, segments: 20) {
    at: [0, 1.645, 0]
    material: body_mat
    smooth(angle: 60)
    rig: BotRig
    attach(bone: "Neck")
}

obj "NeckUpper" = cone(0.145, 0.15, segments: 20) {
    at: [0, 1.70, 0]
    rot: [180, 0, 0]
    material: joint_mat
    smooth(angle: 60)
    rig: BotRig
    attach(bone: "Neck")
}

obj "Head" = box(0.40, 0.44, 0.36) {
    at: [0, 1.96, 0]
    material: body_mat
    rig: BotRig
    attach(bone: "Head")
}

for ex in [-0.085, 0.085] {
    obj "Eye_" + ex = sphere(0.048, rings: 12, segments: 16) {
        at: [ex, 1.99, 0.18]
        scale: [0.85, 1.40, 0.55]
        material: eye_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Head")
    }
}

// Limbs in T-pose
for side in [1, -1] {
    let tag = "_L"
    if side < 0 { tag = "_R" }

    obj "ShoulderBall" + tag = sphere(0.125, rings: 12, segments: 16) {
        at: [side * 0.27, 1.42, 0]
        material: body_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Shoulder" + tag)
    }
    obj "ShoulderCap" + tag = sphere(0.088, rings: 10, segments: 14) {
        at: [side * 0.38, 1.42, 0]
        material: joint_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "UpperArm" + tag)
    }
    obj "UpperArm" + tag = cylinder(0.068, 0.32, segments: 16) {
        at: [side * 0.54, 1.42, 0]
        rot: [0, 0, side * -90]
        material: body_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "UpperArm" + tag)
    }
    obj "Elbow" + tag = sphere(0.084, rings: 10, segments: 14) {
        at: [side * 0.70, 1.42, 0]
        material: joint_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "ForeArm" + tag)
    }
    obj "ForeArm" + tag = cylinder(0.064, 0.32, segments: 16) {
        at: [side * 0.86, 1.42, 0]
        rot: [0, 0, side * -90]
        material: body_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "ForeArm" + tag)
    }
    obj "Wrist" + tag = sphere(0.082, rings: 10, segments: 14) {
        at: [side * 1.02, 1.42, 0]
        material: joint_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Hand" + tag)
    }
    for cz in [-0.045, 0.045] {
        obj "Claw_" + cz + tag = box(0.11, 0.065, 0.045) {
            at: [side * 1.11, 1.42, cz]
            material: joint_mat
            rig: BotRig
            attach(bone: "Hand" + tag)
        }
    }

    obj "HipJoint" + tag = sphere(0.085, rings: 10, segments: 14) {
        at: [side * 0.13, 0.86, 0]
        material: joint_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Thigh" + tag)
    }
    obj "Thigh" + tag = cylinder(0.072, 0.38, segments: 16) {
        at: [side * 0.13, 0.67, 0]
        material: body_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Thigh" + tag)
    }
    obj "Knee" + tag = sphere(0.080, rings: 10, segments: 14) {
        at: [side * 0.13, 0.48, 0]
        material: joint_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Shin" + tag)
    }
    obj "Shin" + tag = cylinder(0.068, 0.38, segments: 16) {
        at: [side * 0.13, 0.29, 0]
        material: body_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Shin" + tag)
    }
    obj "Ankle" + tag = sphere(0.070, rings: 10, segments: 14) {
        at: [side * 0.13, 0.10, 0]
        material: joint_mat
        smooth(angle: 60)
        rig: BotRig
        attach(bone: "Foot" + tag)
    }
    obj "Foot" + tag = box(0.16, 0.09, 0.26) {
        at: [side * 0.13, 0.045, 0.05]
        material: joint_mat
        rig: BotRig
        attach(bone: "Foot" + tag)
    }
}

// Relaxed Idle pose (arms brought down from T-pose; T-pose stays intact in the bind mesh for Mixamo)
anim "Idle" {
    rig: BotRig
    fps: 30
    duration: 2.0
    loop: true

    key 0.0 {
        ease: "smooth"
        pose "Pelvis" { pos: [0, 0, 0] }
        pose "UpperArm_L" { rot: [0, 0, -72] }
        pose "ForeArm_L" { rot: [0, 12, -12] }
        pose "UpperArm_R" { rot: [0, 0, 72] }
        pose "ForeArm_R" { rot: [0, -12, 12] }
        pose "Head" { rot: [2, 6, -4] }
    }
    key 1.0 {
        ease: "smooth"
        pose "Pelvis" { pos: [0, -0.02, 0] }
        pose "UpperArm_L" { rot: [3, 0, -75] }
        pose "ForeArm_L" { rot: [0, 16, -15] }
        pose "UpperArm_R" { rot: [3, 0, 75] }
        pose "ForeArm_R" { rot: [0, -16, 15] }
        pose "Head" { rot: [-2, -6, 4] }
    }
    key 2.0 {
        ease: "smooth"
        pose "Pelvis" { pos: [0, 0, 0] }
        pose "UpperArm_L" { rot: [0, 0, -72] }
        pose "ForeArm_L" { rot: [0, 12, -12] }
        pose "UpperArm_R" { rot: [0, 0, 72] }
        pose "ForeArm_R" { rot: [0, -12, 12] }
        pose "Head" { rot: [2, 6, -4] }
    }
}
`
	scriptPath := filepath.Join(dir, "scene.mac")
	if _, err := os.Stat(scriptPath); os.IsNotExist(err) {
		if err := os.WriteFile(scriptPath, []byte(starter), 0644); err != nil {
			return nil, err
		}
	}
	return Load(dir)
}

func Load(dir string) (*Project, error) {
	abs, _ := filepath.Abs(dir)
	data, err := os.ReadFile(filepath.Join(abs, "macaron.json"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m.Script == "" {
		m.Script = "scene.mac"
	}
	if m.Mesh == "" {
		m.Mesh = "mesh.obj"
	}
	return &Project{Root: abs, Manifest: m, MeshPath: filepath.Join(abs, m.Mesh)}, nil
}

func (p *Project) Save() error {
	data, _ := json.MarshalIndent(p.Manifest, "", "  ")
	return os.WriteFile(filepath.Join(p.Root, "macaron.json"), data, 0644)
}

func IsDevArg(s string) bool { return s == "dev" || s == "--dev" }

func DevDir() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "playground"
	}
	dir := cwd
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, "playground")
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "playground"
}

func ResolveDir(arg string) string {
	if IsDevArg(arg) {
		return DevDir()
	}
	return arg
}
