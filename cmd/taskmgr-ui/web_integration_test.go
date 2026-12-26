//go:build integration

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hk9890/task-manager/sdk/tasks"
)

// runMainEnv makes the test binary run as taskmgr-ui, so a test starts the
// real program as a process of its own.
const runMainEnv = "TASKMGR_UI_TEST_RUNS_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

const webDeadline = 20 * time.Second

// sandbox is the state, config and store of one test, with a fake revier
// first on PATH.
type sandbox struct {
	env   []string
	store string
	state string
}

func newSandbox(t *testing.T) sandbox {
	t.Helper()
	root := t.TempDir()
	box := sandbox{store: filepath.Join(root, "store"), state: filepath.Join(root, "state")}
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{box.store, bin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "revier"), []byte("#!/bin/sh\n[ \"$1\" != list ] || echo '[]'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASKMGR_HOME", filepath.Join(root, "home"))
	t.Setenv("TASKMGR_DIR", "")
	store, err := tasks.Init(box.store, "web")
	if err != nil {
		t.Fatalf("tasks.Init: %v", err)
	}
	if _, err := store.Create(tasks.CreateInput{Title: "Serve the board"}); err != nil {
		t.Fatalf("create an issue: %v", err)
	}
	box.env = append(os.Environ(), runMainEnv+"=1",
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"HOME="+root, "XDG_STATE_HOME="+box.state, "XDG_CONFIG_HOME="+filepath.Join(root, "config"), "TERM=xterm-256color")
	return box
}

func (b sandbox) command(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), webDeadline)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir, cmd.Env = b.store, b.env
	// A session of its own has no terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// startWeb starts --ui=web and returns the process, the address it printed and
// the rest of its output, line by line.
func (b sandbox) startWeb(t *testing.T, args ...string) (*exec.Cmd, string, *bufio.Reader) {
	t.Helper()
	// A caught signal has its default action in a child, so a suite under nohup
	// does not hand its ignored SIGHUP on.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGHUP)
	defer signal.Stop(caught)
	return startAndReadAddress(t, b.command(t, append([]string{"--ui=web"}, args...)...))
}

func startAndReadAddress(t *testing.T, cmd *exec.Cmd) (*exec.Cmd, string, *bufio.Reader) {
	t.Helper()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	lines := bufio.NewReader(stdout)
	line, err := lines.ReadString('\n')
	if err != nil {
		t.Fatalf("no address was printed: %v", err)
	}
	address := strings.TrimSpace(line)
	if !strings.HasPrefix(address, "http://") || !strings.Contains(address, ".localhost:") || !strings.Contains(address, "token=") {
		t.Fatalf("printed %q, want the address with a token", address)
	}
	return cmd, address, lines
}

// browser keeps cookies as a browser does, and leads every name to ip.
func browser(t *testing.T, ip string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip, port))
	}}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Jar: jar, Transport: transport, Timeout: webDeadline}
}

