package web

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/repository"
)

// The topics of the event stream: what can change under a page that is open.
// The store topic carries the store number and the theme topic the theme name.
const (
	topicIssues  = "issues"
	topicAgents  = "agents"
	topicChat    = "chat"
	topicNotices = "notices"
	topicStore   = "store"
	topicTheme   = "theme"
)

// refreshInterval is how often a visible page reads a store that has no watch.
const refreshInterval = 60 * time.Second

// topic is the last change under one name: the count of the feed at that
// change, and the value it set.
type topic struct {
	name  string
	value string
	count uint64
}

// feed counts the changes that open pages follow. A page knows the value of
// the counter from before its read, so a stream that starts with everything
// after that value loses no change. Server.mu guards it.
type feed struct {
	// process is random, so a value of an earlier process matches nothing.
	process string
	count   uint64
	topics  []topic
	// changed is closed at the next change.
	changed chan struct{}
}

func newFeed(storeNumber, theme string) feed {
	return feed{
		process: rand.Text(),
		topics:  []topic{{name: topicIssues}, {name: topicAgents}, {name: topicChat}, {name: topicNotices}, {name: topicTheme, value: theme}, {name: topicStore, value: storeNumber}},
		changed: make(chan struct{}),
	}
}

func (f *feed) publish(name, value string) {
	f.count++
	for i := range f.topics {
		if f.topics[i].name == name {
			f.topics[i].value, f.topics[i].count = value, f.count
		}
	}
	close(f.changed)
	f.changed = make(chan struct{})
}

// at is the value of the counter at count, as a page carries it. It reads
// process alone, which never changes, so it needs no lock.
func (f *feed) at(count uint64) string { return f.process + "-" + strconv.FormatUint(count, 10) }

// after is the topics that changed after since, the oldest change first. A
// value of another process brings every topic.
func (f *feed) after(since string) []topic {
	process, number, _ := strings.Cut(since, "-")
	count, err := strconv.ParseUint(number, 10, 64)
	all := process != f.process || err != nil
	var changed []topic
	for _, t := range f.topics {
		if all || t.count > count {
			changed = append(changed, t)
		}
	}
	slices.SortStableFunc(changed, func(a, b topic) int { return cmp.Compare(a.count, b.count) })
	return changed
}

func (s *Server) publish(name, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feed.publish(name, value)
}

// serveEvents is the stream of the topics that change, from the value the page
// has on. app.js holds it open only while the page is visible.
func (s *Server) serveEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	flush := http.NewResponseController(w).Flush
	// The page takes the open stream as the sign that the server runs. Firefox
	// opens it with the first bytes only, so a comment comes at once.
	if _, err := fmt.Fprint(w, ": open\n\n"); err != nil || flush() != nil {
		return
	}
	chat := r.URL.Query().Get("chat")
	s.pageCame(chat)
	defer s.pageLeft(chat)

	since := r.URL.Query().Get("since")
	for {
		s.mu.Lock()
		topics, next := s.feed.after(since), s.feed.changed
		since = s.feed.at(s.feed.count)
		s.mu.Unlock()

		for _, t := range topics {
			if _, err := fmt.Fprintf(w, "id: %s\ndata: %s %s\n\n", s.feed.at(t.count), t.name, t.value); err != nil {
				return
			}
		}
		if len(topics) > 0 && flush() != nil {
			return
		}
		select {
		case <-next:
		case <-r.Context().Done():
			return
		}
	}
}

// pageCame counts a visible page, and the chat that its panel shows, "" for
// none.
func (s *Server) pageCame(chat string) {
	s.mu.Lock()
	s.pages++
	if open := s.chatOf(chat); open != nil {
		s.shownChats[chat]++
		s.markSeen(open.Conv)
	}
	s.mu.Unlock()
	s.endShownSuccesses()
}

func (s *Server) pageLeft(chat string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages--
	if s.shownChats[chat]--; s.shownChats[chat] <= 0 {
		delete(s.shownChats, chat)
	}
}

// follow publishes the changes of the open store: from its watch, or from a
// timer when it has none. It runs before the first read, or a change between
// the two is missed.
func (s *Server) follow() {
	store := s.currentStore()
	s.followStore(store, s.watch(store.ctx, store.services.Repo))
}

// followStore publishes changes, the watch of store, until the operator leaves
// that store.
func (s *Server) followStore(store openStore, changes <-chan struct{}) {
	if s.opts.NoAutoRefresh {
		return
	}
	s.withStore(store.number, func() { s.watched = changes != nil })
	changed := func() { s.feed.publish(topicIssues, "") }
	ended := func() {
		s.watched = false
		changed()
	}
	s.run("store watch", func() {
		if changes != nil {
			for range changes {
				s.withStore(store.number, changed)
			}
			if store.ctx.Err() != nil {
				return
			}
			s.log.Warn("store change watch ended; the refresh timer is the only trigger")
			s.withStore(store.number, ended)
		}
		s.refreshOnTimer(store)
	})
}

// watch is the change signal of repo until ctx ends, or nil when there is none
// to follow.
func (s *Server) watch(ctx context.Context, repo repository.Repository) <-chan struct{} {
	if s.opts.NoAutoRefresh {
		return nil
	}
	watcher, ok := repo.(repository.ChangeWatcher)
	if !ok {
		return nil
	}
	changes, err := watcher.WatchChanges(ctx)
	if err != nil {
		s.log.Warn("store change watch not started; the refresh timer is the only trigger", "error", err.Error())
		return nil
	}
	return changes
}

func (s *Server) refreshOnTimer(store openStore) {
	s.withStore(store.number, func() { s.refreshDue = time.Now().Add(refreshInterval) })
	for wait := refreshInterval; ; {
		select {
		case <-time.After(wait):
		case <-store.ctx.Done():
			return
		}
		wait = refreshInterval
		s.withStore(store.number, func() {
			if s.pages > 0 {
				s.refreshIfDue()
				wait = time.Until(s.refreshDue)
			}
		})
	}
}

// refreshIfDue publishes the issues of a store with no watch when the last
// time is refreshInterval ago. The gate asks too, because the timer rests
// while no page is visible: a page that comes back then reads again. The
// caller holds s.mu.
func (s *Server) refreshIfDue() {
	now := time.Now()
	if s.refreshDue.IsZero() || now.Before(s.refreshDue) {
		return
	}
	s.feed.publish(topicIssues, "")
	s.refreshDue = now.Add(refreshInterval)
}

// serveReload makes every visible page read its issues and agents again.
func (s *Server) serveReload(w http.ResponseWriter, _ *http.Request) {
	s.reloadAgents()
	s.publish(topicIssues, "")
	w.WriteHeader(http.StatusNoContent)
}
