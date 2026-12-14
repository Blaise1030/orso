package assistant

// Port of src/assistant/runtime/descriptors.rs: the runtime lock file, pinned descriptors,
// staging and verification.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CodexMinimum is the minimum Codex version that speaks the ACP bridge orso uses.
const CodexMinimum = "0.156.0"

// ClaudeMinimum is the minimum Claude Code version supported by the pinned adapter.
const ClaudeMinimum = "2.1.232"

// RuntimeID is one of the managed runtimes; its value is the lock/store key.
type RuntimeID string

const (
	RuntimeNode RuntimeID = "node"
	// RuntimeGit is managed git: not a chat provider, macOS only.
	RuntimeGit      RuntimeID = "git"
	RuntimeOpenCode RuntimeID = "opencode"
	RuntimeClaude   RuntimeID = "claude"
	RuntimeCodex    RuntimeID = "codex"
	RuntimeCursor   RuntimeID = "cursor"
)

// AllRuntimes is every runtime in onboarding order.
var AllRuntimes = []RuntimeID{RuntimeNode, RuntimeGit, RuntimeOpenCode, RuntimeClaude, RuntimeCodex, RuntimeCursor}

func (id RuntimeID) String() string { return string(id) }

// ProviderID is the provider id for a chat runtime ("" for node and git).
func (id RuntimeID) ProviderID() string {
	if id == RuntimeNode || id == RuntimeGit {
		return ""
	}
	return string(id)
}

// RuntimeFromProvider maps a built-in provider id to its runtime.
func RuntimeFromProvider(providerID string) (RuntimeID, bool) {
	switch id := RuntimeID(providerID); id {
	case RuntimeOpenCode, RuntimeClaude, RuntimeCodex, RuntimeCursor:
		return id, true
	}
	return "", false
}

// ParseRuntimeID is RuntimeId::from_str.
func ParseRuntimeID(value string) (RuntimeID, error) {
	for _, id := range AllRuntimes {
		if string(id) == value {
			return id, nil
		}
	}
	return "", errNotFound(fmt.Sprintf("unknown runtime %q", value))
}

// MinimumVersion is the minimum supported CLI version, "" when there is none.
func (id RuntimeID) MinimumVersion() string {
	switch id {
	case RuntimeClaude:
		return ClaudeMinimum
	case RuntimeCodex:
		return CodexMinimum
	}
	return ""
}

func (id *RuntimeID) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := ParseRuntimeID(s)
	if err != nil {
		return err
	}
	*id = v
	return nil
}

// RuntimeTarget is the macOS build target ("darwin-arm64" or "darwin-x64").
type RuntimeTarget string

const (
	DarwinArm64 RuntimeTarget = "darwin-arm64"
	DarwinX64   RuntimeTarget = "darwin-x64"
)

// Arch is the Node-style architecture name.
func (t RuntimeTarget) Arch() string {
	if t == DarwinX64 {
		return "x64"
	}
	return "arm64"
}

// ParseTarget parses a lock key.
func ParseTarget(value string) (RuntimeTarget, bool) {
	switch t := RuntimeTarget(value); t {
	case DarwinArm64, DarwinX64:
		return t, true
	}
	return "", false
}

// ACPPackage is a pinned ACP adapter package.
type ACPPackage struct {
	Package string `json:"package"`
	Version string `json:"version"`
}

// LockFile is the committed agent-runtime.lock.json.
type LockFile struct {
	SchemaVersion uint32                 `json:"schemaVersion"`
	Runtimes      map[string]RuntimeLock `json:"runtimes"`
	ACP           map[string]ACPPackage  `json:"acp,omitempty"`
}

// RuntimeLock is one runtime's pinned version and per-target artifacts.
type RuntimeLock struct {
	Version      string                     `json:"version"`
	SDKVersion   string                     `json:"sdkVersion,omitempty"`
	Tag          string                     `json:"tag,omitempty"`
	Repository   string                     `json:"repository,omitempty"`
	Registry     string                     `json:"registry,omitempty"`
	Distribution string                     `json:"distribution,omitempty"`
	Artifacts    map[string]RuntimeArtifact `json:"artifacts"`
}

