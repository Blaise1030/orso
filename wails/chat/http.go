package chat

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// /api/chat/* (src/chat/http.rs): one ACP agent per chat, tabsh-shaped chunk SSE. The stream
// replays recorded chunks and stays open; it sends no [DONE] trailer.

const titleMax = 72

// Provider is one entry of the provider registry as GET /api/chat/providers shows it.
// shortcut: only id/command/acp/displayName; the registry's licence and source metadata belong
// to the assistant port and are added when Agents.Providers returns them.
type Provider struct {
	ID          string   `json:"id"`
	Command     []string `json:"command"`
	ACP         []string `json:"acp"`
	DisplayName *string  `json:"displayName,omitempty"`
}

// Agents is what chat needs from src/assistant (providers registry, runtimes, agent env).
type Agents interface {
	// ACPArgv is the provider's ACP argv (env override, agents.json, managed runtime); nil when
	// the provider is not chat-ready (http.rs acp_argv_for).
	ACPArgv(provider string) ([]string, error)
	// UnavailableReason is the writer-facing reason ACPArgv is nil (acp_unavailable_reason).
	UnavailableReason(provider string) string
	// Env is the agent-facing environment as "K=V": ORSO_URL, ORSO_PROJECT, ORSO_HOOK_EXE,
	// ORSO_REAL_GIT, PATH, CLAUDE_CODE_EXECUTABLE, CODEX_PATH (agent_env).
	Env(project string) []string
	// Providers is the provider registry (providers::load).
	Providers() ([]Provider, error)
}

// SyncChats is what chat needs from src/changes/sync_chat.
type SyncChats interface {
	// End ends an active sync chat as ended (sync_chat::end(…, Ended, ENDED)).
	End(project, chat string) error
	// WatchTurn arms the sync watchdog for the turn just sent.
	WatchTurn(project, chat string)
}

// syncUnexpected is sync_chat::UNEXPECTED.
// shortcut: copied text; use the sync port's constant once it exists.
const syncUnexpected = "I couldn't finish combining. Nothing changed."

// Deps wires the routes. Sync and AutoApprove may be nil.
type Deps struct {
	Projects    platform.Projects
	StateDir    string // {projects_dir}/.orso
	Chats       *Manager
	Agents      Agents
	Sync        SyncChats
	AutoApprove func(project string) bool
}

// Register adds the /api/chat routes to mux.
func Register(mux *http.ServeMux, d Deps) {
	h := handlers{d}
	mux.HandleFunc("GET /api/chat/providers", h.listProviders)
	mux.HandleFunc("GET /api/chat/providers/{provider}/models", h.listProviderModels)
	mux.HandleFunc("GET /api/chat/{project}", h.list)
	mux.HandleFunc("POST /api/chat/{project}", h.create)
	mux.HandleFunc("POST /api/chat/{project}/attachments", h.attach)
	mux.HandleFunc("GET /api/chat/{project}/{chat}", h.get)
	mux.HandleFunc("DELETE /api/chat/{project}/{chat}", h.delete)
	// One pattern for …/attachments/{name}, …/{chat}/models and …/{chat}/stream: Go's mux
	// rejects them as overlapping. A literal "attachments" wins, as in axum.
	mux.HandleFunc("GET /api/chat/{project}/{chat}/{rest}", h.getSub)
	mux.HandleFunc("POST /api/chat/{project}/{chat}/start", h.start)
	mux.HandleFunc("POST /api/chat/{project}/{chat}/message", h.message)
	mux.HandleFunc("POST /api/chat/{project}/{chat}/stop", h.stop)
	mux.HandleFunc("POST /api/chat/{project}/{chat}/approve", h.approve)
	mux.HandleFunc("POST /api/chat/{project}/{chat}/answer", h.answer)
	mux.HandleFunc("POST /api/chat/{project}/{chat}/model", h.setModel)
}

type handlers struct{ Deps }

func (h handlers) getSub(w http.ResponseWriter, r *http.Request) {
	switch rest := r.PathValue("rest"); {
	case r.PathValue("chat") == "attachments":
		h.attachment(w, r, rest)
	case rest == "models":
		h.listModels(w, r)
	case rest == "stream":
		h.stream(w, r)
	default:
		platform.Reply(w, 0, nil, platform.Enoent("route not found"))
	}
}

