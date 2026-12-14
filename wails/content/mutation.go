package content

// Safe structured content create/update (src/content/mutation.rs); rename/delete live in
// lifecycle.go.
//
// Under a per-project lock: require an active change on the opened branch, check the hash,
// resolve only catalog-declared paths without following symlinks, validate the complete
// candidate (locally for settings-backed collections, else through the preview's /__orso
// endpoint), write through a same-directory temporary file and rename, then checkpoint only
// the entry path plus any images attached through `images`.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/platform"
)

// PreviewSaveReason is why manifest-backed collections can't be saved without the preview.
const PreviewSaveReason = "Preview is not running; start the preview to save content"

type saveRequest struct {
	project, collection, branch string
	create                      bool
	slug                        string
	folder                      *string
	id, hash                    string
	fields                      *Obj
	items                       []any
	hasItems                    bool
	body                        *string
	unset                       []string
	images                      []Upload
	locale                      *string
	message                     *string
}

// SavedEntry is a saved entry and, for each attached image, where it was placed.
type SavedEntry struct {
	*Entry
	Images map[string]SavedImage `json:"images,omitempty"`
}

func unsafePath(m string) error  { return platform.Sandbox(m).WithReason("unsafe_path") }
func invalidSlug(m string) error { return platform.BadReq(m).WithReason("invalid_slug") }
func stale() error {
	return platform.Conflict("The entry changed since it was opened; reload to compare").WithReason("stale_content")
}
func protected(m string) error { return platform.BadReq(m).WithReason("protected_entry") }
func duplicateSlug(c *Collection, id string) error {
	return platform.Conflict(c.Name + " already has an entry named " + id).WithReason("duplicate_slug")
}

var contentLocks sync.Map // project root -> *sync.Mutex, like src/content/mutation.rs lock_for

// lockContent takes the project's content lock (not platform.Lock: CheckpointPaths takes that
// one, and Go mutexes don't nest).
func lockContent(root string) func() {
	l, _ := contentLocks.LoadOrStore(root, &sync.Mutex{})
	l.(*sync.Mutex).Lock()
	return l.(*sync.Mutex).Unlock
}

// requireContentChange: content edits need an active change, and it must be the branch the
// editor opened. Returns that branch.
func requireContentChange(root, opened string) (string, error) {
	active, err := changes.Active(root)
	if err != nil {
		return "", err
	}
	if active == nil {
		return "", platform.ChangeRequired("Start a change first — the live site can't be edited directly")
	}
	if active.Branch != opened {
		return "", platform.Conflict(fmt.Sprintf("The project is now on %s; the entry was opened on %s", active.Branch, opened)).WithReason("branch_changed")
	}
	return active.Branch, nil
}

func editableIn(collections []*Collection, name string) (*Collection, error) {
	unsupported := func(m string) error { return platform.BadReq(m).WithReason("unsupported_collection") }
	for _, c := range collections {
		if c.Name != name {
			continue
		}
		if !c.Editable || !supported(c) {
			if c.Reason != nil {
				return nil, unsupported(*c.Reason)
			}
			return nil, unsupported("collection is read-only")
		}
		return c, nil
	}
	return nil, unsupported("no such content collection: " + name)
}

func validateSlug(slug string) error {
	if !validSlug(slug) {
		return invalidSlug("Slugs use lowercase letters, digits, and single hyphens")
	}
	return nil
}

func validSlug(slug string) bool {
	if slug == "" || len(slug) > 100 {
		return false
	}
	for _, part := range strings.Split(slug, "-") {
		if part == "" {
			return false
		}
		for _, b := range []byte(part) {
			if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9') {
				return false
			}
		}
	}
	return true
}

func validRelID(id string, subfolders bool) bool {
	if id == "" || len(id) > 200 || strings.ContainsAny(id, "\\\x00") {
		return false
	}
	if !subfolders {
		return validSlug(id)
	}
	if strings.HasPrefix(id, "/") || strings.HasSuffix(id, "/") {
		return false
	}
	for _, p := range strings.Split(id, "/") {
		if !validSlug(p) {
			return false
		}
	}
	return true
}

func validateID(id string) error {
	if id == "" || strings.HasPrefix(id, ".") || strings.ContainsAny(id, "/\\\x00") {
		return invalidSlug("invalid entry id")
	}
	return nil
}

