// Package changes is the Go port of src/changes: change branches (content/<slug> and
// picked-up task branches), Get latest, sharing and publishing through GitHub, conflict
// sessions and previews, and the sync chat. GitHub, settings, dev servers, chat history and
// the chat manager come in through the interfaces in deps.go.
package changes

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

// Change is an open change branch plus its display title.
type Change struct {
	Branch     string `json:"branch"`
	Title      string `json:"title"`
	LastEdited *int64 `json:"lastEdited,omitempty"` // unix seconds of the tip (list entries)
}

// allowCheckout marks the app's own checkout for the agent git shim (src/git_shim.rs ALLOW_ENV).
var allowCheckout = []string{"ORSO_ALLOW_CHECKOUT=1"}

// run is git for this module: like src/changes run_env, push/auth failures get their own codes.
func run(dir string, env []string, args ...string) (string, error) {
	out, err := platform.Git(dir, "", env, args...)
	if f, ok := err.(*platform.GitFailure); ok {
		// First: GitHub's words for it contain "permission", which reads as no push access below.
		if refused := platform.WorkflowRefused(f.Stderr); refused != nil {
			return "", refused
		}
		lower := strings.ToLower(f.Stderr)
		switch {
		case strings.Contains(lower, "permission") || strings.Contains(lower, "denied") || strings.Contains(lower, "403"):
			return "", platform.Sandbox("You don't have push access")
		case strings.Contains(lower, "authentication") || strings.Contains(lower, "401") || strings.Contains(lower, "credentials"):
			return "", platform.Unauth("your GitHub session expired — sign in again")
		}
		return "", platform.GitErr(f.Error())
	}
	return out, err
}

func git(dir string, args ...string) (string, error) { return run(dir, nil, args...) }

func ok(dir string, args ...string) bool { _, err := git(dir, args...); return err == nil }

// DisplayTitle strips a leading "New post:" / "New page:" / "New:" (any case) and trims.
func DisplayTitle(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	for _, prefix := range []string{"new post:", "new page:", "new:"} {
		if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			s = strings.TrimSpace(s[len(prefix):])
			break
		}
	}
	if s == "" {
		return "", platform.BadReq("change title is required")
	}
	return s, nil
}

// slugify matches src/projects slugify: ASCII letters and digits, single dashes, 48 bytes.
func slugify(name string) string {
	var b strings.Builder
	for _, c := range name {
		switch {
		case c < 128 && (c >= 'a' && c <= 'z' || c >= '0' && c <= '9'):
			b.WriteRune(c)
		case c >= 'A' && c <= 'Z':
			b.WriteRune(c + 'a' - 'A')
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	out := b.String()
	if len(out) > 48 {
		out = out[:48]
	}
	return strings.TrimRight(out, "-")
}

// BranchName is content/<slug> for a title (after prefix stripping); content/draft when the
// title has no ASCII letter or digit to spell a slug with (the draft keeps the title as its name).
func BranchName(rawTitle string) (string, error) {
	title, err := DisplayTitle(rawTitle)
	if err != nil {
		return "", err
	}
	slug := slugify(title)
	if slug == "" {
		slug = "draft"
	}
	return "content/" + slug, nil
}

func branchExists(dir, name string) bool {
	// Exact, unlike rev-parse, which also takes "a~1".
	return ok(dir, "show-ref", "--verify", "--quiet", "refs/heads/"+name)
}

// uniqueBranch picks base, or base-2, base-3, … until neither a local branch nor origin's copy
// has that name (a cleaned-up change keeps its remote branch and its PR).
func uniqueBranch(dir, base string) (string, error) {
	taken := func(name string) bool {
		return branchExists(dir, name) || ok(dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+name)
	}
	if !taken(base) {
		return base, nil
	}
	for n := 2; n < 1000; n++ {
		if candidate := fmt.Sprintf("%s-%d", base, n); !taken(candidate) {
			return candidate, nil
		}
	}
	return "", platform.Conflict("too many branches with this title")
}

// DefaultBranch is the project's default branch (the live site): see platform.DefaultBranch.
func DefaultBranch(dir string) string { return platform.DefaultBranch(dir) }

// IsDefaultBranch: branch is the default branch def in any letter case: on a case-insensitive
// filesystem Main or MAIN land on local main, so none of them is ever a task.
func IsDefaultBranch(branch, def string) bool { return platform.IsDefaultBranch(branch, def) }

// IsTaskBranch: a content/* branch, or one marked branch.<b>.orsoTask=true when it was picked
// up from a task PR. Never the default branch. Reads git config only.
func IsTaskBranch(dir, branch string) bool {
	if branch == "" || IsDefaultBranch(branch, DefaultBranch(dir)) {
		return false
	}
	if strings.HasPrefix(branch, "content/") {
		return true
	}
	v, err := git(dir, "config", "--type=bool", "--get", "branch."+branch+".orsoTask")
	return err == nil && strings.TrimSpace(v) == "true"
}

// markedBranches lists branches marked as picked-up tasks, in one git call.
func markedBranches(dir string) []string {
	def := DefaultBranch(dir)
	out, _ := git(dir, "config", "--type=bool", "--get-regexp", `^branch\..*\.orsotask$`)
	var marked []string
	for _, line := range strings.Split(out, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), " ")
		branch, isKey := strings.CutPrefix(key, "branch.")
		branch, hasSuffix := strings.CutSuffix(branch, ".orsotask")
		if found && isKey && hasSuffix && strings.TrimSpace(value) == "true" && !IsDefaultBranch(branch, def) && !strings.HasPrefix(branch, "content/") {
			marked = append(marked, branch)
		}
	}
	return marked
}

