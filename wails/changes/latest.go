package changes

// Get latest (src/changes/mod.rs get_latest*): fetch the default branch (origin/main usually),
// fast-forward the local one and merge it into every open change, all or nothing.

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// Update is the outcome of GetLatest.
type Update struct {
	// The wire names stay mainUpdated/mainDiverged whatever the default branch is called.
	MainUpdated  bool     `json:"mainUpdated"`  // the local default branch moved forward to its GitHub copy
	MainDiverged bool     `json:"mainDiverged"` // the local default branch has commits its GitHub copy lacks; left as is
	Updated      []Change `json:"updated"`      // changes that now include the latest default branch
	Conflicts    []Change `json:"conflicts"`    // changes whose merge conflicts; left as they were
	Skipped      *Change  `json:"skipped"`      // the checked-out change, left for an agent's turn
}

// CheckGitVersion: merge-tree --write-tree needs git 2.38+. version is `git --version` output.
func CheckGitVersion(version string) error {
	found := ""
	if rest, ok := strings.CutPrefix(strings.TrimSpace(version), "git version "); ok {
		if f := strings.Fields(rest); len(f) > 0 {
			found = f[0]
		}
	}
	parts := strings.Split(found, ".")
	if len(parts) >= 2 {
		major, e1 := strconv.ParseUint(parts[0], 10, 32)
		minor, e2 := strconv.ParseUint(parts[1], 10, 32)
		if e1 == nil && e2 == nil && (major > 2 || major == 2 && minor >= 38) {
			return nil
		}
	}
	shown := found
	if shown == "" {
		shown = strings.TrimSpace(version)
	}
	return platform.GitErr(fmt.Sprintf("Get latest needs git 2.38 or newer (found %s) — update git and try again", shown))
}

// GetLatest fetches the default branch, origin/main usually (with env, the GitHub auth),
// fast-forwards the local one and
// merges it into every open change branch. Merges are commits by the repo's identity (never a
// rebase). Conflicting branches are reported and left untouched. Every merge is computed first
// (objects only); the refs then move in one atomic update-ref transaction and, last, the
// checked-out branch fast-forwards. Any failure before that leaves every ref where it was.
func GetLatest(dir string, env []string) (*Update, error) { return getLatest(dir, env, false) }

// GetLatestLeavingCheckout is GetLatest without touching the working tree: the checked-out
// branch is left as it is (Skipped when it needed the latest). For while an agent runs a turn.
func GetLatestLeavingCheckout(dir string, env []string) (*Update, error) {
	return getLatest(dir, env, true)
}

type refMove struct{ branch, old, new string }

