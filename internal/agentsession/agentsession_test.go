package agentsession

import (
	"os"
	"slices"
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
	var saver Saver
	if err := saver.SaveNewest(dir, "/stores/a", 2, []Session{{Session: "newer", Updated: now}}); err != nil {
		t.Fatal(err)
	}
	if err := saver.SaveNewest(dir, "/stores/a", 1, []Session{{Session: "older", Updated: now}}); err != nil {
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
	var saver Saver
	if err := Save(dir, "/stores/a", []Session{{Session: "theirs", Updated: now}}); err != nil {
		t.Fatal(err)
	}
	if err := saver.SaveNewest(dir, "/stores/a", 1, []Session{{Session: "ours", Updated: now}}); err != nil {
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
	var saver Saver
	if err := saver.SaveNewest(dir, "/stores/a", 1, []Session{{Created: created, Updated: created}}); err != nil {
		t.Fatal(err)
	}
	later := created.Add(time.Second)
	if err := saver.SaveNewest(dir, "/stores/a", 2, []Session{{Session: "s-9", Created: created, Updated: later}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "/stores/a", later)
	if err != nil || len(got) != 1 || got[0].Session != "s-9" {
		t.Fatalf("Load = %+v, %v; want the one conversation with its session", got, err)
	}
}

// A session and a sent mark change no turn, so Updated stays: an instance
// that read the conversation before them does not write its copy over them.
func TestAnOlderCopyDoesNotWriteOverTheSession(t *testing.T) {
	dir := t.TempDir()
	created := time.Now()
	if err := Save(dir, "/stores/a", []Session{{Created: created, Updated: created, Revised: created,
		Turns: []Turn{{Role: RoleYou, Text: "hello", At: created}}}}); err != nil {
		t.Fatal(err)
	}
	older, err := Load(dir, "/stores/a", created)
	if err != nil {
		t.Fatal(err)
	}
	if err := Amend(dir, "/stores/a", older[0], func(s *Session) {
		s.Session = "abc"
		s.Turns[0].Sent = true
	}); err != nil {
		t.Fatal(err)
	}

	var second Saver
	if err := second.SaveNewest(dir, "/stores/a", 9, older); err != nil {
		t.Fatal(err)
	}

	got, err := Load(dir, "/stores/a", created)
	if err != nil || len(got) != 1 || got[0].Session != "abc" || !got[0].Turns[0].Sent {
		t.Fatalf("Load = %+v, %v; want session abc and the prompt marked sent", got, err)
	}
}

// A copy with the later turn stays, whatever was revised after it: a change
// of an older copy does not write over an answer.
func TestALaterTurnWinsOverALaterRevision(t *testing.T) {
	dir := t.TempDir()
	created := time.Now()
	answered := created.Add(time.Minute)
	if err := Save(dir, "/stores/a", []Session{{Session: "abc", Created: created, Updated: answered, Revised: answered}}); err != nil {
		t.Fatal(err)
	}

	var second Saver
	older := Session{Created: created, Updated: created, Revised: answered.Add(time.Minute)}
	if err := second.SaveNewest(dir, "/stores/a", 1, []Session{older}); err != nil {
		t.Fatal(err)
	}

	got, err := Load(dir, "/stores/a", answered)
	if err != nil || len(got) != 1 || got[0].Session != "abc" || !got[0].Updated.Equal(answered) {
		t.Fatalf("Load = %+v, %v; want the copy with the later turn", got, err)
	}
}

// Each instance in one process counts its own saves: a number the other one
// used, or passed, drops nothing.
func TestTwoSaversInOneProcessCountTheirOwnSaves(t *testing.T) {
	for name, gen := range map[string]int{"equal number": 5, "lower number": 1} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			now := time.Now()
			var first, second Saver
			if err := first.SaveNewest(dir, "/stores/a", 5, []Session{{Session: "first", Updated: now}}); err != nil {
				t.Fatal(err)
			}
			if err := second.SaveNewest(dir, "/stores/a", gen, []Session{{Session: "second", Updated: now}}); err != nil {
				t.Fatal(err)
			}
			got, err := Load(dir, "/stores/a", now)
			if err != nil || len(got) != 2 {
				t.Fatalf("Load = %+v, %v; want both conversations", got, err)
			}
		})
	}
}

// A file written before the revision time was kept loads whole, and a save
// compares its conversations by the last turn.
func TestAFileWithNoRevisionTimeLoadsAndMergesByTheLastTurn(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	const before = `{"store": "/stores/a", "sessions": [
  {"session": "s-1", "title": "one", "turns": [{"role": "you", "text": "hi", "at": "2026-12-06T10:00:00Z", "sent": true}],
   "created": "2026-12-06T10:00:00Z", "updated": "2026-12-06T10:00:00Z"},
  {"session": "s-2", "title": "two", "created": "2026-12-06T11:00:00Z", "updated": "2026-12-06T11:00:00Z"}
]}`
	if err := os.WriteFile(path(dir, "/stores/a"), []byte(before), fileMode); err != nil {
		t.Fatal(err)
	}

	got, err := Load(dir, "/stores/a", now)
	if err != nil || len(got) != 2 || got[0].Session != "s-1" || !got[0].Turns[0].Sent || got[1].Session != "s-2" {
		t.Fatalf("Load = %+v, %v; want both conversations", got, err)
	}

	older, newer := got[0], got[1]
	older.Title, older.Updated = "older one", older.Updated.Add(-time.Minute)
	newer.Title, newer.Updated = "newer two", newer.Updated.Add(time.Minute)
	merged := merge([]Session{older, newer}, got)
	if len(merged) != 2 || merged[0].Title != "one" || merged[1].Title != "newer two" {
		t.Fatalf("merge = %+v, want the copy with the later turn of each", merged)
	}
}

