package core

import (
	"github.com/hk9890/task-manager-ui/internal/agent"
)

// LastMessage is the last thing an agent said, or why the read of it failed.
type LastMessage struct {
	Text string
	Err  error

	// activity and status are what the agent did when it was read.
	activity string
	status   agent.Status
	// retry says that a failed read may be tried again.
	retry bool
}

// LastMessages is the last message of each agent, and the rule for when an
// interface reads it again (agent.Host.Read, which runs the host). The zero
// value is ready to use. The interface runs the read between Begin and End.
type LastMessages struct {
	// kept is by agent.Agent.Key, as reading is, the reads in flight.
	kept    map[string]LastMessage
	reading map[string]bool
}

// Wants reports whether the last message of a is to be read: a is live, no
// read of it is in flight, and its message is not known, was read while a did
// something else, or failed to read before the last Retry.
func (l *LastMessages) Wants(a agent.Agent) bool {
	if a.Status == agent.Gone || l.reading[a.Key()] {
		return false
	}
	last, known := l.kept[a.Key()]
	return !known || last.retry || last.activity != a.Activity || last.status != a.Status
}

// Begin reports whether the last message of a is to be read (Wants), and
// records that the read is in flight.
func (l *LastMessages) Begin(a agent.Agent) bool {
	if !l.Wants(a) {
		return false
	}
	if l.reading == nil {
		l.reading = make(map[string]bool)
	}
	l.reading[a.Key()] = true
	return true
}

// End keeps the result of the read of a, which is a as Begin got it.
func (l *LastMessages) End(a agent.Agent, text string, err error) {
	delete(l.reading, a.Key())
	if l.kept == nil {
		l.kept = make(map[string]LastMessage)
	}
	l.kept[a.Key()] = LastMessage{Text: text, Err: err, activity: a.Activity, status: a.Status}
}

// Retry lets each failed read run again, and reports whether one may that
// might not before. An interface calls it after a poll and never from the
// failure itself: that would loop on a host that keeps failing.
func (l *LastMessages) Retry() bool {
	found := false
	for key, last := range l.kept {
		if last.Err != nil && !last.retry {
			last.retry = true
			l.kept[key] = last
			found = true
		}
	}
	return found
}

// Forget drops every message, so each is read again.
func (l *LastMessages) Forget() { clear(l.kept) }

// Of is the last message of a, and false while none is known. One that a read
// in flight replaces is still here.
func (l *LastMessages) Of(a agent.Agent) (LastMessage, bool) {
	last, known := l.kept[a.Key()]
	return last, known
}

// Reading reports whether a read of the last message of a is in flight.
func (l *LastMessages) Reading(a agent.Agent) bool { return l.reading[a.Key()] }