// unmarkTask stops treating a picked-up branch as a task.
func unmarkTask(dir, branch string) error {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	key := "branch." + branch + ".orsoTask"
	if !ok(dir, "config", "--get", key) {
		return nil
	}
	_, err := git(dir, "config", "--unset-all", key)
	return err
}

func currentBranch(dir string) (string, error) {
	out, err := git(dir, "branch", "--show-current")
	return strings.TrimSpace(out), err
}

// IsDirty: tracked files have uncommitted modifications.
func IsDirty(dir string) (bool, error) {
	status, err := git(dir, "status", "--porcelain", "--untracked-files=no")
	return strings.TrimSpace(status) != "", err
}

func hasRemote(dir, name string) bool { return ok(dir, "remote", "get-url", name) }

// ensureClean refuses while tracked files are modified. Untracked files (node_modules, build
// output) don't block a checkout and aren't what "save first" means.
func ensureClean(dir, action string) error {
	dirty, err := IsDirty(dir)
	if err != nil {
		return err
	}
	if dirty {
		return platform.Conflict("Save or discard your edits before " + action)
	}
	return nil
}

// Create fetches origin/<default> when there is a remote, creates a unique content/<slug>
// branch from the latest default branch (DefaultBranch, usually main) and checks it out. Its
// title is the name it was started with, stored on the branch. Local-only projects branch from the local default branch.
func Create(dir, rawTitle string) (*Change, error) { return CreateEnv(dir, rawTitle, nil) }