func readPage(t *testing.T, client *http.Client, address string) (status int, final, body string) {
	t.Helper()
	response, err := client.Get(address)
	if err != nil {
		t.Fatalf("get the page: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Request.URL.String(), string(data)
}

func hasIPv6() bool {
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func beforeToken(address string) string {
	base, _, _ := strings.Cut(address, "/?token=")
	return base
}

func portOf(address string) string {
	base := beforeToken(address)
	return base[strings.LastIndex(base, ":")+1:]
}

// The web interface runs with no terminal, answers on both loopback addresses,
// prints the next address once a token is used, and ends with 0 on each
// signal.
func TestWebServesTheBoardAndEndsOnEachSignal(t *testing.T) {
	for _, end := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(end.String(), func(t *testing.T) {
			box := newSandbox(t)
			cmd, address, lines := box.startWeb(t, "--port=0")

			for _, ip := range []string{"127.0.0.1", "::1"} {
				if ip == "::1" && !hasIPv6() {
					continue
				}
				client := browser(t, ip)
				status, final, body := readPage(t, client, address)
				if status != http.StatusOK || final != beforeToken(address)+"/board" || !strings.Contains(body, "Serve the board") {
					t.Fatalf("%s: %d at %s, want the board:\n%s", ip, status, final, body)
				}
				line, err := lines.ReadString('\n')
				if next := strings.TrimSpace(line); err != nil || next == address || beforeToken(next) != beforeToken(address) {
					t.Fatalf("after a login: printed %q, %v, want the next address", line, err)
				}
				address = strings.TrimSpace(line)
			}

			if err := cmd.Process.Signal(end); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err != nil {
				t.Errorf("the exit on %s: %v, want 0", end, err)
			}
		})
	}
}

// A start from an issue link prints the address of that issue, from a
// directory that is in no store.
func TestWebPrintsTheAddressOfTheIssueOfALink(t *testing.T) {
	box := newSandbox(t)
	store, err := tasks.InitCentral(t.TempDir(), "acme", "acme")
	if err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}
	created, err := store.Create(tasks.CreateInput{Title: "Open from a link"})
	if err != nil {
		t.Fatalf("create an issue: %v", err)
	}

	cmd := box.command(t, "--ui=web", "--port=0", "taskmgr://acme/issue/"+created.Issue.ID)
	cmd.Dir = t.TempDir()
	_, address, _ := startAndReadAddress(t, cmd)
	status, final, body := readPage(t, browser(t, "127.0.0.1"), address)
	if status != http.StatusOK || !strings.HasSuffix(final, "/issues/"+created.Issue.ID) || !strings.Contains(body, "<h1>Open from a link</h1>") {
		t.Errorf("%d at %s, want the issue:\n%s", status, final, body)
	}
}

// A start in a directory with no store opens on the store list, and its form
// makes a store that a later start in the directory finds.
func TestWebCreatesAStoreForItsDirectory(t *testing.T) {
	box := newSandbox(t)
	cmd := box.command(t, "--ui=web", "--port=0")
	cmd.Dir = t.TempDir()
	_, address, _ := startAndReadAddress(t, cmd)
	client := browser(t, "127.0.0.1")
	status, final, body := readPage(t, client, address)
	if status != http.StatusOK || final != beforeToken(address)+"/stores" || !strings.Contains(body, "No task-manager store for") {
		t.Fatalf("%d at %s, want the stores with the reason:\n%s", status, final, body)
	}

	_, rest, _ := strings.Cut(body, `data-store="`)
	number, _, _ := strings.Cut(rest, `"`)
	create, err := http.NewRequest(http.MethodPost, beforeToken(address)+"/stores", strings.NewReader("kind=local&prefix=made"))
	if err != nil {
		t.Fatal(err)
	}
	create.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	create.Header.Set("X-Store", number)
	response, err := client.Do(create)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent || response.Header.Get("HX-Redirect") != "/board" {
		t.Fatalf("the create: %d to %q, want 204 to the board", response.StatusCode, response.Header.Get("HX-Redirect"))
	}
	if _, err := tasks.Open(cmd.Dir); err != nil {
		t.Errorf("the directory has no store: %v", err)
	}
	if status, final, _ := readPage(t, client, beforeToken(address)+"/"); status != http.StatusOK || final != beforeToken(address)+"/board" {
		t.Errorf("after the create: %d at %s, want the board", status, final)
	}
}

// openStream opens the event stream of a board that client just read, and
// returns it with the store number of the page.
func openStream(t *testing.T, client *http.Client, address string) (*bufio.Scanner, string) {
	t.Helper()
	_, _, body := readPage(t, client, address)
	carried := func(name string) string {
		_, rest, _ := strings.Cut(body, name+`="`)
		value, _, found := strings.Cut(rest, `"`)
		if !found {
			t.Fatalf("the page has no %s:\n%s", name, body)
		}
		return value
	}
	stream, err := client.Get(beforeToken(address) + "/events?since=" + carried("data-since"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stream.Body.Close() })
	return bufio.NewScanner(stream.Body), carried("data-store")
}

func (b sandbox) writeFromAnotherProcess(t *testing.T) {
	t.Helper()
	store, err := tasks.Open(b.store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(tasks.CreateInput{Title: "Written by another process"}); err != nil {
		t.Fatal(err)
	}
}

// A write of another process reaches an open page, and an open page does not
// hold the stop up.
func TestAnOpenPageFollowsTheStoreAndTheStop(t *testing.T) {
	box := newSandbox(t)
	cmd, address, _ := box.startWeb(t, "--port=0")
	lines, _ := openStream(t, browser(t, "127.0.0.1"), address)
	box.writeFromAnotherProcess(t)
	for lines.Scan() && !strings.HasPrefix(lines.Text(), "data: issues") {
	}
	if lines.Err() != nil || lines.Text() == "" {
		t.Fatalf("the stream ended with no change of the store: %v", lines.Err())
	}

	begin := time.Now()
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("the exit: %v, want 0", err)
	}
	if took := time.Since(begin); took > 2*time.Second {
		t.Errorf("the stop took %s with a page open", took)
	}
}

// With --no-auto-refresh, a write of another process waits for Reload.
func TestNoAutoRefreshWaitsForReload(t *testing.T) {
	box := newSandbox(t)
	_, address, _ := box.startWeb(t, "--port=0", "--no-auto-refresh")
	client := browser(t, "127.0.0.1")
	lines, storeNumber := openStream(t, client, address)
	changes := make(chan struct{}, 8)
	go func() {
		defer close(changes)
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: issues") {
				changes <- struct{}{}
			}
		}
	}()

	box.writeFromAnotherProcess(t)
	select {
	case _, open := <-changes:
		t.Fatalf("before a reload: a change arrived %t, want an open stream with none", open)
	case <-time.After(2 * time.Second):
	}

	reload, err := http.NewRequest(http.MethodPost, beforeToken(address)+"/reload", nil)
	if err != nil {
		t.Fatal(err)
	}
	reload.Header.Set("X-Store", storeNumber)
	response, err := client.Do(reload)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("reload: %d, want 204", response.StatusCode)
	}
	if _, open := <-changes; !open {
		t.Error("the stream ended with no change after a reload")
	}
}

