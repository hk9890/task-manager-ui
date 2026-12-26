package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

// offer registers the store name, with one issue in it, and returns its
// repository.
func (h *harness) offer(name string) *fakes.TrackedRepository {
	repo := fakes.NewTracked()
	repo.Memory.Seed(memoryrepo.Issue{ID: name + "-1", Title: "Issue of " + name, Status: "open", Type: "task"})
	h.offerRepo(name, repo)
	return repo
}

func (h *harness) offerRepo(name string, repo repository.Repository) {
	if h.catalog.Opens == nil {
		h.catalog.Opens = map[string]storecatalog.Opened{}
	}
	path := "/stores/" + name
	h.catalog.Opens[name] = storecatalog.Opened{Repo: repo, Name: name, ProjectPath: "/projects/" + name, StorePath: path}
	h.catalog.Entries = append(h.catalog.Entries, storecatalog.Entry{Name: name, ProjectPath: "/projects/" + name, StorePath: path, Health: storecatalog.HealthOK})
}

func named(name string) url.Values { return url.Values{"name": {name}} }

func assertLeadsToTheBoard(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusNoContent || w.Header().Get("HX-Redirect") != "/board" {
		t.Errorf("got %d to %q, want 204 to the board: %s", w.Code, w.Header().Get("HX-Redirect"), w.Body)
	}
}

func TestOpenShowsTheOtherStoreInEveryPage(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.seed("demo-1", "Issue of demo", "open")
		other := h.offer("other")
		pages := []*openPage{h.open(h.load(t), nil), h.open(h.load(t), nil)}
		oldPost := h.request(http.MethodPost, "/stores/open")
		calls := h.repo.CallCount()

		assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
		number := h.currentStore().number
		for _, page := range pages {
			page.want(t, "after the switch", "store "+number, "notices")
		}

		w := h.do(oldPost)
		if w.Code != http.StatusConflict {
			t.Errorf("a post with the old number: %d, want 409", w.Code)
		}
		if h.repo.CallCount() != calls || other.CallCount() != 0 {
			t.Error("the switch and the old post called a repository")
		}

		body := h.get("/board").Body.String()
		assertHas(t, body, ">other</a>", "Issue of other", "Opened store other")
		if strings.Contains(body, "Issue of demo") {
			t.Error("the board shows the store of before")
		}
		if got := h.currentStore().services.ProjectRoot; got != "/projects/other" {
			t.Errorf("the launchers run in %q", got)
		}
		if h.opts.Services.StoreName != "demo" {
			t.Error("the services that the start gave are changed")
		}
		for _, page := range pages {
			page.leave()
		}
	})
}

func TestOpenOnTheActiveStoreChangesNothing(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.offer("demo")
	before, count := h.currentStore(), h.feed.count
	assertLeadsToTheBoard(t, h.post("/stores/open", named("demo")))
	if after := h.currentStore(); after.number != before.number || after.ctx.Err() != nil {
		t.Errorf("the store number was %s and is %s, context %v", before.number, after.number, after.ctx.Err())
	}
	if h.feed.count != count {
		t.Error("the pages were told of a change")
	}
}

