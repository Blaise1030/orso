package assistant

// Port of the #[cfg(test)] blocks in src/assistant/runtime/archive.rs and descriptors.rs.

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tarEntry struct {
	name     string
	data     string
	typeflag byte
	link     string
}

func writeTar(t *testing.T, path string, entries ...tarEntry) string {
	t.Helper()
	f := must(os.Create(path))
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Size: int64(len(e.data)), Mode: 0o644, Typeflag: tar.TypeReg, Format: tar.FormatGNU}
		if e.typeflag != 0 {
			h.Typeflag, h.Size, h.Linkname = e.typeflag, 0, e.link
		}
		must(0, tw.WriteHeader(h))
		must(tw.Write([]byte(e.data)))
	}
	must(0, tw.Close())
	must(0, gz.Close())
	must(0, f.Close())
	return path
}

func tarWith(t *testing.T, entries ...tarEntry) (string, string) {
	dir := t.TempDir()
	return dir, writeTar(t, filepath.Join(dir, "fixture.tar.gz"), entries...)
}

func file(name, data string) tarEntry { return tarEntry{name: name, data: data} }

func opts(exe string) ExtractOptions { return NewExtractOptions("package", exe) }

func errContains(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %q", want)
	}
	for _, w := range want {
		if strings.Contains(err.Error(), w) {
			return
		}
	}
	t.Fatalf("error %q does not mention %q", err, want)
}

func mode(t *testing.T, path string) os.FileMode { return must(os.Stat(path)).Mode().Perm() }

func TestExtractsTarGzAndSetsOnlyTheExecutable(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "#!/bin/sh\necho hi\n"), file("package/README.md", "read me"))
	dest := filepath.Join(dir, "out")
	must(0, Extract(archive, dest, opts("bin/tool")))
	eq(t, string(must(os.ReadFile(filepath.Join(dest, "bin/tool")))), "#!/bin/sh\necho hi\n")
	eq(t, mode(t, filepath.Join(dest, "bin/tool")), os.FileMode(0o755))
	eq(t, mode(t, filepath.Join(dest, "README.md")), os.FileMode(0o644))
}

func TestRejectsParentTraversal(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "x"), file("package/../escape", "x"))
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "escapes")
}

func TestRejectsAbsolutePaths(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "x"), file("/tmp/escape", "x"))
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "absolute")
}

func TestRejectsSymlinksByDefaultAndCanSkipThem(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "x"), tarEntry{name: "package/bin/alias", typeflag: tar.TypeSymlink, link: "tool"})
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "symbolic link")
	skip := opts("bin/tool")
	skip.Symlinks = SymlinkSkip
	must(0, Extract(archive, filepath.Join(dir, "skip"), skip))
	if exists(filepath.Join(dir, "skip/bin/alias")) {
		t.Fatal("link extracted")
	}
}

func TestRejectsHardLinks(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "x"), tarEntry{name: "package/bin/hard", typeflag: tar.TypeLink})
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "hard link")
}

func TestRejectsDeviceEntries(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "x"), tarEntry{name: "package/dev", typeflag: tar.TypeChar})
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "special file")
}

func TestRejectsDuplicatePaths(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "one"), file("package/bin/tool", "two"))
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "duplicate")
}

func TestRejectsUnexpectedRoots(t *testing.T) {
	dir, archive := tarWith(t, file("other/bin/tool", "x"))
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "unexpected archive root")
}

func TestRejectsOversizedTrees(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/tool", "0123456789"))
	small := opts("bin/tool")
	small.Limits.MaxTotalBytes = 5
	errContains(t, Extract(archive, filepath.Join(dir, "out"), small), "total size")
}

func TestRequiresTheDocumentedExecutable(t *testing.T) {
	dir, archive := tarWith(t, file("package/README.md", "read me"))
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "executable is missing")
}

func zipWith(t *testing.T, entries ...tarEntry) (string, string) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.zip")
	f := must(os.Create(path))
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.typeflag == tar.TypeSymlink {
			h.SetMode(os.ModeSymlink | 0o777)
		} else {
			h.SetMode(0o644)
		}
		w := must(zw.CreateHeader(h))
		data := e.data
		if e.typeflag == tar.TypeSymlink {
			data = e.link
		}
		must(w.Write([]byte(data)))
	}
	must(0, zw.Close())
	must(0, f.Close())
	return dir, path
}

