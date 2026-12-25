// Package server is the orso daemon composed from the ported modules: src/composition.rs,
// src/state.rs (AppState), src/http/mod.rs (the route table and middleware) and src/lib.rs
// (serve_until). Both `orso serve` (cmd/orso) and the Wails desktop app run it.
package server

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/chat"
	"github.com/Blaise1030/orso/wails/checkpoints"
	"github.com/Blaise1030/orso/wails/content"
	"github.com/Blaise1030/orso/wails/design"
	"github.com/Blaise1030/orso/wails/files"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/gitshim"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/plugins"
	"github.com/Blaise1030/orso/wails/preview"
	"github.com/Blaise1030/orso/wails/projects"
	"github.com/Blaise1030/orso/wails/review"
	"github.com/Blaise1030/orso/wails/settings"
	"github.com/Blaise1030/orso/wails/static"
	"github.com/Blaise1030/orso/wails/terminal"
	"github.com/Blaise1030/orso/wails/updates"
)

// Config is src/config.rs Config. Optional strings are "" when unset.
type Config struct {
	Port         int    // the bound port (ORSO_URL for agents, preview origins)
	Origin       string // hosted PWA origin: CORS and the Host allowlist
	ProjectsDir  string
	NoAuth       bool
	Token        string
	AgentsConfig string
	Github       github.Config
	UIURL        string
	Hostname     string
	HookExe      string  // "" = this binary
	SearchPath   *string // setup checks' PATH; nil = the daemon's
	RuntimeDir   string
	// RuntimeBaseURL points runtime downloads at a mirror (ORSO_RUNTIME_BASE).
	RuntimeBaseURL *string
	RuntimeLock    string
	// RuntimeTarget is the managed-runtime target to use instead of this machine's (tests:
	// ORSO_RUNTIME_TARGET); "" = this machine's.
	RuntimeTarget     assistant.RuntimeTarget
	PluginsCatalogURL string
	PluginsPublicKey  string
	Version           string
	// NoDevServers skips npm install on create and never spawns dev servers (tests).
	NoDevServers bool
	// WrapStatic wraps the app-shell fallback (the desktop shell's marker); nil serves it as is.
	WrapStatic func(http.Handler) http.Handler
	// PickFolder shows the desktop app's native folder picker ("" when cancelled); nil outside it.
	PickFolder func() (string, error)
	// Updates lets the Mac app find updates and replace itself; nil outside it. New sets Busy, Emit and PrefsDir.
	Updates *updates.Deps
}

// Daemon is the composed app state plus its router.
type Daemon struct {
	Handler http.Handler

	cfg         Config
	events      *platform.EventBus
	registry    *projects.Registry
	github      *github.Auth
	chats       *chat.Manager
	devservers  *preview.DevServers
	origins     *preview.Origins
	watcher     *preview.Watcher
	changes     *changes.Service
	updates     *updates.Service
	stopRuntime func()
	closeOnce   sync.Once

	runtimes   *assistant.RuntimeManager
	git        *managedGit
	stopFollow func()                // the managed-git and Node install subscribers
	gitWaiting []*platform.ReadyTask // work that waited for git (composition::Subscribers), and the periodic cleanup
}