// A request that waits in its read while the operator switches gets a 409. Its
// result reaches neither the page nor the state, whether the read fails with
// the context of the store or ends well.
func TestAReadAcrossASwitchGetsA409(t *testing.T) {
	t.Parallel()

	for name, ends := range map[string]func(context.Context) context.Context{
		"a read that the switch ends": func(ctx context.Context) context.Context { return ctx },
		"a read that ends well":       context.WithoutCancel,
	} {
		for _, tc := range []struct {
			target, htmx, record string
			gated                fakes.Method
		}{
			{"/board", "", "the board was not read", fakes.MethodDashboard},
			{"/board", "true", "the board was not read", fakes.MethodDashboard},
			{"/docs", "", "the docs were not read", fakes.MethodSearch},
			{"/docs", "true", "the docs were not read", fakes.MethodSearch},
			{"/agents", "", "the agents were not read", fakes.MethodSearch},
			{"/agents", "true", "the agents were not read", fakes.MethodSearch},
			{"/search?q=a", "", "the store was not searched", fakes.MethodSearch},
			{"/search?q=a", "true", "the store was not searched", fakes.MethodSearch},
		} {
			t.Run(name+", "+tc.target+", htmx "+tc.htmx, func(t *testing.T) {
				t.Parallel()
				var held *fakes.DelayingRepository
				h := newHarness(t, t.TempDir(), func(o *Options) {
					held = fakes.NewDelayingRepository(o.Services.Repo, tc.gated)
					o.Services.Repo = contextRepository{held, ends}
				})
				h.offer("other")
				r := h.request(http.MethodGet, tc.target)
				r.Header.Set("HX-Request", tc.htmx)
				answers := make(chan *httptest.ResponseRecorder, 1)
				go func() { answers <- h.do(r) }()
				awaitRead(t, held)

				assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
				if ends(t.Context()) != t.Context() {
					held.ReleaseAll()
				}
				select {
				case w := <-answers:
					if w.Code != http.StatusConflict {
						t.Errorf("got %d, want 409", w.Code)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("the switch did not end the read of the old store")
				}
				if got := h.noticeTexts(); !slices.Equal(got, []string{"Opened store other"}) {
					t.Errorf("the notices are %q, want the switch alone", got)
				}
				if got := len(h.logged.records(t, tc.record)); got != 0 {
					t.Errorf("%d records of a failed read, want none", got)
				}
			})
		}
	}
}

// contextRepository reads the lists under another context.
type contextRepository struct {
	repository.Repository
	change func(context.Context) context.Context
}

func (c contextRepository) Dashboard(ctx context.Context, opts repository.DashboardOptions) (repository.DashboardData, error) {
	return c.Repository.Dashboard(c.change(ctx), opts)
}

func (c contextRepository) Search(ctx context.Context, query domain.SearchIssuesQuery) (domain.SearchResultPage, error) {
	return c.Repository.Search(c.change(ctx), query)
}

// heldCatalog keeps the open of one store until a test lets it go.
type heldCatalog struct {
	*fakes.FakeStoreCatalog
	name          string
	reached, open chan struct{}
}

func (c heldCatalog) Open(ctx context.Context, name string) (storecatalog.Opened, error) {
	if name == c.name {
		close(c.reached)
		<-c.open
	}
	return c.FakeStoreCatalog.Open(ctx, name)
}

// A slow open does not replace the store that another tab opened meanwhile.
func TestASlowOpenLosesToALaterSwitch(t *testing.T) {
	t.Parallel()

	for name, fails := range map[string]bool{"an open that works": false, "an open that fails": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			held := heldCatalog{&fakes.FakeStoreCatalog{}, "slow", make(chan struct{}), make(chan struct{})}
			h := newHarness(t, t.TempDir(), func(o *Options) { o.Services.StoreCatalog = held })
			h.catalog = held.FakeStoreCatalog
			h.offer("quick")
			if !fails {
				h.offer("slow")
			}
			answers := make(chan *httptest.ResponseRecorder, 1)
			go func() { answers <- h.post("/stores/open", named("slow")) }()
			<-held.reached
			assertLeadsToTheBoard(t, h.post("/stores/open", named("quick")))
			number := h.currentStore().number
			close(held.open)
			if w := <-answers; w.Code != http.StatusConflict {
				t.Errorf("the slow open: %d, want 409", w.Code)
			}
			if after := h.currentStore(); after.number != number || after.services.StoreName != "quick" {
				t.Errorf("the store is %s (%s), want quick (%s)", after.services.StoreName, after.number, number)
			}
			if got := h.noticeTexts(); !slices.Equal(got, []string{"Opened store quick"}) {
				t.Errorf("the notices are %q", got)
			}
		})
	}
}

// A closed tab does not stop an open or a create half done.
func TestAnOpenOutlivesItsTab(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.offer("other")
	ctx, leave := context.WithCancel(t.Context())
	leave()
	r := h.request(http.MethodPost, "/stores/open?name=other").WithContext(ctx)
	r.Form = named("other")
	r.PostForm = r.Form
	h.do(r)
	if got := h.currentStore(); got.services.StoreName != "other" || got.ctx.Err() != nil {
		t.Errorf("the store is %s, context %v", got.services.StoreName, got.ctx.Err())
	}
}

type watchRepository struct {
	repository.Repository
	changes chan struct{}
	watched *context.Context
}

func (r watchRepository) WatchChanges(ctx context.Context) (<-chan struct{}, error) {
	*r.watched = ctx
	return r.changes, nil
}

// The pages follow the store that is open, and nothing of the one before.
func TestTheWatchFollowsTheSwitch(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		var watched context.Context
		changes := make(chan struct{})
		h.offerRepo("other", watchRepository{fakes.NewTracked(), changes, &watched})
		h.offer("third")
		h.follow()
		h.post("/stores/open", named("other"))
		page := h.open(h.load(t), nil)
		time.Sleep(10 * time.Minute)
		page.want(t, "a watched store, after one with the timer", "notices")
		changes <- struct{}{}
		page.want(t, "after a change", "notices", "issues")

		h.post("/stores/open", named("third"))
		if watched.Err() == nil {
			t.Error("the watch of the store of before goes on")
		}
		number := h.currentStore().number
		page.want(t, "after the second switch", "notices", "issues", "store "+number, "notices")
		changes <- struct{}{}
		close(changes)
		synctest.Wait()
		page.want(t, "after a late signal", "notices", "issues", "store "+number, "notices")
		time.Sleep(refreshInterval + time.Second)
		page.want(t, "a minute later, with no watch", "notices", "issues", "store "+number, "notices", "notices", "issues")
		page.leave()
	})
}

