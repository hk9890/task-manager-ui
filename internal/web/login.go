package web

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

const (
	loginFile = "login.json"

	loginDirMode  = 0o700
	loginFileMode = 0o600
)

// login is what the login file keeps, so that a bookmark and a login survive a
// restart. Name is the first label of the host name, and Key the value of the
// cookie of a browser that is logged in. Key is a secret: it goes into no URL
// and no log.
type login struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

// nameLength is the length of the random host name, of nameLetters.
const (
	nameLength  = 10
	nameLetters = "abcdefghijklmnopqrstuvwxyz0123456789"
)

var (
	namePattern = regexp.MustCompile("^[a-z0-9]{10}$")
	// keyPattern is the form of rand.Text.
	keyPattern = regexp.MustCompile("^[A-Z2-7]{26,}$")
)

// loadLogin reads the login file in dir, and makes it first when there is
// none. It never changes a file that is there: one that it cannot use is an
// error, which names the file.
func loadLogin(dir string) (login, error) {
	path := filepath.Join(dir, loginFile)
	kept, err := readLogin(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err = makeLogin(path); err == nil {
			kept, err = readLogin(path)
		}
	}
	if err != nil {
		return login{}, fmt.Errorf("cannot use the login file %q of the web interface: %w; delete the file to get a new address at the next start", path, err)
	}
	return kept, nil
}

func readLogin(path string) (login, error) {
	info, err := os.Stat(path)
	if err != nil {
		return login{}, err
	}
	if !info.Mode().IsRegular() {
		return login{}, errors.New("it is not a regular file")
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		return login{}, fmt.Errorf("others than its owner can read or write it (mode %04o, want %04o)", mode, loginFileMode)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Geteuid() {
		return login{}, errors.New("it belongs to another user")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return login{}, err
	}
	var kept login
	if err := json.Unmarshal(data, &kept); err != nil {
		return login{}, errors.New("it does not parse as JSON")
	}
	if !namePattern.MatchString(kept.Name) {
		return login{}, errors.New("its name is not ten lower-case letters and digits")
	}
	if !keyPattern.MatchString(kept.Key) {
		return login{}, errors.New("its key has the wrong form")
	}
	return kept, nil
}

// makeLogin writes a new login to path, unless a file is there. The hard link
// makes the whole file appear at once and fails where one exists, so of two
// first starts the second reads the login of the first. A rename would
// replace it.
func makeLogin(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, loginDirMode); err != nil {
		return err
	}
	data, err := json.Marshal(login{Name: randomName(), Key: rand.Text()})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".login-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(loginFileMode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err == nil {
		if err = os.Link(tmp.Name(), path); errors.Is(err, fs.ErrExist) {
			err = nil
		}
	}
	return errors.Join(err, os.Remove(tmp.Name()))
}

func randomName() string {
	name := make([]byte, 0, nameLength)
	// The bytes above the last multiple of the alphabet are left out, so that
	// each letter is equally likely.
	limit := byte(256 - 256%len(nameLetters))
	for one := make([]byte, 1); len(name) < nameLength; {
		_, _ = rand.Read(one)
		if one[0] < limit {
			name = append(name, nameLetters[int(one[0])%len(nameLetters)])
		}
	}
	return string(name)
}
