package web

import (
	"context"
	"net/http"
	"strconv"

	"github.com/hk9890/task-manager-ui/internal/core"
)

// openStore is one opening of a store. A request works on the one the gate
// gave it.
type openStore struct {
	services core.Services
	// startup is what the start found. A store that the operator opened has
	// only the directory that got no store yet (Startup.StorelessDir).
	startup core.Startup
	// number is the mark of this opening, which no other one has: its first
	// part is random for each process, and its second counts. A page carries
	// it, so a page of an earlier process acts on no wrong store. An issue ID
	// proves nothing, because two stores can have one prefix.
	number string
	// fromLocal says that this store, or one that was open before it, is local:
	// the store list does not have it.
	fromLocal bool
	// ctx ends when another store takes the place of this one, and leave ends
	// it.
	ctx   context.Context
	leave context.CancelFunc
}

// isOpen reports whether there is a store, and not the reason for none.
func (o openStore) isOpen() bool {
	return o.startup.UnresolvedStore == "" && o.startup.LinkError == ""
}

// setStore makes services the open store, under a new number. ctx and leave
// are of this opening. The caller holds s.mu.
func (s *Server) setStore(ctx context.Context, leave context.CancelFunc, services core.Services, startup core.Startup) {
	s.openings++
	s.store = openStore{
		services:  services,
		startup:   startup,
		number:    s.process + "-" + strconv.Itoa(s.openings),
		fromLocal: s.store.fromLocal || isLocal(services),
		ctx:       ctx,
		leave:     leave,
	}
	s.watched = false
	s.agentState.LeaveStore()
	s.lastMessages = core.LastMessages{}
	s.agentsWithheld = false
	s.conversations.LeaveStore()
	s.chats, s.unread = nil, nil
	for i := range s.notices {
		s.notices[i].conv = nil
	}
}

func (s *Server) currentStore() openStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store
}

// withStore runs step under the lock when the open store still has number, the
// one that the work before it started with. Else it runs nothing: what that
// work found is of a store that the operator left. It reports whether step ran.
func (s *Server) withStore(number string, step func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store.number != number {
		return false
	}
	step()
	return true
}

// finish is withStore for the store that r started with. When that one is not
// open now, it answers with a 409. Each handler takes the lock with it after
// work without the lock.
func (s *Server) finish(w http.ResponseWriter, r *http.Request, step func()) bool {
	if s.withStore(storeOf(r.Context()).number, step) {
		return true
	}
	s.writeRefusal(w, http.StatusConflict)
	return false
}

// readContext is the context of a read for r: it ends with r, and with the
// store that r started with.
func readContext(r *http.Request) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(storeOf(r.Context()).ctx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// requestState is what the gate copies for one request before its handler
// reads: the open store, and the value of the feed.
type requestState struct {
	store openStore
	since string
}

func (s *Server) beginRequest() requestState {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshIfDue()
	return requestState{store: s.store, since: s.feed.at(s.feed.count)}
}

type requestKey struct{}

func withState(ctx context.Context, state requestState) context.Context {
	return context.WithValue(ctx, requestKey{}, state)
}

func stateOf(ctx context.Context) requestState {
	return ctx.Value(requestKey{}).(requestState)
}

func storeOf(ctx context.Context) openStore { return stateOf(ctx).store }
