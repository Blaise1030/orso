package preview

// Dev-server supervision (src/preview/devserver.rs): one dev server per project, run from the
// `dev` command in the settings file (default `npm run dev`) in the configured root.
//
// A supervisor goroutine per project spawns the server on the project's port, opens the
// project's preview origin, marks it ready when its output prints a loopback URL, restarts it
// after crashes (at most MaxRestarts times, with exponential backoff) and publishes every
// transition as `devserver.status`. Invalid settings park it as crashed until the file loads;
// a spent crash budget parks it until its packages change, which reinstalls and retries. The
// server runs in its own process group so the package manager's node grandchild dies with it.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	sitesettings "github.com/Blaise1030/orso/wails/settings"
)

// MaxRestarts: crash restarts before the server is parked as crashed.
const MaxRestarts = 3

const (
	backoffBase    = time.Second
	stableAfter    = 60 * time.Second
	termGrace      = 3 * time.Second
	tailLines      = 20
	tailChars      = 800
	depsPoll       = 3 * time.Second
	depsMarker     = "node_modules/.orso-deps"
	installTimeout = 10 * time.Minute
	devHost        = "127.0.0.1"
)

var lockfiles = []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb"}

// SiteSettings is what supervision needs from a project's loaded settings (src/settings).
type SiteSettings struct {
	Dev        string // dev command, with {port} and {host} placeholders
	Install    string // install command
	SiteDir    string // absolute: the configured `root`
	InstallDir string // absolute: the configured `installDir`
}

// SettingsReader is the settings module seam.
type SettingsReader interface {
	// HasFile: the project has a settings file at all.
	HasFile(project string) bool
	// File: the settings file name the project uses (orso.yml or orso.json).
	File(project string) string
	// Load the settings; the error's message is the one-line describe() text,
	// e.g. "orso.json: dev must contain {port}".
	Load(project string) (SiteSettings, error)
	// InstallDirLenient: the configured installDir when it validates alone, else the project.
	InstallDirLenient(project string) string
}

// DefaultSettings is ProjectSettings::defaults() for project dir.
func DefaultSettings(dir string) SiteSettings {
	return SiteSettings{Dev: sitesettings.DefaultDev,
		Install: "npm install", SiteDir: dir, InstallDir: dir}
}

// DevCommand substitutes the port and host into the dev command.
func (s SiteSettings) DevCommand(port int) string {
	return strings.ReplaceAll(strings.ReplaceAll(s.Dev, "{port}", strconv.Itoa(port)), "{host}", devHost)
}

// --- Package fingerprint -----------------------------------------------------------------------

func depsDirs(settings SettingsReader, project string) (install, site string) {
	if s, err := settings.Load(project); err == nil {
		return s.InstallDir, s.SiteDir
	}
	return settings.InstallDirLenient(project), project
}

