package review

// Port of src/review/http.rs: the /api/projects/{id}/reviews/* routes. GitHub is reached through
// the narrow GitHub interface below; the daemon passes the github port's client.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	// HeadShaHeader is the /diff response header naming the diffed head commit.
	HeadShaHeader   = "X-Head-Sha"
	ownChange       = "This is your change"
	needsEditAccess = "You need edit access to this site's repository to greenlight"
	closedChange    = "This change is closed"
	// TaskBranchPrefix is an orso task branch (github::TASK_BRANCH_PREFIX): it counts as labelled.
	TaskBranchPrefix = "content/"
	cleanupEvery     = 5 * time.Minute
)

// Deploy states of a commit (github::DeployState): "unknown", "building", "live", "failed",
// "not_set_up".
const (
	DeployUnknown  = "unknown"
	DeployBuilding = "building"
	DeployLive     = "live"
	DeployFailed   = "failed"
	DeployNotSetUp = "not_set_up"
)

// Detail is one change (github::ReviewDetail). View is what the UI reads (the flattened
// ReviewItem plus description/open/draft/merged) and must encode as a JSON object; the other
// fields are the server-side gates.
type Detail struct {
	View    any
	Author  string
	HeadSha string
	Open    bool
	Draft   bool
	Labels  []string // label names
	Branch  string   // head branch
}

// Inbox is github::ReviewInbox: the labelled rows (Reviews, a JSON array) and every open PR number.
type Inbox struct {
	Reviews any
	Open    []uint64
}

// Closed is github::ClosedReviews.
type Closed struct {
	Reviews any
	More    bool
}

// File is one file committed to the assets branch.
type File struct {
	Path  string
	Bytes []byte
}

// GitHub is the part of src/github's GithubAuth the review routes use. Errors are returned as
// they are (the github port builds *platform.Error values).
type GitHub interface {
	SignedInLogin() (string, error)
	CanPush(repo string) (bool, error)
	GitEnv() ([]string, error)
	ReviewInbox(repo string, labels []string, me string) (Inbox, error)
	ClosedReviews(repo string, labels []string, me string) (Closed, error)
	ReviewDetail(repo string, number uint64, me string) (Detail, error)
	// Conversation is github::Conversation, returned for encoding as is.
	Conversation(repo string, number uint64) (any, error)
	// AddComment returns the new comment as a github::TimelineItem.
	AddComment(repo string, number uint64, body string) (any, error)
	// EnsureHead is 409 reason head_moved unless number's head is still headSha.
	EnsureHead(repo string, number uint64, headSha string) error
	// SubmitReviewEvent posts a review (COMMENT, APPROVE, REQUEST_CHANGES) pinned to headSha.
	SubmitReviewEvent(repo string, number uint64, headSha, event, body string) error
	// CommitFilesToBranch commits files to branch in one commit and returns its sha.
	CommitFilesToBranch(repo, branch, message string, files []File) (string, error)
	RawBlobURL(repo, commit, path string) string
	RawFile(repo, sha, path string) ([]byte, error)
	// CleanReviewAssets removes images of PRs keep rejects from branch.
	CleanReviewAssets(repo, branch string, keep func(uint64) bool) error
	// PreviewURL is the head's successful deployment URL, "" for none.
	PreviewURL(repo, sha string) (string, error)
	// DeployState is one of the Deploy* consts.
	DeployState(repo, sha string) string
	// LiveURL is the live site's URL ("" unknown): the deploy of the tip of GitHub's live branch
	// (the project's default branch); worker is project_worker_name, "" for none.
	LiveURL(repo, live, worker string) (string, error)
	// WorkerName is github::project_worker_name(dir), "" for none.
	WorkerName(dir string) string
}

// Deps is what the routes need besides GitHub.
type Deps struct {
	Projects platform.Projects
	GitHub   GitHub
	// Labels is settings::pr_labels(dir).
	Labels func(dir string) []string
	// Frame is the remote preview origin's address for change n's deployment at deployURL (the
	// request names the host the app reaches the daemon by).
	Frame func(r *http.Request, projectID string, n uint64, deployURL string) (string, error)
	// Scope is settings' site prefix ("site/", "" for the whole repo) the diff is limited to.
	Scope func(dir string) string
}

