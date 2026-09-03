package main

import (
	"os"
	"testing"

	"macaron/pkg/engine"
	"macaron/pkg/mesh"
	"macaron/pkg/project"
)

func TestEditToolSaveProjectSuccess(t *testing.T) {
	tmpDir := t.TempDir()
	proj, err := project.Init(tmpDir, "editsavetest")
	if err != nil {
		t.Fatalf("failed to init project: %v", err)
	}

	ctx := &engine.Context{
		Project: proj,
		NextID:  0,
	}
	ctx.AddObject("Box", mesh.Cube(1.5))

	tool := &EditTool{}
	_ = tool.Init(ctx)

	if err := tool.OnSave(ctx); err != nil {
		t.Fatalf("OnSave failed: %v", err)
	}

	if tool.BannerTimer <= 0 || tool.BannerMsg == "" {
		t.Fatalf("expected HUD banner notification on save, got timer=%v, msg=%q", tool.BannerTimer, tool.BannerMsg)
	}

	if _, err := os.Stat(proj.MeshPath); err != nil {
		t.Fatalf("mesh.obj was not created: %v", err)
	}
}

func TestEditToolSaveRejectedWhileBusy(t *testing.T) {
	tool := &EditTool{ActiveOp: OpGrab}
	ctx := &engine.Context{}

	err := tool.saveProject(ctx)
	if err == nil {
		t.Fatalf("expected save to be rejected while operation is active")
	}
	if tool.BannerTimer <= 0 {
		t.Fatalf("expected banner notification warning user")
	}
}
