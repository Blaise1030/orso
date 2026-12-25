// Package gitshim is the agent `git` policy (src/git_shim.rs): a PATH shim that default-denies
// everything except an allowlist.
//
// Chat agents run with a daemon-generated `git` launcher first on their PATH; the launcher execs
// this binary's `git-shim` subcommand. Allowed commands are exec'd into the real git
// (RealGitEnv, else the next `git` on PATH) so exit codes, stdio and argv pass through.
//
// The app may set AllowEnv to permit a single HEAD-moving checkout/switch when switching drafts;
// agents never get that env.
package gitshim

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const (
	// AllowEnv set to `1` only on the app's own checkout permits that single HEAD move.
	AllowEnv = "ORSO_ALLOW_CHECKOUT"
	// RealGitEnv is the real git to exec for allowed commands, resolved at spawn time.
	RealGitEnv = "ORSO_REAL_GIT"
	// BlockedMsg is the stderr when the assistant tries to switch drafts.
	BlockedMsg = "orso: switching drafts is only allowed from the app"
	// DeniedMsg is the stderr when the assistant runs a git command outside the allowlist.
	DeniedMsg = "orso: that git command is not allowed from the assistant"
	// ConnectMsg is the stderr for `push` and `remote add`: connecting to GitHub and pushing stay
	// the user's own actions (#489), so the refusal says what the user can do instead.
	ConnectMsg = DeniedMsg + ". Pushing and connecting to GitHub are for the user to do: to share a change," +
		" ask them to choose Share preview in orso; to put a local site on GitHub, ask them to choose" +
		" Connect to GitHub on the site's card on the Projects screen."
	// shimMarker sits near the top of the launcher, so "the next git on PATH" skips it.
	shimMarker = "orso git-shim"
	// stateDir is src/projects STATE_DIR.
	stateDir = ".orso"
)

// ShimDir is `{projectsDir}/.orso/bin`, the daemon-owned dir holding the `git` launcher.
func ShimDir(projectsDir string) string {
	return filepath.Join(projectsDir, stateDir, "bin")
}

// IsHeadMoving reports whether a git argv (no leading `git`) moves HEAD: `checkout <branch>`
// (and `-`), `checkout -b/-B/--orphan/--detach`, and `switch` with any argument. Path restores
// and every other command pass.
func IsHeadMoving(args []string) bool {
	start, ok := subcommandStart(args)
	if !ok {
		return false
	}
	switch args[start] {
	case "checkout":
		return checkoutMovesHead(args[start+1:])
	case "switch":
		return len(args[start+1:]) > 0
	}
	return false
}

// IsAllowed reports whether the agent may run this git argv (no leading `git`). Default-deny.
func IsAllowed(args []string) bool {
	if hasForbiddenGlobals(args) {
		return false
	}
	start, ok := subcommandStart(args)
	if !ok {
		// Only global flags / empty: nothing to do, harmless.
		return true
	}
	rest := args[start+1:]
	switch args[start] {
	case "diff", "log", "show", "blame":
		// `--output` writes a file anywhere, .git/config included.
		return !slices.ContainsFunc(rest, func(a string) bool { return strings.HasPrefix(a, "--output") })
	case "status", "ls-files", "rev-parse", "describe",
		"add", "commit", "rm", "mv", "restore", "merge":
		return true
	case "fetch":
		return fetchIsPlain(rest)
	case "branch":
		return branchIsListOnly(rest)
	case "remote":
		return remoteIsListOnly(rest)
	case "checkout":
		return !checkoutMovesHead(rest)
	case "switch":
		// Bare `switch` is a no-op; any args move HEAD and are denied.
		return len(rest) == 0
	}
	return false
}

func attachedValue(a string) bool {
	return strings.HasPrefix(a, "--git-dir=") || strings.HasPrefix(a, "--work-tree=") ||
		strings.HasPrefix(a, "--namespace=") || (strings.HasPrefix(a, "-C") && len(a) > 2)
}

func valuelessGlobal(a string) bool {
	switch a {
	case "-P", "--no-pager", "--paginate", "--no-replace-objects", "--bare":
		return true
	}
	return false
}

