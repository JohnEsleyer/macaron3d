package main

import (
	"time"

	"macaron/pkg/engine"
)

// ViewerTool is the lean, live-preview front end for compiled .mac scenes.
// It never edits geometry; the script is the single source of truth.
type ViewerTool struct {
	ScriptOverride string
	ScriptPath     string

	// Live file watch / compile state.
	LastModTime  time.Time
	LastSize     int64
	PollTimer    float32
	CompileError string
	CompileCount int
	LastBuildMs  float64
	SceneName    string

	// Viewer panels. All can be hidden for a clean zen viewport.
	ShowOutliner  bool
	ShowInspector bool
	ShowCodeRef   bool
	ZenSaved      bool
	SavedOutliner bool
	SavedInsp     bool
	SavedCodeRef  bool

	ShowIndexProbe bool
	ShowNormals    bool
	ShadingIdx     int

	HoveredEdge int
	HoveredVert int

	// Skeleton and animation playback state.
	ShowBones     bool
	ActiveAnimIdx int // -1 = Bind Pose
	Playing       bool
	AnimTime      float32
	PlaybackSpeed float32
	LoopAnim      bool
	SelectedRig   int
	SelectedBone  int

	BannerMsg   string
	BannerTimer float32
}

func (v *ViewerTool) Name() string        { return "Macaron View" }
func (v *ViewerTool) Description() string { return "Live-preview viewer for programmatic 3D scenes" }

func (v *ViewerTool) Shortcuts() []engine.ShortcutHelp {
	return []engine.ShortcutHelp{
		{Key: "F5", Description: "Force reload the .mac scene"},
		{Key: "Z", Description: "Cycle shading (Shaded / Wireframe / X-Ray)"},
		{Key: "I", Description: "Toggle face/edge/vertex index probe"},
		{Key: "N", Description: "Toggle vertex normal rays"},
		{Key: "G", Description: "Toggle viewport grid"},
		{Key: "F", Description: "Focus camera on the selected object"},
		{Key: "B", Description: "Toggle skeleton bones overlay"},
		{Key: "Space", Description: "Play / Pause active animation"},
		{Key: "[ / ]", Description: "Cycle animation clips"},
		{Key: "Tab", Description: "Toggle Zen mode (hide or show panels)"},
		{Key: "Ctrl + S", Description: "Export the scene to the manifest mesh path"},
		{Key: "LMB (Viewport)", Description: "Select an object to inspect"},
	}
}