// createFolder: a folder inside the collection to create in: plain names, no dot-files, ..,
// backslashes, wildcards or ~ (Windows short names such as GIT~1).
func createFolder(c *Collection, folder *string) (string, error) {
	if folder == nil || *folder == "" {
		return "", nil
	}
	plain := len(*folder) <= 200
	for _, part := range strings.Split(*folder, "/") {
		plain = plain && part != "" && !strings.HasPrefix(part, ".") && !strings.HasSuffix(part, ".") &&
			!strings.ContainsAny(part, "\\\x00:*?\"<>|~")
		for _, r := range part {
			plain = plain && !(r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0))
		}
	}
	if !plain {
		return "", invalidSlug("invalid folder")
	}
	if !c.Subfolders {
		return "", invalidSlug("This collection has no folders; turn on subfolders")
	}
	return *folder, nil
}

func inFolder(folder, name string) string {
	if folder == "" {
		return name
	}
	return folder + "/" + name
}

func (c *Collection) primaryKey() *string {
	if s, ok := asStr(c.View.V("primary")); ok {
		return &s
	}
	return nil
}

func entryIDForCreate(c *Collection, slug string, folder *string, fields *Obj) (string, error) {
	dir, err := createFolder(c, folder)
	if err != nil {
		return "", err
	}
	if c.Filename != nil {
		spec, err := filenameSpecOf(c.Filename)
		if err != nil {
			return "", platform.BadReq(err.Error())
		}
		// A leading / names the entry from the collection's root, whichever folder it came from.
		if strings.HasPrefix(spec.template, "/") {
			dir = ""
		}
		if spec.field == filenameHidden {
			// Only the slug's last name stands in for {primary}, should a caller send the folder too.
			fallback := slug[strings.LastIndex(slug, "/")+1:]
			id := filenameID(spec.template, patternExtension(c.pattern()), c.primaryKey(), fallback, fields, time.Now())
			if strings.Contains(id, "/") && !c.Subfolders {
				return "", invalidSlug("The filename template uses folders; turn on subfolders")
			}
			if !validRelID(id, c.Subfolders) {
				return "", invalidSlug("The filename template did not produce a usable name")
			}
			return inFolder(dir, id), nil
		}
	}
	if c.Subfolders {
		if !validRelID(slug, true) {
			return "", invalidSlug("Slugs use lowercase letters, digits, and single hyphens")
		}
		return inFolder(dir, slug), nil
	}
	if err := validateSlug(slug); err != nil {
		return "", err
	}
	return slug, nil
}

func patternExtension(pattern string) string {
	body := strings.TrimPrefix(pattern, "**/")
	if ext, ok := strings.CutPrefix(body, "*"); ok && strings.HasPrefix(ext, ".") {
		return ext
	}
	return ""
}

// entryPath: the project-relative path of id under the collection's declared loader.
func entryPath(c *Collection, id string) (string, error) {
	base, pattern := c.base(), c.pattern()
	ext := patternExtension(pattern)
	if strings.Contains(id, "/") && !c.Subfolders && !strings.HasPrefix(pattern, "**/") {
		return "", unsafePath("content path escapes the collection")
	}
	for _, part := range strings.Split(id, "/") {
		if part == "" || part == "." || part == ".." {
			return "", unsafePath("content path escapes the collection")
		}
	}
	var name string
	switch {
	case ext != "":
		name = id + ext
	case strings.TrimSuffix(path.Base(pattern), path.Ext(pattern)) == id:
		name = pattern
	default:
		return "", platform.Enoent("no such content entry")
	}
	if strings.HasPrefix(base, "/") {
		return "", unsafePath("content path escapes the project")
	}
	var parts []string
	for _, p := range strings.Split(base+"/"+name, "/") {
		switch p {
		case "", ".":
		case "..":
			return "", unsafePath("content path escapes the project")
		default:
			parts = append(parts, p)
		}
	}
	for _, p := range parts {
		if isVCS(p) {
			return "", unsafePath("content path enters version-control metadata")
		}
	}
	return strings.Join(parts, "/"), nil
}

// leafKind is what the final component of a resolved path must be when it exists.
type leafKind int

const (
	leafFile leafKind = iota
	leafDir
)

// resolveEntry resolves rel as a file; see resolveAs.
func resolveEntry(root, rel string) (string, error) { return resolveAs(root, rel, leafFile) }