// hasForbiddenGlobals: `-c` / `--exec-path` can redefine aliases or helpers and escape the
// allowlist.
func hasForbiddenGlobals(args []string) bool {
	for i := 0; i < len(args); {
		a := args[i]
		switch {
		case a == "-c" || a == "--exec-path" || strings.HasPrefix(a, "--exec-path="):
			return true
		// `-c` attached form does not exist; `-Cdir` is cwd.
		case a == "-C" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i += 2
		case attachedValue(a), valuelessGlobal(a):
			i++
		default:
			return false // the subcommand or unknown: not a forbidden global
		}
	}
	return false
}

// subcommandStart is the index of the subcommand, skipping global options; false when the argv
// is only global options.
func subcommandStart(args []string) (int, bool) {
	for i := 0; i < len(args); {
		a := args[i]
		switch {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace" || a == "--exec-path":
			i += 2
		case attachedValue(a) || strings.HasPrefix(a, "--exec-path="), valuelessGlobal(a):
			i++
		default:
			return i, true
		}
	}
	return 0, false
}

func createsBranch(a string) bool {
	return a == "-b" || a == "-B" || a == "--orphan" || strings.HasPrefix(a, "--orphan=") ||
		(strings.HasPrefix(a, "-b") && len(a) > 2) || (strings.HasPrefix(a, "-B") && len(a) > 2)
}

func checkoutMovesHead(args []string) bool {
	// Split at the first `--`: with a pathspec after it this is a path restore and HEAD stays
	// put; a trailing `--` with nothing after it changes nothing, so the form before it decides
	// (`checkout other --` still switches).
	head, paths := args, []string(nil)
	for i, a := range args {
		if a == "--" {
			head, paths = args[:i], args[i+1:]
			break
		}
	}
	anyOf := func(xs []string, f func(string) bool) bool {
		for _, x := range xs {
			if f(x) {
				return true
			}
		}
		return false
	}
	if len(paths) > 0 && !anyOf(head, createsBranch) {
		return false
	}
	eval := head
	if len(paths) > 0 {
		eval = args
	}
	// Branch-creating/detaching forms always move HEAD (attached values included).
	if anyOf(eval, func(a string) bool { return createsBranch(a) || a == "--detach" }) {
		return true
	}
	if len(paths) > 0 {
		return false
	}
	// No `--`: a branch argument switches HEAD. `-` is an alias for the previous branch.
	return anyOf(head, func(a string) bool { return a == "-" || !strings.HasPrefix(a, "-") })
}

func branchIsListOnly(args []string) bool {
	for _, s := range args {
		switch s {
		case "-d", "-D", "-m", "-M", "-c", "-C", "--delete", "--move", "--copy",
			"--set-upstream-to", "--unset-upstream", "--edit-description":
			return false
		}
		if strings.HasPrefix(s, "--set-upstream-to=") || strings.HasPrefix(s, "--delete=") {
			return false
		}
		// A non-flag argument would create or name a branch.
		if !strings.HasPrefix(s, "-") {
			return false
		}
	}
	return true
}

// fetchIsPlain: `fetch [origin [<branch>…]]` with these exact options. Git accepts shortened option
// names, so options are listed rather than refused by name. `<src>:<dst>` and `tag <name>` write local refs.
func fetchIsPlain(args []string) bool {
	remote := false
	for _, a := range args {
		switch {
		case slices.Contains([]string{"-q", "--quiet", "-v", "--verbose", "-p", "--prune",
			"-n", "--no-tags", "--dry-run", "--progress", "--no-progress"}, a):
		case strings.HasPrefix(a, "-"), strings.Contains(a, ":"), a == "tag":
			return false
		case !remote:
			if a != "origin" {
				return false
			}
			remote = true
		}
	}
	return true
}

func remoteIsListOnly(args []string) bool {
	// `remote`, `remote -v` / `remote --verbose` only.
	for _, a := range args {
		if a != "-v" && a != "--verbose" {
			return false
		}
	}
	return true
}

