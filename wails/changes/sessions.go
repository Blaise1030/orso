package changes

// Conflict sessions ("combines") live in git, not memory: each is a worktree at
// {StateDir}/combine/{project}/{id}, detached at the change's tip and mid-merge with the
// incoming commit. The change's branch stays untouched until Finish (#493).

import (
	"encoding/hex"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// ConflictSession is one change's collision with incoming commits, and the choices so far.
type ConflictSession struct {
	ID        string            `json:"id"`
	ProjectID string            `json:"projectId"`
	Branch    string            `json:"branch"`
	Tip       string            `json:"tip"`      // the worktree's HEAD
	Incoming  string            `json:"incoming"` // the worktree's MERGE_HEAD
	Base      string            `json:"base"`
	Files     []ConflictFile    `json:"files"`
	Choices   map[string]Choice `json:"choices"` // read from the worktree's index
	Dir       string            `json:"-"`       // the project folder
	Worktree  string            `json:"-"`
}

// ConflictSessions reads and changes the combine worktrees under StateDir; it holds no state.
type ConflictSessions struct {
	StateDir string
	Projects platform.Projects
	// Stale hears of each combine List removed: combined when its branch holds the incoming
	// commit, else the branch was deleted.
	Stale func(project, id string, combined bool)
}

// combineID is branch encoded to be safe in a URL and a path, in lower case for disks that
// fold case; branchOf decodes it.
func combineID(branch string) string { return hex.EncodeToString([]byte(branch)) }

func branchOf(id string) (string, bool) {
	b, err := hex.DecodeString(id)
	branch := string(b)
	return branch, err == nil && strings.HasPrefix(branch, "content/") && combineID(branch) == id
}

func (c *ConflictSessions) projectRoot(project string) string {
	return filepath.Join(c.StateDir, "combine", project)
}

// ActiveIDs lists the preview keys (previewID) of every project's combines. Like List, it
// removes stale combines and ends their chats.
func (c *ConflictSessions) ActiveIDs() []string {
	ids := []string{}
	projects, _ := os.ReadDir(filepath.Join(c.StateDir, "combine"))
	for _, p := range projects {
		for _, s := range c.List(p.Name()) {
			ids = append(ids, previewID(p.Name(), s.ID))
		}
	}
	return ids
}

func isFullSHA(sha string) bool {
	if len(sha) != 40 {
		return false
	}
	for _, b := range []byte(sha) {
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F') {
			return false
		}
	}
	return true
}

const finishFirst = "Finish or abandon the open conflict before running Get latest again"

// Start opens a combine for merging incoming into branch. One per project and branch; a
// leftover worktree without MERGE_HEAD is removed first.
func (c *ConflictSessions) Start(dir, projectID, branch, incoming string) (*ConflictSession, error) {
	if len(branch) < 8 || branch[:8] != "content/" || !isFullSHA(incoming) || !safeName(projectID) {
		return nil, platform.BadReq("invalid branch or incoming commit")
	}
	id := combineID(branch)
	wt := filepath.Join(c.projectRoot(projectID), id)
	if _, err := os.Stat(wt); err == nil {
		if mergeHead(wt) != "" {
			return nil, platform.Conflict(finishFirst)
		}
		removeCombine(dir, wt)
	}
	tip, err := Text(dir, "rev-parse", "--verify", "refs/heads/"+branch)
	if err != nil {
		return nil, err
	}
	if _, _, err := discover(dir, tip, incoming); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.projectRoot(projectID), 0o755); err != nil {
		return nil, platform.FromIO(err)
	}
	// Detached: git won't check out a branch the project folder may have checked out.
	if _, err := checked(dir, nil, nil, "worktree", "add", "--detach", "--quiet", wt, tip); err != nil {
		return nil, err
	}
	// rerere off: a recorded resolution would be staged as a choice the writer never made.
	status, _, stderr, err := gitRaw(wt, nil, nil, "-c", "rerere.enabled=false", "merge", "--no-commit", "--no-ff", "--no-verify-signatures", incoming)
	if err == nil && status != 1 {
		err = platform.GitErr("git merge failed: " + strings.TrimSpace(string(stderr)))
	}
	if err != nil {
		removeCombine(dir, wt)
		return nil, err
	}
	return c.read(projectID, dir, id)
}

