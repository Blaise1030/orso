package changes

// Git plumbing for an immutable, checkout-free conflict candidate (src/changes/conflicts.rs).

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

// Choice is the version a writer keeps for one conflicted file.
type Choice string

const (
	Yours  Choice = "yours"
	Latest Choice = "latest"
	Both   Choice = "both"
)

func (c *Choice) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case `"yours"`, `"latest"`, `"both"`:
		*c = Choice(strings.Trim(string(b), `"`))
		return nil
	}
	return fmt.Errorf("unknown variant %s, expected one of `yours`, `latest`, `both`", b)
}

// ConflictFile is one path both sides changed.
type ConflictFile struct {
	Path          string  `json:"path"`
	Binary        bool    `json:"binary"`
	OursDeleted   bool    `json:"oursDeleted"`
	TheirsDeleted bool    `json:"theirsDeleted"`
	OursOID       string  `json:"oursOid"`
	TheirsOID     string  `json:"theirsOid"`
	BaseOID       *string `json:"baseOid"`
	OursMode      string  `json:"-"`
	TheirsMode    string  `json:"-"`
}

// Candidate is the merged tree with the choices so far; Complete once every file has one.
type Candidate struct {
	Tree     string `json:"tree"`
	Complete bool   `json:"complete"`
}

// Identity is who a merge commit is by (src/git.rs Identity).
type Identity struct{ Name, Email string }

// gitRaw runs git with orso's fixed config; a non-zero exit is a status, not an error.
func gitRaw(dir string, env []string, input []byte, args ...string) (int, []byte, []byte, error) {
	cmd, err := platform.GitCommand(append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "core.quotepath=false"}, args...)...)
	if err != nil {
		return -1, nil, nil, err
	}
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), stdout.Bytes(), stderr.Bytes(), nil
	}
	if err != nil {
		return -1, nil, nil, platform.GitErr("failed to run git: " + err.Error())
	}
	return 0, stdout.Bytes(), stderr.Bytes(), nil
}

func checked(dir string, env []string, input []byte, args ...string) ([]byte, error) {
	status, out, stderr, err := gitRaw(dir, env, input, args...)
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, platform.GitErr(fmt.Sprintf("git %s failed: %s", args[0], strings.TrimSpace(string(stderr))))
	}
	return out, nil
}

// Text is a git command's trimmed output.
func Text(dir string, args ...string) (string, error) {
	out, err := checked(dir, nil, nil, args...)
	return strings.TrimSpace(string(out)), err
}

// MergeCommit records tree with parents tip and incoming, authored and committed by author.
func MergeCommit(dir, tree, tip, incoming string, author Identity, message string) (string, error) {
	env := []string{"GIT_AUTHOR_NAME=" + author.Name, "GIT_AUTHOR_EMAIL=" + author.Email,
		"GIT_COMMITTER_NAME=" + author.Name, "GIT_COMMITTER_EMAIL=" + author.Email}
	// platform.Git, so the merge is signed when the user's git config asks for it.
	out, err := platform.Git(dir, "", env, "commit-tree", tree, "-p", tip, "-p", incoming, "-m", message)
	if err != nil {
		return "", platform.AsGitErr(err)
	}
	return strings.TrimSpace(out), nil
}

func ensureTip(dir, branch, tip string) error {
	current, err := Text(dir, "rev-parse", "--verify", "refs/heads/"+branch)
	if err != nil {
		return err
	}
	if current != tip {
		return platform.Conflict("This change moved while resolving; run Get latest again")
	}
	return nil
}

// AdvanceBranch moves branch from tip to commit (a descendant), fast-forwarding the checkout
// when it is checked out. Callers hold platform.Lock(dir).
func AdvanceBranch(dir, branch, tip, commit string) error {
	if err := ensureTip(dir, branch, tip); err != nil {
		return err
	}
	current, err := Text(dir, "branch", "--show-current")
	if err != nil {
		return err
	}
	if current == branch {
		status, err := Text(dir, "status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return err
		}
		if status != "" {
			return platform.Conflict("Checkpoint or discard uncommitted edits before finishing")
		}
		_, err = checked(dir, nil, nil, "merge", "--ff-only", commit)
		return err
	}
	_, err = checked(dir, nil, nil, "update-ref", "refs/heads/"+branch, commit, tip)
	return err
}

// PreviewCommit is a reproducible commit of tree on parent, for building a preview.
func PreviewCommit(dir, tree, parent string) (string, error) {
	env := []string{"GIT_AUTHOR_NAME=orso Preview", "GIT_AUTHOR_EMAIL=preview@localhost",
		"GIT_COMMITTER_NAME=orso Preview", "GIT_COMMITTER_EMAIL=preview@localhost",
		"GIT_AUTHOR_DATE=2000-01-01T00:00:00+00:00", "GIT_COMMITTER_DATE=2000-01-01T00:00:00+00:00"}
	out, err := checked(dir, env, nil, "commit-tree", tree, "-p", parent, "-m", "Preview conflict result")
	return strings.TrimSpace(string(out)), err
}

