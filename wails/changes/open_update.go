package changes

// Opening a project brings GitHub's main into its drafts, quietly and only where it is safe, and
// Undo takes it out again (#605). Get latest (latest.go) is the writer asking for the same: it
// saves edits first and opens conflicts, which this never does.

import (
	"log"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// DraftUpdate is a draft moved on opening: Commit is its new tip, which Undo sends back.
type DraftUpdate struct {
	Branch string `json:"branch"`
	Title  string `json:"title"`
	Commit string `json:"commit"`
}

// updatedKey is where a draft's last such update is kept, as "<old tip> <new tip> <main>". In the
// repo's config, so it survives a daemon restart and goes when the branch is deleted.
func updatedKey(branch string) string { return "branch." + branch + ".orsoUpdated" }

func lastUpdate(dir, branch string) (from, to, main string) {
	v, _ := git(dir, "config", "--get", updatedKey(branch))
	if f := strings.Fields(v); len(f) == 3 {
		return f[0], f[1], f[2]
	}
	return "", "", ""
}

// updateDraftsOnOpen runs after PullMain fetched. It never fails the opening: what can't be done
// before deadline is left for the next one, or for Get latest.
func (s *Service) updateDraftsOnOpen(id string, p platform.Project, deadline time.Time) []DraftUpdate {
	main, err := revParse(p.Dir, "refs/remotes/origin/"+DefaultBranch(p.Dir))
	if err != nil {
		return nil
	}
	// A Get latest or a push is running, and may be waiting on GitHub: don't wait for it. Held from
	// here on, so no draft is shared between asking about it and moving it.
	if !s.updates.TryLock() {
		return nil
	}
	defer s.updates.Unlock()
	if len(s.Conflicts.List(id)) > 0 {
		return nil
	}
	ready := s.notInReview(p, draftsWithout(p.Dir, main), deadline)
	updated, err := updateDrafts(p.Dir, main, ready, func() bool { return s.anyRunning(id) }, deadline)
	if err != nil {
		log.Printf("orso: cannot update every draft of %s on opening it: %v", id, err)
	}
	return updated
}

// draftsWithout lists the drafts that lack main, except those this main was already brought into
// and that no longer hold it: the writer undid that.
func draftsWithout(dir, main string) []string {
	branches, _ := changeBranches(dir)
	var list []string
	for _, b := range branches {
		if _, _, tried := lastUpdate(dir, b); tried != main && !isAncestor(dir, main, "refs/heads/"+b) {
			list = append(list, b)
		}
	}
	return list
}

// notInReview: which of branches surely have no pull request past the draft stage. New commits on
// one could dismiss its approval, so those are left to Get latest. A branch never pushed has none;
// the others count only when GitHub says so by deadline.
func (s *Service) notInReview(p platform.Project, branches []string, deadline time.Time) map[string]bool {
	ready := map[string]bool{}
	var pushed []string
	for _, b := range branches {
		if p.Repo != "" && mayBeOnGitHub(p.Dir, b) {
			pushed = append(pushed, b)
		} else {
			ready[b] = true
		}
	}
	left := time.Until(deadline)
	if len(pushed) == 0 || left <= 0 {
		return ready
	}
	type answer struct {
		refs []*PRRef
		all  bool
	}
	got, err, ok := within(left, func() (answer, error) {
		if !s.GitHub.SignedIn() {
			return answer{}, notSignedIn()
		}
		refs, all := s.GitHub.PRStates(p.Repo, pushed, left)
		return answer{refs, all}, nil
	})
	if !ok || err != nil || len(got.refs) != len(pushed) {
		return ready
	}
	for i, b := range pushed {
		if ref := got.refs[i]; ref == nil {
			ready[b] = got.all // nil is "no pull request" only when GitHub answered for every branch
		} else {
			// A merged pull request for other commits belongs to an earlier draft of that name.
			ready[b] = ref.State == PRDraft || ref.State == PRClosed || ref.State == PRMerged && !PRMatches(p.Dir, b, ref.HeadSHA)
		}
	}
	return ready
}

// mayBeOnGitHub: b was pushed, as far as this clone knows. A single-branch clone keeps no
// origin/<b>, and a prune drops it, but the upstream set by the push stays.
func mayBeOnGitHub(dir, b string) bool {
	upstream, _ := git(dir, "config", "--get", "branch."+b+".merge")
	return WasPushed(dir, b) || strings.TrimSpace(upstream) == "refs/heads/"+b
}

// updateDrafts merges main into each draft that takes it cleanly, of those in ready. The
// checked-out draft moves with its files, and only when nothing in it is unsaved and no agent
// works in it (agentIn). updated is right even with an error.
func updateDrafts(dir, main string, ready map[string]bool, agentIn func() bool, deadline time.Time) (updated []DraftUpdate, err error) {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	current, err := currentBranch(dir)
	if err != nil || current == "" { // no branch checked out: maybe one of the drafts is being rebased
		return nil, err
	}
	elsewhere, err := otherWorktrees(dir, current)
	if err != nil {
		return nil, err
	}
	inUse := func() bool { return agentIn() || !untouched(dir) }
	live := DefaultBranch(dir)
	var others []refMove
	var open *refMove
	for _, b := range draftsWithout(dir, main) {
		if !ready[b] || elsewhere[b] || time.Now().After(deadline) {
			continue
		}
		if b == current && inUse() {
			continue
		}
		tip, err := revParse(dir, "refs/heads/"+b)
		if err != nil {
			return nil, err
		}
		// It only writes objects, so one still waiting on a commit-signing prompt can be left behind.
		target, planErr, _ := within(time.Until(deadline), func() (string, error) {
			t, _, err := planMerge(dir, tip, main, live, b == current)
			return t, err
		})
		if planErr != nil {
			log.Printf("orso: cannot update %s: %v", b, planErr)
		}
		if target == "" {
			continue // it conflicts, has nothing of its own, or took too long
		}
		if m := (refMove{b, tip, target}); b == current {
			open = &m
		} else {
			others = append(others, m)
		}
	}
	move := func(moves []refMove, apply func() error) error {
		// Recorded first, so no draft is ever moved without its Undo.
		err := record(dir, moves, main)
		if err == nil {
			err = apply()
		}
		if err != nil {
			for _, m := range moves {
				_, _ = git(dir, "config", "--unset", updatedKey(m.branch))
			}
			return err
		}
		for _, m := range moves {
			followStart(dir, m)
			updated = append(updated, DraftUpdate{m.branch, branchTitle(dir, m.branch), m.new})
		}
		return nil
	}
	// Merging took a while, and a terminal doesn't take the lock: which drafts are checked out
	// decides how each one moves, so if that changed, leave them all for the next opening.
	now, err := currentBranch(dir)
	if err != nil || now != current {
		return nil, err
	}
	if again, err := otherWorktrees(dir, current); err != nil || !maps.Equal(again, elsewhere) {
		return nil, err
	}
	if err := move(others, func() error { return updateRefs(dir, others, false) }); err != nil {
		return updated, err
	}
	if open == nil || inUse() { // asked again: the writer may have kept typing
		return updated, nil
	}
	// merge moves whatever is checked out, so look once more right before it.
	if now, err := currentBranch(dir); err != nil || now != current {
		return updated, err
	}
	return updated, move([]refMove{*open}, func() error {
		// Plain --ff-only would replace an ignored file (a local .env) that main now has.
		_, err := git(dir, "merge", "--ff-only", "--no-overwrite-ignore", open.new)
		return err
	})
}

func record(dir string, moves []refMove, main string) error {
	for _, m := range moves {
		if _, err := git(dir, "config", updatedKey(m.branch), m.old+" "+m.new+" "+main); err != nil {
			return err
		}
	}
	return nil
}

// untouched: the checkout is exactly its commit, new files included. Stricter than ensureClean,
// since nobody asked for this change: a new entry not saved yet counts as unsaved.
func untouched(dir string) bool {
	status, err := git(dir, "status", "--porcelain", "--untracked-files=normal")
	return err == nil && strings.TrimSpace(status) == ""
}

// otherWorktrees: the branches checked out in a worktree other than dir's, whose files a ref move
// would leave behind.
func otherWorktrees(dir, current string) (map[string]bool, error) {
	out, err := git(dir, "for-each-ref", "--format=%(refname:short)%00%(worktreepath)", "refs/heads/content/")
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if b, path, _ := strings.Cut(line, "\x00"); path != "" && b != current {
			in[b] = true
		}
	}
	return in, nil
}

