package assistant

// Port of the #[cfg(test)] blocks in src/assistant/runtime/resolve.rs and acp_registry.rs.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func u64(v uint64) *uint64 { return &v }
func intp(v int) *int      { return &v }

func artifactFor(pkg, asset, exe string) RuntimeArtifact {
	return RuntimeArtifact{Package: pkg, Asset: asset, URL: "https://example.test/" + asset, AssetSHA256: "00",
		Executable: exe, Executables: []string{exe}, Root: "package", StripComponents: intp(1), Format: "tar.gz"}
}

func resolveLock() *LockFile {
	return &LockFile{SchemaVersion: 1,
		Runtimes: map[string]RuntimeLock{
			"opencode": {Version: "2.2.5", Artifacts: map[string]RuntimeArtifact{
				"darwin-arm64": artifactFor("@opencode/cli-darwin-arm64", "opencode.tar.gz", "bin/opencode")}},
			// Claude is present so minimum-version fallback can be exercised.
			"claude": {Version: "2.1.318", SDKVersion: "0.3.318", Artifacts: map[string]RuntimeArtifact{
				"darwin-arm64": artifactFor("@anthropic-ai/claude-agent-sdk-darwin-arm64", "claude.tar.gz", "bin/claude")}},
		},
		ACP: map[string]ACPPackage{"claude": {Package: "@agentclientprotocol/claude-agent-acp", Version: "0.100.0"}},
	}
}

// install writes a fake managed install (a shell stub, never a real CLI) with its manifest.
func install(t *testing.T, store, id, version, exe string) string {
	t.Helper()
	root := filepath.Join(store, id, version)
	path := filepath.Join(root, exe)
	must(0, os.MkdirAll(filepath.Dir(path), 0o755))
	must(0, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755))
	rid := must(ParseRuntimeID(id))
	must(0, WriteManifest(root, &InstallManifest{SchemaVersion: 1, Runtime: rid, Version: version, Target: "darwin-arm64",
		SourceURL: "https://example.test", Executable: exe, Files: map[string]InstallFile{exe: {SHA256: "00", Size: 10, Mode: 0o755}}}))
	return root
}

func systemBin(t *testing.T, dir, name string) {
	must(0, os.MkdirAll(dir, 0o755))
	must(0, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755))
}

func TestManagedIsPreferredOverSystem(t *testing.T) {
	dir := t.TempDir()
	store, system := filepath.Join(dir, "store"), filepath.Join(dir, "system")
	install(t, store, "opencode", "2.2.5", "bin/opencode")
	systemBin(t, system, "opencode")
	r := must(NewResolver(store, resolveLock(), DarwinArm64).WithLoginShellPath(system).Resolve("opencode"))
	eq(t, r.Source, ResolveManaged)
	eq(t, r.Version, "2.2.5")
	eq(t, r.Managed, true)
	eq(t, r.Executable, filepath.Join(store, "opencode/2.2.5/bin/opencode"))
}

func TestSystemFallbackUsesLoginPathThenDaemonPath(t *testing.T) {
	dir := t.TempDir()
	store, system := filepath.Join(dir, "store"), filepath.Join(dir, "system")
	systemBin(t, system, "opencode")
	r := must(NewResolver(store, resolveLock(), DarwinArm64).WithLoginShellPath(system).WithDaemonPath("/definitely/not/here").Resolve("opencode"))
	eq(t, r.Source, ResolveSystem)
	eq(t, r.Executable, filepath.Join(system, "opencode"))
}

func TestAbsolutePathsAndUnknownIDsResolve(t *testing.T) {
	dir := t.TempDir()
	store, system := filepath.Join(dir, "store"), filepath.Join(dir, "system")
	systemBin(t, system, "my-agent")
	res := NewResolver(store, resolveLock(), DarwinArm64).WithLoginShellPath(system)
	eq(t, must(res.Resolve("my-agent")).Source, ResolveSystem)
	eq(t, must(res.Resolve(filepath.Join(system, "my-agent"))).Source, ResolveSystem)
	if _, err := res.Resolve("./missing-agent"); err == nil {
		t.Fatal("resolved a missing agent")
	}
}

func TestManagedBelowMinimumFallsBackToSystem(t *testing.T) {
	dir := t.TempDir()
	store, system := filepath.Join(dir, "store"), filepath.Join(dir, "system")
	install(t, store, "claude", "2.1.100", "bin/claude")
	systemBin(t, system, "claude")
	eq(t, must(NewResolver(store, resolveLock(), DarwinArm64).WithLoginShellPath(system).Resolve("claude")).Source, ResolveSystem)
}

