//go:build integration

package agentsession

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// saveInDirEnv and saveAsEnv make the test binary run as an instance of the app
// that saves conversations: the directory it saves them in, and its name.
const (
	saveInDirEnv = "AGENTSESSION_TEST_SAVE_IN_DIR"
	saveAsEnv    = "AGENTSESSION_TEST_SAVE_AS"
)

const savesPerProcess = 20

// Two processes that save at the same time lose no conversation and no
// amendment. Each snapshot holds its new conversation alone, so no later save
// repairs a loss.
func TestTwoProcessesOnOneStoreLoseNothing(t *testing.T) {
	if dir := os.Getenv(saveInDirEnv); dir != "" {
		saveAsProcess(t, dir, os.Getenv(saveAsEnv))
		return
	}
	dir := t.TempDir()
	names := []string{"tui", "web"}
	var starts []io.WriteCloser
	var processes []*exec.Cmd
	for _, name := range names {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), saveInDirEnv+"="+dir, saveAsEnv+"="+name)
		cmd.Stderr = os.Stderr
		start, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if line, err := bufio.NewReader(out).ReadString('\n'); line != "ready\n" {
			t.Fatalf("process %s said %q, %v; want ready", name, line, err)
		}
		starts, processes = append(starts, start), append(processes, cmd)
	}
	for _, start := range starts {
		if err := start.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for i, cmd := range processes {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("process %s: %v", names[i], err)
		}
	}

	kept, err := Load(dir, "/stores/a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	amended := make(map[string]bool)
	for _, s := range kept {
		amended[s.Title] = s.Session == "session of "+s.Title
	}
	for _, name := range names {
		for i := range savesPerProcess {
			title := fmt.Sprintf("%s %d", name, i)
			if done, held := amended[title]; !held {
				t.Errorf("conversation %q is lost", title)
			} else if !done {
				t.Errorf("the amendment of %q is lost", title)
			}
		}
	}
}

// saveAsProcess saves conversations and amends each, from the time that the
// standard input ends.
func saveAsProcess(t *testing.T, dir, name string) {
	fmt.Println("ready")
	if _, err := io.ReadAll(os.Stdin); err != nil {
		t.Fatal(err)
	}
	var saver Saver
	for i := range savesPerProcess {
		title, now := fmt.Sprintf("%s %d", name, i), time.Now()
		saved := Session{Title: title, Created: now, Updated: now}
		if err := saver.SaveNewest(dir, "/stores/a", i+1, []Session{saved}); err != nil {
			t.Fatal(err)
		}
		if err := Amend(dir, "/stores/a", saved, func(s *Session) { s.Session = "session of " + title }); err != nil {
			t.Fatal(err)
		}
	}
}

// A process that is suspended in a change keeps the lock. The change of another
// one then fails after a limited time, and the next one succeeds when the lock
// is free. The lock is taken through a second open file, as another process
// takes it.
func TestAChangeGivesUpOnALockThatStaysHeld(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	held, err := lockStore(dir, "/stores/a")
	if err != nil {
		t.Fatal(err)
	}
	saved := Session{Session: "s-1", Created: now, Updated: now}
	var saver Saver
	save := func() error { return saver.SaveNewest(dir, "/stores/a", 1, []Session{saved}) }
	amend := func() error { return Amend(dir, "/stores/a", saved, func(s *Session) { s.Session = "s-2" }) }

	for name, change := range map[string]func() error{"SaveNewest": save, "Amend": amend} {
		began := time.Now()
		if err := change(); !errors.Is(err, syscall.EWOULDBLOCK) || !strings.Contains(err.Error(), path(dir, "/stores/a")+".lock") {
			t.Errorf("%s under a held lock = %v, want an error that names the lock file", name, err)
		}
		if took := time.Since(began); took > 2*lockWait {
			t.Errorf("%s gave up after %v, want about %v", name, took, lockWait)
		}
	}

	held.unlock()
	if err := errors.Join(save(), amend()); err != nil {
		t.Fatalf("after the release: %v", err)
	}
	if kept, err := Load(dir, "/stores/a", now); err != nil || len(kept) != 1 || kept[0].Session != "s-2" {
		t.Errorf("Load = %+v, %v; want the conversation amended", kept, err)
	}
}

// A lock that stays held costs each save its own wait and no more: the saves
// behind it do not add up, and a save of another store does not wait at all.
func TestAHeldLockDelaysNoSaveBehindIt(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	held, err := lockStore(dir, "/stores/a")
	if err != nil {
		t.Fatal(err)
	}
	defer held.unlock()
	var saver Saver
	save := func(storeDir string, gen int) error {
		return saver.SaveNewest(dir, storeDir, gen, []Session{{Session: "s-1", Created: now, Updated: now}})
	}

	began := time.Now()
	blocked := make(chan error)
	const saves = 4
	for i := range saves {
		go func() { blocked <- save("/stores/a", i+1) }()
	}
	time.Sleep(10 * lockPoll)
	if err := save("/stores/b", 1); err != nil {
		t.Errorf("a save of the store with a free lock: %v", err)
	}
	if took := time.Since(began); took >= lockWait {
		t.Errorf("a save of the store with a free lock ended after %v, want it before the others give up", took)
	}
	for range saves {
		if err := <-blocked; !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Errorf("a save under a held lock = %v, want the lock refused", err)
		}
	}
	if took := time.Since(began); took >= 2*lockWait {
		t.Errorf("%d saves gave up after %v, want about %v together", saves, took, lockWait)
	}
}

