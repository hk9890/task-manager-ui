package web

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
)

const (
	// maxNotices is the most notices the server keeps, and successTime how
	// long a success stays once a visible page shows it.
	maxNotices  = 20
	successTime = 5 * time.Second
)

// notice is one outcome for the operator. A success ends by itself; an error
// stays until the operator dismisses it.
type notice struct {
	ID      int
	Text    string
	Success bool
	// Progress says that work runs. The end of the work ends the notice.
	Progress bool
	// conv is the conversation that Open shows, nil for none.
	conv *core.Conversation
	// ending says that the time of a success runs.
	ending bool
}

// CanOpen reports whether the notice leads to a conversation.
func (n notice) CanOpen() bool { return n.conv != nil }

// notify shows text on every page. The same outcome again replaces its older
// notice, so a refresh that fails each minute is one line.
func (s *Server) notify(text string, success bool) {
	s.mu.Lock()
	s.addNotice(notice{Text: text, Success: success})
	s.mu.Unlock()
	s.endShownSuccesses()
}

// notifyProgress shows text on every page until ended is called.
func (s *Server) notifyProgress(text string) (ended func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.addNotice(notice{Text: text, Progress: true})
	return func() { s.dropNotice(id) }
}

// addNotice is notify for a caller that holds s.mu. After a success, the
// caller calls endShownSuccesses once it let the lock go.
func (s *Server) addNotice(added notice) (id int) {
	s.notices = slices.DeleteFunc(s.notices, func(n notice) bool {
		if added.conv != nil || n.conv != nil {
			return n.conv == added.conv
		}
		// Two starts can have the same text, and each ends its own notice.
		return !n.Progress && n.Text == added.Text && n.Success == added.Success
	})
	if len(s.notices) == maxNotices {
		oldest := max(0, slices.IndexFunc(s.notices, func(n notice) bool { return n.Success }))
		s.notices = slices.Delete(s.notices, oldest, oldest+1)
	}
	s.lastNotice++
	added.ID = s.lastNotice
	s.notices = append(s.notices, added)
	s.feed.publish(topicNotices, "")
	return added.ID
}

// refuse answers a request that has no form to show the reason in: it leaves
// text as a notice.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, text string) {
	if s.finish(w, r, func() { s.addNotice(notice{Text: text}) }) {
		// htmx swaps a 422, and this one has no text: it would empty the target.
		w.Header().Set("HX-Reswap", "none")
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
}

// endShownSuccesses starts the time of each success that a visible page shows.
func (s *Server) endShownSuccesses() {
	var shown []int
	s.mu.Lock()
	if s.pages > 0 {
		for i := range s.notices {
			if n := &s.notices[i]; n.Success && !n.ending {
				n.ending = true
				shown = append(shown, n.ID)
			}
		}
	}
	s.mu.Unlock()
	for _, id := range shown {
		s.run("notice end", func() {
			select {
			case <-time.After(successTime):
				s.dropNotice(id)
			case <-s.ctx.Done():
			}
		})
	}
}

func (s *Server) dropNotice(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := slices.IndexFunc(s.notices, func(n notice) bool { return n.ID == id })
	if at < 0 {
		return
	}
	s.notices = slices.Delete(s.notices, at, at+1)
	s.feed.publish(topicNotices, "")
}

func (s *Server) currentNotices() []notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.notices)
}

func (s *Server) serveNotices(w http.ResponseWriter, _ *http.Request) {
	s.write(w, http.StatusOK, noticesTemplate, "notices", s.currentNotices(), true)
}

func (s *Server) serveDismiss(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.dropNotice(id)
	w.WriteHeader(http.StatusNoContent)
}