// RuntimeArtifact is one downloadable build for one target.
type RuntimeArtifact struct {
	Package         string            `json:"package,omitempty"`
	Asset           string            `json:"asset,omitempty"`
	URL             string            `json:"url,omitempty"`
	AssetSHA256     string            `json:"assetSha256"`
	BinarySHA256    string            `json:"binarySha256,omitempty"`
	DownloadBytes   *uint64           `json:"downloadBytes,omitempty"`
	InstalledBytes  *uint64           `json:"installedBytes,omitempty"`
	Executable      string            `json:"executable"`
	Executables     []string          `json:"executables,omitempty"`
	Files           map[string]string `json:"files,omitempty"`
	Root            string            `json:"root,omitempty"`
	StripComponents *int              `json:"stripComponents,omitempty"`
	Format          string            `json:"format,omitempty"`
}

// ArchiveFormat is the artifact's container.
func (a RuntimeArtifact) ArchiveFormat() ArchiveFormat {
	if f, ok := ParseArchiveFormat(a.Format); ok && a.Format != "" {
		return f
	}
	name := a.Asset
	if name == "" {
		name = a.URL
	}
	if name == "" {
		name = "archive.tar.gz"
	}
	return ArchiveFormatFromPath(name)
}

// LoadLock reads and parses a lock file.
func LoadLock(path string) (*LockFile, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, errInvalidLock(fmt.Sprintf("cannot read %s: %v", path, err))
	}
	return ParseLock(string(text))
}

// ParseLock parses lock JSON; required fields (schemaVersion, runtimes, version, assetSha256,
// executable) must be present like serde requires them.
func ParseLock(text string) (*LockFile, error) {
	var probe struct {
		SchemaVersion *uint32 `json:"schemaVersion"`
		Runtimes      map[string]struct {
			Version   *string `json:"version"`
			Artifacts map[string]struct {
				AssetSHA256 *string `json:"assetSha256"`
				Executable  *string `json:"executable"`
			} `json:"artifacts"`
		} `json:"runtimes"`
	}
	if err := json.Unmarshal([]byte(text), &probe); err != nil {
		return nil, errInvalidLock(err.Error())
	}
	if probe.SchemaVersion == nil || probe.Runtimes == nil {
		return nil, errInvalidLock("missing field `schemaVersion` or `runtimes`")
	}
	for id, r := range probe.Runtimes {
		if r.Version == nil {
			return nil, errInvalidLock(fmt.Sprintf("%s: missing field `version`", id))
		}
		for t, a := range r.Artifacts {
			if a.AssetSHA256 == nil || a.Executable == nil {
				return nil, errInvalidLock(fmt.Sprintf("%s/%s: missing field `assetSha256` or `executable`", id, t))
			}
		}
	}
	var lock LockFile
	if err := json.Unmarshal([]byte(text), &lock); err != nil {
		return nil, errInvalidLock(err.Error())
	}
	if lock.SchemaVersion != 1 {
		return nil, errInvalidLock(fmt.Sprintf("unsupported schema version %d", lock.SchemaVersion))
	}
	return &lock, nil
}

// Runtime is the pinned runtime metadata.
func (l *LockFile) Runtime(id RuntimeID) (*RuntimeLock, error) {
	r, ok := l.Runtimes[string(id)]
	if !ok {
		return nil, errNotFound(fmt.Sprintf("%s is not in the lock file", id))
	}
	return &r, nil
}

// Artifact is the pinned artifact for one runtime and target.
func (l *LockFile) Artifact(id RuntimeID, target RuntimeTarget) (*RuntimeArtifact, error) {
	r, err := l.Runtime(id)
	if err != nil {
		return nil, err
	}
	a, ok := r.Artifacts[string(target)]
	if !ok {
		return nil, rtErr(ErrUnsupportedTarget, "no build is available for %s", target)
	}
	return &a, nil
}

// IDs is every runtime present in the lock, in onboarding order.
func (l *LockFile) IDs() []RuntimeID {
	var out []RuntimeID
	for _, id := range AllRuntimes {
		if _, ok := l.Runtimes[string(id)]; ok {
			out = append(out, id)
		}
	}
	return out
}

// RuntimeSpec is the fully resolved install recipe for one runtime and target.
type RuntimeSpec struct {
	ID              RuntimeID
	Version         string
	SDKVersion      string
	Target          RuntimeTarget
	SourceURL       string
	Format          ArchiveFormat
	ExpectedRoot    string // "" for none
	StripComponents int
	Executable      string
	Executables     []string
	SHA256          string
	BinarySHA256    string
	DownloadBytes   *uint64
	InstalledBytes  *uint64
	Files           map[string]string
	Symlinks        SymlinkPolicy
}

