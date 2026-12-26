//go:build integration && linux

package main

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// terminal is a pseudo-terminal a test drives the terminal interface in, and
// everything the program wrote to it.
type terminal struct {
	control *os.File
	mu      sync.Mutex
	output  bytes.Buffer
}

func ioctl(t *testing.T, file *os.File, request uintptr, argument unsafe.Pointer) {
	t.Helper()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), request, uintptr(argument)); errno != 0 {
		t.Fatalf("ioctl %#x: %v", request, errno)
	}
}

// startInTerminal starts cmd on a new terminal of 120 by 40 cells.
func startInTerminal(t *testing.T, cmd *exec.Cmd) *terminal {
	t.Helper()
	control, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal on this machine: %v", err)
	}
	t.Cleanup(func() { _ = control.Close() })
	var unlock, number int32
	ioctl(t, control, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock))
	ioctl(t, control, syscall.TIOCGPTN, unsafe.Pointer(&number))
	size := struct{ rows, columns, x, y uint16 }{40, 120, 0, 0}
	ioctl(t, control, syscall.TIOCSWINSZ, unsafe.Pointer(&size))
	side, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = side.Close() }()

	cmd.Stdin, cmd.Stdout, cmd.Stderr = side, side, side
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	screen := &terminal{control: control}
	go func() {
		buffer := make([]byte, 32<<10)
		for {
			n, err := control.Read(buffer)
			screen.mu.Lock()
			screen.output.Write(buffer[:n])
			screen.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return screen
}

func (s *terminal) send(t *testing.T, keys string) {
	t.Helper()
	if _, err := s.control.WriteString(keys); err != nil {
		t.Fatal(err)
	}
}

// awaitMatch waits until pattern is in what the program wrote after the first
// skip bytes, and returns the match and the bytes written up to then.
func (s *terminal) awaitMatch(t *testing.T, skip int, pattern *regexp.Regexp) (string, int) {
	t.Helper()
	for deadline := time.Now().Add(webDeadline); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		s.mu.Lock()
		written := s.output.Len()
		found := pattern.FindString(string(s.output.Bytes()[min(skip, written):]))
		s.mu.Unlock()
		if found != "" {
			return found, written
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Fatalf("the terminal never showed %s:\n%q", pattern, s.output.String())
	return "", 0
}

var (
	addressPattern = regexp.MustCompile(`http://[a-z0-9]{10}\.localhost:\d+/\?token=[A-Z2-7]{26}`)
	boardPattern   = regexp.MustCompile("Serve the board")
)

// The server runs beside the terminal interface, whose configuration screen
// shows the current address, and ends with it.
func TestBothServesTheBoardWhileTheTerminalInterfaceRuns(t *testing.T) {
	cmd := newSandbox(t).command(t, "--ui=both", "--port=0")
	screen := startInTerminal(t, cmd)
	address, _ := screen.awaitMatch(t, 0, addressPattern)
	_, drawn := screen.awaitMatch(t, 0, boardPattern)

	screen.send(t, "\x1bc")
	if shown, _ := screen.awaitMatch(t, drawn, addressPattern); shown != address {
		t.Errorf("the configuration screen shows %s, want %s", shown, address)
	}

	client := browser(t, "127.0.0.1")
	if status, _, body := readPage(t, client, address); status != http.StatusOK || !strings.Contains(body, "Serve the board") {
		t.Fatalf("status %d, want the board", status)
	}
	// The token is used up: the screen shows the next one with no key pressed.
	// The renderer writes only the cells that differ, so the test closes the
	// screen and opens it again to read the address whole.
	time.Sleep(300 * time.Millisecond)
	screen.mu.Lock()
	written := screen.output.Len()
	screen.mu.Unlock()
	screen.send(t, "\x1b")
	time.Sleep(300 * time.Millisecond)
	screen.send(t, "\x1bc")
	if next, _ := screen.awaitMatch(t, written, addressPattern); next == address {
		t.Error("the configuration screen shows an address that was used")
	}

	screen.send(t, "\x03")
	if err := cmd.Wait(); err != nil {
		t.Errorf("the exit: %v, want 0", err)
	}
	if conn, err := net.Dial("tcp4", "127.0.0.1:"+portOf(address)); err == nil {
		_ = conn.Close()
		t.Error("the port is open after the terminal interface ended")
	}
}

// The terminal interface alone opens no socket, and reads and makes no login
// file.
func TestTheTerminalInterfaceOpensNoPort(t *testing.T) {
	for _, args := range [][]string{nil, {"--ui=tui"}} {
		box := newSandbox(t)
		cmd := box.command(t, args...)
		screen := startInTerminal(t, cmd)
		screen.awaitMatch(t, 0, boardPattern)

		descriptors := fmt.Sprintf("/proc/%d/fd", cmd.Process.Pid)
		entries, err := os.ReadDir(descriptors)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if target, _ := os.Readlink(filepath.Join(descriptors, entry.Name())); strings.HasPrefix(target, "socket:") {
				t.Errorf("%q: the program holds a socket", args)
			}
		}
		if _, err := os.Stat(filepath.Join(box.state, "taskmgr-ui", "web")); !os.IsNotExist(err) {
			t.Errorf("%q: the login directory is there: %v", args, err)
		}

		screen.send(t, "\x03")
		if err := cmd.Wait(); err != nil {
			t.Errorf("%q: the exit: %v, want 0", args, err)
		}
	}
}
