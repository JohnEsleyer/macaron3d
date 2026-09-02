package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type GizmoAxis struct {
	Name      string
	ViewSnap  string
	Direction rl.Vector3
	Color     rl.Color
	Pos2D     rl.Vector2
	Hovered   bool
}

func DrawNavigationGizmo(cam rl.Camera3D, screenW, screenH float32) string {
	centerX := screenW - 65
	centerY := float32(65)
	radius := float32(40)

	mousePos := rl.GetMousePosition()
	clicked := rl.IsMouseButtonPressed(rl.MouseButtonLeft)

	fwd := rl.Vector3Normalize(rl.Vector3Subtract(cam.Target, cam.Position))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(fwd, cam.Up))
	up := rl.Vector3CrossProduct(right, fwd)

	axes := []GizmoAxis{
		{Name: "-X", ViewSnap: "Left", Direction: rl.Vector3{X: -1}, Color: rl.NewColor(160, 40, 40, 160)},
		{Name: "-Y", ViewSnap: "Bottom", Direction: rl.Vector3{Y: -1}, Color: rl.NewColor(40, 140, 40, 160)},
		{Name: "-Z", ViewSnap: "Back", Direction: rl.Vector3{Z: -1}, Color: rl.NewColor(40, 80, 180, 160)},
		{Name: "+X", ViewSnap: "Right", Direction: rl.Vector3{X: 1}, Color: rl.NewColor(235, 60, 60, 255)},
		{Name: "+Y", ViewSnap: "Top", Direction: rl.Vector3{Y: 1}, Color: rl.NewColor(70, 215, 70, 255)},
		{Name: "+Z", ViewSnap: "Front", Direction: rl.Vector3{Z: 1}, Color: rl.NewColor(60, 130, 250, 255)},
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

		ax.Pos2D = rl.Vector2{
			X: centerX + projX*radius,
			Y: centerY - projY*radius,
		}
		sortedAxes = append(sortedAxes, DepthAxis{axis: ax, depth: projZ})
	}

	for i := 0; i < len(sortedAxes)-1; i++ {
		for j := i + 1; j < len(sortedAxes); j++ {
			if sortedAxes[i].depth > sortedAxes[j].depth {
				sortedAxes[i], sortedAxes[j] = sortedAxes[j], sortedAxes[i]
			}
		}
	}

	rl.DrawCircle(int32(centerX), int32(centerY), radius+12, rl.NewColor(24, 26, 32, 160))
	rl.DrawCircleLines(int32(centerX), int32(centerY), radius+12, rl.NewColor(70, 75, 85, 200))

	clickedSnap := ""

	for _, item := range sortedAxes {
		ax := item.axis
		dist := rl.Vector2Distance(mousePos, ax.Pos2D)
		ax.Hovered = dist <= 9.0

		lineCol := ax.Color
		lineCol.A = uint8(math.Max(40, float64(ax.Color.A)/2))
		if ax.Hovered {
			lineCol.A = 255
		}
		rl.DrawLineEx(rl.Vector2{X: centerX, Y: centerY}, ax.Pos2D, 2.2, lineCol)

		bRadius := float32(7.5)
		bubbleCol := ax.Color
		if ax.Hovered {
			bRadius = 12.0
			bubbleCol = rl.NewColor(ax.Color.R, ax.Color.G, ax.Color.B, 255)
			rl.DrawCircle(int32(ax.Pos2D.X), int32(ax.Pos2D.Y), bRadius+6, rl.NewColor(ax.Color.R, ax.Color.G, ax.Color.B, 50))
			if clicked {
				clickedSnap = ax.ViewSnap
			}
		}
		rl.DrawCircle(int32(ax.Pos2D.X), int32(ax.Pos2D.Y), bRadius, bubbleCol)
		rl.DrawCircleLines(int32(ax.Pos2D.X), int32(ax.Pos2D.Y), bRadius, rl.NewColor(15, 15, 18, 220))

		if bRadius >= 7.5 {
			rl.DrawText(ax.Name, int32(ax.Pos2D.X)-4, int32(ax.Pos2D.Y)-4, 9, rl.NewColor(10, 12, 16, 255))
		}
	}

	return clickedSnap
}
