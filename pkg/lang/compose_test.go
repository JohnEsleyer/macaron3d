package lang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComponentRelativeCoordinatesAndReplace(t *testing.T) {
	src := `
component Wheel(radius = 0.4, width = 0.2, rim_color = #cccccc) {
    child "Tire" = cylinder(radius, width, segments: 12) {
        rot: [0, 0, 90]
    }
    child "Rim" = cylinder(radius * 0.5, width + 0.02, segments: 8) {
        rot: [0, 0, 90]
        color: rim_color
    }
    slot "hubcap" {
        at: [0.1, 0, 0]
        child "DefaultCap" = sphere(0.08, rings: 4, segments: 6) {}
    }
}

component StarCap(color = #ffd84d) {
    child "Star" = cone(0.09, 0.05, segments: 5) {
        color: color
    }
}

component Car(wheel_type = Wheel, wheel_r = 0.45) {
    child "Body" = box(1.8, 0.5, 3.2) {
        at: [0, 0.6, 0]
    }
    obj "FL" = wheel_type(radius: wheel_r) {
        at: [-0.95, wheel_r, 1.1]
    }
    obj "FR" = wheel_type(radius: wheel_r, rim_color: #3be8ff) {
        at: [0.95, wheel_r, 1.1]
    }
    slot "roof" {
        at: [0, 0.9, 0]
        child "DefaultCabin" = box(1.2, 0.5, 1.2) {}
    }
}

let custom_car = Car(wheel_r: 0.5)

obj "HeroCar" = custom_car {
    at: [5, 0, -2]
    replace "roof" = box(1.4, 0.25, 1.6) {
        at: [0, 0.125, 0]
        color: #ff4400
    }
    replace "FL.hubcap" = StarCap(color: #00ffcc)
    replace "FR.hubcap" {}
}
`
	res, err := Compile(src)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	byName := make(map[string]int)
	for i := range res.Objects {
		byName[res.Objects[i].Name] = i
	}
	if _, ok := byName["DefaultCabin"]; ok {
		t.Fatal("DefaultCabin should have been removed by replace \"roof\"")
	}
	if _, ok := byName["Star"]; !ok {
		t.Fatal("Star from replaced FL.hubcap should exist")
	}
	if _, ok := byName["HeroCar"]; !ok {
		t.Fatal("root HeroCar object missing")
	}
	hero := res.Objects[byName["HeroCar"]]
	if hero.Position.X != 5 || hero.Position.Z != -2 {
		t.Fatalf("unexpected HeroCar transform: %+v", hero.Position)
	}
	// Verify Star inherits relative coordinates through hubcap -> FL -> HeroCar.
	star := res.Objects[byName["Star"]]
	worldPos := star.TransformPointWorld(star.Mesh.Vertices[0].Position, res.Objects)
	if worldPos.X > 4.5 || worldPos.X < 3.8 {
		t.Fatalf("expected Star world X near 4.15 (HeroCar 5 + FL -0.95 + hubcap 0.1), got %v", worldPos)
	}
	// Ensure no duplicate DefaultCap objects survived both replaces.
	for _, o := range res.Objects {
		if o.Name == "DefaultCap" {
			t.Fatalf("DefaultCap should have been replaced/cleared on both wheels")
		}
	}
}

