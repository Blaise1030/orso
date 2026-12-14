package chat

// src/chat/http.rs managed-git tests. ORSO_REAL_GIT itself is the daemon's (server realGit).

import (
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// F4.1: while managed git downloads there is no managed git to hand the assistant, so a chat
// doesn't start (rather than starting on the first `git` on PATH).
func TestAChatDoesNotStartWhileManagedGitDownloads(t *testing.T) {
	e := newEnv(t)
	gittest.Use(t, platform.NotReadyGit())
	h := handlers{Deps{Chats: e.chats, Agents: e.agents}}

	err := h.ensureAgent(e.project, "chat-1", e.root, SessionRecord{ID: "chat-1", Provider: "fake"})

	if !platform.IsGitNotReady(err) {
		t.Fatalf("%v", err)
	}
	if e.chats.IsLive(e.project, "chat-1") {
		t.Fatal("the chat started")
	}
}
