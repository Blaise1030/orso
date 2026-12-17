// Package chat is the port of src/chat: one long-lived ACP agent per (project, chat), the
// tabsh-shaped chunks it streams, their transcripts and session records, and /api/chat/*.
package chat

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Chunk is one transcript line / SSE data payload (src/chat/chunk.rs UiChunk), discriminated by
// Type. Only the fields of its type are serialised, in the Rust field order.
type Chunk struct {
	Type      string
	SessionID string
	Text      string
	// ToolCall, Entries, Options, Update are raw ACP JSON (nil serialises as null).
	ToolCall   json.RawMessage
	Entries    json.RawMessage
	Options    json.RawMessage
	Update     json.RawMessage
	RequestID  string
	StopReason string
	Message    string
	Phase      string
	// Checkpoint: Sha, Summary and Blocked are omitted when nil; Blocked is why no commit happened.
	Sha     *string
	Summary *string
	Files   []string
	Blocked *string
}

const (
	TextDelta      = "text_delta"
	ThoughtDelta   = "thought_delta"
	UserText       = "user_text"
	ToolCall       = "tool_call"
	ToolCallUpdate = "tool_call_update"
	Plan           = "plan"
	Permission     = "permission"
	Question       = "question"
	TurnEnd        = "turn_end"
	Unknown        = "unknown"
	ErrorChunk     = "error"
	SyncStatus     = "sync_status"
	Checkpoint     = "checkpoint"
)

func raw(v json.RawMessage) json.RawMessage {
	if len(v) == 0 {
		return json.RawMessage("null")
	}
	return v
}

func (c Chunk) MarshalJSON() ([]byte, error) {
	type sid struct {
		Type      string `json:"type"`
		SessionID string `json:"session_id"`
	}
	s := sid{c.Type, c.SessionID}
	switch c.Type {
	case TextDelta, ThoughtDelta, UserText:
		return marshal(struct {
			sid
			Text string `json:"text"`
		}{s, c.Text})
	case ToolCall, ToolCallUpdate:
		return marshal(struct {
			sid
			ToolCall json.RawMessage `json:"tool_call"`
		}{s, raw(c.ToolCall)})
	case Plan:
		return marshal(struct {
			sid
			Entries json.RawMessage `json:"entries"`
		}{s, raw(c.Entries)})
	case Permission:
		return marshal(struct {
			sid
			RequestID string          `json:"request_id"`
			ToolCall  json.RawMessage `json:"tool_call"`
			Options   json.RawMessage `json:"options"`
		}{s, c.RequestID, raw(c.ToolCall), raw(c.Options)})
	case Question:
		return marshal(struct {
			sid
			RequestID string          `json:"request_id"`
			Message   string          `json:"message"`
			Schema    json.RawMessage `json:"requested_schema"`
		}{s, c.RequestID, c.Message, raw(c.Update)})
	case TurnEnd:
		return marshal(struct {
			sid
			StopReason string `json:"stop_reason"`
		}{s, c.StopReason})
	case Unknown:
		return marshal(struct {
			sid
			Update json.RawMessage `json:"update"`
		}{s, raw(c.Update)})
	case ErrorChunk:
		return marshal(struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}{c.Type, c.Message})
	case SyncStatus:
		return marshal(struct {
			Type  string `json:"type"`
			Phase string `json:"phase"`
			Text  string `json:"text"`
		}{c.Type, c.Phase, c.Text})
	case Checkpoint:
		files := c.Files
		if files == nil {
			files = []string{}
		}
		return marshal(struct {
			Type    string   `json:"type"`
			Sha     *string  `json:"sha,omitempty"`
			Summary *string  `json:"summary,omitempty"`
			Files   []string `json:"files"`
			Blocked *string  `json:"blocked,omitempty"`
		}{c.Type, c.Sha, c.Summary, files, c.Blocked})
	}
	return nil, fmt.Errorf("unknown chunk type %q", c.Type)
}

// required lists the fields serde demands for each type (checkpoint's are all defaulted).
var required = map[string][]string{
	TextDelta: {"session_id", "text"}, ThoughtDelta: {"session_id", "text"}, UserText: {"session_id", "text"},
	ToolCall: {"session_id", "tool_call"}, ToolCallUpdate: {"session_id", "tool_call"},
	Plan: {"session_id", "entries"}, Permission: {"session_id", "request_id", "tool_call", "options"},
	Question: {"session_id", "request_id", "message", "requested_schema"},
	TurnEnd:  {"session_id", "stop_reason"}, Unknown: {"session_id", "update"},
	ErrorChunk: {"message"}, SyncStatus: {"phase", "text"}, Checkpoint: {},
}

func (c *Chunk) UnmarshalJSON(data []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	var w struct {
		Type       string          `json:"type"`
		SessionID  *string         `json:"session_id"`
		Text       *string         `json:"text"`
		ToolCall   json.RawMessage `json:"tool_call"`
		Entries    json.RawMessage `json:"entries"`
		Options    json.RawMessage `json:"options"`
		Update     json.RawMessage `json:"update"`
		Schema     json.RawMessage `json:"requested_schema"`
		RequestID  *string         `json:"request_id"`
		StopReason *string         `json:"stop_reason"`
		Message    *string         `json:"message"`
		Phase      *string         `json:"phase"`
		Sha        *string         `json:"sha"`
		Summary    *string         `json:"summary"`
		Files      []string        `json:"files"`
		Blocked    *string         `json:"blocked"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	need, ok := required[w.Type]
	if !ok {
		return fmt.Errorf("unknown chunk type %q", w.Type)
	}
	for _, k := range need {
		if _, ok := keys[k]; !ok {
			return fmt.Errorf("missing field `%s`", k)
		}
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	*c = Chunk{Type: w.Type, SessionID: str(w.SessionID), Text: str(w.Text),
		ToolCall: w.ToolCall, Entries: w.Entries, Options: w.Options, Update: w.Update,
		RequestID: str(w.RequestID), StopReason: str(w.StopReason), Message: str(w.Message),
		Phase: str(w.Phase), Sha: w.Sha, Summary: w.Summary, Files: w.Files, Blocked: w.Blocked}
	if c.Type == Question {
		c.Update = w.Schema
	}
	if c.Type == Checkpoint && c.Files == nil {
		c.Files = []string{}
	}
	return nil
}

// Wired is a live fanout item: the chunk plus its SSE JSON, built once for every subscriber.
type Wired struct {
	Chunk Chunk
	Data  []byte
}

// wireChunk serialises once; every subscriber shares Data.
func wireChunk(c Chunk) Wired {
	data, err := marshal(c)
	if err != nil {
		panic(err) // every Chunk this package builds has a known type
	}
	return Wired{c, data}
}

// sseFrame is `data: {json}\n\n`.
func sseFrame(c Chunk) string { return sseFrameWired(wireChunk(c)) }

func sseFrameWired(w Wired) string { return "data: " + string(w.Data) + "\n\n" }

// marshal is json.Marshal without HTML escaping, like serde_json.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
