package core

import (
	"context"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func TestStoreRefusalNamesTheHealthAndTheReason(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		entry storecatalog.Entry
		want  string
	}{
		"usable":   {storecatalog.Entry{Name: "a", Health: storecatalog.HealthOK}, ""},
		"dangling": {storecatalog.Entry{Name: "a", Health: storecatalog.HealthDangling}, "Store a is dangling and cannot be opened"},
		"broken": {
			storecatalog.Entry{Name: "a", Health: storecatalog.HealthBroken, Detail: "permission denied"},
			"Store a is broken and cannot be opened\npermission denied",
		},
	}
	for name, tc := range cases {
		if got := StoreRefusal(tc.entry); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestProposeStoreFillsTheDefaults(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{}
	dir := "/dev/wid\nget"
	prefix := catalog.DerivePrefix(dir)

	if got, want := ProposeStore(catalog, LocalStore, dir), (NewStore{Kind: LocalStore, Dir: dir, Prefix: prefix}); got != want {
		t.Errorf("local: got %+v, want %+v", got, want)
	}
	if got, want := ProposeStore(catalog, CentralStore, dir), (NewStore{Kind: CentralStore, Dir: dir, Name: "wid get", Prefix: prefix}); got != want {
		t.Errorf("central: got %+v, want %+v", got, want)
	}
}

func TestNewStoreRefusesABlankField(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		store   NewStore
		refused bool
	}{
		{NewStore{Kind: LocalStore, Prefix: "wdg"}, false},
		{NewStore{Kind: LocalStore, Prefix: "  "}, true},
		{NewStore{Kind: CentralStore, Name: " ", Prefix: "wdg"}, true},
		{NewStore{Kind: CentralStore, Name: "widget"}, true},
		{NewStore{Kind: CentralStore, Name: "widget", Prefix: "wdg"}, false},
	} {
		if got := tc.store.Refusal(); (got != "") != tc.refused {
			t.Errorf("%+v: got refusal %q, want refused %v", tc.store, got, tc.refused)
		}
	}
}

func TestCreateStoreTrimsWhatWasTyped(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{}
	for _, kind := range []StoreKind{LocalStore, CentralStore} {
		if _, err := CreateStore(context.Background(), catalog, NewStore{Kind: kind, Dir: "/dev/widget", Name: " widget ", Prefix: " wdg "}); err != nil {
			t.Fatalf("CreateStore: %v", err)
		}
	}

	creates := catalog.Creates()
	if len(creates) != 2 || creates[0].Central || creates[0].Prefix != "wdg" ||
		!creates[1].Central || creates[1].Name != "widget" || creates[1].Prefix != "wdg" {
		t.Errorf("creates: got %+v, want a local and a central store with trimmed values", creates)
	}
}

func TestEveryStoreCallReportsAMissingCatalog(t *testing.T) {
	t.Parallel()

	if _, err := ListStores(context.Background(), nil); err == nil {
		t.Error("ListStores without a catalog: got no error")
	}
	if _, err := OpenStore(context.Background(), nil, "acme"); err == nil {
		t.Error("OpenStore without a catalog: got no error")
	}
	if _, err := CreateStore(context.Background(), nil, NewStore{Kind: LocalStore}); err == nil {
		t.Error("CreateStore without a catalog: got no error")
	}
}
