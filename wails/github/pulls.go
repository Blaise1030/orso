package github

// Port of the pull request, review, deploy and assets-branch half of src/github/mod.rs: what
// the changes (publish), review and projects modules call.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	pageSize = 100
	maxPages = 100
	// How long Share preview waits for the branch protection lookup before giving up.
	protectionTimeout = 3 * time.Second
	// GitHub requests in flight at once while building the review inbox.
	inboxConcurrency = 4
	// ClosedPage is how many closed changes are listed at most (one page).
	ClosedPage = 30
	// TaskBranchPrefix: a pull request from one of these branches is a task even when the
	// project turned labelling off (prLabels: []).
	TaskBranchPrefix = "content/"
	// AssetsRefused: the account may not create or move the assets branch.
	AssetsRefused = "Couldn't upload images to this repository"
	// Review images kept in memory by repo@sha:path.
	rawFilesKept = 64

	markReadyMutation      = "mutation($id: ID!) { markPullRequestReadyForReview(input: { pullRequestId: $id }) { pullRequest { isDraft } } }"
	convertToDraftMutation = "mutation($id: ID!) { convertPullRequestToDraft(input: { pullRequestId: $id }) { pullRequest { isDraft } } }"
	notShared              = "This change hasn't been shared yet — share it first"
)

// GraphQL error types that mean the token may not do this (vs. a GitHub-side failure).
var permissionErrors = []string{"FORBIDDEN", "INSUFFICIENT_SCOPES", "UNAUTHORIZED"}

// MergeMethod is settings::MergeMethod (orso.json "mergeMethod").
type MergeMethod string

const (
	MergeSquash MergeMethod = "squash"
	MergeMerge  MergeMethod = "merge"
)

// BranchProtection is whether main has a protection rule.
type BranchProtection int

const (
	ProtectionUnknown BranchProtection = iota // the check failed, or we may not read it (403)
	Protected
	Unprotected
)

// PrState is where a pull request stands, as the preview browser bar shows it.
type PrState string

const (
	PrDraft            PrState = "draft"
	PrOpen             PrState = "open"
	PrChangesRequested PrState = "changes_requested" // a reviewer's latest decisive review asks for changes
	PrApproved         PrState = "approved"
	PrMerged           PrState = "merged"
	PrClosed           PrState = "closed"
)

// ChecksState: check runs on a head, aggregated (any failing, else any pending, else passing).
type ChecksState string

const (
	ChecksNone    ChecksState = "none"
	ChecksPending ChecksState = "pending"
	ChecksPassing ChecksState = "passing"
	ChecksFailing ChecksState = "failing"
)

// DeployState is whether the deploy that runs on a published commit has shipped.
type DeployState string

const (
	DeployUnknown  DeployState = "unknown" // no deploy check on the commit (yet)
	DeployBuilding DeployState = "building"
	DeployLive     DeployState = "live"
	DeployFailed   DeployState = "failed"
	DeployNotSetUp DeployState = "not_set_up" // every deploy check was skipped: no host is connected
)

// MyReviewState is the signed-in reviewer's standing on a pull request's current head.
type MyReviewState string

const (
	ReviewNew      MyReviewState = "new"
	ReviewSentBack MyReviewState = "sent_back"
	ReviewGreenlit MyReviewState = "greenlit"
)

// ReviewVerdict is how a review reads in a change's conversation.
type ReviewVerdict string

const (
	VerdictGreenlit  ReviewVerdict = "greenlit"
	VerdictSentBack  ReviewVerdict = "sent_back"
	VerdictCommented ReviewVerdict = "commented"
)

// ReviewerState: latest decisive review, else commented, else requested.
type ReviewerState string

const (
	ReviewerRequested ReviewerState = "requested"
	ReviewerCommented ReviewerState = "commented"
	ReviewerGreenlit  ReviewerState = "greenlit"
	ReviewerSentBack  ReviewerState = "sent_back"
	ReviewerDismissed ReviewerState = "dismissed"
)

// Decision is what a reviewer decides about a change (JSON "greenlight" / "send_back").
type Decision string

const (
	Greenlight Decision = "greenlight"
	SendBack   Decision = "send_back"
)

// TaskPull is an open task PR in the project's own repository, as the Tasks list shows it.
type TaskPull struct {
	Number uint64 `json:"number"`
	Title  string `json:"title"`
	Branch string `json:"branch"` // the head branch
	Draft  bool   `json:"draft"`
	URL    string `json:"url"`
}

// PrStatus is the GET /api/changes/{branch}/status payload for a branch with a pull request.
type PrStatus struct {
	Number         uint64      `json:"number"`
	URL            string      `json:"url"`
	State          PrState     `json:"state"`
	Checks         ChecksState `json:"checks"`
	PreviewURL     *string     `json:"previewUrl"`     // latest successful deployment of the head
	Mergeable      *bool       `json:"mergeable"`      // null until GitHub has computed it
	MergeableState *string     `json:"mergeableState"` // clean, dirty, blocked, behind, …
	UpToDate       bool        `json:"upToDate"`       // the local branch tip is the PR head
	SentBack       *SentBack   `json:"sentBack"`       // set while changes_requested
	HeadSHA        string      `json:"-"`              // server-side only
}

// SentBack is a reviewer's request for changes: who, and what they wrote.
type SentBack struct {
	Reviewer string `json:"reviewer"`
	Comment  string `json:"comment"`
}

// PrRef is a pull request's state, head commit and title.
type PrRef struct {
	State   PrState
	HeadSHA string
	Title   string
}

// PublishResult is MergePR's result: the change's pull request, now merged.
type PublishResult struct {
	Number uint64  `json:"number"`
	URL    string  `json:"url"`
	State  PrState `json:"state"`
	// The commit the merge produced on the base branch (the deploy runs on it); nil when
	// GitHub's answer had none.
	MergeSHA *string `json:"mergeSha"`
	// Squash was asked for but the repository doesn't allow it: merged with a merge commit.
	SquashUnavailable bool `json:"squashUnavailable"`
}

// AssetsCleanup is what CleanReviewAssets did; the zero value is "nothing".
type AssetsCleanup struct {
	Removed       []uint64 // these pull requests' images were removed in one commit
	DeletedBranch bool     // no kept pull request had images left: the branch is gone
}

// ReviewItem is one change in the review inbox.
type ReviewItem struct {
	Number       uint64        `json:"number"`
	Title        string        `json:"title"`
	Author       string        `json:"author"`
	URL          string        `json:"url"`
	UpdatedAt    string        `json:"updatedAt"`
	HeadSHA      string        `json:"headSha"`
	Checks       ChecksState   `json:"checks"`
	ChecksPassed uint64        `json:"checksPassed"` // success, neutral or skipped, of checksTotal
	ChecksTotal  uint64        `json:"checksTotal"`
	MyState      MyReviewState `json:"myState"`
	Mine         bool          `json:"mine"` // me opened it: GitHub takes no decision from its author
	Labels       []ReviewLabel `json:"labels"`
	CreatedAt    string        `json:"createdAt"`
	Comments     uint64        `json:"comments"` // best effort: 0 when GitHub couldn't say
	State        string        `json:"state"`    // open, closed or merged
	Draft        bool          `json:"draft"`
}

// ClosedReviews: labelled closed or merged changes, newest first; More after a full page.
type ClosedReviews struct {
	Reviews []ReviewItem `json:"reviews"`
	More    bool         `json:"more"`
}

// ReviewDetail is a single change opened for review.
type ReviewDetail struct {
	ReviewItem
	Description *string  `json:"description"`
	Open        bool     `json:"open"`
	Draft       bool     `json:"draft"`
	Merged      bool     `json:"merged"`
	LabelNames  []string `json:"-"` // server-side gating
	Branch      string   `json:"-"` // server-side gating: an orso task branch counts unlabelled
}

// ReviewLabel is a label with its GitHub colour (hex, no #).
type ReviewLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// PushedCommit is one pushed commit: short sha and the first line of its message.
type PushedCommit struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Author  string `json:"author"`
}

// TimelineItem is an entry of a change's conversation, tagged by Kind: comment, review, push
// (consecutive commits) or state (closed / merged).
type TimelineItem struct {
	Kind      string
	ID        uint64  // comment
	Author    string  // comment, review
	AvatarURL *string // comment, review; omitted when nil
	At        string
	Body      *string // comment (always set), review (null when empty)
	URL       *string // comment (always set), review (omitted when nil)
	Verdict   ReviewVerdict
	Commits   []PushedCommit // push
	State     string         // state
}

