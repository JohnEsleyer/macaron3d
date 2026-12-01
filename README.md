# Macaron

> **Programmatic 3D creation — describe the scene, watch it appear.**

Macaron is a small 3D engine built around a single text file. You write a `.mac`
scene, `macaron-view` shows it live, and `macaron` compiles the same scene
headlessly to a standard OBJ. No interactive modeling tools, no proprietary
project format, no hidden state: the script is the model.

```
scene.mac  ──►  macaron-view  ──►  live 3D preview
           └─►  macaron build ──►  mesh.obj
```

The language is designed to be small enough for humans to read in one sitting
and regular enough for AI assistants to generate reliably.

---

## What's in the box

| Binary | Purpose |
|--------|---------|
| `macaron` | Project manager and headless compiler: `init`, `check`, `build`, `view`, `status`, `doctor`, `dev` |
| `macaron-view` | Read-only live-preview viewer with hot reload, camera controls, outliner, inspector, and topology probe |

Shared Go packages under `pkg/` provide the language, mesh kernel, OBJ I/O,
camera, renderer, and engine loop. The VS Code extension lives in
`editors/vscode-macaron/`.

---

## Installation (Ubuntu)

### Prerequisites

- Go 1.22+
- A C toolchain (`gcc` or `clang`)
- OpenGL / X11 / Wayland development libraries used by raylib:

```bash
sudo apt install build-essential pkg-config libgl1-mesa-dev libx11-dev \
    libxrandr-dev libxinerama-dev libxcursor-dev libxi-dev \
    libwayland-dev libxkbcommon-dev libasound2-dev
```

### Build and install

```bash
git clone <this-repo> macaron
cd macaron
chmod +x install.sh
./install.sh
```

`install.sh` does two things:

1. `go install ./cmd/macaron ./cmd/macaron-view` — installs both binaries into
   `$(go env GOPATH)/bin` (usually `~/go/bin`).
2. **Direct-copies** the VS Code extension into the Ubuntu VS Code extensions
   directory. It does **not** build or install a `.vsix`.

Make sure Go's bin directory is on your `PATH`:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
# add that line to ~/.bashrc to keep it
```

Verify:

```bash
macaron                  # prints usage
command -v macaron-view  # confirms the viewer is installed
```

### Manual install

```bash
go install ./cmd/macaron ./cmd/macaron-view
```

If you only want the extension, copy the folder by hand:

```bash
mkdir -p ~/.vscode/extensions/macaron.macaron-lang-0.1.0
cp -a editors/vscode-macaron/. ~/.vscode/extensions/macaron.macaron-lang-0.1.0/
```

Then run **Developer: Reload Window** in VS Code.

---

## Quick start

```bash
macaron init demo
cd demo
code scene.mac          # edit the scene
macaron-view .           # live preview in another terminal
```

`macaron init` creates:

```
demo/
├── macaron.json     # project manifest: name, script, mesh output
├── scene.mac        # the scene source of truth
├── textures/        # optional textures referenced by scene.mac
├── references/      # optional reference images
└── .macaron/        # local cache, gitignored
```

As you edit and save `scene.mac`, the viewer recompiles automatically
(roughly every 150 ms). If compilation fails, the error is shown in the viewer
and the last good scene stays visible; fix the script and save again.

Build the mesh without opening a window:

```bash
macaron check .                     # validate + print object/vertex/face counts
macaron build .                     # writes mesh.obj from macaron.json
macaron build scene.mac -o out.obj  # explicit input and output
```

---

## The `.mac` language

A scene is a sequence of statements. Whitespace is insignificant, `//` starts a
comment, and both `;` and newlines may separate statements.

### Scene and camera

```mac
scene "Watchtower" {
    grid: true
    bg: #10141c
}

camera {
    pos: [8, 6, 10]
    target: [0, 2, 0]
    fov: 45
}
```

- `scene` accepts `grid` (bool) and `bg` / `background` (color).
- `camera` accepts `pos` / `at`, `target` / `look_at`, and `fov`.
- Camera `fov` is in degrees. Angles in object `rot` are degrees too.

### Materials

```mac
mat stone {
    color: #8899aa
    roughness: 0.7
    metallic: 0.05
    opacity: 1.0
    double_sided: false
    texture: "textures/stone.png"
}

mat glow {
    color: [0.2, 0.9, 1.0, 1.0]
    roughness: 0.2
    metallic: 0.0
}
```

Colors may be `#RGB`, `#RRGGBB`, `#RRGGBBAA`, or `[r, g, b]` / `[r, g, b, a]`
with channels in the `0..1` range. Texture paths are relative to the project
root.

### Objects

```mac
obj "Pedestal" = box(2.4, 0.4, 2.4) {
    at: [0, 0.2, 0]
    material: stone
    smooth(angle: 45)
}

obj "Beacon" = sphere(0.55, rings: 12, segments: 20) {
    at: [0, 1.35, 0]
    color: #f2b705
}
```

Object properties:

