package server

// Adapters from the real implementations to the consumer-side interfaces each package declares
// (src/application/ports.rs seams). Only shape conversions live here; no behavior.

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/chat"
	"github.com/Blaise1030/orso/wails/content"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/preview"
	"github.com/Blaise1030/orso/wails/projects"
	"github.com/Blaise1030/orso/wails/review"
	"github.com/Blaise1030/orso/wails/settings"
)

// --- settings -------------------------------------------------------------------------------

// contentParser is content.ParseSection as settings.ContentParser.
type contentParser struct{}

func (contentParser) ParseSection(raw json.RawMessage, errs settings.FieldErrors) settings.ContentSection {
	s := content.ParseSection(raw, errs)
	return settings.ContentSection{Content: s.Content, Components: s.Components, ContentMerge: s.ContentMerge, Media: s.Media}
}

// siteSettings reads a project's settings file for projects, preview and changes.
type siteSettings struct{ parser settings.ContentParser }

func (s siteSettings) load(dir string) (*settings.ProjectSettings, error) {
	loaded, errs := settings.Load(dir, s.parser)
	if errs != nil {
		return nil, fmt.Errorf("%s", settings.Describe(dir, errs))
	}
	return loaded, nil
}

// projects.Settings
func (s siteSettings) Load(dir string) (projects.Loaded, error) {
	p, err := s.load(dir)
	if err != nil {
		return projects.Loaded{}, err
	}
	return projects.Loaded{Root: p.Root, InstallDir: p.InstallDir, Install: p.Install}, nil
}

func (siteSettings) InstallDirLenient(dir string) string { return settings.InstallDirLenient(dir) }
func (siteSettings) HasFile(dir string) bool             { return settings.HasSettingsFile(dir) }

// changes.Settings
func (siteSettings) PRLabels(dir string) []string { return settings.PRLabels(dir) }
func (siteSettings) MergeMethod(dir string) string {
	return string(settings.GetMergeMethod(dir))
}
func (s siteSettings) Folders(dir string) (root, installDir string) {
	p, err := s.load(dir)
	if err != nil {
		return ".", "."
	}
	return p.Root, p.InstallDir
}

func (s siteSettings) siteDir(dir string) (string, error) {
	p, err := s.load(dir)
	if err != nil {
		return "", err
	}
	return p.SiteDir(dir), nil
}

func (s siteSettings) workerName(dir string) string {
	name, _ := github.ProjectWorkerName(dir, s.siteDir)
	return name
}

// previewSettings is preview.SettingsReader.
type previewSettings struct{ siteSettings }

func (previewSettings) HasFile(dir string) bool { return settings.HasSettingsFile(dir) }
func (previewSettings) File(dir string) string  { return settings.SettingsFile(dir) }
func (s previewSettings) Load(dir string) (preview.SiteSettings, error) {
	p, err := s.load(dir)
	if err != nil {
		return preview.SiteSettings{}, err
	}
	return preview.SiteSettings{Dev: p.Dev, Install: p.Install, SiteDir: p.SiteDir(dir), InstallDir: p.InstallPath(dir)}, nil
}

// --- projects registry ----------------------------------------------------------------------

// previewRegistry is the projects registry as preview.Registry.
type previewRegistry struct{ *projects.Registry }

func toPreview(p projects.Project) preview.Project {
	return preview.Project{ID: p.ID, Dir: p.Dir, Port: p.Port, Devserver: string(p.Devserver)}
}

func (r previewRegistry) Get(id string) (preview.Project, bool) {
	p, ok := r.Registry.Get(id)
	return toPreview(p), ok
}

func (r previewRegistry) List() []preview.Project {
	var out []preview.Project
	for _, info := range r.Registry.List() {
		if p, ok := r.Registry.Get(info.ID); ok {
			out = append(out, toPreview(p))
		}
	}
	return out
}

func (r previewRegistry) SetDevserver(id, state string) (string, int, bool) {
	prev, port, ok := r.Registry.SetDevserver(id, projects.DevserverStatus(state))
	return string(prev), port, ok
}

func (r previewRegistry) Info(id string) (any, error) {
	p, ok := r.Registry.Get(id)
	if !ok {
		return nil, platform.Enoent("no such project: " + id)
	}
	return p.Info(), nil
}

// identityApplier is the registry as github.IdentityApplier.
type identityApplier struct{ *projects.Registry }

func (r identityApplier) ApplyIdentity(id github.Identity) bool {
	return r.Registry.ApplyIdentity(projects.Identity(id))
}