func getLatest(dir string, env []string, leaveCheckout bool) (*Update, error) {
	version, err := git(dir, "--version")
	if err != nil {
		return nil, err
	}
	if err := CheckGitVersion(version); err != nil {
		return nil, err
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	if !leaveCheckout {
		if err := ensureClean(dir, "syncing with the live site"); err != nil {
			return nil, err
		}
	}
	current, err := currentBranch(dir)
	if err != nil {
		return nil, err
	}
	live := DefaultBranch(dir)
	main, err := revParse(dir, "refs/heads/"+live)
	if err != nil {
		return nil, err
	}
	update := &Update{Updated: []Change{}, Conflicts: []Change{}}
	var plan []refMove

	base := main
	if hasRemote(dir, "origin") {
		if _, err := run(dir, env, "fetch", "origin", live); err != nil {
			return nil, err
		}
		remote, err := revParse(dir, "refs/remotes/origin/"+live)
		if err != nil {
			return nil, err
		}
		switch {
		case remote == main || isAncestor(dir, remote, main):
		case isAncestor(dir, main, remote):
			update.MainUpdated = true
			plan = append(plan, refMove{live, main, remote})
			base = remote
		default:
			update.MainDiverged = true
			base = remote
		}
	}

	branches, err := changeBranches(dir)
	if err != nil {
		return nil, err
	}
	for _, branch := range branches {
		tip, err := revParse(dir, "refs/heads/"+branch)
		if err != nil {
			return nil, err
		}
		target, conflict, err := planMerge(dir, tip, base, live, branch == current)
		if err != nil {
			return nil, err
		}
		change := Change{Branch: branch, Title: branchTitle(dir, branch)}
		switch {
		case target == "" && !conflict: // up to date
		case leaveCheckout && branch == current:
			update.Skipped = &change
		case conflict:
			update.Conflicts = append(update.Conflicts, change)
		default:
			plan = append(plan, refMove{branch, tip, target})
			update.Updated = append(update.Updated, change)
		}
	}

	if leaveCheckout {
		// Only the default branch can still be here: the checked-out branch was skipped above.
		kept := plan[:0]
		for _, m := range plan {
			if m.branch == current {
				update.MainUpdated = false
				update.Skipped = &Change{Branch: current, Title: branchTitle(dir, current)}
				continue
			}
			kept = append(kept, m)
		}
		plan = kept
	}
	if err := apply(dir, current, plan, live); err != nil {
		return nil, err
	}
	return update, nil
}

// changeBranches lists local content/* branch names.
func changeBranches(dir string) ([]string, error) {
	out, err := git(dir, "for-each-ref", "--format=%(refname:short)", "refs/heads/content/")
	if err != nil {
		return nil, err
	}
	var list []string
	for _, b := range strings.Split(out, "\n") {
		if b = strings.TrimSpace(b); strings.HasPrefix(b, "content/") {
			list = append(list, b)
		}
	}
	return list, nil
}

// planMerge: what getting base into tip takes; target "" with conflict false is up to date.
// merge-tree computes the tree and commit-tree records it with both parents (objects, no refs).
func planMerge(dir, tip, base, live string, active bool) (target string, conflict bool, err error) {
	if isAncestor(dir, base, tip) {
		return "", false, nil
	}
	if isAncestor(dir, tip, base) {
		// Already merged into the default branch (not an open change) — unless it is the active change with
		// no work of its own yet, which simply catches up.
		if active {
			return base, false, nil
		}
		return "", false, nil
	}
	tree, err := mergeTree(dir, tip, base)
	if err != nil || tree == "" {
		return "", tree == "" && err == nil, err
	}
	commit, err := git(dir, "commit-tree", tree, "-p", tip, "-p", base, "-m", "Get latest from "+live)
	return strings.TrimSpace(commit), false, err
}

// apply refuses first if the checked-out branch's update would clobber untracked files, then
// moves every other ref in one transaction, then fast-forwards the checked-out branch (rolling
// the transaction back if that fails).
func apply(dir, current string, plan []refMove, live string) error {
	var active *refMove
	var others []refMove
	for i := range plan {
		if plan[i].branch == current {
			active = &plan[i]
		} else {
			others = append(others, plan[i])
		}
	}
	if active != nil {
		if err := ensureNoUntrackedInTheWay(dir, active.new, live); err != nil {
			return err
		}
	}
	if err := updateRefs(dir, others, false); err != nil {
		return err
	}
	if active != nil {
		if _, err := git(dir, "merge", "--ff-only", active.new); err != nil {
			_ = updateRefs(dir, others, true)
			return err
		}
		followStart(dir, *active)
	}
	return nil
}

// ensureNoUntrackedInTheWay: untracked files the fast-forward to target would overwrite.
// incomingName names what is coming in for the message (the default branch).
func ensureNoUntrackedInTheWay(dir, target, incomingName string) error {
	untracked, err := git(dir, "ls-files", "--others", "--exclude-standard")
	if err != nil || strings.TrimSpace(untracked) == "" {
		return err
	}
	incoming, err := git(dir, "diff", "--name-only", "--diff-filter=A", "HEAD", target)
	if err != nil {
		return err
	}
	added := map[string]bool{}
	for _, f := range strings.Split(incoming, "\n") {
		added[strings.TrimSpace(f)] = true
	}
	var blocking []string
	for _, f := range strings.Split(untracked, "\n") {
		if f = strings.TrimSpace(f); f != "" && added[f] {
			blocking = append(blocking, f)
		}
	}
	if len(blocking) == 0 {
		return nil
	}
	return platform.Conflict("The latest " + incomingName + " adds files you already have uncommitted copies of: " +
		strings.Join(blocking, ", ") + " — move or delete them, then try again")
}

// updateRefs moves refs in one atomic `git update-ref --stdin` transaction; back undoes moves.
func updateRefs(dir string, moves []refMove, back bool) error {
	if len(moves) == 0 {
		return nil
	}
	var in strings.Builder
	in.WriteString("start\n")
	for _, m := range moves {
		to, from := m.new, m.old
		if back {
			to, from = from, to
		}
		fmt.Fprintf(&in, "update refs/heads/%s %s %s\n", m.branch, to, from)
	}
	in.WriteString("prepare\ncommit\n")
	cmd, err := platform.GitCommand("-c", "core.hooksPath=/dev/null", "update-ref", "--stdin")
	if err != nil {
		return err
	}
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(in.String())
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return platform.GitErr("could not update the change branches (nothing was changed): " + strings.TrimSpace(stderr.String()))
	}
	return nil
}