// Register adds the review routes (src/http/mod.rs) to mux. Daemon auth is the caller's.
func Register(mux *http.ServeMux, d Deps) {
	h := handlers{d}
	mux.HandleFunc("GET /api/projects/{id}/reviews", h.list)
	mux.HandleFunc("GET /api/projects/{id}/reviews/assets", h.asset)
	mux.HandleFunc("GET /api/projects/{id}/reviews/{n}", h.detail)
	mux.HandleFunc("GET /api/projects/{id}/reviews/{n}/diff", h.diff)
	mux.HandleFunc("GET /api/projects/{id}/reviews/{n}/preview", h.preview)
	mux.HandleFunc("GET /api/projects/{id}/reviews/{n}/conversation", h.conversation)
	mux.HandleFunc("POST /api/projects/{id}/reviews/{n}/comments", h.comment)
	mux.HandleFunc("POST /api/projects/{id}/reviews/{n}/decision", h.decide)
	mux.HandleFunc("POST /api/projects/{id}/reviews/{n}/review-with-shots", h.reviewWithShots)
}

type handlers struct{ Deps }

func (h handlers) projectRepo(id string) (platform.Project, error) {
	p, err := h.Projects.Get(id)
	if err != nil {
		return p, err
	}
	if p.Repo == "" {
		return p, platform.BadReq("this project has no GitHub remote — open a repository first")
	}
	return p, nil
}

func number(r *http.Request) (uint64, error) {
	n, err := strconv.ParseUint(r.PathValue("n"), 10, 64)
	if err != nil {
		return 0, platform.BadReq("Invalid URL: " + err.Error())
	}
	return n, nil
}

// target is the project, its repo, the change number and the signed-in login.
func (h handlers) target(r *http.Request) (platform.Project, uint64, string, error) {
	n, err := number(r)
	if err != nil {
		return platform.Project{}, 0, "", err
	}
	p, err := h.projectRepo(r.PathValue("id"))
	if err != nil {
		return p, 0, "", err
	}
	me, err := h.GitHub.SignedInLogin()
	return p, n, me, err
}

// GET /api/projects/{id}/reviews[?state=closed] → {reviews, labels} or {reviews, more, labels}.
func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	p, err := h.projectRepo(r.PathValue("id"))
	var me string
	if err == nil {
		me, err = h.GitHub.SignedInLogin()
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	labels := h.Labels(p.Dir)
	if r.URL.Query().Get("state") == "closed" {
		c, err := h.GitHub.ClosedReviews(p.Repo, labels, me)
		platform.Reply(w, 200, map[string]any{"reviews": c.Reviews, "more": c.More, "labels": labels}, err)
		return
	}
	inbox, err := h.GitHub.ReviewInbox(p.Repo, labels, me)
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	open := map[uint64]bool{}
	for _, n := range inbox.Open {
		open[n] = true
	}
	// Review images of changes that are no longer open leave the assets branch.
	h.cleanAssetsSoon(p.Repo, func(n uint64) bool { return open[n] }, true)
	// Every open PR, not just the inbox's: a change opened by direct URL keeps its ref.
	PruneRefs(p.Dir, inbox.Open)
	platform.Reply(w, 200, map[string]any{"reviews": inbox.Reviews, "labels": labels}, nil)
}

// refusal is why me may not decide on a change by author, "" when it may.
func (h handlers) refusal(repo, author, me string) (string, error) {
	if strings.EqualFold(author, me) {
		return ownChange, nil
	}
	ok, err := h.GitHub.CanPush(repo)
	if err != nil || ok {
		return "", err
	}
	return needsEditAccess, nil
}

// labelled is 404 unless d carries one of the project's review labels or comes from a task branch.
func (h handlers) labelled(p platform.Project, d Detail) error {
	for _, l := range d.Labels {
		for _, w := range h.Labels(p.Dir) {
			if strings.EqualFold(l, w) {
				return nil
			}
		}
	}
	if strings.HasPrefix(d.Branch, TaskBranchPrefix) {
		return nil
	}
	return platform.Enoent(gone)
}

