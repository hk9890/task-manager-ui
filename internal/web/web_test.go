package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A stop waits for the work that must not end half done, says so, and gives up
// after its limit.
func TestAStopWaitsForTheWorkAndSaysSo(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		work   time.Duration
		lines  int
		within time.Duration
		cut    int
	}{
		"no work":        {0, 0, 0, 0},
		"a write":        {5 * time.Second, 1, 6 * time.Second, 0},
		"an endless one": {time.Hour, 1, 11 * time.Second, 1},
	} {
		dir := t.TempDir()
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, dir)
				h.run("test", func() { time.Sleep(tc.work) })
				synctest.Wait()
				var lines []string
				begin := time.Now()
				h.Shutdown(func(line string) { lines = append(lines, line) })
				if took := time.Since(begin); took > tc.within {
					t.Errorf("the stop took %s, want at most %s", took, tc.within)
				}
				if len(lines) != tc.lines || (len(lines) == 1 && !strings.Contains(lines[0], "10s")) {
					t.Errorf("the stop said %q", lines)
				}
				if got := len(h.logged.records(t, "the web server stopped with work in flight")); got != tc.cut {
					t.Errorf("%d records of work cut off, want %d", got, tc.cut)
				}
				if h.ctx.Err() == nil {
					t.Error("the context of the server is not over")
				}
				time.Sleep(tc.work)
			})
		})
	}
}

// A panic beside the terminal interface is logged, and the process goes on.
func TestAPanicInAGoroutineIsLogged(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.run("broken", func() { panic("no luck") })
	if !h.idleWithin(5 * time.Second) {
		t.Fatal("the work that panicked still counts")
	}
	records := h.logged.records(t, "panic in the web server")
	if len(records) != 1 || records[0]["panic"] != "no luck" || records[0]["work"] != "broken" {
		t.Errorf("the panic is not in the log:\n%s", h.logged)
	}
}

// A browser leaves port 80, the default of http, out of Host and Origin.
func TestPort80IsNotInTheAddress(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	s := newServer(h.opts, h.login, 80)
	defer s.Shutdown(func(string) {})
	r := httptest.NewRequest(http.MethodGet, "http://"+h.login.Name+".localhost/board", nil)
	r.Header.Set("Origin", "http://"+h.login.Name+".localhost")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: h.login.Key})
	w := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("status %d, want the board", w.Code)
	}
	if want := "http://" + h.login.Name + ".localhost/?token="; !strings.HasPrefix(s.URL(), want) {
		t.Errorf("the address is %s, want %s...", s.URL(), want)
	}
}

func TestStoreNumbersDifferBetweenOpenings(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	if a, b := h.currentStore().number, newHarness(t, t.TempDir()).currentStore().number; a == b {
		t.Errorf("two openings have the number %s", a)
	}
}