// SpecFor builds the recipe for id on target.
func SpecFor(id RuntimeID, target RuntimeTarget, lock *LockFile) (*RuntimeSpec, error) {
	runtime, err := lock.Runtime(id)
	if err != nil {
		return nil, err
	}
	artifact, err := lock.Artifact(id, target)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(artifact.Executable) == "" {
		return nil, errInvalidLock(fmt.Sprintf("%s has an empty executable", id))
	}
	root := artifact.Root
	if root == "" {
		root = defaultRoot(id, runtime.Version, target)
	}
	strip := defaultStrip(id)
	if artifact.StripComponents != nil {
		strip = *artifact.StripComponents
	}
	executables := append([]string{}, artifact.Executables...)
	found := false
	for _, e := range executables {
		found = found || e == artifact.Executable
	}
	if !found {
		executables = append(executables, artifact.Executable)
	}
	source := artifact.URL
	if source == "" {
		source = inferURL(id, runtime, artifact, target)
	}
	if source == "" {
		asset := artifact.Asset
		if asset == "" {
			asset = "artifact"
		}
		source = asset + " (no URL)"
	}
	symlinks := SymlinkReject
	if id == RuntimeNode || id == RuntimeGit {
		// Node's tarball links bin/npm and bin/npx to scripts, and git's links its dashed
		// commands to `git`; stage writes real wrappers instead.
		symlinks = SymlinkSkip
	}
	files := map[string]string{}
	for k, v := range artifact.Files {
		files[k] = v
	}
	return &RuntimeSpec{
		ID: id, Version: runtime.Version, SDKVersion: runtime.SDKVersion, Target: target,
		SourceURL: source, Format: artifact.ArchiveFormat(), ExpectedRoot: root,
		StripComponents: strip, Executable: artifact.Executable, Executables: executables,
		SHA256: artifact.AssetSHA256, BinarySHA256: artifact.BinarySHA256,
		DownloadBytes: artifact.DownloadBytes, InstalledBytes: artifact.InstalledBytes,
		Files: files, Symlinks: symlinks,
	}, nil
}

// ExecutablePath is the executable below an install root.
func (s *RuntimeSpec) ExecutablePath(root string) string { return filepath.Join(root, s.Executable) }

// BinDir is the directory to prepend to PATH so the runtime's helpers resolve. For git it is
// the launcher's folder: `bin/git` can't find its helpers (HTTPS among them) on its own.
func (s *RuntimeSpec) BinDir(root string) string {
	if s.ID == RuntimeGit {
		return filepath.Dir(filepath.Join(root, GitLauncher))
	}
	if dir := filepath.Dir(s.Executable); dir != "." && dir != "" {
		return filepath.Join(root, dir)
	}
	return root
}

// Stage extracts archive into a fresh dest and writes orso-install.json.
func (s *RuntimeSpec) Stage(archive, dest string) (*InstallManifest, error) {
	if exists(dest) {
		if err := os.RemoveAll(dest); err != nil {
			return nil, ioErr(err)
		}
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, ioErr(err)
	}
	executables := s.Executables
	if s.ID == RuntimeClaude {
		executables = []string{"claude"}
	}
	opts := ExtractOptions{ExpectedRoot: s.ExpectedRoot, StripComponents: s.StripComponents,
		Executables: executables, Symlinks: s.Symlinks, Limits: DefaultLimits()}
	if err := ExtractFormat(archive, dest, opts, s.Format); err != nil {
		return nil, err
	}
	switch s.ID {
	case RuntimeClaude:
		if err := s.stageClaude(dest); err != nil {
			return nil, err
		}
	case RuntimeNode:
		if err := stageNode(dest); err != nil {
			return nil, err
		}
	case RuntimeGit:
		if err := stageGit(dest); err != nil {
			return nil, err
		}
	}
	if err := s.checkPinnedFiles(dest); err != nil {
		return nil, err
	}
	manifest, err := s.Manifest(dest)
	if err != nil {
		return nil, err
	}
	if err := WriteManifest(dest, manifest); err != nil {
		return nil, err
	}
	if err := s.Verify(dest); err != nil {
		return nil, err
	}
	return manifest, nil
}

// stageClaude moves the npm package's root `claude` under bin/.
func (s *RuntimeSpec) stageClaude(dest string) error {
	source := filepath.Join(dest, "claude")
	target := filepath.Join(dest, "bin", "claude")
	if isFile(source) {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return ioErr(err)
		}
		if err := os.Rename(source, target); err != nil {
			return ioErr(err)
		}
	}
	return ensureExecutable(target)
}

