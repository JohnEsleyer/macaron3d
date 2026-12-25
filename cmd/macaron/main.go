package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"macaron/pkg/io"
	"macaron/pkg/lang"
	"macaron/pkg/mesh"
	"macaron/pkg/project"
)

func usage() {
	fmt.Print(`macaron — programmatic 3D creation engine

Usage:
  macaron init <name>              Create a new project (macaron.json + scene.mac)
  macaron check [file|dir|dev]     Validate a .mac scene and print mesh statistics
  macaron build [file|dir|dev]     Compile a .mac scene to OBJ, GLB, or glTF
  macaron watch [file|dir|dev]     Rebuild automatically whenever the scene or any imported file changes
  macaron view  [file|dir|dev]     Launch the live-preview viewer (macaron-view)
  macaron code  [file|dir|dev]     Launch the custom .mac code editor (macaron-code)
  macaron uv    [file|dir|dev]     Launch the UV, material & texture paint tool (macaron-uv)
  macaron status [path|dev]        Show project manifest and script information
  macaron doctor [path|dev]        Validate project layout
  macaron dev                      Show status for the playground/ project

Build options:
  macaron build scene.mac -o out.obj
  macaron build . --glb          Export a game-ready .glb
  macaron build . --gltf         Export an embedded .gltf
  macaron watch . --glb -o ../my_game/assets/hero.glb

Watch options:
  macaron watch <scene> [--glb|--gltf|--obj] [-o output]

Examples:
  macaron init watchtower
  cd watchtower && code scene.mac
  macaron-view .
  macaron check .
  macaron build .
`)
}

func resolveScriptAndProject(arg string) (string, *project.Project) {
	if arg == "" {
		arg = "."
	}
	resolved := project.ResolveDir(arg)
	if st, err := os.Stat(resolved); err == nil && !st.IsDir() {
		dir := filepath.Dir(resolved)
		p, perr := project.Load(dir)
		if perr != nil {
			m := project.DefaultManifest(filepath.Base(dir))
			p = &project.Project{Root: dir, Manifest: m, MeshPath: filepath.Join(dir, m.Mesh)}
		}
		return resolved, p
	}

	p, perr := project.Load(resolved)
	if perr != nil {
		m := project.DefaultManifest(filepath.Base(resolved))
		p = &project.Project{Root: resolved, Manifest: m, MeshPath: filepath.Join(resolved, m.Mesh)}
	}
	scriptName := p.Manifest.Script
	if scriptName == "" {
		scriptName = "scene.mac"
	}
	return filepath.Join(p.Root, scriptName), p
}

func compileScript(path string) (*lang.SceneResult, error) {
	res, err := lang.CompileFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return res, nil
}

func stats(res *lang.SceneResult) (verts, faces int) {
	for _, o := range res.Objects {
		verts += len(o.Mesh.Vertices)
		faces += len(o.Mesh.Faces)
	}
	return verts, faces
}

// exportCompiledScene writes a compiled scene to outPath, selecting the
// exporter from the output file extension. Shared by `build` and `watch`.
func exportCompiledScene(outPath string, res *lang.SceneResult, assetRoot string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	switch strings.ToLower(filepath.Ext(outPath)) {
	case ".glb":
		return io.ExportGLB(outPath, res.Objects, res.Rigs, res.Anims, assetRoot)
	case ".gltf":
		return io.ExportGLTF(outPath, res.Objects, res.Rigs, res.Anims, assetRoot)
	default:
		return io.ExportOBJ(outPath, res.Objects)
	}
}

type watchFileStat struct {
	mod    time.Time
	size   int64
	exists bool
}

func statWatchFile(path string) watchFileStat {
	st, err := os.Stat(path)
	if err != nil {
		return watchFileStat{}
	}
	return watchFileStat{mod: st.ModTime(), size: st.Size(), exists: true}
}

