package render

import (
	"math"

	"macaron/pkg/mesh"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// DrawTransformAxes3D draws world-space X (red), Y (green), Z (blue) arrows at obj's origin.
// axisLock: -1 none, 0 X, 1 Y, 2 Z.
func DrawTransformAxes3D(obj *mesh.Object, objects []mesh.Object, axisLock int) {
	if obj == nil {
		return
	}
	world := obj.GetWorldMatrix(objects)
	origin := rl.Vector3{X: world.M12, Y: world.M13, Z: world.M14}
	lenAxis := float32(1.35)

	colX := rl.NewColor(240, 70, 70, 255)
	colY := rl.NewColor(70, 220, 90, 255)
	colZ := rl.NewColor(70, 140, 255, 255)
	if axisLock == 0 {
		colX = rl.NewColor(255, 230, 60, 255)
	} else if axisLock == 1 {
		colY = rl.NewColor(255, 230, 60, 255)
	} else if axisLock == 2 {
		colZ = rl.NewColor(255, 230, 60, 255)
	}

	px := rl.Vector3Add(origin, rl.Vector3{X: lenAxis})
	py := rl.Vector3Add(origin, rl.Vector3{Y: lenAxis})
	pz := rl.Vector3Add(origin, rl.Vector3{Z: lenAxis})

	rl.DrawLine3D(origin, px, colX)
	rl.DrawSphere(px, 0.06, colX)
	rl.DrawLine3D(origin, py, colY)
	rl.DrawSphere(py, 0.06, colY)
	rl.DrawLine3D(origin, pz, colZ)
	rl.DrawSphere(pz, 0.06, colZ)
}

// DrawCameraFrustum renders a wireframe preview of a Groot Camera3D in world space.
func DrawCameraFrustum(pos, target rl.Vector3, fovDeg, aspect, nearD, farD float32, col rl.Color) {
	fwd := rl.Vector3Normalize(rl.Vector3Subtract(target, pos))
	if rl.Vector3Length(fwd) < 1e-5 {
		fwd = rl.Vector3{Z: -1}
	}
	upRef := rl.Vector3{Y: 1}
	if math.Abs(float64(rl.Vector3DotProduct(fwd, upRef))) > 0.99 {
		upRef = rl.Vector3{Z: 1}
	}
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(fwd, upRef))
	up := rl.Vector3CrossProduct(right, fwd)

	if fovDeg <= 1 || fovDeg >= 179 {
		fovDeg = 45
	}
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	tanHalf := float32(math.Tan(float64(fovDeg*rl.Deg2rad) * 0.5))

	corners := func(d float32) [4]rl.Vector3 {
		h := d * tanHalf
		w := h * aspect
		c := rl.Vector3Add(pos, rl.Vector3Scale(fwd, d))
		return [4]rl.Vector3{
			rl.Vector3Add(c, rl.Vector3Add(rl.Vector3Scale(right, -w), rl.Vector3Scale(up, h))),
			rl.Vector3Add(c, rl.Vector3Add(rl.Vector3Scale(right, w), rl.Vector3Scale(up, h))),
			rl.Vector3Add(c, rl.Vector3Add(rl.Vector3Scale(right, w), rl.Vector3Scale(up, -h))),
			rl.Vector3Add(c, rl.Vector3Add(rl.Vector3Scale(right, -w), rl.Vector3Scale(up, -h))),
		}
	}

	n := corners(nearD)
	f := corners(farD)
	for i := 0; i < 4; i++ {
		next := (i + 1) % 4
		rl.DrawLine3D(n[i], n[next], col)
		rl.DrawLine3D(f[i], f[next], col)
		rl.DrawLine3D(n[i], f[i], col)
		rl.DrawLine3D(pos, n[i], col)
	}
	rl.DrawSphere(pos, 0.12, col)
}

// DrawDirectionalLightGizmo draws a sun indicator showing Groot's directional light vector.
func DrawDirectionalLightGizmo(anchor, dir rl.Vector3, lightCol [4]float32) {
	nd := rl.Vector3Normalize(dir)
	if rl.Vector3Length(nd) < 1e-5 {
		nd = rl.Vector3Normalize(rl.Vector3{X: 0.3, Y: -1, Z: 0.5})
	}
	col := rl.NewColor(
		uint8(math.Min(255, math.Max(0, float64(lightCol[0]*255)))),
		uint8(math.Min(255, math.Max(0, float64(lightCol[1]*255)))),
		uint8(math.Min(255, math.Max(0, float64(lightCol[2]*255)))),
		255,
	)
	tip := rl.Vector3Add(anchor, rl.Vector3Scale(nd, 1.8))
	rl.DrawSphere(anchor, 0.18, col)
	rl.DrawLine3D(anchor, tip, col)
	rl.DrawSphere(tip, 0.08, col)
}
