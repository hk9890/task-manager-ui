package web

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var allMethods = []string{
	http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodTrace,
}

func dropCookie(r *http.Request) { r.Header.Del("Cookie") }

// Each check refuses each method, and a refused request reaches no handler,
// no repository, no launcher and no agent host.
func TestTheGateRefusesEachMethod(t *testing.T) {
	t.Parallel()

	var steps []string
	for _, step := range newHarness(t, t.TempDir()).gateSteps() {
		steps = append(steps, step.name)
	}
	if want := []string{"host", "origin", "cross-origin", "login", "store number"}; !slices.Equal(steps, want) {
		t.Errorf("the steps are %q, want %q", steps, want)
	}

	const usedToken = "USEDTOKEN"
	cases := []struct {
		name   string
		reason string
		status int
		// change makes the request of a logged-in browser the refused one.
		change func(h *harness, r *http.Request)
	}{
		{"the address in place of the name", "host", 403, func(_ *harness, r *http.Request) { r.Host = "127.0.0.1:8275" }},
		{"localhost", "host", 403, func(_ *harness, r *http.Request) { r.Host = "localhost:8275" }},
		{"another name", "host", 403, func(_ *harness, r *http.Request) { r.Host = "evil.example:8275" }},
		{"another port", "host", 403, func(h *harness, r *http.Request) { r.Host = h.login.Name + ".localhost:80" }},
		{"no port", "host", 403, func(h *harness, r *http.Request) { r.Host = h.login.Name + ".localhost" }},
		{"no host", "host", 403, func(_ *harness, r *http.Request) { r.Host = "" }},
		{"a foreign origin", "origin", 403, func(_ *harness, r *http.Request) { r.Header.Set("Origin", "http://evil.example") }},
		{"a null origin", "origin", 403, func(_ *harness, r *http.Request) { r.Header.Set("Origin", "null") }},
		{"the origin of another port", "origin", 403, func(h *harness, r *http.Request) {
			r.Header.Set("Origin", "http://"+h.login.Name+".localhost:80")
		}},
		{"a cross-site request", "origin", 403, func(_ *harness, r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"a same-site request", "origin", 403, func(_ *harness, r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }},
		{"no cookie", "login", 401, func(_ *harness, r *http.Request) { dropCookie(r) }},
		{"a wrong cookie", "login", 401, func(_ *harness, r *http.Request) {
			r.Header.Set("Cookie", cookieName+"=WRONG")
		}},
		{"the token as the cookie", "login", 401, func(h *harness, r *http.Request) {
			r.Header.Set("Cookie", cookieName+"="+h.token)
		}},
		{"a used token", "login", 401, func(_ *harness, r *http.Request) {
			dropCookie(r)
			r.URL.RawQuery = "token=" + usedToken
		}},
		{"an empty token", "login", 401, func(_ *harness, r *http.Request) {
			dropCookie(r)
			r.URL.RawQuery = "token="
		}},
		{"the cookie value as a token", "login", 401, func(h *harness, r *http.Request) {
			dropCookie(r)
			r.URL.RawQuery = "token=" + h.login.Key
		}},
		{"an old store number", "store number", 409, func(_ *harness, r *http.Request) {
			r.Header.Set(storeHeader, "OLD-1")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, method := range allMethods {
				h := newHarness(t, t.TempDir())
				h.token = usedToken
				if !h.useToken(usedToken) {
					t.Fatal("fixture: the token is not used up")
				}
				reached := false
				gated := h.gate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					reached = true
					h.routes().ServeHTTP(w, r)
				}))
				h.http.Handler = gated

				r := h.request(method, "/board")
				tc.change(h, r)
				w := h.do(r)

				if w.Code != tc.status {
					t.Errorf("%s: status %d, want %d", method, w.Code, tc.status)
				}
				if reached {
					t.Errorf("%s: a handler ran", method)
				}
				if len(w.Result().Cookies()) != 0 {
					t.Errorf("%s: a refused request got a cookie", method)
				}
				if body := w.Body.String(); strings.Contains(body, h.login.Name) || strings.Contains(body, h.token) || strings.Contains(body, h.login.Key) {
					t.Errorf("%s: the refusal names the host, the token or the key: %s", method, body)
				}
				h.assertNothingRan(t, method)
				h.mu.Lock()
				if h.refused[tc.reason] == nil {
					t.Errorf("%s: not refused by the step %q", method, tc.reason)
				}
				h.mu.Unlock()
			}
		})
	}
}

// A request that can change something names its store.
func TestAPostWithoutAStoreNumberIsRefused(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		r := h.request(method, "/board")
		r.Header.Del(storeHeader)
		if w := h.do(r); w.Code != http.StatusConflict {
			t.Errorf("%s: status %d, want 409", method, w.Code)
		}
	}
	h.assertNothingRan(t, "a form post")
}

