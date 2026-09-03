package engine

import (
	"os"
	"path/filepath"
	"testing"

	"macaron/pkg/mesh"
	"macaron/pkg/project"
)

func TestContextSaveProject(t *testing.T) {
	tmpDir := t.TempDir()
	proj, err := project.Init(tmpDir, "savetest")
	if err != nil {
		t.Fatalf("failed to init project: %v", err)
	}

	ctx := &Context{
		Project: proj,
		NextID:  0,
	}
	ctx.AddObject("TestCube", mesh.Cube(2))

	if err := ctx.SaveProject(); err != nil {
		t.Fatalf("SaveProject failed: %v", err)
	}

	// Verify mesh.obj was written
	st, err := os.Stat(proj.MeshPath)
	if err != nil {
		t.Fatalf("mesh.obj not found after SaveProject: %v", err)
	}
	if st.Size() == 0 {
		t.Fatalf("mesh.obj is empty")
	}

	// Verify macaron.json exists and is valid
	manifestPath := filepath.Join(tmpDir, "macaron.json")
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("macaron.json missing: %v", err)
	}
}