func (h handlers) labelledDetail(p platform.Project, n uint64, me string) (Detail, error) {
	d, err := h.GitHub.ReviewDetail(p.Repo, n, me)
	if err == nil {
		err = h.labelled(p, d)
	}
	return d, err
}

// withFields appends fields to the JSON object v encodes to, keeping v's own key order.
func withFields(v any, fields map[string]any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, platform.IOErr("could not encode the change: " + err.Error())
	}
	b = bytes.TrimSpace(b)
	if len(b) < 2 || b[0] != '{' {
		return nil, platform.IOErr("could not encode the change: not an object")
	}
	out := append([]byte{}, b[:len(b)-1]...)
	for _, k := range []string{"canDecide", "reason"} {
		fv, _ := json.Marshal(fields[k])
		if len(out) > 1 {
			out = append(out, ',')
		}
		out = append(out, strconv.Quote(k)...)
		out = append(out, ':')
		out = append(out, fv...)
	}
	return append(out, '}'), nil
}

// GET /api/projects/{id}/reviews/{n} → the change plus {canDecide, reason}.
func (h handlers) detail(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		p, n, me, err := h.target(r)
		if err != nil {
			return nil, err
		}
		d, err := h.GitHub.ReviewDetail(p.Repo, n, me)
		if err != nil {
			return nil, err
		}
		if d.Open && d.Draft {
			return nil, platform.Enoent(gone)
		}
		var reason string
		if d.Open {
			if reason, err = h.refusal(p.Repo, d.Author, me); err != nil {
				return nil, err
			}
		} else {
			// Closed: only one this project reviews is shown at all.
			if err := h.labelled(p, d); err != nil {
				return nil, err
			}
			reason = closedChange
		}
		var why any
		if reason != "" {
			why = reason
		}
		return withFields(d.View, map[string]any{"canDecide": reason == "", "reason": why})
	}()
	platform.Reply(w, 200, body, err)
}

// decisionBody is DecisionBody; pointers catch serde's required fields.
type decisionBody struct {
	Decision *string `json:"decision"`
	Comment  *string `json:"comment"`
	HeadSha  *string `json:"headSha"`
}

const decisionShape = "{decision: \"greenlight\"|\"send_back\", comment?, headSha}"

