package platform

import "testing"

// src/git.rs default_branch_reads_origin_head_and_falls_back_to_main.
func TestDefaultBranchReadsOriginHeadAndFallsBackToMain(t *testing.T) {
	for in, want := range map[string]string{
		"refs/remotes/origin/master\n":     "master",
		"refs/remotes/origin/main":         "main",
		"refs/remotes/origin/release/2026": "release/2026",
		// No origin/HEAD (no remote, or origin added after the project was made).
		"": "main",
		// Not a plain branch name orso can pass to git or put in a GitHub URL as it is.
		"refs/remotes/upstream/master": "main",
		"refs/remotes/origin/-x":       "main",
		"refs/remotes/origin/a..b":     "main",
		"refs/remotes/origin/a?b":      "main",
		"refs/remotes/origin/a#b":      "main",
		"refs/remotes/origin/HEAD":     "main",
	} {
		if got := DefaultBranchFrom(in, true); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if got := DefaultBranchFrom("refs/remotes/origin/master", false); got != "main" {
		t.Errorf("failed symbolic-ref: got %q", got)
	}
	if !IsDefaultBranch("Master", "master") || IsDefaultBranch("main", "master") {
		t.Error("IsDefaultBranch is case-insensitive and exact")
	}
}
