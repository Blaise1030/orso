// Package projects is a Go port of src/projects: the project registry (id → directory under
// the projects dir, persisted in .orso/projects.json), create from the starter template or a
// git clone, delete through a trash dir, `orso init`, and the /api/projects routes.
//
// Settings, GitHub, the dev server supervisor, watchers and chats belong to other ports; this
// package reaches them only through the small interfaces declared here (Settings, GitHub,
// Runtime) and the embedded files through Assets.
package projects

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	// MaxNameLen is the longest accepted project name (chars).
	MaxNameLen     = 64
	maxSlugLen     = 48
	installTimeout = 600 * time.Second
	cloneTimeout   = 300 * time.Second
	// StateDir is the daemon state dir inside the projects dir (slugs never start with '.').
	StateDir     = ".orso"
	registryFile = "projects.json"
	trashDir     = "trash"
)

// DevserverStatus is a project's runtime dev-server state.
type DevserverStatus string

const (
	Starting   DevserverStatus = "starting"
	Ready      DevserverStatus = "ready"
	Crashed    DevserverStatus = "crashed"
	NeedsSetup DevserverStatus = "needsSetup" // no settings file yet: ask before starting
)

// Identity is the commit author/committer stored in a project's local git config.
type Identity struct{ Name, Email string }

// OrsoIdentity is used when nobody is signed in.
func OrsoIdentity() Identity { return Identity{Name: "orso", Email: "orso@localhost"} }

// Source is where a new project's files come from: the template when Repo is empty, else a
// clone of URL with Env (K=V, may carry the GitHub token) added to git's environment.
type Source struct {
	Repo     string
	URL      string
	Env      []string
	Template string // template id when Repo is empty; "" means DefaultTemplate
}

// Project is a registered project.
type Project struct {
	ID                      string
	Name                    string
	Dir                     string
	Port                    int
	Devserver               DevserverStatus
	AutoApprove             bool
	Repo                    string // owner/name from origin, filled by List, Info and Platform().Get; never stored
	ProtectionHintDismissed bool
	// Local: opened from a folder elsewhere on this machine (OpenLocal). Dir is that folder;
	// orso never moves or deletes it, nor rewrites its commit author.
	Local bool
}

// Info is the API view: {id, name, port, devserver, autoApprove, repo}.
type Info struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Port        int             `json:"port"`
	Devserver   DevserverStatus `json:"devserver"`
	AutoApprove bool            `json:"autoApprove"`
	Repo        *string         `json:"repo"`
	Local       bool            `json:"local,omitempty"` // removing it only forgets it; the folder stays
}

func (p Project) Info() Info {
	info := Info{ID: p.ID, Name: p.Name, Port: p.Port, Devserver: p.Devserver, AutoApprove: p.AutoApprove, Local: p.Local}
	if p.Repo != "" {
		repo := p.Repo
		info.Repo = &repo
	}
	return info
}

type stored struct {
	ID                      string  `json:"id"`
	Name                    string  `json:"name"`
	Port                    int     `json:"port"`
	AutoApprove             bool    `json:"autoApprove"`
	ProtectionHintDismissed bool    `json:"protectionHintDismissed,omitempty"`
	Path                    *string `json:"path,omitempty"` // a Local project's folder
}

// storedIn mirrors serde's required fields: id, name and port must be present.
type storedIn struct {
	ID                      *string `json:"id"`
	Name                    *string `json:"name"`
	Port                    *uint16 `json:"port"`
	AutoApprove             bool    `json:"autoApprove"`
	ProtectionHintDismissed bool    `json:"protectionHintDismissed"`
	Path                    *string `json:"path"`
}

// Settings is what this package needs from the settings port (src/settings).
type Settings interface {
	// Load validates dir's settings (src/settings load). The error message is what
	// settings::describe gives, e.g. "orso.json: dev must contain {port}".
	Load(dir string) (Loaded, error)
	// InstallDirLenient is src/settings install_dir_lenient: the valid installDir, else dir.
	InstallDirLenient(dir string) string
	// HasFile is src/settings has_settings_file: whether dir has orso.yml (or orso.json).
	HasFile(dir string) bool
}

