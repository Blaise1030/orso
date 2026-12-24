package main

import (
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// TestMain lets a test run main() in a process of its own.
func TestMain(m *testing.M) {
	if os.Getenv("ORSO_TEST_RUN_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runMain runs the app with args as if it were asked to be the update helper, but not what to install:
// the helper then exits with 2.
func runMain(t *testing.T, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "ORSO_TEST_RUN_MAIN=1", "WAILS_UPDATER_HELPER=1")
	out, _ := cmd.CombinedOutput()
	return cmd.ProcessState.ExitCode(), string(out)
}

// The updater starts the app without arguments to swap it.
func TestAppAnswersAsUpdateHelper(t *testing.T) {
	if code, out := runMain(t); code != 2 {
		t.Fatalf("exit %d, want the helper's 2: %s", code, out)
	}
}

// Agents run this binary as `ctl` and `git-shim` with an environment they choose: that must not reach the
// helper, which replaces and opens whatever it is told to.
func TestAgentCommandsNeverActAsUpdateHelper(t *testing.T) {
	if code, out := runMain(t, "ctl"); code != 0 || !strings.Contains(out, "preview-status") {
		t.Fatalf("ctl: exit %d, want 0 and its help: %s", code, out)
	}
	if code, out := runMain(t, "git-shim", "--", "--version"); code == 2 {
		t.Fatalf("git-shim acted as the helper: %s", out)
	}
}

// F2.4: the helper opens a second Orso when this one still runs after 30 seconds, so restarting to update
// ends it after 20, whether the window doesn't close or the daemon never stops.
func TestRestartingToUpdateNeverTakesLongerThan20Seconds(t *testing.T) {
	for name, windowCloses := range map[string]bool{"the daemon never stops": true, "the window never closes": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				began, exited := time.Now(), make(chan time.Duration, 1)
				never := make(chan struct{})
				defer close(never)
				var asked, stopped atomic.Int32
				go quitToUpdate(func() { stopped.Add(1) }, func() {
					asked.Add(1)
					if !windowCloses {
						<-never
					}
				}, func(int) { exited <- time.Since(began) })
				select {
				case after := <-exited:
					if asked.Load() != 1 {
						t.Errorf("asked the window to close %d times, want 1", asked.Load())
					}
					if stopped.Load() != 1 { // its preview servers and agents outlive Orso otherwise
						t.Errorf("told the daemon to stop %d times, want 1", stopped.Load())
					}
					if after != 20*time.Second {
						t.Errorf("exited after %v, want 20s", after)
					}
				case <-time.After(30 * time.Second):
					t.Error("still running after 30s: the helper opens a second Orso")
				}
			})
		})
	}
}

func TestANightlyBuildHasItsOwnName(t *testing.T) {
	for version, want := range map[string]string{"0.1.41": "orso", "dev": "orso", "0.1.41-nightly.20261225": "orso nightly"} {
		if got := appName(version); got != want {
			t.Errorf("appName(%q) = %q, want %q", version, got, want)
		}
	}
}