func TestAStoreWithNoFileHasNoConversation(t *testing.T) {
	got, err := Load(t.TempDir(), "/stores/none", time.Now())
	if err != nil || got != nil {
		t.Fatalf("Load = %+v, %v; want nil, nil", got, err)
	}
}

// Two instances that each added turns to one conversation lose none. What
// both of them recorded, such as the answer both waited for, is there once.
func TestASaveKeepsTheTurnsOfBothCopies(t *testing.T) {
	dir := t.TempDir()
	created := time.Now()
	at := func(seconds int) time.Time { return created.Add(time.Duration(seconds) * time.Second) }
	turn := func(role, text string, seconds int) Turn { return Turn{Role: role, Text: text, At: at(seconds)} }
	first := turn(RoleYou, "first", 0)
	sent := first
	sent.Sent = true
	web := Session{Session: "s-9", Created: created, Updated: at(4), ContextSent: true, NamedIssues: []string{"a"},
		Turns: []Turn{sent, turn(RoleAgent, "yes", 1), turn(RoleYou, "web asks", 3), turn(RoleAgent, "yes", 4)}}
	tui := Session{Session: "s-9", Created: created, Updated: at(8), NamedIssues: []string{"b"},
		Turns: []Turn{first, turn(RoleAgent, "yes", 2), turn(RoleNote, "Not sent.", 5), turn(RoleYou, "tui asks", 6), turn(RoleAgent, "yes", 8)}}

	for name, order := range map[string][]Session{"older first": {web, tui}, "newer first": {tui, web}} {
		for _, s := range order {
			var saver Saver
			if err := saver.SaveNewest(dir, "/stores/"+name, 1, []Session{s}); err != nil {
				t.Fatal(err)
			}
		}
		kept, err := Load(dir, "/stores/"+name, created)
		if err != nil || len(kept) != 1 {
			t.Fatalf("%s: Load = %+v, %v; want one conversation", name, kept, err)
		}
		var got []string
		for _, turn := range kept[0].Turns {
			got = append(got, turn.Text)
		}
		if want := []string{"first", "yes", "web asks", "yes", "Not sent.", "tui asks", "yes"}; !slices.Equal(got, want) {
			t.Errorf("%s: turns = %q, want %q", name, got, want)
		}
		if named := slices.Sorted(slices.Values(kept[0].NamedIssues)); !kept[0].Turns[0].Sent || !kept[0].ContextSent || !slices.Equal(named, []string{"a", "b"}) {
			t.Errorf("%s: kept = %+v, want the prompt sent and both issues named", name, kept[0])
		}
	}
}

// A copy that knows no agent yet does not take the session from the other one.
func TestMergeKeepsTheSessionOfTheOlderCopy(t *testing.T) {
	now := time.Now()
	started := Session{Session: "s-9", Created: now, Updated: now, ContextSent: true, NamedIssues: []string{"a"}}
	got := Session{Created: now, Updated: now.Add(time.Second)}.Merge(started)
	if got.Session != "s-9" || !got.ContextSent || !slices.Equal(got.NamedIssues, []string{"a"}) {
		t.Errorf("Merge = %+v, want the session and what its agent knows", got)
	}
}

// A file written before NamedIssues was kept says nothing of them. One written
// since can say that no prompt named an issue.
func TestLoadTellsNoNamedIssueFromAnOldFile(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	if err := Save(dir, "/stores/a", []Session{
		{Session: "old", IssueIDs: []string{"a"}, ContextSent: true, Updated: now},
		{Session: "new", IssueIDs: []string{"a"}, ContextSent: true, NamedIssues: []string{}, Updated: now},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "/stores/a", now)
	if err != nil || len(got) != 2 || !slices.Equal(got[0].NamedIssues, []string{"a"}) || len(got[1].NamedIssues) != 0 {
		t.Errorf("Load = %+v, %v; want the issue named in the old one alone", got, err)
	}
}

// A note in place of an answer still ends its prompt when an older version
// wrote it, with no mark. The note of a refusal does not.
func TestLoadMarksTheNoteOfAFailedAnswerInAnOldFile(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	want := map[string]bool{"No answer: the turn timed out": true, WaitsForYou: true,
		"The agent waits for you in its tab: /focus brings it to the front.": true, "Not sent: the agent is running.": false}
	s := Session{Session: "s-9", Created: now, Updated: now, Turns: []Turn{{Role: RoleYou, Text: "No answer: why?", At: now, Sent: true}}}
	for text := range want {
		s.Turns = append(s.Turns, Turn{Role: RoleNote, Text: text, At: now})
	}
	if err := Save(dir, "/stores/a", []Session{s}); err != nil {
		t.Fatal(err)
	}
	kept, err := Load(dir, "/stores/a", now)
	if err != nil || len(kept) != 1 {
		t.Fatalf("Load = %+v, %v", kept, err)
	}
	for _, turn := range kept[0].Turns {
		if turn.Ends != want[turn.Text] {
			t.Errorf("%q: ends %v, want %v", turn.Text, turn.Ends, want[turn.Text])
		}
	}
}