// Loaded is the part of a valid ProjectSettings this package reads.
type Loaded struct {
	Root       string // `root`, relative to the project ("." for the project itself)
	InstallDir string // `installDir`, relative to the project
	Install    string // install command
}

func joinRel(dir, rel string) string {
	if rel == "." || rel == "" {
		return dir
	}
	return filepath.Join(dir, rel)
}

// Options configure a Registry.
type Options struct {
	Install bool // run the install command during create; tests turn it off
	Assets  Assets
	// TemplateRepo is the git URL templates are downloaded from (TemplateRepo(GitURL)).
	TemplateRepo string
	// GitURL is the GitHub git URL (github.Config.GitURL) a project's origin is parsed against.
	GitURL     string
	Settings   Settings
	RecordDeps func(dir string) // preview devserver record_deps, after a successful install
}

// Registry is src/projects ProjectRegistry.
type Registry struct {
	dir     string
	opts    Options
	initErr string

	pathMu      sync.Mutex
	installPath string

	mu            sync.Mutex
	projects      []Project
	reservedIDs   map[string]bool
	reservedPorts map[int]bool

	// identityScanWaiting: EnsureIdentities was turned away while managed git downloads.
	identityScanWaiting atomic.Bool
	gitWait             platform.GitWaitLog
}

// Open loads the persisted registry, keeping projects whose directory still exists. A
// registry that cannot be read or quarantined leaves InitError set and refuses writes.
func Open(projectsDir string, opts Options) *Registry {
	r := &Registry{dir: projectsDir, opts: opts, reservedIDs: map[string]bool{}, reservedPorts: map[int]bool{}}
	list, err := loadStored(projectsDir)
	if err != nil {
		log.Printf("orso: %v", err)
		r.initErr = err.Error()
	}
	// Leftovers from deletes that were committed but not fully cleaned up.
	_ = os.RemoveAll(filepath.Join(projectsDir, StateDir, trashDir))
	for _, s := range list {
		if !isValidID(s.ID) {
			continue
		}
		p := Project{ID: s.ID, Name: s.Name, Dir: filepath.Join(projectsDir, s.ID), Port: s.Port,
			Devserver: Starting, AutoApprove: s.AutoApprove, ProtectionHintDismissed: s.ProtectionHintDismissed}
		if s.Path != nil && filepath.IsAbs(*s.Path) {
			p.Dir, p.Local = *s.Path, true
		}
		if st, err := os.Stat(p.Dir); err == nil && st.IsDir() {
			r.projects = append(r.projects, p)
		}
	}
	return r
}

// InitError is non-empty when the persisted registry could not be loaded safely; the daemon
// refuses to start then (src/lib.rs serve).
func (r *Registry) InitError() string { return r.initErr }

// SetInstallPath sets the PATH used by install commands (managed Node first).
func (r *Registry) SetInstallPath(path string) {
	r.pathMu.Lock()
	defer r.pathMu.Unlock()
	r.installPath = path
}

func (r *Registry) getInstallPath() string {
	r.pathMu.Lock()
	defer r.pathMu.Unlock()
	return r.installPath
}

func (r *Registry) checkWritable() error {
	if r.initErr != "" {
		return platform.IOErr("project registry is unavailable, refusing to modify it: " + r.initErr)
	}
	return nil
}

func (r *Registry) dirs() []string {
	r.mu.Lock()
	list := append([]Project(nil), r.projects...)
	r.mu.Unlock()
	var out []string
	for _, p := range list {
		// A folder of the user's own keeps its commit author (platform.Git fills a missing one
		// per commit); a folder that isn't a repo has no config to write to.
		if _, err := os.Stat(filepath.Join(p.Dir, ".git")); !p.Local && err == nil {
			out = append(out, p.Dir)
		}
	}
	return out
}

