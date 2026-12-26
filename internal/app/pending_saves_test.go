package app

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
)

// The end of the program waits for a save that runs, not for one that hangs, and
// not at all when none is left.
func TestTheEndWaitsForTheSavesInFlightOnly(t *testing.T) {
	t.Parallel()
	var saves pendingSaves
	begun, goOn, runs := make(chan struct{}), make(chan struct{}), 0
	save := saves.add(func() {
		runs++
		close(begun)
		<-goOn
	})
	go save()
	<-begun

	if saves.finish(10 * time.Millisecond) {
		t.Error("finish = true while a save hangs")
	}
	time.AfterFunc(10*time.Millisecond, func() { close(goOn) })
	if !saves.finish(time.Minute) || runs != 1 {
		t.Errorf("finish did not wait for the save in flight, or it ran %d times", runs)
	}
	if !saves.finish(0) {
		t.Error("finish waits with no save left")
	}
}

// A quit can end the program before the command of a save began. The file then
// still gets the prompt, and the answer.
func TestAQuitKeepsThePromptAndTheAnswerBeforeIt(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, withKept(t, m), "alt+i")
	m = typeInto(t, m, "hello")
	conv := m.agentWin.Chat().Conv
	m, _ = submitPrompt(t, m)

	m.FinishSaves()
	if kept := keptConversation(t, m); len(kept.Turns) != 1 || kept.Turns[0].Text != "hello" {
		t.Fatalf("after a quit right after the prompt the file keeps %+v", kept)
	}

	next, _ := m.Update(m.scoped(func() tea.Msg {
		return conversationAnsweredMsg(core.Answer{Conv: conv, Agent: startedOnTab9(), StoppedOn: agent.Idle, Reply: "All done."})
	})())
	next.(Model).FinishSaves()
	if kept := keptConversation(t, m); len(kept.Turns) != 2 || kept.Turns[1].Text != "All done." {
		t.Errorf("after a quit right after the answer the file keeps %+v", kept)
	}
}
