package assistant

// Managed git (descriptors.rs, manager.rs and resolve.rs managed-git tests).

import (
	"archive/tar"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const gitLockJSON = `{
  "schemaVersion": 1,
  "runtimes": {
    "git": {
      "version": "2.56.1",
      "artifacts": {
        "darwin-arm64": {
          "asset": "dugite-native-v2.56.1-238326e-macOS-arm64.tar.gz",
          "url": "https://example.test/dugite.tar.gz",
          "assetSha256": "aa",
          "downloadBytes": 1,
          "executable": "bin/git",
          "stripComponents": 0,
          "format": "tar.gz"
        }
      }
    }
  }
}`

// gitTar is a dugite-native-shaped archive (./bin/git, helpers in ./libexec/git-core, links)
// with git as the given script.
func gitTar(t *testing.T, git string) (string, string) {
	t.Helper()
	return tarWith(t,
		file("./bin/git", git),
		file("./libexec/git-core/git-remote-http", "#!/bin/sh\necho \"remote-http $*\"\n"),
		file("./etc/gitconfig", "[include]\n  path=/etc/gitconfig\n"),
		file("./share/git-core/templates/description", "Unnamed\n"),
		tarEntry{name: "./libexec/git-core/git-add", typeflag: tar.TypeSymlink, link: "git"},
		tarEntry{name: "./libexec/git-core/git-upload-pack", typeflag: tar.TypeSymlink, link: "git"},
		tarEntry{name: "./libexec/git-core/git-remote-https", typeflag: tar.TypeSymlink, link: "git-remote-http"},
	)
}

func gitSpec(t *testing.T) *RuntimeSpec {
	t.Helper()
	return must(SpecFor(RuntimeGit, DarwinArm64, must(ParseLock(gitLockJSON))))
}

// runIn runs program with a minimal environment; a failed start reads as a failure.
func runIn(program, cwd string, env []string, args ...string) (bool, string) {
	cmd := exec.Command(program, args...)
	cmd.Dir = cwd
	cmd.Env = append([]string{"PATH=/usr/bin:/bin"}, env...)
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func TestGitLauncherSetsGitsFoldersFromWhereItIsEvenAfterAMove(t *testing.T) {
	dir, archive := gitTar(t, "#!/bin/sh\n"+
		"echo \"exec=$GIT_EXEC_PATH\"\n"+
		"echo \"templates=$GIT_TEMPLATE_DIR\"\n"+
		"echo \"config=$GIT_CONFIG_SYSTEM\"\n"+
		"echo \"args=$*\"\n")
	spec := gitSpec(t)
	staging := filepath.Join(dir, ".staging-git")
	must(spec.Stage(archive, staging))
	// The manager renames the staging folder into place; the launcher must follow.
	root := filepath.Join(dir, "git", "2.56.1")
	must(0, os.MkdirAll(filepath.Dir(root), 0o755))
	must(0, os.Rename(staging, root))
	root = must(filepath.EvalSymlinks(root))

	ok, out := runIn(filepath.Join(root, "orso-bin/git"), "/", nil, "status", "--short")

	if !ok {
		t.Fatal(out)
	}
	eq(t, out, "exec="+root+"/libexec/git-core\ntemplates="+root+"/share/git-core/templates\n"+
		"config="+root+"/etc/gitconfig\nargs=status --short\n")
	must(0, spec.Verify(root))
}

func TestGitInstallTurnsNeededLinksIntoHelpersThatRun(t *testing.T) {
	dir, archive := gitTar(t, "#!/bin/sh\necho \"git $*\"\n")
	spec := gitSpec(t)
	root := filepath.Join(dir, "staged")
	must(spec.Stage(archive, root))

	// HTTPS remotes run git-remote-http, which the archive packs without its exec bit kept.
	ok, out := runIn(filepath.Join(root, "libexec/git-core/git-remote-https"), "/", nil, "origin", "https://example.test/r.git")
	if !ok {
		t.Fatal(out)
	}
	eq(t, out, "remote-http origin https://example.test/r.git\n")
	// Local (file://) remotes run git-upload-pack: the git binary's own command.
	ok, out = runIn(filepath.Join(root, "libexec/git-core/git-upload-pack"), "/", nil, "/srv/repo.git")
	if !ok {
		t.Fatal(out)
	}
	eq(t, out, "git upload-pack /srv/repo.git\n")
	// Dashed built-ins modern git doesn't need are left out.
	if _, err := os.Lstat(filepath.Join(root, "libexec/git-core/git-add")); err == nil {
		t.Fatal("git-add was kept")
	}
	must(0, spec.Verify(root))
}

func TestACommitThroughTheGitLauncherKeepsTheUsersGlobalExcludes(t *testing.T) {
	system := must(exec.LookPath("git"))
	dir, archive := gitTar(t, "#!/bin/sh\nunset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\nexec '"+system+"' \"$@\"\n")
	root := filepath.Join(dir, "git")
	must(gitSpec(t).Stage(archive, root))
	launcher := filepath.Join(root, "orso-bin/git")
	home := filepath.Join(dir, "home")
	must(0, os.MkdirAll(home, 0o755))
	must(0, os.WriteFile(filepath.Join(home, "ignore"), []byte("secret.txt\n"), 0o644))
	must(0, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[core]\n\texcludesFile = "+
		filepath.Join(home, "ignore")+"\n[user]\n\tname = T\n\temail = t@example.com\n"), 0o644))
	repo := filepath.Join(dir, "repo")
	must(0, os.MkdirAll(repo, 0o755))
	must(0, os.WriteFile(filepath.Join(repo, "page.md"), []byte("hi\n"), 0o644))
	must(0, os.WriteFile(filepath.Join(repo, "secret.txt"), []byte("token\n"), 0o644))
	env := []string{"HOME=" + home}

	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "commit.gpgsign=false", "commit", "-q", "-m", "first"},
	} {
		if ok, out := runIn(launcher, repo, env, args...); !ok {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	ok, files := runIn(launcher, repo, env, "ls-files")

	if !ok {
		t.Fatal(files)
	}
	eq(t, files, "page.md\n")
}

// fakeInstall is an install folder with just its orso-install.json, as the manager detects it.
func fakeInstall(t *testing.T, store string, id RuntimeID, version string) {
	root := filepath.Join(store, string(id), version)
	must(0, os.MkdirAll(root, 0o755))
	must(0, WriteManifest(root, &InstallManifest{SchemaVersion: 1, Runtime: id, Version: version, Target: "darwin-arm64",
		SourceURL: "https://example.test/a.tar.gz", Executable: "bin/git", Files: map[string]InstallFile{}}))
}

func gitLockFor(version string, archive []byte) *LockFile {
	n := uint64(len(archive))
	return &LockFile{SchemaVersion: 1, Runtimes: map[string]RuntimeLock{"git": {Version: version,
		Artifacts: map[string]RuntimeArtifact{"darwin-arm64": {Asset: "git.tar.gz", URL: "https://example.test/git.tar.gz",
			AssetSHA256: sha(archive), DownloadBytes: &n, Executable: "bin/git", StripComponents: intp(0)}}}}}
}

// gitArchive is a git archive whose bin/git answers --version with version.
func gitArchive(t *testing.T, version string) []byte {
	_, archive := gitTar(t, "#!/bin/sh\necho \"git version "+version+"\"\n")
	return must(os.ReadFile(archive))
}

func TestAnOlderManagedGitShowsUpdateAvailableWithBothVersions(t *testing.T) {
	dir := t.TempDir()
	fakeInstall(t, dir, RuntimeGit, "2.50.0")

	m := NewRuntimeManager(dir, gitLockFor("2.56.1", []byte("x")), DarwinArm64)

	eq(t, must(m.Phase(RuntimeGit)), PhaseUpdateAvailableState("2.50.0", "2.56.1"))
}

func TestThePinnedManagedGitIsReady(t *testing.T) {
	dir := t.TempDir()
	fakeInstall(t, dir, RuntimeGit, "2.56.1")

	m := NewRuntimeManager(dir, gitLockFor("2.56.1", []byte("x")), DarwinArm64)

	eq(t, must(m.Phase(RuntimeGit)), PhaseReadyState("2.56.1", SourceManagedRuntime))
}

// F3.4: a failed git download stays failed until the user asks again (Retry). Nothing in the
// manager starts another attempt on its own, so a broken download can't loop.
func TestAFailedGitDownloadIsNotRetriedUntilAsked(t *testing.T) {
	bytes := gitArchive(t, "2.56.1")
	pinned := append([]byte{}, bytes...)
	pinned[0] ^= 0xff
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Write(bytes)
	}))
	defer srv.Close()
	m := newManager(t.TempDir(), gitLockFor("2.56.1", pinned), srv.URL)
	events, stop := m.Subscribe()
	defer stop()

	if _, err := m.Download(RuntimeGit); err == nil {
		t.Fatal("the corrupted download installed")
	}
	eq(t, must(m.Phase(RuntimeGit)).Kind, PhaseDownloadError)
	drain(events)

	time.Sleep(time.Second)
	if next := drain(events); len(next) != 0 {
		t.Fatalf("a new attempt started on its own: %v", next)
	}
	eq(t, hits.Load(), int32(1))
	eq(t, must(m.Phase(RuntimeGit)).Kind, PhaseDownloadError)
}

