package project

// Manifest material assignments must round-trip losslessly so textures
// painted in one tool resolve in every other tool.

import (
	"encoding/json"
	"testing"
)

func TestMaterialManifestRoundTrip(t *testing.T) {
	m := DefaultManifest("hero")
	m.Materials = map[string]MaterialEntry{
		"Body": {
			Texture: "textures/ps1_texture.png",
			Color:   [4]float32{1, 1, 1, 1},
			Opacity: 1.0,
		},
		"RefFront": {
			Texture:     "references/front.png",
			Opacity:     0.8,
			DoubleSided: true,
		},
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back Manifest
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Materials["Body"].Texture != "textures/ps1_texture.png" {
		t.Errorf("Body texture lost: %+v", back.Materials["Body"])
	}
	if !back.Materials["RefFront"].DoubleSided || back.Materials["RefFront"].Opacity != 0.8 {
		t.Errorf("RefFront entry lost: %+v", back.Materials["RefFront"])
	}
	// Old manifests without "materials" must still parse.
	var legacy Manifest
	if err := json.Unmarshal([]byte(`{"name":"old","version":"0.1.0","mesh":"mesh.obj"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if len(legacy.Materials) != 0 {
		t.Errorf("legacy manifest must yield empty materials, got %v", legacy.Materials)
	}
}