// resolveAs finds rel under the canonical root, refusing any symlink or non-directory parent
// and a final component that is a symlink or not the expected kind. Missing components are
// fine; "" is the root itself.
func resolveAs(root, rel string, leaf leafKind) (string, error) {
	target, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", platform.FromIO(err)
	}
	if target, err = filepath.Abs(target); err != nil {
		return "", platform.FromIO(err)
	}
	if rel == "" {
		return target, nil
	}
	parts := strings.Split(strings.TrimSuffix(rel, "/"), "/")
	for i, part := range parts {
		if part == "" && i == 0 {
			return "", unsafePath("content path escapes the project")
		}
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", unsafePath("content path escapes the project")
		}
		target = filepath.Join(target, part)
		meta, err := os.Lstat(target)
		last := i == len(parts)-1
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return "", platform.FromIO(err)
		case meta.Mode()&fs.ModeSymlink != 0:
			return "", unsafePath("content paths cannot pass through symlinks")
		case !last && !meta.IsDir():
			return "", unsafePath("content parent is not a directory")
		case last && leaf == leafFile && !meta.Mode().IsRegular():
			return "", unsafePath("content entry is not a regular file")
		case last && leaf == leafDir && !meta.IsDir():
			return "", unsafePath("content asset path is not a directory")
		}
	}
	return target, nil
}

// createDirs makes the missing directories of relDir one level at a time, re-checking each for
// symlinks. Directories it made are appended to created, outermost first, even on failure.
func createDirs(root, relDir string, created *[]string) (string, error) {
	target, err := resolveAs(root, relDir, leafDir)
	if err != nil {
		return "", err
	}
	canon, _ := resolveAs(root, "", leafDir)
	inside, _ := within(canon, target)
	dir := canon
	if inside != "" {
		for _, part := range strings.Split(inside, "/") {
			dir = filepath.Join(dir, part)
			if err := os.Mkdir(dir, 0o755); err == nil {
				*created = append(*created, dir)
			} else if !errors.Is(err, fs.ErrExist) {
				return "", platform.FromIO(err)
			}
		}
	}
	// Containment after creation: the directory's real path must be the lexical one.
	if real, err := filepath.EvalSymlinks(target); err != nil || real != target {
		if err != nil {
			return "", platform.FromIO(err)
		}
		return "", unsafePath("content parent escapes the project")
	}
	return resolveAs(root, relDir, leafDir)
}

// createParents makes the missing parents of the file at rel; see createDirs.
func createParents(root, rel string, created *[]string) (string, error) {
	parent := path.Dir(rel)
	if parent == "." {
		parent = ""
	}
	if _, err := createDirs(root, parent, created); err != nil {
		return "", err
	}
	return resolveEntry(root, rel)
}

