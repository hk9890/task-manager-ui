//go:build integration

package hygiene

// Repo-wide documentation hygiene, as the citation scan next to it: it shells
// out to git, so it is Tier 2 per docs/TESTING.md.

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// undocumentedMessages are the log messages docs/MONITORING.md may leave out,
// each with its reason. Empty today.
var undocumentedMessages = map[string]string{}

// TestMonitoringNamesEveryLogMessage fails when a literal message of an Info,
// Warn or Error log call does not stand between backticks in
// docs/MONITORING.md, which an agent that reads a log searches for the message.
func TestMonitoringNamesEveryLogMessage(t *testing.T) {
	t.Parallel()

	root := moduleRootDir(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--",
		"*.go", ":!*_test.go", ":!internal/testing/").Output()
	if err != nil {
		t.Fatalf("listing tracked files via git failed: %v", err)
	}
	monitoring, err := os.ReadFile(filepath.Join(root, "docs", "MONITORING.md"))
	if err != nil {
		t.Fatalf("reading docs/MONITORING.md: %v", err)
	}
	documented := strings.Join(strings.Fields(string(monitoring)), " ")

	found := false
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		source, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if errors.Is(err, fs.ErrNotExist) {
			continue // tracked but absent in the working tree
		}
		if err != nil {
			t.Fatalf("parsing %s: %v", rel, err)
		}
		for _, message := range logMessages(source) {
			found = true
			if _, ok := undocumentedMessages[message]; ok {
				continue
			}
			if !strings.Contains(documented, "`"+message+"`") {
				t.Errorf("%s: the log message %q is not in docs/MONITORING.md: add it there between backticks, "+
					"or exempt it in undocumentedMessages with the reason", rel, message)
			}
		}
	}
	if !found {
		t.Fatal("no log message found in the tracked Go files: docs/MONITORING.md was not checked")
	}
}

// logMessages returns the string literals that open the arguments of a method
// named Info, Warn or Error. The first argument of http.Error is no string, so
// an answer to a browser is not among them.
func logMessages(source *ast.File) []string {
	var messages []string
	ast.Inspect(source, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !slices.Contains([]string{"Info", "Warn", "Error"}, method.Sel.Name) {
			return true
		}
		literal, ok := call.Args[0].(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		if message, err := strconv.Unquote(literal.Value); err == nil {
			messages = append(messages, message)
		}
		return true
	})
	return messages
}
