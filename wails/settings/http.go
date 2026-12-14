package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/platform"
)

// Service serves /api/settings (src/settings/http/mod.rs).
type Service struct {
	Projects platform.Projects
	Content  ContentParser      // nil until wails/content is ported
	Events   *platform.EventBus // checkpoint.created after a save; nil skips it

	locks sync.Map // project root -> *sync.Mutex
}

// Register adds GET and PUT /api/settings to mux.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		project, err := platform.Query(r, "project")
		var doc *Doc
		if err == nil {
			doc, err = s.Read(project)
		}
		platform.Reply(w, http.StatusOK, doc, err)
	})
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var req SaveRequest
		var doc *Doc
		body, err := io.ReadAll(r.Body)
		if err == nil {
			err = json.Unmarshal(body, &req)
		}
		if err == nil && (req.Project == nil || req.Branch == nil) {
			err = errors.New("missing field `project` or `branch`")
		}
		if err != nil {
			err = platform.BadReq(fmt.Sprintf("expected JSON body {project, branch, hash?, settings}: %v", err))
		} else {
			doc, err = s.Save(req)
		}
		platform.Reply(w, http.StatusOK, doc, err)
	})
}

// Doc is the GET/PUT /api/settings reply.
type Doc struct {
	Exists   bool             `json:"exists"`
	File     string           `json:"file"`
	Source   string           `json:"source"` // as written, comments included; "" when missing
	Settings Object           `json:"settings"`
	Defaults *ProjectSettings `json:"defaults"`
	Hash     *string          `json:"hash,omitempty"`
	Branch   string           `json:"branch"`
	Errors   FieldErrors      `json:"errors"`
	SiteRoot string           `json:"siteRoot"` // the validated root, "." when missing or invalid
}

// SaveRequest is the PUT /api/settings body.
type SaveRequest struct {
	Project *string `json:"project"`
	Branch  *string `json:"branch"`
	Hash    *string `json:"hash"`
	// Settings as a value, written in the file's format.
	Settings json.RawMessage `json:"settings"`
	// Source is the file's new text, written as is once it validates; it replaces Settings so
	// comments and layout survive.
	Source *string `json:"source"`
	// File to save as; omitted means the current file. orso.yml on an orso.json project
	// converts it in one checkpoint.
	File *string `json:"file"`
}

func (s *Service) root(project string) (string, error) {
	p, err := s.Projects.Get(project)
	return p.Dir, err
}

// Read is GET /api/settings: the settings file, its parse and its field errors.
func (s *Service) Read(project string) (*Doc, error) {
	root, err := s.root(project)
	if err != nil {
		return nil, err
	}
	file := SettingsFile(root)
	path, err := resolve(root, file)
	if err != nil {
		return nil, err
	}
	doc := &Doc{File: file, Settings: Object{}, Defaults: Defaults(), Branch: platform.CurrentBranch(root), Errors: FieldErrors{}, SiteRoot: "."}
	if _, err := os.Lstat(path); err != nil {
		return doc, nil
	}
	source, err := readCurrent(path)
	if err != nil {
		return nil, err
	}
	doc.Exists, doc.Source = true, source
	h := hash(source)
	doc.Hash = &h
	v, err := ParseSource(file, source)
	obj, isObj := v.(Object)
	switch {
	case err != nil:
		doc.Errors["_file"] = err.Error()
	case !isObj:
		doc.Errors["_file"] = notAMap
	default:
		doc.Settings = obj
		valid, errs := Validate(root, obj, s.Content)
		if valid != nil {
			doc.SiteRoot = valid.Root
		}
		for k, m := range errs {
			doc.Errors[k] = m
		}
		for k, m := range PublishErrors(obj) {
			doc.Errors[k] = m
		}
	}
	return doc, nil
}