// New builds the state and router (AppState::new + composition::build_router). It fails when
// the project registry cannot be loaded safely, before anything is served.
func New(cfg Config) (*Daemon, error) {
	if cfg.Hostname == "" {
		cfg.Hostname = "orso.localhost"
	}
	if err := os.MkdirAll(cfg.ProjectsDir, 0o755); err != nil {
		return nil, err
	}
	stateDir := filepath.Join(cfg.ProjectsDir, projects.StateDir)
	events := &platform.EventBus{}
	if cfg.Updates != nil {
		deps := *cfg.Updates
		deps.Emit, deps.PrefsDir = events.Emit, settings.DefaultPrefsDir()
		cfg.Updates = &deps
	}
	updater, err := updates.New(cfg.Updates)
	if err != nil {
		return nil, err
	}
	hookExe := platform.HookExePath(cfg.HookExe)

	// Assistants: managed runtimes, provider resolution and sign-in (state.rs with_options).
	// The test seam (ORSO_RUNTIME_TARGET) can stand in for this machine's target.
	target := cfg.RuntimeTarget
	if target == "" {
		target = assistant.CurrentTarget()
	}
	pinned := target
	if pinned == "" {
		pinned = assistant.DarwinArm64
	}
	lock := assistant.RuntimeLockOrDefault(cfg.RuntimeLock)
	runtimes := assistant.NewRuntimeManager(cfg.RuntimeDir, lock, pinned)
	if cfg.RuntimeBaseURL != nil {
		runtimes = runtimes.WithBaseURL(*cfg.RuntimeBaseURL)
	}
	shimDir, _ := gitshim.EnsureShimDir(cfg.ProjectsDir, hookExe)
	resolver := assistant.NewResolver(cfg.RuntimeDir, lock, pinned).
		WithLoginShellPath(assistant.LoginShellPath()).
		WithDaemonPath(os.Getenv("PATH")).
		WithGitShim(shimDir)
	if providers, err := assistant.Load(cfg.AgentsConfig); err == nil {
		resolver = resolver.WithProviders(providers)
	} else {
		log.Printf("orso: %v", err)
	}
	if overrides, err := assistant.ACPOverrides(cfg.AgentsConfig); err == nil {
		resolver = resolver.WithAgentsACP(overrides)
	}
	nodePath := resolver.ChildPath("")
	agents := &assistant.Agents{Resolver: resolver, Runtimes: runtimes, AgentsConfig: cfg.AgentsConfig,
		Port: cfg.Port, HookExe: hookExe, RealGit: realGit}
	stopRuntime := assistant.BridgeRuntimeEvents(runtimes, events.Emit)

	parser := contentParser{}
	site := siteSettings{parser}
	assets := projects.Assets{Skills: static.Skills, Schema: static.Schema}
	reg := projects.Open(cfg.ProjectsDir, projects.Options{
		Install: !cfg.NoDevServers, Assets: assets, Settings: site, TemplateRepo: projects.TemplateRepo(cfg.Github.GitURL), GitURL: cfg.Github.GitURL,
		RecordDeps: func(dir string) { preview.RecordDeps(previewSettings{site}, dir) },
	})
	if e := reg.InitError(); e != "" {
		stopRuntime()
		return nil, errors.New(e)
	}
	reg.SetInstallPath(nodePath)
	projectsView := reg.Platform()

	gh := github.Open(cfg.Github, stateDir)
	chats := chat.NewManager(events, stateDir)
	chats.Guide = assistant.AgentGuide()
	if cfg.Updates != nil {
		cfg.Updates.Busy = func() bool { return slices.ContainsFunc(projectsView.IDs(), chats.AnyWorking) }
	}

	// Preview: origins, dev servers, screenshots and the fs.change watcher.
	pcfg := preview.Config{Token: cfg.Token, NoAuth: cfg.NoAuth, Origin: cfg.Origin, Port: cfg.Port,
		Hostname: cfg.Hostname, UIURL: cfg.UIURL, StateDir: stateDir, Bridge: previewBridge()}
	preg := previewRegistry{reg}
	origins := preview.NewOrigins(pcfg, preg)
	launcher := preview.Configured
	if cfg.NoDevServers {
		launcher = preview.Disabled
	}
	opts := preview.NewOptions(launcher)
	opts.Path = nodePath
	opts.AppOrigins = preview.AppOrigins(pcfg)
	devservers := preview.NewDevServers(preg, events, previewSettings{site}, opts, origins)
	watcher := preview.NewWatcher(events)
	previewSvc := &preview.Service{Config: pcfg, Projects: preg, Origins: origins, DevServers: devservers,
		Screenshots: preview.NewScreenshots(stateDir, events), Actions: preview.NewActions(events)}

	// Changes, with the sync chat and conflict previews.
	var chatDeps chat.Deps
	conflictPreviews := changes.NewConflictPreviews(filepath.Join(stateDir, "conflict-previews"),
		func(repo, revision, out string, timeout time.Duration) error {
			err := preview.Build(previewSettings{site}, repo, revision, out, timeout)
			var be *preview.BuildError
			if errors.As(err, &be) {
				return &changes.BuildFailure{Invalid: be.Invalid, Message: be.Message}
			}
			return err
		},
		func(h http.Handler) (int, *string, func(), error) {
			o, err := preview.BindOrigin(pcfg, h, reg.ClaimedPorts())
			if err != nil {
				return 0, nil, nil, err
			}
			return o.Port(), o.Access().Token, o.Close, nil
		})
	changesSvc := changes.New(changes.Deps{
		Projects: projectsView, GitHub: changesGitHub{gh, site.workerName}, Settings: site,
		DevServers: devservers, Events: events, HintDismissed: reg.ProtectionHintDismissed,
		StateDir: stateDir, Store: syncStore{stateDir},
		Chats:    syncChats{chats, func() chat.Deps { return chatDeps }},
		Previews: conflictPreviews,
	})
	chatDeps = chat.Deps{Projects: projectsView, StateDir: stateDir, Chats: chats, Agents: chatAgents{agents},
		Sync: changesSvc, AutoApprove: func(id string) bool { p, _ := reg.Get(id); return p.AutoApprove }}
	chat.WireTurnEnd(chats, chat.TurnEndDeps{Events: events, Projects: projectsView, StateDir: stateDir,
		SyncTurnEnd: func(e chat.TurnEnded) { changesSvc.OnTurnEnd(e.ProjectID, e.ChatID, e.StopReason) },
		Saved:       changesSvc.NameNewDraft})

	ghReview := reviewGitHub{gh, site.workerName}
	review.CleanAssetsOnMerge(events, ghReview) // composition::start_subscribers

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		platform.Reply(w, http.StatusOK, map[string]any{"status": "ok", "version": cfg.Version}, nil)
	})
	mux.Handle("GET /ws/events", eventsSocket(events, cfg.Origin, func(recv func() (string, error)) {
		watcher.Follow(recv, func(id string) (string, error) {
			p, ok := reg.Get(id)
			if !ok {
				return "", platform.Enoent("no such project")
			}
			return p.Dir, nil
		})
	}))
	content.Register(mux, projectsView, content.Deps{Events: events, Identity: contentIdentity{gh}})
	mux.Handle("/api/design", &design.Service{Projects: projectsView, Starter: static.StarterDesign})
	(&settings.Service{Projects: projectsView, Content: parser, Events: events}).Register(mux)
	(&settings.Setup{PrefsDir: settings.DefaultPrefsDir(), ProjectsDir: cfg.ProjectsDir, SearchPath: cfg.SearchPath,
		GitHub: githubSession{gh}, Terminal: terminal.DefaultLauncher(), Agents: agents,
		Logins: assistant.NewLoginManager(resolver), RuntimeDir: cfg.RuntimeDir, Target: target,
		RefreshPaths: func(p string) { reg.SetInstallPath(p); devservers.SetPath(p) },
	}).Register(mux)
	rt := runtime{reg, watcher, devservers, chats}
	projects.Register(mux, reg, projectsGitHub{githubSession{gh}}, rt)
	if cfg.PickFolder != nil {
		projects.RegisterFolderPicker(mux, cfg.PickFolder)
	}
	github.Register(mux, gh, identityApplier{reg})
	plugins.Register(mux, &plugins.Installer{Projects: projectsView, Events: events, RuntimeDir: cfg.RuntimeDir,
		Catalog: plugins.NewCatalog(plugins.Config{RuntimeDir: cfg.RuntimeDir, CatalogURL: cfg.PluginsCatalogURL,
			PublicKey: cfg.PluginsPublicKey, AppVersion: cfg.Version})})
	review.Register(mux, review.Deps{Projects: projectsView, GitHub: ghReview, Labels: settings.PRLabels,
		Scope: func(dir string) string { return settings.SitePrefix(dir, parser) },
		Frame: origins.FrameRemote})
	preview.Register(mux, previewSvc)
	preview.RegisterCtl(mux, previewSvc, chats, events)
	registerCtl(mux, chats, projectsView, events)
	chat.Register(mux, chatDeps)
	terminal.Register(mux, cfg.Origin)
	checkpoints.Register(mux, projectsView, func(dir string) string { return settings.SitePrefix(dir, parser) })
	changesSvc.Register(mux)
	files.Register(mux, projectsView)
	updates.Register(mux, updater)
	shell := static.Handler()
	if cfg.WrapStatic != nil {
		shell = cfg.WrapStatic(shell)
	}
	mux.Handle("/", fallback(mux, shell))

	// Applied inside out: CORS, then the Host check, then auth (src/http/mod.rs layers).
	var h http.Handler = platform.RequireAuth(platform.AuthConfig{Origin: cfg.Origin, NoAuth: cfg.NoAuth, Token: cfg.Token},
		static.IsPublicShellRequest, mux)
	h = platform.CheckHost(cfg.Origin, h)
	h = cors(cfg.Origin, h)
	h = denyFraming(h)

	git := &managedGit{target: target, runtimes: runtimes, events: events, refreshPaths: func() {
		p := resolver.ChildPath("")
		reg.SetInstallPath(p)
		devservers.SetPath(p)
	}}
	return &Daemon{Handler: h, cfg: cfg, events: events, registry: reg, github: gh, chats: chats,
		devservers: devservers, origins: origins, watcher: watcher, changes: changesSvc, updates: updater, stopRuntime: stopRuntime,
		runtimes: runtimes, git: git}, nil
}

