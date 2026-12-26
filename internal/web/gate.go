package web

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
)

const (
	cookieName = "taskmgr-ui"
	// cookieMaxAge is 30 days, in seconds. Each page sets the cookie again.
	cookieMaxAge = 30 * 24 * 60 * 60

	storeHeader = "X-Store"

	maxBodyBytes = 4 << 20

	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; " +
		"connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

	// refusalWindow is how long the refused requests of one reason are counted
	// into one log record, and maxLoggedPath the runes it has of a path.
	refusalWindow = time.Minute
	maxLoggedPath = 200
)

// verdict is what a step of the gate says to a request. The zero value lets it
// go on.
type verdict struct {
	// refuse is the status of the refusal.
	refuse int
	// redirect is where the request must go instead, and login that this
	// answer logs the browser in.
	redirect string
	login    bool
}

// step is one check of the gate. Its name is the reason in the log.
type step struct {
	name  string
	check func(*http.Request) verdict
}

// gateSteps is the checks of every request, in their order.
func (s *Server) gateSteps() []step {
	return []step{
		{"host", s.checkHost},
		{"origin", s.checkOrigin},
		{"cross-origin", checkCrossOrigin},
		{"login", s.checkLogin},
		{"store number", s.checkStoreNumber},
	}
}

// gate wraps every route, static files too: next runs only for a request that
// passed each step.
func (s *Server) gate(next http.Handler) http.Handler {
	steps := s.gateSteps()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		// With no-referrer a browser sends "Origin: null" on a form POST.
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Content-Security-Policy", contentSecurityPolicy)
		header.Set("Cache-Control", "no-store")

		store := s.currentStore()
		r = r.WithContext(withStore(r.Context(), store))
		for _, step := range steps {
			answer := step.check(r)
			if answer.refuse != 0 {
				s.logRefused(step.name, r.URL.Path)
				s.writeRefusal(w, answer.refuse)
				return
			}
			if answer.redirect != "" {
				if answer.login {
					s.setCookie(w)
				}
				http.Redirect(w, r, answer.redirect, http.StatusSeeOther)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// checkHost lets only the random name of the login file through. A page of
// another site does not know it, so it cannot call the server under a name it
// controls either (DNS rebinding).
func (s *Server) checkHost(r *http.Request) verdict {
	if r.Host != s.host {
		return verdict{refuse: http.StatusForbidden}
	}
	return verdict{}
}

// checkOrigin refuses a request that another page made, a GET too.
func (s *Server) checkOrigin(r *http.Request) verdict {
	for _, site := range r.Header.Values("Sec-Fetch-Site") {
		if site != "none" && site != "same-origin" {
			return verdict{refuse: http.StatusForbidden}
		}
	}
	for _, origin := range r.Header.Values("Origin") {
		if origin != s.origin() {
			return verdict{refuse: http.StatusForbidden}
		}
	}
	return verdict{}
}

var crossOrigin = http.NewCrossOriginProtection()

// checkCrossOrigin is the check of the standard library for a method that can
// change something. checkOrigin is stricter today; this one follows the
// standard library when browsers change.
func checkCrossOrigin(r *http.Request) verdict {
	if crossOrigin.Check(r) != nil {
		return verdict{refuse: http.StatusForbidden}
	}
	return verdict{}
}

// checkLogin takes a token for the cookie once, and asks every other request
// for the cookie. A browser that is logged in uses no token up, so a second
// click on an old address works.
func (s *Server) checkLogin(r *http.Request) verdict {
	loggedIn := slices.ContainsFunc(r.CookiesNamed(cookieName), func(cookie *http.Cookie) bool {
		return sameSecret(cookie.Value, s.login.Key)
	})
	if query := r.URL.Query(); r.Method == http.MethodGet && query.Has("token") {
		token := query.Get("token")
		query.Del("token")
		switch target := s.absolute(r.URL, query); {
		case loggedIn:
			return verdict{redirect: target}
		case s.useToken(token):
			return verdict{redirect: target, login: true}
		}
	}
	if !loggedIn {
		return verdict{refuse: http.StatusUnauthorized}
	}
	return verdict{}
}

// absolute is the address of the path of u with query. It is absolute, because
// a path such as "//example.org" alone names another host.
func (s *Server) absolute(u *url.URL, query url.Values) string {
	target := s.origin() + "/" + strings.TrimPrefix(u.EscapedPath(), "/")
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	return target
}

// useToken reports whether token is the current one. It is then used up, and
// the next address has another.
func (s *Server) useToken(token string) bool {
	s.mu.Lock()
	valid := sameSecret(token, s.token)
	if valid {
		s.token = rand.Text()
	}
	s.mu.Unlock()
	if !valid {
		return false
	}
	s.log.Info("a browser logged in with the address of the web interface")
	if s.opts.AddressChanged != nil {
		s.run("address changed", s.opts.AddressChanged)
	}
	return true
}

func sameSecret(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// setCookie logs the browser in for the next 30 days. The cookie has no
// Domain, so the browser sends it to this host name alone.
func (s *Server) setCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    s.login.Key,
		Path:     "/",
		MaxAge:   cookieMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// checkStoreNumber refuses a request of a page that shows another store, or
// this one in an earlier process. A request that can change something must
// name its store.
func (s *Server) checkStoreNumber(r *http.Request) verdict {
	numbers := r.Header.Values(storeHeader)
	safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
	if len(numbers) == 0 && !safe {
		return verdict{refuse: http.StatusConflict}
	}
	for _, number := range numbers {
		if number != storeOf(r.Context()).number {
			return verdict{refuse: http.StatusConflict}
		}
	}
	return verdict{}
}

// refusal is the refused requests of one reason in one refusalWindow.
type refusal struct {
	path  string
	count int
}

// logRefused counts a refused request. The requests of one reason in one
// minute make one record, at the end of the minute, so that a flood of them
// pushes nothing out of the log. The record has the path of the first one and
// never a query, a token or a cookie: other users can read the log file.
func (s *Server) logRefused(reason, path string) {
	s.mu.Lock()
	open := s.refused[reason]
	if open != nil {
		open.count++
		s.mu.Unlock()
		return
	}
	s.refused[reason] = &refusal{path: cutPath(path), count: 1}
	s.mu.Unlock()

	s.run("refusal log", func() {
		select {
		case <-time.After(refusalWindow):
		case <-s.ctx.Done():
		}
		s.mu.Lock()
		counted := *s.refused[reason]
		delete(s.refused, reason)
		s.mu.Unlock()
		s.log.Warn("web requests refused", "reason", reason, "count", counted.count, "path", counted.path)
	})
}

func cutPath(path string) string {
	runes := 0
	for i := range path {
		if runes == maxLoggedPath {
			path = path[:i]
			break
		}
		runes++
	}
	return displaytext.OneLine(path)
}
