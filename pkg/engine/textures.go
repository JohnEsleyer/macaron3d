package engine

import (
	"os"
	"path/filepath"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type cachedTexture struct {
	tex     rl.Texture2D
	modTime time.Time
	size    int64
}

// TextureManager is the centralized per-project texture cache.
// It is shared through Context so textures referenced by scene materials
// are loaded once, reused without duplicating GPU uploads, and automatically
// reloaded when updated on disk (for example after saving in macaron-uv).
// Paths are project-relative (e.g. "textures/stone.png").
type TextureManager struct {
	cache map[string]cachedTexture
}

func NewTextureManager() *TextureManager {
	return &TextureManager{cache: make(map[string]cachedTexture)}
}

func applyTextureFiltering(t *rl.Texture2D) {
	if t.Width <= 128 && t.Height <= 128 {
		rl.SetTextureFilter(*t, rl.FilterPoint)
	} else {
		rl.GenTextureMipmaps(t)
		rl.SetTextureFilter(*t, rl.FilterTrilinear)
	}
}

func resolveTexFullPath(root, relPath string) string {
	if filepath.IsAbs(relPath) {
		return relPath
	}
	return filepath.Join(root, relPath)
}

// Get returns the cached texture for relPath, loading it from
// filepath.Join(root, relPath) on first use or reloading it if the file's
// modification time or size changed on disk.
func (tm *TextureManager) Get(root, relPath string) (tex rl.Texture2D, ok bool) {
	if tm == nil || relPath == "" {
		return rl.Texture2D{}, false
	}
	full := resolveTexFullPath(root, relPath)
	st, serr := os.Stat(full)
	if entry, hit := tm.cache[relPath]; hit {
		if serr == nil && (!st.ModTime().Equal(entry.modTime) || st.Size() != entry.size) {
			if fresh, ok := tm.Reload(root, relPath); ok {
				return fresh, true
			}
		}
		return entry.tex, true
	}
	if serr != nil {
		return rl.Texture2D{}, false
	}
	t := rl.LoadTexture(full)
	if t.ID == 0 {
		return rl.Texture2D{}, false
	}
	applyTextureFiltering(&t)
	tm.cache[relPath] = cachedTexture{tex: t, modTime: st.ModTime(), size: st.Size()}
	return t, true
}

// Register inserts an already-loaded texture under relPath so later
// Get calls share it instead of uploading a duplicate.
func (tm *TextureManager) Register(relPath string, tex rl.Texture2D) {
	if tm == nil || relPath == "" || tex.ID == 0 {
		return
	}
	tm.cache[relPath] = cachedTexture{tex: tex}
}

// Reload drops the cached entry and loads it fresh from disk (e.g.
// after another tool repainted the file). Returns ok=false on failure,
// leaving the stale entry in place.
func (tm *TextureManager) Reload(root, relPath string) (rl.Texture2D, bool) {
	if tm == nil || relPath == "" {
		return rl.Texture2D{}, false
	}
	full := resolveTexFullPath(root, relPath)
	st, serr := os.Stat(full)
	if serr != nil {
		return rl.Texture2D{}, false
	}
	t := rl.LoadTexture(full)
	if t.ID == 0 {
		return rl.Texture2D{}, false
	}
	applyTextureFiltering(&t)
	if old, hit := tm.cache[relPath]; hit {
		rl.UnloadTexture(old.tex)
	}
	tm.cache[relPath] = cachedTexture{tex: t, modTime: st.ModTime(), size: st.Size()}
	return t, true
}

// UnloadAll frees every cached GPU texture. Call on project switch.
func (tm *TextureManager) UnloadAll() {
	if tm == nil {
		return
	}
	for k, entry := range tm.cache {
		rl.UnloadTexture(entry.tex)
		delete(tm.cache, k)
	}
}