// stageNode writes npm/npx wrappers that use the managed node (the archive's links are skipped).
func stageNode(dest string) error {
	bin := filepath.Join(dest, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return ioErr(err)
	}
	if err := ensureExecutable(filepath.Join(bin, "node")); err != nil {
		return err
	}
	for _, w := range [][2]string{
		{"npm", "../lib/node_modules/npm/bin/npm-cli.js"},
		{"npx", "../lib/node_modules/npm/bin/npx-cli.js"},
	} {
		path := filepath.Join(bin, w[0])
		body := "#!/bin/sh\nexec \"$(dirname \"$0\")/node\" \"$(dirname \"$0\")/" + w[1] + "\" \"$@\"\n"
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return ioErr(err)
		}
		if err := ensureExecutable(path); err != nil {
			return err
		}
	}
	return nil
}

// GitLauncher is managed git's launcher, relative to its install root. Everything that runs
// managed git runs this, never `bin/git`: dugite-native's git only finds its helpers, templates
// and system config when GIT_EXEC_PATH, GIT_TEMPLATE_DIR and GIT_CONFIG_SYSTEM point into its tree.
const GitLauncher = "orso-bin/git"

// gitLauncherScript finds its root from $0, so it still works after the staging folder is
// renamed into place, sets git's three folders and runs bin/git.
const gitLauncherScript = `#!/bin/sh
# Written by orso. Runs this folder's git with its own helpers, templates and system config.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P) || exit 1
GIT_EXEC_PATH="$root/libexec/git-core"
GIT_TEMPLATE_DIR="$root/share/git-core/templates"
GIT_CONFIG_SYSTEM="$root/etc/gitconfig"
export GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM
exec "$root/bin/git" "$@"
`

// gitHelperLinks are the links in dugite-native's libexec/git-core that git still runs by
// name, and what each runs. The rest link to `git` for dashed built-ins modern git doesn't need.
var gitHelperLinks = [][2]string{
	{"git-remote-https", `exec "$(dirname "$0")/git-remote-http" "$@"`},
	{"git-remote-ftp", `exec "$(dirname "$0")/git-remote-http" "$@"`},
	{"git-remote-ftps", `exec "$(dirname "$0")/git-remote-http" "$@"`},
	{"git-upload-pack", `exec "$(dirname "$0")/../../bin/git" upload-pack "$@"`},
	{"git-receive-pack", `exec "$(dirname "$0")/../../bin/git" receive-pack "$@"`},
	{"git-upload-archive", `exec "$(dirname "$0")/../../bin/git" upload-archive "$@"`},
}

// stageGit: dugite-native ships links (skipped when unpacking) and executables the unpacker
// writes as 0644. Make bin/ and libexec/git-core/ runnable, write the helpers git runs by name,
// and write the launcher.
func stageGit(dest string) error {
	helpers := filepath.Join(dest, "libexec", "git-core")
	if err := os.MkdirAll(helpers, 0o755); err != nil {
		return ioErr(err)
	}
	for _, dir := range []string{filepath.Join(dest, "bin"), helpers} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return ioErr(err)
		}
		for _, e := range entries {
			if e.Type().IsRegular() {
				if err := ensureExecutable(filepath.Join(dir, e.Name())); err != nil {
					return err
				}
			}
		}
	}
	for _, link := range gitHelperLinks {
		path := filepath.Join(helpers, link[0])
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+link[1]+"\n"), 0o755); err != nil {
			return ioErr(err)
		}
		if err := ensureExecutable(path); err != nil {
			return err
		}
	}
	launcher := filepath.Join(dest, GitLauncher)
	if err := os.MkdirAll(filepath.Dir(launcher), 0o755); err != nil {
		return ioErr(err)
	}
	if err := os.WriteFile(launcher, []byte(gitLauncherScript), 0o755); err != nil {
		return ioErr(err)
	}
	return ensureExecutable(launcher)
}

func (s *RuntimeSpec) checkPinnedFiles(root string) error {
	for _, relative := range sortedKeys(s.Files) {
		expected := s.Files[relative]
		actual, err := HashFile(filepath.Join(root, relative))
		if err != nil {
			return err
		}
		if actual != expected {
			return errHash(expected, actual)
		}
	}
	return nil
}

