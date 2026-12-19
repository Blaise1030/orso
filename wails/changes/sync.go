package changes

// Sync chats (src/changes/sync_chat.rs): a durable merge worktree, its record and intro, and
// verification of every finished turn.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// Writer-facing copy. None of it names git (see TestVisibleCopyHasNoGitVocabulary).
const (
	SyncIntro        = "You and a teammate both changed {pages}. I'll keep both changes and check the site still works."
	SyncDone         = "Done. Your changes and the latest site are combined."
	SyncMarkers      = "{n} pages still need a decision."
	SyncMarkersOne   = "{n} page still needs a decision."
	SyncOneFile      = "One file still needs another look."
	SyncBuildRetry   = "The site didn't work after those changes. I'll try once more."
	SyncBuildFailed  = "I couldn't get your site working again. Nothing changed."
	SyncDraftMoved   = "Your draft changed while combining. Get latest again."
	SyncEnded        = "You ended this combine. Nothing changed."
	SyncExpired      = "This combine ran out of time. Nothing changed."
	SyncUnavailable  = "Your assistant isn't available."
	SyncTooLong      = "That took too long. Tell me to continue when you're ready."
	SyncRecoveryFail = "I lost track of this combine. Nothing changed."
	SyncUnexpected   = "I couldn't finish combining. Nothing changed."
	SyncAgentMoved   = "Still working on this one."
)

var (
	buildLimit       = 300 * time.Second // how long a site build may take; a var for tests
	defaultTurnLimit = 600 * time.Second // a sync prompt's watchdog
)

const (
	logTailChars = 1800
	syncTTLMs    = 3_600_000
)

// startLock serialises Start's check-then-insert; advanceLock runs one verification at a time,
// process-wide: two syncs must never race on the checkout they both inspect.
var startLock, advanceLock sync.Mutex

// PagesNeedingDecision is the decision-needed line for n pages.
func PagesNeedingDecision(n int) string {
	t := SyncMarkers
	if n == 1 {
		t = SyncMarkersOne
	}
	return strings.ReplaceAll(t, "{n}", strconv.Itoa(n))
}

// internal keeps err's status but replaces its message with the writer-facing copy; the
// detail goes to the log only.
func internal(what string, err error) error {
	log.Printf("orso: cannot start a sync chat (%s): %v", what, err)
	var e *platform.Error
	if !errors.As(err, &e) {
		e = platform.IOErr(err.Error())
	}
	return platform.Rephrase(e, SyncUnexpected)
}