// The gate lets the operator's own requests through, so the refusals above say
// something. No route takes a POST yet: a 405 is the answer behind the gate.
func TestTheGateLetsTheOperatorThrough(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	if w := h.get("/board"); w.Code != http.StatusOK {
		t.Errorf("GET: status %d, want 200", w.Code)
	}
	if w := h.do(h.request(http.MethodPost, "/board")); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status %d, want 405 from the routes", w.Code)
	}
	typed := h.request(http.MethodGet, "/board")
	typed.Header.Set("Sec-Fetch-Site", "none")
	if w := h.do(typed); w.Code != http.StatusOK {
		t.Errorf("a typed address: status %d, want 200", w.Code)
	}
}

// The check of the standard library refuses nothing today that the step before
// it lets through, so it is asked by itself.
func TestTheCrossOriginStepRefusesByItself(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	r := h.request(http.MethodPost, "/board")
	if got := checkCrossOrigin(r); got.refuse != 0 {
		t.Errorf("a post of the page itself: refused with %d", got.refuse)
	}
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if got := checkCrossOrigin(r); got.refuse != http.StatusForbidden {
		t.Errorf("a cross-site post: %+v, want 403", got)
	}
}

func TestEveryAnswerHasTheSecurityHeaders(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	refused := h.request(http.MethodGet, "/board")
	refused.Host = "localhost"
	for name, r := range map[string]*http.Request{
		"a page": h.request(http.MethodGet, "/board"), "a file": h.request(http.MethodGet, "/static/app.css"),
		"an unknown path": h.request(http.MethodGet, "/nothing"), "a refusal": refused,
	} {
		header := h.do(r).Header()
		for key, want := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "same-origin",
			"Cache-Control":           "no-store",
			"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'",
		} {
			if got := header.Get(key); got != want {
				t.Errorf("%s: %s is %q, want %q", name, key, got, want)
			}
		}
	}
}

// login follows a printed address as a browser with no cookie, and returns the
// answer.
func followAddress(h *harness, token string) (status int, location string, cookies []*http.Cookie) {
	r := h.request(http.MethodGet, "/board?q=a+b&token="+token)
	r.Header.Set("Sec-Fetch-Site", "none")
	dropCookie(r)
	w := h.do(r)
	return w.Code, w.Header().Get("Location"), w.Result().Cookies()
}

func TestATokenLogsInOnceAndTheAddressLosesIt(t *testing.T) {
	t.Parallel()

	changed := make(chan struct{}, 1)
	h := newHarness(t, t.TempDir(), func(o *Options) { o.AddressChanged = func() { changed <- struct{}{} } })
	first := h.URL()
	_, token, _ := strings.Cut(first, "token=")

	status, location, cookies := followAddress(h, token)
	if status != http.StatusSeeOther || location != h.origin()+"/board?q=a+b" {
		t.Fatalf("got %d to %q, want 303 to the page without the token", status, location)
	}
	if len(cookies) != 1 {
		t.Fatalf("got the cookies %v, want one", cookies)
	}
	<-changed
	if h.URL() == first {
		t.Error("the address is the same after its token was used")
	}
	if len(h.logged.records(t, "a browser logged in with the address of the web interface")) != 1 {
		t.Errorf("the login is not in the log:\n%s", h.logged)
	}

	if status, _, _ := followAddress(h, token); status != http.StatusUnauthorized {
		t.Errorf("a second use: status %d, want 401", status)
	}

	// A browser that is logged in gets the page with any token, and uses none
	// up.
	current := h.URL()
	for _, old := range []string{token, "ANY", strings.TrimPrefix(current, h.origin()+"/?token=")} {
		if w := h.get("/?token=" + old); w.Code != http.StatusSeeOther || w.Header().Get("Location") != h.origin()+"/" {
			t.Errorf("logged in, with a token: %d to %q", w.Code, w.Header().Get("Location"))
		}
	}
	if h.URL() != current {
		t.Error("a browser that is logged in used the token up")
	}
}

// The redirect of a login stays on the server, whatever the path looks like.
func TestTheRedirectOfALoginStaysOnTheHost(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	r := h.request(http.MethodGet, "/")
	r.URL.Path = "//evil.example/x"
	r.URL.RawQuery = "token=any"
	if got := h.do(r).Header().Get("Location"); !strings.HasPrefix(got, h.origin()+"/") {
		t.Errorf("the redirect leads to %q", got)
	}
}

func TestTheCookieLastsThirtyDaysAndEachPageSetsItAgain(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	_, token, _ := strings.Cut(h.URL(), "token=")
	_, _, atLogin := followAddress(h, token)
	for name, cookies := range map[string][]*http.Cookie{
		"login": atLogin, "page": h.get("/board").Result().Cookies(), "region": h.region("/board").Result().Cookies(),
	} {
		if len(cookies) != 1 {
			t.Fatalf("%s: got the cookies %v, want one", name, cookies)
		}
		want := "taskmgr-ui=" + h.login.Key + "; Path=/; Max-Age=2592000; HttpOnly; SameSite=Strict"
		if got := cookies[0].Raw; got != want {
			t.Errorf("%s: Set-Cookie is %q, want %q", name, got, want)
		}
	}
}

