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
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// MaxAge is how long a conversation is kept after its last turn.
const MaxAge = 30 * 24 * time.Hour

const (
	dirMode  = 0o700
	fileMode = 0o600

	// lockWait is how long a change waits for the other ones of its store. It is
	// limited because a process that is suspended in a change keeps the lock.
	lockWait = 2 * time.Second
	lockPoll = 5 * time.Millisecond
)

// Turn is one prompt of the operator or one answer of the agent.
type Turn struct {
	Role string    `json:"role"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// Sent marks a prompt the agent took: only a sent prompt waits for an
	// answer.
	Sent bool `json:"sent,omitempty"`
	// Ends marks a note in place of an answer: the prompt before it waits for
	// none any more.
	Ends bool `json:"ends,omitempty"`
}

// The roles of a turn.
const (
	RoleYou   = "you"
	RoleAgent = "agent"
	RoleNote  = "note"
)

// The texts of a note in place of an answer. Load knows a note of a file
// written before Turn.Ends was kept by them.
const (
	NoAnswerPrefix = "No answer: "
	WaitsForYou    = waitsPrefix + ": Terminal brings it to the front."

	// The rest of WaitsForYou was another text in an older version.
	waitsPrefix = "The agent waits for you in its tab"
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
	// Empty is none, and nil not recorded: a file written before it was kept
	// (Load).
	NamedIssues []string  `json:"named_issues,omitzero"`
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
// same last turn, the one revised last is the newer (Merge). Call it when a
// prompt, its delivery or its answer changes the conversation. Do not call it
// for what one window adds by itself, such as the note of a refused prompt:
// that copy can be older than the one on disk.
func (s *Session) Revise() { s.Revised = time.Now() }

// newerThan reports whether s holds the later turn or, with the same last
// turn, the later revision.
func (s Session) newerThan(other Session) bool {
	if !s.Updated.Equal(other.Updated) {
		return s.Updated.After(other.Updated)
	}
	return s.Revised.After(other.Revised)
}

// Same reports whether s and other are two copies of one conversation.
func (s Session) Same(other Session) bool { return key(s) == key(other) }

// Merge joins two copies of one conversation: the turns of both, in the order
// of their time, and the rest of the newer copy, s when neither is newer. What
// either copy told the one agent of both, that agent knows.
func (s Session) Merge(other Session) Session {
	newer, older := s, other
	if other.newerThan(s) {
		newer, older = other, s
	}
	newer.Turns = joinTurns(newer.Turns, older.Turns)
	if newer.Session == "" {
		newer.Session = older.Session
	}
	if newer.Session == older.Session {
		newer.ContextSent = newer.ContextSent || older.ContextSent
		newer.NamedIssues = slices.Clone(newer.NamedIssues)
		if newer.NamedIssues == nil {
			newer.NamedIssues = older.NamedIssues
		}
		for _, id := range older.NamedIssues {
			if !slices.Contains(newer.NamedIssues, id) {
				newer.NamedIssues = append(newer.NamedIssues, id)
			}
		}
	}
	return newer
}

// Answer adds t, the answer to the last prompt or the note in its place, unless
// it is there already: another instance that waited for it can have added it.
func (s *Session) Answer(t Turn) {
	for _, held := range slices.Backward(s.Turns) {
		if held.Role == RoleYou {
			break
		}
		if held.Role == t.Role && held.Text == t.Text {
			return
		}
	}
	s.Turns = append(s.Turns, t)
}

// joinTurns is turns with each one of others that it does not hold, in the
// order of their time. Two instances that wait for one answer each record it
// at a time of their own, so an answer or a note is the same turn when it says
// the same after the same prompt.
func joinTurns(turns, others []Turn) []Turn {
	prompted := func(at time.Time) time.Time {
		var last time.Time
		for _, t := range slices.Concat(turns, others) {
			if t.Role == RoleYou && !t.At.After(at) && t.At.After(last) {
				last = t.At
			}
		}
		return last
	}
	joined := slices.Clone(turns)
	for _, t := range others {
		at := slices.IndexFunc(turns, func(held Turn) bool {
			return held.Role == t.Role && held.Text == t.Text &&
				(held.At.Equal(t.At) || t.Role != RoleYou && prompted(held.At).Equal(prompted(t.At)))
		})
		if at < 0 {
			joined = append(joined, t)
			continue
		}
		joined[at].Sent = joined[at].Sent || t.Sent
	}
	if len(joined) > len(turns) {
		slices.SortStableFunc(joined, func(a, b Turn) int { return a.At.Compare(b.At) })
	}
	return joined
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
// with no file has none. A conversation kept before NamedIssues was has named
// the issues it is about, and a note kept before Turn.Ends was is known by its
// text.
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
			if s.ContextSent && s.NamedIssues == nil {
				s.NamedIssues = slices.Clone(s.IssueIDs)
			}
			for i, t := range s.Turns {
				if t.Role == RoleNote && (strings.HasPrefix(t.Text, NoAnswerPrefix) || strings.HasPrefix(t.Text, waitsPrefix)) {
					s.Turns[i].Ends = true
				}
			}
			kept = append(kept, s)
		}
	}
	return kept, nil
}

// flock is a variable so that a test can stand in for a file system without locks.
var flock = syscall.Flock

// withoutFlock is the lock of every store where the file system has none.
var withoutFlock sync.Mutex

// lockedStore is the session file of one store during one change.
type lockedStore struct {
	dir, storeDir string
	// lock is the locked file, nil where withoutFlock is held in its place.
	lock *os.File
}

func (l lockedStore) unlock() {
	if l.lock == nil {
		withoutFlock.Unlock()
		return
	}
	_ = l.lock.Close()
}

// save is Save under the lock. Every temporary file with the name of the store was
// written under the lock, so one that is there now is of a process that ended in
// the middle of a save: it holds every transcript, and goes, here or at the next
// save when that fails. With no file lock another process can be writing one, so
// nothing is deleted, and this save gives its own the name that no save deletes.
func (l lockedStore) save(sessions []Session) error {
	if l.lock == nil {
		return Save(l.dir, l.storeDir, sessions)
	}
	prefix := filepath.Base(path(l.dir, l.storeDir)) + ".tmp-"
	entries, _ := os.ReadDir(l.dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			_ = os.Remove(filepath.Join(l.dir, entry.Name()))
		}
	}
	return replace(l.dir, l.storeDir, prefix+"*", sessions)
}

// lockStore keeps every other change, of this process and of another one, from
// the session file of the store at storeDir until its unlock runs, or the process
// ends. The lock belongs to the open file, so each change opens its own. It is
// on a file beside the session file, which stays: Save replaces the session
// file, and with it a lock on it.
//
// On a file system that has no locks it keeps out the changes of this process
// alone.
func lockStore(dir, storeDir string) (lockedStore, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return lockedStore{}, err
	}
	lock, err := os.OpenFile(path(dir, storeDir)+".lock", os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return lockedStore{}, err
	}
	for deadline := time.Now().Add(lockWait); ; time.Sleep(lockPoll) {
		err = flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return lockedStore{dir: dir, storeDir: storeDir, lock: lock}, nil
		}
		if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.ENOLCK) {
			_ = lock.Close()
			withoutFlock.Lock()
			return lockedStore{dir: dir, storeDir: storeDir}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(deadline) {
			return lockedStore{}, errors.Join(fmt.Errorf("lock %s: %w", lock.Name(), err), lock.Close())
		}
	}
}

// Saver saves the snapshots of one instance of the app, which numbers them.
// Two instances in one process each hold their own. The zero value is ready
// to use.
type Saver struct {
	// written is the number of the last snapshot written to each file. mu guards
	// the map alone, never a wait for the lock of a store: that would hold back
	// the saves of the other stores.
	mu      sync.Mutex
	written map[string]int
}

// SaveNewest is Save for the snapshot numbered gen, one save at a time: a
// snapshot older than one this Saver already wrote for the store is dropped.
// Saves run in the background, in no order. The snapshot is merged with the
// file: a conversation another instance wrote meanwhile stays, and of one
// both hold the two copies are joined (Session.Merge). A file that does not
// read is not written over.
func (v *Saver) SaveNewest(dir, storeDir string, gen int, sessions []Session) error {
	locked, err := lockStore(dir, storeDir)
	if err != nil {
		return err
	}
	defer locked.unlock()
	target := path(dir, storeDir)
	if gen <= v.lastWritten(target) {
		return nil
	}
	onDisk, err := Load(dir, storeDir, time.Now())
	if err != nil {
		return err
	}
	if err := locked.save(merge(sessions, onDisk)); err != nil {
		return err
	}
	v.recordWritten(target, gen)
	return nil
}

func (v *Saver) lastWritten(target string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.written[target]
}

func (v *Saver) recordWritten(target string, gen int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.written == nil {
		v.written = make(map[string]int)
	}
	v.written[target] = gen
}

// Amend joins held, a copy of one conversation, to the file of the store at
// storeDir, as SaveNewest does, and applies change to the result, one save at a
// time with SaveNewest. A conversation of a store the app left meanwhile is
// amended so: the file can lack it, or its last prompt, after a save that failed.
func Amend(dir, storeDir string, held Session, change func(*Session)) error {
	locked, err := lockStore(dir, storeDir)
	if err != nil {
		return err
	}
	defer locked.unlock()
	onDisk, err := Load(dir, storeDir, time.Now())
	if err != nil {
		return err
	}
	sessions := merge(onDisk, []Session{held})
	amended := &sessions[slices.IndexFunc(sessions, held.Same)]
	change(amended)
	amended.Revise()
	return locked.save(sessions)
}

// merge is ours with each conversation of theirs that ours does not hold,
// and the two copies joined where both hold one (Session.Merge).
func merge(ours, theirs []Session) []Session {
	out := append([]Session(nil), ours...)
	index := make(map[string]int, len(out))
	for i, s := range out {
		index[key(s)] = i
	}
	for _, s := range theirs {
		if i, ok := index[key(s)]; ok {
			out[i] = out[i].Merge(s)
		} else {
			out = append(out, s)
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
// leaves the old file whole. The data is synced before the rename, so a power
// loss does not leave the name on an empty file. It does not read the file
// first and takes no lock: SaveNewest and Amend change a file that another
// instance can hold.
func Save(dir, storeDir string, sessions []Session) error {
	return replace(dir, storeDir, ".sessions-*", sessions)
}

// replace is Save with the name of the temporary file, as os.CreateTemp takes it.
func replace(dir, storeDir, temporary string, sessions []Session) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	data, err := json.MarshalIndent(storeFile{Store: storeDir, Sessions: sessions}, "", "  ")
	if err != nil {
		return err
	}
	target := path(dir, storeDir)
	tmp, err := os.CreateTemp(dir, temporary)
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(fileMode)
	}
	if err == nil {
		err = tmp.Sync()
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