// mergeTree is the merged tree of ours and theirs, or "" when they conflict.
func mergeTree(dir, ours, theirs string) (string, error) {
	status, out, stderr, err := gitRaw(dir, nil, nil, "merge-tree", "--write-tree", ours, theirs)
	switch {
	case err != nil:
		return "", err
	case status == 0:
		line, _, _ := strings.Cut(string(out), "\n")
		return strings.TrimSpace(line), nil
	case status == 1:
		return "", nil
	}
	return "", platform.GitErr(fmt.Sprintf("git merge-tree failed (exit status: %d): %s", status, strings.TrimSpace(string(stderr))))
}

func revParse(dir, rev string) (string, error) {
	out, err := git(dir, "rev-parse", "--verify", rev)
	return strings.TrimSpace(out), err
}

func isAncestor(dir, ancestor, descendant string) bool {
	return ok(dir, "merge-base", "--is-ancestor", ancestor, descendant)
}

// NeedsLatest: whether Get latest would change anything. remoteMain is GitHub's tip of the
// default branch (DefaultBranch), "" for a project without a remote. Unreadable state counts as
// yes.
func NeedsLatest(dir, remoteMain string) bool {
	main, err := revParse(dir, "refs/heads/"+DefaultBranch(dir))
	if err != nil {
		return true
	}
	if remoteMain != "" && remoteMain != main && !isAncestor(dir, remoteMain, main) {
		return true
	}
	branches, err := changeBranches(dir)
	if err != nil {
		return true
	}
	for _, b := range branches {
		if !isAncestor(dir, main, b) {
			return true
		}
	}
	return false
}

// TipIs: branch's tip is exactly sha (there is nothing local to push).
func TipIs(dir, branch, sha string) bool {
	if sha == "" {
		return false
	}
	tip, err := revParse(dir, "refs/heads/"+branch)
	return err == nil && tip == sha
}

// Pulled is the outcome of PullMain: whether the local default branch moved, and why not.
type Pulled struct {
	Updated bool   `json:"updated"`
	Reason  string `json:"reason,omitempty"` // no-remote, unreachable, up-to-date, diverged, unsaved-edits or busy
	// Drafts that now hold GitHub's default branch too; the route fills it in (updateDraftsOnOpen).
	Drafts []DraftUpdate `json:"drafts,omitempty"`
}

// PullMain fast-forwards the local default branch to GitHub's when it can, without checking
// anything out: opening a project shows the live site as it is now (F1.1). A diverged branch
// (F1.2), a checked-out one with unsaved edits, or an unreachable GitHub (F1.3) leaves it as is.
// leaveCheckout (an agent's turn is running) leaves a checked-out default branch alone too.
func PullMain(dir string, env []string, leaveCheckout bool) (*Pulled, error) {
	if !hasRemote(dir, "origin") {
		return &Pulled{Reason: "no-remote"}, nil
	}
	live := DefaultBranch(dir)
	// Outside the repo lock: the fetch writes only origin's ref, and offline it takes the whole limit.
	if fetchWithin(dir, env, pullMainFetchLimit, "fetch", "origin", live) != nil {
		return &Pulled{Reason: "unreachable"}, nil
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	main, err := revParse(dir, "refs/heads/"+live)
	if err != nil {
		return nil, err
	}
	remote, err := revParse(dir, "refs/remotes/origin/"+live)
	if err != nil {
		return nil, err
	}
	switch {
	case remote == main || isAncestor(dir, remote, main):
		return &Pulled{Reason: "up-to-date"}, nil
	case !isAncestor(dir, main, remote):
		return &Pulled{Reason: "diverged"}, nil
	}
	current, err := currentBranch(dir)
	if err != nil {
		return nil, err
	}
	if !IsDefaultBranch(current, live) {
		// Never a checkout: the writer stays on their draft.
		return &Pulled{Updated: true}, updateRefs(dir, []refMove{{live, main, remote}}, false)
	}
	if leaveCheckout {
		return &Pulled{Reason: "busy"}, nil
	}
	if dirty, err := IsDirty(dir); err != nil || dirty {
		return &Pulled{Reason: "unsaved-edits"}, err
	}
	if _, err := git(dir, "merge", "--ff-only", remote); err != nil {
		return nil, err
	}
	return &Pulled{Updated: true}, nil
}

// pullMainFetchLimit: opening a project waits for this fetch, so an unreachable GitHub costs
// at most this long (git fetch has no timeout of its own).
const pullMainFetchLimit = 5 * time.Second

// fetchWithin runs git without hooks or credential prompts. At limit its whole process group
// gets SIGTERM (git removes its lock files on that, not on SIGKILL), then SIGKILL, so no
// transport helper is left holding the connection.
func fetchWithin(dir string, env []string, limit time.Duration, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd, err := platform.GitCommandContext(ctx, append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...)
	if err != nil {
		return err
	}
	cmd.Dir = dir
	cmd.Env = append(append(cmd.Env, env...), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GCM_INTERACTIVE=never")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return err
}
