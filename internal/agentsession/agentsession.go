// Package agentsession keeps the agent conversations of a store on this
// machine: one file per store, so a conversation and its transcript outlive
// the app. A conversation on one issue is also linked to it by the issue's
// link label; one on several issues, or on none, is found only here.
// Standard library only.
package agentsession

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxAge is how long a conversation is kept after its last turn.
const MaxAge = 30 * 24 * time.Hour

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// Turn is one prompt of the operator or one answer of the agent.
type Turn struct {
	Role string    `json:"role"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// Sent marks a prompt the agent took: only a sent prompt waits for an
	// answer.
	Sent bool `json:"sent,omitempty"`
}

// The roles of a turn.
const (
	RoleYou   = "you"
	RoleAgent = "agent"
	RoleNote  = "note"
)

// Session is one conversation: the host session it holds, what it is about,
// and its turns.
type Session struct {
	Session   string   `json:"session"`
	Title     string   `json:"title"`
	IssueIDs  []string `json:"issue_ids,omitempty"`
	MayChange bool     `json:"may_change,omitempty"`
	// ContextSent marks a conversation whose agent took a prompt with its
	// context: later prompts leave the context out.
	ContextSent bool `json:"context_sent,omitempty"`
	// NamedIssues is the issues that the prompts the agent took named. IssueIDs
	// can hold one that no prompt named: the issue the conversation opened on.
	NamedIssues []string  `json:"named_issues,omitempty"`
	Turns       []Turn    `json:"turns,omitempty"`
	Created     time.Time `json:"created"`
	// Updated is the time of the last turn: MaxAge and the order of the list
	// count from it.
	Updated time.Time `json:"updated"`
	// Revised is the time of the last change of the agent or of a prompt's
	// delivery (Revise). It is zero in a file written before it was kept.
	Revised time.Time `json:"revised,omitzero"`
}

// Revise records that the conversation changed now: of two copies with the
// same last turn, a save keeps the one revised last. Call it when a prompt,
// its delivery or its answer changes the conversation. Do not call it for what
// one window adds by itself, such as the note of a refused prompt: that copy
// can be older than the one on disk.
func (s *Session) Revise() { s.Revised = time.Now() }

// newerThan reports whether s holds the later turn or, with the same last
// turn, the later revision.
func (s Session) newerThan(other Session) bool {
	if !s.Updated.Equal(other.Updated) {
		return s.Updated.After(other.Updated)
	}
	return s.Revised.After(other.Revised)
}

type storeFile struct {
	Store    string    `json:"store"`
	Sessions []Session `json:"sessions"`
}

// path is the file of the store at storeDir: a hash of the path names it,
// and the file names the path inside.
func path(dir, storeDir string) string {
	sum := sha256.Sum256([]byte(storeDir))
	return filepath.Join(dir, hex.EncodeToString(sum[:8])+".json")
}

// Load returns the conversations of the store at storeDir kept in dir, in
// the order they were saved, without those older than MaxAge at now. A store
// with no file has none.
func Load(dir, storeDir string, now time.Time) ([]Session, error) {
	data, err := os.ReadFile(path(dir, storeDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file storeFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("read agent sessions: %w", err)
	}
	kept := file.Sessions[:0]
	for _, s := range file.Sessions {
		if now.Sub(s.Updated) <= MaxAge {
			kept = append(kept, s)
		}
	}
	return kept, nil
}

// saveMu lets one change of a session file run at a time in the process,
// whichever Saver makes it.
var saveMu sync.Mutex

// Saver saves the snapshots of one instance of the app, which numbers them.
// Two instances in one process each hold their own. The zero value is ready
// to use.
type Saver struct {
	// written is the number of the last snapshot written to each file.
	written map[string]int
}

// SaveNewest is Save for the snapshot numbered gen, one save at a time: a
// snapshot older than one this Saver already wrote for the store is dropped.
// Saves run in the background, in no order. The snapshot is merged with the
// file: a conversation another instance wrote meanwhile stays, and of one
// both hold the newer copy wins (Session.newerThan). A file that does not
// read is not written over.
func (v *Saver) SaveNewest(dir, storeDir string, gen int, sessions []Session) error {
	saveMu.Lock()
	defer saveMu.Unlock()
	target := path(dir, storeDir)
	if gen <= v.written[target] {
		return nil
	}
	onDisk, err := Load(dir, storeDir, time.Now())
	if err != nil {
		return err
	}
	if err := Save(dir, storeDir, merge(sessions, onDisk)); err != nil {
		return err
	}
	if v.written == nil {
		v.written = make(map[string]int)
	}
	v.written[target] = gen
	return nil
}

// Amend applies change to the kept conversation created at created, in the
// file of the store at storeDir, one save at a time with SaveNewest. A
// conversation of a store the app left meanwhile is amended so.
func Amend(dir, storeDir string, created time.Time, change func(*Session)) error {
	saveMu.Lock()
	defer saveMu.Unlock()
	sessions, err := Load(dir, storeDir, time.Now())
	if err != nil {
		return err
	}
	want := key(Session{Created: created})
	for i := range sessions {
		if key(sessions[i]) == want {
			change(&sessions[i])
			sessions[i].Revise()
			return Save(dir, storeDir, sessions)
		}
	}
	return nil
}

// merge is ours with each conversation of theirs that ours does not hold,
// and the newer copy where both hold one: ours, when neither is newer.
func merge(ours, theirs []Session) []Session {
	out := append([]Session(nil), ours...)
	index := make(map[string]int, len(out))
	for i, s := range out {
		index[key(s)] = i
	}
	for _, s := range theirs {
		i, ok := index[key(s)]
		switch {
		case !ok:
			out = append(out, s)
		case s.newerThan(out[i]):
			out[i] = s
		}
	}
	return out
}

// key tells one conversation from another: the moment it was created, which
// stays as its host session comes and changes; the session where a
// conversation was kept with no creation time.
func key(s Session) string {
	if s.Created.IsZero() {
		return "s:" + s.Session
	}
	return "c:" + s.Created.UTC().Format(time.RFC3339Nano)
}

// Save writes the conversations of the store at storeDir to dir, readable by
// the operator alone. It writes a temporary file and renames it, so a crash
// leaves the old file whole.
func Save(dir, storeDir string, sessions []Session) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	data, err := json.MarshalIndent(storeFile{Store: storeDir, Sessions: sessions}, "", "  ")
	if err != nil {
		return err
	}
	target := path(dir, storeDir)
	tmp, err := os.CreateTemp(dir, ".sessions-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(fileMode)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), target)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}
