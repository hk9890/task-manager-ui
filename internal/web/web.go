package web

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/logging"
)

// DefaultPort is below the ports that Linux and macOS give to outgoing
// connections.
const DefaultPort = 8275

const (
	readHeaderTimeout = 5 * time.Second
	idleTimeout       = 2 * time.Minute
	maxHeaderBytes    = 64 << 10

	// closeLimit is how long a stop waits for the open connections, workGrace
	// how long it waits for the work of the server without a word, and
	// workLimit how long after that.
	closeLimit = 3 * time.Second
	workGrace  = 200 * time.Millisecond
	workLimit  = 10 * time.Second
)

// Options is what a server runs on.
type Options struct {
	Services core.Services
	Startup  core.Startup

	// Dir is the directory of the login file.
	Dir string

	// Port is the port on both loopback addresses. 0 takes a free one.
	Port int

	// BesideTUI says that the terminal interface runs in the same process and
	// shows the current address. Else the address is a line in the terminal.
	BesideTUI bool

	// AddressChanged runs after a login used the address up, when URL gives
	// the next one. It may be nil.
	AddressChanged func()

	// NoAutoRefresh starts no store watch, no refresh timer and no timer of
	// the agent poll.
	NoAutoRefresh bool
}

// Server is the web interface on its port.
type Server struct {
	opts  Options
	log   *slog.Logger
	login login
	// host is the one Host the server answers to (hostOf).
	host string

	listeners []net.Listener
	http      *http.Server
	failed    chan error

	// ctx ends when the server stops. Every request and every wait ends with
	// it.
	ctx  context.Context
	stop context.CancelFunc

	// process is random, so a store number of an earlier process matches none.
	process string

	// mu guards every field below. Nothing that blocks runs under it.
	mu    sync.Mutex
	token string
	store openStore
	// openings counts the stores that were open.
	openings int
	// feed is the changes that open pages follow, and pages how many are
	// connected: a page is connected while it is visible.
	feed  feed
	pages int
	// refreshDue is when a page must read a store with no watch again, and
	// zero with a watch or under NoAutoRefresh.
	refreshDue time.Time
	// watched says that a watch reports every change of the store, the writes
	// of this server too.
	watched bool
	// agentState is the live agents of the project, and lastMessages what each
	// said. agentsWithheld says that a page waits for the next poll
	// (awaitPollAfter).
	agentState     core.AgentState
	lastMessages   core.LastMessages
	agentsWithheld bool
	// conversations is the agent conversations of the open store, chats the open
	// views of them, the one used last at the end, and openedChats how many there
	// were. unread is the conversation whose answer no page showed yet, nil for
	// none.
	conversations core.Conversations
	chats         []*chat
	openedChats   int
	unread        *core.Conversation
	// shownChats is how many connected pages show each chat, by its number.
	shownChats map[string]int
	// notices is the outcomes the pages show, the oldest first.
	notices    []notice
	lastNotice int
	// refused is the refused requests not logged yet, by reason.
	refused map[string]*refusal
	// working counts the goroutines that run started.
	working int
}

// Listen reads or makes the login file and opens the port. The server answers
// nothing before Serve.
func Listen(opts Options) (*Server, error) {
	kept, err := loadLogin(opts.Dir)
	if err != nil {
		return nil, err
	}
	listeners, port, err := listenLoopback(opts.Port)
	if err != nil {
		return nil, err
	}
	s := newServer(opts, kept, port)
	s.listeners = listeners
	return s, nil
}

func newServer(opts Options, kept login, port int) *Server {
	log := logging.WithComponent(opts.Services.Logger, "web")
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	ctx, stop := context.WithCancel(context.Background())
	s := &Server{
		opts:    opts,
		log:     log,
		login:   kept,
		host:    hostOf(kept, port),
		failed:  make(chan error, 1),
		ctx:     ctx,
		stop:    stop,
		token:   rand.Text(),
		process: rand.Text(),
		refused: map[string]*refusal{},

		shownChats: map[string]int{},
	}
	storeCtx, leave := context.WithCancel(ctx)
	s.setStore(storeCtx, leave, opts.Services, opts.Startup)
	s.feed = newFeed(s.store.number, opts.Services.Config.UI.Theme)
	s.http = &http.Server{
		Handler:           s.gate(s.routes()),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		// Without this, "OPTIONS *" gets an answer that no gate saw.
		DisableGeneralOptionsHandler: true,
	}
	return s
}