func TestExtractsZipAndRejectsTraversal(t *testing.T) {
	dir, archive := zipWith(t, file("package/bin/tool", "#!/bin/sh\n"))
	dest := filepath.Join(dir, "out")
	must(0, Extract(archive, dest, opts("bin/tool")))
	if !isFile(filepath.Join(dest, "bin/tool")) {
		t.Fatal("not extracted")
	}
	dir2, bad := zipWith(t, file("package/../escape", "x"))
	errContains(t, Extract(bad, filepath.Join(dir2, "out"), opts("bin/tool")), "unsafe zip path", "escapes", "unexpected archive root")
}

func TestZipRejectsSymlinkEntries(t *testing.T) {
	dir, archive := zipWith(t, tarEntry{name: "package/bin/alias", typeflag: tar.TypeSymlink, link: "tool"})
	errContains(t, Extract(archive, filepath.Join(dir, "out"), opts("bin/tool")), "symbolic link")
}

func TestUncompressedSizeHelperMatchesContent(t *testing.T) {
	_, archive := tarWith(t, file("package/bin/tool", "12345"))
	if must(ExtractTarGzSize(archive)) < 5 {
		t.Fatal("size")
	}
}

// --- descriptors.rs ---

const testLock = `{
  "schemaVersion": 1,
  "runtimes": {
    "node": {"version": "26.13.0", "artifacts": {"darwin-arm64": {
      "asset": "node-v26.13.0-darwin-arm64.tar.gz",
      "url": "https://nodejs.org/dist/v26.13.0/node-v26.13.0-darwin-arm64.tar.gz",
      "assetSha256": "aa", "downloadBytes": 1, "installedBytes": 2, "executable": "bin/node"}}},
    "git": {"version": "2.56.1", "artifacts": {"darwin-arm64": {
      "asset": "dugite-native-v2.56.1-238326e-macOS-arm64.tar.gz",
      "url": "https://github.com/desktop/dugite-native/releases/download/v2.56.1/dugite-native-v2.56.1-238326e-macOS-arm64.tar.gz",
      "assetSha256": "dd", "downloadBytes": 5, "executable": "bin/git", "stripComponents": 0}}},
    "opencode": {"version": "2.2.5", "registry": "https://registry.npmjs.org", "artifacts": {"darwin-arm64": {
      "package": "@opencode/cli-darwin-arm64", "asset": "cli-darwin-arm64-2.2.5.tgz",
      "assetSha256": "bb", "binarySha256": "cc", "downloadBytes": 3, "installedBytes": 4, "executable": "bin/opencode"}}},
    "claude": {"version": "2.1.318", "sdkVersion": "0.3.318", "registry": "https://registry.npmjs.org", "artifacts": {"darwin-arm64": {
      "package": "@anthropic-ai/claude-agent-sdk-darwin-arm64", "asset": "claude-agent-sdk-darwin-arm64-0.3.318.tgz",
      "assetSha256": "dd", "downloadBytes": 5, "executable": "bin/claude"}}},
    "codex": {"version": "0.166.0", "tag": "rust-v0.166.0", "repository": "https://github.com/openai/codex", "artifacts": {"darwin-arm64": {
      "asset": "codex-package-aarch64-apple-darwin.tar.gz", "assetSha256": "ee", "downloadBytes": 6, "executable": "bin/codex"}}},
    "cursor": {"version": "2026.11.05-86047df", "distribution": "https://downloads.cursor.com/lab", "artifacts": {"darwin-arm64": {
      "url": "https://downloads.cursor.com/lab/2026.11.05-86047df/darwin/arm64/agent-cli-package.tar.gz",
      "asset": "agent-cli-package.tar.gz", "assetSha256": "ff", "downloadBytes": 7, "installedBytes": 8,
      "executable": "cursor-agent", "executables": ["cursor-agent", "node"],
      "files": {"cursor-agent": "11", "node": "22", "index.js": "33"}}}}
  },
  "acp": {
    "claude": {"package": "@agentclientprotocol/claude-agent-acp", "version": "0.100.0"},
    "codex": {"package": "@agentclientprotocol/codex-acp", "version": "2.5.0"}
  }
}`