// A start from a query link prints the address of its search.
func TestWebPrintsTheAddressOfTheSearchOfALink(t *testing.T) {
	box := newSandbox(t)
	store, err := tasks.InitCentral(t.TempDir(), "acme", "acme")
	if err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}
	for title, kind := range map[string]tasks.Type{"A broken parser": "bug", "A new page": "feature"} {
		if _, err := store.Create(tasks.CreateInput{Title: title, Type: kind}); err != nil {
			t.Fatalf("create an issue: %v", err)
		}
	}

	cmd := box.command(t, "--ui=web", "--port=0", "taskmgr://acme/query?q=type%20%3D%3D%20%22bug%22")
	cmd.Dir = t.TempDir()
	_, address, _ := startAndReadAddress(t, cmd)
	status, final, body := readPage(t, browser(t, "127.0.0.1"), address)
	if status != http.StatusOK || !strings.Contains(final, "/search?") || strings.Contains(final, "token") {
		t.Errorf("%d at %s, want the search", status, final)
	}
	if !strings.Contains(body, "A broken parser") || strings.Contains(body, "A new page") || !strings.Contains(body, "<code>type == &#34;bug&#34;</code>") {
		t.Errorf("want the bug alone and the expression:\n%s", body)
	}
}

// A closing terminal sends SIGHUP more than once. The second one comes while
// the stop waits for an open connection, and does not cut the stop short.
func TestASecondHangupDoesNotCutTheStopShort(t *testing.T) {
	cmd, address, _ := newSandbox(t).startWeb(t, "--port=0")
	port := net.JoinHostPort("127.0.0.1", portOf(address))
	open, err := net.Dial("tcp4", port)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = open.Close() }()

	if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(webDeadline); ; time.Sleep(10 * time.Millisecond) {
		conn, err := net.Dial("tcp4", port)
		if err != nil {
			break
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("the port is open after SIGHUP")
		}
	}
	if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("the exit on a second SIGHUP: %v, want 0", err)
	}
}

// nohup starts a program with SIGHUP ignored, so that it outlives its
// terminal.
func TestWebUnderNohupOutlivesItsTerminal(t *testing.T) {
	box := newSandbox(t)
	cmd := box.command(t, "--ui=web", "--port=0")
	cmd.Path = "/bin/sh"
	cmd.Args = append([]string{"sh", "-c", `trap "" HUP; exec "$0" "$@"`}, cmd.Args...)
	cmd, address, _ := startAndReadAddress(t, cmd)

	if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if status, _, _ := readPage(t, browser(t, "127.0.0.1"), address); status != http.StatusOK {
		t.Errorf("status %d after SIGHUP, want the board", status)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("the exit: %v, want 0", err)
	}
}

// A bookmark of the board works after a restart, with the login of before.
func TestABookmarkWorksAfterARestart(t *testing.T) {
	box := newSandbox(t)
	first, address, _ := box.startWeb(t, "--port=0")
	client := browser(t, "127.0.0.1")
	readPage(t, client, address)
	if err := first.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := first.Wait(); err != nil {
		t.Fatal(err)
	}

	_, again, _ := box.startWeb(t, "--port="+portOf(address))
	if beforeToken(again) != beforeToken(address) {
		t.Fatalf("the address is %s after a restart, want the one of before", beforeToken(again))
	}
	if again == address {
		t.Error("the token is the same after a restart")
	}
	if status, _, body := readPage(t, client, beforeToken(address)+"/board"); status != http.StatusOK || !strings.Contains(body, "Serve the board") {
		t.Errorf("the bookmark: status %d, want the board", status)
	}
}

func TestTwoFirstStartsAtOncePrintOneName(t *testing.T) {
	box := newSandbox(t)
	addresses := make(chan string, 2)
	for range 2 {
		cmd := box.command(t, "--ui=web", "--port=0")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		go func() {
			line, _ := bufio.NewReader(stdout).ReadString('\n')
			addresses <- line
		}()
	}
	name := func(address string) string {
		before, _, _ := strings.Cut(address, ".localhost:")
		return before
	}
	if first, second := <-addresses, <-addresses; first == "" || name(first) != name(second) {
		t.Errorf("two first starts printed %q and %q", first, second)
	}
}