// A process that ends in the middle of a save leaves its temporary file, which holds
// every transcript. The next save of the store deletes it. It leaves one of another
// store, and one written without the lock: a process can be writing it.
func TestASaveDeletesWhatACutSaveOfItsStoreLeft(t *testing.T) {
	leave := func(dir string) (cut string, others []string) {
		cut = path(dir, "/stores/a") + ".tmp-1"
		others = []string{path(dir, "/stores/b") + ".tmp-1", filepath.Join(dir, ".sessions-1")}
		for _, name := range append(others, cut) {
			if err := os.WriteFile(name, []byte("{"), fileMode); err != nil {
				t.Fatal(err)
			}
		}
		return cut, others
	}
	left := func(name string) bool {
		_, err := os.Stat(name)
		return err == nil
	}
	saved := Session{Session: "s-1", Created: time.Now(), Updated: time.Now()}
	changes := map[string]func(dir string) error{
		"SaveNewest": func(dir string) error { return new(Saver).SaveNewest(dir, "/stores/a", 1, []Session{saved}) },
		"Amend":      func(dir string) error { return Amend(dir, "/stores/a", saved, func(*Session) {}) },
	}
	for name, change := range changes {
		dir := t.TempDir()
		cut, others := leave(dir)
		if err := change(dir); err != nil {
			t.Fatal(err)
		}
		if left(cut) || !left(others[0]) || !left(others[1]) {
			t.Errorf("%s: the cut save is left: %v, the others: %v, %v; want the others alone", name, left(cut), left(others[0]), left(others[1]))
		}
	}

	refuseLocks(t, syscall.ENOLCK)
	for name, change := range changes {
		dir := t.TempDir()
		cut, _ := leave(dir)
		if err := change(dir); err != nil {
			t.Fatal(err)
		}
		if !left(cut) {
			t.Errorf("%s with no file lock deleted a file that another process can be writing", name)
		}
	}
}

// refuseLocks makes every lock fail with err until the test ends.
func refuseLocks(t *testing.T, err error) {
	t.Helper()
	flock = func(int, int) error { return err }
	t.Cleanup(func() { flock = syscall.Flock })
}

// A file system with no locks still keeps the conversations. Another failure of
// the lock fails the change.
func TestAChangeNeedsNoLockWhereTheFileSystemHasNone(t *testing.T) {
	for _, tc := range []struct {
		err   error
		saves bool
	}{
		{syscall.ENOLCK, true},
		{syscall.ENOTSUP, true},
		{syscall.EOPNOTSUPP, true},
		{syscall.ENOSYS, true},
		{syscall.EIO, false},
	} {
		refuseLocks(t, tc.err)
		dir, now := t.TempDir(), time.Now()
		saved := Session{Session: "s-1", Created: now, Updated: now}
		var saver Saver
		if err := saver.SaveNewest(dir, "/stores/a", 1, []Session{saved}); (err == nil) != tc.saves {
			t.Errorf("SaveNewest where a lock fails with %q = %v, want a save: %v", tc.err, err, tc.saves)
		}
		if err := Amend(dir, "/stores/a", saved, func(s *Session) { s.Session = "s-2" }); (err == nil) != tc.saves {
			t.Errorf("Amend where a lock fails with %q = %v, want a save: %v", tc.err, err, tc.saves)
		}
		if kept, err := Load(dir, "/stores/a", now); err != nil || tc.saves != (len(kept) == 1 && kept[0].Session == "s-2") {
			t.Errorf("where a lock fails with %q, Load = %+v, %v; want the conversation amended: %v", tc.err, kept, err, tc.saves)
		}
	}
}

// The changes of one process keep each other out through the file lock, as two
// processes do, and without it on a file system that has no locks.
func TestTwoSaversAtTheSameTimeLoseNothing(t *testing.T) {
	t.Run("file lock", twoSaversLoseNothing)
	t.Run("no file lock", func(t *testing.T) {
		refuseLocks(t, syscall.ENOLCK)
		twoSaversLoseNothing(t)
	})
}

func twoSaversLoseNothing(t *testing.T) {
	dir := t.TempDir()
	const saves = 20
	var done sync.WaitGroup
	for _, name := range []string{"tui", "web"} {
		done.Go(func() {
			var saver Saver
			for i := range saves {
				title, now := fmt.Sprintf("%s %d", name, i), time.Now()
				if err := saver.SaveNewest(dir, "/stores/a", i+1, []Session{{Session: title, Title: title, Created: now, Updated: now}}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	done.Wait()
	if kept, err := Load(dir, "/stores/a", time.Now()); err != nil || len(kept) != 2*saves {
		t.Errorf("Load = %d conversations, %v; want %d", len(kept), err, 2*saves)
	}
}
