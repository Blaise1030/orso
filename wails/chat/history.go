package chat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// Session records (src/chat/history.rs): {stateDir}/{project}/sessions.json, one per chat.

const (
	historyFile = "sessions.json"
	maxRecords  = 50 // oldest records beyond this are dropped
)

// historyLock serialises read-modify-write of every history file.
var historyLock sync.Mutex

// Record kinds: an ordinary chat, or the chat that resolves a sync conflict.
const (
	KindChat = "chat"
	KindSync = "sync"
)

// Sync phases; Combined, Ended and Expired are terminal.
const (
	PhaseWorking  = "working"
	PhaseChecking = "checking"
	PhaseCombined = "combined"
	PhaseEnded    = "ended"
	PhaseExpired  = "expired"
)

func PhaseTerminal(phase string) bool {
	return phase == PhaseCombined || phase == PhaseEnded || phase == PhaseExpired
}

// SyncState is where a sync chat is: the conflict it fixes, the two sides, and its phase.
type SyncState struct {
	ConflictSessionID string   `json:"conflictSessionId"`
	Branch            string   `json:"branch"`
	Tip               string   `json:"tip"`
	Incoming          string   `json:"incoming"`
	Files             []string `json:"files"`
	Phase             string   `json:"phase"`
	StartedAt         uint64   `json:"startedAt"`
	EndedAt           *uint64  `json:"endedAt,omitempty"`
	RepairAttempted   bool     `json:"repairAttempted"`
}

// SessionRecord is one chat. Times are Unix milliseconds. Kind "" reads as chat.
type SessionRecord struct {
	ID             string     `json:"id"`
	Provider       string     `json:"provider"`
	Model          *string    `json:"model,omitempty"`
	AgentSessionID *string    `json:"agentSessionId,omitempty"`
	Title          *string    `json:"title,omitempty"`
	CreatedAt      uint64     `json:"createdAt"`
	UpdatedAt      uint64     `json:"updatedAt"`
	Kind           string     `json:"kind"`
	Cwd            *string    `json:"cwd,omitempty"`
	Sync           *SyncState `json:"sync,omitempty"`
}

func NowMs() uint64 { return uint64(time.Now().UnixMilli()) }

// historyPath is where a project's chats are recorded. ok=false for an id that could leave
// stateDir.
func historyPath(stateDir, project string) (string, bool) {
	if !ValidProjectID(project) {
		return "", false
	}
	return filepath.Join(stateDir, project, historyFile), true
}

func badProjectID(project string) error { return platform.BadReq("invalid project id: " + project) }

// projectRecords is a project's records as stored; none for an invalid id.
func projectRecords(stateDir, project string) []SessionRecord {
	file, ok := historyPath(stateDir, project)
	if !ok {
		return []SessionRecord{}
	}
	return readRecords(file)
}

// shortcut: a record missing a required field is read leniently (serde drops the whole file);
// tighten if a corrupt sessions.json must read as empty.
func readRecords(file string) []SessionRecord {
	var records []SessionRecord
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &records) != nil {
		return []SessionRecord{}
	}
	for i := range records {
		if records[i].Kind == "" {
			records[i].Kind = KindChat
		}
	}
	return records
}

// newestFirst sorts by start time, so resuming or finishing a turn doesn't reorder the list.
func newestFirst(records []SessionRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		a, b := records[i], records[j]
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt > b.CreatedAt
		}
		return a.ID > b.ID
	})
}

func writeRecords(file string, records []SessionRecord) error {
	newestFirst(records)
	if len(records) > maxRecords {
		records = records[:maxRecords]
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(records); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, bytes.TrimSuffix(buf.Bytes(), []byte("\n")), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// ListRecords is most recently started first. A missing or unreadable file is empty.
func ListRecords(stateDir, project string) []SessionRecord {
	records := projectRecords(stateDir, project)
	newestFirst(records)
	return records
}

func GetRecord(stateDir, project, id string) (SessionRecord, bool) {
	for _, r := range projectRecords(stateDir, project) {
		if r.ID == id {
			return r, true
		}
	}
	return SessionRecord{}, false
}

func InsertRecord(stateDir, project string, record SessionRecord) error {
	historyLock.Lock()
	defer historyLock.Unlock()
	file, ok := historyPath(stateDir, project)
	if !ok {
		return badProjectID(project)
	}
	records := readRecords(file)
	kept := records[:0]
	for _, r := range records {
		if r.ID != record.ID {
			kept = append(kept, r)
		}
	}
	return writeRecords(file, append(kept, record))
}

// UpdateRecord applies change to record id; ok=false when there is no such record.
func UpdateRecord(stateDir, project, id string, change func(*SessionRecord)) (SessionRecord, bool, error) {
	historyLock.Lock()
	defer historyLock.Unlock()
	file, ok := historyPath(stateDir, project)
	if !ok {
		return SessionRecord{}, false, badProjectID(project)
	}
	records := readRecords(file)
	for i := range records {
		if records[i].ID == id {
			change(&records[i])
			updated := records[i]
			return updated, true, writeRecords(file, records)
		}
	}
	return SessionRecord{}, false, nil
}

// RemoveRecord drops record id; false when there was none.
func RemoveRecord(stateDir, project, id string) (bool, error) {
	historyLock.Lock()
	defer historyLock.Unlock()
	file, ok := historyPath(stateDir, project)
	if !ok {
		return false, badProjectID(project)
	}
	records := readRecords(file)
	kept := records[:0]
	for _, r := range records {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	if len(kept) == len(records) {
		return false, nil
	}
	return true, writeRecords(file, kept)
}
