package main

import (
	"strings"
	"testing"

	"github.com/hk9890/task-manager/sdk/tasks"
)

// A link opens its store from any directory: the working directory names
// none, and an issue link says which issue Detail opens on.
func TestAnIssueLinkOpensItsStoreFromAnyDirectory(t *testing.T) {
	isolateCentralHome(t)
	if _, err := tasks.InitCentral(t.TempDir(), "acme", "acme"); err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}

	selected, start := openLink(startupOptions{
		projectRoot: t.TempDir(),
		link:        "taskmgr://acme/issue/acme-4x2kd4",
	})
	if start.LinkError != "" {
		t.Fatalf("LinkError: %q, want none for a registered store", start.LinkError)
	}
	if selected.storeName != "acme" {
		t.Errorf("storeName: got %q, want the store the link names", selected.storeName)
	}
	if start.OpenIssue != "acme-4x2kd4" || start.OpenQuery != nil {
		t.Errorf("got OpenIssue %q and OpenQuery %v, want the issue of the link and no query", start.OpenIssue, start.OpenQuery)
	}
}

func TestAQueryLinkCarriesItsFilterToTheSearch(t *testing.T) {
	isolateCentralHome(t)
	if _, err := tasks.InitCentral(t.TempDir(), "acme", "acme"); err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}

	_, start := openLink(startupOptions{
		projectRoot: t.TempDir(),
		link:        `taskmgr://acme/query?q=type+%3D%3D+%22bug%22&all=true&sort=updated&reverse=true&limit=5`,
	})
	if start.LinkError != "" {
		t.Fatalf("LinkError: %q", start.LinkError)
	}
	q := start.OpenQuery
	if q == nil {
		t.Fatal("OpenQuery: got nil, want the filter of the link")
	}
	if q.Expr != `type == "bug"` || !q.IncludeClosed || q.Sort != "updated" || !q.Reverse || q.Limit != 5 {
		t.Errorf("OpenQuery: got %+v", *q)
	}
	if start.OpenIssue != "" {
		t.Errorf("OpenIssue: got %q, want none for a query link", start.OpenIssue)
	}

	// q of white space only selects every issue, as no q does.
	_, start = openLink(startupOptions{projectRoot: t.TempDir(), link: "taskmgr://acme/query?q=%20"})
	if start.OpenQuery == nil || start.OpenQuery.Expr != "" {
		t.Errorf("q of white space: got %+v, want an empty expression", start.OpenQuery)
	}
}

// A link that opens no store starts the app on the startup-error screen with
// the SDK's reason, not on stderr: the window of a link handler closes with
// the process.
func TestALinkThatOpensNoStoreGivesTheReasonToTheErrorScreen(t *testing.T) {
	isolateCentralHome(t)

	tests := []struct {
		name string
		link string
		want []string
	}{
		{"not a link", "acme-4x2kd4", []string{"invalid taskmgr link"}},
		{"a path in the id", "taskmgr://acme/issue/../etc", []string{"invalid taskmgr link"}},
		{"the old form with no store", "taskmgr://acme-4x2kd4", []string{"invalid taskmgr link"}},
		{"an unknown kind", "taskmgr://acme/board/x", []string{"invalid taskmgr link", "board"}},
		{"an unregistered store", "taskmgr://nosuchstore/issue/abc-123456", []string{"nosuchstore", "taskmgr store list"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			selected, start := openLink(startupOptions{projectRoot: t.TempDir(), link: tc.link})
			assertNoStoreRepository(t, selected)
			for _, want := range tc.want {
				if !strings.Contains(start.LinkError, want) {
					t.Errorf("LinkError: want %q in %q", want, start.LinkError)
				}
			}
			if start.OpenIssue != "" || start.OpenQuery != nil {
				t.Errorf("a failed link opens nothing, got OpenIssue %q and OpenQuery %v", start.OpenIssue, start.OpenQuery)
			}
		})
	}
}
