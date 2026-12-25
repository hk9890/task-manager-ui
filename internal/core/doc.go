// Package core holds what taskmgr-ui does, apart from any interface: the
// services an interface runs on, what its lists show, and the rules behind its
// actions.
//
// It imports no interface. A function that blocks takes a context and returns
// a result, and the caller decides where it runs. The package starts no
// goroutine and locks nothing. A state type such as AgentState belongs to one
// interface, which serialises every call to it. A refusal is returned as its
// reason in plain text, which names no key and has no style: each interface
// decides how to show it.
package core