func (h handlers) projectDir(id string) (string, error) {
	p, err := h.Projects.Get(id)
	return p.Dir, err
}

// chat resolves the project and checks the chat id, in the order the Rust handlers do.
func (h handlers) chat(r *http.Request) (project, dir, chat string, err error) {
	project, chat = r.PathValue("project"), r.PathValue("chat")
	if dir, err = h.projectDir(project); err != nil {
		return
	}
	if !ValidChatID(chat) {
		err = platform.BadReq("invalid chat id: " + chat)
	}
	return
}

func (h handlers) record(project, chat string) (SessionRecord, error) {
	rec, ok := GetRecord(h.StateDir, project, chat)
	if !ok {
		return rec, platform.Enoent("no such chat: " + chat)
	}
	return rec, nil
}

// requireChange is checkpoints::require_change: a GitHub project must be on a change branch.
func (h handlers) requireChange(project string) error {
	p, err := h.Projects.Get(project)
	if err != nil {
		return err
	}
	if (p.Repo != "" || p.RepoErr != nil) && platform.CurrentBranch(p.Dir) == platform.DefaultBranch(p.Dir) {
		if p.RepoErr != nil {
			return p.RepoErr
		}
		return platform.ChangeRequired("Start a change first — the live site can't be edited directly")
	}
	return nil
}

func (h handlers) summary(project string, r SessionRecord) map[string]any {
	return map[string]any{
		"id": r.ID, "provider": r.Provider, "model": r.Model, "title": r.Title,
		"updatedAt": r.UpdatedAt, "kind": r.Kind, "sync": r.Sync,
		"live": h.Chats.IsLive(project, r.ID), "running": h.Chats.IsRunning(project, r.ID),
	}
}

func truncateTitle(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return truncateRunes(strings.TrimSpace(line), titleMax)
}

// agentCwd: a sync chat lives in its merge worktree; the project checkout is never a fallback.
func agentCwd(projectDir string, r SessionRecord) (string, error) {
	if r.Kind != KindSync {
		return projectDir, nil
	}
	if r.Cwd != nil {
		if st, err := os.Stat(*r.Cwd); err == nil && st.IsDir() {
			return *r.Cwd, nil
		}
	}
	return "", platform.Conflict(syncUnexpected)
}

func (h handlers) known(provider string) (bool, error) {
	argv, err := h.Agents.ACPArgv(provider)
	return argv != nil, err
}

// ensureAgent spawns the chat's ACP process and applies its stored model. While managed git
// downloads there is no git to hand the assistant, so no chat starts (git_not_ready) rather
// than one running the first `git` on PATH.
func (h handlers) ensureAgent(project, chat, cwd string, r SessionRecord) error {
	if err := platform.GitIsReady(); err != nil {
		return err
	}
	argv, err := h.Agents.ACPArgv(r.Provider)
	if err != nil {
		return err
	}
	if argv == nil {
		reason := h.Agents.UnavailableReason(r.Provider)
		if reason == "" {
			reason = fmt.Sprintf("Chat isn't set up for %s yet.", r.Provider)
		}
		return platform.BadReq(reason)
	}
	if err := h.Chats.Start(project, chat, cwd, argv, h.Agents.Env(project)); err != nil {
		return err
	}
	if r.Model != nil {
		return h.Chats.SetModel(project, chat, *r.Model)
	}
	return nil
}

func (h handlers) touch(project, chat, titleFrom string) {
	_, _, _ = UpdateRecord(h.StateDir, project, chat, func(r *SessionRecord) {
		if t := truncateTitle(titleFrom); r.Title == nil && t != "" {
			r.Title = &t
		}
		r.UpdatedAt = NowMs()
	})
}

// GET /api/chat/{project} → {chats: [summary], running: id|null}.
func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	if _, err := h.projectDir(project); err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	records := ListRecords(h.StateDir, project)
	var running *string
	chats := make([]any, 0, len(records))
	for _, rec := range records {
		if running == nil && h.Chats.IsRunning(project, rec.ID) {
			id := rec.ID
			running = &id
		}
		chats = append(chats, h.summary(project, rec))
	}
	platform.Reply(w, http.StatusOK, map[string]any{"chats": chats, "running": running}, nil)
}

