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

	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		switch {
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

	engine.Launch(dir, &ViewerTool{ScriptOverride: scriptArg})
}