func readCurrent(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", platform.FromIO(err)
	}
	if len(b) > maxFileBytes {
		return "", platform.BadReq("content entry is too large")
	}
	if !utf8Valid(b) {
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
	tmp := filepath.Join(filepath.Dir(target), fmt.Sprintf(".%s.%d-%d%s", filepath.Base(target), os.Getpid(), n, tempSuffix))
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

func (c *Collection) render(fields any, body string) (string, error) {
	s, err := renderDocument(c.Kind, c.Format, c.delimiters, fields, body)
	if err != nil {
		return "", platform.BadReq(err.Error())
	}
	return s, nil
}

// validateMerged: the schema checks, plus every language of a required localized field when
// the collection stores translations in fields.
func validateMerged(c *Collection, merged *Obj) error {
	issues := fieldIssues(c.Fields, merged)
	if c.I18n != nil && c.I18n.Scheme == schemeFields {
		issues = append(issues, localizedRequiredIssues(c.Fields, merged, c.I18n.Locales)...)
	}
	return refuse(issues)
}

func fileMode(p string) (fs.FileMode, error) { return modeOf(p) }

// saveLocal merges, validates and renders a settings-backed save without /__orso. old is nil
// on create.
func saveLocal(c *Collection, target string, req *saveRequest, created, merge bool) (old *string, mode fs.FileMode, source string, err error) {
	mode = 0o644
	body := ""
	if req.body != nil {
		body = *req.body
	}
	current := func() error {
		text, err := readCurrent(target)
		if err != nil {
			return err
		}
		if mode, err = fileMode(target); err != nil {
			return err
		}
		old = &text
		return nil
	}
	if c.List {
		if !req.hasItems {
			return nil, 0, "", platform.BadReq("this file is a list of entries").WithReason("invalid_schema")
		}
		if !merge {
			for _, item := range req.items {
				retainSchema(c.Fields, item)
			}
		}
		// Each problem's path starts with the item's index, so the editor shows it on that item.
		issues := []any{}
		for i, item := range req.items {
			m := asObj(item)
			if m == nil {
				e := platform.BadReq("each list item must be an object").WithReason("invalid_schema")
				e.Status = http.StatusUnprocessableEntity
				return nil, 0, "", e
			}
			for _, issue := range fieldIssues(c.Fields, m) {
				issues = append(issues, prefixPath(issue, i))
			}
			if c.I18n != nil && c.I18n.Scheme == schemeFields {
				for _, issue := range localizedRequiredIssues(c.Fields, m, c.I18n.Locales) {
					issues = append(issues, prefixPath(issue, i))
				}
			}
		}
		if err := refuse(issues); err != nil {
			return nil, 0, "", err
		}
		if source, err = c.render(req.items, body); err != nil {
			return nil, 0, "", err
		}
		if !created {
			err = current()
		}
		return old, mode, source, err
	}
	merged := NewObj()
	parsedBody := ""
	if !created {
		if err := current(); err != nil {
			return nil, 0, "", err
		}
		fields, b := c.parse(*old)
		if o := asObj(fields); o != nil {
			merged = o
		}
		parsedBody = b
	}
	for _, k := range req.fields.Keys() {
		merged.Set(k, req.fields.V(k))
	}
	for _, k := range req.unset {
		merged.Delete(k)
	}
	if !merge {
		retainSchema(c.Fields, merged)
	}
	if err := validateMerged(c, merged); err != nil {
		return nil, 0, "", err
	}
	next := body
	switch {
	case documentKind(c.Kind):
		next = ""
	case req.body == nil && !created:
		next = parsedBody
	}
	source, err = c.render(merged, next)
	return old, mode, source, err
}

// patchLocal merges field/body patches into source for settings-backed collections. Empty
// fields and no body keep the original bytes so formatting is preserved.
func patchLocal(c *Collection, source string, fields *Obj, body *string) (string, error) {
	if fields.Len() == 0 && body == nil {
		return source, nil
	}
	parsed, parsedBody := c.parse(source)
	merged := NewObj()
	if o := asObj(parsed); o != nil {
		merged = o
	}
	for _, k := range fields.Keys() {
		merged.Set(k, fields.V(k))
	}
	if err := validateMerged(c, merged); err != nil {
		return "", err
	}
	next := parsedBody
	if documentKind(c.Kind) {
		next = ""
	} else if body != nil {
		next = *body
	}
	return c.render(merged, next)
}

// untranslatedRel: the entry's path relative to its collection folder (about.md).
func untranslatedRel(c *Collection, id string) string {
	pattern := c.pattern()
	if ext := patternExtension(pattern); ext != "" {
		return id + ext
	}
	return pattern
}

// defaultEntryPath: entryPath, or in a translated collection the default language's file.
func defaultEntryPath(c *Collection, id string) (string, error) {
	rel, err := entryPath(c, id)
	if err != nil || c.I18n == nil {
		return rel, err
	}
	return localePath(c, untranslatedRel(c, id), c.I18n.Default)
}

// refuseTranslationName refuses a new entry name that would read as a translation of another
// entry in a translated collection, like news-fr with - before suffixed codes.
func refuseTranslationName(c *Collection, id string) error {
	if c.I18n != nil && c.I18n.reserved(c.base(), untranslatedRel(c, id)) {
		return invalidSlug(id + " reads as a translation of another entry; choose another name")
	}
	return nil
}

// translatedRel: in a translated collection, the file of locale (default when nil) for id,
// plus the entry's untranslated path and the language.
func translatedRel(c *Collection, id, rel string, created bool, locale *string) (string, *[2]string, error) {
	if c.I18n == nil {
		if locale != nil {
			return "", nil, platform.BadReq(c.Name + " is not translated")
		}
		return rel, nil, nil
	}
	entryRel := untranslatedRel(c, id)
	if created {
		if locale != nil && *locale != c.I18n.Default {
			return "", nil, platform.BadReq("Create the entry in the default language, then add its translations")
		}
		if err := refuseTranslationName(c, id); err != nil {
			return "", nil, err
		}
	}
	l := c.I18n.Default
	if locale != nil {
		l = *locale
	}
	p, err := localePath(c, entryRel, l)
	if err != nil {
		return "", nil, err
	}
	return p, &[2]string{entryRel, l}, nil
}

// endpoint: the project's running /__orso endpoint, nil when the preview isn't running.
func (h handlers) endpoint(project string) (*Endpoint, error) {
	if h.deps.Previews == nil {
		return nil, nil
	}
	return h.deps.Previews.ContentEndpoint(project)
}

// saveEntry creates or updates an entry on the active change.
func (h handlers) saveEntry(req *saveRequest) (*SavedEntry, error) {
	p, err := h.projects.Get(req.project)
	if err != nil {
		return nil, err
	}
	root := p.Dir
	unlock := lockContent(root)
	defer unlock()
	cleanupOrphans(root)
	branch, err := requireContentChange(root, req.branch)
	if err != nil {
		return nil, err
	}
	collections, err := ListCollections(root)
	if err != nil {
		return nil, err
	}
	c, err := editableIn(collections, req.collection)
	if err != nil {
		return nil, err
	}
	if req.body != nil && documentKind(c.Kind) && *req.body != "" {
		return nil, platform.BadReq(strings.ToUpper(c.Kind) + " entries have no body")
	}
	var id string
	created := req.create
	if created {
		if c.Singleton != nil {
			return nil, protected(c.Name + " is update-only")
		}
		if c.Operations != nil && !c.Operations.Create {
			return nil, protected(c.Name + " does not allow creating entries")
		}
		// A list file has no top-level fields; its first item names it.
		naming := req.fields
		if len(req.items) > 0 {
			if first := asObj(req.items[0]); first != nil {
				naming = first
			}
		}
		if id, err = entryIDForCreate(c, req.slug, req.folder, naming); err != nil {
			return nil, err
		}
	} else {
		id = req.id
		if c.Subfolders {
			bad := id == "" || strings.ContainsAny(id, "\\\x00")
			for _, part := range strings.Split(id, "/") {
				bad = bad || part == "" || strings.HasPrefix(part, ".")
			}
			if !validRelID(id, true) && bad {
				return nil, invalidSlug("invalid entry id")
			}
		} else if err := validateID(id); err != nil {
			return nil, err
		}
	}
	rel, err := entryPath(c, id)
	if err != nil {
		return nil, err
	}
	rel, translation, err := translatedRel(c, id, rel, created, req.locale)
	if err != nil {
		return nil, err
	}
	finish := func(e *Entry) *Entry {
		if translation != nil {
			return withTranslations(root, c, translation[0], translation[1], e)
		}
		return e
	}
	target, err := resolveEntry(root, rel)
	if err != nil {
		return nil, err
	}
	if created && exists(target) {
		return nil, duplicateSlug(c, id)
	}
	// Validate and stage attached images, turning their tokens into relative paths.
	fields := req.fields
	body := req.body
	prep, err := prepareImages(root, c.Name, id, rel, req.images, fields, body)
	if err != nil {
		return nil, err
	}
	defer prep.release()

	var old *string
	var mode fs.FileMode
	var source string
	if c.fromSettings {
		if !created {
			current, err := readCurrent(target)
			if err != nil {
				return nil, err
			}
			if hashOf(current) != req.hash {
				return nil, stale()
			}
		}
		merge := true
		if s, err := loadSettings(root); err == nil {
			merge = s.contentMerge
		}
		if old, mode, source, err = saveLocal(c, target, req, created, merge); err != nil {
			return nil, err
		}
		if !created && old != nil && *old == source {
			return &SavedEntry{Entry: finish(c.entry(id, rel, source, branch))}, nil
		}
	} else {
		ep, err := h.endpoint(req.project)
		if err != nil {
			return nil, err
		}
		if ep == nil {
			return nil, devserverErr(PreviewSaveReason)
		}
		if created {
			initialFields := fields.Clone()
			for _, k := range req.unset {
				initialFields.Delete(k)
			}
			b := ""
			if body != nil {
				b = *body
			}
			initial, err := renderDocument(c.Kind, nil, nil, initialFields, b)
			if err != nil {
				return nil, platform.BadReq(err.Error())
			}
			if source, err = integrationPatch(ep, c.Name, initial, NewObj(), nil, nil); err != nil {
				return nil, err
			}
			mode = 0o644
		} else {
			current, err := readCurrent(target)
			if err != nil {
				return nil, err
			}
			if hashOf(current) != req.hash {
				return nil, stale()
			}
			if mode, err = fileMode(target); err != nil {
				return nil, err
			}
			b := body
			if documentKind(c.Kind) {
				b = nil
			}
			if source, err = integrationPatch(ep, c.Name, current, fields, req.unset, b); err != nil {
				return nil, err
			}
			if source == current {
				return &SavedEntry{Entry: finish(c.entry(id, rel, current, branch))}, nil
			}
			old = &current
		}
	}

	// Every reference in the saved entry must name an existing entry of its target, and a
	// save that changes a read-only field from its value in the file on disk is refused.
	saved, _ := c.parse(source)
	if old != nil {
		before, _ := c.parse(*old)
		schema := c.Fields
		if c.List {
			schema = obj("type", "array", "items", c.Fields)
		}
		if err := checkReadonly(schema, before, saved); err != nil {
			return nil, err
		}
	}
	if err := checkReferences(root, c, id, saved); err != nil {
		return nil, err
	}

	// Re-verify immediately before mutating: the endpoint ran outside git's view.
	if _, err := requireContentChange(root, req.branch); err != nil {
		return nil, err
	}
	if t, err := resolveEntry(root, rel); err != nil {
		return nil, err
	} else if created && exists(t) {
		return nil, duplicateSlug(c, id)
	} else if !created {
		now, err := readCurrent(t)
		if err != nil {
			return nil, err
		}
		if now != *old {
			return nil, stale()
		}
	}

	// Apply under an undo journal so a failed write or checkpoint leaves no partial update.
	j := &journal{}
	var assets []string
	applied := func() error {
		if prep != nil {
			if assets, err = prep.place(root, j); err != nil {
				return err
			}
		}
		var target string
		if created {
			var dirs []string
			target, err = createParents(root, rel, &dirs)
			for _, d := range dirs {
				j.push(undo{kind: undoRemoveDir, path: d})
			}
		} else {
			target, err = resolveEntry(root, rel)
		}
		if err != nil {
			return err
		}
		if err := writeAtomic(target, []byte(source), mode); err != nil {
			return err
		}
		if old != nil {
			j.push(undo{kind: undoWrite, path: target, bytes: *old, mode: mode})
		} else {
			j.push(undo{kind: undoRemove, path: target})
		}
		return nil
	}()
	if applied != nil {
		return nil, j.fail(applied)
	}
	action, verb, kind := "update", "Update", "modify"
	if created {
		action, verb, kind = "create", "Create", "create"
	}
	paths := append([]string{rel}, assets...)
	cp, err := h.commitContent(root, contentCommit{project: req.project, collection: c.Name, branch: branch,
		fallback: fmt.Sprintf("%s %s/%s", verb, c.Name, id), tokens: tokensForPath(action, c.Name, rel),
		custom: req.message, paths: paths})
	if err != nil {
		return nil, j.fail(err)
	}
	h.emit("fs.change", map[string]any{"projectId": req.project, "path": rel, "kind": kind})
	for _, a := range assets {
		h.emit("fs.change", map[string]any{"projectId": req.project, "path": a, "kind": "create"})
	}
	h.emitCheckpoint(req.project, cp)
	return &SavedEntry{Entry: finish(c.entry(id, rel, source, branch)), Images: prep.saved()}, nil
}

type translationRequest struct {
	project, collection, id, locale, branch string
}

// createTranslation creates locale's file of a translated entry as a copy of its
// default-language file, on the active change, and checkpoints it.
func (h handlers) createTranslation(req *translationRequest) (*Entry, error) {
	p, err := h.projects.Get(req.project)
	if err != nil {
		return nil, err
	}
	root := p.Dir
	unlock := lockContent(root)
	defer unlock()
	branch, err := requireContentChange(root, req.branch)
	if err != nil {
		return nil, err
	}
	collections, err := ListCollections(root)
	if err != nil {
		return nil, err
	}
	c, err := editableIn(collections, req.collection)
	if err != nil {
		return nil, err
	}
	if c.I18n == nil {
		return nil, platform.BadReq(c.Name + " is not translated")
	}
	if c.I18n.Scheme == schemeFields {
		return nil, platform.BadReq(c.Name + " stores every language in one file; switch language to edit a translation")
	}
	if req.locale == c.I18n.Default {
		return nil, platform.BadReq(req.locale + " is the default language; it is not a translation").WithReason("invalid_locale")
	}
	if err := validateID(req.id); err != nil && !(c.Subfolders && validRelID(req.id, true)) {
		return nil, err
	}
	entryRel := untranslatedRel(c, req.id)
	rel, err := localePath(c, entryRel, req.locale)
	if err != nil {
		return nil, err
	}
	from, err := localePath(c, entryRel, c.I18n.Default)
	if err != nil {
		return nil, err
	}
	sourcePath, err := resolveEntry(root, from)
	if err != nil {
		return nil, err
	}
	if !exists(sourcePath) {
		return nil, platform.Enoent("no such content entry")
	}
	source, err := readCurrent(sourcePath)
	if err != nil {
		return nil, err
	}
	if t, err := resolveEntry(root, rel); err != nil {
		return nil, err
	} else if exists(t) {
		return nil, platform.Conflict(fmt.Sprintf("%s/%s already has a %s translation", c.Name, req.id, req.locale)).WithReason("translation_exists")
	}
	mode, err := fileMode(sourcePath)
	if err != nil {
		return nil, err
	}
	j := &journal{}
	applied := func() error {
		var dirs []string
		target, err := createParents(root, rel, &dirs)
		for _, d := range dirs {
			j.push(undo{kind: undoRemoveDir, path: d})
		}
		if err != nil {
			return err
		}
		if err := writeAtomic(target, []byte(source), mode); err != nil {
			return err
		}
		j.push(undo{kind: undoRemove, path: target})
		return nil
	}()
	if applied != nil {
		return nil, j.fail(applied)
	}
	cp, err := commitSelected(root, fmt.Sprintf("Translate %s/%s into %s", c.Name, req.id, req.locale), []string{rel}, true)
	if err != nil {
		return nil, j.fail(err)
	}
	h.emit("fs.change", map[string]any{"projectId": req.project, "path": rel, "kind": "create"})
	h.emitCheckpoint(req.project, cp)
	return withTranslations(root, c, entryRel, req.locale, c.entry(req.id, rel, source, branch)), nil
}

func jsonIndex(i int) any { return json.Number(strconv.Itoa(i)) }

func tooBig(detail string) error {
	e := platform.BadReq(fmt.Sprintf("the save is too large (%s); attach at most %d MiB of images at once", detail, maxSaveBytes>>20)).WithReason("request_too_large")
	e.Status = http.StatusRequestEntityTooLarge
	return e
}

// readSaveRequest decodes a create (POST) or update (PUT): a JSON body, or multipart/form-data
// with a JSON `entry` part and one part per image named by its client ID. Images are read with
// a per-file cap so an oversized one is refused without buffering it.
func readSaveRequest(w http.ResponseWriter, r *http.Request, create bool) (*saveRequest, error) {
	shape := "project, collection, id, branch, hash, fields, body?, unset?, images?, message?"
	if create {
		shape = "project, collection, slug, folder?, branch, fields, body?, unset?, images?, message?"
	}
	body := http.MaxBytesReader(w, r.Body, maxSaveBytes)
	mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.EqualFold(mediaType, "multipart/form-data") {
		form := multipart.NewReader(body, params["boundary"])
		var entry []byte
		parts := map[string][]byte{}
		formErr := func(err error) error {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				return tooBig(err.Error())
			}
			return platform.BadReq("invalid multipart body: " + err.Error())
		}
		for {
			part, err := form.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, formErr(err)
			}
			name := part.FormName()
			if name == "entry" {
				if entry != nil {
					return nil, platform.BadReq("multipart body has two entry parts")
				}
				if entry, err = io.ReadAll(part); err != nil {
					return nil, formErr(err)
				}
				continue
			}
			if !validClientID(name) {
				return nil, invalidImage(fmt.Sprintf("unexpected multipart part %q", name))
			}
			if _, dup := parts[name]; dup || len(parts) >= maxImages {
				return nil, invalidImage("too many or duplicate image parts")
			}
			filename := part.FileName()
			if filename == "" {
				filename = name
			}
			data, err := io.ReadAll(io.LimitReader(part, maxImageBytes+1))
			if err != nil {
				return nil, formErr(err)
			}
			if len(data) > maxImageBytes {
				return nil, imageTooLarge(filename)
			}
			parts[name] = data
		}
		if entry == nil {
			return nil, platform.BadReq("multipart body has no entry part")
		}
		req, meta, err := parseSaveBody(entry, shape, create)
		if err != nil {
			return nil, err
		}
		if req.images, err = collectUploads(meta, parts); err != nil {
			return nil, err
		}
		return req, nil
	}
	data, err := io.ReadAll(body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return nil, tooBig(err.Error())
		}
		return nil, platform.BadReq(err.Error())
	}
	req, meta, err := parseSaveBody(data, shape, create)
	if err != nil {
		return nil, err
	}
	// JSON can't carry image bytes; any image metadata is reported as missing.
	if req.images, err = collectUploads(meta, map[string][]byte{}); err != nil {
		return nil, err
	}
	return req, nil
}