// A restart keeps the address and the login. A delete of the login file ends
// both.
func TestARestartKeepsTheLogin(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first := newHarness(t, dir)
	_, oldToken, _ := strings.Cut(first.URL(), "token=")

	second := newHarness(t, dir)
	if second.host != first.host {
		t.Fatalf("the host is %q after a restart, want %q", second.host, first.host)
	}
	old := first.request(http.MethodGet, "/board")
	if w := second.do(old); w.Code != http.StatusOK {
		t.Errorf("the old cookie: status %d, want the board with no token", w.Code)
	}
	old = first.request(http.MethodGet, "/board?token="+oldToken)
	if w := second.do(old); w.Code != http.StatusSeeOther {
		t.Errorf("an old token with the cookie: status %d, want 303", w.Code)
	}
	if status, _, _ := followAddress(second, oldToken); status != http.StatusUnauthorized {
		t.Errorf("an old token with no cookie: status %d, want 401", status)
	}

	if err := os.Remove(filepath.Join(dir, loginFile)); err != nil {
		t.Fatal(err)
	}
	third := newHarness(t, dir)
	if third.login.Name == first.login.Name {
		t.Error("the name is the same after the login file was deleted")
	}
	stale := third.request(http.MethodGet, "/board")
	stale.Header.Set("Cookie", cookieName+"="+first.login.Key)
	if w := third.do(stale); w.Code != http.StatusUnauthorized {
		t.Errorf("the cookie of the deleted login: status %d, want 401", w.Code)
	}
}

// A page of one process acts on no store of the next one, although the browser
// is still logged in.
func TestAPageOfAnEarlierProcessReachesNoOtherStore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first, second := newHarness(t, dir), newHarness(t, dir)
	number := first.currentStore().number

	post := first.request(http.MethodPost, "/board")
	region := first.request(http.MethodGet, "/board")
	region.Header.Set("HX-Request", "true")
	region.Header.Set(storeHeader, number)
	for name, r := range map[string]*http.Request{"a post": post, "a region": region} {
		if w := second.do(r); w.Code != http.StatusConflict {
			t.Errorf("%s: status %d, want 409", name, w.Code)
		}
		second.assertNothingRan(t, name)
	}
}

// A flood of refused requests makes one record per reason and minute.
func TestRefusedRequestsMakeOneRecordPerReasonAndMinute(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, dir)
		long := "/" + strings.Repeat("é", 30_000)
		flood := func() {
			for range 1000 {
				noLogin := h.request(http.MethodGet, "/")
				noLogin.URL.Path = long
				noLogin.URL.RawQuery = "token=SECRETTOKEN"
				noLogin.Header.Set("Cookie", cookieName+"=SECRETCOOKIE")
				h.do(noLogin)
				wrongHost := h.request(http.MethodGet, "/")
				wrongHost.Host = "localhost"
				h.do(wrongHost)
			}
		}
		check := func(minute int) {
			records := h.logged.records(t, "web requests refused")
			if len(records) != 2*minute {
				t.Fatalf("minute %d: %d records, want one per reason and minute", minute, len(records))
			}
			reasons := map[any]bool{}
			for _, record := range records[2*(minute-1):] {
				reasons[record["reason"]] = true
				if record["count"] != 1000.0 || record["level"] != "WARN" || record["component"] != "web" {
					t.Errorf("minute %d: the record is %v, want a WARN of 1000 requests", minute, record)
				}
				if path := []rune(record["path"].(string)); len(path) > maxLoggedPath {
					t.Errorf("the path has %d characters, want at most %d", len(path), maxLoggedPath)
				}
			}
			if !reasons["login"] || !reasons["host"] {
				t.Errorf("minute %d: the reasons are %v", minute, reasons)
			}
		}

		flood()
		time.Sleep(refusalWindow + time.Second)
		check(1)
		flood()
		// A stop writes what is counted, and does not wait for the minute.
		h.Shutdown(func(line string) { t.Errorf("the stop waited: %s", line) })
		check(2)

		for _, secret := range []string{"SECRET", h.login.Key, h.token} {
			if strings.Contains(h.logged.String(), secret) {
				t.Errorf("the log holds %q", secret)
			}
		}
	})
}

// The login key is in no address, no redirect and no log record.
func TestTheLoginKeyLeavesOnlyInTheCookie(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	_, token, _ := strings.Cut(h.URL(), "token=")
	_, location, _ := followAddress(h, token)
	page := h.get("/board")
	stolen := h.request(http.MethodGet, "/board?token="+h.login.Key)
	dropCookie(stolen)
	h.do(stolen)
	h.Shutdown(func(string) {})

	for name, text := range map[string]string{
		"the address": h.URL(), "the redirect": location, "the page": page.Body.String(), "the log": h.logged.String(),
	} {
		if strings.Contains(text, h.login.Key) {
			t.Errorf("%s holds the login key", name)
		}
	}
	if strings.Contains(h.logged.String(), token) {
		t.Error("the log holds a token")
	}
}
