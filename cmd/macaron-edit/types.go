package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/mesh"
)

type SelectMode int

const (
	ModeObject SelectMode = iota
	ModeVertex
	ModeEdge
	ModeFace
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

type AxisLock int

const (
	AxisNone AxisLock = iota
	AxisX
	AxisY
	AxisZ
)

type EditTool struct {
	Mode     SelectMode
	ViewMode ViewMode

	ShowTopBar     bool
	ShowOutliner   bool
	ShowInspector  bool
	ShowModifiers  bool
	ShowReferences bool

	OutlinerSearch string
	ManualRefPath  string
	ManualRefPlane int32

	HoveredVert int
	HoveredEdge int
	HoveredFace int
	HoveredObj  int

	SelectedObjects map[int]bool
	SelectedVerts   map[int]bool
	SelectedEdges   map[int]bool
	SelectedFaces   map[int]bool

	IsDraggingBox  bool
	DragStartPos   rl.Vector2
	DragCurrentPos rl.Vector2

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

	KnifeVert1    int
	KnifeVert2    int
	LoopCutLines  [][2]rl.Vector3
	PolyDrawPoints []rl.Vector3
	PolyDrawPlaneY float32

	ShowAxisUnits bool

	BannerMsg   string
	BannerTimer float32
}
