package server

import (
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/updates"
)

// F3.1: an agent working in any project counts; an idle one doesn't.
func TestUpdateStatusSeesAnAgentInAnyProject(t *testing.T) {
	d := newDaemon(t, func(c *Config) {
		c.NoAuth = true
		c.Updates = &updates.Deps{Version: "0.1.0", Arch: "aarch64"}
	})
	agent, err := filepath.Abs("../chat/testdata/fake_agent.py")
	if err != nil {
		t.Fatal(err)
	}
	var projects []string
	for _, name := range []string{"First", "Second", "Third"} {
		info, err := d.registry.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.chats.Start(info.ID, "chat-1", t.TempDir(), []string{"python3", agent}, nil); err != nil {
			t.Fatal(err)
		}
		projects = append(projects, info.ID)
	}
	running := func() any {
		_, v := changesCall(t, d, "GET", "/api/updates", nil)
		return v["agentRunning"]
	}
	if got := running(); got != nil {
		t.Fatalf("agentRunning = %v with idle agents, want none", got)
	}
	for i, id := range projects {
		if err := d.chats.SendMessage(id, "chat-1", "slow please"); err != nil {
			t.Fatal(err)
		}
		changesWaitFor(t, "the turn to start", func() bool { return d.chats.IsRunning(id, "chat-1") })
		if got := running(); got != true {
			t.Errorf("agentRunning = %v while only project %d's agent works, want true", got, i+1)
		}
		if err := d.chats.Cancel(id, "chat-1"); err != nil {
			t.Fatal(err)
		}
		changesWaitFor(t, "the turn to end", func() bool { return running() == nil })
	}
}
