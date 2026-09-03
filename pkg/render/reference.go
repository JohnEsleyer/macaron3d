package render

import (
	"os"
	"path/filepath"
	"strings"
)

// ScanAvailableTextures returns all image filenames found inside the textures/ folder
func ScanAvailableTextures(projectRoot string) []string {
	texDir := filepath.Join(projectRoot, "textures")
	entries, err := os.ReadDir(texDir)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".bmp" || ext == ".tga" {
			files = append(files, e.Name())
		}
	}
	return files
}