// POST /api/chat/{project} {provider, model?} → 201 the new chat's summary.
func (h handlers) create(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	rec, err := func() (SessionRecord, error) {
		if _, err := h.projectDir(project); err != nil {
			return SessionRecord{}, err
		}
		var req struct {
			Provider *string `json:"provider"`
			Model    *string `json:"model"`
		}
		shape := "{provider, model?}"
		if err := platform.DecodeBody(r, &req, shape); err != nil {
			return SessionRecord{}, err
		}
		if req.Provider == nil {
			return SessionRecord{}, platform.BadReq("expected JSON body " + shape + ": missing field `provider`")
		}
		provider := strings.TrimSpace(*req.Provider)
		if !ValidChatID(provider) {
			return SessionRecord{}, platform.BadReq("invalid provider: " + provider)
		}
		if ok, err := h.known(provider); err != nil || !ok {
			if err == nil {
				err = platform.BadReq("unknown provider: " + provider)
			}
			return SessionRecord{}, err
		}
		var model *string
		if req.Model != nil {
			if m := strings.TrimSpace(*req.Model); m != "" {
				model = &m
			}
		}
		now := NowMs()
		rec := SessionRecord{ID: platform.RandomToken()[:16], Provider: provider, Model: model,
			CreatedAt: now, UpdatedAt: now, Kind: KindChat}
		return rec, platform.FromIO(InsertRecord(h.StateDir, project, rec))
	}()
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusCreated, h.summary(project, rec), nil)
}

// GET /api/chat/{project}/{chat} → {chunks, provider, model, running, pendingPermissions}.
func (h handlers) get(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	var rec SessionRecord
	if err == nil {
		rec, err = h.record(project, chat)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusOK, map[string]any{
		"chunks": h.Chats.History(project, chat), "provider": rec.Provider, "model": rec.Model,
		"running":            h.Chats.IsRunning(project, chat),
		"pendingPermissions": h.Chats.PendingPermissions(project, chat),
	}, nil)
}

// DELETE /api/chat/{project}/{chat} drops the record, the transcript and the agent.
func (h handlers) delete(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	if err == nil {
		err = func() error {
			// A running sync must not lose its record while its worktree is on disk: end it
			// first so the normal ending cleans both up.
			if rec, ok := GetRecord(h.StateDir, project, chat); ok && rec.Kind == KindSync &&
				rec.Sync != nil && !PhaseTerminal(rec.Sync.Phase) {
				if h.Sync == nil {
					return platform.AgentErr("sync chats are not available")
				}
				if err := h.Sync.End(project, chat); err != nil {
					return err
				}
			}
			removed, err := RemoveRecord(h.StateDir, project, chat)
			if err != nil {
				return platform.FromIO(err)
			}
			if !removed {
				return platform.Enoent("no such chat: " + chat)
			}
			h.Chats.Forget(project, chat)
			if path, ok := TranscriptPath(h.StateDir, project, chat); ok {
				if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
					fmt.Fprintf(os.Stderr, "orso: cannot remove transcript %s: %v\n", path, err)
				}
			}
			return nil
		}()
	}
	platform.Reply(w, http.StatusOK, map[string]any{"deleted": chat}, err)
}

func noContent(w http.ResponseWriter, status int, err error) {
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.WriteHeader(status)
}

// POST /api/chat/{project}/{chat}/start → 202 after a new handshake, 204 if already live.
func (h handlers) start(w http.ResponseWriter, r *http.Request) {
	status := http.StatusAccepted
	project, dir, chat, err := h.chat(r)
	if err == nil {
		err = func() error {
			rec, err := h.record(project, chat)
			if err != nil {
				return err
			}
			if h.Chats.IsLive(project, chat) {
				status = http.StatusNoContent
				return nil
			}
			if err := h.requireChange(project); err != nil {
				return err
			}
			cwd, err := agentCwd(dir, rec)
			if err != nil {
				return err
			}
			return h.ensureAgent(project, chat, cwd, rec)
		}()
	}
	noContent(w, status, err)
}

