package web

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hk9890/task-manager-ui/internal/repository"
)

// openPage is a page that a browser shows: the answer of its event stream.
type openPage struct {
	header http.Header
	// stuck blocks each topic until it closes, as a browser that stops to read
	// after its stream is open.
	stuck chan struct{}
	leave context.CancelFunc
	over  chan struct{}

	mu   sync.Mutex
	text strings.Builder
}

func (p *openPage) Header() http.Header { return p.header }
func (p *openPage) WriteHeader(int)     {}
func (p *openPage) Flush()              {}

func (p *openPage) Write(data []byte) (int, error) {
	if p.stuck != nil && !strings.HasPrefix(string(data), ": open") {
		<-p.stuck
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.text.Write(data)
}

var messagePattern = regexp.MustCompile("id: (.*)\ndata: (.*)\n\n")

// topics is what the stream sent so far.
func (p *openPage) topics() []string {
	synctest.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	var topics []string
	for _, message := range messagePattern.FindAllStringSubmatch(p.text.String(), -1) {
		topics = append(topics, strings.TrimSpace(message[2]))
	}
	return topics
}

func (p *openPage) want(t *testing.T, when string, topics ...string) {
	t.Helper()
	if got := p.topics(); !slices.Equal(got, topics) {
		t.Errorf("%s: the stream sent %q, want %q", when, got, topics)
	}
}

// open connects a page that knows the value since.
func (h *harness) open(since string, stuck chan struct{}) *openPage {
	// http.Server gives each request this context (BaseContext).
	ctx, leave := context.WithCancel(h.http.BaseContext(nil))
	p := &openPage{header: http.Header{}, stuck: stuck, leave: leave, over: make(chan struct{})}
	r := h.request(http.MethodGet, "/events?since="+since).WithContext(ctx)
	go func() {
		defer close(p.over)
		h.http.Handler.ServeHTTP(p, r)
	}()
	synctest.Wait()
	return p
}

// load reads the board as a new page and gives the value it carries.
func (h *harness) load(t *testing.T) string {
	t.Helper()
	since := regexp.MustCompile(`data-since="([^"]+)"`).FindStringSubmatch(h.get("/board").Body.String())
	if since == nil {
		t.Fatal("the page has no value of the stream")
	}
	return since[1]
}

// watchedRepository signals a change of the store on changes.
type watchedRepository struct {
	repository.Repository
	changes chan struct{}
	err     error
}

func (r watchedRepository) WatchChanges(context.Context) (<-chan struct{}, error) {
	return r.changes, r.err
}

// inBubble runs test on a clock of its own.
func inBubble(t *testing.T, test func(t *testing.T, h *harness), edit ...func(*Options)) {
	t.Helper()
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) { test(t, newHarness(t, dir, edit...)) })
}

func TestAChangeBetweenThePageAndTheStreamArrives(t *testing.T) {
	t.Parallel()

	var change func()
	inBubble(t, func(t *testing.T, h *harness) {
		change = func() {}
		quiet := h.open(h.load(t), nil)
		quiet.want(t, "no change")
		if got := quiet.text.String(); got != ": open\n\n" {
			t.Errorf("a new stream starts with %q, and Firefox opens it with the first bytes only", got)
		}

		// The store changes while the page reads it.
		change = func() { h.publish(topicIssues, "") }
		page := h.open(h.load(t), nil)
		page.want(t, "a change during the read", "issues")
		quiet.want(t, "a change after the start", "issues")
		h.publish(topicTheme, "nord")
		page.want(t, "a second change", "issues", "theme nord")
	}, func(o *Options) {
		o.Services.Repo = notingRepository{o.Services.Repo, func() { change() }}
	})
}

// A page of an earlier process gets every topic, and with them the number of
// the store that is open now.
func TestAValueOfAnotherProcessBringsEveryTopic(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.publish(topicIssues, "")
		every := []string{"agents", "chat", "notices", "theme " + h.opts.Services.Config.UI.Theme, "store " + h.currentStore().number, "issues"}
		earlier := newFeed("", "")
		for _, since := range []string{earlier.at(7), "", "broken", h.feed.process + "-x"} {
			h.open(since, nil).want(t, "since "+since, every...)
		}
		h.open(h.load(t), nil).want(t, "a page of this process")
	})
}

func TestASlowPageBlocksNoOtherPage(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		stuck := make(chan struct{})
		slow, quick := h.open(h.load(t), stuck), h.open(h.load(t), nil)
		h.publish(topicIssues, "")
		quick.want(t, "beside a stuck page", "issues")
		h.publish(topicIssues, "")
		quick.want(t, "beside a stuck page", "issues", "issues")
		close(stuck)
		slow.want(t, "once it reads on", "issues", "issues")
	})
}

func TestTheStopEndsEveryStream(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		pages := []*openPage{h.open(h.load(t), nil), h.open("", nil)}
		h.Shutdown(func(string) {})
		synctest.Wait()
		for i, page := range pages {
			select {
			case <-page.over:
			default:
				t.Errorf("the stream of page %d goes on after the stop", i)
				page.leave()
			}
		}
	})
}