func TestAFailedOpenKeepsTheStore(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	number := h.currentStore().number
	if w := h.post("/stores/open", named("gone")); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("got %d, want 422", w.Code)
	}
	if h.currentStore().number != number {
		t.Error("the store changed")
	}
	if texts := h.noticeTexts(); len(texts) != 1 || !strings.Contains(texts[0], "Failed to open store gone: ") {
		t.Errorf("the notices are %q", texts)
	}
	if got := len(h.logged.records(t, "failed to open task-manager store")); got != 1 {
		t.Errorf("%d records, want 1", got)
	}
}

func TestTheStoresPageListsEveryStore(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) { o.BesideTUI = true })
	h.offer("demo")
	h.offer("other")
	h.catalog.Entries = append(h.catalog.Entries, storecatalog.Entry{Name: "<b>", StorePath: "/stores/b", Health: storecatalog.HealthBroken, Detail: "permission denied"})
	h.catalog.Sync = storecatalog.SyncStatus{SetUp: true, Branch: "machine/m1"}
	body := h.get("/stores").Body.String()
	assertHas(t, body, "/projects/other", "<strong>active</strong>", "Not synced yet · machine/m1", "keeps its own store",
		"Store &lt;b&gt; is broken and cannot be opened\npermission denied")
	if got := strings.Count(body, `hx-post="/stores/open"`); got != 2 {
		t.Errorf("%d stores have Open, want the two that can be opened", got)
	}
	if strings.Contains(body, `id="create-`) {
		t.Error("the page offers to create a store, and the start found one")
	}

	h.catalog.SyncErr = errors.New("no machine ID")
	if body := h.get("/stores").Body.String(); strings.Contains(body, "machine/m1") || !strings.Contains(body, "/projects/other") {
		t.Errorf("with no sync state:\n%s", body)
	}
	h.catalog.Err = errors.New("the registry is broken")
	if w := h.region("/stores"); w.Code != http.StatusInternalServerError || w.Body.Len() != 0 {
		t.Errorf("a failed list: %d with %q, want 500 and the old rows", w.Code, w.Body)
	}
}

// The list has no way back to a local store, so the page says how to open it.
func TestTheStoresPageSaysThatItListsNoLocalStore(t *testing.T) {
	t.Parallel()

	const note = "A local .tasks store is not listed here: open it by starting taskmgr-ui in its project."
	for name, tc := range map[string]struct {
		started string
		offered string
		want    int
	}{
		"a local store":                       {"/projects/demo/.tasks", "other", 1},
		"a central store":                     {"/stores/demo", "other", 0},
		"a central store and no other listed": {"/stores/demo", "", 1},
		"a local store and none listed":       {"/projects/demo/.tasks", "", 1},
	} {
		h := newHarness(t, t.TempDir(), func(o *Options) { o.Services.ActiveStorePath = tc.started })
		if tc.offered != "" {
			h.offer(tc.offered)
		}
		if got := strings.Count(h.get("/stores").Body.String(), note); got != tc.want {
			t.Errorf("%s is open: the note stands %d times, want %d", name, got, tc.want)
		}
		if tc.offered == "" {
			continue
		}
		assertLeadsToTheBoard(t, h.post("/stores/open", named(tc.offered)))
		if got := strings.Count(h.region("/stores").Body.String(), note); got != tc.want {
			t.Errorf("%s was open at the start: the note stands %d times, want %d", name, got, tc.want)
		}
	}
}