// ApplyIdentity authors every project's future commits as id (sign-in / sign-out). false, with
// nothing written, while managed git downloads.
func (r *Registry) ApplyIdentity(id Identity) bool {
	platform.SetCommitIdentity(id.Name, id.Email) // and commits in a repo with none (opened folders)
	for _, dir := range r.dirs() {
		err := SetIdentity(dir, id)
		switch {
		case platform.IsGitNotReady(err):
			r.gitWait.Note("Setting commit authors in projects")
			return false
		case err != nil:
			log.Printf("orso: cannot set git identity in %s: %v", dir, err)
		}
	}
	return true
}

// EnsureIdentities gives projects without a repo-local identity id (daemon start). While
// managed git downloads, the scan waits for it: nothing is set, it is logged once, and
// RescanWhenGitReady runs it then.
func (r *Registry) EnsureIdentities(id Identity) {
	platform.SetCommitIdentity(id.Name, id.Email)
	if r.scanIdentities(id) {
		return
	}
	r.gitWait.Note("Setting commit authors in projects")
	r.identityScanWaiting.Store(true)
	// Git may have become ready, and git.ready gone by, since it turned the scan away.
	if platform.GitIsReady() == nil && r.identityScanWaiting.Swap(false) {
		r.scanIdentities(id)
	}
}

// scanIdentities sets id where a project has none. false when git isn't ready yet.
func (r *Registry) scanIdentities(id Identity) bool {
	if platform.GitIsReady() != nil {
		return false
	}
	for _, dir := range r.dirs() {
		if !HasIdentity(dir) {
			err := SetIdentity(dir, id)
			switch {
			case platform.IsGitNotReady(err):
				return false
			case err != nil:
				log.Printf("orso: cannot set git identity in %s: %v", dir, err)
			}
		}
	}
	return true
}

// RescanWhenGitReady runs the identity scan turned away while git downloaded, each time
// platform.GitReady is published, with the identity identity() gives then (it may have
// changed while git downloaded). Started once, from `server`.
func (r *Registry) RescanWhenGitReady(events *platform.EventBus, identity func() Identity) *platform.ReadyTask {
	return platform.WhenGitReady(events, func() {
		if r.identityScanWaiting.Swap(false) {
			r.EnsureIdentities(identity())
		}
	})
}

// SetIdentity makes id the author of future commits in dir (src/git.rs set_identity).
func SetIdentity(dir string, id Identity) error {
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	if _, err := platform.Run(dir, "config", "--local", "user.name", id.Name); err != nil {
		return err
	}
	_, err := platform.Run(dir, "config", "--local", "user.email", id.Email)
	return err
}

// HasIdentity: dir has both a repo-local author name and email.
func HasIdentity(dir string) bool {
	_, e1 := platform.Run(dir, "config", "--local", "user.name")
	_, e2 := platform.Run(dir, "config", "--local", "user.email")
	return e1 == nil && e2 == nil
}

// ClaimedPorts is every port a project owns or an in-flight create has reserved.
func (r *Registry) ClaimedPorts() map[int]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[int]bool{}
	for _, p := range r.projects {
		out[p.Port] = true
	}
	for port := range r.reservedPorts {
		out[port] = true
	}
	return out
}

func (r *Registry) List() []Info {
	r.mu.Lock()
	list := append([]Project(nil), r.projects...)
	r.mu.Unlock()
	out := []Info{}
	for _, p := range list {
		out = append(out, r.withRepo(p).Info())
	}
	return out
}

// Get is the project with Repo empty: it runs no git, since the preview proxy calls it on every
// request. Platform().Get and Info fill Repo.
func (r *Registry) Get(id string) (Project, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return Project{}, false
	}
	return r.projects[i], true
}

// Info is the API view of one project.
func (r *Registry) Info(id string) (Info, bool) {
	p, ok := r.Get(id)
	if !ok {
		return Info{}, false
	}
	return r.withRepo(p).Info(), true
}

// withRepo fills p.Repo from its origin (F1: the repo comes from git, not projects.json).
func (r *Registry) withRepo(p Project) Project {
	p.Repo, _ = originRepo(p.Dir, r.opts.GitURL)
	return p
}

