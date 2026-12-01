package lang

import (
	"strings"
	"testing"
)

func TestCompileSceneObjectsAndOps(t *testing.T) {
	src := `
scene "TestTower" {
	grid: true
	bg: #112233
}

camera {
	pos: [6, 5, 8]
	target: [0, 2, 0]
	fov: 40
}

mat stone {
	color: #8899aa
	roughness: 0.7
}

let h = 3.0

obj "Base" = box(2, h, 2) {
	at: [0, h / 2, 0]
	material: stone
	inset(face: 4, factor: 0.2)
	extrude(face: 4, dist: 0.5)
	smooth(angle: 45)
}

for i in 0..4 {
	obj "Pillar_" + i = cylinder(0.2, 2.0, segments: 8) {
		at: [i * 1.5, 1, 0]
	}
}
`
	res, err := Compile(src)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if res.SceneName != "TestTower" {
		t.Errorf("want SceneName TestTower, got %q", res.SceneName)
	}
	if !res.HasGridSet || !res.ShowGrid {
		t.Errorf("grid should be enabled")
	}
	if !res.HasCamera || res.CamFOV != 40 {
		t.Errorf("camera was not compiled: %+v", res)
	}
	if !res.HasBgColor {
		t.Errorf("background color was not compiled")
	}
	if len(res.Objects) != 5 {
		t.Fatalf("want 5 objects, got %d", len(res.Objects))
	}
	base := res.Objects[0]
	if base.Name != "Base" || base.Position.Y != 1.5 {
		t.Errorf("unexpected base transform: %+v", base.Position)
	}
	if base.Material.Color[0] < 0.5 || base.Material.Roughness != 0.7 {
		t.Errorf("material assignment failed: %+v", base.Material)
	}
	// Inset (4 side faces) + extrude (4 side faces) = 6 + 8 = 14 faces.
	if len(base.Mesh.Faces) != 14 {
		t.Errorf("want 14 faces after inset+extrude, got %d", len(base.Mesh.Faces))
	}
}

func TestCompileGroupHierarchyAndPoly(t *testing.T) {
	src := `
group "Vehicle" {
	at: [10, 0, 0]
	child "Chassis" = box(2, 0.5, 4) {
		at: [0, 0.5, 0]
	}
	child "Wedge" = poly(
		verts: [[0,0,0], [1,0,0], [0,1,0]],
		faces: [[0, 1, 2]]
	) {
		color: #ff3300
	}
	visible: true
}
`
	res, err := Compile(src)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if len(res.Objects) != 3 {
		t.Fatalf("want 3 objects (group + 2 children), got %d", len(res.Objects))
	}
	grp := res.Objects[0]
	if grp.Name != "Vehicle" || grp.Position.X != 10 {
		t.Errorf("group transform lost: %+v", grp)
	}
	if res.Objects[1].ParentID != grp.ID || res.Objects[2].ParentID != grp.ID {
		t.Errorf("children must reference group ID %d", grp.ID)
	}
	if res.Objects[2].Material.Color[0] != 1 || res.Objects[2].Material.Color[1] != 0.2 {
		t.Errorf("poly object color was not applied: %+v", res.Objects[2].Material.Color)
	}
}

func TestCompileFunctionsLoopsAndLists(t *testing.T) {
	src := `
fn make_post(n) {
	let a = rad(n * 90)
	return cylinder(0.1, 1.0, segments: 6)
}

for name in ["A", "B", "C"] {
	obj name = make_post(2) {
		color: #00ff00
	}
}

if 2 > 1 {
	obj "Extra" = cube(1)
} else {
	obj "Nope" = cube(1)
}
`
	res, err := Compile(src)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if len(res.Objects) != 4 {
		t.Fatalf("want 4 objects, got %d", len(res.Objects))
	}
	if res.Objects[0].Name != "A" || res.Objects[2].Name != "C" {
		t.Errorf("string loop or function naming failed: %q %q", res.Objects[0].Name, res.Objects[2].Name)
	}
	if res.Objects[3].Name != "Extra" {
		t.Errorf("if branch failed: %q", res.Objects[3].Name)
	}
}

func TestCompileSyntaxAndRuntimeErrorsHavePositions(t *testing.T) {
	_, err := Compile("obj \"Bad\" = cube(1) {\n  extrude(face: 99, dist: 1)\n}")
	if err == nil {
		t.Fatal("expected out-of-range face error")
	}
	if !strings.Contains(err.Error(), "2:") {
		t.Fatalf("error should include line number, got %v", err)
	}

	_, err = Compile("obj \"Bad\" = cube(1) {\n  at: \"nope\"\n}")
	if err == nil || !strings.Contains(err.Error(), "must be [x, y, z]") {
		t.Fatalf("expected useful property error, got %v", err)
	}
}