func blob(dir, oid string) ([]byte, error) { return checked(dir, nil, nil, "cat-file", "blob", oid) }

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// discover lists the conflicted files of merging incoming into tip, with merge-tree's tree.
func discover(dir, tip, incoming string) (string, []ConflictFile, error) {
	status, stdout, stderr, err := gitRaw(dir, nil, nil, "merge-tree", "--write-tree", tip, incoming)
	if err != nil {
		return "", nil, err
	}
	if status != 1 {
		if status == 0 {
			return "", nil, platform.BadReq("these commits do not conflict")
		}
		return "", nil, platform.GitErr("git merge-tree failed: " + string(stderr))
	}
	if !utf8.Valid(stdout) {
		return "", nil, platform.GitErr("merge-tree returned non-UTF-8 metadata")
	}
	lines := strings.Split(string(stdout), "\n")
	tree := lines[0]
	if tree == "" {
		return "", nil, platform.GitErr("merge-tree returned no tree")
	}
	type side struct{ mode, oid string }
	stages := map[string]*[3]*side{}
	for _, line := range lines[1:] {
		if line == "" {
			break
		}
		meta, path, found := strings.Cut(line, "\t")
		if !found {
			return "", nil, platform.GitErr("invalid merge-tree conflict entry")
		}
		parts := strings.Fields(meta)
		if len(parts) < 3 {
			return "", nil, platform.GitErr("invalid conflict stage")
		}
		stage, err := strconv.Atoi(parts[2])
		if err != nil || stage < 1 || stage > 3 {
			return "", nil, platform.GitErr("invalid conflict stage")
		}
		if stages[path] == nil {
			stages[path] = &[3]*side{}
		}
		stages[path][stage-1] = &side{parts[0], parts[1]}
	}
	paths := make([]string, 0, len(stages))
	for p := range stages {
		paths = append(paths, p)
	}
	sort.Strings(paths) // BTreeMap order
	files := []ConflictFile{}
	for _, path := range paths {
		base, ours, theirs := stages[path][0], stages[path][1], stages[path][2]
		if ours == nil && theirs == nil {
			return "", nil, platform.GitErr("conflict has no file version: " + path)
		}
		f := ConflictFile{Path: path, OursDeleted: ours == nil, TheirsDeleted: theirs == nil}
		var ob, tb []byte
		if ours != nil {
			if ob, err = blob(dir, ours.oid); err != nil {
				return "", nil, err
			}
			f.OursMode, f.OursOID = ours.mode, ours.oid
		}
		if theirs != nil {
			if tb, err = blob(dir, theirs.oid); err != nil {
				return "", nil, err
			}
			f.TheirsMode, f.TheirsOID = theirs.mode, theirs.oid
		}
		if base != nil {
			f.BaseOID = &base.oid
		}
		f.Binary = bytes.IndexByte(ob, 0) >= 0 || bytes.IndexByte(tb, 0) >= 0 || !utf8.Valid(ob) || !utf8.Valid(tb)
		files = append(files, f)
	}
	return tree, files, nil
}

// both combines each conflict region of both sides once (merge-file --union).
func both(dir string, f ConflictFile) ([]byte, error) {
	if f.Binary || f.OursDeleted || f.TheirsDeleted {
		return nil, platform.BadReq("Keep both is unavailable when a side is deleted or binary")
	}
	if f.BaseOID == nil {
		return nil, platform.BadReq("Keep both needs a common file version")
	}
	tmp := filepath.Join(os.TempDir(), "wb-conflict-"+randomHex(8))
	if err := os.Mkdir(tmp, 0o700); err != nil {
		return nil, platform.FromIO(err)
	}
	defer os.RemoveAll(tmp)
	for _, s := range [][2]string{{"ours", f.OursOID}, {"base", *f.BaseOID}, {"theirs", f.TheirsOID}} {
		b, err := blob(dir, s[1])
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(tmp, s[0]), b, 0o600); err != nil {
			return nil, platform.FromIO(err)
		}
	}
	status, out, stderr, err := gitRaw(tmp, nil, nil, "merge-file", "-p", "--union", "ours", "base", "theirs")
	if err != nil {
		return nil, err
	}
	if status != 0 && status != 1 {
		return nil, platform.GitErr("git merge-file failed: " + string(stderr))
	}
	return out, nil
}

// candidateTree is mergedTree with every chosen file replaced, through a throwaway index.
func candidateTree(dir, mergedTree string, files []ConflictFile, choices map[string]Choice) (*Candidate, error) {
	index := filepath.Join(os.TempDir(), "wb-index-"+randomHex(8))
	defer os.Remove(index)
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := checked(dir, env, nil, "read-tree", mergedTree); err != nil {
		return nil, err
	}
	complete := true
	for _, f := range files {
		choice, chosen := choices[f.Path]
		if !chosen {
			complete = false
			continue
		}
		if choice == Yours && f.OursDeleted || choice == Latest && f.TheirsDeleted {
			if _, err := checked(dir, env, nil, "update-index", "--force-remove", "--", f.Path); err != nil {
				return nil, err
			}
			continue
		}
		mode, oid := f.OursMode, f.OursOID
		switch choice {
		case Latest:
			mode, oid = f.TheirsMode, f.TheirsOID
		case Both:
			b, err := both(dir, f)
			if err != nil {
				return nil, err
			}
			out, err := checked(dir, nil, b, "hash-object", "-w", "--stdin")
			if err != nil {
				return nil, err
			}
			oid = strings.TrimSpace(string(out))
		}
		if _, err := checked(dir, env, nil, "update-index", "--add", "--cacheinfo", mode, oid, f.Path); err != nil {
			return nil, err
		}
	}
	out, err := checked(dir, env, nil, "write-tree")
	if err != nil {
		return nil, err
	}
	return &Candidate{Tree: strings.TrimSpace(string(out)), Complete: complete}, nil
}