// Manifest builds the manifest for a staged tree; every regular file is hashed.
func (s *RuntimeSpec) Manifest(root string) (*InstallManifest, error) {
	paths, err := WalkFiles(root)
	if err != nil {
		return nil, err
	}
	files := map[string]InstallFile{}
	for _, path := range paths {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, errInvalidManifest("file outside install root")
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, ioErr(err)
		}
		sum, err := HashFile(path)
		if err != nil {
			return nil, err
		}
		files[filepath.ToSlash(rel)] = InstallFile{SHA256: sum, Size: uint64(info.Size()), Mode: uint32(info.Mode().Perm())}
	}
	return &InstallManifest{SchemaVersion: 1, Runtime: s.ID, Version: s.Version, Target: string(s.Target),
		SourceURL: s.SourceURL, InstalledAt: uint64(time.Now().Unix()), Executable: s.Executable, Files: files}, nil
}

// Verify checks an installed tree against orso-install.json and the lock.
func (s *RuntimeSpec) Verify(root string) error {
	manifest, err := ReadManifest(root)
	if err != nil {
		return err
	}
	if manifest.Runtime != s.ID || manifest.Version != s.Version {
		return errInvalidManifest(fmt.Sprintf("%s contains %s %s, expected %s %s", root, manifest.Runtime, manifest.Version, s.ID, s.Version))
	}
	if manifest.Target != string(s.Target) {
		return errInvalidManifest(fmt.Sprintf("%s targets %s, expected %s", root, manifest.Target, s.Target))
	}
	for _, relative := range sortedKeys(manifest.Files) {
		file := manifest.Files[relative]
		info, err := os.Stat(filepath.Join(root, relative))
		if err != nil {
			return errInvalidManifest(fmt.Sprintf("%s is missing: %v", relative, err))
		}
		if !info.Mode().IsRegular() {
			return errInvalidManifest(fmt.Sprintf("%s is not a regular file", relative))
		}
		if uint64(info.Size()) != file.Size {
			return errInvalidManifest(fmt.Sprintf("%s is %d bytes, expected %d", relative, info.Size(), file.Size))
		}
		actual, err := HashFile(filepath.Join(root, relative))
		if err != nil {
			return err
		}
		if actual != file.SHA256 {
			return errHash(file.SHA256, actual)
		}
	}
	executable := filepath.Join(root, s.Executable)
	if !isExecutable(executable) {
		return errNotExecutable(executable)
	}
	if s.BinarySHA256 != "" {
		actual, err := HashFile(executable)
		if err != nil {
			return err
		}
		if actual != s.BinarySHA256 {
			return errHash(s.BinarySHA256, actual)
		}
	}
	return s.checkPinnedFiles(root)
}

// ParseVersion parses this runtime's --version output.
func (s *RuntimeSpec) ParseVersion(stdout string) (string, error) { return ParseVersion(s.ID, stdout) }

func defaultRoot(id RuntimeID, version string, target RuntimeTarget) string {
	switch id {
	case RuntimeNode:
		return fmt.Sprintf("node-v%s-darwin-%s", version, target.Arch())
	case RuntimeOpenCode, RuntimeClaude:
		return "package"
	case RuntimeCursor:
		return "dist-package"
	}
	return ""
}

func defaultStrip(id RuntimeID) int {
	if id == RuntimeCodex || id == RuntimeGit {
		return 0
	}
	return 1
}

func inferURL(id RuntimeID, r *RuntimeLock, a *RuntimeArtifact, target RuntimeTarget) string {
	switch {
	case r.Registry != "" && a.Package != "" && a.Asset != "":
		return fmt.Sprintf("%s/%s/-/%s", r.Registry, a.Package, a.Asset)
	case r.Repository != "" && r.Tag != "" && a.Asset != "":
		return fmt.Sprintf("%s/releases/download/%s/%s", r.Repository, r.Tag, a.Asset)
	case r.Distribution != "" && a.Asset != "":
		return fmt.Sprintf("%s/%s/darwin/%s/%s", r.Distribution, r.Version, target.Arch(), a.Asset)
	case id == RuntimeNode && a.Asset != "":
		return fmt.Sprintf("https://nodejs.org/dist/v%s/%s", r.Version, a.Asset)
	}
	return ""
}

// InstallFile is one file recorded in orso-install.json.
type InstallFile struct {
	SHA256 string `json:"sha256"`
	Size   uint64 `json:"size"`
	Mode   uint32 `json:"mode"`
}

