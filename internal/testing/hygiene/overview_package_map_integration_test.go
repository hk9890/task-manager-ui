//go:build integration

package hygiene

// Repo-wide documentation hygiene, as the citation scan next to it: it shells
// out to git, so it is Tier 2 per docs/TESTING.md.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// unmappedPackages are the internal/ packages the package map of
// docs/OVERVIEW.md may leave out, each with its reason. Empty today.
var unmappedPackages = map[string]string{}

// TestOverviewMapsEveryInternalPackage fails when a tracked package under
// internal/ is not named in the layout block of docs/OVERVIEW.md. The
// citation gate proves only that a cited path exists, never that a new one
// got cited; docs/REVIEWING.md ("What must land in the same PR") asks for a
// new or moved internal/ package to reach the map.
func TestOverviewMapsEveryInternalPackage(t *testing.T) {
	t.Parallel()

	root := moduleRootDir(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", "internal/*.go").Output()
	if err != nil {
		t.Fatalf("listing tracked files via git failed: %v", err)
	}
	var packages []string
	for _, file := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if file == "" || strings.HasSuffix(file, "_test.go") {
			continue
		}
		if dir := filepath.ToSlash(filepath.Dir(file)); !slices.Contains(packages, dir) {
			packages = append(packages, dir)
		}
	}
	if len(packages) == 0 {
		t.Fatal("git listed no package under internal/: the map was not checked")
	}

	overview, err := os.ReadFile(filepath.Join(root, "docs", "OVERVIEW.md"))
	if err != nil {
		t.Fatalf("reading docs/OVERVIEW.md: %v", err)
	}
	layout := layoutBlock(string(overview))
	if layout == "" {
		t.Fatal(`docs/OVERVIEW.md has no code block under "## Repository layout"`)
	}

	for _, pkg := range packages {
		if _, ok := unmappedPackages[pkg]; ok {
			continue
		}
		if !mapsPackage(layout, pkg) {
			t.Errorf("%s is not in the package map of docs/OVERVIEW.md: add a line for it to the layout block "+
				"(docs/REVIEWING.md, \"What must land in the same PR\"), or exempt it in unmappedPackages with the reason", pkg)
		}
	}
}

// mapsPackage reports whether the layout names pkg: as a directory, "name/",
// or as a word on the line of its parent directory, as "shared/ issuerow,
// markdown" names the shared packages.
func mapsPackage(layout, pkg string) bool {
	edge := `(^|[^A-Za-z0-9_-])`
	name := regexp.QuoteMeta(filepath.Base(pkg))
	if regexp.MustCompile(edge + name + `/`).MatchString(layout) {
		return true
	}
	parent := regexp.MustCompile(edge + regexp.QuoteMeta(filepath.Base(filepath.Dir(pkg))) + `/`)
	word := regexp.MustCompile(edge + name + `([^A-Za-z0-9_/-]|$)`)
	for _, line := range strings.Split(layout, "\n") {
		if parent.MatchString(line) && word.MatchString(line) {
			return true
		}
	}
	return false
}

// layoutBlock is the first fenced block after the "## Repository layout"
// heading.
func layoutBlock(doc string) string {
	_, after, ok := strings.Cut(doc, "## Repository layout")
	if !ok {
		return ""
	}
	_, after, ok = strings.Cut(after, "```")
	if !ok {
		return ""
	}
	block, _, _ := strings.Cut(after, "```")
	return block
}