// POST /api/chat/{project}/{chat}/message {text} → 202; starts the agent when it is down.
func (h handlers) message(w http.ResponseWriter, r *http.Request) {
	project, dir, chat, err := h.chat(r)
	if err == nil {
		err = func() error {
			var req struct {
				Text *string `json:"text"`
			}
			if err := platform.DecodeBody(r, &req, "{text}"); err != nil {
				return err
			}
			if req.Text == nil {
				return platform.BadReq("expected JSON body {text}: missing field `text`")
			}
			if strings.TrimSpace(*req.Text) == "" {
				return platform.BadReq("text is required")
			}
			rec, err := h.record(project, chat)
			if err != nil {
				return err
			}
			// `checking` covers verification and the build; a message must not race it.
			if rec.Kind == KindSync && rec.Sync != nil && rec.Sync.Phase == PhaseChecking {
				return platform.Conflict("Checking the site still works.")
			}
			if err := h.requireChange(project); err != nil {
				return err
			}
			if h.AutoApprove != nil {
				h.Chats.SetAutoApprove(project, h.AutoApprove(project))
			}
			if !h.Chats.IsLive(project, chat) {
				cwd, err := agentCwd(dir, rec)
				if err != nil {
					return err
				}
				if err := h.ensureAgent(project, chat, cwd, rec); err != nil {
					return err
				}
			}
			if err := h.Chats.SendMessage(project, chat, *req.Text); err != nil {
				return err
			}
			h.touch(project, chat, *req.Text)
			if rec.Kind == KindSync && h.Sync != nil {
				h.Sync.WatchTurn(project, chat)
			}
			return nil
		}()
	}
	noContent(w, http.StatusAccepted, err)
}

// POST /api/chat/{project}/{chat}/stop cancels the current turn.
func (h handlers) stop(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	if err == nil {
		if _, err = h.record(project, chat); err == nil {
			err = h.Chats.Cancel(project, chat)
		}
	}
	noContent(w, http.StatusNoContent, err)
}

// POST /api/chat/{project}/{chat}/approve {requestId, allow}.
func (h handlers) approve(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	if err == nil {
		err = func() error {
			if _, err := h.record(project, chat); err != nil {
				return err
			}
			var req struct {
				RequestID *string `json:"requestId"`
				Allow     *bool   `json:"allow"`
			}
			shape := "{requestId, allow}"
			if err := platform.DecodeBody(r, &req, shape); err != nil {
				return err
			}
			if req.RequestID == nil || req.Allow == nil {
				return platform.BadReq("expected JSON body " + shape + ": missing field")
			}
			return h.Chats.Answer(project, chat, *req.RequestID, *req.Allow)
		}()
	}
	noContent(w, http.StatusNoContent, err)
}

// POST /api/chat/{project}/{chat}/answer {requestId, action, content?}: action is accept,
// decline or cancel; content (accept) maps the question's property names to the answers.
func (h handlers) answer(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	if err == nil {
		err = func() error {
			if _, err := h.record(project, chat); err != nil {
				return err
			}
			var req struct {
				RequestID *string        `json:"requestId"`
				Action    *string        `json:"action"`
				Content   map[string]any `json:"content"`
			}
			shape := "{requestId, action, content?}"
			if err := platform.DecodeBody(r, &req, shape); err != nil {
				return err
			}
			if req.RequestID == nil || req.Action == nil {
				return platform.BadReq("expected JSON body " + shape + ": missing field")
			}
			switch *req.Action {
			case "accept", "decline", "cancel":
			default:
				return platform.BadReq("action must be accept, decline or cancel")
			}
			return h.Chats.AnswerQuestion(project, chat, *req.RequestID, *req.Action, req.Content)
		}()
	}
	noContent(w, http.StatusNoContent, err)
}

// CheckpointChunk is the transcript chunk for a turn-end checkpoint: committed (sha, summary,
// files) or blocked (reason). The daemon's turn-end hook records it.
func CheckpointChunk(sha, summary string, files []string, blocked string) Chunk {
	if blocked != "" {
		return Chunk{Type: Checkpoint, Files: []string{}, Blocked: &blocked}
	}
	return Chunk{Type: Checkpoint, Sha: &sha, Summary: &summary, Files: files}
}