// With the port taken on either address the start ends before an interface
// runs.
func TestAPortInUseEndsTheStart(t *testing.T) {
	for _, taken := range []struct{ network, address string }{{"tcp4", "127.0.0.1:0"}, {"tcp6", "[::1]:0"}} {
		if taken.network == "tcp6" && !hasIPv6() {
			continue
		}
		listener, err := net.Listen(taken.network, taken.address)
		if err != nil {
			t.Fatal(err)
		}
		port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
		for _, ui := range []string{"web", "both"} {
			var stdout, stderr strings.Builder
			cmd := newSandbox(t).command(t, "--ui="+ui, "--port="+port)
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != 1 {
				t.Errorf("%s, taken on %s: exit %d, want 1", ui, taken.address, code)
			}
			if want := "port " + port + " is in use: choose another with --port"; !strings.Contains(stderr.String(), want) {
				t.Errorf("%s, taken on %s: stderr is %q, want %q", ui, taken.address, stderr.String(), want)
			}
			if stdout.Len() != 0 {
				t.Errorf("%s, taken on %s: the start drew %q", ui, taken.address, stdout.String())
			}
		}
		_ = listener.Close()
	}
}

func TestALoginFileThatOthersCanReadEndsTheStart(t *testing.T) {
	for _, ui := range []string{"web", "both"} {
		box := newSandbox(t)
		path := filepath.Join(box.state, "taskmgr-ui", "web", "login.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(map[string]string{"name": "abcdefghi1", "key": strings.Repeat("A", 26)})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr strings.Builder
		cmd := box.command(t, "--ui="+ui, "--port=0")
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != 1 || !strings.Contains(stderr.String(), path) || stdout.Len() != 0 {
			t.Errorf("%s: exit %d, stderr %q, stdout %q, want exit 1 and the file named", ui, code, stderr.String(), stdout.String())
		}
	}
}

// The server outlives its stdout: a closed pipe takes neither a line nor the
// process.
func TestWebOutlivesAClosedStdout(t *testing.T) {
	box := newSandbox(t)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := box.command(t, "--ui=web", "--port=0")
	cmd.Stdout = write
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	line, err := bufio.NewReader(read).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	_, _ = write.Close(), read.Close()

	client := browser(t, "127.0.0.1")
	address := strings.TrimSpace(line)
	readPage(t, client, address)
	time.Sleep(200 * time.Millisecond)
	if status, _, _ := readPage(t, client, beforeToken(address)+"/board"); status != http.StatusOK {
		t.Errorf("status %d after the write to the closed stdout, want 200", status)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("the exit: %v, want 0", err)
	}
}

// A ctrl+c in the terminal goes to the process group of the app. It ends the
// app, which waits for the resume, and never reaches the revier that opens the
// agent.
func TestAnInterruptOfTheAppDoesNotEndARunningRevier(t *testing.T) {
	box := newSandbox(t)
	log := filepath.Join(t.TempDir(), "revier.log")
	revier := "#!/bin/sh\ncase \"$1 $2\" in\n" +
		"'status ') printf 'project demo\\npath %s\\n' '" + box.store + "' ;;\n" +
		"'list '*) echo '[]' ;;\n" +
		"'agent new') echo demo:home:3 ;;\n" +
		"'agent wait') echo began >> '" + log + "'; sleep 1; echo ended >> '" + log + "'; echo idle ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(box.store), "bin", "revier"), []byte(revier), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := tasks.Open(box.store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(tasks.CreateInput{Title: "Linked", Labels: []string{"agent-session:s-gone"}}); err != nil {
		t.Fatal(err)
	}

	cmd, address, _ := box.startWeb(t, "--port=0")
	client := browser(t, "127.0.0.1")
	_, storeNumber := openStream(t, client, address)
	await := func(what string, reached func() bool) {
		t.Helper()
		for deadline := time.Now().Add(webDeadline / 2); !reached(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s never came", what)
			}
		}
	}
	// A label of the second in which a poll began shows after the next poll.
	await("the gone agent", func() bool {
		_, _, body := readPage(t, client, beforeToken(address)+"/agents?agent=s-gone")
		return strings.Contains(body, "/agents/resume")
	})
	resume, err := http.NewRequest(http.MethodPost, beforeToken(address)+"/agents/resume", strings.NewReader("agent=s-gone"))
	if err != nil {
		t.Fatal(err)
	}
	resume.Header.Set("X-Store", storeNumber)
	resume.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(resume)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	logged := func() string {
		data, _ := os.ReadFile(log)
		return string(data)
	}
	await("the resume", func() bool { return logged() == "began\n" })

	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("the exit: %v, want 0", err)
	}
	if got := logged(); got != "began\nended\n" {
		t.Errorf("revier logged %q, want it to end by itself", got)
	}
}