// Serve answers on ln until ctx is done, then shuts down like serve_until: chat turns end
// first (their SSE bodies only end with the turn), then dev servers, watchers and previews.
func (d *Daemon) Serve(ctx context.Context, ln net.Listener) error {
	// Which git runs; on a Mac without managed git, its download starts now (lib.rs serve).
	d.git.start()
	d.stopFollow = d.git.follow()
	identity := d.github.Identity()
	d.registry.EnsureIdentities(projects.Identity(identity))
	d.github.NoteApplied(identity)
	// A sync that survived the restart is reconciled before anything watches it.
	d.changes.Recover()
	var repos []string
	for _, info := range d.registry.List() {
		if p, ok := d.registry.Get(info.ID); ok {
			repos = append(repos, p.Dir) // not watched here: a project page holds its watch over /ws/events
		}
	}
	// No conflict session is live yet, so every conflict preview on disk is a leftover.
	d.changes.Previews.Startup(repos)
	d.devservers.ResumeAll()
	// Background work turned away while managed git downloaded runs once it is ready.
	d.gitWaiting = []*platform.ReadyTask{
		d.registry.RescanWhenGitReady(d.events, func() projects.Identity {
			identity := d.github.Identity()
			// What Serve notes at start; this is the identity the projects now carry.
			d.github.NoteApplied(identity)
			return projects.Identity(identity)
		}),
		d.changes.Previews.RerunWhenGitReady(d.events),
		// The once-a-minute cleanup; listed here so shutdown waits for a run in progress too.
		platform.Every(time.Minute, func() {
			d.changes.Previews.Prune(d.changes.Conflicts.ActiveIDs())
			d.changes.Sweep()
		}),
	}

	updatesCtx, stopUpdates := context.WithCancel(ctx)
	updatesDone := make(chan struct{})
	go func() { defer close(updatesDone); d.updates.Run(updatesCtx) }()

	srv := &http.Server{Handler: d.Handler, ReadHeaderTimeout: 30 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	var err error
	select {
	case err = <-served:
	case <-ctx.Done():
		d.chats.Shutdown()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if srv.Shutdown(shutdownCtx) != nil {
			_ = srv.Close()
		}
		cancel()
		<-served
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	stopUpdates()
	d.Close()
	select { // a download cut off here still deletes its partial copy
	case <-updatesDone:
	case <-time.After(gitWorkGrace):
	}
	return err
}

// Close stops every child process and background task (chats, dev servers, watchers, preview
// origins, conflict previews). Serve calls it on the way out.
func (d *Daemon) Close() { d.closeOnce.Do(d.close) }

func (d *Daemon) close() {
	d.chats.Shutdown()
	d.devservers.Shutdown()
	d.watcher.Shutdown()
	// After the conflict previews: their shutdown forgets the builds still waiting for git.
	d.changes.Previews.Shutdown()
	platform.StopAll(d.gitWaiting, gitWorkGrace)
	if d.stopFollow != nil {
		d.stopFollow()
	}
	d.origins.Shutdown()
	d.runtimes.ShutdownAdapters(5 * time.Second)
	d.stopRuntime()
}

// realGit is the git the agent's shim execs (ORSO_REAL_GIT): the managed git launcher when
// orso runs its own git, the system git otherwise. While managed git downloads no chat starts;
// the setup check's probe, which runs no git, then gets the system git.
func realGit() string {
	if bin := platform.CurrentGitBin(); bin.Kind == platform.GitManaged {
		return bin.Launcher
	}
	return gitshim.ResolveSystemGit()
}

// eventsSocket is WS /ws/events (src/http/events.rs): every bus event as a text frame. A
// browser Origin must be the daemon, loopback or the configured app. The client's one message,
// {"type":"watch","projectId":id} ("" for none), names the project it shows: that project's
// files are watched (fs.change) while the connection holds it, and released when it closes.
func eventsSocket(events *platform.EventBus, origin string, follow func(recv func() (string, error))) http.Handler {
	ws := websocket.Server{
		Handshake: func(*websocket.Config, *http.Request) error { return nil }, // origin checked below
		Handler: func(conn *websocket.Conn) {
			conn.MaxPayloadBytes = 4 << 10 // only small watch messages come in
			sub := conn.Request().Context().Value(subKey{}).(subscription)
			defer sub.cancel()
			closed := make(chan struct{})
			go func() { // reading also notices the close
				defer close(closed)
				follow(func() (string, error) {
					var text string
					err := websocket.Message.Receive(conn, &text)
					return text, err
				})
			}()
			for {
				select {
				case text := <-sub.ch:
					if websocket.Message.Send(conn, text) != nil {
						return
					}
				case <-closed:
					return
				}
			}
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var o *string
		if v := r.Header.Values("Origin"); len(v) > 0 {
			o = &v[0]
		}
		if !platform.WSOriginAllowed(o, origin) {
			e := platform.Unauth("origin not allowed")
			e.Status = http.StatusForbidden
			platform.Reply(w, 0, nil, e)
			return
		}
		// Subscribe before the upgrade completes so nothing emitted meanwhile is lost.
		ch, cancel := events.Subscribe()
		ctx := context.WithValue(r.Context(), subKey{}, subscription{ch, cancel})
		ws.ServeHTTP(w, r.WithContext(ctx))
		cancel()
	})
}

type subKey struct{}

type subscription struct {
	ch     <-chan string
	cancel func()
}

// fallback is the router's fallback: a known path with another method is the 405 envelope
// (error::method_not_allowed), everything else is the app shell.
func fallback(mux *http.ServeMux, shell http.Handler) http.Handler {
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, m := range methods {
			probe := r.Clone(r.Context())
			probe.Method = m
			if _, pattern := mux.Handler(probe); pattern != "" && pattern != "/" {
				e := platform.BadReq("method not allowed")
				e.Status = http.StatusMethodNotAllowed
				platform.Reply(w, 0, nil, e)
				return
			}
		}
		shell.ServeHTTP(w, r)
	})
}

