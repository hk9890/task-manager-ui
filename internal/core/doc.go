// Package core holds what taskmgr-ui does, apart from any interface: the
// services an interface runs on, and the rules behind its actions.
//
// It imports no interface. A function that blocks takes a context and returns
// a result, and the caller decides where it runs. The package starts no
// goroutine, locks nothing, and returns facts: each interface writes its own
// messages and names its own keys.
package core
