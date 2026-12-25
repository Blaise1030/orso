package changes

import (
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

// prStateTimeout bounds each GitHub lookup a route waits on (src/changes/http.rs
// PR_STATE_TIMEOUT), so a slow GitHub can't hold up the changes menu. A var for tests.
var prStateTimeout = 4 * time.Second

var (
	// listTimeout is how long the tasks list waits for GitHub: past it, the list goes out with
	// prsPending and the app asks again, finding the answers that came in meanwhile cached.
	listTimeout = time.Second
	// pickUpTimeout: someone picked a remote task and waits for it, so a slow GitHub gets longer.
	pickUpTimeout = 30 * time.Second
)

// ProtectionDocsPath is where the daemon serves the branch protection guide.
const ProtectionDocsPath = "/api/docs/branch-protection"

// branchProtectionDoc is docs/branch-protection.md; go:embed can't reach outside wails/, so
// this package keeps a copy. shortcut: a copy, keep it in sync with docs/; embed from the
// caller's fs.FS once the daemon serves docs.
//
//go:embed branch-protection.md
var branchProtectionDoc string

func githubErr(msg string) *platform.Error {
	return platform.GithubErr(msg)
}

func notSignedIn() error {
	e := githubErr("sign in with GitHub first")
	e.Status = 400
	return e.WithReason("github_sign_in")
}

// New builds the module with its seams. Missing seams act as "nobody signed in", "no agent".
func New(d Deps) *Service {
	if d.GitHub == nil {
		d.GitHub = signedOut{}
	}
	if d.Previews == nil {
		d.Previews = &ConflictPreviews{Base: filepath.Join(os.TempDir(), "orso-conflict-previews-"+randomHex(8))}
	}
	if d.Events == nil {
		d.Events = &platform.EventBus{}
	}
	if d.StateDir == "" {
		d.StateDir = filepath.Join(os.TempDir(), "orso-state-"+randomHex(8))
	}
	s := &Service{Deps: d, Conflicts: &ConflictSessions{StateDir: d.StateDir, Projects: d.Projects}}
	s.Conflicts.Stale = s.endStaleChat
	return s
}

// Register adds the /api/changes routes for projects, with no GitHub, chats or previews wired.
func Register(mux *http.ServeMux, projects platform.Projects) {
	New(Deps{Projects: projects}).Register(mux)
}

// Register adds every route of src/changes/http.rs to mux.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/changes", s.create)
	mux.HandleFunc("GET /api/changes", s.list)
	mux.HandleFunc("GET /api/changes/active", s.active)
	mux.HandleFunc("POST /api/changes/leave", s.leave)
	mux.HandleFunc("POST /api/changes/update", s.update)
	mux.HandleFunc("POST /api/changes/pull-main", s.pullMain)
	mux.HandleFunc("POST /api/changes/undo-update", s.undoUpdate)
	mux.HandleFunc("GET /api/changes/sync", s.syncNeeded)
	mux.HandleFunc("GET /api/changes/live", s.live)
	mux.HandleFunc("GET /api/changes/conflicts", s.listConflicts)
	mux.HandleFunc("GET /api/changes/conflicts/{id}", s.getConflict)
	mux.HandleFunc("GET /api/changes/conflicts/{id}/previews", s.conflictPreviews)
	mux.HandleFunc("GET /api/changes/conflicts/{id}/previews/page", s.conflictPreviewPage)
	mux.HandleFunc("POST /api/changes/conflicts/{id}/choice", s.chooseConflict)
	mux.HandleFunc("POST /api/changes/conflicts/{id}/finish", s.finishConflict)
	mux.HandleFunc("POST /api/changes/conflicts/{id}/abandon", s.abandonConflict)
	mux.HandleFunc("GET /api/changes/conflicts/{id}/sync", s.syncStatus)
	mux.HandleFunc("POST /api/changes/conflicts/{id}/sync", s.startSync)
	mux.HandleFunc("POST /api/changes/conflicts/{id}/sync/{chat}/end", s.endSync)
	mux.HandleFunc("DELETE /api/changes/{branch}", s.discard)
	mux.HandleFunc("PATCH /api/changes/{branch}", s.rename)
	mux.HandleFunc("POST /api/changes/{branch}/switch", s.switchTo)
	mux.HandleFunc("POST /api/changes/{branch}/share", s.share)
	mux.HandleFunc("POST /api/changes/{branch}/cleanup", s.cleanup)
	mux.HandleFunc("POST /api/changes/{branch}/ready", s.ready)
	mux.HandleFunc("POST /api/changes/{branch}/draft", s.draft)
	mux.HandleFunc("POST /api/changes/{branch}/publish", s.publish)
	// Go's mux calls {branch}/status and conflicts/{id} overlapping (conflicts/status), so one
	// pattern dispatches the branch GETs; the literal conflicts/{id} wins, as in axum.
	mux.HandleFunc("GET /api/changes/{branch}/{action}", s.branchGet)
	mux.HandleFunc("GET /api/branch-diff", s.branchDiff)
	mux.HandleFunc("GET "+ProtectionDocsPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(branchProtectionDoc))
	})
	mux.HandleFunc("GET /api/projects/{id}/deploy", s.deploy)
	mux.HandleFunc("GET /api/projects/{id}/deploy-url", s.deployURL)
}

func (s *Service) branchGet(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "status":
		s.status(w, r)
	case "edits":
		s.edits(w, r)
	default:
		platform.Reply(w, 0, nil, platform.Enoent("no such route"))
	}
}

func (s *Service) emit(kind string, fields map[string]any) { s.Events.Emit(kind, fields) }

func (s *Service) restartPreview(project string) {
	if s.DevServers != nil {
		_ = s.DevServers.Start(project) // the git move succeeded; a preview failure isn't its failure
	}
}

func (s *Service) anyRunning(project string) bool {
	return s.Chats != nil && s.Chats.AnyRunning(project)
}

func (s *Service) prLabels(dir string) []string {
	if s.Settings == nil {
		return []string{"orso"}
	}
	return s.Settings.PRLabels(dir)
}

func (s *Service) mergeMethod(dir string) string {
	if s.Settings == nil {
		return "squash"
	}
	return s.Settings.MergeMethod(dir)
}

// queryProject resolves the ?project= query parameter.
func (s *Service) queryProject(r *http.Request) (string, platform.Project, error) {
	id, err := platform.Query(r, "project")
	if err != nil {
		return "", platform.Project{}, err
	}
	p, err := s.Projects.Get(id)
	return id, p, err
}

// bodyProject decodes {project, remote?} and resolves the project.
func (s *Service) bodyProject(r *http.Request, shape string) (string, platform.Project, bool, error) {
	id, p, req, err := s.readBody(r, shape)
	return id, p, req.Remote, err
}

