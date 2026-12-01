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
		Mesh:    "mesh.obj",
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
	for _, sub := range []string{"textures", "references", ".macaron"} {
		_ = os.MkdirAll(filepath.Join(dir, sub), 0755)
	}
	_ = os.WriteFile(filepath.Join(dir, ".macaron", ".gitignore"), []byte("*\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".macaron/\n"), 0644)

	starter := `// Macaron 3D Scene — edit and save for live preview in macaron-view
scene "` + name + `" {
    grid: true
}

camera {
    pos: [6, 4.5, 7]
    target: [0, 1, 0]
    fov: 45
}

mat body_mat {
    color: #5ea3ff
    roughness: 0.4
}

mat accent_mat {
    color: #f2b705
    roughness: 0.25
    metallic: 0.65
}

obj "Pedestal" = box(2.4, 0.4, 2.4) {
    at: [0, 0.2, 0]
    material: body_mat
    inset(face: 4, factor: 0.15)
    extrude(face: 4, dist: 0.25)
}

obj "Beacon" = sphere(0.55, rings: 12, segments: 20) {
    at: [0, 1.35, 0]
    material: accent_mat
    smooth(angle: 45)
}

for i in 0..4 {
    let angle = rad(i * 90)
    obj "Post_" + i = cylinder(0.08, 0.8, segments: 10) {
        at: [cos(angle) * 1.55, 0.65, sin(angle) * 1.55]
        material: accent_mat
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
