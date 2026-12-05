package textutil_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rawCut matches a cut that goes around textutil.
var rawCut = regexp.MustCompile(`\bansi\.(Truncate|TruncateLeft|TruncateWc|Cut)\(`)

// rawCutAllowed are the files that cut by cells on purpose, with the reason.
var rawCutAllowed = map[string]string{
	"ui/shared/textutil/textutil.go": "it is textutil",
	"ui/overlay/overlay.go":          "it splices a box into the cells of a background line; a mark would shift them",
	"ui/styles/screen.go":            "it clips a body line already laid out to the screen's width, as the terminal would",
}

// TestTextIsCutOnlyThroughTextutil holds the rule of DESIGN-GUIDE.md "## Width
// and height": text under internal/ui and internal/mode is measured and cut
// with internal/ui/shared/textutil.
func TestTextIsCutOnlyThroughTextutil(t *testing.T) {
	internalDir := filepath.Join("..", "..", "..")
	scanned := 0
	for _, root := range []string{"ui", "mode"} {
		err := filepath.WalkDir(filepath.Join(internalDir, root), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			scanned++
			rel, err := filepath.Rel(internalDir, path)
			if err != nil {
				return err
			}
			if _, ok := rawCutAllowed[filepath.ToSlash(rel)]; ok {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(src), "\n") {
				if rawCut.MatchString(line) {
					t.Errorf("internal/%s:%d cuts text with %s. DESIGN-GUIDE.md \"## Width and height\": cut text with internal/ui/shared/textutil (TruncateString, TruncateStringFront, MarkCut, ...). A file that must cut by cells goes in rawCutAllowed with its reason.",
						filepath.ToSlash(rel), i+1, rawCut.FindString(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("scanning internal/%s: %v", root, err)
		}
	}
	if scanned == 0 {
		t.Fatal("scanned no Go file under internal/ui or internal/mode: the paths of this test are wrong")
	}
}