// parseSaveBody decodes the entry JSON the way serde decodes CreateBody/UpdateBody.
func parseSaveBody(data []byte, shape string, create bool) (*saveRequest, []ImageMeta, error) {
	bad := func(msg string) error { return platform.BadReq("expected JSON body {" + shape + "}: " + msg) }
	v, err := parseJSON(bytes.TrimSpace(data))
	if err != nil {
		return nil, nil, bad(err.Error())
	}
	m := asObj(v)
	if m == nil {
		return nil, nil, bad("expected an object")
	}
	req := &saveRequest{create: create}
	optStr := func(k string) (*string, error) {
		v := m.V(k)
		if v == nil {
			return nil, nil
		}
		s, ok := asStr(v)
		if !ok {
			return nil, bad("invalid field `" + k + "`")
		}
		return &s, nil
	}
	keys := []string{"project", "collection", "branch"}
	dsts := []*string{&req.project, &req.collection, &req.branch}
	if create {
		keys, dsts = append(keys, "slug"), append(dsts, &req.slug)
	} else {
		keys, dsts = append(keys, "id", "hash"), append(dsts, &req.id, &req.hash)
	}
	for i, k := range keys {
		s, ok := asStr(m.V(k))
		if !ok {
			return nil, nil, bad("missing or invalid field `" + k + "`")
		}
		*dsts[i] = s
	}
	if req.fields = asObj(m.V("fields")); req.fields == nil {
		return nil, nil, bad("missing or invalid field `fields`")
	}
	if v := m.V("items"); v != nil {
		items, ok := asArr(v)
		if !ok {
			return nil, nil, bad("invalid field `items`")
		}
		req.items, req.hasItems = items, true
	}
	if req.body, err = optStr("body"); err != nil {
		return nil, nil, err
	}
	if req.message, err = optStr("message"); err != nil {
		return nil, nil, err
	}
	if create {
		if req.folder, err = optStr("folder"); err != nil {
			return nil, nil, err
		}
	} else if req.locale, err = optStr("locale"); err != nil {
		return nil, nil, err
	}
	if v, ok := m.Get("unset"); ok {
		list, isArr := asArr(v)
		if !isArr {
			return nil, nil, bad("invalid field `unset`")
		}
		for _, x := range list {
			s, ok := asStr(x)
			if !ok {
				return nil, nil, bad("invalid field `unset`")
			}
			req.unset = append(req.unset, s)
		}
	}
	var meta []ImageMeta
	if v, ok := m.Get("images"); ok {
		list, isArr := asArr(v)
		if !isArr {
			return nil, nil, bad("invalid field `images`")
		}
		for _, x := range list {
			o := asObj(x)
			id, ok1 := asStr(o.V("clientId"))
			alt, ok2 := asStr(o.V("alt"))
			name, ok3 := asStr(o.V("filename"))
			if !ok1 || !ok2 || !ok3 {
				return nil, nil, bad("invalid field `images`: each needs clientId, alt and filename")
			}
			meta = append(meta, ImageMeta{id, alt, name})
		}
	}
	return req, meta, nil
}
