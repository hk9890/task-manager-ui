package web

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

const testPort = 8275

// logBuffer is a log that a test reads while the server writes it.
type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// records is the records with message, decoded.
func (b *logBuffer) records(t *testing.T, message string) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(b.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if record["msg"] == message {
			found = append(found, record)
		}
	}
	return found
}

type harness struct {
	*Server
	repo     *fakes.TrackedRepository
	launcher *fakes.FakeLauncher
	agents   *fakes.FakeAgentHost
	catalog  *fakes.FakeStoreCatalog
	logged   *logBuffer
}

// newHarness is a server with the login file of dir, over a repository of its
// own. dir belongs to one test: never the state directory of who runs it.
func newHarness(t *testing.T, dir string, edit ...func(*Options)) *harness {
	t.Helper()
	h := &harness{repo: fakes.NewTracked(), launcher: &fakes.FakeLauncher{}, agents: &fakes.FakeAgentHost{}, catalog: &fakes.FakeStoreCatalog{}, logged: &logBuffer{}}
	services, err := core.NewServicesWithLauncher(h.repo, config.Default(), h.launcher)
	if err != nil {
		t.Fatalf("NewServicesWithLauncher: %v", err)
	}
	services.Agents = h.agents
	services.StoreCatalog = h.catalog
	services.StoreName = "demo"
	services.ActiveStorePath = "/stores/demo"
	services.ConfigPath = filepath.Join(dir, "config.yaml")
	services.Logger = slog.New(slog.NewJSONHandler(h.logged, &slog.HandlerOptions{Level: slog.LevelDebug}))

	opts := Options{Services: services, Dir: dir, Port: testPort}
	for _, change := range edit {
		change(&opts)
	}
	kept, err := loadLogin(opts.Dir)
	if err != nil {
		t.Fatalf("loadLogin: %v", err)
	}
	h.Server = newServer(opts, kept, testPort)
	t.Cleanup(func() { h.Shutdown(func(string) {}) })
	return h
}

func (h *harness) seed(id, title, status string) {
	h.repo.Memory.Seed(memoryrepo.Issue{ID: id, Title: title, Status: status, Type: "task", Priority: 2})
}

// request is a request as the browser of the operator sends it from a page of
// the server, logged in.
func (h *harness) request(method, target string) *http.Request {
	r := httptest.NewRequest(method, h.origin()+target, nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: h.login.Key})
	if method != http.MethodGet && method != http.MethodHead {
		r.Header.Set("Origin", h.origin())
		r.Header.Set(storeHeader, h.currentStore().number)
	}
	return r
}

func (h *harness) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.http.Handler.ServeHTTP(w, r)
	return w
}

func (h *harness) get(target string) *httptest.ResponseRecorder {
	return h.do(h.request(http.MethodGet, target))
}

// post sends a form as a page of the open store does.
func (h *harness) post(target string, fields url.Values) *httptest.ResponseRecorder {
	r := h.request(http.MethodPost, target)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("HX-Request", "true")
	r.Body = io.NopCloser(strings.NewReader(fields.Encode()))
	return h.do(r)
}

// region asks as htmx does.
func (h *harness) region(target string) *httptest.ResponseRecorder {
	r := h.request(http.MethodGet, target)
	r.Header.Set("HX-Request", "true")
	r.Header.Set(storeHeader, h.currentStore().number)
	return h.do(r)
}

func (h *harness) assertNothingRan(t *testing.T, what string) {
	t.Helper()
	if repo, launched, agents := h.repo.CallCount(), len(h.launcher.Calls()), len(h.agents.Calls()); repo+launched+agents != 0 {
		t.Errorf("%s: %d repository, %d launcher and %d agent host calls, want none", what, repo, launched, agents)
	}
}
