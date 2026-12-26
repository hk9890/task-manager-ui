package web

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestTheFirstStartMakesTheLoginFile(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "taskmgr-ui", "web")
	first, err := loadLogin(dir)
	if err != nil {
		t.Fatalf("loadLogin: %v", err)
	}
	if !namePattern.MatchString(first.Name) || !keyPattern.MatchString(first.Key) {
		t.Errorf("the login %+v has the wrong form", first)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, "login.json"): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has the mode %04o, want %04o", path, got, want)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the directory holds %v, want the login file alone", entries)
	}

	again, err := loadLogin(dir)
	if err != nil || again != first {
		t.Errorf("the second start got %+v, %v, want the first login", again, err)
	}
}

// Of two first starts that both found no file, the second takes the login of
// the first. A rename in makeLogin replaces it and fails this test each time.
func TestTwoFirstStartsAgree(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "web", loginFile)
	if err := makeLogin(path); err != nil {
		t.Fatalf("the first start: %v", err)
	}
	first, err := readLogin(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := makeLogin(path); err != nil {
		t.Fatalf("the second start: %v", err)
	}
	if second, err := readLogin(path); err != nil || second != first {
		t.Errorf("the second start replaced the login: %+v, %v", second, err)
	}
}

func TestFirstStartsAtOnceAgree(t *testing.T) {
	t.Parallel()

	for range 20 {
		dir := filepath.Join(t.TempDir(), "web")
		var got [8]login
		var starts sync.WaitGroup
		for i := range got {
			starts.Go(func() {
				var err error
				if got[i], err = loadLogin(dir); err != nil {
					t.Errorf("loadLogin: %v", err)
				}
			})
		}
		starts.Wait()
		for _, one := range got {
			if one != got[0] {
				t.Fatalf("two starts got %+v and %+v", got[0], one)
			}
		}
	}
}

// A file that the app cannot use ends the start with its name, and stays as it
// is.
func TestALoginFileThatCannotBeUsedStaysAsItIs(t *testing.T) {
	t.Parallel()

	const good = `{"name":"abcdefghi1","key":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"}`
	for name, tc := range map[string]struct {
		data string
		mode os.FileMode
		want string
	}{
		"others can read it":  {good, 0o644, "mode 0644"},
		"others can write it": {good, 0o602, "mode 0602"},
		"the group reads it":  {good, 0o640, "mode 0640"},
		"it does not parse":   {"{", 0o600, "does not parse"},
		"it is empty":         {"", 0o600, "does not parse"},
		"a wrong name":        {strings.Replace(good, "abcdefghi1", "evil.example/", 1), 0o600, "its name"},
		"a name too short":    {strings.Replace(good, "abcdefghi1", "abc", 1), 0o600, "its name"},
		"a wrong key":         {strings.Replace(good, "ABCDEFGH", "abc", 1), 0o600, "its key"},
		"no key":              {`{"name":"abcdefghi1"}`, 0o600, "its key"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, loginFile)
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tc.mode); err != nil {
				t.Fatal(err)
			}

			_, err := Listen(Options{Dir: dir})
			if err == nil {
				t.Fatal("the start took the file")
			}
			for _, want := range []string{path, tc.want, "delete the file"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error %q does not say %q", err, want)
				}
			}
			if strings.Contains(err.Error(), "ABCDEFGH") {
				t.Errorf("the error shows the key: %q", err)
			}
			data, readErr := os.ReadFile(path)
			info, statErr := os.Stat(path)
			if readErr != nil || statErr != nil || string(data) != tc.data || info.Mode().Perm() != tc.mode {
				t.Errorf("the start changed the file: %q, %v", data, info.Mode())
			}
		})
	}
}
