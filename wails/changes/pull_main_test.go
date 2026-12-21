package changes

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

func TestPullMainFastForwardsTheCheckedOutMain(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	p := must(PullMain(work, nil))
	if !p.Updated || rev(t, work, "main") != remote || current(t, work) != "main" ||
		!exists(filepath.Join(work, "news.md")) || porcelain(t, work) != "" {
		t.Fatal(p, current(t, work))
	}
}

func TestPullMainMovesMainButLeavesTheOpenDraftCheckedOut(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	tip := rev(t, work, branch)
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	p := must(PullMain(work, nil))
	if !p.Updated || rev(t, work, "main") != remote || current(t, work) != branch || rev(t, work, branch) != tip ||
		exists(filepath.Join(work, "news.md")) || porcelain(t, work) != "" {
		t.Fatal(p, current(t, work))
	}
}

func TestPullMainLeavesADivergedMainUntouched(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	commitFile(t, work, "mine.md", "local\n", "local only")
	local := rev(t, work, "main")
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	p := must(PullMain(work, nil))
	if p.Updated || p.Reason != "diverged" || rev(t, work, "main") != local {
		t.Fatal(p)
	}
	// New drafts still start from GitHub's main.
	c := must(Create(work, "Next"))
	if rev(t, work, c.Branch) != remote {
		t.Fatal(rev(t, work, c.Branch), remote)
	}
}

func TestPullMainLeavesACheckedOutMainWithUnsavedEdits(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	local := rev(t, work, "main")
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	write(t, filepath.Join(work, "README.md"), "unsaved\n")
	p := must(PullMain(work, nil))
	if p.Updated || p.Reason != "unsaved-edits" || rev(t, work, "main") != local {
		t.Fatal(p)
	}
}

func TestPullMainGivesUpOnAnUnreachableGitHubWithinFiveSeconds(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	local := rev(t, work, "main")
	// An origin that takes the connection and never answers.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { c.Close() })
		}
	}()
	gitCLI(t, work, "remote", "set-url", "origin", "http://"+ln.Addr().String()+"/acme/site.git")
	start := time.Now()
	p, err := PullMain(work, nil)
	if took := time.Since(start); err != nil || p.Updated || p.Reason != "unreachable" || took > 6*time.Second {
		t.Fatal(p, err, took)
	}
	if rev(t, work, "main") != local {
		t.Fatal("main moved")
	}
}

func TestPullMainWithoutARemoteDoesNothing(t *testing.T) {
	work := localWriterRepo(t)
	p := must(PullMain(work, nil))
	if p.Updated || p.Reason != "no-remote" {
		t.Fatal(p)
	}
}

func TestHTTPPullMainRoute(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	a := newApp(t, platform.ProjectMap{"site": {Dir: work}})
	if s, v := a.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"}); s != 200 || v["updated"] != true {
		t.Fatal(s, v)
	}
	if rev(t, work, "main") != remote {
		t.Fatal("main not pulled")
	}
	if s, v := a.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"}); s != 200 || v["updated"] != false || v["reason"] != "up-to-date" {
		t.Fatal(s, v)
	}
	if s, _ := a.call("POST", "/api/changes/pull-main", map[string]any{}); s != 400 {
		t.Fatal(s)
	}
}