// POST /api/projects/{id}/reviews/{n}/decision → 204.
func (h handlers) decide(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		var b decisionBody
		if err := platform.DecodeBody(r, &b, decisionShape); err != nil {
			return err
		}
		if b.Decision == nil || b.HeadSha == nil || (*b.Decision != "greenlight" && *b.Decision != "send_back") {
			return platform.BadReq("expected JSON body " + decisionShape)
		}
		comment := ""
		if b.Comment != nil {
			comment = strings.TrimSpace(*b.Comment)
		}
		if *b.Decision == "send_back" && comment == "" {
			return platform.BadReq("Say what needs changing before sending it back")
		}
		p, n, me, err := h.target(r)
		if err != nil {
			return err
		}
		d, err := h.GitHub.ReviewDetail(p.Repo, n, me)
		if err != nil {
			return err
		}
		if !d.Open || d.Draft {
			return platform.Enoent(gone)
		}
		reason, err := h.refusal(p.Repo, d.Author, me)
		if err != nil {
			return err
		}
		if reason != "" {
			return platform.Sandbox(reason)
		}
		event := EventApprove
		if *b.Decision == "send_back" {
			event = EventRequestChanges
		}
		return h.GitHub.SubmitReviewEvent(p.Repo, n, *b.HeadSha, event, comment)
	}()
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/projects/{id}/reviews/{n}/diff → text/plain unified diff, head in X-Head-Sha.
func (h handlers) diff(w http.ResponseWriter, r *http.Request) {
	var head, text string
	n, err := number(r)
	var p platform.Project
	if err == nil {
		p, err = h.projectRepo(r.PathValue("id"))
	}
	var env []string
	if err == nil {
		env, err = h.GitHub.GitEnv()
	}
	if err == nil {
		head, err = FetchHead(p.Dir, n, env)
	}
	if err == nil {
		text, err = Diff(p.Dir, head, h.Scope(p.Dir))
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set(HeadShaHeader, head)
	io.WriteString(w, text)
}

var (
	cleanupMu   sync.Mutex
	lastCleanup = map[string]time.Time{}
)

// cleanAssetsSoon removes, in the background, review images of PRs keep rejects. Best effort;
// throttle skips a repo tidied in the last 5 minutes.
func (h handlers) cleanAssetsSoon(repo string, keep func(uint64) bool, throttle bool) {
	cleanAssetsSoon(h.GitHub, repo, keep, throttle)
}

func cleanAssetsSoon(gh GitHub, repo string, keep func(uint64) bool, throttle bool) {
	cleanupMu.Lock()
	if t, ok := lastCleanup[repo]; throttle && ok && time.Since(t) < cleanupEvery {
		cleanupMu.Unlock()
		return
	}
	lastCleanup[repo] = time.Now()
	cleanupMu.Unlock()
	go func() {
		if err := gh.CleanReviewAssets(repo, AssetsBranch, keep); err != nil {
			log.Printf("orso: couldn't tidy %s's review images: %v", repo, err)
		}
	}()
}

// CleanAssetsOnMerge tidies a change's review images once it merges (change.merged), until
// cancel. The daemon calls it once at start (composition::start_subscribers).
func CleanAssetsOnMerge(bus *platform.EventBus, gh GitHub) (cancel func()) {
	events, cancel := bus.Subscribe()
	go func() {
		for text := range events {
			var e struct {
				Type string  `json:"type"`
				Repo *string `json:"repo"`
				PR   *uint64 `json:"pr"`
			}
			if json.Unmarshal([]byte(text), &e) != nil || e.Type != platform.ChangeMerged || e.Repo == nil || e.PR == nil {
				continue
			}
			merged := *e.PR
			cleanAssetsSoon(gh, *e.Repo, func(n uint64) bool { return n != merged }, false)
		}
	}()
	return cancel
}

// GET /api/projects/{id}/reviews/assets?path=&sha= → an image from the assets branch, served
// only as the image type its bytes are.
func (h handlers) asset(w http.ResponseWriter, r *http.Request) {
	path, err := platform.Query(r, "path")
	var sha, mime string
	var b []byte
	if err == nil {
		sha, err = platform.Query(r, "sha")
	}
	if err == nil && (!IsAssetPath(path) || !IsSha(sha)) {
		err = platform.BadReq("Not a review image")
	}
	var p platform.Project
	if err == nil {
		p, err = h.projectRepo(r.PathValue("id"))
	}
	if err == nil {
		b, err = h.GitHub.RawFile(p.Repo, sha, path)
	}
	if err == nil {
		if mime = ImageMime(b); mime == "" {
			err = platform.BadReq("Not a review image")
		}
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Named by commit: it never changes.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Write(b)
}

// GET /api/projects/{id}/reviews/{n}/conversation → github::Conversation, for any labelled change.
func (h handlers) conversation(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		p, n, me, err := h.target(r)
		if err == nil {
			_, err = h.labelledDetail(p, n, me)
		}
		if err != nil {
			return nil, err
		}
		return h.GitHub.Conversation(p.Repo, n)
	}()
	platform.Reply(w, 200, body, err)
}

// storeImages commits images under {folder}/{pr}/{date}/ on the assets branch in one commit and
// returns each one's GitHub link.
func (h handlers) storeImages(repo, folder string, pr uint64, images []Image) ([]string, error) {
	if len(images) == 0 {
		return nil, nil
	}
	now := uint64(time.Now().Unix())
	files := make([]File, len(images))
	for i, img := range images {
		files[i] = File{AssetPath(folder, pr, now, NewID(), img.Ext), img.Bytes}
	}
	commit, err := h.GitHub.CommitFilesToBranch(repo, AssetsBranch, "Review images for #"+strconv.FormatUint(pr, 10), files)
	if err != nil {
		return nil, err
	}
	urls := make([]string, len(files))
	for i, f := range files {
		urls[i] = h.GitHub.RawBlobURL(repo, commit, f.Path)
	}
	return urls, nil
}

// limit caps r's body like axum's DefaultBodyLimit: over it is 413.
func limit(w http.ResponseWriter, r *http.Request, max int64, v any, shape string) error {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return platform.BadReq("length limit exceeded").WithStatus(http.StatusRequestEntityTooLarge)
		}
		return platform.BadReq("expected JSON body " + shape + ": " + err.Error())
	}
	return nil
}