func (t TimelineItem) MarshalJSON() ([]byte, error) {
	switch t.Kind {
	case "comment":
		return json.Marshal(struct {
			Kind      string  `json:"kind"`
			ID        uint64  `json:"id"`
			Author    string  `json:"author"`
			AvatarURL *string `json:"avatarUrl,omitempty"`
			At        string  `json:"at"`
			Body      string  `json:"body"`
			URL       string  `json:"url"`
		}{t.Kind, t.ID, t.Author, t.AvatarURL, t.At, deref(t.Body), deref(t.URL)})
	case "review":
		return json.Marshal(struct {
			Kind      string        `json:"kind"`
			Author    string        `json:"author"`
			AvatarURL *string       `json:"avatarUrl,omitempty"`
			At        string        `json:"at"`
			Verdict   ReviewVerdict `json:"verdict"`
			Body      *string       `json:"body"`
			URL       *string       `json:"url,omitempty"`
		}{t.Kind, t.Author, t.AvatarURL, t.At, t.Verdict, t.Body, t.URL})
	case "push":
		return json.Marshal(struct {
			Kind    string         `json:"kind"`
			At      string         `json:"at"`
			Commits []PushedCommit `json:"commits"`
		}{t.Kind, t.At, t.Commits})
	}
	return json.Marshal(struct {
		Kind  string `json:"kind"`
		At    string `json:"at"`
		State string `json:"state"`
	}{t.Kind, t.At, t.State})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// CheckItem is one check run on the change's head.
type CheckItem struct {
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	URL        *string `json:"url"`
}

type Reviewer struct {
	Login string        `json:"login"`
	State ReviewerState `json:"state"`
}

// Conversation is GET /api/projects/{id}/reviews/{n}/conversation.
type Conversation struct {
	Items     []TimelineItem `json:"items"`
	Checks    []CheckItem    `json:"checks"`
	Reviewers []Reviewer     `json:"reviewers"`
}

// ReviewInbox is the review inbox plus every open pull request's number, labelled or not.
type ReviewInbox struct {
	Reviews []ReviewItem
	Open    []uint64
}

// BranchFile is one file CommitFilesToBranch writes.
type BranchFile struct {
	Path string
	Data []byte
}

// --- GitHub's wire shapes -------------------------------------------------------------------

type apiLogin struct {
	Login     string  `json:"login"`
	AvatarURL *string `json:"avatar_url"`
}

type apiLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type apiPullHead struct {
	SHA  string `json:"sha"`
	Ref  string `json:"ref"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"` // null when the fork was deleted
}

// apiPullFull is ApiPull with every field the review / status code reads.
type apiPullFull struct {
	Number             uint64       `json:"number"`
	NodeID             string       `json:"node_id"`
	HTMLURL            string       `json:"html_url"`
	Title              string       `json:"title"`
	Draft              bool         `json:"draft"`
	State              *string      `json:"state"`
	MergedAt           *string      `json:"merged_at"`
	Mergeable          *bool        `json:"mergeable"`
	MergeableState     *string      `json:"mergeable_state"`
	Head               *apiPullHead `json:"head"`
	Labels             []apiLabel   `json:"labels"`
	User               *apiLogin    `json:"user"` // null when the author's account was deleted
	UpdatedAt          string       `json:"updated_at"`
	Body               *string      `json:"body"`
	ClosedAt           *string      `json:"closed_at"`
	CreatedAt          string       `json:"created_at"`
	RequestedReviewers []apiLogin   `json:"requested_reviewers"`
}

func (p apiPullFull) headSHA() string {
	if p.Head == nil {
		return ""
	}
	return p.Head.SHA
}

func (p apiPullFull) stateIs(s string) bool { return p.State != nil && *p.State == s }

type apiReview struct {
	User        *apiLogin `json:"user"`
	HTMLURL     *string   `json:"html_url"`
	State       string    `json:"state"`
	CommitID    string    `json:"commit_id"`
	Body        *string   `json:"body"`
	SubmittedAt *string   `json:"submitted_at"` // unset while pending
}

func (r apiReview) login() string {
	if r.User == nil {
		return ""
	}
	return r.User.Login
}

type apiIssueComment struct {
	ID        uint64    `json:"id"`
	User      *apiLogin `json:"user"`
	CreatedAt string    `json:"created_at"`
	Body      *string   `json:"body"`
	HTMLURL   string    `json:"html_url"`
}

type apiCommitPerson struct {
	Name string `json:"name"`
	Date string `json:"date"`
}

type apiPullCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message   string           `json:"message"`
		Author    *apiCommitPerson `json:"author"`
		Committer *apiCommitPerson `json:"committer"`
	} `json:"commit"`
	Author *apiLogin `json:"author"` // the GitHub account, when the email maps to one
}

type apiCheckRun struct {
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	HTMLURL    *string `json:"html_url"`
}

type apiCheckRuns struct {
	CheckRuns []apiCheckRun `json:"check_runs"`
}

type apiDeployment struct {
	ID  uint64 `json:"id"`
	SHA string `json:"sha"`
}

type apiDeploymentStatus struct {
	State          string  `json:"state"`
	EnvironmentURL *string `json:"environment_url"`
}

type apiSHA struct {
	SHA string `json:"sha"`
}

type apiRef struct {
	Object apiSHA `json:"object"`
}

type apiGitCommit struct {
	Tree apiSHA `json:"tree"`
}

type apiGraphql struct {
	Data *struct {
		MarkReady      *apiDraftPayload `json:"markPullRequestReadyForReview"`
		ConvertToDraft *apiDraftPayload `json:"convertPullRequestToDraft"`
	} `json:"data"`
	Errors []struct {
		Type    *string `json:"type"`
		Message string  `json:"message"`
	} `json:"errors"`
}

type apiDraftPayload struct {
	PullRequest *struct {
		IsDraft bool `json:"isDraft"`
	} `json:"pullRequest"`
}

// --- pure helpers ---------------------------------------------------------------------------

func passed(r apiCheckRun) bool {
	if r.Status != "completed" || r.Conclusion == nil {
		return false
	}
	switch *r.Conclusion {
	case "success", "neutral", "skipped":
		return true
	}
	return false
}

func failed(r apiCheckRun) bool { return r.Status == "completed" && !passed(r) }

func aggregateChecks(runs []apiCheckRun) ChecksState {
	if len(runs) == 0 {
		return ChecksNone
	}
	pending := false
	for _, r := range runs {
		if failed(r) {
			return ChecksFailing
		}
		pending = pending || r.Status != "completed"
	}
	if pending {
		return ChecksPending
	}
	return ChecksPassing
}