func TestACPPrecedenceIsEnvAgentsManagedSystem(t *testing.T) {
	src := func(e, a, m, s []string) ACPSource { r, _ := ACPPrecedence(e, a, m, s); return r.Source }
	eq(t, src([]string{"env"}, []string{"agents"}, []string{"managed"}, []string{"system"}), ACPFromEnv)
	eq(t, src(nil, []string{"agents"}, []string{"managed"}, []string{"system"}), ACPFromAgentsConfig)
	eq(t, src(nil, nil, []string{"managed"}, []string{"system"}), ACPFromManaged)
	eq(t, src(nil, nil, nil, []string{"system"}), ACPFromSystem)
	if _, ok := ACPPrecedence(nil, nil, nil, nil); ok {
		t.Fatal("none")
	}
	if _, ok := ACPPrecedence([]string{}, nil, nil, nil); ok {
		t.Fatal("empty env")
	}
}

func TestManagedOpencodeACPUsesTheAbsoluteExecutable(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	install(t, store, "opencode", "2.2.5", "bin/opencode")
	acp, _ := NewResolver(store, resolveLock(), DarwinArm64).WithACPEnv(nil).ACP("opencode")
	eq(t, acp.Source, ACPFromManaged)
	eq(t, acp.Argv, []string{filepath.Join(store, "opencode/2.2.5/bin/opencode"), "acp"})
}

func TestExplicitOverridesBeatManaged(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	install(t, store, "opencode", "2.2.5", "bin/opencode")
	o := AgentACPOverrides{}
	o.Insert("opencode", []string{"agents", "acp"})
	acp, _ := NewResolver(store, resolveLock(), DarwinArm64).WithACPEnv([]string{"env"}).WithAgentsACP(o).ACP("opencode")
	eq(t, acp.Source, ACPFromEnv)
	eq(t, acp.Argv, []string{"env"})
	acp, _ = NewResolver(store, resolveLock(), DarwinArm64).WithACPEnv(nil).WithAgentsACP(o).ACP("opencode")
	eq(t, acp.Source, ACPFromAgentsConfig)
}

func writeAdapterFixture(t *testing.T, store string) string {
	prefix := filepath.Join(store, "acp/claude")
	bin := filepath.Join(prefix, "node_modules/@agentclientprotocol/claude-agent-acp/dist/index.js")
	must(0, os.MkdirAll(filepath.Dir(bin), 0o755))
	must(0, os.WriteFile(filepath.Join(prefix, "orso-adapter.json"), []byte(`{"schemaVersion":1,"provider":"claude",`+
		`"package":"@agentclientprotocol/claude-agent-acp","version":"0.100.0",`+
		`"bin":"node_modules/@agentclientprotocol/claude-agent-acp/dist/index.js","installedAt":0}`), 0o644))
	must(0, os.WriteFile(bin, []byte("#!/usr/bin/env node\n"), 0o644))
	return bin
}

func TestManagedAdapterArgvIsPreferredButOverridesWin(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	install(t, store, "node", "26.13.0", "bin/node")
	install(t, store, "claude", "2.1.318", "bin/claude")
	bin := writeAdapterFixture(t, store)
	res := NewResolver(store, resolveLock(), DarwinArm64).WithACPEnv(nil)
	acp, _ := res.ACP("claude")
	eq(t, acp.Source, ACPFromManaged)
	eq(t, acp.Argv, []string{filepath.Join(store, "node/26.13.0/bin/node"), bin})
	res = res.WithAgentsACP(AgentACPOverrides{"claude": {"agents", "acp"}})
	acp, _ = res.ACP("claude")
	eq(t, acp.Source, ACPFromAgentsConfig)
	acp, _ = res.WithACPEnv([]string{"env"}).ACP("claude")
	eq(t, acp.Source, ACPFromEnv)
}

func TestManagedAdapterDrivesASystemCLI(t *testing.T) {
	// The writer's own claude (no managed copy) still chats through the pinned adapter on
	// managed Node; it must not fall through to the unpinned npx system adapter.
	store := filepath.Join(t.TempDir(), "store")
	install(t, store, "node", "26.13.0", "bin/node")
	bin := writeAdapterFixture(t, store)
	acp, _ := NewResolver(store, resolveLock(), DarwinArm64).WithACPEnv(nil).ACP("claude")
	eq(t, acp.Source, ACPFromManaged)
	eq(t, acp.Argv, []string{filepath.Join(store, "node/26.13.0/bin/node"), bin})
}