func TestMultiFileImportsAndDependencies(t *testing.T) {
	dir := t.TempDir()
	matsDir := filepath.Join(dir, "mats")
	partsDir := filepath.Join(dir, "parts")
	if err := os.MkdirAll(matsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(partsDir, 0755); err != nil {
		t.Fatal(err)
	}

	paletteSrc := `
mat steel {
    color: #b0c0d0
    metallic: 0.85
}
let unit = 1.0
`
	if err := os.WriteFile(filepath.Join(matsDir, "palette.mac"), []byte(paletteSrc), 0644); err != nil {
		t.Fatal(err)
	}

	bladeSrc := `
import "../mats/palette.mac"

component Blade(len = 1.5) {
    child "Edge" = box(0.1, len, 0.03) {
        at: [0, len / 2, 0]
        material: steel
    }
}

obj "DefaultBlade" = Blade(len: unit) {}
`
	if err := os.WriteFile(filepath.Join(partsDir, "blade.mac"), []byte(bladeSrc), 0644); err != nil {
		t.Fatal(err)
	}

	mainSrc := `
import "mats/palette.mac"
import "parts/blade.mac" as blade

obj "SwordA" = blade.Blade(len: 2.0) {
    at: [-1, 0, 0]
}

obj "SwordB" = blade {
    at: [1, 0, 0]
}
`
	mainPath := filepath.Join(dir, "scene.mac")
	if err := os.WriteFile(mainPath, []byte(mainSrc), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := CompileFile(mainPath)
	if err != nil {
		t.Fatalf("CompileFile failed: %v", err)
	}
	if len(res.Dependencies) != 2 {
		t.Fatalf("expected 2 dependencies (blade.mac, palette.mac), got %v", res.Dependencies)
	}
	hasSwordA, hasSwordB, hasEdge, hasDefault := false, false, false, false
	for _, o := range res.Objects {
		switch o.Name {
		case "SwordA":
			hasSwordA = true
		case "SwordB":
			hasSwordB = true
		case "Edge":
			hasEdge = true
		case "DefaultBlade":
			hasDefault = true
		}
	}
	if !hasSwordA || !hasSwordB || !hasEdge || !hasDefault {
		t.Fatalf("missing expected composed objects: A=%v B=%v Edge=%v Default=%v", hasSwordA, hasSwordB, hasEdge, hasDefault)
	}
}

func TestCircularImportDetected(t *testing.T) {
	dir := t.TempDir()
	aPath := filepath.Join(dir, "a.mac")
	bPath := filepath.Join(dir, "b.mac")
	if err := os.WriteFile(aPath, []byte(`import "b.mac"`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bPath, []byte(`import "a.mac"`), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := CompileFile(aPath)
	if err == nil || !strings.Contains(err.Error(), "circular import") {
		t.Fatalf("expected circular import error, got %v", err)
	}
}

func TestReplaceNamedNonSlotChild(t *testing.T) {
	src := `
component Lamp() {
    child "Base" = cylinder(0.3, 0.1, segments: 10) { at: [0, 0.05, 0] }
    child "Shade" = cone(0.4, 0.5, segments: 10) { at: [0, 1.0, 0] }
}

obj "DeskLamp" = Lamp() {
    replace "Shade" = sphere(0.25, rings: 8, segments: 12) {
        color: #ffee88
    }
}
`
	res, err := Compile(src)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	shadeCount := 0
	for _, o := range res.Objects {
		if o.Name == "Shade" {
			shadeCount++
			if len(o.Mesh.Vertices) > 0 && o.Material.Color[2] < 0.5 {
				t.Fatalf("replacement Shade did not keep color: %+v", o.Material.Color)
			}
		}
	}
	// Anchor (empty) + replacement sphere child.
	if shadeCount != 2 {
		t.Fatalf("expected anchor + replacement named Shade, got %d", shadeCount)
	}
}

func TestComponentAttachesToSceneRig(t *testing.T) {
	src := `
rig "BodyRig" {
    bone "Root" {
        head: [0, 0, 0]
        tail: [0, 1, 0]
    }
}

component Limb() {
    child "Arm" = box(0.2, 0.8, 0.2) {
        at: [0, 0.4, 0]
        rig: BodyRig
        attach(bone: "Root")
    }
}

obj "Hero" = Limb() {}
`
	res, err := Compile(src)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if len(res.Rigs) != 1 {
		t.Fatalf("expected one scene rig, got %d", len(res.Rigs))
	}
	found := false
	for _, o := range res.Objects {
		if o.Name == "Arm" {
			found = true
			if o.RigName != "BodyRig" || o.AttachedBone != "Root" {
				t.Fatalf("expected Arm attached to BodyRig.Root, got rig=%q bone=%q", o.RigName, o.AttachedBone)
			}
		}
	}
	if !found {
		t.Fatal("missing composed Arm object")
	}
}