// Save is PUT /api/settings: validate, write, and checkpoint the settings file on the open change.
func (s *Service) Save(req SaveRequest) (*Doc, error) {
	root, err := s.root(*req.Project)
	if err != nil {
		return nil, err
	}
	lock, _ := s.locks.LoadOrStore(root, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if err := requireContentChange(root, *req.Branch); err != nil {
		return nil, err
	}
	current := SettingsFile(root)
	file := current
	if req.File != nil && *req.File != current {
		if *req.File != SettingsYAML || current != SettingsJSON {
			return nil, platform.BadReq(fmt.Sprintf("settings can't be saved as %s: this project uses %s", *req.File, current))
		}
		file = SettingsYAML
	}
	converting := file != current

	// Raw text is parsed in the file's format; it must hold a map of settings.
	var settings Object
	if req.Source != nil {
		v, err := ParseSource(file, *req.Source)
		if err != nil {
			return nil, invalidFile(file, err.Error())
		}
		obj, ok := v.(Object)
		if !ok {
			return nil, invalidFile(file, notAMap)
		}
		settings = obj
	} else if len(req.Settings) > 0 {
		v, err := parseJSON(string(req.Settings))
		obj, ok := v.(Object)
		if err != nil || !ok {
			return nil, platform.BadReq("expected JSON body {project, branch, hash?, settings}: settings must be a map")
		}
		settings = obj
	}
	// Empty-string known fields mean "unset": drop them before validating and writing.
	cleaned := Object{}
	for _, m := range settings {
		switch m.Key {
		case "root", "installDir", "install", "dev", "mergeMethod":
			if m.Value == "" {
				continue
			}
		}
		cleaned = append(cleaned, m)
	}
	_, errs := Validate(root, cleaned, s.Content)
	if errs == nil {
		errs = FieldErrors{}
	}
	for k, m := range PublishErrors(cleaned) {
		errs[k] = m
	}
	if len(errs) > 0 {
		keys := make([]string, 0, len(errs))
		for k := range errs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		details := make([]any, len(keys))
		for i, k := range keys {
			details[i] = map[string]any{"path": []string{k}, "message": errs[k]}
		}
		return nil, platform.BadReq(Describe(root, errs)).WithReason("invalid_settings").WithDetails(details)
	}
	var source string
	switch {
	case req.Source != nil && len(*req.Source) > 0 && (*req.Source)[len(*req.Source)-1] == '\n':
		source = *req.Source
	case req.Source != nil:
		source = *req.Source + "\n"
	default:
		if source, err = RenderSource(file, cleaned); err != nil {
			return nil, platform.BadReq(err.Error())
		}
	}

	path, err := resolve(root, file)
	if err != nil {
		return nil, err
	}
	currentPath, err := resolve(root, current)
	if err != nil {
		return nil, err
	}
	var old *string
	mode := fs.FileMode(0o644)
	meta, statErr := os.Lstat(currentPath)
	switch {
	case statErr != nil && req.Hash == nil:
	case statErr == nil && req.Hash != nil && meta.Mode().IsRegular():
		text, err := readCurrent(currentPath)
		if err != nil {
			return nil, err
		}
		if hash(text) != *req.Hash {
			return nil, stale()
		}
		// Unlike DESIGN.md, an unparseable file may be repaired: the matching hash proves the
		// writer saw its current bytes.
		old, mode = &text, meta.Mode().Perm()
	default:
		return nil, stale()
	}
	if _, err := os.Lstat(path); converting && err == nil {
		return nil, stale()
	}
	if err := writeAtomic(path, []byte(source), mode); err != nil {
		return nil, err
	}
	// The journal undoes the writes, newest first, when the checkpoint fails.
	var undo []func() error
	fail := func(cause error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			if err := undo[i](); err != nil {
				return platform.IOErr(fmt.Sprintf("%s; rollback failed, check these paths: %s: %v", cause.Error(), path, err))
			}
		}
		return cause
	}
	restore := func(p, text string) func() error {
		return func() error { return writeAtomic(p, []byte(text), mode) }
	}
	remove := func() error { return os.Remove(path) }
	summary, paths := "Updated project settings", []string{file}
	if converting {
		undo = append(undo, remove)
		if old != nil {
			if err := os.Remove(currentPath); err != nil {
				return nil, fail(platform.FromIO(err))
			}
			undo = append(undo, restore(currentPath, *old))
		}
		summary, paths = "Moved project settings to orso.yml", []string{file, current}
	} else if old != nil {
		undo = append(undo, restore(path, *old))
	} else {
		undo = append(undo, remove)
	}
	before, _ := platform.Run(root, "rev-parse", "-q", "--verify", "HEAD")
	if err := platform.CheckpointPaths(root, summary, paths); err != nil {
		return nil, fail(err)
	}
	s.emitCheckpoint(root, *req.Project, before)
	return s.Read(*req.Project)
}