| Property | Meaning |
|----------|---------|
| `at` / `pos` / `position` | Position `[x, y, z]` |
| `rot` / `rotation` | Rotation in degrees `[rx, ry, rz]` |
| `scale` | Uniform number or `[sx, sy, sz]` |
| `material` / `mat` | Reference to a declared material |
| `color` | Per-object color override |
| `roughness`, `metallic`, `opacity` | Material overrides |
| `texture` | Texture path override |
| `double_sided`, `visible`, `wireframe` | Rendering flags |

Objects can also be transformed by mesh-space operations inside their body.

### Groups and hierarchy

`group` creates a transform-only parent. `child` adds an object under the
current group or object. Children inherit the parent transform at render and
export time.

```mac
group "Vehicle" {
    at: [10, 0, 0]
    rot: [0, 25, 0]

    child "Chassis" = box(2, 0.5, 4) {
        at: [0, 0.5, 0]
        material: stone
    }

    child "Wedge" = poly(
        verts: [[0, 0, 0], [1, 0, 0], [0, 1, 0]],
        faces: [[0, 1, 2]]
    ) {
        color: #ff3300
    }
}
```

### Variables, functions, loops, conditionals

```mac
let height = 3.0

fn make_post(index) {
    let a = rad(index * 90)
    return cylinder(0.1, 1.0, segments: 6)
}

for i in 0..4 {
    obj "Post_" + i = make_post(i) {
        at: [cos(rad(i * 90)) * 2, 0.5, sin(rad(i * 90)) * 2]
    }
}

if height > 2 {
    obj "Cap" = cube(1) { at: [0, height + 0.5, 0] }
} else {
    obj "LowCap" = cube(0.5) { at: [0, height + 0.25, 0] }
}
```

- `for i in 0..N` is an exclusive numeric range: `0, 1, ..., N-1`.
- `for x in [a, b, c]` iterates over a list.
- Functions may return numbers, strings, lists, materials, or meshes.
- `let` declares a variable; a bare `name = value` reassigns an existing one.
- Built-in constants: `PI`, `TAU`, `X = 0`, `Y = 1`, `Z = 2`.

### Primitives

| Call | Arguments (positional or named) |
|------|--------------------------------|
| `cube(size)` | `size` |
| `box(w, h, d)` | `w`, `h`, `d` |
| `plane(size)` | `size` |
| `quad(w, h)` | `w`, `h` |
| `sphere(radius, rings, segments)` | default `12` rings, `16` segments |
| `cylinder(radius, height, segments)` | default `16` segments |
| `cone(radius, height, segments)` | default `16` segments |
| `torus(major, minor, major_seg, minor_seg)` | default `24`, `12` |
| `circle(radius, segments)` | default `16` segments |
| `poly(verts: [...], faces: [...])` | explicit vertices and polygons |

Named arguments can be used anywhere positional arguments are accepted, e.g.
`sphere(0.5, segments: 32)`.

### Mesh operations

These are called inside an object body and modify its mesh in place:

| Operation | Effect |
|-----------|--------|
| `extrude(face: n, dist: d)` | Extrude one face, or `faces: [n, ...]` for several |
| `inset(face: n, factor: f)` | Inset a face toward its center |
| `subdivide(face: n)` | Subdivide one face; omit `face` to subdivide all |
| `loopcut(edge: n, cuts: c, slide: s)` | Cut a quad loop |
| `delete_face(face: n)` / `delete_edge(edge: n)` | Remove topology |
| `dissolve_edge(edge: n)` | Dissolve an edge into its neighboring faces |
| `mirror(axis: X, threshold: t)` | Mirror across an axis |
| `solidify(thickness: t, offset: o)` | Give a surface thickness |
| `smooth(angle: a)` | Auto-smooth normals below the crease angle |
| `flat()` | Recalculate flat normals |
| `uv_box(scale: s)` | Box-project UVs |
| `uv_planar()` | Planar-project UVs |
| `uv_pack(margin: m)` | Pack UV islands |
| `uv_swatch(u: u, v: v)` | Collapse UVs to a palette swatch |
| `weld(tolerance: t)` | Merge near-coincident vertices |
| `triangulate()` | Triangulate n-gons |
| `translate(x, y, z)` | Move mesh vertices |
| `rotate_mesh(x, y, z)` | Rotate mesh vertices in degrees |
| `scale_mesh(x, y, z)` | Scale mesh vertices |

Use the viewer's **Index Probe** (`I`) to read face, edge, and vertex IDs under
the cursor while authoring operations.

### Built-in functions

Math: `sin`, `cos`, `tan`, `abs`, `sqrt`, `floor`, `ceil`, `round`, `rad`,
`deg`, `pow`, `min`, `max`, `clamp`, `lerp`.

Values: `rgb(r, g, b)`, `rgba(r, g, b, a)`, `vec2(x, y)`, `vec3(x, y, z)`.

---

## Viewer

```bash
macaron-view .             # open the project's scene.mac
macaron-view scene.mac     # open a specific script
macaron-view dev           # resolve ./playground from the repo
```

