package projects

import "testing"

// Breaks if git's extra env replaces the environment GitCommand set, dropping
// GIT_OPTIONAL_LOCKS=0 (see platform/optionallocks_test.go).
func TestGitKeepsOptionalLocksOff(t *testing.T) {
	t.Setenv("GIT_OPTIONAL_LOCKS", "1") // the daemon's own value must not decide the result
	err := git(t.TempDir(), []string{"ORSO_TEST=1"}, 0, "-c", `alias.optlocks=!test "$GIT_OPTIONAL_LOCKS" = 0`, "optlocks")
	if err != nil {
		t.Errorf("GIT_OPTIONAL_LOCKS is not 0: %v", err)
	}
}
