package chat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	// The Rust #[cfg(test)] values.
	draftSubjectTimeout = 250e6
	busyRetryBudget = 1500e6
	os.Exit(m.Run())
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func fakeArgv(extra ...string) []string {
	py := must(filepath.Abs("testdata/fake_agent.py"))
	return append([]string{"python3", py}, extra...)
}

func jsonEq(t *testing.T, got any, want string) {
	t.Helper()
	g := must(marshal(got))
	var a, b any
	must(0, json.Unmarshal(g, &a))
	must(0, json.Unmarshal([]byte(want), &b))
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("got %s\nwant %s", g, want)
	}
}

// chunk.rs

func TestCheckpointChunkRoundTrips(t *testing.T) {
	sha, summary, blocked := "abc", "saved", "protected branch"
	c := Chunk{Type: Checkpoint, Sha: &sha, Summary: &summary, Files: []string{"a.md"}, Blocked: &blocked}
	jsonEq(t, c, `{"type":"checkpoint","sha":"abc","summary":"saved","files":["a.md"],"blocked":"protected branch"}`)
	var back Chunk
	must(0, json.Unmarshal(must(marshal(c)), &back))
	if !reflect.DeepEqual(back, c) {
		t.Fatalf("%+v", back)
	}
	empty := Chunk{Type: Checkpoint, Files: []string{}}
	if s := string(must(marshal(empty))); s != `{"type":"checkpoint","files":[]}` {
		t.Fatal(s)
	}
	must(0, json.Unmarshal([]byte(`{"type":"checkpoint","files":[]}`), &back))
	if !reflect.DeepEqual(back, empty) {
		t.Fatalf("%+v", back)
	}
	if json.Unmarshal([]byte(`{"type":"checkpoint","files":[],"blocked":true}`), &back) == nil {
		t.Fatal("blocked must be a reason string")
	}
}

func TestSyncStatusRoundTrips(t *testing.T) {
	c := Chunk{Type: SyncStatus, Phase: "working", Text: "Reading your pages…"}
	jsonEq(t, c, `{"type":"sync_status","phase":"working","text":"Reading your pages…"}`)
	var back Chunk
	must(0, json.Unmarshal(must(marshal(c)), &back))
	if !reflect.DeepEqual(back, c) {
		t.Fatalf("%+v", back)
	}
}

func TestSSEFrameIsADataEvent(t *testing.T) {
	if f := sseFrame(Chunk{Type: ErrorChunk, Message: "nope"}); f != "data: {\"type\":\"error\",\"message\":\"nope\"}\n\n" {
		t.Fatal(f)
	}
}

func TestWireChunkSharesOneBuildAcrossSubscribers(t *testing.T) {
	// Go port: record builds Wired once and every subscriber gets the same Data slice.
	l := &liveChat{subs: map[*subscriber]struct{}{}, durable: durableBatch{stateDir: t.TempDir(), project: "p", chat: "c"}}
	a := &subscriber{ch: make(chan Wired, 1)}
	b := &subscriber{ch: make(chan Wired, 1)}
	l.subs[a], l.subs[b] = struct{}{}, struct{}{}
	l.record(Chunk{Type: ErrorChunk, Message: "nope"})
	x, y := <-a.ch, <-b.ch
	if &x.Data[0] != &y.Data[0] {
		t.Fatal("subscribers must share one SSE allocation")
	}
	if sseFrameWired(x) != sseFrame(Chunk{Type: ErrorChunk, Message: "nope"}) {
		t.Fatal(sseFrameWired(x))
	}
}

// normalize.rs

func TestAgentMessageChunkSerializesWithTypeTag(t *testing.T) {
	c := toChunks(acpEvent{Kind: "agent_message_chunk", SessionID: "s1", Text: "hi"})
	jsonEq(t, c[0], `{"type":"text_delta","session_id":"s1","text":"hi"}`)
}