// denyFraming stops other origins, such as a preview port, from framing the logged-in app
// (clickjacking). Preview ports run their own servers, so previews can still be framed.
func denyFraming(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		next.ServeHTTP(w, r)
	})
}

// cors is the --origin CorsLayer: credentials, the API methods and headers, and X-Head-Sha
// exposed to the hosted UI. Without --origin nothing is added.
func cors(origin string, next http.Handler) http.Handler {
	origin = strings.TrimRight(origin, "/")
	if origin == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")
		if r.Header.Get("Origin") == origin {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Expose-Headers", strings.ToLower(review.HeadShaHeader))
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			h.Set("Access-Control-Allow-Headers", "authorization,content-type")
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// registerCtl adds the ctl routes that read the changes and content modules
// (src/http/ctl.rs change_status, refresh_content); preview.RegisterCtl has the rest.
func registerCtl(mux *http.ServeMux, hooks preview.HookTokens, projectsView platform.Projects, events *platform.EventBus) {
	mux.HandleFunc("POST /api/ctl/change-status", func(w http.ResponseWriter, r *http.Request) {
		var v any
		id, err := preview.AuthorizeHook(r, hooks)
		if err == nil {
			v, err = changeStatus(projectsView, id)
		}
		platform.Reply(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("POST /api/ctl/refresh-content", func(w http.ResponseWriter, r *http.Request) {
		id, err := preview.AuthorizeHook(r, hooks)
		if err == nil {
			events.Emit("content.refresh", map[string]any{"projectId": id})
		}
		platform.Reply(w, http.StatusOK, map[string]any{"ok": true}, err)
	})
}

// changeStatus is ctl change_status_value: {active, dirty, changedPaths, changes}.
func changeStatus(projectsView platform.Projects, id string) (any, error) {
	p, err := projectsView.Get(id)
	if err != nil {
		return nil, err
	}
	active, err := changes.Active(p.Dir)
	if err != nil {
		return nil, err
	}
	changed, err := checkpoints.ChangedPaths(p.Dir)
	if err != nil {
		return nil, err
	}
	open, err := changes.List(p.Dir)
	if err != nil {
		return nil, err
	}
	if changed == nil {
		changed = []string{}
	}
	return map[string]any{"active": active, "dirty": len(changed) > 0, "changedPaths": changed, "changes": open}, nil
}

// previewBridge: capture.js and bridge.js from the embedded integration, for preview.Config.Bridge
// ("" before go generate, so no bridge rather than half of one).
func previewBridge() string {
	capture, err1 := fs.ReadFile(static.Bridge, "capture.js")
	bridge, err2 := fs.ReadFile(static.Bridge, "bridge.js")
	if err1 != nil || err2 != nil {
		return ""
	}
	return string(capture) + "\n" + string(bridge)
}