// EnsureShimDir writes the `git` launcher into ShimDir (when changed) and returns that dir.
// hookExe is the orso binary the launcher execs (config hook_exe_path). ok is false when there
// is no projects dir (tests) or the launcher cannot be written.
func EnsureShimDir(projectsDir, hookExe string) (dir string, ok bool) {
	if projectsDir == "" {
		return "", false
	}
	dir = ShimDir(projectsDir)
	script := filepath.Join(dir, "git")
	content := shimScript(hookExe)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "orso: cannot create the git launcher dir %s\n", dir)
		return "", false
	}
	existing, err := os.ReadFile(script)
	fresh := err != nil || string(existing) != content
	if fresh && writeExecutable(script, content) != nil {
		fmt.Fprintf(os.Stderr, "orso: cannot write the git launcher %s; agents may run unrestricted git\n", script)
		return "", false
	}
	return dir, true
}

// ResolveSystemGit is the system git the shim execs, resolved at spawn time: the first `git`
// on the daemon's PATH, else the bare name.
func ResolveSystemGit() string {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if c := filepath.Join(d, "git"); isExecutable(c) {
			return c
		}
	}
	return "git"
}

// Run is the shim entry point (`orso git-shim -- <argv>`): enforce the allowlist and the
// draft-switch rule, else exec the real git. It returns only on refusal or exec failure.
func Run(args []string) int {
	return run(args, os.Stderr, func(git string, args []string) error {
		path := git
		if !strings.Contains(git, "/") {
			p, err := exec.LookPath(git)
			if err != nil {
				return err
			}
			path = p
		}
		return syscall.Exec(path, append([]string{git}, args...), os.Environ())
	})
}

func run(args []string, stderr io.Writer, execGit func(string, []string) error) int {
	moving := IsHeadMoving(args)
	switch {
	case os.Getenv(AllowEnv) == "1" && moving:
		// The app's draft switch: fall through.
	case moving:
		fmt.Fprintln(stderr, BlockedMsg)
		return 1
	case !IsAllowed(args):
		fmt.Fprintln(stderr, deniedMsg(args))
		return 1
	}
	git := realGit()
	err := execGit(git, args)
	fmt.Fprintf(stderr, "orso: cannot run git (%s): %v\n", git, err)
	return 1
}

// deniedMsg is ConnectMsg for `push` and `remote add`, else DeniedMsg.
func deniedMsg(args []string) string {
	if hasForbiddenGlobals(args) {
		return DeniedMsg
	}
	if start, ok := subcommandStart(args); ok {
		rest := args[start+1:]
		// `remote` takes `-v` before its subcommand.
		sub := slices.IndexFunc(rest, func(a string) bool { return !strings.HasPrefix(a, "-") })
		if args[start] == "push" || (args[start] == "remote" && sub >= 0 && rest[sub] == "add") {
			return ConnectMsg
		}
	}
	return DeniedMsg
}

// realGit is $ORSO_REAL_GIT when it names a path, else the first `git` on PATH that is not
// this shim.
func realGit() string {
	if git := os.Getenv(RealGitEnv); componentCount(git) > 1 {
		return git
	}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if c := filepath.Join(d, "git"); isExecutable(c) && !isShim(c) {
			return c
		}
	}
	return "git"
}

// componentCount mirrors Rust Path::components().count(): root and a leading `.` count, empty
// and inner `.` segments do not.
func componentCount(p string) int {
	n := 0
	if strings.HasPrefix(p, "/") {
		n++
	}
	for i, seg := range strings.Split(p, "/") {
		if seg == "" || (seg == "." && i > 0) {
			continue
		}
		n++
	}
	return n
}

func isShim(candidate string) bool {
	f, err := os.Open(candidate)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := f.Read(head)
	if err != nil {
		return false
	}
	return bytes.Contains(head[:n], []byte(shimMarker))
}

func isExecutable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

func writeExecutable(path, content string) error {
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}

// shQuote POSIX single-quotes s so a shell reads it back as one word.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shimScript(orso string) string {
	return fmt.Sprintf("#!/bin/sh\n# %s: allowlisted git for agents; do not edit.\nexec %s git-shim -- \"$@\"\n", shimMarker, shQuote(orso))
}