func (h handlers) modelsBody(project, chat string) map[string]any {
	if cfg := h.Chats.Models(project, chat); cfg != nil {
		return map[string]any{"current": cfg.Current, "options": cfg.Options}
	}
	return map[string]any{"current": nil, "options": []any{}}
}

// GET /api/chat/{project}/{chat}/models: empty when the agent is not live.
func (h handlers) listModels(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	if err == nil {
		_, err = h.record(project, chat)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusOK, h.modelsBody(project, chat), nil)
}

// POST /api/chat/{project}/{chat}/model {modelId}.
func (h handlers) setModel(w http.ResponseWriter, r *http.Request) {
	project, _, chat, err := h.chat(r)
	if err == nil {
		err = func() error {
			if _, err := h.record(project, chat); err != nil {
				return err
			}
			var req struct {
				ModelID *string `json:"modelId"`
			}
			if err := platform.DecodeBody(r, &req, "{modelId}"); err != nil {
				return err
			}
			if req.ModelID == nil {
				return platform.BadReq("expected JSON body {modelId}: missing field `modelId`")
			}
			if err := h.Chats.SetModel(project, chat, *req.ModelID); err != nil {
				return err
			}
			_, _, _ = UpdateRecord(h.StateDir, project, chat, func(rec *SessionRecord) {
				rec.Model = req.ModelID
				rec.UpdatedAt = NowMs()
			})
			return nil
		}()
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusOK, h.modelsBody(project, chat), nil)
}

// streamFinal: a chat with no live agent is final when its record is gone or it is a sync in
// a terminal phase. A working/checking sync may still start an agent and keeps waiting.
func (h handlers) streamFinal(project, chat string) bool {
	rec, ok := GetRecord(h.StateDir, project, chat)
	return !ok || rec.Sync != nil && PhaseTerminal(rec.Sync.Phase)
}

const keepAlive = 15 * time.Second

