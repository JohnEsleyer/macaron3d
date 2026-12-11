package main

import (
	"os"
	"path/filepath"
	"strings"

	"macaron/pkg/engine"
	"macaron/pkg/project"
)

func main() {
	dir := "."
	scriptArg := ""
	editorMode := false
	liveSock := ""

	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		switch {
		case arg == "--edit" || arg == "-e":
			editorMode = true
		case arg == "--live" && i+1 < len(os.Args):
			editorMode = true
			liveSock = os.Args[i+1]
			i++
		case strings.HasSuffix(strings.ToLower(arg), ".groot.json"):
			editorMode = true
			abs, err := filepath.Abs(arg)
			if err == nil {
				scriptArg = abs
				dir = filepath.Dir(abs)
			} else {
				scriptArg = arg
				dir = filepath.Dir(arg)
			}
		case strings.HasSuffix(strings.ToLower(arg), ".mac") || strings.HasSuffix(strings.ToLower(arg), ".glb"):
			abs, err := filepath.Abs(arg)
			if err == nil {
				scriptArg = abs
				dir = filepath.Dir(abs)
			} else {
				scriptArg = arg
				dir = filepath.Dir(arg)
			}
		default:
			dir = project.ResolveDir(arg)
		}
	}

	if editorMode {
		engine.Launch(dir, &EditorTool{TargetPath: scriptArg, LiveSocket: liveSock})
		return
	}
	engine.Launch(dir, &ViewerTool{ScriptOverride: scriptArg})
}
