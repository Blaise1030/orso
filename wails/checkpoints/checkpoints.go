// Package checkpoints is the port of src/checkpoints plus the history half of src/git.rs:
// the list of saved turns, their diffs, restore, and the turn-end commit (FinishTurn).
package checkpoints

import (
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/platform"
)

const (
	summaryMax       = 72
	commitPrefix     = "COMMIT:"
	checkpointPrefix = "checkpoint: "
)

// Checkpoint is {sha, summary, author, ts, avatarUrl?, published?}.
type Checkpoint struct {
	Sha       string  `json:"sha"`
	Summary   string  `json:"summary"`
	Author    string  `json:"author"`
	Ts        int64   `json:"ts"`
	AvatarURL *string `json:"avatarUrl,omitempty"`
	// In the timeline (Log): whether the checkpoint is on main, i.e. it went out.
	Published *bool `json:"published,omitempty"`
}

// CommitMessage is the one-line subject for a turn-end checkpoint: a trailing "COMMIT: …" line,
// else the first reply line, else a short list of changed paths.
func CommitMessage(summary *string, changed []string) string {
	text := ""
	if summary != nil {
		text = strings.TrimSpace(*summary)
	}
	if line, ok := commitConventionLine(text); ok {
		return truncateSummary(line)
	}
	if text != "" {
		if first := strings.TrimSpace(strings.SplitN(text, "\n", 2)[0]); first != "" {
			return truncateSummary(first)
		}
	}
	paths := changed[:min(3, len(changed))]
	return "Update " + strconv.Itoa(len(changed)) + " files: " + strings.Join(paths, ", ")
}

// CheckpointSubjectFromDraft: a COMMIT: line, else a single short line, else ok=false.
func CheckpointSubjectFromDraft(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	if line, ok := commitConventionLine(text); ok {
		return truncateSummary(line), true
	}
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 1 && len([]rune(lines[0])) <= summaryMax {
		return lines[0], true
	}
	return "", false
}

// commitConventionLine is the last non-empty "COMMIT: <subject>" line (prefix case-insensitive).
func commitConventionLine(summary string) (string, bool) {
	lines := strings.Split(summary, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if len(t) >= len(commitPrefix) && strings.EqualFold(t[:len(commitPrefix)], commitPrefix) {
			if rest := strings.TrimSpace(t[len(commitPrefix):]); rest != "" {
				return rest, true
			}
		}
	}
	return "", false
}

func truncateSummary(line string) string {
	r := []rune(line)
	if len(r) <= summaryMax {
		return line
	}
	return string(r[:summaryMax-1]) + "…"
}

// GithubAvatar is the avatar for GitHub's {id}+{login}@users.noreply.github.com address.
func GithubAvatar(email string) *string {
	local, ok := strings.CutSuffix(strings.TrimSpace(email), "@users.noreply.github.com")
	if !ok {
		return nil
	}
	id, login, ok := strings.Cut(local, "+")
	if !ok || id == "" || login == "" || strings.Trim(id, "0123456789") != "" {
		return nil
	}
	url := "https://avatars.githubusercontent.com/u/" + id + "?v=4"
	return &url
}

func git(dir string, args ...string) (string, error) { return platform.Run(dir, args...) }