// depsFingerprint covers the settings file, the package.json files in the install and site dirs
// and the first lockfile present in the install dir. "" when neither package.json exists.
// shortcut: sha256 instead of Rust's DefaultHasher, so a marker written by the Rust daemon reads
// as stale once (one reinstall); fine unless both daemons share checkouts.
func depsFingerprint(settings SettingsReader, project string) string {
	installDir, siteDir := depsDirs(settings, project)
	installManifest, errI := os.ReadFile(filepath.Join(installDir, "package.json"))
	var siteManifest []byte
	errS := errors.New("same dir")
	if siteDir != installDir {
		siteManifest, errS = os.ReadFile(filepath.Join(siteDir, "package.json"))
	}
	if errI != nil && errS != nil {
		return ""
	}
	settingsFile, _ := os.ReadFile(filepath.Join(project, settings.File(project)))
	var lock []byte
	for _, name := range lockfiles {
		p := filepath.Join(installDir, name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			lock, _ = os.ReadFile(p)
			break
		}
	}
	h := sha256.New()
	for _, part := range [][]byte{settingsFile, installManifest, siteManifest, lock} {
		fmt.Fprintf(h, "%d:", len(part))
		h.Write(part)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func depsMarkerPath(settings SettingsReader, project string) string {
	install, _ := depsDirs(settings, project)
	return filepath.Join(install, depsMarker)
}

// depsStale: the packages changed since the last install.
func depsStale(settings SettingsReader, project string) bool {
	now := depsFingerprint(settings, project)
	if now == "" {
		return false
	}
	m, err := os.ReadFile(depsMarkerPath(settings, project))
	return err != nil || strings.TrimSpace(string(m)) != now
}

// RecordDeps records the manifests a successful install for project ran against.
func RecordDeps(settings SettingsReader, project string) {
	if fp := depsFingerprint(settings, project); fp != "" {
		marker := depsMarkerPath(settings, project)
		// A package with no dependencies gets no node_modules from install.
		_ = os.MkdirAll(filepath.Dir(marker), 0o755)
		_ = os.WriteFile(marker, []byte(fp), 0o644)
	}
}

// Install runs the project's install command and records its packages
// (src/projects install_with_path).
func Install(settings SettingsReader, project, path string) error {
	s, err := settings.Load(project)
	if err != nil {
		return platform.BadReq(err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", s.Install)
	cmd.Dir = s.InstallDir
	if path != "" {
		cmd.Env = append(os.Environ(), "PATH="+path)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return platform.IOErr(s.Install + " timed out")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return platform.IOErr(fmt.Sprintf("%s failed (%v): %s", s.Install, exit.ProcessState, lastChars(strings.TrimSpace(stderr.String()), 400)))
	}
	if err != nil {
		return platform.IOErr(fmt.Sprintf("failed to run %s: %v", s.Install, err))
	}
	RecordDeps(settings, project)
	return nil
}

func lastChars(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

// --- Launchers ---------------------------------------------------------------------------------

// LaunchSpec is what a launcher needs to build the dev-server command.
type LaunchSpec struct {
	ProjectID   string
	Dir         string
	Port        int
	PreviewPort int // 0 when no origin is open
}

// Launcher kinds.
type LauncherKind int

const (
	Disabled   LauncherKind = iota // spawn nothing; the project stays starting
	Configured                     // the settings file's dev command
	Custom                         // test hook: Command stands in for the dev server
)

// Options configure supervision.
type Options struct {
	Launcher    LauncherKind
	Command     func(LaunchSpec) *exec.Cmd // Custom only; the supervisor adds env, dir, stdio
	BackoffBase time.Duration
	StableAfter time.Duration
	AppOrigins  []string // exposed to the site as ORSO_APP_ORIGINS
	Path        string   // PATH for the package manager; "" keeps the daemon's
}

func NewOptions(kind LauncherKind) Options {
	return Options{Launcher: kind, BackoffBase: backoffBase, StableAfter: stableAfter}
}

// CustomOptions: a test launcher.
func CustomOptions(f func(LaunchSpec) *exec.Cmd) Options {
	o := NewOptions(Custom)
	o.Command = f
	return o
}

// configuredCommand: `sh -c <dev command>` in the site dir.
func configuredCommand(s SiteSettings, spec LaunchSpec) *exec.Cmd {
	cmd := exec.Command("sh", "-c", s.DevCommand(spec.Port))
	cmd.Dir = s.SiteDir
	return cmd
}

// launchEnv: the content token, the preview origin's port (HMR goes there) and the app
// origins the preview bridge answers. The site runs with base `/`.
func launchEnv(spec LaunchSpec, token string, appOrigins []string) []string {
	env := []string{"ORSO_CONTENT_TOKEN=" + token}
	if spec.PreviewPort > 0 {
		env = append(env, "ORSO_PREVIEW_PORT="+strconv.Itoa(spec.PreviewPort))
	}
	if len(appOrigins) > 0 {
		env = append(env, "ORSO_APP_ORIGINS="+strings.Join(appOrigins, ","))
	}
	return env
}

// --- Manager -----------------------------------------------------------------------------------

type running struct {
	stop chan struct{}
	done chan struct{}
}

func (r *running) halt() {
	close(r.stop)
	<-r.done
}

// DevServers supervises every project's dev server.
type DevServers struct {
	projects Registry
	events   Events
	settings SettingsReader
	opts     Options
	origins  *Origins // nil: no preview origins

	pathMu sync.Mutex
	path   string

	stateMu sync.Mutex
	crashes map[string]string // why each crashed project stopped
	tokens  map[string]string // ORSO_CONTENT_TOKEN per supervised project

	mu      sync.Mutex // held while starting/stopping, like the Rust tokio mutex
	running map[string]*running
}

func NewDevServers(projects Registry, events Events, settings SettingsReader, opts Options, origins *Origins) *DevServers {
	return &DevServers{projects: projects, events: events, settings: settings, opts: opts,
		origins: origins, path: opts.Path, crashes: map[string]string{}, tokens: map[string]string{},
		running: map[string]*running{}}
}

// SetPath replaces the package-manager PATH (after a managed Node download finishes).
func (d *DevServers) SetPath(path string) {
	d.pathMu.Lock()
	d.path = path
	d.pathMu.Unlock()
}

func (d *DevServers) getPath() string {
	d.pathMu.Lock()
	defer d.pathMu.Unlock()
	return d.path
}

// ContentToken: the token the project's current dev server was started with.
// shortcut: the daemon no longer calls /__orso, so only sites still running the orso() integration
// read ORSO_CONTENT_TOKEN; remove the token with packages/astro (slice 5 of #413).
func (d *DevServers) ContentToken(id string) (string, bool) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	t, ok := d.tokens[id]
	return t, ok
}

// CrashMessage: why the project's dev server stopped, while it is crashed.
func (d *DevServers) CrashMessage(id string) (string, bool) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	m, ok := d.crashes[id]
	return m, ok
}

func (d *DevServers) Enabled() bool { return d.opts.Launcher != Disabled }

func (d *DevServers) setToken(id, token string) {
	d.stateMu.Lock()
	if token == "" {
		delete(d.tokens, id)
	} else {
		d.tokens[id] = token
	}
	d.stateMu.Unlock()
}

// Start (re)starts supervision with a fresh crash budget, stopping any previous process. A busy
// persisted port is replaced. Without a settings file it parks as needsSetup and spawns nothing.
func (d *DevServers) Start(id string) error {
	project, ok := d.projects.Get(id)
	if !ok {
		return platform.Enoent("no such project: " + id)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.settings.HasFile(project.Dir) {
		d.setToken(id, "")
		if old := d.running[id]; old != nil {
			delete(d.running, id)
			old.halt()
		}
		d.setState(id, NeedsSetup, project.Port, nil)
		return nil
	}
	if !d.Enabled() {
		return nil
	}
	if old := d.running[id]; old != nil {
		delete(d.running, id)
		old.halt()
	}
	d.setToken(id, "")
	port, err := d.projects.EnsureFreePort(id)
	if err != nil {
		// No supervisor will run: make the failure visible so it isn't left starting forever.
		var e *platform.Error
		if !errors.As(err, &e) || e.Code != "ENOENT" {
			if p, ok := d.projects.Get(id); ok {
				msg := "cannot start dev server: " + err.Error()
				d.setState(id, Crashed, p.Port, &msg)
			}
		}
		return err
	}
	// Without an origin the dev server still runs; the preview has nowhere to be framed.
	previewPort := 0
	if d.origins != nil {
		if a, err := d.origins.Ensure(id); err == nil {
			previewPort = a.Port
		} else {
			fmt.Fprintf(os.Stderr, "orso: no preview origin for %s: %v\n", id, err)
		}
	}
	d.setState(id, Starting, port, nil)
	token := randomToken()
	d.setToken(id, token)
	r := &running{stop: make(chan struct{}), done: make(chan struct{})}
	d.running[id] = r
	go func() {
		defer close(r.done)
		d.supervise(id, r.stop, token, previewPort)
	}()
	return nil
}

// Stop stops the project's dev server for good and waits until its process group is gone.
func (d *DevServers) Stop(id string) {
	d.mu.Lock()
	d.setToken(id, "")
	old := d.running[id]
	delete(d.running, id)
	d.mu.Unlock()
	if old != nil {
		old.halt()
	}
	if d.origins != nil {
		d.origins.Release(id)
	}
}

// ResumeAll supervises every registered project (daemon start).
func (d *DevServers) ResumeAll() {
	for _, p := range d.projects.List() {
		if err := d.Start(p.ID); err != nil {
			fmt.Fprintf(os.Stderr, "orso: cannot start dev server for %s: %v\n", p.ID, err)
		}
	}
}

// Shutdown stops every dev server (daemon shutdown).
func (d *DevServers) Shutdown() {
	d.mu.Lock()
	all := d.running
	d.running = map[string]*running{}
	d.stateMu.Lock()
	d.tokens = map[string]string{}
	d.stateMu.Unlock()
	d.mu.Unlock()
	for _, r := range all {
		close(r.stop)
	}
	for _, r := range all {
		<-r.done
	}
	if d.origins != nil {
		d.origins.Shutdown()
	}
}

// setState records a status, publishing devserver.status when the state or port changed (or
// when a message accompanies it).
func (d *DevServers) setState(id, state string, port int, message *string) {
	prevState, prevPort, ok := d.projects.SetDevserver(id, state)
	if !ok {
		return
	}
	d.stateMu.Lock()
	switch {
	case state == Crashed && message != nil:
		d.crashes[id] = *message
	case state == Crashed:
	default:
		delete(d.crashes, id)
	}
	d.stateMu.Unlock()
	if prevState == state && prevPort == port && message == nil {
		return
	}
	ev := map[string]any{"projectId": id, "state": state, "port": port}
	if message != nil {
		ev["message"] = *message
	}
	d.events.Emit("devserver.status", ev)
}

type runResult int

const (
	stopped runResult = iota
	depsChanged
	died
)

// sleepOrStop: false when stop fired first.
func sleepOrStop(delay time.Duration, stop <-chan struct{}) bool {
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-stop:
		return false
	}
}

func (d *DevServers) supervise(id string, stop <-chan struct{}, token string, previewPort int) {
	crashes := 0
	port := 0
	for {
		project, ok := d.projects.Get(id)
		if !ok {
			return
		}
		var result runResult
		var message string
		stable := false
		p, err := d.projects.EnsureFreePort(id)
		var perr *platform.Error
		switch {
		case err != nil && errors.As(err, &perr) && perr.Code == "ENOENT":
			return
		case err != nil:
			result, message = died, "no usable port: "+err.Error()
		default:
			port = p
			var settings *SiteSettings
			if d.opts.Launcher == Configured {
				s, err := d.settings.Load(project.Dir)
				if err != nil {
					// A bad settings file is not fixed by retrying: park without spending the budget.
					msg := err.Error()
					d.setState(id, Crashed, port, &msg)
					if !d.awaitValidSettings(id, project.Dir, port, msg, stop) {
						return
					}
					crashes = 0
					continue
				}
				settings = &s
			}
			d.setState(id, Starting, port, nil)
			if d.opts.Launcher == Configured && depsStale(d.settings, project.Dir) {
				// The packages changed: an install runs first (slow path).
				d.events.Emit("preview.deps_installing", map[string]any{"projectId": id})
				if err := Install(d.settings, project.Dir, d.getPath()); err != nil {
					result, message = died, err.Error()
					break
				}
			}
			result, message, stable = d.runOnce(id, project.Dir, port, stop, settings, token, previewPort)
		}
		switch result {
		case stopped:
			return
		case depsChanged:
			continue
		}
		if stable {
			crashes = 0
		}
		fmt.Fprintf(os.Stderr, "orso: dev server for %s died: %s\n", id, message)
		if crashes >= MaxRestarts {
			d.setState(id, Crashed, port, &message)
			project, ok := d.projects.Get(id)
			if !ok || d.opts.Launcher != Configured || !d.awaitDepsChange(project.Dir, stop) {
				return
			}
			crashes = 0
			continue
		}
		crashes++
		// Back to starting for the duration of the backoff.
		d.setState(id, Starting, port, nil)
		if !sleepOrStop(d.opts.BackoffBase*time.Duration(1<<(crashes-1)), stop) {
			return
		}
	}
}

// awaitDepsChange polls the package fingerprint until it differs (true) or stop (false).
func (d *DevServers) awaitDepsChange(dir string, stop <-chan struct{}) bool {
	parked := depsFingerprint(d.settings, dir)
	for sleepOrStop(depsPoll, stop) {
		if depsFingerprint(d.settings, dir) != parked {
			return true
		}
	}
	return false
}

// awaitValidSettings polls the settings until they load (true) or stop (false). A changed
// error replaces the crash message.
func (d *DevServers) awaitValidSettings(id, dir string, port int, message string, stop <-chan struct{}) bool {
	for sleepOrStop(depsPoll, stop) {
		_, err := d.settings.Load(dir)
		if err == nil {
			return true
		}
		if now := err.Error(); now != message {
			d.setState(id, Crashed, port, &now)
			message = now
		}
	}
	return false
}

func signalGroup(pgid int, sig syscall.Signal) {
	if pgid > 0 {
		_ = syscall.Kill(-pgid, sig)
	}
}

func (d *DevServers) runOnce(id, dir string, port int, stop <-chan struct{}, settings *SiteSettings,
	token string, previewPort int) (runResult, string, bool) {
	spec := LaunchSpec{ProjectID: id, Dir: dir, Port: port, PreviewPort: previewPort}
	var cmd *exec.Cmd
	switch d.opts.Launcher {
	case Configured:
		if settings == nil {
			return died, "dev server settings were not loaded", false
		}
		cmd = configuredCommand(*settings, spec)
	case Custom:
		cmd = d.opts.Command(spec)
		// configuredCommand already set the site dir; other launchers run in the project dir.
		cmd.Dir = dir
	default:
		return died, "dev server launcher is disabled", false
	}
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	if path := d.getPath(); path != "" {
		env = append(env, "PATH="+path)
	}
	cmd.Env = append(env, launchEnv(spec, token, d.opts.AppOrigins)...)
	cmd.Stdin = nil
	// Own group, so terminating also reaches npm's node grandchild.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err1 := cmd.StdoutPipe()
	stderr, err2 := cmd.StderrPipe()
	if err := errors.Join(err1, err2); err != nil {
		return died, "failed to start dev server: " + err.Error(), false
	}
	if err := cmd.Start(); err != nil {
		return died, "failed to start dev server: " + err.Error(), false
	}
	pgid := cmd.Process.Pid
	defer signalGroup(pgid, syscall.SIGKILL)

	quit := make(chan struct{})
	defer close(quit)
	lines := make(chan string, 64)
	var readers sync.WaitGroup
	for _, r := range []io.ReadCloser{stdout, stderr} {
		readers.Add(1)
		go func() {
			defer readers.Done()
			s := bufio.NewScanner(r)
			s.Buffer(make([]byte, 64*1024), 1024*1024)
			for s.Scan() {
				select {
				case lines <- s.Text():
				case <-quit:
					return
				}
			}
		}()
	}
	go func() { readers.Wait(); close(lines) }()
	exited := make(chan string, 1)
	go func() {
		st, err := cmd.Process.Wait()
		if err != nil {
			exited <- "wait failed: " + err.Error()
		} else {
			exited <- "exited with " + st.String()
		}
	}()
	defer stdout.Close()
	defer stderr.Close()

	terminate := func() {
		signalGroup(pgid, syscall.SIGTERM)
		if !waitFor(exited, termGrace) {
			signalGroup(pgid, syscall.SIGKILL)
			_ = cmd.Process.Kill()
			<-exited
		}
	}

	var tail tailBuf
	var readyAt time.Time
	var depsTick <-chan time.Time
	if d.opts.Launcher == Configured {
		t := time.NewTicker(depsPoll)
		defer t.Stop()
		depsTick = t.C
	}
	for {
		// Stop wins over everything else that is ready (Rust's `biased` select).
		select {
		case <-stop:
			terminate()
			return stopped, "", false
		default:
		}
		select {
		case <-stop:
			terminate()
			return stopped, "", false
		case <-depsTick:
			if depsStale(d.settings, dir) {
				terminate()
				return depsChanged, "", false
			}
		case how := <-exited:
			// Kill stragglers so the pipes close, then collect the last output.
			signalGroup(pgid, syscall.SIGKILL)
			deadline := time.After(time.Second)
		drain:
			for lines != nil {
				select {
				case l, ok := <-lines:
					if !ok {
						break drain
					}
					tail.push(l)
				case <-deadline:
					break drain
				}
			}
			stable := !readyAt.IsZero() && time.Since(readyAt) >= d.opts.StableAfter
			return died, tail.describe(how), stable
		case line, ok := <-lines:
			if !ok {
				lines = nil // both pipes closed; wait for the exit
				continue
			}
			if readyAt.IsZero() {
				if actual, ok := ReadyPort(line); ok {
					// The server may have picked another port; the proxy routes by the registry's
					// port, so it must agree before anyone is told it is ready.
					if actual != port {
						if err := d.projects.SetPort(id, actual); err != nil {
							terminate()
							return died, fmt.Sprintf("dev server listens on port %d but it could not be recorded: %v", actual, err), false
						}
						port = actual
					}
					readyAt = time.Now()
					d.setState(id, Ready, port, nil)
				}
			}
			tail.push(line)
		}
	}
}

func waitFor(ch <-chan string, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ch:
		return true
	case <-t.C:
		return false
	}
}

// tailBuf keeps the last output lines for crash messages.
type tailBuf []string

func (t *tailBuf) push(line string) {
	line = stripANSI(line)
	if strings.TrimSpace(line) == "" {
		return
	}
	if len(*t) == tailLines {
		*t = (*t)[1:]
	}
	*t = append(*t, line)
}

func (t tailBuf) describe(how string) string {
	out := lastChars(strings.Join(t, "\n"), tailChars)
	if out == "" {
		return how
	}
	return how + ": " + out
}

// stripANSI removes CSI escape sequences (what Vite/Astro output uses).
func stripANSI(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] != 0x1b {
			b.WriteRune(r[i])
			continue
		}
		if i+1 < len(r) && r[i+1] == '[' {
			i += 2
			for i < len(r) && !(r[i] >= '@' && r[i] <= '~') {
				i++
			}
		}
	}
	return b.String()
}

// ReadyPort: the port from a "server is listening" line, e.g. Astro's
// `┃ Local    http://localhost:4321/`. Only loopback URLs count.
func ReadyPort(line string) (int, bool) {
	clean := stripANSI(line)
	i := strings.Index(clean, "http://")
	if i < 0 {
		return 0, false
	}
	rest := clean[i+len("http://"):]
	if j := strings.IndexFunc(rest, func(c rune) bool { return c == '/' || c == ' ' || c == '\t' || c == '\n' || c == '\r' }); j >= 0 {
		rest = rest[:j]
	}
	k := strings.LastIndexByte(rest, ':')
	if k < 0 {
		return 0, false
	}
	switch rest[:k] {
	case "localhost", "127.0.0.1", "[::1]", "0.0.0.0":
	default:
		return 0, false
	}
	port, err := strconv.ParseUint(rest[k+1:], 10, 16)
	return int(port), err == nil
}
