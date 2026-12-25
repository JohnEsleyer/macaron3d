package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/project"
)

func resolveTarget(arg string) (projectRoot, filePath string) {
	if arg == "" {
		arg = "."
	}
	resolved := project.ResolveDir(arg)
	if st, err := os.Stat(resolved); err == nil && !st.IsDir() {
		abs, aerr := filepath.Abs(resolved)
		if aerr != nil {
			abs = resolved
		}
		return filepath.Dir(abs), abs
	}
	if strings.HasSuffix(strings.ToLower(resolved), ".mac") {
		abs, aerr := filepath.Abs(resolved)
		if aerr != nil {
			abs = resolved
		}
		return filepath.Dir(abs), abs
	}
	p, err := project.Load(resolved)
	if err != nil {
		abs, aerr := filepath.Abs(resolved)
		if aerr != nil {
			abs = resolved
		}
		return abs, filepath.Join(abs, "scene.mac")
	}
	script := p.Manifest.Script
	if script == "" {
		script = "scene.mac"
	}
	return p.Root, filepath.Join(p.Root, script)
}

func main() {
	arg := "."
	if len(os.Args) >= 2 {
		if os.Args[1] == "-h" || os.Args[1] == "--help" {
			fmt.Println("Usage: macaron-code [file.mac | project-dir | dev]")
			return
		}
		arg = os.Args[1]
	}

	root, file := resolveTarget(arg)

	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagVsyncHint | rl.FlagMsaa4xHint | rl.FlagWindowHighdpi)
	rl.InitWindow(1160, 760, fmt.Sprintf("%s - Macaron Code", filepath.Base(file)))
	defer rl.CloseWindow()
	rl.SetExitKey(0)
	rl.SetTargetFPS(60)

	ed := NewEditor(root, file)
	defer ed.Close()

	for !rl.WindowShouldClose() {
		ed.Update(rl.GetFrameTime())

		rl.BeginDrawing()
		ed.Draw()
		rl.EndDrawing()
	}
}
