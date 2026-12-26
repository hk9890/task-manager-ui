//go:build integration

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// net/http recovers the panic of a page handler and logs it, and the server
// goes on.
func TestAPanicInAPageIsLogged(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	page := h.http.Handler
	h.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			panic("no luck")
		}
		page.ServeHTTP(w, r)
	})
	server := httptest.NewUnstartedServer(nil)
	server.Config = h.http
	server.Start()
	defer server.Close()
	if answer, err := server.Client().Get(server.URL + "/broken"); err == nil {
		_ = answer.Body.Close()
		t.Errorf("the page that panicked answered %d", answer.StatusCode)
	}
	answer, err := server.Client().Get(server.URL + "/board")
	if err != nil {
		t.Fatalf("the server is gone after the panic: %v", err)
	}
	_ = answer.Body.Close()
	for _, want := range []string{`"level":"WARN"`, `"component":"web"`, `"msg":"http: panic serving `, `no luck\ngoroutine `} {
		if !strings.Contains(h.logged.String(), want) {
			t.Errorf("the log does not have %s:\n%s", want, h.logged)
		}
	}
}
