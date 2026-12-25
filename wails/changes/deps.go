package changes

// Seams to other modules. Each is the narrowest interface this package needs; the daemon wires
// the real implementations (wails/server/adapters.go).

import (
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// PR states (src/github PrState) and deploy states (DeployState), as their wire names.
const (
	PRDraft            = "draft"
	PROpen             = "open"
	PRChangesRequested = "changes_requested"
	PRApproved         = "approved"
	PRMerged           = "merged"
	PRClosed           = "closed"

	DeployUnknown  = "unknown"
	DeployBuilding = "building"
	DeployLive     = "live"
	DeployFailed   = "failed"
	DeployNotSetUp = "not_set_up"
)

// BranchProtection is whether main has a protection rule (src/github BranchProtection).
type BranchProtection int

const (
	ProtectionUnknown BranchProtection = iota // the check failed or isn't allowed: say nothing
	Protected
	Unprotected
)

// TaskPull is an open task pull request (src/github TaskPull).
type TaskPull struct {
	Number uint64
	Title  string
	Branch string // the head branch
	Draft  bool
	URL    string
}

// PullRequest is a pull request found or opened for a change (src/github PullRequest).
type PullRequest struct {
	Number  uint64
	HTMLURL string
	Title   string
	Draft   bool
}

// PRRef is a pull request's state, head commit and title (src/github PrRef).
type PRRef struct {
	State   string
	HeadSHA string
	Title   string
}

// PRStatus is GET /api/changes/{branch}/status's pr (src/github PrStatus).
type PRStatus struct {
	Number         uint64  `json:"number"`
	URL            string  `json:"url"`
	State          string  `json:"state"`
	Checks         string  `json:"checks"` // none, pending, passing, failing
	PreviewURL     *string `json:"previewUrl"`
	Mergeable      *bool   `json:"mergeable"`
	MergeableState *string `json:"mergeableState"`
	UpToDate       bool    `json:"upToDate"`
	SentBack       any     `json:"sentBack"` // {by, body…} while changes_requested, else nil
	HeadSHA        string  `json:"-"`
}

// PublishResult is what merging a change's pull request did (src/github PublishResult).
type PublishResult struct {
	Number            uint64  `json:"number"`
	URL               string  `json:"url"`
	State             string  `json:"state"`
	MergeSHA          *string `json:"mergeSha"`
	SquashUnavailable bool    `json:"squashUnavailable"`
}

// GitHub is what changes needs from src/github (GithubAuth). Errors are *platform.Error with
// the GitHub codes (GITHUB_ERR…).
type GitHub interface {
	// SignedIn: anyone is signed in, the GitHub CLI included (status().user.is_some()).
	SignedIn() bool
	// SignInUnclear: not SignedIn, but only because the GitHub CLI failed or was too slow to say.
	SignInUnclear() bool
	// GitEnv authenticates git for GitHub remotes; errors when nobody is signed in.
	GitEnv() ([]string, error)
	// Identity is the signed-in person's commit identity, or orso's.
	Identity() Identity
	// OpenTaskPulls leaves out PRs headed by the default branch live.
	OpenTaskPulls(repo string, labels []string, live string) ([]TaskPull, error)
	// PRStates: each branch's PR, nil when it has none or GitHub failed or didn't answer within
	// perBranch; answered is false when that happened to any.
	PRStates(repo string, branches []string, perBranch time.Duration) (refs []*PRRef, answered bool)
	PRRef(repo, branch string) (*PRRef, error)
	PRStatus(repo, branch string) (*PRStatus, error)
	FindPR(repo, branch string) (*PullRequest, error)
	// CreateDraftPR opens a draft PR from branch into base (the project's default branch).
	CreateDraftPR(repo, branch, base, title, body string, labels []string) (*PullRequest, error)
	// ClosePR closes branch's open PR, returning its number (nil without one).
	ClosePR(repo, branch string) (*uint64, error)
	MarkReadyForReview(repo, branch string) (*PRStatus, error)
	ConvertToDraft(repo, branch string) (*PRStatus, error)
	// MergePR publishes; method is "squash" or "merge".
	MergePR(repo, branch, method string) (*PublishResult, error)
	// MainProtection is the protection of live (the project's default branch).
	MainProtection(repo, live string) BranchProtection
	BranchSettingsURL(repo string) string
	DeployState(repo, sha string) string
	PreviewURL(repo, sha string) (*string, error)
	// LiveURL: the site of the tip of GitHub's live branch (the project's default branch);
	// worker is the project's Cloudflare worker name ("" without one).
	LiveURL(repo, live, worker string) (*string, error)
	// WorkerName is src/github project_worker_name: from wrangler config, "" when none.
	WorkerName(projectDir string) string
	// MainHead is the tip of GitHub's live branch (the project's default branch).
	MainHead(repo, live string) (string, error)
}

// Settings is what changes reads from a project's orso.json/orso.yml (src/settings).
type Settings interface {
	PRLabels(dir string) []string
	MergeMethod(dir string) string // "squash" or "merge"
	// Folders: the site's root and installDir, relative to the project ("" or "." for the
	// top); defaults when the settings can't be read.
	Folders(dir string) (root, installDir string)
}

// DevServers restarts a project's preview after its checkout changed (src/preview).
type DevServers interface{ Start(project string) error }

// SyncState is where a sync chat is (src/chat/history.rs SyncState).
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

// SyncRecord is a chat session record (src/chat/history.rs SessionRecord), field for field.
type SyncRecord struct {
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

// Sync phases and record kinds (src/chat/history.rs).
const (
	PhaseWorking  = "working"
	PhaseChecking = "checking"
	PhaseCombined = "combined"
	PhaseEnded    = "ended"
	PhaseExpired  = "expired"

	KindSync = "sync"
)

func phaseTerminal(p string) bool { return p == PhaseCombined || p == PhaseEnded || p == PhaseExpired }

// SyncStore is the chat history (src/chat/history.rs) under the daemon's state dir.
type SyncStore interface {
	List(project string) []SyncRecord
	Get(project, id string) (SyncRecord, bool)
	Insert(project string, r SyncRecord) error
	// Update changes a record under the history write lock; found is false when it is gone.
	Update(project, id string, change func(*SyncRecord)) (r SyncRecord, found bool, err error)
	// Projects lists every project id with chat state (sync_chat project_ids).
	Projects() []string
}

// Chats is what the sync chat needs from the chat manager (src/chat ChatManager and
// src/chat/http.rs ensure_agent / acp_argv_for).
type Chats interface {
	// KnownProvider: provider has an ACP command (acp_argv_for(...).is_some()).
	KnownProvider(provider string) (bool, error)
	// EnsureAgent starts record's provider for chat in cwd (and its model), unless live.
	EnsureAgent(project, chat, cwd string, record SyncRecord) error
	SendMessageDisplayed(project, chat, prompt, shown string) error
	SendMessageHidden(project, chat, prompt string) error
	// RecordSyncStatus appends a UiChunk::SyncStatus{phase, text} to the transcript.
	RecordSyncStatus(project, chat, phase, text string)
	Cancel(project, chat string) error
	Forget(project, chat string)
	IsRunning(project, chat string) bool
	AnyRunning(project string) bool
	Generation(project, chat string) (uint64, bool)
}

// Deps is everything the full /api/changes surface needs. Nil seams degrade the way the Rust
// daemon does without them: no GitHub means nobody is signed in, no Chats means no agent runs.
type Deps struct {
	Projects   platform.Projects
	GitHub     GitHub
	Settings   Settings
	DevServers DevServers
	Events     *platform.EventBus
	// HintDismissed: the project dismissed the "protect main" hint (src/projects).
	HintDismissed func(project string) bool
	// StateDir is the daemon state folder (projects_dir/.orso): sync worktrees and logs.
	StateDir string
	Store    SyncStore
	Chats    Chats
	// Previews builds conflict previews; nil builds none (every side is unavailable).
	Previews *ConflictPreviews
}

// Service is the full changes module: routes plus the conflict and sync state they share.
type Service struct {
	Deps
	Conflicts *ConflictSessions

	updates sync.Mutex // conflict_updates: Get latest and pushes, one at a time

	protMu sync.Mutex
	prot   map[string]protAnswer // repo + " " + live branch → GitHub's last answer
}

type protAnswer struct {
	v  BranchProtection
	at time.Time
}

// protectionTTL is how long a known protection answer is reused. A var for tests.
var protectionTTL = 5 * time.Minute

// protection is MainProtection, remembered for protectionTTL once GitHub answered, so listing
// drafts doesn't ask GitHub every time. "Can't tell" is asked again next time.
func (s *Service) protection(repo, live string) BranchProtection {
	key := repo + " " + live
	s.protMu.Lock()
	a, ok := s.prot[key]
	s.protMu.Unlock()
	if ok && time.Since(a.at) < protectionTTL {
		return a.v
	}
	v := s.GitHub.MainProtection(repo, live)
	if v != ProtectionUnknown {
		s.protMu.Lock()
		if s.prot == nil {
			s.prot = map[string]protAnswer{}
		}
		s.prot[key] = protAnswer{v, time.Now()}
		s.protMu.Unlock()
	}
	return v
}
