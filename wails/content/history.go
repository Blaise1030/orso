package content

// Entry history: the file_log / file_at parts of src/git.rs and src/content/http/history.rs.

import (
	"strconv"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

const checkpointPrefix = "checkpoint: "

// FileVersion is one commit in a file's history. Path is the file's name at that commit;
// Published means the commit is reachable from the default branch (platform.DefaultBranch).
type FileVersion struct {
	Sha       string `json:"sha"`
	Summary   string `json:"summary"`
	Author    string `json:"author"`
	Ts        int64  `json:"ts"`
	Path      string `json:"path"`
	Published bool   `json:"published"`
}

// unpublished: commits on HEAD that the default branch lacks; nil without a local default branch.
func unpublished(dir string) (map[string]bool, error) {
	live := "refs/heads/" + platform.DefaultBranch(dir)
	if _, err := platform.Run(dir, "rev-parse", "--verify", "--quiet", live); err != nil {
		return nil, nil
	}
	out, err := platform.Run(dir, "rev-list", "HEAD", "^"+live)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			set[l] = true
		}
	}
	return set, nil
}

// FileLog lists commits on the current branch that touched path (following renames), newest
// first. Deletions are left out.
func FileLog(dir, path string) ([]FileVersion, error) {
	if err := platform.GitIsReady(); err != nil {
		return nil, err
	}
	out := []FileVersion{}
	if _, err := platform.Run(dir, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return out, nil
	}
	log, err := platform.Run(dir, "log", "--follow", "--diff-filter=d", "--name-only",
		"--format=%x1e%H%x1f%ct%x1f%an%x1f%s", "--", path)
	if err != nil {
		return nil, err
	}
	notMain, err := unpublished(dir)
	if err != nil {
		return nil, err
	}
	for _, record := range strings.Split(log, "\x1e") {
		lines := strings.Split(record, "\n")
		head := strings.SplitN(lines[0], "\x1f", 4)
		if len(head) < 3 {
			continue
		}
		ts, err := strconv.ParseInt(head[1], 10, 64)
		if err != nil {
			continue
		}
		subject := ""
		if len(head) == 4 {
			subject = head[3]
		}
		file := ""
		for _, l := range lines[1:] {
			if l = strings.TrimSuffix(l, "\r"); l != "" {
				file = l
				break
			}
		}
		if file == "" {
			continue
		}
		out = append(out, FileVersion{
			Sha:       head[0],
			Summary:   strings.TrimPrefix(subject, checkpointPrefix),
			Author:    head[2],
			Ts:        ts,
			Path:      file,
			Published: notMain != nil && !notMain[head[0]],
		})
	}
	return out, nil
}

// resolveCommit turns a 4-40 hex sha into a full commit reachable from HEAD.
func resolveCommit(dir, sha string) (string, error) {
	// Else a failed rev-parse while git downloads reads as "no such checkpoint".
	if err := platform.GitIsReady(); err != nil {
		return "", err
	}
	hex := len(sha) >= 4 && len(sha) <= 40
	for _, c := range sha {
		hex = hex && (c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F')
	}
	if !hex {
		return "", platform.BadReq("sha must be 4-40 hex characters")
	}
	out, err := platform.Run(dir, "rev-parse", "--verify", "--quiet", sha+"^{commit}")
	if err != nil {
		return "", platform.Enoent("no such checkpoint: " + sha)
	}
	full := strings.TrimSpace(out)
	if _, err := platform.Run(dir, "merge-base", "--is-ancestor", full, "HEAD"); err != nil {
		return "", platform.Enoent("no such checkpoint: " + sha)
	}
	return full, nil
}

// FileAt is path's contents as of commit sha.
func FileAt(dir, sha, path string) (string, error) {
	if strings.HasPrefix(path, "-") {
		return "", platform.BadReq("invalid path")
	}
	for _, s := range strings.Split(path, "/") {
		if s == ".." {
			return "", platform.BadReq("invalid path")
		}
	}
	full, err := resolveCommit(dir, sha)
	if err != nil {
		return "", err
	}
	return platform.Run(dir, "show", full+":"+path)
}