// hostOf is the kept name with port, as a browser sends it in Host and Origin:
// it leaves out 80, the default of http.
func hostOf(kept login, port int) string {
	name := kept.Name + ".localhost"
	if port == 80 {
		return name
	}
	return net.JoinHostPort(name, strconv.Itoa(port))
}

// listenLoopback opens port on 127.0.0.1 and on ::1, because a browser can try
// either one first. A machine without IPv6 gets 127.0.0.1 alone.
func listenLoopback(port int) ([]net.Listener, int, error) {
	const attempts = 20
	for attempt := 1; ; attempt++ {
		listeners, bound, err := listenBoth(port)
		// A free port of 127.0.0.1 can be taken on ::1.
		if port == 0 && errors.Is(err, syscall.EADDRINUSE) && attempt < attempts {
			continue
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			return nil, 0, fmt.Errorf("port %d is in use: choose another with --port", bound)
		}
		if err != nil {
			return nil, 0, fmt.Errorf("cannot open port %d: %w; choose another with --port", bound, err)
		}
		return listeners, bound, nil
	}
}

func listenBoth(port int) (listeners []net.Listener, bound int, err error) {
	four, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, port, err
	}
	bound = four.Addr().(*net.TCPAddr).Port
	six, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(bound)))
	switch {
	case errors.Is(err, syscall.EADDRNOTAVAIL), errors.Is(err, syscall.EAFNOSUPPORT):
		return []net.Listener{four}, bound, nil
	case err != nil:
		return nil, bound, errors.Join(err, four.Close())
	}
	return []net.Listener{four, six}, bound, nil
}

// Serve answers requests until Shutdown. It returns at once.
func (s *Server) Serve() {
	s.follow()
	s.followAgents()
	s.log.Info("the web interface answers", "port", s.listeners[0].Addr().(*net.TCPAddr).Port)
	for _, listener := range s.listeners {
		s.run("serve "+listener.Addr().String(), func() {
			err := s.http.Serve(listener)
			if errors.Is(err, http.ErrServerClosed) {
				return
			}
			s.log.Error("the web server failed", "address", listener.Addr().String(), "error", err.Error())
			select {
			case s.failed <- err:
			default:
			}
		})
	}
}

// Failed gives the error of a server that ended before Shutdown.
func (s *Server) Failed() <-chan error { return s.failed }

// URL is the current address: it logs a browser in once. It opens the issue or
// the search of the link that the app was started with, else the board. After a
// store switch it opens the board: the link is of the store of before.
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	start, separator := "/", "?"
	if id := s.store.startup.OpenIssue; id != "" {
		start = issueURL(id)
	} else if query := s.store.startup.OpenQuery; query != nil {
		start, separator = searchURL("", query.IncludeClosed, linkParameters(*query)), "&"
	}
	return s.origin() + start + separator + "token=" + s.token
}

func (s *Server) origin() string { return "http://" + s.host }

// Shutdown ends every request and every wait, closes the port, and then waits
// for the work of the server that must not stop half done. say gets the line
// for the operator when that wait is not over at once.
func (s *Server) Shutdown(say func(line string)) {
	s.stop()
	ctx, cancel := context.WithTimeout(context.Background(), closeLimit)
	defer cancel()
	if err := s.http.Shutdown(ctx); err != nil {
		_ = s.http.Close()
	}
	// Shutdown does not know a listener that Serve never took.
	for _, listener := range s.listeners {
		_ = listener.Close()
	}

	if s.idleWithin(workGrace) {
		return
	}
	say(fmt.Sprintf("waiting up to %s for writes and agent starts to end; ctrl+c ends at once", workLimit))
	if !s.idleWithin(workLimit) {
		s.log.Warn("the web server stopped with work in flight")
	}
}

// idleWithin waits until no goroutine of run works, and reports whether that
// came within limit.
func (s *Server) idleWithin(limit time.Duration) bool {
	for deadline := time.Now().Add(limit); ; time.Sleep(10 * time.Millisecond) {
		s.mu.Lock()
		working := s.working
		s.mu.Unlock()
		if working == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// run starts every goroutine of the package. It counts the work, for
// Shutdown, and logs a panic: a panic beside the terminal interface would end
// the process and leave the terminal broken.
func (s *Server) run(name string, work func()) {
	s.mu.Lock()
	s.working++
	s.mu.Unlock()
	go func() {
		defer func() {
			if cause := recover(); cause != nil {
				s.log.Error("panic in the web server", "work", name, "panic", fmt.Sprint(cause), "stack", string(debug.Stack()))
			}
			s.mu.Lock()
			s.working--
			s.mu.Unlock()
		}()
		work()
	}()
}