func TestParsesLockAndSelectsTargets(t *testing.T) {
	lock := must(ParseLock(testLock))
	eq(t, lock.IDs(), AllRuntimes)
	eq(t, must(lock.Runtime(RuntimeClaude)).SDKVersion, "0.3.318")
	eq(t, *must(lock.Artifact(RuntimeNode, DarwinArm64)).DownloadBytes, uint64(1))
	_, err := lock.Artifact(RuntimeNode, DarwinX64)
	eq(t, KindOf(err), ErrUnsupportedTarget)
	target, ok := ParseTarget("darwin-x64")
	eq(t, target, DarwinX64)
	eq(t, ok, true)
	eq(t, DarwinX64.Arch(), "x64")
}

func TestTheCommittedLockCoversEveryRuntimeAndTarget(t *testing.T) {
	lock := must(LoadLock("../../agent-runtime.lock.json"))
	for _, id := range AllRuntimes {
		for _, target := range []RuntimeTarget{DarwinArm64, DarwinX64} {
			s, err := SpecFor(id, target, lock)
			if err != nil {
				t.Fatalf("%s/%s: %v", id, target, err)
			}
			if len(s.SHA256) != 64 || s.DownloadBytes == nil || s.Executable == "" || s.SourceURL == "" {
				t.Fatalf("%s/%s: %+v", id, target, s)
			}
			if s.BinarySHA256 != "" && len(s.BinarySHA256) != 64 {
				t.Fatal(id, target)
			}
			for _, h := range s.Files {
				if len(h) != 64 {
					t.Fatal(id, target)
				}
			}
		}
	}
}

func TestSpecsHaveTheDocumentedLayouts(t *testing.T) {
	lock := must(ParseLock(testLock))
	node := must(SpecFor(RuntimeNode, DarwinArm64, lock))
	eq(t, node.ExpectedRoot, "node-v26.13.0-darwin-arm64")
	eq(t, node.StripComponents, 1)
	eq(t, node.Symlinks, SymlinkSkip)
	claude := must(SpecFor(RuntimeClaude, DarwinArm64, lock))
	eq(t, claude.ExpectedRoot, "package")
	eq(t, claude.SDKVersion, "0.3.318")
	cursor := must(SpecFor(RuntimeCursor, DarwinArm64, lock))
	eq(t, cursor.ExpectedRoot, "dist-package")
	eq(t, cursor.Executables, []string{"cursor-agent", "node"})
	codex := must(SpecFor(RuntimeCodex, DarwinArm64, lock))
	eq(t, codex.ExpectedRoot, "")
	eq(t, codex.StripComponents, 0)
	eq(t, codex.SourceURL, "https://github.com/openai/codex/releases/download/rust-v0.166.0/codex-package-aarch64-apple-darwin.tar.gz")
}

func TestParsesEachProviderVersionOutput(t *testing.T) {
	for _, c := range []struct {
		id        RuntimeID
		out, want string
	}{
		{RuntimeNode, "v26.13.0\n", "26.13.0"},
		{RuntimeOpenCode, "opencode v2.2.5\n", "2.2.5"},
		{RuntimeClaude, "2.1.318 (Claude Code)\n", "2.1.318"},
		{RuntimeCodex, "codex-cli 0.166.0\n", "0.166.0"},
		{RuntimeCursor, "2026.11.05-86047df\n", "2026.11.05-86047df"},
	} {
		eq(t, must(ParseVersion(c.id, c.out)), c.want, c.id)
	}
	if _, err := ParseVersion(RuntimeClaude, "no version here"); err == nil {
		t.Fatal("parsed a version from nothing")
	}
}

func TestVersionFloorsCompareNumerically(t *testing.T) {
	eq(t, VersionMeetsMinimum("0.166.0", CodexMinimum), true)
	eq(t, VersionMeetsMinimum("0.155.9", CodexMinimum), false)
	eq(t, VersionMeetsMinimum("2.1.232", ClaudeMinimum), true)
	eq(t, VersionMeetsMinimum("2.1.9", ClaudeMinimum), false)
	eq(t, VersionCmp("2.1.232", "2.1.232-beta"), 1)
	eq(t, VersionCmp("v2.1.1", "2.1.1"), 0)
}