// runWatchLoop polls the scene script and every transitively imported file for
// changes, re-exporting on save. It deliberately mirrors macaron-view's
// lightweight 150ms os.Stat polling so it stays dependency-free and works on
// every platform.
func runWatchLoop(scriptPath string, proj *project.Project, outPath string) {
	var scriptStat watchFileStat
	trackedDeps := []string{}
	depStats := make(map[string]watchFileStat)
	fmt.Printf("Watching %s -> %s (Ctrl+C to stop)\n", scriptPath, outPath)

	for {
		curScript := statWatchFile(scriptPath)
		changed := curScript != scriptStat
		if !changed {
			for _, dep := range trackedDeps {
				cur := statWatchFile(dep)
				if prev, ok := depStats[dep]; !ok || prev != cur {
					changed = true
					break
				}
			}
		}

		if changed {
			scriptStat = curScript
			for _, dep := range trackedDeps {
				depStats[dep] = statWatchFile(dep)
			}
			if curScript.exists {
				start := time.Now()
				res, cerr := compileScript(scriptPath)
				if cerr != nil {
					fmt.Fprintf(os.Stderr, "[watch] compile error: %v\n", cerr)
				} else if eerr := exportCompiledScene(outPath, res, proj.Root); eerr != nil {
					fmt.Fprintf(os.Stderr, "[watch] export error: %v\n", eerr)
				} else {
					verts, faces := stats(res)
					fmt.Printf("[watch] built %s (%d objs, %d verts, %d faces) in %.1fms\n",
						outPath, len(res.Objects), verts, faces, float64(time.Since(start).Microseconds())/1000.0)
					trackedDeps = res.Dependencies
					depStats = make(map[string]watchFileStat, len(trackedDeps))
					for _, dep := range trackedDeps {
						depStats[dep] = statWatchFile(dep)
					}
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func launchSibling(name string, args []string) error {
	if exe, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(sibling); err == nil {
			name = sibling
		}
	}
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func launchViewer(args []string) error {
	return launchSibling("macaron-view", args)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "init":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "missing project name: macaron init <name>")
			os.Exit(1)
		}
		name := os.Args[2]
		dir := name
		if name == "." || name == "./" {
			cwd, err := os.Getwd()
			if err == nil {
				dir = cwd
				name = filepath.Base(cwd)
			}
		} else if filepath.IsAbs(name) || filepath.Ext(name) != "" || strings.ContainsRune(name, filepath.Separator) {
			dir = name
			name = filepath.Base(filepath.Clean(name))
		}
		p, err := project.Init(dir, name)
		if err != nil {
			fmt.Fprintln(os.Stderr, "init failed:", err)
			os.Exit(1)
		}
		fmt.Printf("Created Macaron project at %s\n", p.Root)
		fmt.Println("  macaron.json")
		fmt.Println("  scene.mac       (edit this in VS Code)")
		fmt.Println("  textures/  references/  .macaron/")
		fmt.Printf("\nNext:\n  code %s\n  macaron-view %s\n", filepath.Join(dir, "scene.mac"), dir)

	case "check":
		target := "."
		if len(os.Args) >= 3 {
			target = os.Args[2]
		}
		scriptPath, _ := resolveScriptAndProject(target)
		res, err := compileScript(scriptPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		verts, faces := stats(res)
		totalBones := 0
		for _, r := range res.Rigs {
			totalBones += len(r.Bones)
			for _, issue := range r.Validate() {
				fmt.Fprintln(os.Stderr, "warning:", issue)
			}
		}
		for _, issue := range mesh.ValidateRigBindings(res.Objects, res.Rigs) {
			fmt.Fprintln(os.Stderr, "warning:", issue)
		}
		fmt.Printf("OK %s — scene %q: %d objects, %d verts, %d faces, %d rigs (%d bones), %d anims\n",
			scriptPath, res.SceneName, len(res.Objects), verts, faces, len(res.Rigs), totalBones, len(res.Anims))

	case "build":
		target := "."
		outOverride := ""
		formatOverride := ""
		for i := 2; i < len(os.Args); i++ {
			switch os.Args[i] {
			case "-o", "--output":
				if i+1 >= len(os.Args) {
					fmt.Fprintln(os.Stderr, "missing path after", os.Args[i])
					os.Exit(1)
				}
				outOverride = os.Args[i+1]
				i++
			case "--glb":
				formatOverride = ".glb"
			case "--gltf":
				formatOverride = ".gltf"
			case "--obj":
				formatOverride = ".obj"
			default:
				if !strings.HasPrefix(os.Args[i], "-") {
					target = os.Args[i]
				}
			}
		}
		scriptPath, proj := resolveScriptAndProject(target)
		res, err := compileScript(scriptPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		outPath := proj.MeshPath
		if outOverride != "" {
			outPath = outOverride
		}
		if formatOverride != "" {
			ext := filepath.Ext(outPath)
			if ext == "" {
				outPath += formatOverride
			} else {
				outPath = strings.TrimSuffix(outPath, ext) + formatOverride
			}
		}
		if err := exportCompiledScene(outPath, res, proj.Root); err != nil {
			fmt.Fprintln(os.Stderr, "export failed:", err)
			os.Exit(1)
		}
		verts, faces := stats(res)
		fmt.Printf("Built %s — scene %q: %d objects, %d verts, %d faces\n",
			outPath, res.SceneName, len(res.Objects), verts, faces)

	case "watch":
		target := "."
		outPath := ""
		formatOverride := ".glb"
		for i := 2; i < len(os.Args); i++ {
			switch os.Args[i] {
			case "-o", "--output":
				if i+1 < len(os.Args) {
					outPath = os.Args[i+1]
					i++
				}
			case "--glb":
				formatOverride = ".glb"
			case "--gltf":
				formatOverride = ".gltf"
			case "--obj":
				formatOverride = ".obj"
			default:
				if !strings.HasPrefix(os.Args[i], "-") {
					target = os.Args[i]
				}
			}
		}
		scriptPath, proj := resolveScriptAndProject(target)
		if outPath == "" {
			base := strings.TrimSuffix(proj.Manifest.Mesh, filepath.Ext(proj.Manifest.Mesh))
			if base == "" {
				base = proj.Manifest.Name
			}
			outPath = filepath.Join(proj.Root, base+formatOverride)
		} else if filepath.Ext(outPath) == "" {
			outPath += formatOverride
		}
		runWatchLoop(scriptPath, proj, outPath)

	case "view":
		if err := launchViewer(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "failed to launch macaron-view:", err)
			os.Exit(1)
		}

	case "code":
		if err := launchSibling("macaron-code", os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "failed to launch macaron-code:", err)
			os.Exit(1)
		}

	case "uv":
		if err := launchSibling("macaron-uv", os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "failed to launch macaron-uv:", err)
			os.Exit(1)
		}

	case "status":
		dir := "."
		if len(os.Args) >= 3 {
			dir = project.ResolveDir(os.Args[2])
		}
		p, err := project.Load(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "not a macaron project:", err)
			os.Exit(1)
		}
		fmt.Printf("Project: %s (%s)\n", p.Manifest.Name, p.Root)
		fmt.Printf("Script:  %s\n", p.Manifest.Script)
		fmt.Printf("Mesh:    %s\n", p.Manifest.Mesh)
		if st, err := os.Stat(filepath.Join(p.Root, p.Manifest.Script)); err == nil {
			fmt.Printf("Scene:   %d bytes\n", st.Size())
		} else {
			fmt.Println("Scene:   missing")
		}

	case "doctor":
		dir := "."
		if len(os.Args) >= 3 {
			dir = project.ResolveDir(os.Args[2])
		}
		p, err := project.Load(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "doctor: not a macaron project")
			os.Exit(1)
		}
		ok := true
		fmt.Println("✓ macaron.json")
		scriptPath := filepath.Join(p.Root, p.Manifest.Script)
		if _, err := os.Stat(scriptPath); err != nil {
			fmt.Println("✗ scene script missing:", p.Manifest.Script)
			ok = false
		} else {
			res, err := compileScript(scriptPath)
			if err != nil {
				fmt.Println("✗ compile failed:", err)
				ok = false
			} else {
				verts, faces := stats(res)
				fmt.Printf("✓ %s (%d objects, %d verts, %d faces)\n", p.Manifest.Script, len(res.Objects), verts, faces)
			}
		}
		if _, err := os.Stat(p.MeshPath); err != nil {
			fmt.Println("· mesh.obj not built yet (run: macaron build)")
		} else {
			fmt.Println("✓", p.Manifest.Mesh)
		}
		if ok {
			fmt.Println("doctor: ok")
		}

	case "dev":
		dir := project.DevDir()
		p, err := project.Load(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dev: playground not found at", dir, "-", err)
			fmt.Fprintln(os.Stderr, "run: macaron init playground")
			os.Exit(1)
		}
		fmt.Printf("Project: %s (%s) [dev]\n", p.Manifest.Name, p.Root)
		fmt.Printf("Script:  %s\n", p.Manifest.Script)
		fmt.Printf("Mesh:    %s\n", p.Manifest.Mesh)

	default:
		usage()
		os.Exit(1)
	}
}