func validChatID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for _, b := range []byte(id) {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

func nowMs() uint64 { return uint64(time.Now().UnixMilli()) }

func (s *Service) syncDir() string { return filepath.Join(s.StateDir, "sync") }

// StartSync opens a sync chat for conflict session sessionID: a sync record pointing at the
// combine's worktree (at the draft tip, mid-merge with the live site) and the agent's first turn.
func (s *Service) StartSync(project, sessionID, provider string) (string, error) {
	if s.Store == nil || s.Chats == nil {
		return "", internal("chats", platform.IOErr("no chat manager"))
	}
	chat, site, record, st, err := func() (string, string, SyncRecord, SyncState, error) {
		startLock.Lock()
		defer startLock.Unlock()
		if s.activeForProject(project) != nil {
			return "", "", SyncRecord{}, SyncState{}, platform.Conflict("Combining is in progress.")
		}
		_, err := s.Projects.Get(project)
		if err != nil {
			return "", "", SyncRecord{}, SyncState{}, internal("project", err)
		}
		session, err := s.Conflicts.Get(project, sessionID)
		if err != nil {
			return "", "", SyncRecord{}, SyncState{}, internal("session "+sessionID, err)
		}
		if session.ProjectID != project {
			return "", "", SyncRecord{}, SyncState{}, internal("session "+sessionID+" belongs to project "+session.ProjectID+", not "+project,
				platform.Enoent("no such conflict: "+sessionID))
		}
		known, err := s.Chats.KnownProvider(provider)
		if err != nil {
			return "", "", SyncRecord{}, SyncState{}, internal("provider "+provider, err)
		}
		if !known {
			return "", "", SyncRecord{}, SyncState{}, platform.BadReq("unknown provider: " + provider)
		}
		chat := randomHex(8)
		chatDir := filepath.Join(s.syncDir(), chat)
		site := session.Worktree // the chat works in the combine itself
		files := make([]string, len(session.Files))
		for i, f := range session.Files {
			files[i] = f.Path
		}
		now := nowMs()
		st := SyncState{ConflictSessionID: session.ID, Branch: session.Branch, Tip: session.Tip,
			Incoming: session.Incoming, Files: files, Phase: PhaseWorking, StartedAt: now}
		title := Title(st)
		stCopy := st
		record := SyncRecord{ID: chat, Provider: provider, Title: &title, CreatedAt: now, UpdatedAt: now,
			Kind: KindSync, Cwd: &site, Sync: &stCopy}
		if err := s.prepare(project, chatDir, session, record); err != nil {
			_ = os.RemoveAll(chatDir) // only the saved index: the combine is not the chat's
			return "", "", SyncRecord{}, SyncState{}, internal("worktree", err)
		}
		return chat, site, record, st, nil
	}()
	if err != nil {
		return "", err
	}
	started := false
	if err := s.Chats.EnsureAgent(project, chat, site, record); err != nil {
		log.Printf("orso: sync chat %s has no assistant: %v", chat, err)
	} else if s.Chats.SendMessageDisplayed(project, chat, OpeningPrompt(st), Intro(st)) == nil {
		started = true
		s.WatchTurn(project, chat)
	}
	if !started {
		if err := s.EndSync(project, chat, PhaseEnded, SyncUnavailable); err != nil {
			return "", internal("end", err)
		}
		return chat, nil
	}
	s.emitSync(record)
	return chat, nil
}

// prepare keeps a copy of the combine's index (the writer's choices so far, for EndSync to put
// back) and records the chat. The chat works in the combine's worktree. Any error leaves the
// cleanup to StartSync.
func (s *Service) prepare(project, chatDir string, session *ConflictSession, record SyncRecord) error {
	if err := os.MkdirAll(chatDir, 0o755); err != nil {
		return platform.FromIO(err)
	}
	index, err := Text(session.Worktree, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return err
	}
	b, err := os.ReadFile(index)
	if err != nil {
		return platform.FromIO(err)
	}
	if err := os.WriteFile(filepath.Join(chatDir, "index"), b, 0o600); err != nil {
		return platform.FromIO(err)
	}
	return s.Store.Insert(project, record)
}

// updateLive runs change on a sync record only while it is live, inside the history write
// lock. nil means nothing changed: the record is gone, not a sync, or already terminal.
func (s *Service) updateLive(project, chat string, change func(*SyncRecord)) (*SyncRecord, error) {
	skipped := false
	r, found, err := s.Store.Update(project, chat, func(r *SyncRecord) {
		if r.Sync == nil || phaseTerminal(r.Sync.Phase) {
			skipped = true
			return
		}
		change(r)
	})
	if err != nil || !found || skipped {
		return nil, err
	}
	return &r, nil
}

// End is chat's SyncChats.End: the writer ended or deleted the sync.
func (s *Service) End(project, chat string) error {
	return s.EndSync(project, chat, PhaseEnded, SyncEnded)
}

// EndSync ends a sync chat: no running turn, one final status line, and its combine put back as
// the writer left it (the combine itself stays: F2.9). Ending an already-terminal chat is a no-op.
func (s *Service) EndSync(project, chat, phase, copy string) error {
	// The chat id names a directory this call deletes.
	if !validChatID(chat) {
		return platform.BadReq("invalid chat id: " + chat)
	}
	if s.Store == nil {
		return nil
	}
	record, found := s.Store.Get(project, chat)
	if !found || record.Sync == nil {
		return nil
	}
	now := nowMs()
	// The record first, so a turn that ends during cleanup sees a terminal phase.
	updated, err := s.updateLive(project, chat, func(r *SyncRecord) {
		r.Sync.Phase = phase
		r.Sync.EndedAt = &now
		r.UpdatedAt = now
	})
	if err != nil || updated == nil {
		return err
	}
	// The closing line before the event: a UI reloading on sync.changed must find it.
	if s.Chats != nil {
		s.Chats.RecordSyncStatus(project, chat, phase, copy)
	}
	s.emitSync(*updated)
	if s.Chats != nil {
		_ = s.Chats.Cancel(project, chat)
		s.Chats.Forget(project, chat)
	}
	if phase != PhaseCombined { // a landed chat's combine is finished: nothing to put back
		s.restoreCombine(project, *updated)
	}
	// A chat from before #496 has a worktree of its own here.
	s.discardWorktree(project, filepath.Join(s.syncDir(), chat))
	return nil
}

// restoreCombine puts back the combine's index StartSync kept, and its files from that index:
// what the agent edited, staged or added is undone. A combine that finished meanwhile (or a
// chat with no saved index) is left alone. Failures are logged.
func (s *Service) restoreCombine(project string, r SyncRecord) {
	saved, err := os.ReadFile(filepath.Join(s.syncDir(), r.ID, "index"))
	p, perr := s.Projects.Get(project)
	// It cleans the folder: only ever the combine's own worktree.
	if _, ok := branchOf(r.Sync.ConflictSessionID); err != nil || perr != nil || r.Cwd == nil || !ok ||
		*r.Cwd != filepath.Join(s.Conflicts.projectRoot(project), r.Sync.ConflictSessionID) {
		return
	}
	wt := *r.Cwd
	l := platform.Lock(p.Dir)
	l.Lock()
	defer l.Unlock()
	// Only the combine this chat started on: one that finished, or a newer one in its folder, is
	// not its to put back.
	if head, err := Text(wt, "rev-parse", "HEAD"); err != nil || head != r.Sync.Tip || mergeHead(wt) != r.Sync.Incoming {
		return
	}
	if err := func() error {
		// The agent works in this folder: it must still be a worktree of the project, not a
		// symlink or a .git file pointing somewhere else.
		if fi, err := os.Lstat(wt); err != nil || !fi.IsDir() {
			return errors.New("not the combine's folder")
		}
		gitDir, err := Text(wt, "rev-parse", "--absolute-git-dir")
		if err != nil {
			return err
		}
		common, err := Text(p.Dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return err
		}
		if !strings.HasPrefix(gitDir, filepath.Join(common, "worktrees")+string(filepath.Separator)) {
			return errors.New("not a worktree of the project: " + gitDir)
		}
		// Write then rename, so a crash never leaves the combine with half an index.
		tmp := filepath.Join(gitDir, "index.orso-restore")
		if err := os.WriteFile(tmp, saved, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(gitDir, "index")); err != nil {
			return err
		}
		if _, err := checked(wt, nil, nil, "checkout-index", "-f", "-a", "-q"); err != nil {
			return err
		}
		out, err := checked(wt, nil, nil, "ls-files", "-u", "-z")
		if err != nil {
			return err
		}
		stages := map[string]string{}
		for _, entry := range strings.Split(string(out), "\x00") {
			meta, path, found := strings.Cut(entry, "\t")
			if f := strings.Fields(meta); found && len(f) == 3 {
				stages[path] += f[2]
			}
		}
		for path, st := range stages {
			args := []string{"--literal-pathspecs", "checkout", "-m", "--", path}
			// checkout -m needs both sides; a modify/delete gets the side that is left.
			if !strings.Contains(st, "2") || !strings.Contains(st, "3") {
				args = []string{"checkout-index", "-f", "--stage=" + st[len(st)-1:], "--", path}
			}
			if _, err := checked(wt, nil, nil, args...); err != nil {
				return err
			}
		}
		_, err = checked(wt, nil, nil, "clean", "-f", "-d", "-q")
		return err
	}(); err != nil {
		log.Printf("orso: cannot put back combine %s after its chat: %v", wt, err)
	}
}

// Recover reconciles sync chats left by a restart. A working sync whose combine is still at the
// recorded tip mid-merge with the recorded incoming side keeps going; anything else ends.
// Never moves a branch, commits, aborts a merge or checks anything out.
func (s *Service) Recover() {
	if s.Store == nil {
		return
	}
	for _, project := range s.Projects.IDs() {
		for _, record := range s.Store.List(project) {
			if !isActive(record) || !validChatID(record.ID) {
				continue
			}
			// A restart mid-check leaves unknown partial state: only working can resume.
			if record.Sync.Phase == PhaseWorking && s.worktreeMatches(project, record) {
				continue
			}
			if err := s.EndSync(project, record.ID, PhaseEnded, SyncRecoveryFail); err != nil {
				log.Printf("orso: cannot recover sync chat %s: %v", record.ID, err)
			}
		}
	}
}

// worktreeMatches: the chat works in its combine's worktree, still at the recorded tip mid-merge
// with the recorded incoming side. A chat from before combines had worktrees has none (#496).
// Any git failure means no.
func (s *Service) worktreeMatches(project string, r SyncRecord) bool {
	if r.Cwd == nil || r.Sync == nil {
		return false
	}
	combine, err := s.Conflicts.Get(project, r.Sync.ConflictSessionID)
	return err == nil && combine.Worktree == *r.Cwd && combine.Tip == r.Sync.Tip && combine.Incoming == r.Sync.Incoming
}

// Sweep expires syncs older than an hour and removes worktrees left behind by terminal ones.
func (s *Service) Sweep() {
	if s.Store == nil {
		return
	}
	now := nowMs()
	for _, project := range s.Projects.IDs() {
		for _, record := range s.Store.List(project) {
			if record.Sync == nil || record.Kind != KindSync || !validChatID(record.ID) {
				continue
			}
			if !phaseTerminal(record.Sync.Phase) {
				if record.Sync.StartedAt+syncTTLMs < now {
					if err := s.EndSync(project, record.ID, PhaseExpired, SyncExpired); err != nil {
						log.Printf("orso: cannot expire sync chat %s: %v", record.ID, err)
					}
				}
				continue
			}
			chatDir := filepath.Join(s.syncDir(), record.ID)
			if st, err := os.Stat(chatDir); err == nil && st.IsDir() {
				s.discardWorktree(project, chatDir)
			}
		}
	}
}

// OnTurnEnd is the chat manager's turn-end hook for sync chats: a finished end_turn is
// verified off the event pump. checking is taken synchronously, before waiting for the
// process-wide check lock, so the composer is locked for the whole wait. The returned channel
// closes when the check is done (tests wait on it).
func (s *Service) OnTurnEnd(project, chat, stopReason string) <-chan struct{} {
	done := make(chan struct{})
	if stopReason != "end_turn" || s.Store == nil || s.beginCheck(project, chat) == nil {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		advanceLock.Lock()
		defer advanceLock.Unlock()
		s.advance(project, chat)
	}()
	return done
}

// beginCheck moves a working sync to checking at the turn end; nil when it is gone, ended or
// not working, and must not be advanced.
func (s *Service) beginCheck(project, chat string) *SyncRecord {
	now := nowMs()
	refused := false
	r, err := s.updateLive(project, chat, func(r *SyncRecord) {
		if r.Sync.Phase != PhaseWorking {
			refused = true
			return
		}
		r.Sync.Phase = PhaseChecking
		r.UpdatedAt = now
	})
	if err != nil {
		log.Printf("orso: cannot check sync chat %s: %v", chat, err)
	}
	if r == nil || refused {
		return nil
	}
	s.emitSync(*r)
	return r
}

// advance verifies the agent's work after a turn. A failed check posts one plain line and
// returns to working; a moved draft ends the sync; a pass builds and lands.
func (s *Service) advance(project, chat string) {
	record, found := s.Store.Get(project, chat)
	if !found || !isActive(record) || record.Sync.Phase != PhaseChecking {
		return
	}
	if record.Cwd == nil {
		s.fail(project, chat, SyncUnexpected)
		return
	}
	site, st := *record.Cwd, *record.Sync
	p, err := s.Projects.Get(project)
	if err != nil {
		log.Printf("orso: cannot verify sync chat %s: %v", chat, err)
		s.fail(project, chat, SyncUnexpected)
		return
	}
	verdict, n, err := Verify(st, p.Dir, site)
	switch {
	case err != nil:
		log.Printf("orso: cannot verify sync chat %s: %v", chat, err)
		s.fail(project, chat, SyncUnexpected)
	case verdict == VerdictDraftMoved:
		s.endLogged(project, chat, SyncDraftMoved)
	case verdict == VerdictAgentMovedGit:
		s.fail(project, chat, SyncAgentMoved)
	case verdict == VerdictMarkers:
		s.fail(project, chat, PagesNeedingDecision(n))
	case verdict == VerdictSymlink:
		s.fail(project, chat, SyncOneFile)
	default:
		if err := s.build(project, record); err != nil {
			log.Printf("orso: sync chat %s did not build: %v", chat, err)
			s.afterBuildFailure(project, chat)
			return
		}
		// A build can take minutes; an End, delete or expiry meanwhile must never land.
		fresh, found := s.Store.Get(project, chat)
		if !found || !isActive(fresh) {
			return
		}
		switch err := s.commitAndLand(p.Dir, site, fresh); {
		case err == nil:
			s.combined(fresh)
		case errors.Is(err, errLandStale):
		case errors.As(err, new(*landMoved)):
			s.endLogged(project, chat, SyncDraftMoved)
		default:
			log.Printf("orso: cannot land sync chat %s: %v", chat, err)
			s.fail(project, chat, SyncUnexpected)
		}
	}
}

func (s *Service) endLogged(project, chat, copy string) {
	if err := s.EndSync(project, chat, PhaseEnded, copy); err != nil {
		log.Printf("orso: cannot end sync chat %s: %v", chat, err)
	}
}

// fail reopens the chat and posts one plain line.
func (s *Service) fail(project, chat, text string) {
	r, err := s.setPhase(project, chat, PhaseWorking)
	if err != nil {
		log.Printf("orso: cannot reopen sync chat %s: %v", chat, err)
	}
	if r != nil {
		s.note(*r, text)
	}
}

// afterBuildFailure: one repair turn, then the sync ends with the draft untouched.
func (s *Service) afterBuildFailure(project, chat string) {
	record, found := s.Store.Get(project, chat)
	if !found || !isActive(record) {
		return
	}
	if record.Sync.RepairAttempted {
		s.endLogged(project, chat, SyncBuildFailed)
		return
	}
	now := nowMs()
	marked, err := s.updateLive(project, chat, func(r *SyncRecord) {
		r.Sync.RepairAttempted = true
		r.Sync.Phase = PhaseWorking
		r.UpdatedAt = now
	})
	if err != nil {
		log.Printf("orso: cannot mark sync chat %s for a repair: %v", chat, err)
	}
	if marked == nil {
		return
	}
	s.note(*marked, SyncBuildRetry)
	s.repair(project, chat)
}

// repair asks the agent once to fix the site with the tail of the build output, hidden: the
// build log is an instruction, never the writer's message. Never on top of a running turn.
func (s *Service) repair(project, chat string) {
	record, found := s.Store.Get(project, chat)
	if !found || record.Sync == nil || record.Sync.Phase != PhaseWorking {
		return
	}
	if s.Chats.IsRunning(project, chat) {
		log.Printf("orso: sync chat %s is mid-turn; leaving the repair prompt unsent", chat)
		return
	}
	if err := s.Chats.SendMessageHidden(project, chat, repairPrompt(s.buildLogTail(chat))); err != nil {
		log.Printf("orso: cannot ask sync chat %s to repair the site: %v", chat, err)
		return
	}
	s.WatchTurn(project, chat)
}

func repairPrompt(tail string) string {
	return "The site didn't work after those changes. The end of the build output was:\n\n" + tail + "\n\n" +
		"Find what broke it and fix it, then reply when the site works again. " +
		"Leave every page you didn't need to change alone, and don't save, undo, or switch drafts yourself."
}

// errBuildTimedOut: the site build did not finish inside buildLimit.
var errBuildTimedOut = errors.New("the site build timed out")

// build builds the sync's worktree as the writer's site: dependencies linked in, `npm run
// build` in the site folder (settings from the writer's own checkout, so a combine can't point
// the build elsewhere), capped at buildLimit, output appended to the chat's log.
func (s *Service) build(project string, record SyncRecord) error {
	if record.Cwd == nil {
		return errors.New("the sync record has no worktree")
	}
	worktree := *record.Cwd
	p, err := s.Projects.Get(project)
	if err != nil {
		return err
	}
	root, installDir := ".", "."
	if s.Settings != nil {
		root, installDir = s.Settings.Folders(p.Dir)
	}
	// A repair build finds the link already there.
	if err := LinkNodeModules(filepath.Join(p.Dir, installDir), filepath.Join(worktree, installDir)); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	logPath := s.buildLog(record.ID)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()

	ctx, cancel := context.WithTimeout(context.Background(), buildLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "npm", "run", "build")
	cmd.Dir = filepath.Join(worktree, root)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// The whole group goes, npm and everything it started, including after a timeout.
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	runErr := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if ctx.Err() == context.DeadlineExceeded {
		runErr = errBuildTimedOut
		out.Reset()
		fmt.Fprintf(&out, "The build did not finish within %d seconds.\n", int(buildLimit/time.Second))
	}
	fmt.Fprintf(logFile, "\n--- build %d ---\n", nowMs())
	_, _ = logFile.Write(out.Bytes())
	return runErr
}

// errLandStale: the sync ended, vanished or its tip moved while the commit was built; the
// draft did not move and the record keeps its terminal copy.
var errLandStale = errors.New("the sync is no longer live")

// landMoved: the draft is no longer where the sync started; it ends with SyncDraftMoved.
type landMoved struct{ err error }

func (e *landMoved) Error() string { return e.err.Error() }

// commitAndLand commits the worktree's staged tree with both sides and lands it on the draft.
func (s *Service) commitAndLand(projectDir, site string, record SyncRecord) error {
	if record.Sync == nil {
		return platform.GitErr("the sync record has no state")
	}
	tree, err := Text(site, "write-tree")
	if err != nil {
		return err
	}
	commit, err := MergeCommit(projectDir, tree, record.Sync.Tip, record.Sync.Incoming, s.GitHub.Identity(), "Sync with live site")
	if err != nil {
		return err
	}
	return s.Land(record, commit)
}

// Land moves the draft to commit, only while its tip is still the sync's: the one place a sync
// moves the draft, under the project's git lock. The record is read again inside the lock, so
// an End, delete or expiry while git built the commit refuses the land (errLandStale).
func (s *Service) Land(record SyncRecord, commit string) error {
	if record.Sync == nil {
		return platform.GitErr("the sync record has no state")
	}
	project, found := s.projectOf(record.ID)
	if !found {
		return platform.Enoent("no such chat: " + record.ID)
	}
	p, err := s.Projects.Get(project)
	if err != nil {
		return err
	}
	l := platform.Lock(p.Dir)
	l.Lock()
	defer l.Unlock()
	live, found := s.Store.Get(project, record.ID)
	if !found || live.Sync == nil || !isActive(live) || live.Sync.Tip != record.Sync.Tip {
		return errLandStale
	}
	err = AdvanceBranch(p.Dir, live.Sync.Branch, live.Sync.Tip, commit)
	var e *platform.Error
	if errors.As(err, &e) && e.Code == "CONFLICT" {
		return &landMoved{err}
	}
	if _, ok := branchOf(live.Sync.ConflictSessionID); err == nil && ok {
		// The combine is finished, under the same lock as the move, as Finish does.
		removeCombine(p.Dir, filepath.Join(s.Conflicts.projectRoot(project), live.Sync.ConflictSessionID))
	}
	return err
}

// combined finishes a landed sync (Land already finished its combine): its previews are done,
// then the chat ends combined. Best effort.
func (s *Service) combined(record SyncRecord) {
	project, found := s.projectOf(record.ID)
	if !found {
		return
	}
	s.Previews.RemoveSession(previewID(project, record.Sync.ConflictSessionID))
	// Before the chat ends, so the writer's refresh on "combined" sees the change shared (F3.1).
	s.pushIfShared(project, record.Sync.Branch)
	if err := s.EndSync(project, record.ID, PhaseCombined, SyncDone); err != nil {
		log.Printf("orso: cannot finish sync chat %s: %v", record.ID, err)
	}
}

// endStaleChat is ConflictSessions.Stale: combine id was removed as stale, so its previews go
// and its open chat ends, as combined when the branch holds the incoming commit (#495).
func (s *Service) endStaleChat(project, id string, combined bool) {
	s.Previews.RemoveSession(previewID(project, id))
	if s.Store == nil {
		return
	}
	phase, copy := PhaseEnded, SyncEnded
	if combined {
		phase, copy = PhaseCombined, SyncDone
	}
	for _, r := range s.Store.List(project) {
		if isActive(r) && r.Sync.ConflictSessionID == id {
			if err := s.EndSync(project, r.ID, phase, copy); err != nil {
				log.Printf("orso: cannot end sync chat %s: %v", r.ID, err)
			}
		}
	}
}

// turnLimit: how long a sync prompt may run. ORSO_SYNC_TURN_LIMIT_SECS is a test seam.
func turnLimit() time.Duration {
	if secs, err := strconv.ParseUint(strings.TrimSpace(os.Getenv("ORSO_SYNC_TURN_LIMIT_SECS")), 10, 64); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return defaultTurnLimit
}

// WatchTurn arms the watchdog every sync prompt gets: past the limit, a turn still running on
// a working sync is cancelled and the writer is told how to continue. A timer belongs to the
// turn it was armed for; a newer prompt is never stopped by it.
func (s *Service) WatchTurn(project, chat string) {
	if s.Chats == nil {
		return
	}
	turn, ok := s.Chats.Generation(project, chat)
	if !ok {
		return
	}
	time.AfterFunc(turnLimit(), func() {
		if g, ok := s.Chats.Generation(project, chat); !ok || g != turn {
			return
		}
		record, found := s.Store.Get(project, chat)
		if !found || !s.Chats.IsRunning(project, chat) || record.Sync == nil || record.Sync.Phase != PhaseWorking {
			return
		}
		if err := s.Chats.Cancel(project, chat); err != nil {
			log.Printf("orso: cannot stop an overlong sync turn: %v", err)
		}
		s.note(record, SyncTooLong)
	})
}

func (s *Service) buildLog(chat string) string {
	return filepath.Join(s.StateDir, "sync-logs", chat+".log")
}

// buildLogTail is the last logTailChars characters of a chat's build log.
func (s *Service) buildLogTail(chat string) string {
	b, _ := os.ReadFile(s.buildLog(chat))
	r := []rune(strings.TrimRightFunc(string(b), unicode.IsSpace))
	if len(r) > logTailChars {
		r = r[len(r)-logTailChars:]
	}
	return string(r)
}

// note is one plain line from the assistant: records the status chunk, keeps the chat working
// and tells the UI. A terminal or checking sync is left alone (decided under the history lock).
func (s *Service) note(record SyncRecord, text string) {
	project, found := s.projectOf(record.ID)
	if !found {
		return
	}
	now := nowMs()
	refused := false
	updated, _ := s.updateLive(project, record.ID, func(r *SyncRecord) {
		if r.Sync.Phase != PhaseWorking {
			refused = true
			return
		}
		r.UpdatedAt = now
	})
	if updated == nil || refused {
		return
	}
	if s.Chats != nil {
		s.Chats.RecordSyncStatus(project, record.ID, PhaseWorking, text)
	}
	s.emitSync(*updated)
}

// setPhase moves a live sync to phase and tells the UI; nil when it is gone or terminal.
func (s *Service) setPhase(project, chat, phase string) (*SyncRecord, error) {
	now := nowMs()
	r, err := s.updateLive(project, chat, func(r *SyncRecord) {
		r.Sync.Phase = phase
		r.UpdatedAt = now
	})
	if r != nil {
		s.emitSync(*r)
	}
	return r, err
}

// RemoveWorktree removes a sync chat's worktree (pruning a stale entry when the site is
// already gone) and its directory. Failures are logged: a leftover is recoverable.
func RemoveWorktree(projectDir, chatDir string) {
	site := filepath.Join(chatDir, "site")
	args := []string{"worktree", "prune"}
	if _, err := os.Stat(site); err == nil {
		args = []string{"worktree", "remove", "--force", site}
	}
	if _, stderr, err := runPlain(projectDir, args...); err != nil {
		log.Printf("orso: cannot %s sync worktree %s: %v %s", args[1], site, err, stderr)
	}
	if err := os.RemoveAll(chatDir); err != nil {
		log.Printf("orso: cannot remove %s: %v", chatDir, err)
	}
}

func runPlain(dir string, args ...string) (string, string, error) {
	cmd, err := platform.GitCommand(append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	if err != nil {
		return "", "", err
	}
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	return stdout.String(), strings.TrimSpace(stderr.String()), err
}

// discardWorktree is RemoveWorktree for a chat, through the project's checkout.
func (s *Service) discardWorktree(project, chatDir string) {
	if p, err := s.Projects.Get(project); err == nil {
		RemoveWorktree(p.Dir, chatDir)
		return
	}
	_ = os.RemoveAll(chatDir)
}

func isActive(r SyncRecord) bool {
	return r.Kind == KindSync && r.Sync != nil && !phaseTerminal(r.Sync.Phase)
}

// activeForProject is the sync chat still running for project, if any.
func (s *Service) activeForProject(project string) *SyncRecord {
	if s.Store == nil {
		return nil
	}
	for _, r := range s.Store.List(project) {
		if isActive(r) {
			return &r
		}
	}
	return nil
}

// activeForSession is the sync chat still running for conflict session id, if any.
func (s *Service) activeForSession(id string) *SyncRecord {
	if s.Store == nil {
		return nil
	}
	for _, project := range s.Store.Projects() {
		for _, r := range s.Store.List(project) {
			if isActive(r) && r.Sync.ConflictSessionID == id {
				return &r
			}
		}
	}
	return nil
}

// projectOf is the project holding record id (records carry no project id).
func (s *Service) projectOf(id string) (string, bool) {
	for _, project := range s.Store.Projects() {
		if _, found := s.Store.Get(project, id); found {
			return project, true
		}
	}
	return "", false
}

// emitSync is sync.changed for the UI: creation, every phase change, and ending.
func (s *Service) emitSync(r SyncRecord) {
	if r.Sync == nil {
		return
	}
	project, found := s.projectOf(r.ID)
	if !found {
		return
	}
	s.emit("sync.changed", map[string]any{"projectId": project, "conflictSessionId": r.Sync.ConflictSessionID,
		"chatId": r.ID, "phase": r.Sync.Phase})
}

// Intro is the writer-facing opening message: the pages, and what happens next.
func Intro(st SyncState) string { return strings.ReplaceAll(SyncIntro, "{pages}", pages(st.Files)) }

// OpeningPrompt is the hidden prompt: one paragraph of instructions, then the intro shown.
func OpeningPrompt(st SyncState) string {
	return "You're combining two versions of a website. The pages to combine are " + pages(st.Files) + ". " +
		"Work only on those pages and leave every other page exactly as it is. " +
		"For each page, read both versions and keep what each side meant. " +
		"Talk about pages and paragraphs, and quote both versions word for word when you ask the writer a question. " +
		"Offer choices the way a person would, and if the writer says they don't understand, explain it another way. " +
		"Never save a version, undo the combine, or switch drafts yourself. " +
		"Before you finish the last page, ask any last question you have, not after.\n\n" + Intro(st)
}

// pages: "About", "About and Pricing", "About, Pricing and Home".
func pages(files []string) string {
	labels := make([]string, len(files))
	for i, f := range files {
		labels[i] = Label(f)
	}
	switch len(labels) {
	case 0:
		return "some pages"
	case 1:
		return labels[0]
	}
	return strings.Join(labels[:len(labels)-1], ", ") + " and " + labels[len(labels)-1]
}

// Verdicts of Verify.
const (
	VerdictPass          = iota // staged, marker-free, no new symlinks
	VerdictMarkers              // conflict markers remain in n of the collided files
	VerdictSymlink              // the agent added a symlink the live site didn't have
	VerdictAgentMovedGit        // the agent committed or replaced the merge
	VerdictDraftMoved           // the draft branch moved or vanished while combining
)

// Verify checks the agent's work in worktree against st; n is the marker file count.
func Verify(st SyncState, projectDir, worktree string) (verdict, n int, err error) {
	status, out, _, err := gitRaw(projectDir, nil, nil, "rev-parse", "refs/heads/"+st.Branch)
	if err != nil {
		return 0, 0, err
	}
	if status != 0 || strings.TrimSpace(string(out)) != st.Tip {
		return VerdictDraftMoved, 0, nil
	}
	head, err := Text(worktree, "rev-parse", "HEAD")
	if err != nil {
		return 0, 0, err
	}
	if head != st.Tip {
		return VerdictAgentMovedGit, 0, nil
	}
	status, out, _, err = gitRaw(worktree, nil, nil, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	if err != nil {
		return 0, 0, err
	}
	if status != 0 || strings.TrimSpace(string(out)) != st.Incoming {
		return VerdictAgentMovedGit, 0, nil
	}
	if _, err := checked(worktree, nil, nil, "add", "-A", "--", ".", ":(exclude,glob)**/node_modules"); err != nil {
		return 0, 0, err
	}
	if err := unstageDependencyLinks(worktree); err != nil {
		return 0, 0, err
	}
	if n, err := markerFiles(worktree, st.Files); err != nil || n > 0 {
		return VerdictMarkers, n, err
	}
	if added, err := newSymlink(worktree, st.Tip, st.Incoming); err != nil || added {
		return VerdictSymlink, 0, err
	}
	return VerdictPass, 0, nil
}

// markerFiles counts the files still holding conflict markers.
func markerFiles(worktree string, files []string) (int, error) {
	if len(files) == 0 {
		return 0, nil
	}
	args := append([]string{"--literal-pathspecs", "grep", "--cached", "-l", "-E", "^(<<<<<<< |=======$|>>>>>>> )", "--"}, files...)
	status, out, stderr, err := gitRaw(worktree, nil, nil, args...)
	switch {
	case err != nil:
		return 0, err
	case status == 1:
		return 0, nil
	case status != 0:
		return 0, platform.GitErr("git grep failed: " + strings.TrimSpace(string(stderr)))
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n, nil
}

// unstageDependencyLinks unstages node_modules symlinks the build adds: never the writer's
// content, but an agent's `git add -A` can stage one. Only symlinks named node_modules.
func unstageDependencyLinks(worktree string) error {
	staged, err := checked(worktree, nil, nil, "ls-files", "-s", "-z")
	if err != nil {
		return err
	}
	var links []string
	for _, entry := range strings.Split(string(staged), "\x00") {
		meta, path, found := strings.Cut(entry, "\t")
		if found && strings.HasPrefix(meta, "120000 ") && (path == "node_modules" || strings.HasSuffix(path, "/node_modules")) {
			links = append(links, path)
		}
	}
	if len(links) == 0 {
		return nil
	}
	_, err = checked(worktree, nil, nil, append([]string{"--literal-pathspecs", "rm", "-q", "--cached", "--"}, links...)...)
	return err
}

// newSymlink: the agent added a symlink the incoming side did not already have.
func newSymlink(worktree, tip, incoming string) (bool, error) {
	raw, err := checked(worktree, nil, nil, "diff", "--cached", "--raw", "-z", "--no-renames", tip)
	if err != nil {
		return false, err
	}
	fields := strings.Split(string(raw), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		header, path := fields[i], fields[i+1]
		if f := strings.Fields(header); len(f) < 2 || f[1] != "120000" {
			continue
		}
		entry, err := Text(worktree, "--literal-pathspecs", "ls-tree", incoming, "--", path)
		if err != nil {
			return false, err
		}
		if !strings.HasPrefix(entry, "120000 ") {
			return true, nil
		}
	}
	return false, nil
}

// Label: "src/content/pricing-plans.md" → "Pricing plans".
func Label(path string) string {
	base := filepath.Base(path)
	if i := strings.LastIndex(base, "."); i > 0 {
		base = base[:i]
	}
	stem := strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(base))
	if stem == "" {
		return path
	}
	r := []rune(stem)
	return string(unicode.ToUpper(r[0])) + string(r[1:])
}

// Title is the chat title: the collided pages, at most three, within 72 characters.
func Title(st SyncState) string {
	var labels []string
	for i, f := range st.Files {
		if i == 3 {
			break
		}
		labels = append(labels, Label(f))
	}
	r := []rune("Combining " + strings.Join(labels, ", "))
	if len(r) > 72 {
		r = r[:72]
	}
	return string(r)
}

// POST /api/changes/conflicts/{id}/sync {project, provider} → {chatId}.
func (s *Service) startSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project  *string `json:"project"`
		Provider *string `json:"provider"`
	}
	shape := `{"project": string, "provider": string}`
	err := platform.DecodeBody(r, &req, shape)
	if err == nil && (req.Project == nil || req.Provider == nil) {
		err = platform.BadReq("expected JSON body " + shape)
	}
	var chat string
	if err == nil {
		chat, err = s.StartSync(*req.Project, r.PathValue("id"), *req.Provider)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"chatId": chat}, err)
}