// CreateEnv is Create with env (from GitHub.GitEnv) authenticating the fetch; nil falls back to
// the user's own git setup.
func CreateEnv(dir, rawTitle string, env []string) (*Change, error) {
	base, err := BranchName(rawTitle)
	if err != nil {
		return nil, err
	}
	current, err := currentBranch(dir)
	if err != nil {
		return nil, err
	}
	live := DefaultBranch(dir)
	onMain := current == live
	// Edits made on the default branch move into the new change; edits on another change must
	// be saved.
	if !onMain {
		if err := ensureClean(dir, "starting a new change"); err != nil {
			return nil, err
		}
	}
	start := live
	if hasRemote(dir, "origin") {
		if _, err := run(dir, env, "fetch", "origin", live); err != nil {
			return nil, err
		}
		start = "origin/" + live
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	branch, err := uniqueBranch(dir, base)
	if err != nil {
		return nil, err
	}
	if _, err := git(dir, "checkout", "-b", branch, start); err != nil {
		// Dirty edits on the default branch that clash with its GitHub copy: start from the local
		// one so the edits are carried; checkpointing on GitHub's default branch is blocked, so
		// refusing would strand them.
		dirty, _ := IsDirty(dir)
		if !onMain || start == live || !dirty {
			return nil, err
		}
		if _, err := git(dir, "checkout", "-b", branch, live); err != nil {
			return nil, platform.Conflict("Save or discard your edits before starting a new change")
		}
	}
	// Best effort: without it an empty draft isn't listed until its first save.
	if tip, err := revParse(dir, "refs/heads/"+branch); err == nil {
		_, _ = git(dir, "config", startKey(branch), tip)
	}
	title, _ := DisplayTitle(rawTitle)
	// Best effort: the draft already exists, and without its name it reads as its branch.
	if _, err := git(dir, "config", "branch."+branch+".orsoTitle", title); err != nil {
		return &Change{Branch: branch, Title: readableBranch(branch)}, nil
	}
	return &Change{Branch: branch, Title: title}, nil
}

// SetDescription stores what a change is for (its GitHub page body once shared); blank clears it.
func SetDescription(dir, branch, text string) error {
	key := "branch." + branch + ".orsoDescription"
	if text = strings.TrimSpace(text); text == "" {
		_, _ = git(dir, "config", "--unset", key)
		return nil
	}
	_, err := git(dir, "config", key, text)
	return err
}

// branchTitle is the name the draft was started with (stored on the branch), else the branch name
// made readable. With no stored name, GET /api/changes swaps in the PR's title when there is one.
func branchTitle(dir, branch string) string {
	if t := storedTitle(dir, branch); t != "" {
		return t
	}
	return readableBranch(branch)
}

// maxTitle: a draft's name becomes its pull request's title, which GitHub caps at 256 characters.
const maxTitle = 256

// Rename stores title as the draft's name, on one line; the branch keeps its name. ifNew is for the
// app naming a draft after its first save: it leaves one not called "New draft" any more as it is,
// drops "New post:" as Create does, and cuts a long title.
func Rename(dir, branch, title string, ifNew bool) (*Change, error) {
	title = strings.Join(strings.Fields(title), " ")
	if ifNew {
		title, _ = DisplayTitle(title)
		if r := []rune(title); len(r) > maxTitle {
			title = string(r[:maxTitle])
		}
	}
	if strings.ContainsFunc(title, unicode.IsControl) {
		return nil, platform.BadReq("The name has characters that can't be used.")
	}
	if title == "" {
		return nil, platform.BadReq("Give the draft a name.")
	}
	if utf8.RuneCountInString(title) > maxTitle {
		return nil, platform.BadReq("The name is too long: use at most 256 characters.")
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	change, err := Get(dir, branch)
	if err != nil || ifNew && storedTitle(dir, branch) != newDraftTitle {
		return change, err
	}
	if _, err := git(dir, "config", "branch."+branch+".orsoTitle", title); err != nil {
		return nil, err
	}
	change.Title = title
	return change, nil
}

// storedTitle is the name stored on branch, "" for a task from before names were stored.
func storedTitle(dir, branch string) string {
	t, _ := git(dir, "config", "--get", "branch."+branch+".orsoTitle")
	return strings.TrimSpace(t)
}

// storedTitles is every branch's stored name, in one git call.
func storedTitles(dir string) map[string]string {
	out, _ := git(dir, "config", "--get-regexp", `^branch\..*\.orsotitle$`)
	names := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		branch, isKey := strings.CutPrefix(key, "branch.")
		branch, hasSuffix := strings.CutSuffix(branch, ".orsotitle")
		if isKey && hasSuffix && strings.TrimSpace(value) != "" {
			names[branch] = strings.TrimSpace(value)
		}
	}
	return names
}

// startKey is where the commit a draft started from is kept.
func startKey(branch string) string { return "branch." + branch + ".orsoStart" }

// isEmptyDraft: nothing was ever saved on a draft orso started. Its place in the default branch alone
// can't tell it from a merged one, so git's log of the branch does: since the start it only moved
// from one commit of the default branch to another, by orso, the assistant or a terminal.
func isEmptyDraft(dir, branch string) bool {
	start, _ := git(dir, "config", "--get", startKey(branch))
	if start = strings.TrimSpace(start); start == "" {
		return false
	}
	if TipIs(dir, branch, start) {
		return true
	}
	moves, _ := git(dir, "reflog", "show", "--format=%H %gs", "refs/heads/"+branch) // newest first
	var onLive map[string]bool
	for _, line := range strings.Split(moves, "\n") {
		tip, how, _ := strings.Cut(strings.TrimSpace(line), " ")
		if tip == start {
			return true
		}
		if strings.HasPrefix(how, "commit") {
			return false
		}
		if onLive == nil {
			onLive = liveCommits(dir)
		}
		if !onLive[tip] {
			return false // someone's work, brought in by a fast-forward
		}
	}
	return false
}

// liveCommits: what the default branch was at some point, here or on GitHub. Not the commits merged into it.
func liveCommits(dir string) map[string]bool {
	live := DefaultBranch(dir)
	set := map[string]bool{}
	for _, ref := range []string{"refs/heads/" + live, "refs/remotes/origin/" + live} {
		out, _ := git(dir, "rev-list", "--first-parent", ref)
		for _, sha := range strings.Fields(out) {
			set[sha] = true
		}
	}
	return set
}

// readableBranch is the branch name made readable: content/fix-hero is "Fix hero".
func readableBranch(branch string) string {
	t := strings.ReplaceAll(strings.TrimPrefix(branch, "content/"), "-", " ")
	r, n := utf8.DecodeRuneInString(t)
	return string(unicode.ToUpper(r)) + t[n:]
}

// Get loads a change branch with its title.
func Get(dir, branch string) (*Change, error) {
	if !IsTaskBranch(dir, branch) {
		return nil, platform.BadReq("not a change branch")
	}
	if !branchExists(dir, branch) {
		return nil, platform.Enoent("no such branch: " + branch)
	}
	return &Change{Branch: branch, Title: branchTitle(dir, branch)}, nil
}

// Active is the current branch when it is a task, else nil.
func Active(dir string) (*Change, error) {
	branch, err := currentBranch(dir)
	if err != nil {
		return nil, err
	}
	if !IsTaskBranch(dir, branch) {
		return nil, nil
	}
	return &Change{Branch: branch, Title: branchTitle(dir, branch)}, nil
}

// RequireOpened guards an edit to content, settings or design: a GitHub project (repo set) needs an
// active change; a local-only one also saves on the branch it is on. Either way it must be the
// branch the editor opened. Returns that branch.
func RequireOpened(p platform.Project, opened string) (string, error) {
	active, err := Active(p.Dir)
	if err != nil {
		return "", err
	}
	current := ""
	switch {
	case active != nil:
		current = active.Branch
	case p.RepoErr != nil:
		return "", p.RepoErr
	case p.Repo != "":
		return "", platform.ChangeRequired("Start a change first — the live site can't be edited directly")
	default:
		current = platform.CurrentBranch(p.Dir)
	}
	if current != opened {
		return "", platform.Conflict(fmt.Sprintf("The project is now on %s; the entry was opened on %s", current, opened)).WithReason("branch_changed")
	}
	return current, nil
}

// List: local task branches whose tip is not in main, and drafts with nothing saved yet, newest tip
// first. A picked-up branch whose tip is in main is unmarked: it is no longer a task.
func List(dir string) ([]Change, error) {
	live := "refs/heads/" + DefaultBranch(dir)
	marked := markedBranches(dir)
	args := []string{"for-each-ref", "--sort=-committerdate", "--format=%(refname:short)\t%(committerdate:unix)", "refs/heads/content/"}
	for _, b := range marked {
		args = append(args, "refs/heads/"+b)
	}
	out, _ := git(dir, args...)
	names := storedTitles(dir)
	list := []Change{}
	for _, line := range strings.Split(out, "\n") {
		branch, ts, found := strings.Cut(strings.TrimSpace(line), "\t")
		if !found {
			continue
		}
		pickedUp := false
		for _, m := range marked {
			pickedUp = pickedUp || m == branch
		}
		if !strings.HasPrefix(branch, "content/") && !pickedUp {
			continue
		}
		// Tip reachable from the default branch: already merged, unless nothing was saved on it yet.
		if ok(dir, "merge-base", "--is-ancestor", branch, live) && !isEmptyDraft(dir, branch) {
			if pickedUp {
				_ = unmarkTask(dir, branch) // best effort: the next list tries again
			}
			continue
		}
		c := Change{Branch: branch, Title: readableBranch(branch)}
		if name := names[branch]; name != "" {
			c.Title = name
		}
		if n, err := strconv.ParseInt(ts, 10, 64); err == nil {
			c.LastEdited = &n
		}
		list = append(list, c)
	}
	return list, nil
}

// Switch checks out branch when the working tree is clean. Like every checkout here it holds the
// repo lock: an update decides how to move a branch by which one is checked out.
func Switch(dir, branch string) (*Change, error) {
	if !IsTaskBranch(dir, branch) {
		return nil, platform.BadReq("branch must be a content/* change")
	}
	if !branchExists(dir, branch) {
		return nil, platform.Enoent("no such change: " + branch)
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	if err := ensureClean(dir, "switching drafts"); err != nil {
		return nil, err
	}
	if _, err := run(dir, allowCheckout, "checkout", branch); err != nil {
		return nil, err
	}
	return &Change{Branch: branch, Title: branchTitle(dir, branch)}, nil
}

// LeaveToMain checks out the default branch (the live site) and keeps the change branch. No-op
// when already on it; needs a clean tree.
func LeaveToMain(dir string) error {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	live := DefaultBranch(dir)
	current, err := currentBranch(dir)
	if err != nil || current == "" || current == live {
		return err
	}
	if err := ensureClean(dir, "returning to the live site"); err != nil {
		return err
	}
	_, err = run(dir, allowCheckout, "checkout", live)
	return err
}

// HasEdits: branch has saved work the default branch lacks (GitHub's copy as last fetched, else
// the local one): its files differ from where they meet. Unknown counts as having edits.
func HasEdits(dir, branch string) bool {
	live := DefaultBranch(dir)
	base := "refs/heads/" + live
	if remote := "refs/remotes/origin/" + live; ok(dir, "rev-parse", "--verify", "--quiet", remote) {
		base = remote
	}
	// diff --quiet exits 0 for no difference, 1 for a difference, >1 on errors.
	return !ok(dir, "diff", "--quiet", base+"...refs/heads/"+branch)
}

func checkDiscard(dir, branch string) error {
	if !strings.HasPrefix(branch, "content/") {
		return platform.BadReq("branch must be a content/* change")
	}
	if !branchExists(dir, branch) {
		return platform.Enoent("no such change: " + branch)
	}
	return nil
}

// Discard deletes a change's local branch, unmerged work and all, checking out the default branch first
// when it is checked out (which needs a clean tree). Reports whether the checkout moved.
func Discard(dir, branch string) (bool, error) {
	if err := checkDiscard(dir, branch); err != nil {
		return false, err
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	current, err := currentBranch(dir)
	if err != nil {
		return false, err
	}
	left := current == branch
	if left {
		if err := ensureClean(dir, "deleting this change"); err != nil {
			return false, err
		}
		if _, err := run(dir, allowCheckout, "checkout", DefaultBranch(dir)); err != nil {
			return false, err
		}
	}
	// -D: the work was never merged. Its branch.<name>.* config goes too.
	_, err = git(dir, "branch", "-D", branch)
	return left, err
}