type projectBody struct {
	Project *string `json:"project"`
	Remote  bool    `json:"remote"`
	// Title names the pull request share or publish opens (F6.1); "" names it after the draft.
	Title string `json:"title"`
	// AllowWorkflows: the writer confirmed that this draft's workflow changes may reach GitHub.
	AllowWorkflows bool `json:"allowWorkflows"`
}

func (s *Service) readBody(r *http.Request, shape string) (string, platform.Project, projectBody, error) {
	var req projectBody
	if err := platform.DecodeBody(r, &req, shape); err != nil {
		return "", platform.Project{}, req, err
	}
	if req.Project == nil {
		return "", platform.Project{}, req, platform.BadReq("expected JSON body " + shape + ": missing field `project`")
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Title)) > maxTitle {
		return "", platform.Project{}, req, platform.BadReq("The title is too long: keep it under 256 characters.")
	}
	p, err := s.Projects.Get(*req.Project)
	return *req.Project, p, req, err
}

// titled names change's pull request title when the writer confirmed one.
func titled(change *Change, title string) {
	if t := strings.TrimSpace(title); t != "" {
		change.Title = t
	}
}

// within runs f, giving up after d (the goroutine finishes on its own).
func within[T any](d time.Duration, f func() (T, error)) (T, error, bool) {
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	go func() { v, err := f(); done <- result{v, err} }()
	select {
	case r := <-done:
		return r.v, r.err, true
	case <-time.After(d):
		var zero T
		return zero, nil, false
	}
}

// githubAvatar is src/git.rs github_avatar: the account avatar of a noreply address.
func githubAvatar(email string) *string {
	local, found := strings.CutSuffix(strings.TrimSpace(email), "@users.noreply.github.com")
	id, login, plus := strings.Cut(local, "+")
	if !found || !plus || id == "" || login == "" || strings.Trim(id, "0123456789") != "" {
		return nil
	}
	url := "https://avatars.githubusercontent.com/u/" + id + "?v=4"
	return &url
}

// saveEdits checkpoints leftover edits onto the change they were made on, so moving to another
// change doesn't stop on them. Edits on main are left alone when carryMain (a new change takes
// them) and on GitHub projects (never committed to main). Not while an agent is live.
func (s *Service) saveEdits(project string, p platform.Project, carryMain bool) error {
	if s.anyRunning(project) {
		return nil
	}
	dirty, err := IsDirty(p.Dir)
	if err != nil || !dirty {
		return err
	}
	active, err := Active(p.Dir)
	if err != nil {
		return err
	}
	if active == nil && (carryMain || p.Repo != "" || p.RepoErr != nil) {
		return nil
	}
	made, err := platform.Checkpoint(p.Dir, "Saved edits")
	if err != nil || !made {
		return err
	}
	meta, _ := git(p.Dir, "show", "-s", "--format=%H%x1f%ct%x1f%an%x1f%ae%x1f%s", "HEAD")
	f := strings.SplitN(strings.TrimSpace(meta), "\x1f", 5)
	if len(f) == 5 {
		ts, _ := json.Number(f[1]).Int64()
		s.emit("checkpoint.created", map[string]any{"projectId": project, "sha": f[0],
			"summary": strings.TrimPrefix(f[4], "checkpoint: "), "author": f[2], "ts": ts, "avatarUrl": githubAvatar(f[3])})
	}
	return nil
}

// newDraftTitle names a draft started without a name, until its first save (Rename's ifNew).
const newDraftTitle = "New draft"

// POST /api/changes {project, title?, description?} → 201 {branch, title}. No title, or a blank
// one, starts a "New draft".
func (s *Service) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project     *string `json:"project"`
		Title       *string `json:"title"`
		Description *string `json:"description"`
	}
	shape := `{"project": string, "title"?: string}`
	err := platform.DecodeBody(r, &req, shape)
	if err == nil && req.Project == nil {
		err = platform.BadReq("expected JSON body " + shape)
	}
	title := newDraftTitle
	if req.Title != nil && strings.TrimSpace(*req.Title) != "" {
		title = *req.Title
	}
	var change *Change
	if err == nil {
		change, err = func() (*Change, error) {
			p, err := s.Projects.Get(*req.Project)
			if err != nil {
				return nil, err
			}
			if err := s.saveEdits(*req.Project, p, true); err != nil {
				return nil, err
			}
			// Not signed in: nil env, so git uses the user's own credentials (or a local project).
			env, _ := s.GitHub.GitEnv()
			change, err := CreateEnv(p.Dir, title, env)
			if err == nil && req.Description != nil {
				err = SetDescription(p.Dir, change.Branch, *req.Description)
			}
			if err == nil {
				s.restartPreview(*req.Project)
			}
			return change, err
		}()
	}
	platform.Reply(w, http.StatusCreated, change, err)
}

// PATCH /api/changes/{branch} {project, title, ifNew?} → {branch, title}: names a draft; its branch
// and pull request stay as they are. With ifNew only a draft still called "New draft" is renamed,
// so naming it after its first save never undoes the writer's own rename.
func (s *Service) rename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project *string `json:"project"`
		Title   *string `json:"title"`
		IfNew   bool    `json:"ifNew"`
	}
	shape := `{"project": string, "title": string, "ifNew"?: bool}`
	err := platform.DecodeBody(r, &req, shape)
	if err == nil && (req.Project == nil || req.Title == nil) {
		err = platform.BadReq("expected JSON body " + shape)
	}
	var change *Change
	if err == nil {
		change, err = func() (*Change, error) {
			p, err := s.Projects.Get(*req.Project)
			if err != nil {
				return nil, err
			}
			change, err := Rename(p.Dir, r.PathValue("branch"), *req.Title, req.IfNew)
			if err == nil {
				s.titleByPR(p, change)
			}
			return change, err
		}()
	}
	platform.Reply(w, http.StatusOK, change, err)
}

// NameNewDraft names the open draft after a chat turn that saved edits on it, if it's still called
// "New draft". Best effort: a later save names it otherwise.
func (s *Service) NameNewDraft(project, name string) {
	p, err := s.Projects.Get(project)
	if err != nil {
		return
	}
	if active, err := Active(p.Dir); err == nil && active != nil {
		_, _ = Rename(p.Dir, active.Branch, name, true)
	}
}

// pickable: the task PRs the Tasks list offers as remote rows: any head but the project's
// default branch live, once each.
func pickable(pulls []TaskPull, live string) []TaskPull {
	seen := map[string]bool{}
	out := []TaskPull{}
	for _, p := range pulls {
		if !IsDefaultBranch(p.Branch, live) && !seen[p.Branch] {
			seen[p.Branch] = true
			out = append(out, p)
		}
	}
	return out
}