// Platform is the live registry as the platform.Projects the other modules take.
func (r *Registry) Platform() platform.Projects { return platformView{r} }

type platformView struct{ r *Registry }

func (v platformView) Get(id string) (platform.Project, error) {
	p, ok := v.r.Get(id)
	if !ok {
		return platform.Project{}, noSuch(id)
	}
	repo, err := originRepo(p.Dir, v.r.opts.GitURL)
	return platform.Project{Dir: p.Dir, Repo: repo, RepoErr: err}, nil
}

func (v platformView) IDs() []string {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	ids := make([]string, 0, len(v.r.projects))
	for _, p := range v.r.projects {
		ids = append(ids, p.ID)
	}
	return ids
}

func (r *Registry) index(id string) int {
	for i, p := range r.projects {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func noSuch(id string) error { return platform.Enoent("no such project: " + id) }

// SetDevserver records the runtime status; it returns the previous status and port, and
// false when the project no longer exists.
func (r *Registry) SetDevserver(id string, status DevserverStatus) (DevserverStatus, int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return "", 0, false
	}
	prev, port := r.projects[i].Devserver, r.projects[i].Port
	r.projects[i].Devserver = status
	return prev, port, true
}

// mutate applies change to project id under the lock and persists, restoring it on failure.
func (r *Registry) mutate(id string, change func(p *Project)) (Project, error) {
	if err := r.checkWritable(); err != nil {
		return Project{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return Project{}, noSuch(id)
	}
	before := r.projects[i]
	change(&r.projects[i])
	if r.projects[i] == before {
		return before, nil
	}
	if err := r.persist(); err != nil {
		r.projects[i] = before
		return Project{}, err
	}
	return r.projects[i], nil
}

// SetPort points the project at a different dev-server port (persisted).
func (r *Registry) SetPort(id string, port int) error {
	_, err := r.mutate(id, func(p *Project) { p.Port = port })
	return err
}

// EnsureFreePort returns the project's port when it is bindable now and not shared, else
// allocates, persists and returns a fresh one.
func (r *Registry) EnsureFreePort(id string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return 0, noSuch(id)
	}
	port := r.projects[i].Port
	shared := false
	for j, p := range r.projects {
		shared = shared || (j != i && p.Port == port)
	}
	if !shared && port != 0 {
		if l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			l.Close()
			return port, nil
		}
	}
	if err := r.checkWritable(); err != nil {
		return 0, err
	}
	fresh, err := r.allocatePort()
	if err != nil {
		return 0, err
	}
	r.projects[i].Port = fresh
	if err := r.persist(); err != nil {
		r.projects[i].Port = port
		return 0, err
	}
	return fresh, nil
}

// Update renames and/or toggles auto-approve (PATCH /api/projects/{id}); persisted.
func (r *Registry) Update(id string, name *string, autoApprove *bool) (Info, error) {
	if err := r.checkWritable(); err != nil {
		return Info{}, err
	}
	var valid string
	if name != nil {
		var err error
		if valid, err = ValidateName(*name); err != nil {
			return Info{}, err
		}
	}
	p, err := r.mutate(id, func(p *Project) {
		if name != nil {
			p.Name = valid
		}
		if autoApprove != nil {
			p.AutoApprove = *autoApprove
		}
	})
	if err != nil {
		return Info{}, err
	}
	return r.withRepo(p).Info(), nil
}

// ProtectionHintDismissed is false for unknown ids.
func (r *Registry) ProtectionHintDismissed(id string) bool {
	p, ok := r.Get(id)
	return ok && p.ProtectionHintDismissed
}

// DismissProtectionHint hides the "protect main" hint for id from now on (persisted).
func (r *Registry) DismissProtectionHint(id string) error {
	_, err := r.mutate(id, func(p *Project) { p.ProtectionHintDismissed = true })
	return err
}