// InstallManifest is orso-install.json, written beside every staged install.
type InstallManifest struct {
	SchemaVersion uint32                 `json:"schemaVersion"`
	Runtime       RuntimeID              `json:"runtime"`
	Version       string                 `json:"version"`
	Target        string                 `json:"target"`
	SourceURL     string                 `json:"sourceUrl"`
	InstalledAt   uint64                 `json:"installedAt"`
	Executable    string                 `json:"executable"`
	Files         map[string]InstallFile `json:"files"`
}

// InstalledBytes is the installed size.
func (m *InstallManifest) InstalledBytes() uint64 {
	var n uint64
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}

// FileSHA256 is the recorded hash for relative, "" when absent.
func (m *InstallManifest) FileSHA256(relative string) string { return m.Files[relative].SHA256 }

// ReadManifest reads orso-install.json from an install root.
func ReadManifest(root string) (*InstallManifest, error) {
	path := filepath.Join(root, "orso-install.json")
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, errInvalidManifest(fmt.Sprintf("cannot read %s: %v", path, err))
	}
	var m InstallManifest
	if err := json.Unmarshal(text, &m); err != nil || m.Runtime == "" || m.Files == nil {
		if err == nil {
			err = fmt.Errorf("missing field")
		}
		return nil, errInvalidManifest(fmt.Sprintf("cannot parse %s: %v", path, err))
	}
	return &m, nil
}

// WriteManifest writes orso-install.json into an install root.
func WriteManifest(root string, m *InstallManifest) error {
	text, err := jsonPretty(m)
	if err != nil {
		return errInvalidManifest(err.Error())
	}
	return ioErr(os.WriteFile(filepath.Join(root, "orso-install.json"), []byte(text+"\n"), 0o644))
}

// ParseVersion pulls the version token out of a CLI's --version output.
func ParseVersion(id RuntimeID, stdout string) (string, error) {
	for _, token := range strings.Fields(stdout) {
		token = strings.Trim(token, "():,;\"'[]")
		token = strings.TrimPrefix(token, "v")
		if token != "" && token[0] >= '0' && token[0] <= '9' && strings.ContainsAny(token, ".-") {
			return token, nil
		}
	}
	return "", errNotFound(fmt.Sprintf("%s did not report a version: %s", id, strings.TrimSpace(stdout)))
}

// VersionCmp compares dotted numeric versions; a pre-release suffix sorts below the release.
func VersionCmp(left, right string) int {
	ln, lp, lHas := splitVersion(left)
	rn, rp, rHas := splitVersion(right)
	for i := 0; i < max(len(ln), len(rn)); i++ {
		var a, b uint64
		if i < len(ln) {
			a = ln[i]
		}
		if i < len(rn) {
			b = rn[i]
		}
		if a != b {
			if a < b {
				return -1
			}
			return 1
		}
	}
	switch {
	case !lHas && !rHas:
		return 0
	case !lHas:
		return 1
	case !rHas:
		return -1
	}
	return strings.Compare(lp, rp)
}

func splitVersion(value string) ([]uint64, string, bool) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "v")
	numbers, pre, hasPre := strings.Cut(value, "-")
	var out []uint64
	for _, part := range strings.Split(numbers, ".") {
		end := 0
		for end < len(part) && part[end] >= '0' && part[end] <= '9' {
			end++
		}
		n, _ := strconv.ParseUint(part[:end], 10, 64)
		out = append(out, n)
	}
	return out, pre, hasPre
}

// VersionMeetsMinimum reports whether version is at least minimum.
func VersionMeetsMinimum(version, minimum string) bool { return VersionCmp(version, minimum) >= 0 }

// HashFile is the lowercase hex SHA-256 of one file.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", ioErr(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", ioErr(err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// WalkFiles is every regular file below root, sorted, rejecting links and special files.
func WalkFiles(root string) ([]string, error) {
	var files []string
	if err := walk(root, &files); err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func walk(dir string, files *[]string) error {
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return ioErr(err)
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir():
			if err := walk(path, files); err != nil {
				return err
			}
		case e.Type().IsRegular():
			*files = append(*files, path)
		default:
			return errArchive("unexpected entry in install: %s", path)
		}
	}
	return nil
}

func ensureExecutable(path string) error {
	if !isFile(path) {
		return errNotExecutable(path)
	}
	return ioErr(os.Chmod(path, 0o755))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