func TestPromptEndedBecomesTurnEnd(t *testing.T) {
	c := toChunks(acpEvent{Kind: evPromptEnded, SessionID: "s1", StopReason: "cancelled"})
	jsonEq(t, c[0], `{"type":"turn_end","session_id":"s1","stop_reason":"cancelled"}`)
}

func TestToolCallDropsOnlyTheDiscriminator(t *testing.T) { // Go-only
	ev := parseUpdate("s", json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"t","title":"x"}`))
	got := string(must(marshal(toChunks(ev)[0])))
	if got != `{"type":"tool_call","session_id":"s","tool_call":{"toolCallId":"t","title":"x"}}` {
		t.Fatal(got)
	}
}

// transcript.rs

func delta(text string) Chunk { return Chunk{Type: TextDelta, SessionID: "s", Text: text} }

func TestAppendAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	hi := Chunk{Type: TextDelta, SessionID: "s1", Text: "hi"}
	must(0, AppendChunk(dir, "proj", "chat-1", hi))
	file, _ := TranscriptPath(dir, "proj", "chat-1")
	if !strings.HasSuffix(file, "proj/chats/chat-1.jsonl") {
		t.Fatal(file)
	}
	raw := must(os.ReadFile(file))
	must(0, os.WriteFile(file, []byte(string(raw)+"not-json\n"+string(raw)), 0o644))
	if got := LoadTranscript(dir, "proj", "chat-1"); !reflect.DeepEqual(got, []Chunk{hi, hi}) {
		t.Fatalf("%+v", got)
	}
	if len(LoadTranscript(dir, "proj", "missing")) != 0 {
		t.Fatal("missing")
	}
}

func TestRejectTraversalChatID(t *testing.T) {
	dir := t.TempDir()
	hi := delta("hi")
	for _, id := range []string{"../evil", "a/b", "", "..", strings.Repeat("a", 65)} {
		if _, ok := TranscriptPath(dir, "proj", id); ok {
			t.Fatal(id)
		}
		if AppendChunk(dir, "proj", id, hi) == nil || len(LoadTranscript(dir, "proj", id)) != 0 {
			t.Fatal(id)
		}
	}
	for _, p := range []string{filepath.Join(dir, "evil.jsonl"), filepath.Join(dir, "proj", "evil.jsonl")} {
		if _, err := os.Stat(p); err == nil {
			t.Fatal(p)
		}
	}
	if _, ok := TranscriptPath(dir, "../proj", "chat-1"); ok || AppendChunk(dir, "../proj", "chat-1", hi) == nil {
		t.Fatal("../proj")
	}
}

func TestSealOpenTurnOnLoad(t *testing.T) {
	dir := t.TempDir()
	must(0, AppendChunk(dir, "proj", "chat-2", Chunk{Type: UserText, SessionID: "acp-1", Text: "hi"}))
	must(0, AppendChunk(dir, "proj", "chat-2", Chunk{Type: TextDelta, SessionID: "acp-1", Text: "partial"}))
	chunks := LoadTranscript(dir, "proj", "chat-2")
	last := chunks[len(chunks)-1]
	if last.Type != TurnEnd || last.StopReason != "cancelled" || last.SessionID != "acp-1" {
		t.Fatalf("%+v", chunks)
	}
	if n := len(LoadTranscript(dir, "proj", "chat-2")); n != len(chunks) {
		t.Fatalf("second load appended another seal: %d", n)
	}
}

// durable_batch.rs

func TestDeltasStayOffDiskUntilTurnEnd(t *testing.T) {
	dir := t.TempDir()
	b := durableBatch{stateDir: dir, project: "proj", chat: "c1"}
	for _, s := range []string{"a", "b", "c"} {
		b.note(delta(s))
	}
	if n := len(LoadTranscript(dir, "proj", "c1")); n != 0 {
		t.Fatalf("hot deltas hit disk: %d", n)
	}
	b.note(Chunk{Type: TurnEnd, SessionID: "s", StopReason: "end_turn"})
	disk := LoadTranscript(dir, "proj", "c1")
	if len(disk) != 4 || disk[0].Type != TextDelta || disk[3].Type != TurnEnd {
		t.Fatalf("%+v", disk)
	}
}

func TestPermissionFlushesPendingDeltas(t *testing.T) {
	dir := t.TempDir()
	b := durableBatch{stateDir: dir, project: "proj", chat: "c2"}
	b.note(delta("x"))
	if len(LoadTranscript(dir, "proj", "c2")) != 0 {
		t.Fatal("early")
	}
	b.note(Chunk{Type: Permission, SessionID: "s", RequestID: "1", ToolCall: json.RawMessage(`{}`), Options: json.RawMessage(`[]`)})
	disk := LoadTranscript(dir, "proj", "c2")
	if len(disk) != 2 || disk[1].Type != Permission {
		t.Fatalf("%+v", disk)
	}
}

func TestDropFlushesPendingDelta(t *testing.T) {
	// Go has no Drop: liveChat.close flushes; this checks flush itself.
	dir := t.TempDir()
	b := durableBatch{stateDir: dir, project: "proj", chat: "c3"}
	b.note(delta("orphan"))
	if len(LoadTranscript(dir, "proj", "c3")) != 0 {
		t.Fatal("early")
	}
	b.flush()
	disk := LoadTranscript(dir, "proj", "c3")
	if len(disk) != 1 || disk[0].Text != "orphan" {
		t.Fatalf("%+v", disk)
	}
}

func TestAppendBatchWritesManyLinesUnderOneCall(t *testing.T) {
	dir := t.TempDir()
	chunks := []Chunk{delta("1"), delta("2"), {Type: TurnEnd, SessionID: "s", StopReason: "end_turn"}}
	must(0, appendBatch(dir, "proj", "c4", chunks))
	if got := LoadTranscript(dir, "proj", "c4"); !reflect.DeepEqual(got, chunks) {
		t.Fatalf("%+v", got)
	}
}

// history.rs

func rec(id string, at uint64) SessionRecord {
	return SessionRecord{ID: id, Provider: "claude", CreatedAt: at, UpdatedAt: at, Kind: KindChat}
}

func ids(rs []SessionRecord) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestOldRecordsDefaultToChat(t *testing.T) {
	dir := t.TempDir()
	must(0, os.MkdirAll(filepath.Join(dir, "p"), 0o755))
	must(0, os.WriteFile(filepath.Join(dir, "p", historyFile), []byte(`[{"id":"a","provider":"claude","createdAt":1,"updatedAt":2}]`), 0o644))
	r, _ := GetRecord(dir, "p", "a")
	if r.Kind != KindChat || r.Cwd != nil || r.Sync != nil {
		t.Fatalf("%+v", r)
	}
}

func syncState() *SyncState {
	return &SyncState{ConflictSessionID: "c1", Branch: "content/page", Tip: "a", Incoming: "b",
		Files: []string{"page.md"}, Phase: PhaseWorking, StartedAt: 1}
}

func TestSyncFieldsRoundTrip(t *testing.T) {
	title, cwd := "Combining About", "/tmp/wb"
	r := SessionRecord{ID: "s1", Provider: "fake", Title: &title, CreatedAt: 1, UpdatedAt: 2,
		Kind: KindSync, Cwd: &cwd, Sync: syncState()}
	var back SessionRecord
	must(0, json.Unmarshal(must(json.Marshal(r)), &back))
	if !reflect.DeepEqual(back, r) {
		t.Fatalf("%+v", back)
	}
}

func TestSyncStateWireShape(t *testing.T) {
	st := syncState()
	two := uint64(2)
	st.EndedAt, st.RepairAttempted = &two, true
	js := string(must(json.Marshal(st)))
	for _, want := range []string{`"conflictSessionId":"c1"`, `"startedAt":1`, `"endedAt":2`, `"phase":"working"`, `"repairAttempted":true`} {
		if !strings.Contains(js, want) {
			t.Fatal(js)
		}
	}
	js = string(must(json.Marshal(SessionRecord{ID: "s1", Provider: "fake", CreatedAt: 1, UpdatedAt: 2, Kind: KindSync})))
	if !strings.Contains(js, `"kind":"sync"`) || strings.Contains(js, `"cwd":`) || strings.Contains(js, `"sync":`) {
		t.Fatal(js)
	}
	if PhaseTerminal(PhaseWorking) || !PhaseTerminal(PhaseCombined) || !PhaseTerminal(PhaseEnded) ||
		!PhaseTerminal(PhaseExpired) || PhaseTerminal(PhaseChecking) {
		t.Fatal("terminal phases")
	}
}

func TestInsertListUpdateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if len(ListRecords(dir, "p")) != 0 {
		t.Fatal("not empty")
	}
	must(0, InsertRecord(dir, "p", rec("a", 1)))
	must(0, InsertRecord(dir, "p", rec("b", 2)))
	if got := ids(ListRecords(dir, "p")); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Fatal(got)
	}
	updated, ok, err := UpdateRecord(dir, "p", "a", func(r *SessionRecord) {
		title := "t"
		r.Title, r.UpdatedAt = &title, 3
	})
	if err != nil || !ok || *updated.Title != "t" {
		t.Fatalf("%+v %v", updated, err)
	}
	if got := ids(ListRecords(dir, "p")); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Fatal("updating a record keeps its place", got)
	}
	if r, _ := GetRecord(dir, "p", "a"); *r.Title != "t" {
		t.Fatal("title")
	}
	if _, ok, _ := UpdateRecord(dir, "p", "nope", func(*SessionRecord) {}); ok {
		t.Fatal("nope")
	}
	if len(ListRecords(dir, "other")) != 0 {
		t.Fatal("other")
	}
}

func TestRemoveDropsOnlyThatRecord(t *testing.T) {
	dir := t.TempDir()
	must(0, InsertRecord(dir, "p", rec("a", 1)))
	must(0, InsertRecord(dir, "p", rec("b", 2)))
	if !must(RemoveRecord(dir, "p", "a")) {
		t.Fatal("remove a")
	}
	if got := ids(ListRecords(dir, "p")); !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatal(got)
	}
	if must(RemoveRecord(dir, "p", "a")) || must(RemoveRecord(dir, "other", "b")) {
		t.Fatal("removed twice")
	}
}

func TestKeepsOnlyTheNewestRecords(t *testing.T) {
	dir := t.TempDir()
	for i := uint64(0); i < maxRecords+5; i++ {
		must(0, InsertRecord(dir, "p", rec(itoa(i), i)))
	}
	rs := ListRecords(dir, "p")
	if len(rs) != maxRecords || rs[0].CreatedAt != maxRecords+4 {
		t.Fatalf("%d %+v", len(rs), rs[0])
	}
}

func itoa(i uint64) string { return string(must(json.Marshal(i))) }

func TestRecordsRefuseAProjectIDThatLeavesTheStateDir(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state")
	outside := filepath.Join(base, "outside", historyFile)
	if err := writeRecords(outside, []SessionRecord{{ID: "c1"}}); err != nil {
		t.Fatal(err)
	}
	before := must(os.ReadFile(outside))
	const project = "../outside"
	if got := ListRecords(state, project); len(got) != 0 {
		t.Fatalf("listed %v", got)
	}
	if _, ok := GetRecord(state, project, "c1"); ok {
		t.Fatal("read a record outside the state dir")
	}
	if err := InsertRecord(state, project, SessionRecord{ID: "c2"}); err == nil {
		t.Fatal("insert was not refused")
	}
	if _, _, err := UpdateRecord(state, project, "c1", func(r *SessionRecord) { r.Model = nil }); err == nil {
		t.Fatal("update was not refused")
	}
	if _, err := RemoveRecord(state, project, "c1"); err == nil {
		t.Fatal("remove was not refused")
	}
	if after := must(os.ReadFile(outside)); string(after) != string(before) {
		t.Fatalf("the file outside changed: %s", after)
	}
}