// taskPulls: open task PRs of a GitHub project, within timeout.
func (s *Service) taskPulls(p platform.Project, timeout time.Duration) ([]TaskPull, error) {
	if p.Repo == "" {
		return nil, platform.BadReq("this project is not on GitHub")
	}
	if !s.GitHub.SignedIn() {
		if s.GitHub.SignInUnclear() {
			return nil, githubErr("GitHub didn't answer in time")
		}
		return nil, platform.BadReq("sign in to GitHub to pick up a task")
	}
	labels := s.prLabels(p.Dir)
	live := DefaultBranch(p.Dir)
	pulls, err, ok := within(timeout, func() ([]TaskPull, error) { return s.GitHub.OpenTaskPulls(p.Repo, labels, live) })
	if !ok {
		return nil, githubErr("GitHub didn't answer in time")
	}
	if err != nil {
		return nil, err
	}
	return pickable(pulls, live), nil
}

func changeJSON(c Change) map[string]any {
	v := map[string]any{"branch": c.Branch, "title": c.Title}
	if c.LastEdited != nil {
		v["lastEdited"] = *c.LastEdited
	}
	return v
}

// GET /api/changes?project= → {changes: [{branch, title, lastEdited, prState?, remote?}],
// defaultBranch, mainProtected, prsPending?}. defaultBranch is the project's live branch (DefaultBranch: what the clone's
// origin/HEAD names, else main).
// prState is best effort (a GitHub project while signed in). After the local tasks, a remote
// row for each open task PR whose head isn't a local task. When GitHub answers, a picked-up
// non-content/* branch with no open task PR is unmarked and left out. prsPending: GitHub was too
// slow or failed, so prState, remote rows or mainProtected may be missing.
func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	_, p, err := s.queryProject(r)
	var changes []Change
	if err == nil {
		changes, err = List(p.Dir)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	items := make([]map[string]any, len(changes))
	for i, c := range changes {
		items[i] = changeJSON(c)
	}
	// Publish waits for an approval only when main is known to be protected (F6.2, F6.3).
	mainProtected, prsPending := false, false
	signedIn := false
	if p.Repo != "" {
		// The GitHub CLI's sign-in is checked with GitHub, so this can be slow too.
		in, err, answered := within(listTimeout, func() (bool, error) {
			in := s.GitHub.SignedIn()
			if !in && s.GitHub.SignInUnclear() {
				return false, errors.New("unclear")
			}
			return in, nil
		})
		signedIn, prsPending = in, !answered || err != nil
	}
	if signedIn {
		branches := make([]string, len(changes))
		for i, c := range changes {
			branches[i] = c.Branch
		}
		type pullsResult struct {
			pulls []TaskPull
			err   error
		}
		pullsCh := make(chan pullsResult, 1)
		go func() { pulls, err := s.taskPulls(p, listTimeout); pullsCh <- pullsResult{pulls, err} }()
		type protResult struct{ protected, answered bool }
		protCh := make(chan protResult, 1)
		go func() {
			v, _, ok := within(listTimeout, func() (BranchProtection, error) { return s.protection(p.Repo, DefaultBranch(p.Dir)), nil })
			protCh <- protResult{ok && v == Protected, ok}
		}()
		states, answered := s.GitHub.PRStates(p.Repo, branches, listTimeout)
		if len(states) != len(changes) {
			states = make([]*PRRef, len(changes))
		}
		pr := <-pullsCh
		prot := <-protCh
		mainProtected = prot.protected
		prsPending = !answered || pr.err != nil || !prot.answered
		if pr.err == nil {
			// GitHub answered: a picked-up branch with no open task PR is no longer a task.
			var keptC []Change
			var keptI []map[string]any
			var keptS []*PRRef
			for i, c := range changes {
				gone := !strings.HasPrefix(c.Branch, "content/")
				for _, pull := range pr.pulls {
					gone = gone && pull.Branch != c.Branch
				}
				if gone {
					_ = unmarkTask(p.Dir, c.Branch) // best effort: the next list tries again
					continue
				}
				keptC, keptI, keptS = append(keptC, c), append(keptI, items[i]), append(keptS, states[i])
			}
			changes, items, states = keptC, keptI, keptS
		}
		names := storedTitles(p.Dir)
		for i, c := range changes {
			// A PR for other commits belongs to an earlier change that had this name.
			st := states[i]
			matches := st != nil && PRMatches(p.Dir, c.Branch, st.HeadSHA)
			if matches {
				items[i]["prState"] = st.State
			}
			// A stored name wins; the PR's title names a task from before names were stored.
			if t := prTitle(st, matches); t != "" && names[c.Branch] == "" {
				items[i]["title"] = t
			}
		}
		for _, pull := range pr.pulls {
			local := false
			for _, c := range changes {
				local = local || c.Branch == pull.Branch
			}
			if local {
				continue
			}
			state := PROpen
			if pull.Draft {
				state = PRDraft
			}
			items = append(items, map[string]any{"branch": pull.Branch, "title": pull.Title, "remote": true, "prState": state})
		}
	}
	if items == nil {
		items = []map[string]any{}
	}
	body := map[string]any{"changes": items, "defaultBranch": DefaultBranch(p.Dir), "mainProtected": mainProtected}
	if prsPending {
		body["prsPending"] = true
	}
	platform.Reply(w, http.StatusOK, body, nil)
}

// GET /api/changes/active?project= → {branch, title}, or 404 on main.
func (s *Service) active(w http.ResponseWriter, r *http.Request) {
	_, p, err := s.queryProject(r)
	var change *Change
	if err == nil {
		change, err = Active(p.Dir)
	}
	if err == nil && change == nil {
		err = platform.Enoent("no active change")
	}
	if err == nil {
		s.titleByPR(p, change)
	}
	platform.Reply(w, http.StatusOK, change, err)
}

// prTitle is st's title when st is the branch's PR: open (even with commits not fetched yet, so
// no prState), or holding the branch's work (matches). A merged or closed PR for other commits
// belonged to an earlier change of that name. "" otherwise.
func prTitle(st *PRRef, matches bool) string {
	if st == nil || (st.State == PRMerged || st.State == PRClosed) && !matches {
		return ""
	}
	return strings.TrimSpace(st.Title)
}

// titleByPR retitles c after its PR when it has no stored name, as GET /api/changes does; GitHub
// failing keeps c's title.
func (s *Service) titleByPR(p platform.Project, c *Change) {
	if p.Repo == "" || !s.GitHub.SignedIn() || storedTitle(p.Dir, c.Branch) != "" {
		return
	}
	if st, _ := s.GitHub.PRStates(p.Repo, []string{c.Branch}, prStateTimeout); len(st) == 1 {
		if t := prTitle(st[0], st[0] != nil && PRMatches(p.Dir, c.Branch, st[0].HeadSHA)); t != "" {
			c.Title = t
		}
	}
}