The viewer is intentionally **read-only**: the script owns the scene. You can
navigate, inspect, probe topology, and export, but you cannot drag geometry out
of sync with the source.

| Control | Action |
|---------|--------|
| Middle mouse drag | Orbit |
| Shift + middle mouse drag | Pan |
| `Alt` + left mouse drag | Orbit |
| Mouse wheel | Zoom |
| Left click | Select object |
| `F` | Focus selected object |
| `F5` | Reload script now |
| `Ctrl+S` | Export `mesh.obj` and save the manifest |
| `Z` | Cycle Studio / Wireframe / X-Ray shading |
| `I` | Toggle face/edge/vertex index probe |
| `N` | Toggle vertex normals |
| `G` | Toggle grid / axis markers |
| `Tab` | Toggle Zen mode (hide panels) |
| `Numpad 1/3/7` | Front / Right / Top view |
| `Ctrl+Numpad 1/3/7` | Back / Left / Bottom view |
| `Numpad 5` | Toggle orthographic projection |

The **Window** menu shows or hides the Scene Outliner, Object Inspector, and
Language Quick Reference. Compile errors appear as a card at the bottom of the
viewport; the last successfully compiled scene remains visible.

---

## VS Code extension

The extension provides:

- `.mac` syntax highlighting and language configuration
- Snippets for scenes, objects, materials, groups, and operations
- A colorful macaron file icon for `.mac` files
- The bundled **Macaron Vivid** color theme

`install.sh` copies it directly into:

```
~/.vscode/extensions/macaron.macaron-lang-0.1.0/
```

It also copies to Insiders, VSCodium, and remote/server extension directories
when those folders already exist. After installing, **fully quit and reopen VS
Code** so it rescans the extensions directory:

```
File → Exit (or close every VS Code window), then reopen VS Code
```

Open any `.mac` file and the language, syntax highlighting, and file icon
should be detected automatically. To use the bundled color theme:
`Ctrl+K Ctrl+T` → **Macaron Vivid**.

### How the direct copy works

VS Code loads language extensions from a directory named
`<publisher>.<name>-<version>`, containing `package.json`. The install script
copies the extension source into that directory. It also repairs VS Code's
`.obsolete` marker and `extensions.json` cache so a copy made while VS Code is
running is still recognized after the next start. No `.vsix` packaging step is
involved.

---

## CLI reference

```text
macaron init <name>              Create a project (macaron.json + scene.mac)
macaron check [file|dir|dev]     Validate a scene and print mesh statistics
macaron build [file|dir|dev]     Compile a scene to OBJ
macaron view  [file|dir|dev]     Launch macaron-view
macaron status [path|dev]        Show manifest and script information
macaron doctor [path|dev]        Validate project layout
macaron dev                      Show status for playground/
```

`build` options:

```text
macaron build scene.mac -o out.obj
```

Project commands accept a directory, a `.mac` file (its parent project is used),
or `dev` / `--dev` to resolve the repository's `playground/` directory.

---

## Project manifest

`macaron.json` describes the project. Typical contents:

```json
{
  "name": "demo",
  "version": "0.2.0",
  "created": "2026-01-01T00:00:00Z",
  "mesh": "mesh.obj",
  "script": "scene.mac"
}
```

| Field | Meaning |
|-------|---------|
| `script` | Scene source compiled by the viewer and CLI (default `scene.mac`) |
| `mesh` | OBJ output path (default `mesh.obj`) |
| `materials` | Optional per-object material assignments, keyed by object name |

The `.mac` script is authoritative. `mesh.obj` is a build artifact that any
standard 3D application can import; commit it or ignore it as you prefer.

---

## Repository layout

```
macaron/
├── cmd/
│   ├── macaron/             # CLI: init, check, build, view, status, doctor, dev
│   └── macaron-view/        # live-preview viewer
├── pkg/
│   ├── lang/                # .mac lexer, parser, AST, evaluator
│   ├── mesh/                # mesh data, primitives, operations, raycasting
│   ├── io/                  # OBJ import/export
│   ├── project/             # manifest and scaffolding
│   ├── engine/              # raylib + cimgui application loop
│   ├── render/              # grid, shading, mesh drawing
│   ├── camera/              # orbit camera, projection, view snapping
│   ├── modifier/            # mesh modifier stack
│   └── undo/                # history stack
├── editors/
│   └── vscode-macaron/      # language extension, snippets, theme
├── install.sh
└── go.mod
```

---

## Development

Run the test suite:

```bash
go test ./...
```

Build without installing:

```bash
go build ./...
go run ./cmd/macaron init /tmp/demo
go run ./cmd/macaron-view /tmp/demo
```

The language is covered by tests in `pkg/lang/lang_test.go`, including loops,
functions, hierarchy, mesh operations, materials, and error positions.

To modify the VS Code extension, edit files under `editors/vscode-macaron/`
and re-run `./install.sh` (or copy the folder again), then reload VS Code.

---

## License

MIT.