func TestPathOrderIsGitNodeProvidersLoginDaemon(t *testing.T) {
	path := BuildPath(PathParts{GitShim: "/shim", ManagedNodeBin: "/node/bin", ProviderBins: []string{"/managed/provider/bin"},
		LoginShell: "/login/bin:/node/bin", Daemon: "/daemon/bin:/login/bin", Extra: []string{"/extra"}})
	eq(t, filepath.SplitList(path), []string{"/shim", "/node/bin", "/managed/provider/bin", "/login/bin", "/daemon/bin", "/extra"})
}

func TestChildPathIncludesManagedBins(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	install(t, store, "opencode", "2.2.5", "bin/opencode")
	dirs := filepath.SplitList(NewResolver(store, resolveLock(), DarwinArm64).WithLoginShellPath("/login").
		WithDaemonPath("/daemon").WithGitShim("/shim").ChildPath("opencode"))
	eq(t, dirs[0], "/shim")
	eq(t, dirs[1], filepath.Join(store, "opencode/2.2.5/bin"))
	if !strings.Contains(strings.Join(dirs, ":"), "/login") || !strings.Contains(strings.Join(dirs, ":"), "/daemon") {
		t.Fatal(dirs)
	}
}

func TestParseACPOverrideIgnoresBadJSON(t *testing.T) {
	s := func(v string) *string { return &v }
	argv, ok := ParseACPOverride(s(`["a","b"]`))
	eq(t, argv, []string{"a", "b"})
	eq(t, ok, true)
	for _, raw := range []*string{s("nope"), s("[]"), nil} {
		if _, ok := ParseACPOverride(raw); ok {
			t.Fatal(raw)
		}
	}
}

// --- acp_registry.rs ---

func registry(t *testing.T) (*ACPRegistry, string) {
	dir := t.TempDir()
	fixture := string(must(os.ReadFile("testdata/acp-registry-fixture.json")))
	return ACPRegistryFromIndexJSON(dir, fixture), dir
}

func TestFiltersAgentsMissingHostPlatform(t *testing.T) {
	reg, _ := registry(t)
	var ids []string
	for _, a := range must(reg.ListForPlatform("darwin-aarch64")) {
		ids = append(ids, a.ID)
	}
	all := strings.Join(ids, ",")
	if !strings.Contains(all, "npx-agent") || !strings.Contains(all, "unpinned-bad") || strings.Contains(all, "linux-only") {
		t.Fatal(ids)
	}
}

func TestInstallRequiresLicenseAckWhenLicenseURLSet(t *testing.T) {
	reg, _ := registry(t)
	_, err := reg.Install("npx-agent", false)
	errContains(t, err, "acceptLicense")
}

func TestInstallNpxRejectsLatestPackage(t *testing.T) {
	reg, _ := registry(t)
	_, err := reg.Install("unpinned-bad", true)
	errContains(t, err, "@latest", "pin")
}

func TestInstallNpxWritesManifest(t *testing.T) {
	reg, dir := registry(t)
	got := must(reg.Install("npx-agent", true))
	eq(t, got.ACP, []string{"npx", "--yes", "@example/npx-agent@1.2.3", "--acp"})
	if !isFile(filepath.Join(dir, "acp-registry/npx-agent/1.2.3/orso-install.json")) {
		t.Fatal("manifest missing")
	}
}

// Go-only: binary platform keys keep index order (serde_json preserve_order).
func TestRegistryListsBinaryPlatforms(t *testing.T) {
	reg, _ := registry(t)
	for _, a := range must(reg.ListCachedOrFetch()) {
		if a.ID == "linux-only" {
			eq(t, a.Platforms, []string{"linux-x86_64"})
		}
	}
}

// A login shell that prints text at start (zsh's "Restored session: …") or exit must not leak it into PATH.
func TestLoginShellPathIgnoresStartupBanner(t *testing.T) {
	shell := filepath.Join(t.TempDir(), "fakeshell")
	script := "#!/bin/sh\necho 'Restored session: Sun 13 Dec 2026'\nPATH=/a/bin:/b/bin /bin/sh -c \"$2\"\necho logout\n"
	if err := os.WriteFile(shell, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)
	eq(t, LoginShellPath(), "/a/bin:/b/bin")
}
