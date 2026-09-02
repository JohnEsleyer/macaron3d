package main

import (
	"os"

	"macaron/pkg/engine"
	"macaron/pkg/project"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = project.ResolveDir(os.Args[1])
	}
	engine.Launch(dir, &EditTool{})
}
