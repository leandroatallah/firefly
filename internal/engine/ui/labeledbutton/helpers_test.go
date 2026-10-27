package labeledbutton

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/assets/font"
)

// getModuleRoot returns the absolute path to the module root by walking up
// from the test working directory until go.mod is found. Mirrors the
// font/text_test.go fixture (SPEC §7.1).
func getModuleRoot() string {
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("could not find go.mod")
		}
		dir = parent
	}
}

// realFont loads the tiny5.ttf asset shipped in the module assets. It skips
// the test when the font file is unavailable rather than failing, matching
// the font/text_test.go convention.
func realFont(t *testing.T) *font.FontText {
	t.Helper()
	moduleRoot := getModuleRoot()
	f, err := font.NewFontText(os.DirFS(moduleRoot), "assets/fonts/tiny5.ttf")
	if err != nil {
		t.Skipf("font asset unavailable, skipping test that draws text: %v", err)
	}
	return f
}
