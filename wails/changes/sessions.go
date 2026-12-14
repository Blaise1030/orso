package changes

// In-memory conflict sessions; the branch remains untouched until Finish
// (src/changes/conflict_sessions.rs).

import (
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const sessionTTL = time.Hour

// ConflictSession is one change's collision with incoming commits, and the choices so far.
type ConflictSession struct {
	ID         string            `json:"id"`
	ProjectID  string            `json:"projectId"`
	Branch     string            `json:"branch"`
	Tip        string            `json:"tip"`
	Incoming   string            `json:"incoming"`
	Base       string            `json:"base"`
	Files      []ConflictFile    `json:"files"`
	ExpiresAt  uint64            `json:"expiresAt"`
	Choices    map[string]Choice `json:"choices"`
	Dir        string            `json:"-"`
	MergedTree string            `json:"-"`
}

func (s ConflictSession) clone() ConflictSession {
	choices := make(map[string]Choice, len(s.Choices))
	for k, v := range s.Choices {
		choices[k] = v
	}
	s.Choices = choices
	return s
}

// ConflictSessions holds the live sessions. The zero value is ready to use.
type ConflictSessions struct {
	mu      sync.Mutex
	entries map[string]ConflictSession
	now     func() time.Time // test seam
}

func (c *ConflictSessions) nowSecs() uint64 {
	if c.now != nil {
		return uint64(c.now().Unix())
	}
	return uint64(time.Now().Unix())
}

// prune drops expired sessions. Callers hold mu.
func (c *ConflictSessions) prune() {
	if c.entries == nil {
		c.entries = map[string]ConflictSession{}
	}
	now := c.nowSecs()
	for id, s := range c.entries {
		if s.ExpiresAt <= now {
			delete(c.entries, id)
		}
	}
}

// ActiveIDs lists the ids of the sessions that have not expired.
func (c *ConflictSessions) ActiveIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune()
	ids := []string{}
	for id := range c.entries {
		ids = append(ids, id)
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

// Start opens a session for merging incoming into branch. One per project and branch.
func (c *ConflictSessions) Start(dir, projectID, branch, incoming string) (*ConflictSession, error) {
	if len(branch) < 8 || branch[:8] != "content/" || !isFullSHA(incoming) {
		return nil, platform.BadReq("invalid branch or incoming commit")
	}
	for _, s := range c.List(projectID) {
		if s.Branch == branch {
			return nil, platform.Conflict(finishFirst)
		}
	}
	tip, err := Text(dir, "rev-parse", "--verify", "refs/heads/"+branch)
	if err != nil {
		return nil, err
	}
	base, err := Text(dir, "merge-base", tip, incoming)
	if err != nil {
		return nil, err
	}
	tree, files, err := discover(dir, tip, incoming)
	if err != nil {
		return nil, err
	}
	s := ConflictSession{ID: randomHex(16), ProjectID: projectID, Branch: branch, Tip: tip,
		Incoming: incoming, Base: base, Files: files, ExpiresAt: c.nowSecs() + uint64(sessionTTL/time.Second),
		Choices: map[string]Choice{}, Dir: dir, MergedTree: tree}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune()
	for _, other := range c.entries {
		if other.ProjectID == projectID && other.Branch == branch {
			return nil, platform.Conflict(finishFirst)
		}
	}
	c.entries[s.ID] = s
	out := s.clone()
	return &out, nil
}

// Get is a live session, or ENOENT.
func (c *ConflictSessions) Get(id string) (*ConflictSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune()
	s, found := c.entries[id]
	if !found {
		return nil, platform.Enoent("conflict session expired or not found")
	}
	out := s.clone()
	return &out, nil
}

// List is projectID's live sessions.
func (c *ConflictSessions) List(projectID string) []ConflictSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prune()
	list := []ConflictSession{}
	for _, s := range c.entries {
		if s.ProjectID == projectID {
			list = append(list, s.clone())
		}
	}
	return list
}

// Choose records the version kept for path and returns the new candidate.
func (c *ConflictSessions) Choose(id, path string, choice Choice) (*Candidate, error) {
	s, err := c.Get(id)
	if err != nil {
		return nil, err
	}
	l := platform.Lock(s.Dir)
	l.Lock()
	defer l.Unlock()
	if s, err = c.Get(id); err != nil {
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
	s.Choices[path] = choice
	candidate, err := candidateTree(s.Dir, s.MergedTree, s.Files, s.Choices)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.entries[id] = *s
	c.mu.Unlock()
	return candidate, nil
}

// Finish commits the complete candidate as a merge by author and moves the branch to it.
func (c *ConflictSessions) Finish(id string, author Identity) (string, error) {
	return c.finish(id, author, nil)
}

// FinishValidated is Finish that first refuses a result whose preview build is broken.
func (c *ConflictSessions) FinishValidated(id string, author Identity, previews *ConflictPreviews) (string, error) {
	return c.finish(id, author, previews)
}

func (c *ConflictSessions) finish(id string, author Identity, previews *ConflictPreviews) (string, error) {
	s, err := c.Get(id)
	if err != nil {
		return "", err
	}
	l := platform.Lock(s.Dir)
	l.Lock()
	defer l.Unlock()
	if s, err = c.Get(id); err != nil {
		return "", err
	}
	if err := ensureTip(s.Dir, s.Branch, s.Tip); err != nil {
		return "", err
	}
	candidate, err := candidateTree(s.Dir, s.MergedTree, s.Files, s.Choices)
	if err != nil {
		return "", err
	}
	if !candidate.Complete {
		return "", platform.Conflict("Choose a version for every part first")
	}
	if previews != nil {
		preview, err := PreviewCommit(s.Dir, candidate.Tree, s.Tip)
		if err != nil {
			return "", err
		}
		if st := previews.Prepare(s.Dir, id, SourceResult, preview); st.Status == "invalid" {
			return "", platform.Conflict("The proposed result has a build error: " + st.Errors)
		}
	}
	commit, err := MergeCommit(s.Dir, candidate.Tree, s.Tip, s.Incoming, author, "Get latest from "+DefaultBranch(s.Dir))
	if err != nil {
		return "", err
	}
	if err := AdvanceBranch(s.Dir, s.Branch, s.Tip, commit); err != nil {
		return "", err
	}
	c.mu.Lock()
	delete(c.entries, id)
	c.mu.Unlock()
	return commit, nil
}

// Abandon drops a live session; nothing in git changes.
func (c *ConflictSessions) Abandon(id string) error {
	if _, err := c.Get(id); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.entries, id)
	c.mu.Unlock()
	return nil
}