func TestCancellingAGitUpdateKeepsUpdateAvailable(t *testing.T) {
	bytes := gitArchive(t, "2.56.1")
	dir := t.TempDir()
	fakeInstall(t, dir, RuntimeGit, "2.50.0")
	m := newManager(dir, gitLockFor("2.56.1", bytes), serve(t, bytes, true))
	events, stop := m.Subscribe()
	defer stop()
	done := make(chan error, 1)
	go func() { _, err := m.Download(RuntimeGit); done <- err }()
	deadline := time.After(5 * time.Second)
	for waiting := true; waiting; {
		select {
		case e := <-events:
			waiting = !(e.Kind == PhaseDownloading && e.Progress != nil && *e.Progress >= 10)
		case <-deadline:
			t.Fatal("the update never got going")
		}
	}

	must(m.Cancel(RuntimeGit))
	eq(t, KindOf(<-done), ErrCanceled)

	eq(t, must(m.Phase(RuntimeGit)), PhaseUpdateAvailableState("2.50.0", "2.56.1"))
}

func TestChildPathPutsTheGitLauncherFolderOnPathNeverGitsBin(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	install(t, store, "git", "2.56.1", "bin/git")
	lock := resolveLock()
	lock.Runtimes["git"] = RuntimeLock{Version: "2.56.1", Artifacts: map[string]RuntimeArtifact{"darwin-arm64": {
		AssetSHA256: "00", Executable: "bin/git", StripComponents: intp(0)}}}
	resolver := NewResolver(store, lock, DarwinArm64).WithLoginShellPath("/usr/bin").
		WithDaemonPath("/daemon").WithGitShim("/shim")

	dirs := filepath.SplitList(resolver.ChildPath(""))

	root := filepath.Join(store, "git/2.56.1")
	eq(t, dirs[0], "/shim")
	launcher, system := -1, -1
	for i, d := range dirs {
		switch d {
		case filepath.Join(root, "orso-bin"):
			launcher = i
		case "/usr/bin":
			system = i
		case filepath.Join(root, "bin"):
			t.Fatalf("git's bin is on PATH: %v", dirs)
		}
	}
	if launcher < 0 || system < 0 || launcher > system {
		t.Fatalf("orso-bin must come before /usr/bin: %s", strings.Join(dirs, ":"))
	}
}