// Create makes a project from the template, authored as OrsoIdentity.
func (r *Registry) Create(name string) (Info, error) {
	return r.CreateFrom(name, Source{}, OrsoIdentity())
}

// CreateFrom creates a project from source; the id derives from Slugify(name).
func (r *Registry) CreateFrom(name string, source Source, identity Identity) (Info, error) {
	if err := r.checkWritable(); err != nil {
		return Info{}, err
	}
	name, err := ValidateName(name)
	if err != nil {
		return Info{}, err
	}
	slug := Slugify(name)
	if slug == "" {
		return Info{}, platform.BadReq("project name must contain at least one letter or digit")
	}
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return Info{}, platform.FromIO(err)
	}

	// Reserve id + port so concurrent creates never collide.
	r.mu.Lock()
	id := slug
	for n := 2; ; n++ {
		_, statErr := os.Lstat(filepath.Join(r.dir, id))
		if r.index(id) < 0 && !r.reservedIDs[id] && errors.Is(statErr, fs.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", slug, n)
	}
	port, err := r.allocatePort()
	if err != nil {
		r.mu.Unlock()
		return Info{}, err
	}
	r.reservedIDs[id] = true
	r.reservedPorts[port] = true
	r.mu.Unlock()

	dir := filepath.Join(r.dir, id)
	built := r.scaffold(dir, source, identity)

	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.reservedIDs, id)
	delete(r.reservedPorts, port)
	if built != nil {
		_ = os.RemoveAll(dir)
		return Info{}, built
	}
	p := Project{ID: id, Name: name, Dir: dir, Port: port, Devserver: Starting}
	r.projects = append(r.projects, p)
	if err := r.persist(); err != nil {
		r.projects = r.projects[:len(r.projects)-1]
		_ = os.RemoveAll(dir)
		return Info{}, err
	}
	return r.withRepo(p).Info(), nil
}

// Delete removes the project and its directory; the caller confirms. Staged: move the dir to
// .orso/trash (failure = nothing changed), persist without it (the commit point; on failure
// the dir is moved back), then best-effort cleanup of the trash and the project's state dir.
func (r *Registry) Delete(id string) error {
	if err := r.checkWritable(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return noSuch(id)
	}
	if r.projects[i].Local {
		return r.forget(i)
	}
	dir := r.projects[i].Dir
	if err := r.ensureInsideProjectsDir(dir); err != nil {
		return err
	}

	trash := filepath.Join(r.dir, StateDir, trashDir, id+"-"+uniqueSuffix())
	staged := false
	if _, err := os.Stat(dir); err == nil {
		if err := os.MkdirAll(filepath.Dir(trash), 0o755); err != nil {
			return platform.FromIO(err)
		}
		if err := os.Rename(dir, trash); err != nil {
			return platform.FromIO(err)
		}
		staged = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return platform.FromIO(err)
	}

	project := r.projects[i]
	r.projects = append(r.projects[:i:i], r.projects[i+1:]...)
	if err := r.persist(); err != nil {
		r.projects = append(r.projects[:i:i], append([]Project{project}, r.projects[i:]...)...)
		if staged {
			if re := os.Rename(trash, dir); re != nil {
				return platform.IOErr(fmt.Sprintf("delete failed (%v) and the project directory could not be restored (%v); its files are in %s", err, re, trash))
			}
		}
		return err
	}

	if staged {
		if err := os.RemoveAll(trash); err != nil {
			log.Printf("orso: deleted project %s but could not clean %s: %v", id, trash, err)
		}
	}
	r.dropState(project, false)
	return nil
}

// forget drops a Local project from the registry and its orso state, never its folder. r.mu held.
func (r *Registry) forget(i int) error {
	project := r.projects[i]
	r.projects = append(r.projects[:i:i], r.projects[i+1:]...)
	if err := r.persist(); err != nil {
		r.projects = append(r.projects[:i:i], append([]Project{project}, r.projects[i:]...)...)
		return err
	}
	r.dropState(project, true)
	return nil
}

