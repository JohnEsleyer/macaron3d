package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/mesh"
)

type SelectMode int

const (
	ModeObject SelectMode = iota // 0
	ModeVertex                   // 1
	ModeEdge                     // 2
	ModeFace                     // 3
)

type ViewMode int

const (
	ViewEdit ViewMode = iota
	ViewWireframe
	ViewObject
	ViewXRay
)

type ModalOp int

const (
	OpNone ModalOp = iota
	OpGrab
	OpRotate
	OpScale
	OpExtrude
	OpInset
	OpKnife
	OpLoopCut
	OpPolyDraw
)

func (o ModalOp) String() string {
	switch o {
	case OpGrab:
		return "Grab"
	case OpRotate:
		return "Rotate"
	case OpScale:
		return "Scale"
	case OpExtrude:
		return "Extrude"
	case OpInset:
		return "Inset"
	case OpKnife:
		return "Knife"
	case OpLoopCut:
		return "LoopCut"
	case OpPolyDraw:
		return "PolyDraw"
	default:
		return "None"
	}
}

type AxisLock int

const (
	AxisNone AxisLock = iota
	AxisX
	AxisY
	AxisZ
)

type SnapType int

const (
	SnapNone SnapType = iota
	SnapVertex
	SnapEdgeMidpoint
	SnapEdgePercent
)

type KnifePoint struct {
	PosWorld rl.Vector3
	FaceIdx  int
	VertIdx  int
}

// KnifeConfig stores configurable toggles for Knife operation
type KnifeConfig struct {
	SingleFaceOnly   bool    // Only cut the hovered/interacted face (do not loop)
	CutThrough       bool    // Slices occluded backfaces (like bandsaw)
	SnapVertices     bool    // Magnetic vertex snap
	SnapMidpoints    bool    // 50% midpoint snap
	SnapIncrements   bool    // 25%, 50%, 75% edge increments
	AngleConstraint  bool    // 15° / 45° / 90° angle lock
	AllowLaserSlice  bool    // Click & drag plane bisect
	SnapRadiusPixels float32 // Screen space snap radius
}

// PolyDrawConfig stores configurable options for PolyDraw
type PolyDrawConfig struct {
	SnapToGrid      bool
	GridStep        float32
	SnapToSurface   bool
	AutoExtrude     bool
	ExtrudeDistance float32
}

// LoopCutConfig stores the interactive multi-cut settings for Loop Cut.
type LoopCutConfig struct {
	NumCuts int32   // Parallel cuts per commit (1..16, wheel-adjustable)
	Slide   float32 // Offset along the cut direction (-0.9..0.9)
}

type EditTool struct {
	Mode     SelectMode
	ViewMode ViewMode

	ShowTopBar       bool
	ShowOutliner     bool
	ShowInspector    bool
	ShowModifiers    bool
	ShowImagePlanes  bool
	ShowToolSettings bool

	OutlinerSearch string

	HoveredVert int
	HoveredEdge int
	HoveredFace int
	HoveredObj  int

	SelectedObjects map[int]bool
	SelectedVerts   map[int]bool
	SelectedEdges   map[int]bool
	SelectedFaces   map[int]bool

	IsDraggingBox     bool
	PotentialBoxSelect bool
	DragStartPos      rl.Vector2
	DragCurrentPos    rl.Vector2

	ActiveOp        ModalOp
	ActiveAxis      AxisLock
	InitialMouse    rl.Vector2
	AccumDelta      rl.Vector2
	ModalCenter     rl.Vector3
	OriginalVerts   []mesh.Vertex
	OriginalFaces   []mesh.Face
	OriginalEdges   []mesh.Edge
	OriginalObjPos  map[int]rl.Vector3
	OriginalObjRot  map[int]rl.Vector3
	OriginalObjScal map[int]rl.Vector3

	// Knife State & Config
	Knife KnifeConfig

	KnifeChain       []KnifePoint
	KnifeCurPos      rl.Vector3
	KnifeSnapType    SnapType
	KnifeSnapInfo    string
	KnifeSnapPercent float32
	KnifeIsLaserDrag bool
	KnifeLaserStart  rl.Vector2
	KnifeLaserEnd    rl.Vector2

	// PolyDraw State & Config
	PolyDraw       PolyDrawConfig
	PolyDrawPoints []rl.Vector3

	LoopCutLines [][2]rl.Vector3

	// Loop Cut modal state & configuration
	LoopCut       LoopCutConfig
	ShowLoopCutPanel bool
	HoveredLoopEdge  int

	BannerMsg   string
	BannerTimer float32
}
