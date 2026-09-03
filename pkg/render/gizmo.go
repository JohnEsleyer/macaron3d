package render

import (
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
	rl "github.com/gen2brain/raylib-go/raylib"
	"macaron/pkg/camera"
)

type GizmoAxis struct {
	Name      string
	Label     string
	ViewSnap  string
	Direction rl.Vector3
	Color     [4]float32
	Pos2D     imgui.Vec2
	Hovered   bool
	IsPos     bool
}

func imColor(r, g, b, a float32) uint32 {
	return imgui.ColorConvertFloat4ToU32(imgui.NewVec4(r, g, b, a))
}

// DrawNavigationGizmo renders an interactive 3D orientation gizmo pinned to the dynamic top-right corner.
func DrawNavigationGizmo(vp *camera.Viewport) string {
	io := imgui.CurrentIO()
	displaySize := io.DisplaySize()

	gizmoSize := float32(110.0)
	posX := displaySize.X - gizmoSize - 16.0
	posY := float32(32.0)

	imgui.SetNextWindowPosV(imgui.NewVec2(posX, posY), imgui.CondAlways, imgui.NewVec2(0, 0))
	imgui.SetNextWindowSizeV(imgui.NewVec2(gizmoSize, gizmoSize), imgui.CondAlways)

	flags := imgui.WindowFlagsNoDecoration |
		imgui.WindowFlagsNoBackground |
		imgui.WindowFlagsNoMove |
		imgui.WindowFlagsNoSavedSettings |
		imgui.WindowFlagsNoFocusOnAppearing |
		imgui.WindowFlagsNoNav

	clickedSnap := ""

	if imgui.BeginV("##NavGizmoWindow", nil, flags) {
		drawList := imgui.WindowDrawList()
		winPos := imgui.WindowPos()

		centerX := winPos.X + gizmoSize*0.5
		centerY := winPos.Y + gizmoSize*0.5
		radius := float32(36.0)

		mousePos := io.MousePos()
		clicked := imgui.IsMouseClickedBool(imgui.MouseButtonLeft)

		cam := vp.Camera
		fwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
		right := rl.Vector3Normalize(rl.Vector3CrossProduct(fwd, cam.Up))
		up := rl.Vector3CrossProduct(right, fwd)

		axes := []GizmoAxis{
			{Name: "-X", Label: "", ViewSnap: "Left", Direction: rl.Vector3{X: -1}, Color: [4]float32{0.65, 0.20, 0.20, 0.70}, IsPos: false},
			{Name: "-Y", Label: "", ViewSnap: "Bottom", Direction: rl.Vector3{Y: -1}, Color: [4]float32{0.20, 0.60, 0.20, 0.70}, IsPos: false},
			{Name: "-Z", Label: "", ViewSnap: "Back", Direction: rl.Vector3{Z: -1}, Color: [4]float32{0.20, 0.35, 0.75, 0.70}, IsPos: false},
			{Name: "+X", Label: "X", ViewSnap: "Right", Direction: rl.Vector3{X: 1}, Color: [4]float32{0.95, 0.25, 0.25, 1.0}, IsPos: true},
			{Name: "+Y", Label: "Y", ViewSnap: "Top", Direction: rl.Vector3{Y: 1}, Color: [4]float32{0.30, 0.85, 0.30, 1.0}, IsPos: true},
			{Name: "+Z", Label: "Z", ViewSnap: "Front", Direction: rl.Vector3{Z: 1}, Color: [4]float32{0.25, 0.55, 0.98, 1.0}, IsPos: true},
		}

		type DepthAxis struct {
			axis  *GizmoAxis
			depth float32
		}
		var sortedAxes []DepthAxis

		for i := range axes {
			ax := &axes[i]
			projX := rl.Vector3DotProduct(ax.Direction, right)
			projY := rl.Vector3DotProduct(ax.Direction, up)
			projZ := rl.Vector3DotProduct(ax.Direction, fwd)

			ax.Pos2D = imgui.NewVec2(
				centerX+projX*radius,
				centerY-projY*radius,
			)
			sortedAxes = append(sortedAxes, DepthAxis{axis: ax, depth: projZ})
		}

		for i := 0; i < len(sortedAxes)-1; i++ {
			for j := i + 1; j < len(sortedAxes); j++ {
				if sortedAxes[i].depth > sortedAxes[j].depth {
					sortedAxes[i], sortedAxes[j] = sortedAxes[j], sortedAxes[i]
				}
			}
		}

		centerVec := imgui.NewVec2(centerX, centerY)
		drawList.AddCircleFilledV(centerVec, radius+12, imColor(0.12, 0.14, 0.18, 0.75), 32)
		drawList.AddCircleV(centerVec, radius+12, imColor(0.35, 0.38, 0.45, 0.80), 32, 1.5)

		for _, item := range sortedAxes {
			ax := item.axis
			dx := mousePos.X - ax.Pos2D.X
			dy := mousePos.Y - ax.Pos2D.Y
			dist := float32(math.Sqrt(float64(dx*dx + dy*dy)))
			ax.Hovered = dist <= 12.0

			lineCol := imColor(ax.Color[0], ax.Color[1], ax.Color[2], ax.Color[3]*0.60)
			if ax.Hovered {
				lineCol = imColor(ax.Color[0], ax.Color[1], ax.Color[2], 1.0)
			}
			drawList.AddLineArgs(centerVec, ax.Pos2D, lineCol, 2.5)

			bRadius := float32(6.5)
			if ax.IsPos {
				bRadius = 9.0
			}

			bubbleCol := imColor(ax.Color[0], ax.Color[1], ax.Color[2], ax.Color[3])
			if ax.Hovered {
				bRadius += 3.0
				drawList.AddCircleFilledV(ax.Pos2D, bRadius+3, imColor(ax.Color[0], ax.Color[1], ax.Color[2], 0.35), 24)
				if clicked {
					clickedSnap = ax.ViewSnap
				}
			}

			drawList.AddCircleFilledV(ax.Pos2D, bRadius, bubbleCol, 24)
			drawList.AddCircleV(ax.Pos2D, bRadius, imColor(0.08, 0.09, 0.11, 0.95), 24, 1.2)

			if ax.Label != "" {
				drawList.AddTextVec2(imgui.NewVec2(ax.Pos2D.X-3.5, ax.Pos2D.Y-6.0), imColor(1, 1, 1, 1), ax.Label)
			}
		}
	}
	imgui.End()

	return clickedSnap
}
