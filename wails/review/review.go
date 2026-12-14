// Package review is the port of src/review: fetching a teammate's change head into a private
// ref and diffing it without touching the checkout (this file), and the screenshot-comment
// checks and markdown (shots.go). The HTTP routes are not ported yet: see PORT.md.
package review

import (
	"errors"
	"strconv"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

const gone = "This change is no longer waiting"

func reviewRef(number uint64) string { return "refs/orso/review/" + strconv.FormatUint(number, 10) }

// untranslated is env with LC_ALL=C, so a missing pull request is recognised by git's message
// whatever the reviewer's locale.
func untranslated(env []string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "LC_ALL=") {
			out = append(out, kv)
		}
	}
	return append(out, "LC_ALL=C")
}

func gitEnv(dir string, env []string, args ...string) (string, error) {
	out, err := platform.Git(dir, "", env, args...)
	if err != nil {
		return "", platform.AsGitErr(err)
	}
	return out, nil
}

// FetchHead fetches change number's head into refs/orso/review/<n> (and refreshes
// origin/<default>, see platform.DefaultBranch),
// returning the head's full sha. env ("K=V") carries credentials for the fetch.
func FetchHead(dir string, number uint64, env []string) (string, error) {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	ours := reviewRef(number)
	live := platform.DefaultBranch(dir)
	_, err := platform.Git(dir, "", untranslated(env), "fetch", "origin",
		"+refs/pull/"+strconv.FormatUint(number, 10)+"/head:"+ours, "+refs/heads/"+live+":refs/remotes/origin/"+live)
	if err != nil {
		var f *platform.GitFailure
		if errors.As(err, &f) && strings.Contains(f.Stderr, "couldn't find remote ref") {
			return "", platform.Enoent(gone)
		}
		return "", platform.AsGitErr(err)
	}
	sha, err := gitEnv(dir, env, "rev-parse", "--verify", ours)
	return strings.TrimSpace(sha), err
}

// Diff is what the change at headSha does relative to where it left origin/<default>
// (platform.DefaultBranch), limited to
// scope (the settings' site prefix, e.g. "site/"; "" for the whole repo).
func Diff(dir, headSha, scope string) (string, error) {
	base, err := gitEnv(dir, nil, "merge-base", "origin/"+platform.DefaultBranch(dir), headSha)
	if err != nil {
		return "", err
	}
	args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", strings.TrimSpace(base), headSha}
	if s := strings.TrimRight(scope, "/"); s != "" && s != "." {
		args = append(args, "--", ":(literal)"+s)
	}
	return gitEnv(dir, nil, args...)
}

// PruneRefs drops review refs for changes no longer open. Errors are ignored.
func PruneRefs(dir string, open []uint64) {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	out, err := gitEnv(dir, nil, "for-each-ref", "--format=%(refname)", "refs/orso/review/")
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, n := range open {
		keep[reviewRef(n)] = true
	}
	for _, name := range strings.Fields(out) {
		if !keep[name] {
			_, _ = gitEnv(dir, nil, "update-ref", "-d", name)
		}
	}
}
