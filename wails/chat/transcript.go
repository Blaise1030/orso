package chat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Transcripts (src/chat/transcript.rs): one append-only JSONL file per chat at
// {stateDir}/{project}/chats/{chat}.jsonl, one Chunk per line.

// writeLock serialises appends so two chunks never interleave a line.
var writeLock sync.Mutex

// ValidChatID is ^[A-Za-z0-9_-]{1,64}$: `..`, slashes and over-long ids never name a file.
func ValidChatID(id string) bool { return validToken(id) }

// ValidProjectID uses the same token rule so a crafted id cannot escape the state dir.
func ValidProjectID(id string) bool { return validToken(id) }

func validToken(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

// TranscriptPath is the chat's transcript file; ok=false when either id is not a safe segment.
func TranscriptPath(stateDir, project, chat string) (string, bool) {
	if !ValidProjectID(project) || !ValidChatID(chat) {
		return "", false
	}
	return filepath.Join(stateDir, project, "chats", chat+".jsonl"), true
}

// durableImmediate chunks are boundaries: they hit disk at once. Others may wait in a batch.
func durableImmediate(c Chunk) bool {
	switch c.Type {
	case UserText, Permission, Question, TurnEnd, ErrorChunk, SyncStatus, Checkpoint:
		return true
	}
	return false
}

// AppendChunk appends one chunk as a JSON line, creating the chats dir on first use.
func AppendChunk(stateDir, project, chat string, c Chunk) error {
	return appendBatch(stateDir, project, chat, []Chunk{c})
}

// appendBatch appends many chunks under one lock and one open.
func appendBatch(stateDir, project, chat string, chunks []Chunk) error {
	if len(chunks) == 0 {
		return nil
	}
	path, ok := TranscriptPath(stateDir, project, chat)
	if !ok {
		which, id := "chat", chat
		if !ValidProjectID(project) {
			which, id = "project", project
		}
		return fmt.Errorf("invalid %s id: %s", which, id)
	}
	writeLock.Lock()
	defer writeLock.Unlock()
	return writeLines(path, chunks)
}

func writeLines(path string, chunks []Chunk) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, c := range chunks {
		line, err := marshal(c)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(buf.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// LoadTranscript is every chunk recorded for a chat, oldest first. A missing file or invalid id
// is empty; unreadable lines are skipped. A turn left open (daemon killed mid-prompt) is sealed
// with turn_end/cancelled so the panel does not stay busy.
func LoadTranscript(stateDir, project, chat string) []Chunk {
	path, ok := TranscriptPath(stateDir, project, chat)
	if !ok {
		return []Chunk{}
	}
	// Held across read and seal so two loads cannot both append a turn_end.
	writeLock.Lock()
	defer writeLock.Unlock()
	text, err := os.ReadFile(path)
	if err != nil {
		return []Chunk{}
	}
	chunks := []Chunk{}
	for _, line := range bytes.Split(text, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var c Chunk
		if json.Unmarshal(line, &c) == nil {
			chunks = append(chunks, c)
		}
	}
	if turnOpen(chunks) {
		end := Chunk{Type: TurnEnd, SessionID: lastSessionID(chunks), StopReason: "cancelled"}
		_ = writeLines(path, []Chunk{end})
		chunks = append(chunks, end)
	}
	return chunks
}

// turnOpen: a user_text with no turn_end or error after it.
func turnOpen(chunks []Chunk) bool {
	open := false
	for _, c := range chunks {
		switch c.Type {
		case UserText:
			open = true
		case TurnEnd, ErrorChunk:
			open = false
		}
	}
	return open
}

func lastSessionID(chunks []Chunk) string {
	for i := len(chunks) - 1; i >= 0; i-- {
		switch chunks[i].Type {
		case ErrorChunk, Checkpoint, SyncStatus:
			continue
		}
		if chunks[i].SessionID != "" {
			return chunks[i].SessionID
		}
	}
	return ""
}

// Durable batch (src/chat/durable_batch.rs): hot deltas wait in memory until a boundary chunk,
// 64 KiB, or 50 ms; history and broadcast stay eager in the manager.

const (
	flushBytes = 65_536
	flushAfter = 50 * time.Millisecond
)

type durableBatch struct {
	stateDir, project, chat string
	pending                 []Chunk
	pendingBytes            int
	since                   time.Time
}

// note queues or writes c. Not safe for concurrent use; the caller holds its lock.
func (b *durableBatch) note(c Chunk) {
	if durableImmediate(c) {
		b.pending = append(b.pending, c)
		b.flush()
		return
	}
	if line, err := marshal(c); err == nil {
		b.pendingBytes += len(line) + 1
	}
	if b.since.IsZero() {
		b.since = time.Now()
	}
	b.pending = append(b.pending, c)
	if b.pendingBytes >= flushBytes || time.Since(b.since) >= flushAfter {
		b.flush()
	}
}

func (b *durableBatch) flush() {
	if len(b.pending) == 0 {
		return
	}
	chunks := b.pending
	b.pending, b.pendingBytes, b.since = nil, 0, time.Time{}
	if err := appendBatch(b.stateDir, b.project, b.chat, chunks); err != nil {
		fmt.Fprintf(os.Stderr, "orso: failed to write transcript of %s/%s: %v\n", b.project, b.chat, err)
	}
}
