package main

import (
	"fmt"
	"os"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func main() {
	target := "."
	if len(os.Args) >= 2 {
		if os.Args[1] == "-h" || os.Args[1] == "--help" {
			fmt.Println("Usage: macaron-uv [file.mac | file.glb | file.obj | project-dir | dev]")
			return
		}
		target = os.Args[1]
	}

	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagVsyncHint | rl.FlagMsaa4xHint | rl.FlagWindowHighdpi)
	rl.InitWindow(1360, 820, "Macaron UV — Material & Pixel Texture Painter")
	defer rl.CloseWindow()
	rl.SetExitKey(0)
	rl.SetTargetFPS(60)

	app := NewUVApp(target)
	defer app.Close()

	for !rl.WindowShouldClose() {
		app.Update(rl.GetFrameTime())

		rl.BeginDrawing()
		app.Draw()
		rl.EndDrawing()
	}
}
