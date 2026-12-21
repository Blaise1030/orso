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

func TestPullMainLeavesADivergedMainUntouchedWhileADraftIsOpen(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	commitFile(t, work, "mine.md", "local\n", "local only")
	local := rev(t, work, "main")
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	p := must(PullMain(work, nil))
	if p.Updated || p.Reason != "diverged" || rev(t, work, "main") != local || current(t, work) != branch {
		t.Fatal(p, current(t, work))
	}
}

func TestPullMainMovesMainWhileTheOpenDraftHasUnsavedEdits(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	write(t, filepath.Join(work, "first.md"), "unsaved\n")
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	p := must(PullMain(work, nil))
	if !p.Updated || rev(t, work, "main") != remote || current(t, work) != branch || read(t, filepath.Join(work, "first.md")) != "unsaved\n" {
		t.Fatal(p, current(t, work))
	}
}

func TestPullMainLeavesACheckedOutMainWithUnsavedEdits(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	local := rev(t, work, "main")
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	write(t, filepath.Join(work, "README.md"), "unsaved\n")
	p := must(PullMain(work, nil))
	if p.Updated || p.Reason != "unsaved-edits" || rev(t, work, "main") != local || read(t, filepath.Join(work, "README.md")) != "unsaved\n" {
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
		var held []net.Conn
		defer func() {
			for _, c := range held {
				c.Close()
			}
		}()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			held = append(held, c)
		}
	}()
	gitCLI(t, work, "remote", "set-url", "origin", "http://"+ln.Addr().String()+"/acme/site.git")
	type result struct {
		p   *Pulled
		err error
	}
	done := make(chan result, 1)
	go func() { p, err := PullMain(work, nil); done <- result{p, err} }()
	select {
	case r := <-done:
		if r.err != nil || r.p.Updated || r.p.Reason != "unreachable" {
			t.Fatal(r.p, r.err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("PullMain still waiting on GitHub after 6 s")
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
	if s, _ := a.call("POST", "/api/changes/pull-main", map[string]any{"project": "nope"}); s != 404 {
		t.Fatal(s)
	}
}