// isDeployCheck: Pages names its own "pages build and deployment"; deploy workflows are named
// for it ("deploy", "Deploy Cloudflare Workers", …).
func isDeployCheck(name string) bool {
	name = strings.ToLower(name)
	for _, w := range []string{"deploy", "pages", "publish", "release"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// deployStateOf: a failing deploy wins over one still running; non-deploy checks are ignored;
// no deploy check at all stays unknown. A skipped check deployed nothing: beside one that passed
// it doesn't matter, but when all were skipped the site isn't set up to deploy.
func deployStateOf(runs []apiCheckRun) DeployState {
	var deploys []apiCheckRun
	for _, r := range runs {
		if isDeployCheck(r.Name) {
			deploys = append(deploys, r)
		}
	}
	if len(deploys) == 0 {
		return DeployUnknown
	}
	building, skipped := false, true
	for _, r := range deploys {
		if failed(r) {
			return DeployFailed
		}
		building = building || r.Status != "completed"
		skipped = skipped && r.Conclusion != nil && *r.Conclusion == "skipped"
	}
	switch {
	case building:
		return DeployBuilding
	case skipped:
		return DeployNotSetUp
	}
	return DeployLive
}

func decisive(state string) bool {
	return state == "APPROVED" || state == "CHANGES_REQUESTED" || state == "DISMISSED"
}

// latestDecisions: each reviewer's latest decisive review (reviews arrive oldest first), as
// indexes into reviews.
func latestDecisions(reviews []apiReview) []int {
	var latest []int
	for i, r := range reviews {
		if !decisive(r.State) {
			continue
		}
		found := false
		for j, e := range latest {
			if reviews[e].login() == r.login() {
				latest[j], found = i, true
				break
			}
		}
		if !found {
			latest = append(latest, i)
		}
	}
	return latest
}

// prState: merged / closed win; then draft; then approved when the reviewers' latest decisive
// reviews leave an approval and no change request.
func prState(draft, closed, merged bool, reviews []apiReview) PrState {
	switch {
	case merged:
		return PrMerged
	case closed:
		return PrClosed
	case draft:
		return PrDraft
	}
	approved := false
	for _, i := range latestDecisions(reviews) {
		switch reviews[i].State {
		case "CHANGES_REQUESTED":
			return PrChangesRequested
		case "APPROVED":
			approved = true
		}
	}
	if approved {
		return PrApproved
	}
	return PrOpen
}

// sentBack is the newest outstanding change request, with its comment.
func sentBack(reviews []apiReview) *SentBack {
	newest := -1
	for _, i := range latestDecisions(reviews) {
		if reviews[i].State == "CHANGES_REQUESTED" && i > newest {
			newest = i
		}
	}
	if newest < 0 {
		return nil
	}
	r := reviews[newest]
	return &SentBack{Reviewer: r.login(), Comment: deref(r.Body)}
}

// myReviewState: me's latest decisive review on headSHA.
func myReviewState(reviews []apiReview, me, headSHA string) MyReviewState {
	for i := len(reviews) - 1; i >= 0; i-- {
		r := reviews[i]
		if r.User != nil && strings.EqualFold(r.User.Login, me) && r.CommitID == headSHA && decisive(r.State) {
			switch r.State {
			case "APPROVED":
				return ReviewGreenlit
			case "CHANGES_REQUESTED":
				return ReviewSentBack
			}
			return ReviewNew
		}
	}
	return ReviewNew
}

// isHTTPURL: only http:// and https:// URLs may become links (a deployment's environment_url is
// whatever the workflow wrote, e.g. javascript:).
func isHTTPURL(u string) bool {
	lower := strings.ToLower(u[:min(8, len(u))])
	return strings.HasPrefix(lower, "http://") && len(u) > 7 || strings.HasPrefix(lower, "https://") && len(u) > 8
}

func httpURL(u *string) *string {
	if u == nil || !isHTTPURL(*u) {
		return nil
	}
	return u
}

// productionURLFromPreview: Workers preview hosts are {alias}-{worker}.{account}.workers.dev;
// strip the alias using the worker name.
func productionURLFromPreview(preview, worker string) (string, bool) {
	if worker == "" || !isHTTPURL(preview) {
		return "", false
	}
	scheme, rest, ok := strings.Cut(preview, "://")
	if !ok {
		return "", false
	}
	host, _, _ := strings.Cut(rest, "/")
	idx := strings.LastIndex(host, "-"+worker+".")
	if idx < 0 {
		return "", false
	}
	prod := host[idx+1:]
	if !strings.HasPrefix(prod, worker+".") {
		return "", false
	}
	return scheme + "://" + prod, true
}

// ProjectWorkerName is the project's Cloudflare worker name: wrangler.toml at the repo root,
// else in the site folder (siteDir is settings::load(project).site_dir(project)).
func ProjectWorkerName(project string, siteDir func(project string) (string, error)) (string, bool) {
	if n, ok := WorkerNameFromWrangler(project); ok {
		return n, true
	}
	if siteDir == nil {
		return "", false
	}
	site, err := siteDir(project)
	if err != nil {
		return "", false
	}
	return WorkerNameFromWrangler(site)
}

// WorkerNameFromWrangler is name = "..." from dir/wrangler.toml, when present.
func WorkerNameFromWrangler(dir string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "wrangler.toml"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		rest, ok := strings.CutPrefix(t, "name")
		if !ok {
			continue
		}
		rest, ok = strings.CutPrefix(strings.TrimLeft(rest, " \t"), "=")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if rest == "" || (rest[0] != '"' && rest[0] != '\'') {
			return "", false // Rust's `?` gives up on the first unquoted name
		}
		q := rest[:1]
		inner, _, _ := strings.Cut(strings.TrimLeft(rest, q), q)
		if inner != "" {
			return inner, true
		}
	}
	return "", false
}

func isTaskPull(p apiPullFull, labels []string) bool {
	for _, l := range p.Labels {
		for _, w := range labels {
			if strings.EqualFold(w, l.Name) {
				return true
			}
		}
	}
	return p.Head != nil && strings.HasPrefix(p.Head.Ref, TaskBranchPrefix)
}

func loginOr(u *apiLogin, fallback string) string {
	if u == nil {
		return fallback
	}
	return u.Login
}

func avatar(u *apiLogin) *string {
	if u == nil {
		return nil
	}
	return httpURL(u.AvatarURL)
}

// timeline: comments, reviews, pushes and the close/merge, oldest first, consecutive commits
// grouped into one push dated by its latest commit. Pending and empty comment-only reviews
// are left out. closedAt "" means not closed.
func timeline(comments []apiIssueComment, reviews []apiReview, commits []apiPullCommit, closedAt string, merged bool) []TimelineItem {
	var raw []TimelineItem
	for _, c := range comments {
		url := c.HTMLURL
		raw = append(raw, TimelineItem{Kind: "comment", ID: c.ID, Author: loginOr(c.User, "ghost"), AvatarURL: avatar(c.User), At: c.CreatedAt, Body: ptr(deref(c.Body)), URL: &url})
	}
	for _, r := range reviews {
		if r.SubmittedAt == nil {
			continue
		}
		var body *string
		if r.Body != nil && strings.TrimSpace(*r.Body) != "" {
			body = r.Body
		}
		var verdict ReviewVerdict
		switch {
		case r.State == "APPROVED":
			verdict = VerdictGreenlit
		case r.State == "CHANGES_REQUESTED":
			verdict = VerdictSentBack
		case r.State == "COMMENTED" && body != nil:
			verdict = VerdictCommented
		default:
			continue
		}
		raw = append(raw, TimelineItem{Kind: "review", Author: loginOr(r.User, "ghost"), AvatarURL: avatar(r.User), At: *r.SubmittedAt, Verdict: verdict, Body: body, URL: httpURL(r.HTMLURL)})
	}
	for _, c := range commits {
		person := c.Commit.Committer
		if person == nil {
			person = c.Commit.Author
		}
		at := ""
		if person != nil {
			at = person.Date
		}
		// The GitHub account, else the name git recorded.
		author := ""
		if c.Author != nil {
			author = c.Author.Login
		} else if p := c.Commit.Author; p != nil {
			author = p.Name
		} else if p := c.Commit.Committer; p != nil {
			author = p.Name
		}
		sha := []rune(c.SHA)
		msg, _, _ := strings.Cut(c.Commit.Message, "\n")
		msg = strings.TrimSuffix(msg, "\r")
		raw = append(raw, TimelineItem{Kind: "push", At: at, Commits: []PushedCommit{{SHA: string(sha[:min(7, len(sha))]), Message: msg, Author: author}}})
	}
	if closedAt != "" {
		state := "closed"
		if merged {
			state = "merged"
		}
		raw = append(raw, TimelineItem{Kind: "state", At: closedAt, State: state})
	}
	// ISO 8601 UTC timestamps sort as strings; stable, so ties keep their order.
	sort.SliceStable(raw, func(i, j int) bool { return raw[i].At < raw[j].At })
	items := []TimelineItem{}
	for _, it := range raw {
		if n := len(items); n > 0 && items[n-1].Kind == "push" && it.Kind == "push" {
			items[n-1].Commits = append(items[n-1].Commits, it.Commits...)
			items[n-1].At = it.At
			continue
		}
		items = append(items, it)
	}
	return items
}

// reviewers: each reviewer's latest standing; requested ones who haven't answered come last.
func reviewers(reviews []apiReview, requested []apiLogin) []Reviewer {
	out := []Reviewer{}
	find := func(login string) int {
		for i, o := range out {
			if strings.EqualFold(o.Login, login) {
				return i
			}
		}
		return -1
	}
	for _, r := range reviews {
		if r.SubmittedAt == nil || r.User == nil {
			continue
		}
		var st ReviewerState
		switch r.State {
		case "APPROVED":
			st = ReviewerGreenlit
		case "CHANGES_REQUESTED":
			st = ReviewerSentBack
		case "DISMISSED":
			st = ReviewerDismissed
		case "COMMENTED":
			st = ReviewerCommented
		default:
			continue
		}
		switch i := find(r.User.Login); {
		case i < 0:
			out = append(out, Reviewer{Login: r.User.Login, State: st})
		case st != ReviewerCommented: // a comment doesn't undo an earlier decision
			out[i].State = st
		}
	}
	for _, r := range requested {
		if find(r.Login) < 0 {
			out = append(out, Reviewer{Login: r.Login, State: ReviewerRequested})
		}
	}
	return out
}

func withComments(items []ReviewItem, counts map[uint64]uint64) []ReviewItem {
	for i := range items {
		items[i].Comments = counts[items[i].Number]
	}
	return items
}

// graphqlURL: https://api.github.com → /graphql; GHE https://host/api/v3 → https://host/api/graphql.
func graphqlURL(api string) string {
	if host, ok := strings.CutSuffix(api, "/api/v3"); ok {
		return host + "/api/graphql"
	}
	return api + "/graphql"
}

// publishRefused: permission refusals ask an owner, merge refusals (merge_refused) say GitHub's
// reason (or suggest getting latest without one), anything else offers a retry.
func publishRefused(status int, body []byte) error {
	switch status {
	case http.StatusForbidden:
		return platform.Sandbox("Ask an owner to add you to this site, then try again.")
	case http.StatusMethodNotAllowed, http.StatusConflict, http.StatusUnprocessableEntity:
		var v struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &v)
		msg := "Couldn't publish. Get latest, then try again."
		if m := strings.TrimSpace(v.Message); m != "" {
			msg = "Couldn't publish. GitHub says: " + firstRunes(m, 300)
		}
		return platform.Conflict(msg).WithReason("merge_refused")
	}
	return publishFailed()
}