func TestWithNoStoreEveryPageLeadsToTheStores(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		start core.Startup
		wants []string
		forms int
	}{
		"no store here":             {core.Startup{UnresolvedStore: "No task-manager store for /tmp/x", StorelessDir: "/tmp/x"}, []string{"No store is open", "No task-manager store for /tmp/x"}, 2},
		"no such central store":     {core.Startup{UnresolvedStore: `No central store is registered as "x"`}, []string{"No store is open", "registered as &#34;x&#34;"}, 0},
		"a link that does not open": {core.Startup{LinkError: "invalid taskmgr link <b>"}, []string{"Cannot open the link", "invalid taskmgr link &lt;b&gt;"}, 0},
	} {
		h := newHarness(t, t.TempDir(), func(o *Options) { o.Startup = tc.start })
		for _, target := range []string{"/board?q=a", "/docs", "/search?q=a", "/issues/demo-1", "/issues/new", "/issues/demo-1/edit", "/settings"} {
			if w := h.get(target); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/stores" {
				t.Errorf("%s: %s: %d to %q, want 303 to the stores", name, target, w.Code, w.Header().Get("Location"))
			}
		}
		if w := h.post("/settings", setting("theme", "catppuccin-latte")); w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: a setting: %d, want 422", name, w.Code)
		}
		for _, target := range []string{"/issues", "/issues/demo-1", "/issues/demo-1/comments", "/issues/demo-1/launch/nvim"} {
			if w := h.post(target, url.Values{"title": {"x"}, "text": {"x"}}); w.Code != http.StatusUnprocessableEntity {
				t.Errorf("%s: a post to %s: %d, want 422", name, target, w.Code)
			}
		}
		w := h.get("/stores")
		if w.Code != http.StatusOK {
			t.Errorf("%s: status %d", name, w.Code)
		}
		assertHas(t, w.Body.String(), tc.wants...)
		for from, want := range map[string]struct{ push, replace string }{"/help": {push: "/stores"}, "/stores": {replace: "/stores"}} {
			searched := h.request(http.MethodGet, "/stores")
			searched.Header.Set("HX-Request", "true")
			searched.Header.Set("HX-Request-Type", "full")
			searched.Header.Set("HX-Current-URL", h.origin()+from)
			header := h.do(searched).Header()
			if push, replace := header.Get("HX-Push-Url"), header.Get("HX-Replace-Url"); push != want.push || replace != want.replace {
				t.Errorf("%s: a search in the head of %s: push %q, replace %q, want %+v", name, from, push, replace, want)
			}
		}
		if got := strings.Count(w.Body.String(), `hx-post="/stores"`); got != tc.forms {
			t.Errorf("%s: %d forms to create a store, want %d", name, got, tc.forms)
		}
		h.assertNothingRan(t, name)

		h.offer("other")
		assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
		assertHas(t, h.get("/board").Body.String(), "Issue of other")
	}
}

// A list that cannot be read hides neither the reason for no store nor the
// forms.
func TestAFailedListKeepsTheReasonAndTheForms(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) {
		o.Startup = core.Startup{UnresolvedStore: "No task-manager store for /tmp/x", StorelessDir: "/tmp/x"}
	})
	h.catalog.Err = errors.New("the registry is <b>broken")
	w := h.get("/stores")
	if w.Code != http.StatusOK {
		t.Errorf("status %d, want 200", w.Code)
	}
	assertHas(t, w.Body.String(), "No task-manager store for /tmp/x", `id="create-local"`, `id="create-central"`,
		"The stores could not be listed: the registry is &lt;b&gt;broken")
	if strings.Contains(w.Body.String(), "No central task-manager stores are registered") {
		t.Error("the page says that there are no stores, and it could not read them")
	}
	if got := h.logged.records(t, "failed to list central task-manager stores"); len(got) != 1 || got[0]["level"] != "WARN" {
		t.Errorf("records %v, want one WARN", got)
	}
	if got := h.catalog.SyncCalls(); got != 0 {
		t.Errorf("sync state read %d times after a failed list, want 0", got)
	}
}

func TestTheCreateFormMakesAStoreAndOpensIt(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) {
		o.Startup = core.Startup{UnresolvedStore: "No task-manager store for /tmp/new", StorelessDir: "/tmp/new", OpenIssue: "demo-1"}
	})
	assertHas(t, h.get("/stores").Body.String(), `name="name" value="new"`, `name="prefix" value="pfx"`)

	central := url.Values{"kind": {"central"}, "name": {" "}, "prefix": {"mine"}}
	w := h.post("/stores", central)
	if w.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(w.Body.String(), `<form id="create-central"`) {
		t.Errorf("no name: %d with %s, want 422 with the form", w.Code, w.Body)
	}
	assertHas(t, w.Body.String(), "Enter a name for the central store", `value="mine"`)

	central.Set("name", "taken")
	h.catalog.CreateErr = errors.New("a store named taken exists")
	assertHas(t, h.post("/stores", central).Body.String(), "a store named taken exists", `value="taken"`)

	h.offer("new")
	h.catalog.CreateErr, h.catalog.Created = nil, h.catalog.Opens["new"]
	h.catalog.Entries = nil
	assertLeadsToTheBoard(t, h.post("/stores", url.Values{"kind": {"local"}, "prefix": {"mine"}}))
	creates := h.catalog.Creates()
	if got, want := creates[len(creates)-1], (fakes.StoreCreateCall{Dir: "/tmp/new", Prefix: "mine"}); got != want {
		t.Errorf("created %+v, want %+v", got, want)
	}
	assertHas(t, h.get("/board").Body.String(), "Issue of new")
	if strings.Contains(h.get("/stores").Body.String(), "Create a") {
		t.Error("the page offers a second store for the directory")
	}
	if strings.Contains(h.URL(), "demo-1") {
		t.Errorf("the address is %s, of an issue of the store of before", h.URL())
	}
	if w := h.post("/stores", central); w.Code != http.StatusNotFound {
		t.Errorf("a create with no directory: %d, want 404", w.Code)
	}
}