// dropState best-effort removes a dropped project's daemon state and its combine worktrees
// (changes keeps them in StateDir/combine/{id}). A kept folder loses git's entries for those
// worktrees only: a bare prune would also forget the user's own worktrees that are offline.
func (r *Registry) dropState(p Project, keptDir bool) {
	combines := filepath.Join(r.dir, StateDir, "combine", p.ID)
	if keptDir {
		entries, _ := os.ReadDir(combines)
		for _, e := range entries {
			if _, err := platform.Run(p.Dir, "worktree", "remove", "--force", filepath.Join(combines, e.Name())); err != nil {
				log.Printf("orso: removed project %s but could not remove its combine %s: %v", p.ID, e.Name(), err)
			}
		}
	}
	for _, dir := range []string{filepath.Join(r.dir, StateDir, p.ID), combines} {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("orso: removed project %s but could not clean %s: %v", p.ID, dir, err)
		}
	}
}

// OpenLocal adds an existing git repository on this machine as a project, where it is. Opening
// a folder that is already a project returns that project, and created false.
func (r *Registry) OpenLocal(path string) (info Info, created bool, err error) {
	if err := r.checkWritable(); err != nil {
		return Info{}, false, err
	}
	dir, err := r.localDir(path)
	if err != nil {
		return Info{}, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.projects {
		if p.Dir == dir {
			return p.Info(), false, nil
		}
	}
	name := filepath.Base(dir)
	if len([]rune(name)) > MaxNameLen {
		name = string([]rune(name)[:MaxNameLen])
	}
	slug := Slugify(name)
	if slug == "" {
		slug = "project"
	}
	id := slug
	for n := 2; ; n++ {
		// The id names the project's state dir and must never match a folder a create would use.
		_, statErr := os.Lstat(filepath.Join(r.dir, id))
		if r.index(id) < 0 && !r.reservedIDs[id] && errors.Is(statErr, fs.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", slug, n)
	}
	port, err := r.allocatePort()
	if err != nil {
		return Info{}, false, err
	}
	p := Project{ID: id, Name: name, Dir: dir, Port: port, Devserver: Starting, Local: true}
	r.projects = append(r.projects, p)
	if err := r.persist(); err != nil {
		r.projects = r.projects[:len(r.projects)-1]
		return Info{}, false, err
	}
	return p.Info(), true, nil
}

// localDir checks a folder the user asked to open and returns its real path. It must be a git
// repository, and not the disk, the home folder, or anything holding or inside the projects
// dir: the assistant works anywhere in a project, and orso keeps its state there.
func (r *Registry) localDir(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", platform.BadReq("give the folder's full path")
	}
	dir, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", platform.BadReq("no such folder: " + path)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", platform.BadReq("not a folder: " + path)
	}
	refuse := platform.BadReq("orso can't open this folder as a project; choose the site's own folder")
	if filepath.Dir(dir) == dir {
		return "", refuse
	}
	if home, err := os.UserHomeDir(); err == nil {
		if h, err := filepath.EvalSymlinks(home); err == nil && h == dir {
			return "", refuse
		}
	}
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return "", platform.FromIO(err)
	}
	root, err := filepath.EvalSymlinks(r.dir)
	if err != nil {
		return "", platform.FromIO(err)
	}
	if within(dir, root) || within(root, dir) {
		return "", refuse
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return "", platform.BadReq("this folder isn't a git repository: open the folder that holds .git")
	}
	return dir, nil
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ensureInsideProjectsDir: defence in depth, the dir must be a direct, non-symlink child.
func (r *Registry) ensureInsideProjectsDir(dir string) error {
	meta, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return platform.FromIO(err)
	}
	if meta.Mode()&fs.ModeSymlink != 0 {
		return platform.Sandbox("refusing to delete a symlinked project dir")
	}
	root, err := filepath.EvalSymlinks(r.dir)
	if err != nil {
		return platform.FromIO(err)
	}
	canon, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return platform.FromIO(err)
	}
	if filepath.Dir(canon) != root {
		return platform.Sandbox("project dir is outside projects-dir")
	}
	return nil
}

