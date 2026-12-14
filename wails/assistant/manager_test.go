package assistant

// Port of the #[cfg(test)] block in src/assistant/runtime/manager.rs. Downloads come from an
// httptest stub; the "CLI" in the archive is a shell script that echoes its version.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func runtimeArchive(version string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range [][2]string{
		{"package/bin/opencode", "#!/bin/sh\necho v" + version + "\n"},
		{"package/package.json", `{"name":"test"}`},
	} {
		tw.WriteHeader(&tar.Header{Name: e[0], Size: int64(len(e[1])), Mode: 0o644, Typeflag: tar.TypeReg})
		tw.Write([]byte(e[1]))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func managerLock(version string, archive []byte, hash string) *LockFile {
	n := uint64(len(archive))
	a := artifactFor("@opencode/cli-darwin-arm64", "opencode-"+version+".tar.gz", "bin/opencode")
	a.AssetSHA256, a.DownloadBytes, a.InstalledBytes = hash, &n, &n
	return &LockFile{SchemaVersion: 1, Runtimes: map[string]RuntimeLock{
		"opencode": {Version: version, Registry: "https://registry.npmjs.org", Artifacts: map[string]RuntimeArtifact{"darwin-arm64": a}},
	}}
}

// serve answers every path with body, honouring Range; slow streams 64-byte chunks every 15ms.
func serve(t *testing.T, body []byte, slow bool) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := 0
		if v, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
			start, _ = strconv.Atoi(strings.Split(v, "-")[0])
			start = min(start, len(body))
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)-start))
		if start > 0 {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(body)-1, len(body)))
			w.WriteHeader(http.StatusPartialContent)
		}
		rest := body[start:]
		if !slow {
			w.Write(rest)
			return
		}
		for len(rest) > 0 {
			time.Sleep(15 * time.Millisecond)
			n := min(64, len(rest))
			if _, err := w.Write(rest[:n]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			rest = rest[n:]
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func newManager(store string, lock *LockFile, url string) *RuntimeManager {
	return NewRuntimeManager(store, lock, DarwinArm64).WithBaseURL(url).WithHeadroom(0)
}

func drain(ch <-chan RuntimeEvent) []RuntimeEvent {
	var out []RuntimeEvent
	for {
		select {
		case e := <-ch:
			out = append(out, e)
		default:
			return out
		}
	}
}

func TestInstallsAndEmitsMonotonicProgress(t *testing.T) {
	version, body := "2.2.5", runtimeArchive("2.2.5")
	dir := t.TempDir()
	m := newManager(dir, managerLock(version, body, sha(body)), serve(t, body, false))
	events, stop := m.Subscribe()
	defer stop()
	snap := must(m.Download(RuntimeOpenCode))
	eq(t, snap.Kind, PhaseReady)
	eq(t, snap.InstalledVersion(), version)
	eq(t, *snap.Source, SourceManagedRuntime)
	installed := filepath.Join(dir, "opencode", version)
	if !isFile(filepath.Join(installed, "bin/opencode")) || !isFile(filepath.Join(installed, "orso-install.json")) {
		t.Fatal("not installed")
	}
	must(0, must(m.Spec(RuntimeOpenCode)).Verify(installed))
	var phases []PhaseKind
	var progress []uint8
	for _, e := range drain(events) {
		phases = append(phases, e.Kind)
		if e.Progress != nil {
			progress = append(progress, *e.Progress)
		}
	}
	all := fmt.Sprint(phases)
	if !strings.Contains(all, string(PhaseDownloading)) || !strings.Contains(all, string(PhaseFinishing)) || phases[len(phases)-1] != PhaseReady {
		t.Fatal(phases)
	}
	for i := 1; i < len(progress); i++ {
		if progress[i-1] > progress[i] {
			t.Fatal(progress)
		}
	}
}

func TestBadHashKeepsThePreviousInstall(t *testing.T) {
	dir := t.TempDir()
	old := runtimeArchive("1.0.0")
	first := newManager(dir, managerLock("1.0.0", old, sha(old)), serve(t, old, false))
	must(first.Download(RuntimeOpenCode))
	oldRoot := filepath.Join(dir, "opencode", "1.0.0")
	oldHash := must(HashFile(filepath.Join(oldRoot, "bin/opencode")))

	next := runtimeArchive("2.0.0")
	second := newManager(dir, managerLock("2.0.0", next, "deadbeef"), serve(t, next, false))
	_, err := second.Download(RuntimeOpenCode)
	eq(t, KindOf(err), ErrHashMismatch)
	eq(t, must(HashFile(filepath.Join(oldRoot, "bin/opencode"))), oldHash)
	must(0, must(first.Spec(RuntimeOpenCode)).Verify(oldRoot))
	phase := must(second.Phase(RuntimeOpenCode))
	eq(t, phase.Kind, PhaseDownloadError)
	eq(t, phase.InstalledVersion(), "1.0.0")
}

func TestCancelRemovesThePartialAndRetrySucceeds(t *testing.T) {
	version, body := "2.2.5", runtimeArchive("2.2.5")
	dir := t.TempDir()
	m := newManager(dir, managerLock(version, body, sha(body)), serve(t, body, true))
	events, stop := m.Subscribe()
	defer stop()
	done := make(chan error, 1)
	go func() { _, err := m.Download(RuntimeOpenCode); done <- err }()
	for {
		select {
		case e := <-events:
			if e.Kind == PhaseDownloading && e.Progress != nil && *e.Progress >= 10 {
				goto cancel
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no progress")
		}
	}
cancel:
	must(m.Cancel(RuntimeOpenCode))
	eq(t, KindOf(<-done), ErrCanceled)
	eq(t, must(m.Phase(RuntimeOpenCode)).Kind, PhaseNotDownloaded)
	eq(t, len(must(os.ReadDir(filepath.Join(dir, ".downloads")))), 0)
	if exists(filepath.Join(dir, ".staging")) {
		t.Fatal("staging left")
	}
	eq(t, must(m.Retry(RuntimeOpenCode)).Kind, PhaseReady)
}

func TestRetryAfterAFailedDownloadSucceeds(t *testing.T) {
	version, body := "2.2.5", runtimeArchive("2.2.5")
	dir := t.TempDir()
	url := serve(t, body, false)
	failed := newManager(dir, managerLock(version, body, "00"), url)
	if _, err := failed.Download(RuntimeOpenCode); err == nil {
		t.Fatal("bad hash installed")
	}
	eq(t, must(failed.Phase(RuntimeOpenCode)).Kind, PhaseDownloadError)
	good := newManager(dir, managerLock(version, body, sha(body)), url)
	eq(t, must(good.Retry(RuntimeOpenCode)).Kind, PhaseReady)
}

func TestDiskFailureIsReportedBeforeDownloading(t *testing.T) {
	version, body := "2.2.5", runtimeArchive("2.2.5")
	m := newManager(t.TempDir(), managerLock(version, body, sha(body)), serve(t, body, false)).WithHeadroom(0).WithDiskAvailable(1)
	_, err := m.Download(RuntimeOpenCode)
	eq(t, KindOf(err), ErrDiskFull)
	phase := must(m.Phase(RuntimeOpenCode))
	eq(t, phase.Kind, PhaseDownloadError)
	if !strings.Contains(*phase.Message, "disk space") {
		t.Fatal(*phase.Message)
	}
}

func TestStatusStartsNotDownloadedAndDetectsExistingInstalls(t *testing.T) {
	version, body := "2.2.5", runtimeArchive("2.2.5")
	dir := t.TempDir()
	first := newManager(dir, managerLock(version, body, sha(body)), serve(t, body, false))
	eq(t, must(first.Phase(RuntimeOpenCode)).Kind, PhaseNotDownloaded)
	must(first.Download(RuntimeOpenCode))
	second := NewRuntimeManager(dir, managerLock(version, body, sha(body)), DarwinArm64)
	eq(t, must(second.Phase(RuntimeOpenCode)).Kind, PhaseReady)
	eq(t, must(second.Phase(RuntimeOpenCode)).InstalledVersion(), version)
}

func TestOnlyOneDownloadPerRuntime(t *testing.T) {
	version, body := "2.2.5", runtimeArchive("2.2.5")
	m := newManager(t.TempDir(), managerLock(version, body, sha(body)), serve(t, body, true))
	done := make(chan error, 1)
	go func() { _, err := m.Download(RuntimeOpenCode); done <- err }()
	for i := 0; i < 200 && must(m.Phase(RuntimeOpenCode)).Kind != PhaseDownloading; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	eq(t, must(m.Phase(RuntimeOpenCode)).Kind, PhaseDownloading)
	_, err := m.Download(RuntimeOpenCode)
	eq(t, KindOf(err), ErrBusy)
	must(m.Cancel(RuntimeOpenCode))
	<-done
}

func TestCleanupKeepsTheCurrentAndOnePreviousVersion(t *testing.T) {
	dir := t.TempDir()
	body := runtimeArchive("2.2.5")
	m := NewRuntimeManager(dir, managerLock("2.2.5", body, sha(body)), DarwinArm64)
	for _, old := range []string{"0.9.0", "1.0.0", "2.0.0"} {
		root := filepath.Join(dir, "opencode", old)
		must(0, os.MkdirAll(filepath.Join(root, "bin"), 0o755))
		must(0, os.WriteFile(filepath.Join(root, "bin/opencode"), []byte("old"), 0o644))
		must(0, WriteManifest(root, &InstallManifest{SchemaVersion: 1, Runtime: RuntimeOpenCode, Version: old,
			Target: "darwin-arm64", SourceURL: "x", Executable: "bin/opencode", Files: map[string]InstallFile{}}))
	}
	must(0, m.CleanupExpired(0))
	if !exists(filepath.Join(dir, "opencode/2.0.0")) || !exists(filepath.Join(dir, "opencode/1.0.0")) || exists(filepath.Join(dir, "opencode/0.9.0")) {
		t.Fatal("wrong versions pruned")
	}
}

func TestPartialPathAndInstallDirAreStable(t *testing.T) {
	dir := t.TempDir()
	body := runtimeArchive("2.2.5")
	m := NewRuntimeManager(dir, managerLock("2.2.5", body, sha(body)), DarwinArm64)
	s := must(m.Spec(RuntimeOpenCode))
	if !strings.HasSuffix(m.partialPath(s), ".downloads/opencode-2.2.5.partial") {
		t.Fatal(m.partialPath(s))
	}
	eq(t, m.installDir(s), filepath.Join(dir, "opencode/2.2.5"))
}

func TestSnapshotAndEventJSONMatchTheSetupShape(t *testing.T) {
	var v map[string]any
	must(0, json.Unmarshal(must(json.Marshal(RuntimeSnapshot{Runtime: RuntimeOpenCode,
		RuntimePhase: PhaseDownloadingState(ptr(uint8(42)), nil), DownloadBytes: u64(10), InstalledBytes: u64(20)})), &v))
	eq(t, v["runtime"], "opencode")
	eq(t, v["phase"], "downloading")
	eq(t, v["progress"], 42.0)
	eq(t, v["downloadBytes"], 10.0)
	eq(t, v["installedBytes"], 20.0)
	must(0, json.Unmarshal(must(json.Marshal(RuntimeEvent{Runtime: RuntimeClaude, RuntimePhase: PhaseReadyState("2.1.318", SourceManagedRuntime)})), &v))
	eq(t, v["runtime"], "claude")
	eq(t, v["phase"], "ready")
	eq(t, v["source"], "managed")
	eq(t, v["version"], "2.1.318")
}
