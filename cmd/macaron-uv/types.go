package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/mesh"
)

type UVStage int

const (
	StageRetopo UVStage = iota
	StageUnwrap
	StagePack
	StageSmoothing
	StageBakePrep
	StageMaterialID
	StageCount
)

func (s UVStage) String() string {
	switch s {
	case StageRetopo:
		return "1. Retopology Prep"
	case StageUnwrap:
		return "2. UV Unwrapping"
	case StagePack:
		return "3. UV Packing"
	case StageSmoothing:
		return "4. Smoothing Groups"
	case StageBakePrep:
		return "5. High-to-Low Bake Prep"
	case StageMaterialID:
		return "6. Material ID & Export"
	default:
		return "Stage"
	}
}

type UVSelectMode int

const (
	UVSelectVertex UVSelectMode = iota
	UVSelectEdge
	UVSelectFace
	UVSelectIsland
)

type UVModalOp int

const (
	UVOpNone UVModalOp = iota
	UVOpGrab
	UVOpRotate
	UVOpScale
)

func (o UVModalOp) String() string {
	switch o {
	case UVOpGrab:
		return "UVGrab"
	case UVOpRotate:
		return "UVRotate"
	case UVOpScale:
		return "UVScale"
	default:
		return "UVNone"
	}
}

type UVCanvasState struct {
	Pan            rl.Vector2
	Zoom           float32
	TexturePath    string
	Texture        rl.Texture2D
	HasTexture     bool
	PixelGridSize  int32
	ShowPixelGrid  bool
	SnapToPixels   bool
	SelectedUVs    map[[2]int]bool
	SelectedFaces  map[int]bool
	ShowCheckerMap bool
	CheckerDensity int32
}

type RetopoState struct {
	Diagnostics    mesh.MeshDiagnostics
	WeldTolerance  float32
	AutoWeldOnSave bool
}

type UnwrapState struct {
	Seams         map[[2]int]bool // Edge seams: [v1, v2] -> true
	SeamClickMode bool            // If true, clicking in 3D viewport marks/clears seams
	ShowChecker   bool
	CheckerScale  float32
	CheckerTex    rl.Texture2D
}

type PackState struct {
	TargetResolution int32 // 1024, 2048, 4096
	PaddingPixels    int32 // 2, 4, 8, 16
	AvgDensity       float32
	OverlapCount     int
}

type SmoothingState struct {
	CreaseAngle  float32
	ShowNormals  bool
	HardSeamsSet bool
}

type BakePrepState struct {
	LowPolyID    int
	HighPolyID   int
	CageDistance float32
	ShowCage     bool
	CageMesh     mesh.Data
}

type MaterialIDColor struct {
	Name  string
	Color [4]float32
}

type MaterialIDState struct {
	Palette        []MaterialIDColor
	SelectedColor  int
	FaceIDMap      map[int]int // faceIdx -> color index
	BakeResolution int32
}

type UVTool struct {
	CurrentStage UVStage
	SelectMode   UVSelectMode
	ActiveOp     UVModalOp
	Canvas       UVCanvasState
	CanvasGeom   CanvasGeom

	// Panel visibility & window management
	ShowInspector  bool
	ShowCanvas     bool
	ShowMentor     bool
	ShowStageBar   bool
	ZenSaved       bool
	SavedInspector bool
	SavedCanvas    bool
	SavedMentor    bool
	SavedStageBar  bool
	ResetCanvasPos bool // Request to re-dock the canvas to default bounds

	// Edge hover detection & picking
	HoveredEdge int

	// UV Diagnostic Checker Texture
	CheckerTex         rl.Texture2D
	HasCheckerTex      bool
	BackupTexture      rl.Texture2D
	BackupHasTexture   bool
	BackupTexturePath  string
	CheckerAttachedObj int

	// Per-stage sub-models
	Retopo     RetopoState
	Unwrap     UnwrapState
	Pack       PackState
	Smoothing  SmoothingState
	BakePrep   BakePrepState
	MaterialID MaterialIDState

	// Modal scratch
	ModalStartUV map[[2]int]rl.Vector2
	ModalCenter  rl.Vector2
	ModalGrabUV  rl.Vector2
	ModalGrabD   float32

	BannerMsg   string
	BannerTimer float32
}