func (r *Registry) scaffold(dir string, source Source, identity Identity) error {
	// Mkdir (not MkdirAll) fails if something raced us into existence.
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return platform.Conflict("project directory already exists")
		}
		return platform.FromIO(err)
	}
	if source.Repo == "" {
		id := cmp.Or(source.Template, DefaultTemplate)
		if err := r.downloadTemplate(id, dir); err != nil {
			return err
		}
		if err := ExtractSkills(r.opts.Assets, dir); err != nil {
			return platform.FromIO(err)
		}
		if r.opts.Install {
			if err := r.Install(dir); err != nil {
				return err
			}
		}
		if err := git(dir, nil, 0, "init", "-b", "main"); err != nil {
			return err
		}
		if err := SetIdentity(dir, identity); err != nil {
			return err
		}
		if err := git(dir, nil, 0, "add", "-A"); err != nil {
			return err
		}
		// platform.Run, so the commit is signed when the user's git config asks for it.
		_, err := platform.Run(dir, "commit", "-m", "Initial commit from "+id+" template")
		return err
	}
	// Into the (empty) directory just created.
	if err := git(dir, source.Env, cloneTimeout, "clone", "--", source.URL, "."); err != nil {
		return err
	}
	if err := SetIdentity(dir, identity); err != nil {
		return err
	}
	// Non-Node repos and repos with bad settings still open; their dev server reports crashed.
	// Without orso.yml nothing installs: the project opens to setup, and the dev server
	// installs with orso.yml's command once setup writes it.
	if r.opts.Install && r.opts.Settings != nil && r.opts.Settings.HasFile(dir) {
		if _, err := os.Stat(filepath.Join(r.opts.Settings.InstallDirLenient(dir), "package.json")); err == nil {
			if _, err := r.opts.Settings.Load(dir); err != nil {
				log.Printf("orso: skipping install for %s: %v", dir, err)
				return nil
			}
			return r.Install(dir)
		}
	}
	return nil
}

// Install runs the configured install command in the configured install dir, with the
// registry's install PATH when set.
func (r *Registry) Install(dir string) error {
	return install(dir, r.opts.Settings, r.getInstallPath(), r.opts.RecordDeps)
}