// GET /api/chat/{project}/{chat}/stream?after=n: replay (skipping n), then live chunks, until
// the client leaves.
func (h handlers) stream(w http.ResponseWriter, r *http.Request) {
	after := 0
	if q := r.URL.Query(); q.Has("after") {
		n, err := strconv.ParseUint(q.Get("after"), 10, 64)
		if err != nil {
			platform.Reply(w, 0, nil, platform.BadReq("invalid query: "+err.Error()))
			return
		}
		after = int(min(n, 1<<31))
	}
	project, _, chat, err := h.chat(r)
	if err == nil {
		_, err = h.record(project, chat)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	send := func(data []byte) bool {
		_, err := fmt.Fprintf(w, "data: %s\n\n", data)
		if flusher != nil {
			flusher.Flush()
		}
		return err == nil
	}
	ping := func() bool {
		_, err := io.WriteString(w, ":\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		return err == nil
	}
	if flusher != nil {
		flusher.Flush() // headers out now, with no body frame yet
	}

	var live <-chan Wired
	var replay []Chunk
	subscribe := func() bool {
		sub, ok := h.Chats.Subscribe(project, chat)
		if !ok {
			return false
		}
		live, replay = sub.C, sub.Replay
		cancel := sub.Cancel
		go func() { <-r.Context().Done(); cancel() }()
		return true
	}
	if !subscribe() {
		replay = h.Chats.History(project, chat)
	}
	seen := min(after, len(replay))
	replay = replay[seen:]
	ticker := time.NewTicker(keepAlive)
	defer ticker.Stop()
	for {
		for _, c := range replay {
			data, _ := marshal(c)
			if !send(data) {
				return
			}
			seen++
		}
		replay = nil
		if live != nil {
			select {
			case wired, ok := <-live:
				if !ok {
					return // lagged or the chat went away: the client reconnects and replays
				}
				if !send(wired.Data) {
					return
				}
				seen++
			case <-ticker.C:
				if !ping() {
					return
				}
			case <-r.Context().Done():
				return
			}
			continue
		}
		// Nothing is live: wait for an agent to start, unless this chat is final.
		if h.streamFinal(project, chat) {
			return
		}
		wake := h.Chats.streamWaiter(project, chat)
		if subscribe() {
			replay = replay[min(seen, len(replay)):]
			continue
		}
		if h.streamFinal(project, chat) {
			return
		}
		select {
		case <-wake:
		case <-ticker.C: // a missed wake must not hang the stream forever
			if !ping() {
				return
			}
		case <-r.Context().Done():
			return
		}
		if subscribe() {
			replay = replay[min(seen, len(replay)):]
		}
	}
}

// GET /api/chat/providers → {providers}.
func (h handlers) listProviders(w http.ResponseWriter, r *http.Request) {
	providers, err := h.Agents.Providers()
	platform.Reply(w, http.StatusOK, map[string]any{"providers": providers}, err)
}

// GET /api/chat/providers/{provider}/models → {models: [{id, name}]}; empty when the CLI
// cannot list them.
func (h handlers) listProviderModels(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("provider")
	providers, err := h.Agents.Providers()
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	for _, p := range providers {
		if p.ID == id {
			platform.Reply(w, http.StatusOK, map[string]any{"models": ListModels(p.ID, p.Command)}, nil)
			return
		}
	}
	platform.Reply(w, 0, nil, platform.BadReq("unknown provider: "+id))
}

// MaxAttachmentBytes is the largest file a chat accepts as an attachment.
const MaxAttachmentBytes = 20 * 1024 * 1024

// attachmentTypes is what a chat may attach, with the extension each is saved under.
var attachmentTypes = [][2]string{
	{"image/png", "png"}, {"image/jpeg", "jpg"}, {"image/gif", "gif"}, {"image/webp", "webp"},
	{"application/pdf", "pdf"}, {"text/plain", "txt"}, {"text/markdown", "md"},
	{"text/csv", "csv"}, {"application/json", "json"},
}

// POST /api/chat/{project}/attachments (image or document body) → {path}: an absolute path the
// agent can read, kept in the state dir so checkpoints don't commit it.
func (h handlers) attach(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	path, err := func() (string, error) {
		if _, err := h.projectDir(project); err != nil {
			return "", err
		}
		mime := r.Header.Get("Content-Type")
		ext := ""
		for _, t := range attachmentTypes {
			if t[0] == mime {
				ext = t[1]
			}
		}
		if ext == "" {
			return "", platform.BadReq(fmt.Sprintf("unsupported attachment type: %q", mime))
		}
		// shortcut: an over-limit body is a 400 envelope; axum's DefaultBodyLimit answers 413.
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxAttachmentBytes))
		if err != nil {
			return "", platform.BadReq("attachment too large or unreadable: " + err.Error())
		}
		dir := filepath.Join(h.StateDir, project, "attachments")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", platform.FromIO(err)
		}
		path := filepath.Join(dir, platform.RandomToken()[:16]+"."+ext)
		return path, platform.FromIO(os.WriteFile(path, body, 0o644))
	}()
	platform.Reply(w, http.StatusOK, map[string]any{"path": path}, err)
}

// GET /api/chat/{project}/attachments/{name} → the saved file. Only names attach generates
// resolve, which keeps the lookup inside the attachments dir.
func (h handlers) attachment(w http.ResponseWriter, r *http.Request, name string) {
	project := r.PathValue("project")
	if _, err := h.projectDir(project); err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	mime := ""
	if stem, ext, ok := strings.Cut(name, "."); ok && len(stem) == 16 && isHex(stem) {
		for _, t := range attachmentTypes {
			if t[1] == ext {
				mime = t[0]
			}
		}
	}
	if mime == "" {
		platform.Reply(w, 0, nil, platform.BadReq("invalid attachment name: "+name))
		return
	}
	data, err := os.ReadFile(filepath.Join(h.StateDir, project, "attachments", name))
	if errors.Is(err, fs.ErrNotExist) {
		platform.Reply(w, 0, nil, platform.Enoent("no such attachment: "+name))
		return
	}
	if err != nil {
		platform.Reply(w, 0, nil, platform.FromIO(err))
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = w.Write(data)
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// EnsureAgent starts record's provider for chat in cwd and applies its model, as the routes do
// (http.rs ensure_agent); the changes port's sync chat calls it.
func EnsureAgent(d Deps, project, chat, cwd string, record SessionRecord) error {
	return handlers{d}.ensureAgent(project, chat, cwd, record)
}