// POST /api/changes/{branch}/switch {project, remote?} → {branch, title}. With remote it picks
// up an open task PR's branch from GitHub.
func (s *Service) switchTo(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	id, p, remote, err := s.bodyProject(r, `{"project": string, "remote"?: bool}`)
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	if remote {
		change, err := s.pickUp(id, p, branch)
		platform.Reply(w, http.StatusOK, change, err)
		return
	}
	var change *Change
	if err = s.saveEdits(id, p, false); err == nil {
		change, err = Switch(p.Dir, branch)
	}
	if err == nil {
		s.restartPreview(id)
		s.titleByPR(p, change)
	}
	platform.Reply(w, http.StatusOK, change, err)
}

// pickUp is the remote half of switch: branch must be a valid name and the head of an open
// task PR. Anything else, GitHub failing or nobody signed in included, is 400 before any save
// or git call. Then fetch it, check it out (clean tree) and title it after its PR.
func (s *Service) pickUp(id string, p platform.Project, branch string) (*Change, error) {
	if !validBranchName(branch) || IsDefaultBranch(branch, DefaultBranch(p.Dir)) {
		return nil, platform.BadReq("not a task branch: " + branch)
	}
	pulls, err := s.taskPulls(p, pickUpTimeout)
	if err != nil {
		msg := err.Error()
		var e *platform.Error
		if errors.As(err, &e) {
			msg = e.Message
		}
		return nil, platform.BadReq("Couldn't check that " + branch + " is an open task: " + msg)
	}
	var pull *TaskPull
	for i := range pulls {
		if pulls[i].Branch == branch {
			pull = &pulls[i]
			break
		}
	}
	if pull == nil {
		return nil, platform.BadReq(branch + " is not the branch of an open task pull request")
	}
	if err := s.saveEdits(id, p, false); err != nil {
		return nil, err
	}
	env, err := s.GitHub.GitEnv()
	if err != nil {
		return nil, err
	}
	change, err := PickUp(p.Dir, branch, env)
	if err != nil {
		return nil, err
	}
	if t := strings.TrimSpace(pull.Title); t != "" && storedTitle(p.Dir, branch) == "" {
		change.Title = t
	}
	s.restartPreview(id)
	return change, nil
}

// POST /api/changes/leave {project} → {branch}: the default branch (main unless the clone's
// origin/HEAD names another), checked out, keeping every change branch.
func (s *Service) leave(w http.ResponseWriter, r *http.Request) {
	id, p, _, err := s.bodyProject(r, `{"project": string}`)
	if err == nil {
		err = s.saveEdits(id, p, false)
	}
	if err == nil {
		err = LeaveToMain(p.Dir)
	}
	if err == nil {
		s.restartPreview(id)
	}
	var body map[string]any
	if err == nil {
		body = map[string]any{"branch": DefaultBranch(p.Dir)}
	}
	platform.Reply(w, http.StatusOK, body, err)
}

// protectionHint: {settingsUrl, docsUrl} only when live (the default branch) is known to be
// unprotected and the hint is not dismissed (read now; once dismissed, GitHub is not asked at
// all), else nil.
func (s *Service) protectionHint(project, repo, live string) any {
	if s.HintDismissed != nil && s.HintDismissed(project) {
		return nil
	}
	if s.protection(repo, live) != Unprotected {
		return nil
	}
	return map[string]any{"settingsUrl": s.GitHub.BranchSettingsURL(repo), "docsUrl": ProtectionDocsPath}
}

const noRemote = "this project has no GitHub remote — open a repository first"

// needsUpload refuses to share or publish on a linked site whose live branch never reached
// GitHub (Connect linked it, but its upload failed): the app opens Connect to GitHub at Retry.
// Connect pushes with -u, so after a Connect the ref exists only when GitHub has the branch. (An
// origin added by hand and never fetched lacks it too; Retry then fetches and links it.)
func needsUpload(dir string) error {
	if ok(dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+DefaultBranch(dir)) {
		return nil
	}
	return platform.Conflict("Your site isn't on GitHub yet. Upload it with Connect to GitHub first.").WithReason("needs_upload")
}

// findOrOpenPR reuses branch's PR or opens a draft titled after the change.
func (s *Service) findOrOpenPR(p platform.Project, change *Change) (*PullRequest, error) {
	pr, err := s.GitHub.FindPR(p.Repo, change.Branch)
	if err != nil || pr != nil {
		return pr, err
	}
	body := strings.TrimSpace(Description(p.Dir, change.Branch))
	if body == "" {
		body = "Preview of change: " + strings.TrimSpace(change.Title)
	}
	return s.GitHub.CreateDraftPR(p.Repo, change.Branch, DefaultBranch(p.Dir), strings.TrimSpace(change.Title), body, s.prLabels(p.Dir))
}