func publishFailed() error { return githubErr("Couldn't publish. Try again in a moment.") }

// mergeMethodRefused: a 405 whose message names the method. A 405 is also how GitHub says a
// pull request isn't mergeable, so the status alone can't tell the two apart.
func mergeMethodRefused(status int, body []byte) bool {
	if status != http.StatusMethodNotAllowed {
		return false
	}
	var v struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &v)
	m := strings.ToLower(v.Message)
	return strings.Contains(m, "not allowed") && (strings.Contains(m, "squash") || strings.Contains(m, "merge method"))
}

// assetsWriteError: a refused write to the assets branch (403, 404, 422) is assets_refused, so
// the reviewer is offered to send without images.
func assetsWriteError(status int, body []byte) error {
	switch status {
	case http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity:
		return platform.Sandbox(AssetsRefused).WithReason("assets_refused")
	}
	return githubError(status, body)
}

// --- Auth methods ---------------------------------------------------------------------------

// ghAPIError is the error for a failed `gh api`: GitHub's status (from stderr) maps like a
// direct response; a logged-out gh drops the cached login.
func (a *Auth) ghAPIError(out ghOutput) error {
	if out.loggedOut() {
		a.dropCLI()
		return NotSignedIn()
	}
	if status, ok := ghHTTPStatus(out.stderr); ok {
		return githubError(status, out.stdout)
	}
	return githubErr("GitHub CLI: " + firstRunes(out.stderr, 300))
}

// getAll is every item of a paginated list endpoint (path has no query; extra is "k=v&" pairs
// or ""): pages of pageSize until a short one, at most maxPages.
func getAll[P, T any](a *Auth, path, extra string, items func(P) []T) ([]T, error) {
	all := []T{}
	for page := 1; page <= maxPages; page++ {
		var p P
		if err := a.getJSON(fmt.Sprintf("%s?%sper_page=%d&page=%d", path, extra, pageSize, page), &p); err != nil {
			return nil, err
		}
		batch := items(p)
		all = append(all, batch...)
		if len(batch) < pageSize {
			break
		}
	}
	return all, nil
}

func same[T any](v T) T { return v }

func (a *Auth) checkRuns(repo, sha string) ([]apiCheckRun, error) {
	return getAll(a, fmt.Sprintf("/repos/%s/commits/%s/check-runs", repo, sha), "", func(p apiCheckRuns) []apiCheckRun { return p.CheckRuns })
}

func (a *Auth) reviews(repo string, number uint64) ([]apiReview, error) {
	return getAll(a, fmt.Sprintf("/repos/%s/pulls/%d/reviews", repo, number), "", same[[]apiReview])
}

func ownerOf(repo string) (string, error) {
	owner, _, ok := strings.Cut(repo, "/")
	if !ok {
		return "", platform.BadReq(fmt.Sprintf("not a GitHub repository: %q", repo))
	}
	return owner, nil
}

// ClosePR closes headBranch's open pull request without merging; its number, or 0 when it has
// no open one.
func (a *Auth) ClosePR(repo, headBranch string) (uint64, error) {
	pull, err := a.FindPR(repo, headBranch)
	if err != nil || pull == nil {
		return 0, err
	}
	status, _, err := a.apiRaw(http.MethodPatch, fmt.Sprintf("/repos/%s/pulls/%d", repo, pull.Number), map[string]string{"state": "closed"})
	if err != nil {
		return 0, err
	}
	if status == http.StatusForbidden || status == http.StatusNotFound {
		return 0, platform.Sandbox("You don't have permission to close this change's pull request")
	}
	if !success(status) {
		return 0, githubErr(fmt.Sprintf("GitHub couldn't close the pull request (%s)", statusText(status)))
	}
	return pull.Number, nil
}

