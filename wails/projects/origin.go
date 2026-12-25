package projects

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/platform"
)

// originRepo is "owner/name" when dir's origin is a repo under gitURL (the GitHub git URL),
// as `<gitURL>/owner/name(.git)` or any other way git writes that repo (see repoPath); else "".
// Read on every call, so a remote added outside orso shows at once. Any git error, including
// git still downloading at start, gives "" (spec F1.2): that project acts as a local site until
// git answers, and Share and Publish need git anyway. The error is for an SSH host the user's ssh
// config didn't answer for: it may be GitHub, so the caller must not take the project for a local one.
func originRepo(dir, gitURL string) (string, error) {
	if gitURL == "" {
		return "", nil
	}
	// The ceiling stops git borrowing the origin of a repo around a project that has no .git.
	ceiling := "GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir)
	out, err := platform.Git(dir, "", []string{ceiling}, "config", "--local", "--get", "remote.origin.url")
	if err != nil {
		return "", nil
	}
	origin := strings.TrimSpace(out)
	base := strings.TrimRight(gitURL, "/")
	path, ok := strings.CutPrefix(origin, base+"/")
	if u, err := url.Parse(base); !ok && err == nil && u.Host != "" {
		if path, ok, err = repoPath(origin, u); err != nil {
			return "", err
		}
	}
	if !ok {
		return "", nil
	}
	// The repo goes into GitHub API paths: only GitHub's own owner/name characters pass.
	repo, err := github.ValidateRepo(strings.TrimSuffix(strings.Trim(path, "/"), ".git"))
	if err != nil {
		return "", nil
	}
	return repo, nil
}

// repoPath is the path of a remote on base's host: base's own scheme with a user in it, or SSH as
// `ssh://[user@]host/path` or `[user@]host:path`, where host can be an alias from the user's ssh config.
func repoPath(origin string, base *url.URL) (string, bool, error) {
	var user, host, path string
	if u, err := url.Parse(origin); err == nil && strings.Contains(origin, "://") {
		if u.Scheme == base.Scheme {
			path, ok := strings.CutPrefix(u.EscapedPath(), strings.TrimRight(base.Path, "/")+"/")
			return path, ok && u.RawQuery == "" && strings.EqualFold(u.Host, base.Host), nil
		}
		if u.Scheme != "ssh" {
			return "", false, nil
		}
		user, host, path = u.User.Username(), u.Hostname(), u.EscapedPath()
	} else {
		var ok bool
		host, path, ok = strings.Cut(origin, ":")
		if !ok || strings.Contains(host, "/") { // a local path
			return "", false, nil
		}
		if at := strings.LastIndex(host, "@"); at >= 0 {
			user, host = host[:at], host[at+1:]
		}
	}
	if isSSHHost(host, base.Hostname()) {
		return path, true, nil
	}
	name, err := sshHostName(user, host)
	return path, isSSHHost(name, base.Hostname()), err
}

// isSSHHost: host serves want's repos over SSH. GitHub also answers on ssh.github.com, for networks
// that block port 22.
func isSSHHost(host, want string) bool {
	return strings.EqualFold(host, want) || strings.EqualFold(host, "ssh."+want)
}

var sshHostPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`) // never an option

// sshHostName is the host the user's ssh config connects to for user@host, or "" for a host ssh
// wouldn't take. `ssh -G` only reads the config; asked every time, like origin itself, so a change
// to it shows without a restart.
func sshHostName(user, host string) (string, error) {
	if !sshHostPattern.MatchString(host) {
		return "", nil
	}
	args := []string{"-G", host}
	if user != "" {
		args = []string{"-G", "-l", user, host} // a Match rule can depend on the user
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if name, ok := strings.CutPrefix(line, "hostname "); ok {
				return strings.TrimSpace(name), nil
			}
		}
	}
	return "", platform.GitErr("Couldn't read your SSH settings for " + host + ", so orso can't tell whether this site is on GitHub. Try again, or start a draft first.")
}