type commentBody struct {
	Body   string `json:"body"`
	Images []struct {
		Base64 *string `json:"base64"`
		Mime   *string `json:"mime"`
		Name   string  `json:"name"`
	} `json:"images"`
}

const commentShape = "{body, images?: [{base64, mime, name?}]}"

// POST /api/projects/{id}/reviews/{n}/comments → the new comment as a timeline entry.
func (h handlers) comment(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		var b commentBody
		if err := limit(w, r, MaxCommentBodyBytes, &b, commentShape); err != nil {
			return nil, err
		}
		uploads := make([]UploadIn, len(b.Images))
		for i, img := range b.Images {
			if img.Base64 == nil || img.Mime == nil {
				return nil, platform.BadReq("expected JSON body " + commentShape)
			}
			uploads[i] = UploadIn{*img.Base64, *img.Mime, img.Name}
		}
		text := strings.TrimSpace(b.Body)
		images, err := ValidateUploads(uploads)
		if err != nil {
			return nil, err
		}
		if text == "" && len(images) == 0 {
			return nil, platform.BadReq("Write a comment first")
		}
		p, n, me, err := h.target(r)
		if err != nil {
			return nil, err
		}
		d, err := h.labelledDetail(p, n, me)
		if err != nil {
			return nil, err
		}
		if !d.Open {
			return nil, platform.Enoent(gone)
		}
		urls, err := h.storeImages(p.Repo, "uploads", n, images)
		if err != nil {
			return nil, err
		}
		return h.GitHub.AddComment(p.Repo, n, CommentMarkdown(text, urls))
	}()
	platform.Reply(w, 200, body, err)
}

type shotReviewWire struct {
	Event   *string `json:"event"`
	Body    string  `json:"body"`
	HeadSha *string `json:"headSha"`
	Items   []struct {
		Note        string  `json:"note"`
		Path        string  `json:"path"`
		Side        *string `json:"side"`
		Viewport    string  `json:"viewport"`
		ImageBase64 *string `json:"imageBase64"`
		Mime        *string `json:"mime"`
		Area        *struct {
			X, Y, Width, Height *float64
		} `json:"area"`
	} `json:"items"`
}

const shotsShape = "{event, body?, headSha, items?: [{note?, path?, side, viewport?, imageBase64?, mime?, area?}]}"

// parseShots checks the wire body's required fields and enums like serde.
func parseShots(b shotReviewWire) (ShotReviewIn, error) {
	bad := platform.BadReq("expected JSON body " + shotsShape)
	if b.Event == nil || b.HeadSha == nil || !contains([]string{EventComment, EventApprove, EventRequestChanges}, *b.Event) {
		return ShotReviewIn{}, bad
	}
	req := ShotReviewIn{Event: *b.Event, Body: b.Body, HeadSha: *b.HeadSha}
	for _, it := range b.Items {
		if it.Side == nil || (*it.Side != "change" && *it.Side != "live") {
			return ShotReviewIn{}, bad
		}
		in := ShotItemIn{Note: it.Note, Path: it.Path, Side: *it.Side, Viewport: it.Viewport, ImageBase64: it.ImageBase64, Mime: it.Mime}
		if a := it.Area; a != nil {
			if a.X == nil || a.Y == nil || a.Width == nil || a.Height == nil {
				return ShotReviewIn{}, bad
			}
			in.Area = &AreaIn{*a.X, *a.Y, *a.Width, *a.Height}
		}
		req.Items = append(req.Items, in)
	}
	return req, nil
}

