package web

import (
	"context"
	"crypto/rand"

	"github.com/hk9890/task-manager-ui/internal/core"
)

// openStore is one opening of a store. A request works on the one the gate
// gave it.
type openStore struct {
	services core.Services
	// number is the mark of this opening, which no other one has: its first
	// part is random for each process, and its second counts. A page carries
	// it, so a page of an earlier process acts on no wrong store. An issue ID
	// proves nothing, because two stores can have one prefix.
	number string
}

func firstStore(services core.Services) openStore {
	return openStore{services: services, number: rand.Text() + "-1"}
}

func (s *Server) currentStore() openStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store
}

type storeKey struct{}

func withStore(ctx context.Context, store openStore) context.Context {
	return context.WithValue(ctx, storeKey{}, store)
}

func storeOf(ctx context.Context) openStore {
	return ctx.Value(storeKey{}).(openStore)
}