func TestTheTimerRunsForAVisiblePageOfAStoreWithNoWatch(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.follow()
		since := h.load(t)
		time.Sleep(10*time.Minute + 30*time.Second)
		synctest.Wait()
		if h.feed.count != 0 {
			t.Errorf("%d changes with no page", h.feed.count)
		}

		// The page was hidden meanwhile, so it reads again at once.
		page := h.open(since, nil)
		page.want(t, "back after ten minutes", "issues")
		time.Sleep(refreshInterval - time.Second)
		page.want(t, "before a minute is over", "issues")
		time.Sleep(2 * time.Second)
		page.want(t, "after a minute", "issues", "issues")
		h.open(h.load(t), nil).want(t, "a new page")

		page.leave()
	})
}

func TestAWatchedStoreNeedsNoTimer(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		changes := make(chan struct{})
		h := newHarness(t, dir, func(o *Options) { o.Services.Repo = watchedRepository{o.Services.Repo, changes, nil} })
		h.follow()
		page := h.open(h.load(t), nil)
		time.Sleep(10 * time.Minute)
		page.want(t, "with no change of the store")
		changes <- struct{}{}
		page.want(t, "after a change", "issues")

		// A watch that ends can have missed a change, and the timer takes over.
		close(changes)
		page.want(t, "after the watch", "issues", "issues")
		time.Sleep(refreshInterval + time.Second)
		page.want(t, "a minute later", "issues", "issues", "issues")
		if got := len(h.logged.records(t, "store change watch ended; the refresh timer is the only trigger")); got != 1 {
			t.Errorf("%d records of the end of the watch, want 1", got)
		}
	})
}

func TestAWatchThatDoesNotStartLeavesTheTimer(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.follow()
		page := h.open(h.load(t), nil)
		time.Sleep(refreshInterval + time.Second)
		page.want(t, "after a minute", "issues")
		if got := len(h.logged.records(t, "store change watch not started; the refresh timer is the only trigger")); got != 1 {
			t.Errorf("%d records of the watch, want 1", got)
		}
	}, func(o *Options) { o.Services.Repo = watchedRepository{o.Services.Repo, nil, errors.New("no inotify")} })
}

func TestNoAutoRefreshLeavesReloadAlone(t *testing.T) {
	t.Parallel()

	for name, watched := range map[string]bool{"a watched store": true, "a store with no watch": false} {
		dir := t.TempDir()
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				changes := make(chan struct{}, 1)
				changes <- struct{}{}
				h := newHarness(t, dir, func(o *Options) {
					o.NoAutoRefresh = true
					if watched {
						o.Services.Repo = watchedRepository{o.Services.Repo, changes, nil}
					}
				})
				h.follow()
				page := h.open(h.load(t), nil)
				time.Sleep(10 * time.Minute)
				h.load(t)
				page.want(t, "with no reload")
				if w := h.do(h.request(http.MethodPost, "/reload")); w.Code != http.StatusNoContent {
					t.Errorf("reload: %d, want 204", w.Code)
				}
				page.want(t, "after a reload", "issues")
			})
		})
	}
}

// Each live region of each template names its topics, and holds no field that
// an operator types into.
func TestEveryRegionHasTopicsAndNoTextField(t *testing.T) {
	t.Parallel()

	define := regexp.MustCompile(`(?s){{define "(\w+)"}}(.*?)(?:{{define|\z)`)
	include := regexp.MustCompile(`{{template "(\w+)"`)
	field := regexp.MustCompile(`<(textarea|select|input)\b[^>]*>|contenteditable`)
	opening := regexp.MustCompile(`^<\w+ [^>]*\bdata-topics="([a-z ]+)"`)
	known := newFeed("", "").topics

	files, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	regions := 0
	for _, file := range files {
		data, err := templateFiles.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		bodies := map[string]string{}
		rest := string(data)
		for {
			at := define.FindStringSubmatchIndex(rest)
			if at == nil {
				break
			}
			bodies[rest[at[2]:at[3]]] = rest[at[4]:at[5]]
			rest = rest[at[5]:]
		}
		for name, body := range bodies {
			if name != "region" && !strings.Contains(body, "data-topics") {
				if strings.Contains(body, `id="region"`) {
					t.Errorf("%s: %q holds a region outside its template", file, name)
				}
				continue
			}
			regions++
			topics := opening.FindStringSubmatch(body)
			if topics == nil {
				t.Errorf("%s: the region %q has no data-topics", file, name)
				continue
			}
			for waited := range strings.FieldsSeq(topics[1]) {
				if !slices.ContainsFunc(known, func(k topic) bool { return k.name == waited }) {
					t.Errorf("%s: the region %q waits for %q, which the server never sends", file, name, waited)
				}
			}
			for _, included := range include.FindAllStringSubmatch(body, -1) {
				body += bodies[included[1]]
			}
			for _, found := range field.FindAllString(body, -1) {
				if !strings.Contains(found, `type="hidden"`) {
					t.Errorf("%s: the region %q holds the field %s", file, name, found)
				}
			}
		}
	}
	if regions < 3 {
		t.Errorf("found only %d regions", regions)
	}
}