// POST /api/projects/{id}/reviews/{n}/review-with-shots → 204: one review carrying the queued
// screenshot comments, images stored on the assets branch only after the head is checked.
func (h handlers) reviewWithShots(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		var wire shotReviewWire
		if err := limit(w, r, MaxBodyBytes, &wire, shotsShape); err != nil {
			return err
		}
		req, err := parseShots(wire)
		if err != nil {
			return err
		}
		return h.shots(r, req)
	}()
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlers) shots(r *http.Request, req ShotReviewIn) error {
	items, err := Validate(req)
	if err != nil {
		return err
	}
	p, n, me, err := h.target(r)
	if err != nil {
		return err
	}
	d, err := h.labelledDetail(p, n, me)
	if err != nil {
		return err
	}
	if !d.Open || d.Draft {
		return platform.Enoent(gone)
	}
	if req.Event != EventComment {
		reason, err := h.refusal(p.Repo, d.Author, me)
		if err != nil {
			return err
		}
		if reason != "" {
			return platform.Sandbox(reason)
		}
	}
	if err := h.GitHub.EnsureHead(p.Repo, n, req.HeadSha); err != nil {
		return err
	}
	// Store the screenshots, keeping each item's place (notes without one stay nil).
	var withImage []int
	var images []Image
	for i, it := range items {
		if it.Image != nil {
			withImage = append(withImage, i)
			images = append(images, *it.Image)
		}
	}
	stored, err := h.storeImages(p.Repo, "shots", n, images)
	if err != nil {
		return err
	}
	urls := make([]*string, len(items))
	for k, i := range withImage {
		urls[i] = &stored[k]
	}
	return h.GitHub.SubmitReviewEvent(p.Repo, n, req.HeadSha, req.Event, ReviewMarkdown(req.Body, items, urls))
}

// ReviewPreview is the change's deploy preview and the live site.
type ReviewPreview struct {
	State   string `json:"state"`
	HeadSha string `json:"headSha"`
	// URL is what the frame loads: the remote preview origin of the deployment, "" for none.
	URL string `json:"url"`
	// DeployURL is the deployment's own address, for a link to share.
	DeployURL string `json:"deployUrl,omitempty"`
	LiveURL   string `json:"liveUrl,omitempty"`
}

// GET /api/projects/{id}/reviews/{n}/preview → ReviewPreview of the change's current head.
func (h handlers) preview(w http.ResponseWriter, r *http.Request) {
	body, err := h.reviewPreview(r)
	platform.Reply(w, 200, body, err)
}

func (h handlers) reviewPreview(r *http.Request) (*ReviewPreview, error) {
	p, n, me, err := h.target(r)
	if err != nil {
		return nil, err
	}
	d, err := h.labelledDetail(p, n, me)
	if err != nil {
		return nil, err
	}
	// A closed change still shows its deploy, if one is left.
	if d.Open && d.Draft {
		return nil, platform.Enoent(gone)
	}
	var live string
	liveBranch := platform.DefaultBranch(p.Dir)
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Best effort: without a live URL the reviewer still sees the change.
		live, _ = h.GitHub.LiveURL(p.Repo, liveBranch, h.GitHub.WorkerName(p.Dir))
	}()
	var url *string
	deploy := DeployUnknown
	if d.HeadSha != "" {
		u, err := h.GitHub.PreviewURL(p.Repo, d.HeadSha)
		if err != nil {
			<-done
			return nil, err
		}
		if u != "" {
			url, deploy = &u, DeployLive
		} else {
			deploy = h.GitHub.DeployState(p.Repo, d.HeadSha)
		}
	}
	<-done
	out := &ReviewPreview{State: previewState(url, deploy), HeadSha: d.HeadSha, LiveURL: live}
	if url != nil {
		out.DeployURL = *url
		if out.URL, err = h.Frame(r, r.PathValue("id"), n, *url); err != nil {
			return nil, err
		}
	}
	return out, nil
}