// emitCheckpoint announces the save's commit (when HEAD moved off before) so History refreshes.
func (s *Service) emitCheckpoint(root, project, before string) {
	if s.Events == nil {
		return
	}
	out, err := platform.Run(root, "log", "-1", "--format=%H%x00%s%x00%an%x00%at%x00%ae")
	parts := strings.SplitN(strings.TrimSpace(out), "\x00", 5)
	if err != nil || len(parts) < 5 || parts[0] == strings.TrimSpace(before) {
		return
	}
	ts, _ := strconv.ParseInt(parts[3], 10, 64)
	s.Events.Emit("checkpoint.created", map[string]any{"projectId": project, "sha": parts[0],
		"summary": strings.TrimPrefix(parts[1], "checkpoint: "), "author": parts[2], "ts": ts,
		"avatarUrl": githubAvatar(parts[4])})
}

// githubAvatar is the avatar for GitHub's {id}+{login}@users.noreply.github.com address
// (git.rs github_avatar). shortcut: copied from wails/checkpoints; move to platform with git.rs.
func githubAvatar(email string) *string {
	local, ok := strings.CutSuffix(strings.TrimSpace(email), "@users.noreply.github.com")
	id, login, cut := strings.Cut(local, "+")
	if !ok || !cut || id == "" || login == "" || strings.Trim(id, "0123456789") != "" {
		return nil
	}
	url := "https://avatars.githubusercontent.com/u/" + id + "?v=4"
	return &url
}

func invalidFile(file, message string) error {
	return platform.BadReq(file + ": " + message).WithReason("invalid_settings").
		WithDetails([]any{map[string]any{"path": []string{}, "message": message}})
}

// The helpers below copy wails/design's ports of src/content/mutation.rs and catalog.rs.
// shortcut: duplicated per package; move them to wails/platform once a content port owns them.

const maxFileBytes = 5 * 1024 * 1024

func hash(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

// resolve finds name under the canonical root, refusing a symlink or non-regular file.
func resolve(root, name string) (string, error) {
	canon, err := canonical(root)
	if err != nil {
		return "", platform.FromIO(err)
	}
	target := filepath.Join(canon, name)
	meta, err := os.Lstat(target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", platform.FromIO(err)
	case meta.Mode()&fs.ModeSymlink != 0:
		return "", unsafePath("content paths cannot pass through symlinks")
	case !meta.Mode().IsRegular():
		return "", unsafePath("content entry is not a regular file")
	}
	return target, nil
}

func readCurrent(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", platform.FromIO(err)
	}
	if len(b) > maxFileBytes {
		return "", platform.BadReq("content entry is too large")
	}
	if !utf8.Valid(b) {
		return "", platform.BadReq("content entry is not UTF-8")
	}
	return string(b), nil
}

var tmpCounter struct {
	sync.Mutex
	n int
}

// writeAtomic writes through a same-directory temporary file and an atomic rename.
func writeAtomic(target string, data []byte, mode fs.FileMode) error {
	tmpCounter.Lock()
	n := tmpCounter.n
	tmpCounter.n++
	tmpCounter.Unlock()
	tmp := filepath.Join(filepath.Dir(target), fmt.Sprintf(".%s.%d-%d.orso-tmp", filepath.Base(target), os.Getpid(), n))
	err := func() error {
		f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := f.Write(data); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
		return os.Rename(tmp, target)
	}()
	if err != nil {
		_ = os.Remove(tmp)
		return platform.FromIO(err)
	}
	return nil
}

// requireContentChange: edits need an active change, and it must be the branch the editor opened.
func requireContentChange(root, opened string) error {
	active, err := changes.Active(root)
	if err != nil {
		return err
	}
	if active == nil {
		return platform.ChangeRequired("Start a change first — the live site can't be edited directly")
	}
	if active.Branch != opened {
		return platform.Conflict(fmt.Sprintf("The project is now on %s; the entry was opened on %s", active.Branch, opened)).WithReason("branch_changed")
	}
	return nil
}

func unsafePath(m string) error { return platform.Sandbox(m).WithReason("unsafe_path") }

func stale() error {
	return platform.Conflict("The entry changed since it was opened; reload to compare").WithReason("stale_content")
}