// CreateDraftPR opens a draft pull request from headBranch into base (the project's default
// branch, platform.DefaultBranch), tagged with labels.
func (a *Auth) CreateDraftPR(repo, headBranch, base, title, body string, labels []string) (*PullRequest, error) {
	var p apiPull
	if err := a.apiJSON(http.MethodPost, "/repos/"+repo+"/pulls", map[string]any{
		"title": title, "head": headBranch, "base": base, "draft": true, "body": body,
	}, &p); err != nil {
		return nil, err
	}
	// Tag it so reviewers can filter orso's PRs; GitHub creates a label on first use. Best
	// effort: a refused label must not fail sharing the change.
	if len(labels) > 0 {
		_, _, _ = a.apiRaw(http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/labels", repo, p.Number), map[string][]string{"labels": labels})
	}
	return &PullRequest{Number: p.Number, HTMLURL: p.HTMLURL, Title: p.Title, Draft: p.Draft, NodeID: p.NodeID}, nil
}

// fallbackStatus is what a draft toggle reports when the status re-read fails or names
// another PR: the mutation is authoritative.
func fallbackStatus(pull *PullRequest, state PrState) *PrStatus {
	return &PrStatus{Number: pull.Number, URL: pull.HTMLURL, State: state, Checks: ChecksNone}
}

// MarkReadyForReview marks headBranch's open draft PR ready (GraphQL, by node id; a ready PR
// is left as is), then its status. REST can lag the GraphQL write, so it never says draft.
func (a *Auth) MarkReadyForReview(repo, headBranch string) (*PrStatus, error) {
	pull, err := a.FindPR(repo, headBranch)
	if err != nil {
		return nil, err
	}
	if pull == nil {
		return nil, platform.Enoent(notShared)
	}
	if pull.Draft {
		if err := a.setPRDraft(pull.NodeID, false); err != nil {
			return nil, err
		}
	}
	st, err := a.PRStatus(repo, headBranch)
	if err != nil || st == nil || st.Number != pull.Number {
		st = fallbackStatus(pull, PrOpen)
	}
	if st.State == PrDraft {
		st.State = PrOpen
	}
	return st, nil
}

// ConvertToDraft puts headBranch's open PR back to draft, only while it waits for a
// greenlight; a draft is left as is.
func (a *Auth) ConvertToDraft(repo, headBranch string) (*PrStatus, error) {
	pull, err := a.FindPR(repo, headBranch)
	if err != nil {
		return nil, err
	}
	if pull == nil {
		return nil, platform.Enoent(notShared)
	}
	if !pull.Draft {
		// Prefer the review-aware state; if GitHub won't say (e.g. reviews 404), treat as open.
		state := PrOpen
		got, err := a.pullAndState(repo, headBranch)
		switch {
		case err == nil && got == nil:
			return nil, platform.Enoent(notShared)
		case err == nil:
			state = got.state
		}
		switch state {
		case PrOpen:
			if err := a.setPRDraft(pull.NodeID, true); err != nil {
				return nil, err
			}
		case PrDraft:
		default:
			return nil, platform.BadReq("Only a change waiting for a greenlight can go back to draft")
		}
	}
	st, err := a.PRStatus(repo, headBranch)
	if err != nil || st == nil || st.Number != pull.Number {
		st = fallbackStatus(pull, PrDraft)
	}
	if st.State == PrOpen {
		st.State = PrDraft
	}
	return st, nil
}

// setPRDraft runs convertPullRequestToDraft (toDraft) or markPullRequestReadyForReview; the
// response must report isDraft == toDraft.
func (a *Auth) setPRDraft(nodeID string, toDraft bool) error {
	query, what, permission := markReadyMutation, "GitHub couldn't send this change for a greenlight", "You don't have permission to send this change for a greenlight"
	if toDraft {
		query, what, permission = convertToDraftMutation, "GitHub couldn't put this change back in draft", "You don't have permission to put this change back in draft"
	}
	if nodeID == "" {
		return githubErr(what + ": no GitHub id for it")
	}
	payload, _ := json.Marshal(map[string]any{"query": query, "variables": map[string]string{"id": nodeID}})
	var status int
	var body []byte
	token, err := a.Token()
	if err != nil {
		return err
	}
	if token != "" {
		post := func(token string) error {
			req, err := http.NewRequest(http.MethodPost, graphqlURL(a.api()), strings.NewReader(string(payload)))
			if err != nil {
				return unreachable(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			res, err := a.do(req)
			if err != nil {
				return err
			}
			if body, err = readBody(res); err != nil {
				return err
			}
			status = res.StatusCode
			if status == http.StatusUnauthorized {
				a.SignOutIfToken(token)
				return platform.Unauth(sessionExpired)
			}
			return nil
		}
		err := post(token)
		if newer, ok := a.newerToken(token, err); ok {
			err = post(newer)
		}
		if err != nil {
			return err
		}
	} else {
		if a.cliState().user == nil {
			return NotSignedIn()
		}
		out, fail := a.runGh([]string{"api", "--method", "POST", "graphql", "--input", "-"}, 30*time.Second, payload)
		if fail != nil {
			return fail.err.WithStatus(502)
		}
		// Rust goes through gh_api, which fails any non-zero exit before looking further.
		if out.code != 0 {
			return a.ghAPIError(out)
		}
		status, body = http.StatusOK, out.stdout
	}
	// GraphQL names no repository path: drop every cached GET.
	a.cache.clear()
	if status == http.StatusForbidden {
		return platform.Sandbox(permission)
	}
	if !success(status) {
		return githubErr(fmt.Sprintf("%s: GitHub returned %s: %s", what, statusText(status), firstRunes(string(body), 300)))
	}
	var g apiGraphql
	if json.Unmarshal(body, &g) != nil {
		return githubErr(what + ": unexpected response from GitHub")
	}
	if len(g.Errors) > 0 {
		e := g.Errors[0]
		msg := firstRunes(e.Message, 300)
		for _, k := range permissionErrors {
			if e.Type != nil && *e.Type == k {
				return platform.Sandbox(permission + ": " + msg)
			}
		}
		return githubErr(what + ": " + msg)
	}
	var p *apiDraftPayload
	if g.Data != nil {
		p = g.Data.MarkReady
		if p == nil {
			p = g.Data.ConvertToDraft
		}
	}
	switch {
	case p == nil || p.PullRequest == nil:
		return githubErr(what + ": unexpected response from GitHub")
	case p.PullRequest.IsDraft == toDraft:
		return nil
	case toDraft:
		return githubErr(what + ": it is still ready")
	}
	return githubErr(what + ": it is still a draft")
}

// MergePR merges headBranch's open pull request into main (Publish), or says why it could not
// in words a writer can act on. A squash is titled like GitHub's own; when the repository
// doesn't allow squash it is retried once as a merge commit (SquashUnavailable).
func (a *Auth) MergePR(repo, headBranch string, method MergeMethod) (*PublishResult, error) {
	pull, err := a.FindPR(repo, headBranch)
	if err != nil {
		return nil, err
	}
	if pull == nil {
		return nil, platform.Enoent("Couldn't publish. Share the draft first, then try again.")
	}
	// A reviewer's send-back holds the change even when GitHub would merge it. Drafts have no
	// reviews that count; publish readies them first.
	if !pull.Draft {
		got, err := a.pullAndState(repo, headBranch)
		if err != nil {
			return nil, err
		}
		if got != nil && got.state == PrChangesRequested {
			return nil, platform.Conflict("A reviewer sent this change back.")
		}
	}
	path := fmt.Sprintf("/repos/%s/pulls/%d/merge", repo, pull.Number)
	request := map[string]string{"merge_method": string(method)}
	if method == MergeSquash {
		request["commit_title"] = fmt.Sprintf("%s (#%d)", pull.Title, pull.Number)
	}
	status, body, err := a.apiRaw(http.MethodPut, path, request)
	if err != nil {
		return nil, err
	}
	squashUnavailable := method == MergeSquash && mergeMethodRefused(status, body)
	if squashUnavailable {
		if status, body, err = a.apiRaw(http.MethodPut, path, map[string]string{"merge_method": string(MergeMerge)}); err != nil {
			return nil, err
		}
	}
	if !success(status) {
		return nil, publishRefused(status, body)
	}
	var merged struct {
		Merged bool    `json:"merged"`
		SHA    *string `json:"sha"`
	}
	if json.Unmarshal(body, &merged) != nil || !merged.Merged {
		return nil, publishFailed()
	}
	return &PublishResult{Number: pull.Number, URL: pull.HTMLURL, State: PrMerged, MergeSHA: merged.SHA, SquashUnavailable: squashUnavailable}, nil
}

type pullState struct {
	pull     apiPullFull
	state    PrState
	sentBack *SentBack
}

// pullAndState is the newest pull request for headBranch in any state, its reviews folded in.
func (a *Auth) pullAndState(repo, headBranch string) (*pullState, error) {
	owner, err := ownerOf(repo)
	if err != nil {
		return nil, err
	}
	// Any state: a merged or closed PR still describes the change.
	var pulls []apiPullFull
	if err := a.getJSON(fmt.Sprintf("/repos/%s/pulls?head=%s:%s&state=all&sort=created&direction=desc", repo, urlencode(owner), urlencode(headBranch)), &pulls); err != nil {
		return nil, err
	}
	if len(pulls) == 0 {
		return nil, nil
	}
	p := pulls[0]
	closed, merged := p.stateIs("closed"), p.MergedAt != nil
	// Reviews only matter for an open, ready PR.
	var reviews []apiReview
	if !p.Draft && !closed {
		if reviews, err = a.reviews(repo, p.Number); err != nil {
			return nil, err
		}
	}
	st := prState(p.Draft, closed, merged, reviews)
	out := &pullState{pull: p, state: st}
	if st == PrChangesRequested {
		out.sentBack = sentBack(reviews)
	}
	return out, nil
}

// PRStatus is the PR state, checks and preview URL for headBranch; nil without a PR.
func (a *Auth) PRStatus(repo, headBranch string) (*PrStatus, error) {
	got, err := a.pullAndState(repo, headBranch)
	if err != nil || got == nil {
		return nil, err
	}
	sha := got.pull.headSHA()
	st := &PrStatus{Number: got.pull.Number, URL: got.pull.HTMLURL, State: got.state, Checks: ChecksNone,
		Mergeable: got.pull.Mergeable, MergeableState: got.pull.MergeableState, SentBack: got.sentBack, HeadSHA: sha}
	if sha != "" {
		// Best effort past the PR itself: a failing checks or deployments call only blanks it.
		var wg sync.WaitGroup
		wg.Go(func() {
			if runs, err := a.checkRuns(repo, sha); err == nil {
				st.Checks = aggregateChecks(runs)
			}
		})
		wg.Go(func() {
			if u, err := a.PreviewURL(repo, sha); err == nil && u != "" {
				st.PreviewURL = &u
			}
		})
		wg.Wait()
	}
	return st, nil
}

// PRRef is just the state, head and title of headBranch's pull request; nil without one.
func (a *Auth) PRRef(repo, headBranch string) (*PrRef, error) {
	got, err := a.pullAndState(repo, headBranch)
	if err != nil || got == nil {
		return nil, err
	}
	return &PrRef{State: got.state, HeadSHA: got.pull.headSHA(), Title: got.pull.Title}, nil
}

// PRStates is PRRef of each branch, looked up concurrently. Best effort: an error or a lookup
// slower than perBranch yields nil for that branch, and answered is false.
//
// shortcut: a timed-out lookup keeps running in the background (bounded by the HTTP client's
// 30 s timeout) where Rust drops it; thread a context through getJSON if that ever matters.
func (a *Auth) PRStates(repo string, branches []string, perBranch time.Duration) (out []*PrRef, answered bool) {
	out = make([]*PrRef, len(branches))
	var missed atomic.Bool
	var wg sync.WaitGroup
	for i, b := range branches {
		wg.Go(func() {
			done := make(chan *PrRef, 1)
			go func() {
				r, err := a.PRRef(repo, b)
				if err != nil {
					r = nil
					missed.Store(true)
				}
				done <- r
			}()
			select {
			case out[i] = <-done:
			case <-time.After(perBranch):
				missed.Store(true)
			}
		})
	}
	wg.Wait()
	return out, !missed.Load()
}

// reviewItem is one inbox row for pull.
func (a *Auth) reviewItem(repo string, pull apiPullFull, me string) (ReviewItem, error) {
	sha := pull.headSHA()
	var reviews []apiReview
	var runs []apiCheckRun
	var rerr error
	var wg sync.WaitGroup
	wg.Go(func() { reviews, rerr = a.reviews(repo, pull.Number) })
	wg.Go(func() {
		if sha != "" {
			runs, _ = a.checkRuns(repo, sha)
		}
	})
	wg.Wait()
	if rerr != nil {
		return ReviewItem{}, rerr
	}
	var ok uint64
	for _, r := range runs {
		if passed(r) {
			ok++
		}
	}
	state := "open"
	if pull.MergedAt != nil {
		state = "merged"
	} else if pull.stateIs("closed") {
		state = "closed"
	}
	labels := make([]ReviewLabel, len(pull.Labels))
	for i, l := range pull.Labels {
		labels[i] = ReviewLabel{Name: l.Name, Color: l.Color}
	}
	return ReviewItem{
		Number: pull.Number, Title: pull.Title, Author: loginOr(pull.User, "ghost"), URL: pull.HTMLURL,
		UpdatedAt: pull.UpdatedAt, HeadSHA: sha, Checks: aggregateChecks(runs), ChecksPassed: ok,
		ChecksTotal: uint64(len(runs)), MyState: myReviewState(reviews, me, sha),
		Mine: pull.User != nil && strings.EqualFold(pull.User.Login, me), Labels: labels,
		CreatedAt: pull.CreatedAt, State: state, Draft: pull.Draft,
	}, nil
}

// reviewItems builds the rows inboxConcurrency at a time, in the listing's order; the first
// failure (in that order) fails them all.
func (a *Auth) reviewItems(repo string, pulls []apiPullFull, me string) ([]ReviewItem, error) {
	items := make([]ReviewItem, len(pulls))
	errs := make([]error, len(pulls))
	sem := make(chan struct{}, inboxConcurrency)
	var wg sync.WaitGroup
	for i, p := range pulls {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			items[i], errs[i] = a.reviewItem(repo, p, me)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (a *Auth) openPulls(repo string) ([]apiPullFull, error) {
	return getAll(a, "/repos/"+repo+"/pulls", "state=open&", same[[]apiPullFull])
}

// ReviewInbox lists open, non-draft pull requests that are tasks (labels, case-insensitive,
// or a task branch), me's own included (Mine), with me's standing and the head's checks.
func (a *Auth) ReviewInbox(repo string, labels []string, me string) (*ReviewInbox, error) {
	pulls, err := a.openPulls(repo)
	if err != nil {
		return nil, err
	}
	open := make([]uint64, len(pulls))
	var kept []apiPullFull
	for i, p := range pulls {
		open[i] = p.Number
		if !p.Draft && isTaskPull(p, labels) {
			kept = append(kept, p)
		}
	}
	items, err := a.reviewItems(repo, kept, me)
	if err != nil {
		return nil, err
	}
	return &ReviewInbox{Reviews: withComments(items, a.commentCounts(repo, false)), Open: open}, nil
}

// OpenTaskPulls: open task PRs, drafts included, from the repository itself (no forks) and not
// headed by the default branch live. One listing, nothing per PR.
func (a *Auth) OpenTaskPulls(repo string, labels []string, live string) ([]TaskPull, error) {
	pulls, err := a.openPulls(repo)
	if err != nil {
		return nil, err
	}
	out := []TaskPull{}
	for _, p := range pulls {
		if (p.State != nil && *p.State != "open") || p.MergedAt != nil || !isTaskPull(p, labels) || p.Head == nil {
			continue
		}
		h := p.Head
		if h.Repo == nil || !strings.EqualFold(h.Repo.FullName, repo) || h.Ref == "" || strings.EqualFold(h.Ref, live) {
			continue
		}
		out = append(out, TaskPull{Number: p.Number, Title: p.Title, Branch: h.Ref, Draft: p.Draft, URL: p.HTMLURL})
	}
	return out, nil
}

// ClosedReviews: the most recently updated closed or merged task PRs (one page), as rows.
func (a *Auth) ClosedReviews(repo string, labels []string, me string) (*ClosedReviews, error) {
	var pulls []apiPullFull
	if err := a.getJSON(fmt.Sprintf("/repos/%s/pulls?state=closed&sort=updated&direction=desc&per_page=%d", repo, ClosedPage), &pulls); err != nil {
		return nil, err
	}
	var kept []apiPullFull
	for _, p := range pulls {
		if isTaskPull(p, labels) {
			kept = append(kept, p)
		}
	}
	items, err := a.reviewItems(repo, kept, me)
	if err != nil {
		return nil, err
	}
	return &ClosedReviews{Reviews: withComments(items, a.commentCounts(repo, true)), More: len(pulls) >= ClosedPage}, nil
}

// commentCounts: conversation comments by number from the issues listing (best effort). Open
// ones are every page; closed ones the most recently updated page.
func (a *Auth) commentCounts(repo string, closed bool) map[uint64]uint64 {
	type issue struct {
		Number   uint64 `json:"number"`
		Comments uint64 `json:"comments"`
	}
	path := "/repos/" + repo + "/issues"
	var issues []issue
	var err error
	if closed {
		err = a.getJSON(path+"?state=closed&sort=updated&direction=desc&per_page=100", &issues)
	} else {
		issues, err = getAll(a, path, "state=open&", same[[]issue])
	}
	counts := map[uint64]uint64{}
	if err == nil {
		for _, i := range issues {
			counts[i.Number] = i.Comments
		}
	}
	return counts
}

// ReviewDetail is one pull request opened for review.
func (a *Auth) ReviewDetail(repo string, number uint64, me string) (*ReviewDetail, error) {
	var p apiPullFull
	if err := a.getJSON(fmt.Sprintf("/repos/%s/pulls/%d", repo, number), &p); err != nil {
		return nil, err
	}
	names := make([]string, len(p.Labels))
	for i, l := range p.Labels {
		names[i] = l.Name
	}
	branch := ""
	if p.Head != nil {
		branch = p.Head.Ref
	}
	item, err := a.reviewItem(repo, p, me)
	if err != nil {
		return nil, err
	}
	return &ReviewDetail{ReviewItem: item, Description: p.Body, Open: p.stateIs("open") && p.MergedAt == nil,
		Draft: p.Draft, Merged: p.MergedAt != nil, LabelNames: names, Branch: branch}, nil
}

// Conversation is change number's comments, reviews and pushes oldest first, its head's
// checks, and where each reviewer stands.
func (a *Auth) Conversation(repo string, number uint64) (*Conversation, error) {
	var p apiPullFull
	if err := a.getJSON(fmt.Sprintf("/repos/%s/pulls/%d", repo, number), &p); err != nil {
		return nil, err
	}
	sha := p.headSHA()
	var (
		comments            []apiIssueComment
		reviews             []apiReview
		commits             []apiPullCommit
		runs                []apiCheckRun
		cerr, rerr, commErr error
		wg                  sync.WaitGroup
	)
	wg.Go(func() {
		comments, cerr = getAll(a, fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number), "", same[[]apiIssueComment])
	})
	wg.Go(func() { reviews, rerr = a.reviews(repo, number) })
	wg.Go(func() {
		commits, commErr = getAll(a, fmt.Sprintf("/repos/%s/pulls/%d/commits", repo, number), "", same[[]apiPullCommit])
	})
	wg.Go(func() {
		// Checks are a sidebar extra: unreadable checks show as none.
		if sha != "" {
			runs, _ = a.checkRuns(repo, sha)
		}
	})
	wg.Wait()
	for _, err := range []error{rerr, cerr, commErr} {
		if err != nil {
			return nil, err
		}
	}
	closedAt, merged := "", false
	if p.MergedAt != nil {
		closedAt, merged = *p.MergedAt, true
	} else if p.ClosedAt != nil && p.stateIs("closed") {
		closedAt = *p.ClosedAt
	}
	checks := make([]CheckItem, len(runs))
	for i, r := range runs {
		checks[i] = CheckItem{Name: r.Name, Status: r.Status, Conclusion: r.Conclusion, URL: httpURL(r.HTMLURL)}
	}
	return &Conversation{Items: timeline(comments, reviews, commits, closedAt, merged), Checks: checks, Reviewers: reviewers(reviews, p.RequestedReviewers)}, nil
}

// AddComment comments on change number as the signed-in user; the new timeline entry.
func (a *Auth) AddComment(repo string, number uint64, body string) (*TimelineItem, error) {
	status, out, err := a.apiRaw(http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number), map[string]string{"body": body})
	if err != nil {
		return nil, err
	}
	if !success(status) {
		if status == http.StatusForbidden || status == http.StatusNotFound {
			return nil, platform.Sandbox("GitHub didn't let you comment on this change.")
		}
		return nil, githubErr("Couldn't post your comment. Try again in a moment.")
	}
	var c apiIssueComment
	if err := json.Unmarshal(out, &c); err != nil {
		return nil, githubErr("unexpected answer from GitHub: " + err.Error())
	}
	return &timeline([]apiIssueComment{c}, nil, nil, "", false)[0], nil
}

// SubmitReview greenlights (approves) or sends back (requests changes) number, pinned to
// headSHA, the commit the reviewer looked at (409 head_moved when it has moved since).
func (a *Auth) SubmitReview(repo string, number uint64, headSHA string, decision Decision, comment string) error {
	event := "APPROVE"
	if decision == SendBack {
		event = "REQUEST_CHANGES"
	}
	return a.SubmitReviewEvent(repo, number, headSHA, event, comment)
}

// SubmitReviewEvent is a review with GitHub's event (APPROVE, REQUEST_CHANGES or COMMENT) and
// body, pinned to headSHA.
func (a *Auth) SubmitReviewEvent(repo string, number uint64, headSHA, event, body string) error {
	if err := a.EnsureHead(repo, number, headSHA); err != nil {
		return err
	}
	status, _, err := a.apiRaw(http.MethodPost, fmt.Sprintf("/repos/%s/pulls/%d/reviews", repo, number), map[string]string{
		"event": event, "body": body, "commit_id": headSHA,
	})
	if err != nil || success(status) {
		return err
	}
	switch status {
	case http.StatusForbidden:
		return platform.Sandbox("Ask an owner to add you to this site, then try again.")
	case http.StatusUnprocessableEntity:
		return platform.Conflict("GitHub didn't accept that review. Reopen the change and try again.")
	}
	return githubErr("Couldn't send your review. Try again in a moment.")
}

// gitPost is POST /repos/{repo}/git/{what} decoded into v; a refusal is assets_refused.
func (a *Auth) gitPost(repo, what string, body, v any) error {
	status, out, err := a.apiRaw(http.MethodPost, "/repos/"+repo+"/git/"+what, body)
	if err != nil {
		return err
	}
	if !success(status) {
		return assetsWriteError(status, out)
	}
	if json.Unmarshal(out, v) != nil {
		return githubErr("unexpected response from GitHub")
	}
	return nil
}

// branchTip is branch's commit, "" when the branch doesn't exist.
func (a *Auth) branchTip(repo, branch string) (string, error) {
	status, body, err := a.apiRaw(http.MethodGet, fmt.Sprintf("/repos/%s/git/ref/heads/%s", repo, branch), nil)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", nil
	}
	if !success(status) {
		return "", githubError(status, body)
	}
	var r apiRef
	if json.Unmarshal(body, &r) != nil {
		return "", githubErr("unexpected response from GitHub")
	}
	return r.Object.SHA, nil
}

// CommitFilesToBranch commits files to branch through the Git Data API, creating the branch as
// an orphan on first use; the new commit's sha. Never touches another branch. A branch that
// moved underneath is retried once from its new tip.
func (a *Auth) CommitFilesToBranch(repo, branch, message string, files []BranchFile) (string, error) {
	// The blobs are independent: they upload at once; the first failure fails the commit.
	shas := make([]string, len(files))
	errs := make([]error, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Go(func() {
			var blob apiSHA
			errs[i] = a.gitPost(repo, "blobs", map[string]string{"content": base64.StdEncoding.EncodeToString(f.Data), "encoding": "base64"}, &blob)
			shas[i] = blob.SHA
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return "", err
		}
	}
	var last error = githubErr("Couldn't save the screenshots.")
	for range 2 {
		sha, retry, err := a.commitBlobs(repo, branch, message, files, shas)
		if err != nil {
			return "", err
		}
		if retry == nil {
			return sha, nil
		}
		last = retry
	}
	return "", last
}

// commitBlobs is one attempt: tree and commit on the branch's current tip, then move (or
// create) the ref. retry is a ref update GitHub refused that is worth another try.
func (a *Auth) commitBlobs(repo, branch, message string, files []BranchFile, shas []string) (sha string, retry, err error) {
	parent, err := a.branchTip(repo, branch)
	if err != nil {
		return "", nil, err
	}
	entries := make([]map[string]any, len(files))
	for i, f := range files {
		entries[i] = map[string]any{"path": f.Path, "mode": "100644", "type": "blob", "sha": shas[i]}
	}
	treeBody := map[string]any{"tree": entries}
	parents := []string{}
	if parent != "" {
		var c apiGitCommit
		if err := a.apiJSON(http.MethodGet, fmt.Sprintf("/repos/%s/git/commits/%s", repo, parent), nil, &c); err != nil {
			return "", nil, err
		}
		treeBody["base_tree"] = c.Tree.SHA
		parents = append(parents, parent)
	}
	var tree, commit apiSHA
	if err := a.gitPost(repo, "trees", treeBody, &tree); err != nil {
		return "", nil, err
	}
	if err := a.gitPost(repo, "commits", map[string]any{"message": message, "tree": tree.SHA, "parents": parents}, &commit); err != nil {
		return "", nil, err
	}
	var status int
	var body []byte
	if parent != "" {
		status, body, err = a.apiRaw(http.MethodPatch, fmt.Sprintf("/repos/%s/git/refs/heads/%s", repo, branch), map[string]any{"sha": commit.SHA, "force": false})
	} else {
		status, body, err = a.apiRaw(http.MethodPost, "/repos/"+repo+"/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": commit.SHA})
	}
	if err != nil {
		return "", nil, err
	}
	if success(status) {
		return commit.SHA, nil, nil
	}
	// Behind (someone else's upload landed first) is worth one more try; a refusal isn't.
	text := strings.ToLower(string(body))
	if status == http.StatusConflict || status == http.StatusUnprocessableEntity && (strings.Contains(text, "fast forward") || strings.Contains(text, "already exists")) {
		return "", platform.Conflict("Another image upload landed at the same time. Try again."), nil
	}
	return "", nil, assetsWriteError(status, body)
}

// CleanReviewAssets removes from branch the review images (shots/{pr}/, uploads/{pr}/) of pull
// requests keep rejects, in one commit. When no kept PR has images left the branch itself is
// deleted, so its history stops riding along with every clone.
func (a *Auth) CleanReviewAssets(repo, branch string, keep func(uint64) bool) (AssetsCleanup, error) {
	tip, err := a.branchTip(repo, branch)
	if err != nil || tip == "" {
		return AssetsCleanup{}, err
	}
	var commit apiGitCommit
	if err := a.apiJSON(http.MethodGet, fmt.Sprintf("/repos/%s/git/commits/%s", repo, tip), nil, &commit); err != nil {
		return AssetsCleanup{}, err
	}
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	if err := a.apiJSON(http.MethodGet, fmt.Sprintf("/repos/%s/git/trees/%s?recursive=1", repo, commit.Tree.SHA), nil, &tree); err != nil {
		return AssetsCleanup{}, err
	}
	type file struct {
		path string
		pr   uint64
	}
	var files []file
	anyKept := false
	for _, e := range tree.Tree {
		parts := strings.SplitN(e.Path, "/", 3)
		if e.Type != "blob" || len(parts) < 2 || (parts[0] != "shots" && parts[0] != "uploads") {
			continue
		}
		pr, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			continue
		}
		files = append(files, file{e.Path, pr})
		anyKept = anyKept || keep(pr)
	}
	refPath := fmt.Sprintf("/repos/%s/git/refs/heads/%s", repo, branch)
	if !anyKept {
		status, body, err := a.apiRaw(http.MethodDelete, refPath, nil)
		if err != nil {
			return AssetsCleanup{}, err
		}
		if !success(status) && status != http.StatusUnprocessableEntity {
			return AssetsCleanup{}, githubError(status, body)
		}
		return AssetsCleanup{DeletedBranch: true}, nil
	}
	goneSet := map[uint64]bool{}
	var gone []uint64
	removals := []map[string]any{}
	for _, f := range files {
		if keep(f.pr) {
			continue
		}
		if !goneSet[f.pr] {
			goneSet[f.pr] = true
			gone = append(gone, f.pr)
		}
		// A tree entry with a null sha removes that file.
		removals = append(removals, map[string]any{"path": f.path, "mode": "100644", "type": "blob", "sha": nil})
	}
	if len(gone) == 0 {
		return AssetsCleanup{}, nil
	}
	sort.Slice(gone, func(i, j int) bool { return gone[i] < gone[j] })
	var newTree, newCommit apiSHA
	if err := a.gitPost(repo, "trees", map[string]any{"base_tree": commit.Tree.SHA, "tree": removals}, &newTree); err != nil {
		return AssetsCleanup{}, err
	}
	list := make([]string, len(gone))
	for i, n := range gone {
		list[i] = fmt.Sprintf("#%d", n)
	}
	if err := a.gitPost(repo, "commits", map[string]any{
		"message": "Remove review images of closed changes " + strings.Join(list, ", "),
		"tree":    newTree.SHA, "parents": []string{tip},
	}, &newCommit); err != nil {
		return AssetsCleanup{}, err
	}
	status, body, err := a.apiRaw(http.MethodPatch, refPath, map[string]any{"sha": newCommit.SHA, "force": false})
	if err != nil {
		return AssetsCleanup{}, err
	}
	if !success(status) {
		// Someone uploaded meanwhile; the next inbox load tries again.
		return AssetsCleanup{}, githubError(status, body)
	}
	return AssetsCleanup{Removed: gone}, nil
}

// RawFile is path at commit sha in repo, kept in memory once read (a commit's file never
// changes; the most recent rawFilesKept are kept).
func (a *Auth) RawFile(repo, sha, path string) ([]byte, error) {
	key := repo + "@" + sha + ":" + path
	a.rawMu.Lock()
	for _, f := range a.rawFiles {
		if f.key == key {
			a.rawMu.Unlock()
			return f.data, nil
		}
	}
	a.rawMu.Unlock()
	apiPath := fmt.Sprintf("/repos/%s/contents/%s?ref=%s", repo, path, urlencode(sha))
	var data []byte
	token, err := a.Token()
	if err != nil {
		return nil, err
	}
	if token != "" {
		req, err := http.NewRequest(http.MethodGet, a.api()+apiPath, nil)
		if err != nil {
			return nil, unreachable(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/vnd.github.raw+json")
		res, err := a.do(req)
		if err != nil {
			return nil, err
		}
		if data, err = readBody(res); err != nil {
			return nil, err
		}
		if res.StatusCode == http.StatusNotFound {
			return nil, platform.Enoent("That image isn't there any more")
		}
		if !success(res.StatusCode) {
			return nil, githubError(res.StatusCode, data)
		}
	} else {
		// Not raw+json: gh reads a +json type as JSON and fails on binary. Plain .raw passes
		// the file's bytes through untouched.
		out, fail := a.runGh([]string{"api", "-H", "Accept: application/vnd.github.raw", apiPath}, 30*time.Second, nil)
		if fail != nil {
			return nil, fail.err.WithStatus(502)
		}
		if out.code != 0 {
			return nil, a.ghAPIError(out)
		}
		data = out.stdout
	}
	a.rawMu.Lock()
	a.rawFiles = append(a.rawFiles, rawFile{key, data})
	if len(a.rawFiles) > rawFilesKept {
		a.rawFiles = a.rawFiles[len(a.rawFiles)-rawFilesKept:]
	}
	a.rawMu.Unlock()
	return data, nil
}

// RawBlobURL shows path at commit in repo as an image in GitHub markdown: on the site host
// (git_url), not WebURL, which falls back to the API URL.
func (a *Auth) RawBlobURL(repo, commit, path string) string {
	return fmt.Sprintf("%s/%s/blob/%s/%s?raw=true", strings.TrimRight(a.cfg.GitURL, "/"), repo, commit, path)
}

// successfulDeployURL walks deployments (newest first) for the first whose latest status is a
// success with an http(s) URL that accept takes. Unreadable statuses are skipped.
func (a *Auth) successfulDeployURL(repo string, deployments []apiDeployment, accept func(string) (string, bool)) string {
	for _, d := range deployments {
		var statuses []apiDeploymentStatus
		if a.getJSON(fmt.Sprintf("/repos/%s/deployments/%d/statuses?per_page=1", repo, d.ID), &statuses) != nil || len(statuses) == 0 {
			continue
		}
		latest := statuses[0] // newest first
		if latest.State != "success" || httpURL(latest.EnvironmentURL) == nil {
			continue
		}
		if u, ok := accept(*latest.EnvironmentURL); ok {
			return u
		}
	}
	return ""
}

func anyURL(u string) (string, bool) { return u, true }

// PreviewURL is the environment_url of the newest deployment of sha whose latest status is a
// success; "" when there is none.
func (a *Auth) PreviewURL(repo, sha string) (string, error) {
	var deployments []apiDeployment
	if err := a.getJSON(fmt.Sprintf("/repos/%s/deployments?sha=%s&per_page=10", repo, urlencode(sha)), &deployments); err != nil {
		return "", err
	}
	var mine []apiDeployment
	for _, d := range deployments {
		if d.SHA == sha {
			mine = append(mine, d)
		}
	}
	return a.successfulDeployURL(repo, mine, anyURL), nil
}

// LiveURL is the production site URL: a successful deployment of the tip of GitHub's live branch
// (the project's default branch, main usually), else the newest
// successful production deployment, else (Workers previews only) production derived from a
// recent preview and the worker name. "" when none says.
func (a *Auth) LiveURL(repo, live, workerName string) (string, error) {
	if sha, err := a.MainHead(repo, live); err == nil {
		u, err := a.PreviewURL(repo, sha)
		if err != nil || u != "" {
			return u, err
		}
	}
	var prod []apiDeployment
	if err := a.getJSON("/repos/"+repo+"/deployments?environment=production&per_page=10", &prod); err != nil {
		return "", err
	}
	if u := a.successfulDeployURL(repo, prod, anyURL); u != "" || workerName == "" {
		return u, nil
	}
	var recent []apiDeployment
	if err := a.getJSON("/repos/"+repo+"/deployments?per_page=20", &recent); err != nil {
		return "", err
	}
	return a.successfulDeployURL(repo, recent, func(u string) (string, bool) { return productionURLFromPreview(u, workerName) }), nil
}

// DeployState says whether the deploy on sha (a publish's merge commit) has shipped. Never an
// error: what GitHub can't describe stays unknown rather than making a publish look failed.
func (a *Auth) DeployState(repo, sha string) DeployState {
	runs, err := a.checkRuns(repo, sha)
	if err != nil {
		return DeployUnknown
	}
	return deployStateOf(runs)
}

// MainProtection is the branch protection of live (the project's default branch) on repo, from
// the branch's `protected` flag and its rulesets (read concurrently); unknown on anything unclear or after
// protectionTimeout. Never fails.
func (a *Auth) MainProtection(repo, live string) BranchProtection {
	token, err := a.Token()
	if err != nil || token == "" {
		return ProtectionUnknown
	}
	ctx, cancel := context.WithTimeout(context.Background(), protectionTimeout)
	defer cancel()
	get := func(path string) (*http.Response, []byte, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.api()+path, nil)
		if err != nil {
			return nil, nil, false
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", githubJSON)
		res, err := a.do(req)
		if err != nil {
			return nil, nil, false
		}
		body, err := readBody(res)
		return res, body, err == nil
	}
	var classic BranchProtection
	var rulesNeedPR *bool
	var wg sync.WaitGroup
	wg.Go(func() {
		// The branch's `protected`, not /protection: that one needs Administration access. GitHub
		// also sets `protected` for any ruleset on the branch, even one without a pull_request rule.
		res, body, ok := get("/repos/" + repo + "/branches/" + live)
		if !ok || !success(res.StatusCode) {
			return
		}
		var b struct {
			Protected *bool `json:"protected"`
		}
		if json.Unmarshal(body, &b) != nil || b.Protected == nil {
			return
		}
		classic = Unprotected
		if *b.Protected {
			classic = Protected
		}
	})
	wg.Go(func() {
		res, body, ok := get("/repos/" + repo + "/rules/branches/" + live)
		if !ok || !success(res.StatusCode) {
			return
		}
		var rules []struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(body, &rules) != nil {
			return
		}
		need := false
		for _, r := range rules {
			need = need || r.Type == "pull_request"
		}
		rulesNeedPR = &need
	})
	wg.Wait()
	switch {
	case ctx.Err() != nil:
		return ProtectionUnknown
	case classic == Protected || rulesNeedPR != nil && *rulesNeedPR:
		return Protected
	case classic == Unprotected && rulesNeedPR != nil:
		return Unprotected
	}
	return ProtectionUnknown
}

// BranchSettingsURL is the repo's branch protection settings page on the GitHub web UI.
func (a *Auth) BranchSettingsURL(repo string) string {
	return a.web() + "/" + repo + "/settings/branches"
}
