package server

import (
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/updates"
)

// F3.1: an agent working in any project counts, not only in the first; one that waits doesn't.
func TestUpdateStatusSeesAnAgentInAnyProject(t *testing.T) {
	d := newDaemon(t, func(c *Config) {
		c.NoAuth = true
		c.Updates = &updates.Deps{Version: "0.1.0", Arch: "aarch64"}
	})
	var last string
	for _, name := range []string{"First", "Second"} {
		info, err := d.registry.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		last = info.ID
	}
	agent, err := filepath.Abs("../chat/testdata/fake_agent.py")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.chats.Start(last, "chat-1", t.TempDir(), []string{"python3", agent}, nil); err != nil {
		t.Fatal(err)
	}
	running := func() any {
		_, v := changesCall(t, d, "GET", "/api/updates", nil)
		return v["agentRunning"]
	}
	if got := running(); got != nil {
		t.Fatalf("agentRunning = %v with an idle agent, want none", got)
	}
	if err := d.chats.SendMessage(last, "chat-1", "slow please"); err != nil {
		t.Fatal(err)
	}
	changesWaitFor(t, "the turn to start", func() bool { return d.chats.IsRunning(last, "chat-1") })
	if got := running(); got != true {
		t.Fatalf("agentRunning = %v while an agent works in the second project, want true", got)
	}
	if err := d.chats.Cancel(last, "chat-1"); err != nil {
		t.Fatal(err)
	}
	changesWaitFor(t, "the turn to end", func() bool { return running() == nil })
}
