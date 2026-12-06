package agentsession

import (
	"os"
	"testing"
	"time"
)

func TestASavedConversationLoadsBackForItsStoreOnly(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	sessions := []Session{{
		Session:  "s-1",
		Title:    "is this true?",
		IssueIDs: []string{"tm-1"},
		Turns:    []Turn{{Role: RoleYou, Text: "is this true?", At: now}, {Role: RoleAgent, Text: "Partly.", At: now}},
		Created:  now,
		Updated:  now,
	}}
	if err := Save(dir, "/stores/a", sessions); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load(dir, "/stores/a", now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got) != 1 || got[0].Session != "s-1" || len(got[0].Turns) != 2 || got[0].Turns[1].Text != "Partly." {
		t.Fatalf("Load = %+v, want the saved conversation", got)
	}
	other, err := Load(dir, "/stores/b", now)
	if err != nil || len(other) != 0 {
		t.Fatalf("Load of another store = %+v, %v; want none", other, err)
	}
}

func TestLoadDropsAConversationOlderThanMaxAge(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	sessions := []Session{
		{Session: "old", Updated: now.Add(-MaxAge - time.Hour)},
		{Session: "new", Updated: now.Add(-time.Hour)},
	}
	if err := Save(dir, "/stores/a", sessions); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir, "/stores/a", now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got) != 1 || got[0].Session != "new" {
		t.Fatalf("Load = %+v, want only the new conversation", got)
	}
}

func TestTheSessionFileIsTheOperatorsAlone(t *testing.T) {
	dir := t.TempDir() + "/sessions"
	if err := Save(dir, "/stores/a", nil); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path(dir, "/stores/a"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != fileMode {
		t.Fatalf("file mode = %o, want %o", mode, fileMode)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if mode := dirInfo.Mode().Perm(); mode != dirMode {
		t.Fatalf("dir mode = %o, want %o", mode, dirMode)
	}
}

// Saves run in the background in no order: an older snapshot is not written
// over a newer one.
func TestSaveNewestDropsAnOlderSnapshot(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if err := SaveNewest(dir, "/stores/a", 2, []Session{{Session: "newer", Updated: now}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveNewest(dir, "/stores/a", 1, []Session{{Session: "older", Updated: now}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "/stores/a", now)
	if err != nil || len(got) != 1 || got[0].Session != "newer" {
		t.Fatalf("Load = %+v, %v; want the newer snapshot", got, err)
	}
}

// Two apps on one store keep each other's conversations: a save merges with
// the file.
func TestSaveNewestKeepsAConversationAnotherAppWrote(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if err := Save(dir, "/stores/a", []Session{{Session: "theirs", Updated: now}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveNewest(dir, "/stores/a", 1, []Session{{Session: "ours", Updated: now}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "/stores/a", now)
	if err != nil || len(got) != 2 {
		t.Fatalf("Load = %+v, %v; want both conversations", got, err)
	}
}

// A conversation saved before its agent named a session, and again after, is
// one conversation in the file.
func TestAConversationThatGotItsSessionIsKeptOnce(t *testing.T) {
	dir := t.TempDir()
	created := time.Now()
	if err := SaveNewest(dir, "/stores/a", 1, []Session{{Created: created, Updated: created}}); err != nil {
		t.Fatal(err)
	}
	later := created.Add(time.Second)
	if err := SaveNewest(dir, "/stores/a", 2, []Session{{Session: "s-9", Created: created, Updated: later}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "/stores/a", later)
	if err != nil || len(got) != 1 || got[0].Session != "s-9" {
		t.Fatalf("Load = %+v, %v; want the one conversation with its session", got, err)
	}
}

func TestAStoreWithNoFileHasNoConversation(t *testing.T) {
	got, err := Load(t.TempDir(), "/stores/none", time.Now())
	if err != nil || got != nil {
		t.Fatalf("Load = %+v, %v; want nil, nil", got, err)
	}
}