func specFor(id RuntimeID, version, exe string) *RuntimeSpec {
	return &RuntimeSpec{ID: id, Version: version, Target: DarwinArm64, SourceURL: "https://example.test/a.tar.gz",
		Format: TarGz, ExpectedRoot: "package", StripComponents: 1, Executable: exe, Executables: []string{exe},
		SHA256: "00", Files: map[string]string{}, Symlinks: SymlinkReject}
}

func TestStageWritesAManifestWithEveryFileHash(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/opencode", "#!/bin/sh\necho 2.2.5\n"), file("package/package.json", `{"version":"2.2.5"}`))
	dest := filepath.Join(dir, "staged")
	s := specFor(RuntimeOpenCode, "2.2.5", "bin/opencode")
	m := must(s.Stage(archive, dest))
	eq(t, m.Runtime, RuntimeOpenCode)
	eq(t, m.Version, "2.2.5")
	eq(t, m.Target, "darwin-arm64")
	eq(t, m.FileSHA256("bin/opencode"), must(HashFile(filepath.Join(dest, "bin/opencode"))))
	if _, ok := m.Files["package.json"]; !ok || !isFile(filepath.Join(dest, "orso-install.json")) {
		t.Fatal("manifest incomplete")
	}
	must(0, s.Verify(dest))
	if !isExecutable(filepath.Join(dest, "bin/opencode")) {
		t.Fatal("not executable")
	}
}

func TestClaudeExecutableMovesUnderBin(t *testing.T) {
	dir, archive := tarWith(t, file("package/claude", "#!/bin/sh\necho 2.1.318\n"), file("package/package.json", "{}"))
	dest := filepath.Join(dir, "staged")
	s := specFor(RuntimeClaude, "2.1.318", "bin/claude")
	m := must(s.Stage(archive, dest))
	if !isFile(filepath.Join(dest, "bin/claude")) || exists(filepath.Join(dest, "claude")) {
		t.Fatal("claude not moved")
	}
	if _, ok := m.Files["bin/claude"]; !ok {
		t.Fatal("manifest")
	}
	must(0, s.Verify(dest))
}

func TestNodeGetsRealNpmAndNpxWrappers(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/node", "#!/bin/sh\necho v26.13.0\n"),
		file("package/lib/node_modules/npm/bin/npm-cli.js", "// npm"), file("package/lib/node_modules/npm/bin/npx-cli.js", "// npx"))
	dest := filepath.Join(dir, "staged")
	s := specFor(RuntimeNode, "26.13.0", "bin/node")
	s.Symlinks = SymlinkSkip
	must(s.Stage(archive, dest))
	for _, name := range []string{"npm", "npx"} {
		path := filepath.Join(dest, "bin", name)
		if !isExecutable(path) || !strings.Contains(string(must(os.ReadFile(path))), "node_modules/npm/bin") {
			t.Fatal(name)
		}
	}
	must(0, s.Verify(dest))
}

func TestVerifyRejectsATamperedFile(t *testing.T) {
	dir, archive := tarWith(t, file("package/bin/opencode", "#!/bin/sh\necho ok\n"))
	dest := filepath.Join(dir, "staged")
	s := specFor(RuntimeOpenCode, "2.2.5", "bin/opencode")
	must(s.Stage(archive, dest))
	os.WriteFile(filepath.Join(dest, "bin/opencode"), []byte("tampered"), 0o755)
	if k := KindOf(s.Verify(dest)); k != ErrInvalidManifest && k != ErrHashMismatch {
		t.Fatal(k)
	}
}

func TestManifestRoundtrips(t *testing.T) {
	dir := t.TempDir()
	_, archive := tarWith(t, file("package/bin/opencode", "#!/bin/sh\n"))
	m := must(specFor(RuntimeOpenCode, "2.2.5", "bin/opencode").Stage(archive, dir))
	read := must(ReadManifest(dir))
	eq(t, read, m)
	eq(t, read.Version, "2.2.5")
}
