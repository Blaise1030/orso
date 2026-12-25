package chat

import (
	"fmt"
	"os"

	"github.com/Blaise1030/orso/wails/checkpoints"
	"github.com/Blaise1030/orso/wails/platform"
)

// TurnEndDeps is what the turn-end wiring (state.rs wire_chat_turn_end) reaches outside chat.
type TurnEndDeps struct {
	Events   *platform.EventBus
	Projects platform.Projects
	StateDir string
	// SyncTurnEnd is changes::sync_chat::on_turn_end, run for a sync chat's turn (nil: ignored).
	SyncTurnEnd func(TurnEnded)
	// Saved is told that a turn's edits were saved, and what a draft is called after the message it
	// answered (nil: ignored).
	Saved func(projectID, name string)
}

// WireTurnEnd checkpoints the agent's edits after each finished turn and records the result
// as a checkpoint chunk. A sync chat's turn goes to SyncTurnEnd instead.
func WireTurnEnd(m *Manager, d TurnEndDeps) {
	m.SetOnTurnEnd(func(ended TurnEnded) {
		if ended.StopReason != "end_turn" {
			return
		}
		if r, ok := GetRecord(d.StateDir, ended.ProjectID, ended.ChatID); ok && r.Kind == KindSync {
			if d.SyncTurnEnd != nil {
				d.SyncTurnEnd(ended)
			}
			return
		}
		go turnEnd(m, d, ended)
	})
}

func turnEnd(m *Manager, d TurnEndDeps, ended TurnEnded) {
	// No preview.reload: the dev server hot-reloads edits, and a remount would drop the page's state.
	d.Events.Emit("content.refresh", map[string]any{"projectId": ended.ProjectID})
	asked := answered(m.History(ended.ProjectID, ended.ChatID))
	summary := ended.Summary
	if p, err := d.Projects.Get(ended.ProjectID); err == nil {
		if files, err := checkpoints.ChangedPaths(p.Dir); err == nil && len(files) > 0 {
			if s, ok := m.DraftCheckpointSubject(ended.ProjectID, ended.ChatID, files); ok {
				summary = &s
			}
		}
	}
	out, err := checkpoints.FinishTurn(d.Events, d.Projects, ended.ProjectID, summary)
	switch {
	case err != nil:
		// Say why in the chat (e.g. the commit couldn't be signed), or the edits silently stay uncommitted.
		fmt.Fprintf(os.Stderr, "orso: checkpoint after chat turn failed: %v\n", err)
		m.Record(ended.ProjectID, ended.ChatID, CheckpointChunk("", "", nil, err.Error()))
	case out.Committed != nil:
		if name := draftName(asked); d.Saved != nil && name != "" {
			d.Saved(ended.ProjectID, name)
		}
		m.Record(ended.ProjectID, ended.ChatID, CheckpointChunk(out.Committed.Sha, out.Committed.Summary, out.Files, ""))
	case out.Blocked != "":
		m.Record(ended.ProjectID, ended.ChatID, CheckpointChunk("", "", nil, out.Blocked))
	default:
		return
	}
	// The turn-end event raced this checkpoint; reload once more.
	d.Events.Emit("chat.turn", map[string]any{"projectId": ended.ProjectID, "chatId": ended.ChatID})
}
