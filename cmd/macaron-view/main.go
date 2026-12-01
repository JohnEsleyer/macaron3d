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
	if len(os.Args) > 1 {
		arg := os.Args[1]
		if strings.HasSuffix(strings.ToLower(arg), ".mac") {
			abs, err := filepath.Abs(arg)
			if err == nil {
				scriptArg = abs
				dir = filepath.Dir(abs)
			} else {
				scriptArg = arg
				dir = filepath.Dir(arg)
			}
		} else {
			dir = project.ResolveDir(arg)
		}
	}
	engine.Launch(dir, &ViewerTool{ScriptOverride: scriptArg})
}
