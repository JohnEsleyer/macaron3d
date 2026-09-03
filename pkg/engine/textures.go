package engine

import (
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// TextureManager is the centralized per-project texture cache.
// All tools share it via Context, so a texture painted in one tool
// (e.g. macaron-ps1) and assigned via the manifest appears in every
// other tool without reloading or duplicating GPU uploads.
// Paths are project-relative (e.g. "textures/front.png").
type TextureManager struct {
	cache map[string]rl.Texture2D
}

func NewTextureManager() *TextureManager {
	return &TextureManager{cache: make(map[string]rl.Texture2D)}
}

// Get returns the cached texture for relPath, loading it from
// filepath.Join(root, relPath) on first use. ok=false when relPath is
// empty or the file cannot be loaded.
func (tm *TextureManager) Get(root, relPath string) (tex rl.Texture2D, ok bool) {
	if tm == nil || relPath == "" {
		return rl.Texture2D{}, false
	}
	if t, hit := tm.cache[relPath]; hit {
		return t, true
	}
	full := relPath
	if !filepath.IsAbs(relPath) {
		full = filepath.Join(root, relPath)
	}
	t := rl.LoadTexture(full)
	if t.ID == 0 {
		return rl.Texture2D{}, false
	}
	tm.cache[relPath] = t
	return t, true
}

// Register inserts an already-loaded texture under relPath so later
// Get calls share it instead of uploading a duplicate.
func (tm *TextureManager) Register(relPath string, tex rl.Texture2D) {
	if tm == nil || relPath == "" || tex.ID == 0 {
		return
	}
	tm.cache[relPath] = tex
}

// Reload drops the cached entry and loads it fresh from disk (e.g.
// after another tool repainted the file). Returns ok=false on failure,
// keeping the old entry intact is the caller's choice; on failure the
// stale entry is left in place.
func (tm *TextureManager) Reload(root, relPath string) (rl.Texture2D, bool) {
	if tm == nil || relPath == "" {
		return rl.Texture2D{}, false
	}
	full := relPath
	if !filepath.IsAbs(relPath) {
		full = filepath.Join(root, relPath)
	}
	t := rl.LoadTexture(full)
	if t.ID == 0 {
		return rl.Texture2D{}, false
	}
	if old, hit := tm.cache[relPath]; hit {
		rl.UnloadTexture(old)
	}
	tm.cache[relPath] = t
	return t, true
}

// UnloadAll frees every cached GPU texture. Call on project switch.
func (tm *TextureManager) UnloadAll() {
	if tm == nil {
		return
	}
	for k, t := range tm.cache {
		rl.UnloadTexture(t)
		delete(tm.cache, k)
	}
}