// POST /api/changes/{branch}/share {project} → {branch, title, prUrl, protectionHint}: pushes
// the branch (combining its remote copy first) and opens or reuses a draft PR. A collision
// answers {branch, title, prUrl: null, conflict: {branch, sessionId}} instead.
func (s *Service) share(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	id, p, req, err := s.readBody(r, `{"project": string, "title"?: string, "allowWorkflows"?: bool}`)
	body, err := func() (any, error) {
		if err != nil {
			return nil, err
		}
		if p.Repo == "" {
			return nil, platform.BadReq(noRemote)
		}
		if err := needsUpload(p.Dir); err != nil {
			return nil, err
		}
		change, err := Get(p.Dir, branch)
		if err != nil {
			return nil, err
		}
		titled(change, req.Title)
		conflict, err := s.pushAfterCombining(id, p, branch, req.AllowWorkflows)
		if err != nil {
			return nil, err
		}
		if conflict != nil {
			return map[string]any{"branch": change.Branch, "title": change.Title, "prUrl": nil,
				"conflict": map[string]any{"branch": branch, "sessionId": conflict.ID}}, nil
		}
		pr, err := s.findOrOpenPR(p, change)
		if err != nil {
			return nil, err
		}
		if t := strings.TrimSpace(pr.Title); t != "" && storedTitle(p.Dir, branch) == "" {
			change.Title = t
		}
		return map[string]any{"branch": change.Branch, "title": change.Title, "prUrl": pr.HTMLURL,
			"protectionHint": s.protectionHint(id, p.Repo, DefaultBranch(p.Dir))}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// pushAfterCombining pushes a change after combining newer commits from its remote copy. A
// collision opens a conflict session instead of failing the push. Workflow changes GitHub doesn't
// have yet stop it, unless allowWorkflows: they can run with the repository's secrets.
func (s *Service) pushAfterCombining(id string, p platform.Project, branch string, allowWorkflows bool) (*ConflictSession, error) {
	env, err := s.GitHub.GitEnv()
	if err != nil {
		return nil, err
	}
	s.updates.Lock()
	defer s.updates.Unlock()
	// Only this change's own combine blocks it.
	for _, c := range s.Conflicts.List(id) {
		if c.Branch == branch {
			return nil, platform.Conflict("Couldn't publish. This change has a combine to finish first.")
		}
	}
	integration, err := IntegrateRemote(p.Dir, branch, env, s.GitHub.Identity())
	if err != nil {
		return nil, err
	}
	if integration.Incoming != "" {
		return s.Conflicts.Start(p.Dir, id, branch, integration.Incoming)
	}
	// One commit is checked and pushed: the assistant may commit in between.
	tip, err := revParse(p.Dir, "refs/heads/"+branch)
	if err != nil {
		return nil, err
	}
	if !allowWorkflows {
		paths, err := unsentWorkflows(p.Dir, branch, tip, env)
		if err != nil {
			return nil, err
		}
		if len(paths) > 0 {
			return nil, workflowChanges(paths)
		}
	}
	return nil, Push(p.Dir, branch, tip, env)
}

// workflowChanges asks the writer to allow paths, one detail per file.
func workflowChanges(paths []string) error {
	details := []any{}
	for _, path := range paths {
		details = append(details, map[string]any{"path": []string{"workflow"}, "message": path})
	}
	return platform.Conflict("Nothing was sent: the draft changes GitHub workflow files. Share or publish it again to confirm them.").
		WithReason("workflow_changes").WithDetails(details)
}

// publishStepError: writer-plain copy for a failed publish step; git/GitHub details never
// reach the Publish button. Already-plain publish messages pass through, and so does a push refused
// over a workflow file (platform.WorkflowRefused): Get latest wouldn't help.
func publishStepError(err error, pushFailed bool) error {
	var e *platform.Error
	if errors.As(err, &e) && (e.Reason == "workflow_changes" || e.Reason == "workflow_not_allowed" ||
		strings.HasPrefix(e.Message, "Couldn't publish") || strings.HasPrefix(e.Message, "GitHub says: ") ||
		strings.HasPrefix(e.Message, "Ask an owner") || e.Message == "A reviewer sent this change back.") {
		return err
	}
	if pushFailed {
		return platform.Conflict("Couldn't publish. Get latest, then try again.")
	}
	return githubErr("Couldn't publish. Try again in a moment.")
}

// POST /api/changes/{branch}/publish {project} → {pr: {number, url, state, …}}: push, share
// (opening a PR if none), mark ready, merge on GitHub. A collision answers {pr: null, conflict}.
func (s *Service) publish(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	id, p, req, err := s.readBody(r, `{"project": string, "title"?: string, "allowWorkflows"?: bool}`)
	body, err := func() (any, error) {
		if err != nil {
			return nil, err
		}
		change, err := Get(p.Dir, branch)
		if err != nil {
			return nil, err
		}
		titled(change, req.Title)
		if p.Repo == "" {
			return nil, platform.BadReq(noRemote)
		}
		if err := needsUpload(p.Dir); err != nil {
			return nil, err
		}
		conflict, err := s.pushAfterCombining(id, p, branch, req.AllowWorkflows)
		if err != nil {
			return nil, publishStepError(err, true)
		}
		if conflict != nil {
			return map[string]any{"pr": nil, "conflict": map[string]any{"branch": branch, "sessionId": conflict.ID}}, nil
		}
		shared, err := s.findOrOpenPR(p, change)
		if err != nil {
			return nil, publishStepError(err, false)
		}
		// A draft cannot be merged; this is the same step the ready route takes.
		if shared.Draft {
			if _, err := s.GitHub.MarkReadyForReview(p.Repo, branch); err != nil {
				return nil, publishStepError(err, false)
			}
		}
		pr, err := s.GitHub.MergePR(p.Repo, branch, s.mergeMethod(p.Dir))
		if err != nil {
			// GitHub refused: its reason goes to the writer with a link to the pull request (F6.5).
			var e *platform.Error
			if errors.As(err, &e) && e.Reason == "merge_refused" {
				e.WithDetails([]any{map[string]any{"path": []string{"prUrl"}, "message": shared.HTMLURL}})
			}
			return nil, publishStepError(err, false)
		}
		// Modules that keep per-change data (review images) tidy it up on this event.
		s.emit(platform.ChangeMerged, map[string]any{"projectId": id, "repo": p.Repo, "pr": pr.Number})
		return map[string]any{"pr": pr}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// readyOrDraft is POST /api/changes/{branch}/ready and /draft: only this project's own change.
func (s *Service) readyOrDraft(w http.ResponseWriter, r *http.Request, step func(repo, branch string) (*PRStatus, error)) {
	branch := r.PathValue("branch")
	_, p, _, err := s.bodyProject(r, `{"project": string}`)
	var pr *PRStatus
	if err == nil {
		_, err = Get(p.Dir, branch)
	}
	if err == nil && p.Repo == "" {
		err = platform.BadReq(noRemote)
	}
	if err == nil {
		if pr, err = step(p.Repo, branch); err == nil {
			pr.UpToDate = TipIs(p.Dir, branch, pr.HeadSHA)
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"pr": pr}, err)
}

func (s *Service) ready(w http.ResponseWriter, r *http.Request) {
	s.readyOrDraft(w, r, s.GitHub.MarkReadyForReview)
}

func (s *Service) draft(w http.ResponseWriter, r *http.Request) {
	s.readyOrDraft(w, r, s.GitHub.ConvertToDraft)
}

// GET /api/changes/{branch}/status?project= → {pr: {…} | null}; null without a GitHub remote,
// without a PR, or for a PR about other commits (an earlier change with this name).
func (s *Service) status(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	_, p, err := s.queryProject(r)
	var pr *PRStatus
	if err == nil && p.Repo != "" {
		pr, err = s.GitHub.PRStatus(p.Repo, branch)
		if pr != nil {
			pr.UpToDate = TipIs(p.Dir, branch, pr.HeadSHA)
			if !PRMatches(p.Dir, branch, pr.HeadSHA) {
				pr = nil
			}
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"pr": pr}, err)
}

// GET /api/changes/{branch}/edits?project= → {hasEdits}: whether the change differs from main.
func (s *Service) edits(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	_, p, err := s.queryProject(r)
	if err == nil {
		_, err = Get(p.Dir, branch) // only this project's own changes
	}
	platform.Reply(w, http.StatusOK, map[string]any{"hasEdits": err == nil && HasEdits(p.Dir, branch)}, err)
}

// GET /api/branch-diff?project= → {base, branch, diff}.
func (s *Service) branchDiff(w http.ResponseWriter, r *http.Request) {
	_, p, err := s.queryProject(r)
	var d *platform.BranchDiff
	if err == nil {
		d, err = platform.GetBranchDiff(p.Dir)
	}
	platform.Reply(w, http.StatusOK, d, err)
}

// shaQuery: the required ?sha=, a full commit sha.
func shaQuery(r *http.Request) (string, error) {
	sha, err := platform.Query(r, "sha")
	if err == nil && !isFullSHA(sha) {
		err = platform.BadReq("expected a full commit sha")
	}
	return sha, err
}

// GET /api/projects/{id}/deploy?sha= → {state}: building, live, failed, not_set_up or unknown.
// Never an error for a GitHub that can't be read.
func (s *Service) deploy(w http.ResponseWriter, r *http.Request) {
	sha, err := shaQuery(r)
	var p platform.Project
	if err == nil {
		p, err = s.Projects.Get(r.PathValue("id"))
	}
	state := DeployUnknown
	if err == nil && p.Repo != "" {
		state = s.GitHub.DeployState(p.Repo, sha)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"state": state}, err)
}

// GET /api/projects/{id}/deploy-url?sha= → {url, state}: the newest successful deployment of
// sha (state live), else the state of the deploy running on it. Never an error.
func (s *Service) deployURL(w http.ResponseWriter, r *http.Request) {
	sha, err := shaQuery(r)
	var p platform.Project
	if err == nil {
		p, err = s.Projects.Get(r.PathValue("id"))
	}
	var url *string
	state := DeployUnknown
	if err == nil && p.Repo != "" {
		if u, e := s.GitHub.PreviewURL(p.Repo, sha); e == nil {
			url = u
		}
		if url != nil {
			state = DeployLive
		} else {
			state = s.GitHub.DeployState(p.Repo, sha)
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"url": url, "state": state}, err)
}

// GET /api/changes/live?project= → {url}: the deployment of the tip of GitHub's default branch,
// else null.
func (s *Service) live(w http.ResponseWriter, r *http.Request) {
	_, p, err := s.queryProject(r)
	var url *string
	if err == nil && p.Repo != "" {
		url, _ = s.GitHub.LiveURL(p.Repo, DefaultBranch(p.Dir), s.GitHub.WorkerName(p.Dir))
	}
	platform.Reply(w, http.StatusOK, map[string]any{"url": url}, err)
}

// GET /api/changes/sync?project= → {needed}: false when Get latest would do nothing. An
// unreadable GitHub reports true, so the Sync button is never wrongly disabled.
func (s *Service) syncNeeded(w http.ResponseWriter, r *http.Request) {
	_, p, err := s.queryProject(r)
	needed := true
	if err == nil {
		remote, headErr := "", error(nil)
		if p.Repo != "" {
			remote, headErr = s.GitHub.MainHead(p.Repo, DefaultBranch(p.Dir))
		}
		if headErr == nil {
			needed = NeedsLatest(p.Dir, remote)
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"needed": needed}, err)
}

// updateResult is POST /api/changes/update's answer: the Update plus the conflict sessions it
// opened (branch → id) and the ones it couldn't (branch → error).
type updateResult struct {
	*Update
	ConflictSessions map[string]string `json:"conflictSessions"`
	ConflictErrors   map[string]string `json:"conflictErrors"`
}

// POST /api/changes/update {project} → Get latest. While the project's agent runs a turn the
// checkout is left alone (skipped); GET /api/changes/sync then offers Get latest again.
func (s *Service) update(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project *string `json:"project"`
	}
	err := platform.DecodeBody(r, &req, `{"project": string}`)
	if err == nil && req.Project == nil {
		err = platform.BadReq(`expected JSON body {"project": string}: missing field ` + "`project`")
	}
	var res *updateResult
	if err == nil {
		res, err = s.runUpdate(*req.Project, s.anyRunning(*req.Project))
	}
	platform.Reply(w, http.StatusOK, res, err)
}

// POST /api/changes/pull-main {project} → {updated, reason?, drafts?}: on opening a project,
// GitHub's default branch fast-forwards the local one, without a checkout, then goes into the
// drafts that take it cleanly (updateDraftsOnOpen).
func (s *Service) pullMain(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project *string `json:"project"`
	}
	err := platform.DecodeBody(r, &req, `{"project": string}`)
	if err == nil && req.Project == nil {
		err = platform.BadReq(`expected JSON body {"project": string}: missing field ` + "`project`")
	}
	var p platform.Project
	if err == nil {
		p, err = s.Projects.Get(*req.Project)
	}
	deadline := time.Now().Add(pullMainFetchLimit)
	var env []string
	if err == nil && p.Repo != "" {
		env, _ = s.GitHub.GitEnv() // signed out: nil env, so git uses the user's own credentials
	}
	var res *Pulled
	if err == nil {
		res, err = PullMain(p.Dir, env, s.anyRunning(*req.Project))
	}
	if err == nil && res.Reason != "no-remote" && res.Reason != "unreachable" {
		res.Drafts = s.updateDraftsOnOpen(*req.Project, p, deadline)
	}
	platform.Reply(w, http.StatusOK, res, err)
}

func (s *Service) runUpdate(id string, leaveCheckout bool) (*updateResult, error) {
	p, err := s.Projects.Get(id)
	if err != nil {
		return nil, err
	}
	if !leaveCheckout {
		if err := s.saveEdits(id, p, false); err != nil {
			return nil, err
		}
	}
	s.updates.Lock()
	defer s.updates.Unlock()
	if len(s.Conflicts.List(id)) > 0 {
		return nil, platform.Conflict(finishFirst)
	}
	// GitHub projects fetch with the signed-in user's credentials (private repos).
	var env []string
	if p.Repo != "" {
		if env, err = s.GitHub.GitEnv(); err != nil {
			return nil, err
		}
	}
	var u *Update
	if leaveCheckout {
		u, err = GetLatestLeavingCheckout(p.Dir, env)
	} else {
		u, err = GetLatest(p.Dir, env)
	}
	if err != nil {
		return nil, err
	}
	live := DefaultBranch(p.Dir)
	incomingRef := "refs/heads/" + live
	if u.MainDiverged {
		incomingRef = "refs/remotes/origin/" + live
	}
	incoming, err := Text(p.Dir, "rev-parse", "--verify", incomingRef)
	if err != nil {
		return nil, err
	}
	res := &updateResult{Update: u, ConflictSessions: map[string]string{}, ConflictErrors: map[string]string{}}
	for _, c := range u.Conflicts {
		if session, err := s.Conflicts.Start(p.Dir, id, c.Branch, incoming); err != nil {
			res.ConflictErrors[c.Branch] = err.Error()
		} else {
			res.ConflictSessions[c.Branch] = session.ID
		}
	}
	return res, nil
}

// projectSession: session id of this project (its id and checkout both match), else ENOENT.
func (s *Service) projectSession(project, id string) (*ConflictSession, error) {
	session, err := s.Conflicts.Get(project, id)
	if err != nil {
		return nil, err
	}
	p, err := s.Projects.Get(project)
	if err != nil {
		return nil, err
	}
	if session.ProjectID != project || session.Dir != p.Dir {
		return nil, platform.Enoent("conflict session not found")
	}
	return session, nil
}

// GET /api/changes/conflicts?project= → {sessions}: live sessions survive page reloads.
func (s *Service) listConflicts(w http.ResponseWriter, r *http.Request) {
	id, _, err := s.queryProject(r)
	var body any
	if err == nil {
		body = map[string]any{"sessions": s.Conflicts.List(id)}
	}
	platform.Reply(w, http.StatusOK, body, err)
}

type conflictFileDetail struct {
	ConflictFile
	Patch string `json:"patch"`
}

type conflictDetail struct {
	*ConflictSession
	Files     []conflictFileDetail `json:"files"`
	Candidate *Candidate           `json:"candidate"`
}

// GET /api/changes/conflicts/{id}?project= → the session, each file with its patch, and the
// candidate so far.
func (s *Service) getConflict(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		project, err := platform.Query(r, "project")
		if err != nil {
			return nil, err
		}
		session, err := s.projectSession(project, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		d := conflictDetail{ConflictSession: session, Files: []conflictFileDetail{}}
		for _, f := range session.Files {
			patch, err := Text(session.Dir, "diff", "--no-ext-diff", session.Tip, session.Incoming, "--", f.Path)
			if err != nil {
				return nil, err
			}
			d.Files = append(d.Files, conflictFileDetail{f, patch})
		}
		if d.Candidate, err = candidate(session); err != nil {
			return nil, err
		}
		return d, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// GET /api/changes/conflicts/{id}/previews?project= → {yours, latest, result}: each side's
// built preview; result only once every file has a choice.
func (s *Service) conflictPreviews(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	body, err := func() (any, error) {
		project, err := platform.Query(r, "project")
		if err != nil {
			return nil, err
		}
		session, err := s.projectSession(project, id)
		if err != nil {
			return nil, err
		}
		candidate, err := candidate(session)
		if err != nil {
			return nil, err
		}
		yours := s.Previews.Prepare(session.Dir, previewID(project, id), SourceYours, session.Tip)
		latest := s.Previews.Prepare(session.Dir, previewID(project, id), SourceLatest, session.Incoming)
		var result PreviewState
		if candidate.Complete {
			commit, err := PreviewCommit(session.Dir, candidate.Tree, session.Tip)
			if err != nil {
				return nil, err
			}
			result = s.Previews.Prepare(session.Dir, previewID(project, id), SourceResult, commit)
		} else {
			s.Previews.RemoveSource(previewID(project, id), SourceResult)
			result = unavailablePreview("Choose a version for every part to see the result")
		}
		return map[string]any{"yours": yours, "latest": latest, "result": result}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// GET /api/changes/conflicts/{id}/previews/page?project=&source=&path= → {found}: whether a
// built side has that page (the app frames sides cross-origin and can't tell).
func (s *Service) conflictPreviewPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	body, err := func() (any, error) {
		var q [3]string
		for i, name := range []string{"project", "source", "path"} {
			v, err := platform.Query(r, name)
			if err != nil {
				return nil, err
			}
			q[i] = v
		}
		if _, err := s.projectSession(q[0], id); err != nil {
			return nil, err
		}
		source, ok := ParseSource(q[1])
		if !ok {
			return nil, platform.BadReq("unknown source")
		}
		return map[string]any{"found": s.Previews.HasPage(previewID(q[0], id), source, q[2])}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// notCombining: manual choices, finishing and abandoning would race a live combine.
func (s *Service) notCombining(id string) error {
	if s.activeForSession(id) != nil {
		return platform.Conflict("Combining is in progress.")
	}
	return nil
}

// sessionBody decodes {project} (with what) for a conflict session route.
func (s *Service) sessionBody(r *http.Request, v any, project **string, what string) (*ConflictSession, error) {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return nil, platform.BadReq(what + ": " + err.Error())
	}
	if *project == nil {
		return nil, platform.BadReq(what + ": missing field `project`")
	}
	id := r.PathValue("id")
	session, err := s.projectSession(**project, id)
	if err == nil {
		err = s.notCombining(id)
	}
	return session, err
}

// POST /api/changes/conflicts/{id}/choice {project, path, choice} → candidate.
func (s *Service) chooseConflict(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project *string `json:"project"`
		Path    *string `json:"path"`
		Choice  *Choice `json:"choice"`
	}
	id := r.PathValue("id")
	_, err := s.sessionBody(r, &req, &req.Project, "invalid conflict choice")
	if err == nil && (req.Path == nil || req.Choice == nil) {
		err = platform.BadReq("invalid conflict choice: missing field")
	}
	var candidate *Candidate
	if err == nil {
		if candidate, err = s.Conflicts.Choose(*req.Project, id, *req.Path, *req.Choice); err == nil {
			s.Previews.RemoveSource(previewID(*req.Project, id), SourceResult)
		}
	}
	platform.Reply(w, http.StatusOK, candidate, err)
}

// POST /api/changes/conflicts/{id}/finish {project} → {pushed}: pushed is whether the
// finished change was shared before and so went to GitHub too (F3.1). It never publishes.
func (s *Service) finishConflict(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project *string `json:"project"`
	}
	id := r.PathValue("id")
	session, err := s.sessionBody(r, &req, &req.Project, "invalid project")
	pushed := false
	if err == nil {
		if _, err = s.Conflicts.FinishValidated(*req.Project, id, s.GitHub.Identity(), s.Previews); err == nil {
			s.Previews.RemoveSession(previewID(*req.Project, id))
			pushed = s.pushIfShared(*req.Project, session.Branch)
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"pushed": pushed}, err)
}

// pushIfShared pushes branch as Share does when it was shared before (origin/branch exists)
// and is ahead of it, whatever started the combine just finished. Best effort: the combine is
// already done, so a failed push leaves Share to the writer, and so do workflow changes, which
// only the writer may allow. Whether it pushed.
func (s *Service) pushIfShared(project, branch string) bool {
	p, err := s.Projects.Get(project)
	if err != nil || p.Repo == "" {
		return false
	}
	remote, err := revParse(p.Dir, "refs/remotes/origin/"+branch)
	if err != nil {
		return false
	}
	local, err := revParse(p.Dir, "refs/heads/"+branch)
	if err != nil || local == remote || !isAncestor(p.Dir, remote, local) {
		return false
	}
	conflict, err := s.pushAfterCombining(project, p, branch, false)
	if err != nil {
		log.Printf("orso: cannot push %s after its combine: %v", branch, err)
	}
	return err == nil && conflict == nil
}

// POST /api/changes/conflicts/{id}/abandon {project} → {abandoned: true}.
func (s *Service) abandonConflict(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project *string `json:"project"`
	}
	id := r.PathValue("id")
	_, err := s.sessionBody(r, &req, &req.Project, "invalid project")
	if err == nil {
		if err = s.Conflicts.Abandon(*req.Project, id); err == nil {
			s.Previews.RemoveSession(previewID(*req.Project, id))
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"abandoned": true}, err)
}

// POST /api/changes/{branch}/cleanup {project} → {branch, mainUpdated}, branch being the
// default branch (main unless the clone's origin/HEAD names another): deletes a merged change's
// local branch and returns to an up-to-date default branch.
func (s *Service) cleanup(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	id, p, _, err := s.bodyProject(r, `{"project": string}`)
	if err == nil {
		// Fail fast on what git can tell before asking GitHub.
		err = CheckCleanup(p.Dir, branch)
	}
	var mainUpdated bool
	if err == nil {
		// Either sign-in (the GitHub CLI too): after a squash merge, only the merged PR proves
		// the change is published.
		var pr PRMerge
		var env []string
		if p.Repo != "" {
			if s.GitHub.SignedIn() {
				ref, e, answered := within(prStateTimeout, func() (*PRRef, error) { return s.GitHub.PRRef(p.Repo, branch) })
				switch {
				case !answered:
					pr.Unknown = githubErr("GitHub didn't answer in time to confirm the merge — try again")
				case e != nil:
					pr.Unknown = e
				case ref != nil && ref.State == PRMerged:
					pr = PRMerge{Merged: true, HeadSHA: ref.HeadSHA}
				}
			}
			env, _ = s.GitHub.GitEnv()
		}
		if mainUpdated, err = Cleanup(p.Dir, branch, pr, env); err == nil {
			s.restartPreview(id)
		}
	}
	var body map[string]any
	if err == nil {
		body = map[string]any{"branch": DefaultBranch(p.Dir), "mainUpdated": mainUpdated}
	}
	platform.Reply(w, http.StatusOK, body, err)
}

// DELETE /api/changes/{branch}?project= → {branch, closedPr}: closes its open PR and deletes
// its GitHub branch first (so a refusal there leaves the change intact), then the local
// branch, moving to the default branch first when it is checked out.
func (s *Service) discard(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	id, p, err := s.queryProject(r)
	now := ""
	var closed *uint64
	if err == nil {
		err = func() error {
			if err := checkDiscard(p.Dir, branch); err != nil {
				return err
			}
			checkedOut, err := IsCheckedOut(p.Dir, branch)
			if err != nil {
				return err
			}
			if checkedOut && s.anyRunning(id) {
				return platform.Conflict("The assistant is working on this change — stop it before deleting the change")
			}
			if p.Repo != "" {
				signedIn := s.GitHub.SignedIn()
				if signedIn {
					if closed, err = s.GitHub.ClosePR(p.Repo, branch); err != nil {
						return err
					}
				}
				if signedIn || WasPushed(p.Dir, branch) {
					env, _ := s.GitHub.GitEnv()
					if err := DeleteRemote(p.Dir, branch, env); err != nil {
						return err
					}
				}
			}
			if checkedOut {
				// Leftover edits go down with the change rather than blocking the move to main.
				if err := s.saveEdits(id, p, false); err != nil {
					return err
				}
			}
			left, err := Discard(p.Dir, branch)
			if err != nil {
				return err
			}
			if left {
				s.restartPreview(id)
			} else if active, err := Active(p.Dir); err != nil {
				return err
			} else if active != nil {
				now = active.Branch
			}
			if now == "" {
				now = DefaultBranch(p.Dir)
			}
			return nil
		}()
	}
	platform.Reply(w, http.StatusOK, map[string]any{"branch": now, "closedPr": closed}, err)
}

// signedOut is the GitHub seam when none is wired: nobody is signed in.
type signedOut struct{}

func (signedOut) SignedIn() bool            { return false }
func (signedOut) SignInUnclear() bool       { return false }
func (signedOut) GitEnv() ([]string, error) { return nil, notSignedIn() }
func (signedOut) Identity() Identity        { return Identity{Name: "orso", Email: "orso@localhost"} }
func (signedOut) OpenTaskPulls(string, []string, string) ([]TaskPull, error) {
	return nil, notSignedIn()
}
func (signedOut) PRStates(_ string, b []string, _ time.Duration) ([]*PRRef, bool) {
	return make([]*PRRef, len(b)), true
}
func (signedOut) PRRef(string, string) (*PRRef, error)        { return nil, notSignedIn() }
func (signedOut) PRStatus(string, string) (*PRStatus, error)  { return nil, notSignedIn() }
func (signedOut) FindPR(string, string) (*PullRequest, error) { return nil, notSignedIn() }
func (signedOut) CreateDraftPR(string, string, string, string, string, []string) (*PullRequest, error) {
	return nil, notSignedIn()
}
func (signedOut) ClosePR(string, string) (*uint64, error)                { return nil, notSignedIn() }
func (signedOut) MarkReadyForReview(string, string) (*PRStatus, error)   { return nil, notSignedIn() }
func (signedOut) ConvertToDraft(string, string) (*PRStatus, error)       { return nil, notSignedIn() }
func (signedOut) MergePR(string, string, string) (*PublishResult, error) { return nil, notSignedIn() }
func (signedOut) MainProtection(string, string) BranchProtection         { return ProtectionUnknown }
func (signedOut) BranchSettingsURL(repo string) string {
	return "https://github.com/" + repo + "/settings/branches"
}
func (signedOut) DeployState(string, string) string               { return DeployUnknown }
func (signedOut) PreviewURL(string, string) (*string, error)      { return nil, notSignedIn() }
func (signedOut) LiveURL(string, string, string) (*string, error) { return nil, notSignedIn() }
func (signedOut) WorkerName(string) string                        { return "" }
func (signedOut) MainHead(string, string) (string, error)         { return "", notSignedIn() }
