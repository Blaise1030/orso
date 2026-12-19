package changes

import (
	"strings"
	"testing"
)

// Breaks if gitRaw's extra env replaces the environment GitCommand set, dropping
// GIT_OPTIONAL_LOCKS=0 (see platform/optionallocks_test.go).
func TestGitRawKeepsOptionalLocksOff(t *testing.T) {
	t.Setenv("GIT_OPTIONAL_LOCKS", "1") // the daemon's own value must not decide the result
	_, out, _, err := gitRaw(t.TempDir(), []string{"ORSO_TEST=1"}, nil, "-c", "alias.optlocks=!printenv GIT_OPTIONAL_LOCKS || true", "optlocks")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "0" {
		t.Errorf("GIT_OPTIONAL_LOCKS = %q, want 0", got)
	}
}