// undoUpdates puts each draft back where it was before the update that made commit its tip. One
// that changed since stays as it is, as do those in busy and one whose update is on GitHub: the
// next share would only bring it back.
func undoUpdates(dir string, drafts map[string]string, busy map[string]bool, leaveCheckout bool) (undone, kept []string, err error) {
	undone, kept = []string{}, []string{}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	branches, err := changeBranches(dir)
	if err != nil {
		return nil, nil, err
	}
	current, err := currentBranch(dir)
	if err != nil {
		return nil, nil, err
	}
	elsewhere, err := otherWorktrees(dir, current)
	if err != nil {
		return nil, nil, err
	}
	for _, b := range branches {
		commit, asked := drafts[b]
		if !asked {
			continue
		}
		delete(drafts, b)
		from, to, _ := lastUpdate(dir, b)
		if to == "" || to != commit || !TipIs(dir, b, to) || isAncestor(dir, to, "refs/remotes/origin/"+b) || busy[b] || elsewhere[b] || current == "" ||
			b == current && (leaveCheckout || !untouched(dir)) {
			kept = append(kept, b)
			continue
		}
		// The record stays: it is what keeps the next opening from bringing this main back.
		if b == current {
			// Not reset --keep, which would replace an ignored file the update had stopped tracking.
			_, err = git(dir, "checkout", "--no-overwrite-ignore", "-B", b, from)
		} else {
			err = updateRefs(dir, []refMove{{b, from, to}}, true)
		}
		if err != nil {
			log.Printf("orso: cannot undo the update of %s: %v", b, err)
			kept = append(kept, b)
			continue
		}
		followStart(dir, refMove{b, to, from})
		undone = append(undone, b)
	}
	for b := range drafts { // not a draft here any more
		kept = append(kept, b)
	}
	return undone, kept, nil
}

// POST /api/changes/undo-update {project, drafts: {branch: commit}} → {undone, kept}: takes back
// what opening the project did, from pull-main's drafts.
func (s *Service) undoUpdate(w http.ResponseWriter, r *http.Request) {
	const shape = `{"project": string, "drafts": {branch: commit}}`
	var req struct {
		Project *string           `json:"project"`
		Drafts  map[string]string `json:"drafts"`
	}
	err := platform.DecodeBody(r, &req, shape)
	if err == nil && (req.Project == nil || req.Drafts == nil) {
		err = platform.BadReq("expected JSON body " + shape)
	}
	var p platform.Project
	if err == nil {
		p, err = s.Projects.Get(*req.Project)
	}
	var undone, kept []string
	if err == nil {
		s.updates.Lock()
		defer s.updates.Unlock()
		combining := map[string]bool{}
		for _, c := range s.Conflicts.List(*req.Project) {
			combining[c.Branch] = true
		}
		undone, kept, err = undoUpdates(p.Dir, req.Drafts, combining, s.anyRunning(*req.Project))
	}
	platform.Reply(w, http.StatusOK, map[string]any{"undone": undone, "kept": kept}, err)
}