// ChangedPaths lists paths with local modifications (destination path for renames).
func ChangedPaths(dir string) ([]string, error) {
	out, err := git(dir, "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 4 {
			continue
		}
		p := strings.TrimSpace(line[3:])
		if i := strings.LastIndex(p, " -> "); i >= 0 {
			p = p[i+4:]
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// Create commits the whole working tree as "checkpoint: <summary>" (src/git.rs checkpoint);
// nil when there was nothing to commit.
func Create(dir, summary string) (*Checkpoint, error) {
	sha, err := platform.CheckpointSHA(dir, summary)
	if err != nil || sha == "" {
		return nil, err
	}
	out, err := git(dir, "show", "-s", "--format=%H%x1f%ct%x1f%an%x1f%ae%x1f%s", sha)
	if err != nil {
		return nil, err
	}
	cp, _ := parseLogLine(strings.TrimSpace(out))
	return cp, nil
}

func parseLogLine(line string) (*Checkpoint, bool) {
	f := strings.SplitN(line, "\x1f", 5)
	if len(f) < 4 {
		return nil, false
	}
	ts, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return nil, false
	}
	subject := ""
	if len(f) == 5 {
		subject = f[4]
	}
	return &Checkpoint{Sha: f[0], Ts: ts, Author: f[2], AvatarURL: GithubAvatar(f[3]),
		Summary: strings.TrimPrefix(subject, checkpointPrefix)}, true
}

// scopePathspec limits a command to scope (a folder like "site"); "" or "." is the whole tree.
func scopePathspec(scope string) []string {
	scope = strings.TrimRight(scope, "/")
	if scope == "" || scope == "." {
		return nil
	}
	return []string{"--", ":(literal)" + scope}
}

// Log lists the current branch's commits newest first, only those touching scope when set.
func Log(dir, scope string) ([]Checkpoint, error) {
	// While managed git downloads a failed rev-parse is no answer ("no commits yet").
	if err := platform.GitIsReady(); err != nil {
		return nil, err
	}
	list := []Checkpoint{}
	if Head(dir) == nil {
		return list, nil
	}
	out, err := git(dir, append([]string{"log", "--format=%H%x1f%ct%x1f%an%x1f%ae%x1f%s"}, scopePathspec(scope)...)...)
	if err != nil {
		return nil, err
	}
	var unpublished map[string]bool // nil without a local default branch
	live := "refs/heads/" + platform.DefaultBranch(dir)
	if _, err := git(dir, "rev-parse", "--verify", "--quiet", live); err == nil {
		revs, err := git(dir, "rev-list", "HEAD", "^"+live)
		if err != nil {
			return nil, err
		}
		unpublished = map[string]bool{}
		for _, s := range strings.Fields(revs) {
			unpublished[s] = true
		}
	}
	for _, line := range strings.Split(out, "\n") {
		cp, ok := parseLogLine(line)
		if !ok {
			continue
		}
		if unpublished != nil {
			published := !unpublished[cp.Sha]
			cp.Published = &published
		}
		list = append(list, *cp)
	}
	return list, nil
}

// Head is the full sha of HEAD, nil before the first commit.
func Head(dir string) *string {
	out, err := git(dir, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return nil
	}
	s := strings.TrimSpace(out)
	return &s
}

// resolve validates a client sha (hex only, so never an option or ref expression) and resolves
// it to a full commit reachable from HEAD.
func resolve(dir, sha string) (string, error) {
	if err := platform.GitIsReady(); err != nil {
		return "", err
	}
	if len(sha) < 4 || len(sha) > 40 || strings.Trim(strings.ToLower(sha), "0123456789abcdef") != "" {
		return "", platform.BadReq("sha must be 4-40 hex characters")
	}
	out, err := git(dir, "rev-parse", "--verify", "--quiet", sha+"^{commit}")
	if err != nil {
		return "", platform.Enoent("no such checkpoint: " + sha)
	}
	full := strings.TrimSpace(out)
	if _, err := git(dir, "merge-base", "--is-ancestor", full, "HEAD"); err != nil {
		return "", platform.Enoent("no such checkpoint: " + sha)
	}
	return full, nil
}

// Diff is the unified diff a commit introduced, limited to scope.
func Diff(dir, sha, scope string) (string, error) {
	full, err := resolve(dir, sha)
	if err != nil {
		return "", err
	}
	return git(dir, append([]string{"show", "--format=", "--patch", "--no-color", "--no-ext-diff", "--no-textconv", full}, scopePathspec(scope)...)...)
}

// Restore resets the working tree to sha (reset --hard + clean -fd; ignored files survive).
func Restore(dir, sha string) (string, error) {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	full, err := resolve(dir, sha)
	if err != nil {
		return "", err
	}
	if _, err := git(dir, "reset", "--hard", full); err != nil {
		return "", err
	}
	_, err = git(dir, "clean", "-fd")
	return full, err
}

// RequireChange rejects edits on the default branch (the live site) for GitHub projects;
// local-only projects may edit it.
func RequireChange(p platform.Project) error {
	if p.Repo == "" {
		return nil
	}
	if platform.CurrentBranch(p.Dir) == platform.DefaultBranch(p.Dir) {
		return platform.ChangeRequired("Start a change first — the live site can't be edited directly")
	}
	return nil
}

// TurnOutcome is what a turn end did: Committed (with sorted Files), Blocked, or neither.
type TurnOutcome struct {
	Committed *Checkpoint
	Files     []string
	Blocked   string
}

var turnLocks sync.Map // project id -> *sync.Mutex

// FinishTurn checkpoints the agent's edits at the end of a chat turn, serialised per project,
// emitting checkpoint.blocked / checkpoint.created. pendingUpdate (changes::finish_pending_update,
// nil for none) runs in the background once the turn's edits are saved.
func FinishTurn(events *platform.EventBus, projects platform.Projects, projectID string, summary *string, pendingUpdate func(projectID string)) (TurnOutcome, error) {
	l, _ := turnLocks.LoadOrStore(projectID, &sync.Mutex{})
	l.(*sync.Mutex).Lock()
	defer l.(*sync.Mutex).Unlock()
	p, err := projects.Get(projectID)
	if err != nil {
		return TurnOutcome{}, err
	}
	if err := RequireChange(p); err != nil {
		// A turn that only talked (no edits) on main is fine.
		if dirty, derr := changes.IsDirty(p.Dir); derr != nil || !dirty {
			return TurnOutcome{}, derr
		}
		events.Emit("checkpoint.blocked", map[string]any{"projectId": projectID, "reason": err.Error()})
		return TurnOutcome{Blocked: err.Error()}, nil
	}
	files, err := ChangedPaths(p.Dir)
	if err != nil {
		return TurnOutcome{}, err
	}
	message := CommitMessage(summary, files)
	sort.Strings(files)
	cp, err := Create(p.Dir, message)
	if err != nil {
		return TurnOutcome{}, err
	}
	if pendingUpdate != nil {
		go pendingUpdate(projectID)
	}
	if cp == nil {
		return TurnOutcome{}, nil
	}
	events.Emit("checkpoint.created", map[string]any{"projectId": projectID, "sha": cp.Sha,
		"summary": cp.Summary, "author": cp.Author, "ts": cp.Ts, "avatarUrl": cp.AvatarURL})
	return TurnOutcome{Committed: cp, Files: files}, nil
}