// POST /api/changes/conflicts/{id}/sync/{chat}/end {project} → 204. Only the project owning
// the chat may end it, and only for the session it records.
func (s *Service) endSync(w http.ResponseWriter, r *http.Request) {
	id, chat := r.PathValue("id"), r.PathValue("chat")
	project, _, _, err := s.bodyProject(r, `{"project": string}`)
	if err == nil {
		owned := false
		if s.Store != nil {
			rec, found := s.Store.Get(project, chat)
			owned = found && rec.Sync != nil && rec.Sync.ConflictSessionID == id
		}
		if !owned {
			err = platform.Enoent("no sync in progress")
		}
	}
	if err == nil {
		err = s.EndSync(project, chat, PhaseEnded, SyncEnded)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/changes/conflicts/{id}/sync?project= → {chatId, phase} for this session's live
// sync; 404 when this project has none (another project's is never disclosed).
func (s *Service) syncStatus(w http.ResponseWriter, r *http.Request) {
	project, _, err := s.queryProject(r)
	var body any
	if err == nil {
		rec := s.activeForSession(r.PathValue("id"))
		if rec != nil {
			if _, found := s.Store.Get(project, rec.ID); !found {
				rec = nil
			}
		}
		if rec == nil {
			err = platform.Enoent("no sync in progress")
		} else {
			body = map[string]any{"chatId": rec.ID, "phase": rec.Sync.Phase}
		}
	}
	platform.Reply(w, http.StatusOK, body, err)
}