// runtime is projects.Runtime: watcher, dev server and chats for one project.
type runtime struct {
	reg     *projects.Registry
	watcher *preview.Watcher
	devs    *preview.DevServers
	chats   *chat.Manager
}

func (rt runtime) watch(id string) {
	if p, ok := rt.reg.Get(id); ok {
		if err := rt.watcher.Start(id, p.Dir); err != nil {
			fmt.Fprintf(os.Stderr, "orso: cannot watch %s: %v\n", id, err)
		}
	}
}

func (rt runtime) Start(id string) error {
	rt.watch(id)
	return rt.devs.Start(id)
}

func (rt runtime) Stop(id string) {
	rt.devs.Stop(id)
	rt.chats.StopProject(id)
	rt.watcher.Stop(id)
}

func (rt runtime) SetAutoApprove(id string, on bool) { rt.chats.SetAutoApprove(id, on) }

// contentEndpoints is content.Previews (state.rs content_endpoint).
type contentEndpoints struct {
	reg  *projects.Registry
	devs *preview.DevServers
}

// contentEndpointWait: how long a save waits for a Starting preview to become ready.
const contentEndpointWait = 60 * time.Second

func (c contentEndpoints) ContentEndpoint(project string) (*content.Endpoint, error) {
	deadline := time.Now().Add(contentEndpointWait)
	var p projects.Project
	for {
		var ok bool
		if p, ok = c.reg.Get(project); !ok {
			return nil, platform.Enoent("no such project: " + project)
		}
		if p.Devserver != projects.Starting || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if p.Devserver != projects.Ready {
		return nil, nil
	}
	token, ok := c.devs.ContentToken(project)
	if !ok {
		return nil, nil
	}
	return &content.Endpoint{URL: fmt.Sprintf("http://127.0.0.1:%d/__orso", p.Port), Token: token}, nil
}

// --- github ---------------------------------------------------------------------------------

func signedIn(a *github.Auth) bool { return a.Status().User != nil }

// githubSession is the github port as settings.GitHub, content.Identity and projects.GitHub.
type githubSession struct{ *github.Auth }

func (g githubSession) SignedIn() bool { return signedIn(g.Auth) }

func (g githubSession) ValidateRepo(repo string) (string, error) { return github.ValidateRepo(repo) }

// projectsGitHub is projects.GitHub (its Identity has the projects type).
type projectsGitHub struct{ githubSession }

func (g projectsGitHub) Identity() projects.Identity { return projects.Identity(g.Auth.Identity()) }

// contentIdentity is content.Identity.
type contentIdentity struct{ *github.Auth }

func (g contentIdentity) Identity() (string, string) {
	id := g.Auth.Identity()
	return id.Name, id.Email
}

// changesGitHub is changes.GitHub.
type changesGitHub struct {
	a      *github.Auth
	worker func(dir string) string
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toChangesStatus(s *github.PrStatus) *changes.PRStatus {
	if s == nil {
		return nil
	}
	out := &changes.PRStatus{Number: s.Number, URL: s.URL, State: string(s.State), Checks: string(s.Checks),
		PreviewURL: s.PreviewURL, Mergeable: s.Mergeable, MergeableState: s.MergeableState, UpToDate: s.UpToDate, HeadSHA: s.HeadSHA}
	if s.SentBack != nil {
		out.SentBack = s.SentBack
	}
	return out
}

func toChangesPR(p *github.PullRequest) *changes.PullRequest {
	if p == nil {
		return nil
	}
	return &changes.PullRequest{Number: p.Number, HTMLURL: p.HTMLURL, Title: p.Title, Draft: p.Draft}
}

func toChangesRef(r *github.PrRef) *changes.PRRef {
	if r == nil {
		return nil
	}
	return &changes.PRRef{State: string(r.State), HeadSHA: r.HeadSHA}
}

func (g changesGitHub) HasToken() bool             { return g.a.Token() != "" }
func (g changesGitHub) SignedIn() bool             { return signedIn(g.a) }
func (g changesGitHub) GitEnv() ([]string, error)  { return g.a.GitEnv() }
func (g changesGitHub) Identity() changes.Identity { return changes.Identity(g.a.Identity()) }
func (g changesGitHub) OpenTaskPulls(repo string, labels []string, live string) ([]changes.TaskPull, error) {
	pulls, err := g.a.OpenTaskPulls(repo, labels, live)
	out := make([]changes.TaskPull, len(pulls))
	for i, p := range pulls {
		out[i] = changes.TaskPull{Number: p.Number, Title: p.Title, Branch: p.Branch, Draft: p.Draft, URL: p.URL}
	}
	return out, err
}
func (g changesGitHub) PRStates(repo string, branches []string, perBranch time.Duration) []*changes.PRRef {
	refs := g.a.PRStates(repo, branches, perBranch)
	out := make([]*changes.PRRef, len(refs))
	for i, r := range refs {
		out[i] = toChangesRef(r)
	}
	return out
}
func (g changesGitHub) PRRef(repo, branch string) (*changes.PRRef, error) {
	r, err := g.a.PRRef(repo, branch)
	return toChangesRef(r), err
}
func (g changesGitHub) PRStatus(repo, branch string) (*changes.PRStatus, error) {
	s, err := g.a.PRStatus(repo, branch)
	return toChangesStatus(s), err
}
func (g changesGitHub) FindPR(repo, branch string) (*changes.PullRequest, error) {
	p, err := g.a.FindPR(repo, branch)
	return toChangesPR(p), err
}
func (g changesGitHub) CreateDraftPR(repo, branch, base, title, body string, labels []string) (*changes.PullRequest, error) {
	p, err := g.a.CreateDraftPR(repo, branch, base, title, body, labels)
	return toChangesPR(p), err
}
func (g changesGitHub) ClosePR(repo, branch string) (*uint64, error) {
	n, err := g.a.ClosePR(repo, branch)
	if err != nil || n == 0 {
		return nil, err
	}
	return &n, nil
}
func (g changesGitHub) MarkReadyForReview(repo, branch string) (*changes.PRStatus, error) {
	s, err := g.a.MarkReadyForReview(repo, branch)
	return toChangesStatus(s), err
}
func (g changesGitHub) ConvertToDraft(repo, branch string) (*changes.PRStatus, error) {
	s, err := g.a.ConvertToDraft(repo, branch)
	return toChangesStatus(s), err
}
func (g changesGitHub) MergePR(repo, branch, method string) (*changes.PublishResult, error) {
	r, err := g.a.MergePR(repo, branch, github.MergeMethod(method))
	if r == nil {
		return nil, err
	}
	return &changes.PublishResult{Number: r.Number, URL: r.URL, State: string(r.State), MergeSHA: r.MergeSHA, SquashUnavailable: r.SquashUnavailable}, err
}
func (g changesGitHub) MainProtection(repo, live string) changes.BranchProtection {
	switch g.a.MainProtection(repo, live) {
	case github.Protected:
		return changes.Protected
	case github.Unprotected:
		return changes.Unprotected
	}
	return changes.ProtectionUnknown
}
func (g changesGitHub) BranchSettingsURL(repo string) string { return g.a.BranchSettingsURL(repo) }
func (g changesGitHub) DeployState(repo, sha string) string {
	return string(g.a.DeployState(repo, sha))
}
func (g changesGitHub) PreviewURL(repo, sha string) (*string, error) {
	u, err := g.a.PreviewURL(repo, sha)
	return optional(u), err
}
func (g changesGitHub) LiveURL(repo, live, worker string) (*string, error) {
	u, err := g.a.LiveURL(repo, live, worker)
	return optional(u), err
}
func (g changesGitHub) WorkerName(dir string) string { return g.worker(dir) }
func (g changesGitHub) MainHead(repo, live string) (string, error) {
	return g.a.MainHead(repo, live)
}

// reviewGitHub is review.GitHub.
type reviewGitHub struct {
	*github.Auth
	worker func(dir string) string
}

func (g reviewGitHub) ReviewInbox(repo string, labels []string, me string) (review.Inbox, error) {
	in, err := g.Auth.ReviewInbox(repo, labels, me)
	if err != nil {
		return review.Inbox{}, err
	}
	return review.Inbox{Reviews: nonNil(in.Reviews), Open: in.Open}, nil
}

func nonNil(items []github.ReviewItem) []github.ReviewItem {
	if items == nil {
		return []github.ReviewItem{}
	}
	return items
}

func (g reviewGitHub) ClosedReviews(repo string, labels []string, me string) (review.Closed, error) {
	c, err := g.Auth.ClosedReviews(repo, labels, me)
	if err != nil {
		return review.Closed{}, err
	}
	return review.Closed{Reviews: nonNil(c.Reviews), More: c.More}, nil
}

func (g reviewGitHub) ReviewDetail(repo string, number uint64, me string) (review.Detail, error) {
	d, err := g.Auth.ReviewDetail(repo, number, me)
	if err != nil {
		return review.Detail{}, err
	}
	return review.Detail{View: d, Author: d.Author, HeadSha: d.HeadSHA, Open: d.Open, Draft: d.Draft, Labels: d.LabelNames, Branch: d.Branch}, nil
}

func (g reviewGitHub) Conversation(repo string, number uint64) (any, error) {
	c, err := g.Auth.Conversation(repo, number)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (g reviewGitHub) AddComment(repo string, number uint64, body string) (any, error) {
	c, err := g.Auth.AddComment(repo, number, body)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (g reviewGitHub) CommitFilesToBranch(repo, branch, message string, files []review.File) (string, error) {
	out := make([]github.BranchFile, len(files))
	for i, f := range files {
		out[i] = github.BranchFile{Path: f.Path, Data: f.Bytes}
	}
	return g.Auth.CommitFilesToBranch(repo, branch, message, out)
}

func (g reviewGitHub) CleanReviewAssets(repo, branch string, keep func(uint64) bool) error {
	_, err := g.Auth.CleanReviewAssets(repo, branch, keep)
	return err
}

func (g reviewGitHub) DeployState(repo, sha string) string {
	return string(g.Auth.DeployState(repo, sha))
}
func (g reviewGitHub) WorkerName(dir string) string { return g.worker(dir) }

// --- chat -----------------------------------------------------------------------------------

// chatAgents is *assistant.Agents as chat.Agents (chat's Provider type).
type chatAgents struct{ *assistant.Agents }

func (a chatAgents) Providers() ([]chat.Provider, error) {
	list, err := a.Agents.Providers()
	out := make([]chat.Provider, len(list))
	for i, p := range list {
		out[i] = chat.Provider{ID: p.ID, Command: p.Command, ACP: p.ACP, DisplayName: optional(p.DisplayName)}
	}
	return out, err
}

// syncChats is the chat manager as changes.Chats.
type syncChats struct {
	*chat.Manager
	deps func() chat.Deps
}

func (c syncChats) KnownProvider(provider string) (bool, error) {
	argv, err := c.deps().Agents.ACPArgv(provider)
	return argv != nil, err
}

func (c syncChats) EnsureAgent(project, chatID, cwd string, record changes.SyncRecord) error {
	var r chat.SessionRecord
	if err := convert(record, &r); err != nil {
		return err
	}
	return chat.EnsureAgent(c.deps(), project, chatID, cwd, r)
}

func (c syncChats) RecordSyncStatus(project, chatID, phase, text string) {
	c.Manager.Record(project, chatID, chat.Chunk{Type: chat.SyncStatus, Phase: phase, Text: text})
}

// syncStore is chat's history as changes.SyncStore; the records share one JSON shape.
type syncStore struct{ stateDir string }

// convert copies a record between chat.SessionRecord and changes.SyncRecord.
func convert(from, to any) error {
	b, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, to)
}

func toSync(r chat.SessionRecord) changes.SyncRecord {
	var out changes.SyncRecord
	_ = convert(r, &out)
	return out
}

func (s syncStore) List(project string) []changes.SyncRecord {
	var out []changes.SyncRecord
	for _, r := range chat.ListRecords(s.stateDir, project) {
		out = append(out, toSync(r))
	}
	return out
}

func (s syncStore) Get(project, id string) (changes.SyncRecord, bool) {
	r, ok := chat.GetRecord(s.stateDir, project, id)
	return toSync(r), ok
}

func (s syncStore) Insert(project string, r changes.SyncRecord) error {
	var rec chat.SessionRecord
	if err := convert(r, &rec); err != nil {
		return err
	}
	return chat.InsertRecord(s.stateDir, project, rec)
}

func (s syncStore) Update(project, id string, change func(*changes.SyncRecord)) (changes.SyncRecord, bool, error) {
	var convErr error
	r, found, err := chat.UpdateRecord(s.stateDir, project, id, func(rec *chat.SessionRecord) {
		sr := toSync(*rec)
		change(&sr)
		var back chat.SessionRecord
		if convErr = convert(sr, &back); convErr == nil {
			*rec = back
		}
	})
	if err == nil {
		err = convErr
	}
	return toSync(r), found, err
}

// Projects is sync_chat project_ids: every folder in the state dir.
func (s syncStore) Projects() []string {
	entries, _ := os.ReadDir(s.stateDir)
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// SiteSettings is the settings port as projects.Settings, for `orso init`.
func SiteSettings() projects.Settings { return siteSettings{contentParser{}} }