// mergeHead is the worktree's MERGE_HEAD, or "" when it has none.
func mergeHead(wt string) string {
	// No .git: git would search the folders above for a repository.
	if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
		return ""
	}
	status, out, _, err := gitRaw(wt, nil, nil, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	if err != nil || status != 0 {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// removeCombine removes a combine worktree, registered or not. Failures are logged: a
// leftover without MERGE_HEAD is unlisted and replaced by the next Start.
func removeCombine(projectDir, wt string) {
	if _, stderr, err := runPlain(projectDir, "worktree", "remove", "--force", wt); err != nil {
		_ = os.RemoveAll(wt)
		if _, stderr2, err := runPlain(projectDir, "worktree", "prune"); err != nil {
			log.Printf("orso: cannot remove combine worktree %s: %v %s %s", wt, err, stderr, stderr2)
		}
	}
}

func safeName(s string) bool { return s != "" && s != "." && s != ".." && filepath.Base(s) == s }

// read is the combine at id: ENOENT unless its worktree is mid-merge.
func (c *ConflictSessions) read(project, dir, id string) (*ConflictSession, error) {
	branch, ok := branchOf(id)
	if !ok || !safeName(project) {
		return nil, platform.Enoent("conflict session not found")
	}
	wt := filepath.Join(c.projectRoot(project), id)
	incoming := mergeHead(wt)
	if incoming == "" {
		return nil, platform.Enoent("conflict session not found")
	}
	tip, err := Text(wt, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return nil, err
	}
	base, err := Text(wt, "merge-base", tip, incoming)
	if err != nil {
		return nil, err
	}
	_, files, err := discover(wt, tip, incoming)
	if err != nil {
		return nil, err
	}
	choices, err := indexChoices(wt, files)
	if err != nil {
		return nil, err
	}
	return &ConflictSession{ID: id, ProjectID: project, Branch: branch, Tip: tip, Incoming: incoming,
		Base: base, Files: files, Choices: choices, Dir: dir, Worktree: wt}, nil
}

// indexChoices reads each file's choice from the index: none while it is unmerged, else the
// side whose blob is staged (a deleted side when nothing is), else Both.
func indexChoices(wt string, files []ConflictFile) (map[string]Choice, error) {
	out, err := checked(wt, nil, nil, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	staged, unmerged := map[string]string{}, map[string]bool{}
	for _, entry := range strings.Split(string(out), "\x00") {
		meta, path, found := strings.Cut(entry, "\t")
		if parts := strings.Fields(meta); found && len(parts) == 3 {
			if parts[2] == "0" {
				staged[path] = parts[1]
			} else {
				unmerged[path] = true
			}
		}
	}
	choices := map[string]Choice{}
	for _, f := range files {
		oid, present := staged[f.Path]
		switch {
		case unmerged[f.Path]:
		case !present && f.OursDeleted:
			choices[f.Path] = Yours
		case !present && f.TheirsDeleted:
			choices[f.Path] = Latest
		case !present:
		case oid == f.OursOID:
			choices[f.Path] = Yours
		case oid == f.TheirsOID:
			choices[f.Path] = Latest
		default:
			choices[f.Path] = Both
		}
	}
	return choices, nil
}

func (c *ConflictSessions) projectDir(project string) (string, error) {
	if c.Projects == nil {
		return "", platform.Enoent("conflict session not found")
	}
	p, err := c.Projects.Get(project)
	if err != nil {
		return "", err
	}
	return p.Dir, nil
}

// Get is project's combine id, or ENOENT.
func (c *ConflictSessions) Get(project, id string) (*ConflictSession, error) {
	dir, err := c.projectDir(project)
	if err != nil {
		return nil, err
	}
	return c.read(project, dir, id)
}

// List is projectID's combines: its combine worktrees that have MERGE_HEAD. It removes stale
// ones (see staleness) and tells Stale, so a cache here must keep that clean-up.
// shortcut: re-reads every combine from git (merge-tree included) on each call; cache if
// projects ever hold more than a handful of combines.
func (c *ConflictSessions) List(projectID string) []ConflictSession {
	list := []ConflictSession{}
	dir, err := c.projectDir(projectID)
	if err != nil || !safeName(projectID) {
		return list
	}
	entries, _ := os.ReadDir(c.projectRoot(projectID))
	for _, e := range entries {
		s, err := c.read(projectID, dir, e.Name())
		if err != nil {
			continue
		}
		if stale, _ := staleness(s); !stale {
			list = append(list, *s)
		} else if combined, dropped := c.drop(projectID, dir, s.ID); dropped && c.Stale != nil {
			c.Stale(projectID, s.ID, combined)
		}
	}
	return list
}

// staleness: nothing is left to combine when the branch already holds the incoming commit
// (combined another way) or was deleted (#495).
func staleness(s *ConflictSession) (stale, combined bool) {
	// Only "no such ref" (status 1) is a deleted branch: any other git failure keeps the combine.
	status, _, _, err := gitRaw(s.Dir, nil, nil, "rev-parse", "-q", "--verify", "refs/heads/"+s.Branch)
	if err != nil || status > 1 {
		return false, false
	}
	if status == 1 {
		return true, false
	}
	combined = isAncestor(s.Dir, s.Incoming, "refs/heads/"+s.Branch)
	return combined, combined
}

// drop aborts and removes combine id if it is still stale under the project's git lock.
func (c *ConflictSessions) drop(project, dir, id string) (combined, dropped bool) {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	s, err := c.read(project, dir, id)
	if err != nil {
		return false, false
	}
	stale, combined := staleness(s)
	if !stale {
		return false, false
	}
	_, _, _, _ = gitRaw(s.Worktree, nil, nil, "merge", "--abort")
	removeCombine(dir, s.Worktree)
	return combined, true
}

// candidate is the result so far: the worktree's index as a tree once every file is chosen.
func candidate(s *ConflictSession) (*Candidate, error) {
	if len(s.Choices) < len(s.Files) {
		return &Candidate{}, nil
	}
	tree, err := Text(s.Worktree, "write-tree")
	if err != nil {
		return nil, err
	}
	return &Candidate{Tree: tree, Complete: true}, nil
}

// Choose stages the version kept for path in the combine worktree and returns the candidate.
func (c *ConflictSessions) Choose(project, id, path string, choice Choice) (*Candidate, error) {
	s, err := c.Get(project, id)
	if err != nil {
		return nil, err
	}
	l := platform.Lock(s.Dir)
	l.Lock()
	defer l.Unlock()
	if s, err = c.Get(project, id); err != nil {
		return nil, err
	}
	var file *ConflictFile
	for i := range s.Files {
		if s.Files[i].Path == path {
			file = &s.Files[i]
		}
	}
	if file == nil {
		return nil, platform.BadReq("file is not in this conflict")
	}
	if (file.Binary || file.OursDeleted || file.TheirsDeleted) && choice == Both {
		return nil, platform.BadReq("Keep both is unavailable when a side is deleted or binary")
	}
	if choice == Yours && file.OursDeleted || choice == Latest && file.TheirsDeleted {
		if _, err := checked(s.Worktree, nil, nil, "rm", "-q", "--force", "--ignore-unmatch", "--", path); err != nil {
			return nil, err
		}
	} else {
		// update-index rather than checkout --ours/--theirs, so a file already chosen can be
		// chosen again (its unmerged stages are gone by then).
		mode, oid := file.OursMode, file.OursOID
		switch choice {
		case Latest:
			mode, oid = file.TheirsMode, file.TheirsOID
		case Both:
			b, err := both(s.Worktree, *file)
			if err != nil {
				return nil, err
			}
			out, err := checked(s.Worktree, nil, b, "hash-object", "-w", "--stdin")
			if err != nil {
				return nil, err
			}
			oid = strings.TrimSpace(string(out))
		}
		if _, err := checked(s.Worktree, nil, nil, "update-index", "--add", "--cacheinfo", mode+","+oid+","+path); err != nil {
			return nil, err
		}
		if _, err := checked(s.Worktree, nil, nil, "checkout-index", "-f", "-u", "--", path); err != nil {
			return nil, err
		}
	}
	if s, err = c.Get(project, id); err != nil {
		return nil, err
	}
	return candidate(s)
}

// Finish commits the complete combine as a merge by author and moves the branch to it.
func (c *ConflictSessions) Finish(project, id string, author Identity) (string, error) {
	return c.finish(project, id, author, nil)
}

// FinishValidated is Finish that first refuses a result whose preview build is broken.
func (c *ConflictSessions) FinishValidated(project, id string, author Identity, previews *ConflictPreviews) (string, error) {
	return c.finish(project, id, author, previews)
}

func (c *ConflictSessions) finish(project, id string, author Identity, previews *ConflictPreviews) (string, error) {
	s, err := c.Get(project, id)
	if err != nil {
		return "", err
	}
	l := platform.Lock(s.Dir)
	l.Lock()
	defer l.Unlock()
	if s, err = c.Get(project, id); err != nil {
		return "", err
	}
	if err := ensureTip(s.Dir, s.Branch, s.Tip); err != nil {
		return "", err
	}
	result, err := candidate(s)
	if err != nil {
		return "", err
	}
	if !result.Complete {
		return "", platform.Conflict("Choose a version for every part first")
	}
	if previews != nil {
		preview, err := PreviewCommit(s.Dir, result.Tree, s.Tip)
		if err != nil {
			return "", err
		}
		if st := previews.Prepare(s.Dir, previewID(project, id), SourceResult, preview); st.Status == "invalid" {
			return "", platform.Conflict("The proposed result has a build error: " + st.Errors)
		}
	}
	commit, err := MergeCommit(s.Worktree, result.Tree, s.Tip, s.Incoming, author, "Get latest from "+DefaultBranch(s.Dir))
	if err != nil {
		return "", err
	}
	if err := AdvanceBranch(s.Dir, s.Branch, s.Tip, commit); err != nil {
		return "", err
	}
	removeCombine(s.Dir, s.Worktree)
	return commit, nil
}

// Abandon aborts the merge and removes the combine worktree; the branch doesn't change.
func (c *ConflictSessions) Abandon(project, id string) error {
	s, err := c.Get(project, id)
	if err != nil {
		return err
	}
	l := platform.Lock(s.Dir)
	l.Lock()
	defer l.Unlock()
	if s, err = c.Get(project, id); err != nil {
		return err
	}
	_, _, _, _ = gitRaw(s.Worktree, nil, nil, "merge", "--abort")
	removeCombine(s.Dir, s.Worktree)
	return nil
}

// previewID keys a combine's previews: ids repeat across projects (they are the branch).
func previewID(project, id string) string { return project + "/" + id }