func install(dir string, settings Settings, path string, recordDeps func(string)) error {
	if settings == nil {
		return platform.BadReq("settings are not available to read the install command")
	}
	s, err := settings.Load(dir)
	if err != nil {
		return platform.BadReq(err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", s.Install)
	cmd.Dir = joinRel(dir, s.InstallDir)
	if path != "" {
		cmd.Env = append(os.Environ(), "PATH="+path)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return platform.IOErr(s.Install + " timed out")
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return platform.IOErr(fmt.Sprintf("failed to run %s: %v", s.Install, err))
		}
		return platform.IOErr(fmt.Sprintf("%s failed (%v): %s", s.Install, err, tail(stderr.String())))
	}
	if recordDeps != nil {
		recordDeps(dir)
	}
	return nil
}

// git runs git in dir with this module's config (identity comes from the repo), extra env
// and an optional timeout; failures are GIT_ERR.
func git(dir string, env []string, timeout time.Duration, args ...string) error {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd, err := platform.GitCommandContext(ctx, append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	if err != nil {
		return err
	}
	cmd.Dir = dir
	cmd.Env = append(cmd.Env, env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return platform.GitErr("git " + args[0] + " timed out")
		}
		if refused := platform.WorkflowRefused(stderr.String()); refused != nil {
			return refused
		}
		return platform.GitErr(fmt.Sprintf("git %s failed (%v): %s", args[0], err, tail(stderr.String())))
	}
	return nil
}

// tail is the last 400 chars of command output, for error messages.
func tail(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 400 {
		r = r[len(r)-400:]
	}
	return string(r)
}

// persist writes the registry atomically (tmp file + rename). Caller holds r.mu.
func (r *Registry) persist() error {
	list := []stored{}
	for _, p := range r.projects {
		s := stored{ID: p.ID, Name: p.Name, Port: p.Port, AutoApprove: p.AutoApprove, ProtectionHintDismissed: p.ProtectionHintDismissed}
		if p.Local {
			path := p.Dir
			s.Path = &path
		}
		list = append(list, s)
	}
	state := filepath.Join(r.dir, StateDir)
	if err := os.MkdirAll(state, 0o755); err != nil {
		return platform.FromIO(err)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return platform.IOErr("serialize registry: " + err.Error())
	}
	tmp := filepath.Join(state, registryFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return platform.FromIO(err)
	}
	return platform.FromIO(os.Rename(tmp, filepath.Join(state, registryFile)))
}

// loadStored reads the registry. Missing is empty; corrupt is moved aside to a unique
// projects.json.corrupt-<suffix> and treated as empty, or is an error if it can't be moved.
func loadStored(projectsDir string) ([]stored, error) {
	path := filepath.Join(projectsDir, StateDir, registryFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %v", path, err)
	}
	list, parse := parseStored(data)
	if parse == nil {
		return list, nil
	}
	backup := filepath.Join(filepath.Dir(path), registryFile+".corrupt-"+uniqueSuffix())
	if err := os.Rename(path, backup); err != nil {
		return nil, fmt.Errorf("project registry %s is corrupt (%v) and could not be moved aside (%v); refusing to overwrite it", path, parse, err)
	}
	log.Printf("orso: project registry %s is corrupt (%v); moved to %s. Starting with an empty registry", path, parse, backup)
	return nil, nil
}

func parseStored(data []byte) ([]stored, error) {
	var raw *[]storedIn
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("expected an array")
	}
	var out []stored
	for _, s := range *raw {
		if s.ID == nil || s.Name == nil || s.Port == nil {
			return nil, errors.New("missing field id, name or port")
		}
		out = append(out, stored{ID: *s.ID, Name: *s.Name, Port: int(*s.Port), AutoApprove: s.AutoApprove,
			ProtectionHintDismissed: s.ProtectionHintDismissed, Path: s.Path})
	}
	return out, nil
}

var suffixN atomic.Uint64

// uniqueSuffix names backups and trash entries.
func uniqueSuffix() string {
	return fmt.Sprintf("%d-%d-%d", time.Now().UnixNano(), os.Getpid(), suffixN.Add(1)-1)
}

// ValidateName trims and validates a user-supplied project name.
func ValidateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", platform.BadReq("project name is required")
	}
	if utf8.RuneCountInString(name) > MaxNameLen {
		return "", platform.BadReq(fmt.Sprintf("project name must be at most %d characters", MaxNameLen))
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", platform.BadReq("project name must not contain control characters")
	}
	return name, nil
}

// Slugify is a lowercase ASCII slug: runs of non-alphanumerics become one '-', 48 bytes max.
func Slugify(name string) string {
	var b strings.Builder
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			b.WriteRune(c)
		case c >= 'A' && c <= 'Z':
			b.WriteRune(c + 'a' - 'A')
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	out := b.String()
	if len(out) > maxSlugLen {
		out = out[:maxSlugLen]
	}
	return strings.TrimRight(out, "-")
}

// isValidID: ids we would ever generate, [a-z0-9-]+ with no leading '-'.
func isValidID(id string) bool {
	if id == "" || id[0] == '-' {
		return false
	}
	for _, b := range []byte(id) {
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-') {
			return false
		}
	}
	return true
}

// allocatePort asks the OS for an unused loopback port no project has claimed. Caller holds r.mu.
func (r *Registry) allocatePort() (int, error) {
	for range 32 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, platform.IOErr("could not allocate a port: " + err.Error())
		}
		port := l.Addr().(*net.TCPAddr).Port
		l.Close()
		taken := r.reservedPorts[port]
		for _, p := range r.projects {
			taken = taken || p.Port == port
		}
		if !taken {
			return port, nil
		}
	}
	return 0, platform.IOErr("could not allocate an unused port")
}
