package core

import (
	"errors"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
)

func TestALastMessageIsReadAgainOnlyWhenTheAgentMovedOn(t *testing.T) {
	t.Parallel()

	var messages LastMessages
	a := live("s-1", "1", agent.Running)
	if !messages.Begin(a) || !messages.Reading(a) {
		t.Fatal("the first read of a live agent did not begin")
	}
	if messages.Begin(a) {
		t.Error("a second read began while one is in flight")
	}
	if !messages.Begin(live("s-2", "2", agent.Idle)) {
		t.Error("a read of one agent holds back the read of another")
	}
	messages.End(a, "said", nil)
	if last, known := messages.Of(a); !known || last.Text != "said" || messages.Reading(a) {
		t.Errorf("after the read: %+v, known %v, reading %v", last, known, messages.Reading(a))
	}
	if messages.Wants(a) {
		t.Error("an agent that does the same is read again")
	}

	status, activity := a, a
	status.Status, activity.Activity = agent.Idle, "Editing"
	if !messages.Wants(status) || !messages.Wants(activity) {
		t.Error("another status or activity does not read again")
	}
	if messages.Wants(live("s-1", "1", agent.Gone)) {
		t.Error("a gone agent is read")
	}

	messages.Forget()
	if _, known := messages.Of(a); known || !messages.Wants(a) {
		t.Error("Forget keeps the message")
	}
}

// The failure itself starts no new read: that would loop on a host that keeps
// failing.
func TestAFailedReadRunsAgainAfterRetryOnly(t *testing.T) {
	t.Parallel()

	var messages LastMessages
	a := live("s-1", "1", agent.Idle)
	messages.Begin(a)
	messages.End(a, "", errors.New("timed out"))
	if last, known := messages.Of(a); !known || last.Err == nil || messages.Wants(a) {
		t.Fatalf("after the failure: %+v, known %v, wanted %v", last, known, messages.Wants(a))
	}
	if !messages.Retry() || !messages.Wants(a) {
		t.Error("Retry does not let the read run again")
	}
	if messages.Retry() {
		t.Error("a second Retry reports a change")
	}
	if last, _ := messages.Of(a); last.Err == nil {
		t.Error("Retry hides the error before the read answers")
	}
	messages.Begin(a)
	messages.End(a, "said", nil)
	if messages.Retry() || messages.Wants(a) {
		t.Error("a read that succeeded runs again")
	}
}
