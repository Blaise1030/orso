package content

// Rename and delete content entries with their schema references and owned assets
// (src/content/lifecycle.rs).
//
// Both reuse the save guards: the per-project lock, an active change on the opened branch, the
// opened hash, symlink-free paths, and endpoint validation. Every new source is computed and
// validated in memory before the first write; the writes are applied under an undo journal so
// a failed write or checkpoint leaves the files as they were. A rename or delete is one
// scoped checkpoint covering the old and new entry paths, the owned asset files
// (src/assets/<collection>/<id>/) and every rewritten reference.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// Reference is a schema reference field in another entry that names the inspected entry.
type Reference struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Path       string `json:"path"`
	Field      string `json:"field"` // dotted field path without array indexes
}

// ProseLink is a local Markdown link to the entry's public URL; reported, never rewritten.
type ProseLink struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Path       string `json:"path"`
	URL        string `json:"url"`
	Line       int    `json:"line"`
}

// Impact is the dry run shown before a rename or delete is confirmed.
type Impact struct {
	References []Reference `json:"references"`
	Assets     []string    `json:"assets"` // project-relative files in the owned asset directory
	ProseLinks []ProseLink `json:"proseLinks"`
}

type scanned struct {
	collection string
	descriptor any
	kind       string
	id, path   string
	source     string
	fields     any
}

type rewriteJob struct {
	entry  scanned
	fields *Obj // top-level fields to patch
}

func assetDir(prefix, collection, id string) string {
	return prefix + "src/assets/" + collection + "/" + id
}

// publicURL: the entry's URL under the bundled template routes, when it has one.
func publicURL(collection, id string) string {
	switch collection {
	case "blog":
		return "/blog/" + id
	case "helpDocs":
		return "/help/" + id
	case "blogCategories":
		return "/blog/categories/" + id
	case "helpCategories":
		return "/help/section/" + id
	case "helpDocsCategories":
		return "/help/categories/" + id
	}
	return ""
}

// relative: to relative to the directory from (both project-relative, /-separated).
func relative(from, to string) string {
	var a []string
	for _, p := range strings.Split(from, "/") {
		if p != "" {
			a = append(a, p)
		}
	}
	b := strings.Split(to, "/")
	common := 0
	for common < len(a) && common < len(b) && a[common] == b[common] {
		common++
	}
	var parts []string
	for i := common; i < len(a); i++ {
		parts = append(parts, "..")
	}
	return strings.Join(append(parts, b[common:]...), "/")
}

// visitFn is a leaf visitor: (descriptor, value, path) → an optional replacement. The path
// holds field names as strings and array indexes as json numbers.
type visitFn func(desc, value any, path []any) (any, bool)

func fieldName(p []any) string {
	var names []string
	for _, x := range p {
		if s, ok := x.(string); ok {
			names = append(names, s)
		}
	}
	return strings.Join(names, ".")
}

// rewriteValue walks value along its descriptor, calling visit on every leaf; it returns the
// rewritten value when visit replaced any leaf.
func rewriteValue(desc, value any, p []any, visit visitFn) (any, bool) {
	d := asObj(desc)
	switch d.V("type") {
	case "object":
		o, props := asObj(value), asObj(d.V("properties"))
		if o == nil || props == nil {
			return nil, false
		}
		var out *Obj
		for _, k := range props.Keys() {
			item, ok := o.Get(k)
			if !ok {
				continue
			}
			if next, ok := rewriteValue(props.V(k), item, append(p, k), visit); ok {
				if out == nil {
					out = o.Clone()
				}
				out.Set(k, next)
			}
		}
		return out, out != nil
	case "array":
		items, ok := asArr(value)
		if !ok {
			return nil, false
		}
		var out []any
		for i, item := range items {
			if next, ok := rewriteValue(d.V("items"), item, append(p, jsonIndex(i)), visit); ok {
				if out == nil {
					out = clone(items).([]any)
				}
				out[i] = next
			}
		}
		return out, out != nil
	case "union":
		disc, ok := asStr(d.V("discriminator"))
		tag, has := asObj(value).Get(disc)
		if !ok || !has {
			return nil, false
		}
		variants, _ := asArr(d.V("variants"))
		for _, v := range variants {
			vals, _ := asArr(dig(v, "properties", disc, "values"))
			for _, x := range vals {
				if jsonEqual(x, tag) {
					return rewriteValue(v, value, p, visit)
				}
			}
		}
		return nil, false
	}
	return visit(desc, value, p)
}

// changedFields: the top-level fields whose value differs after a rewrite.
func changedFields(old any, next any, ok bool) *Obj {
	out := NewObj()
	n := asObj(next)
	if !ok || n == nil {
		return out
	}
	o := asObj(old)
	for _, k := range n.Keys() {
		if v, has := o.Get(k); !has || !jsonEqual(v, n.V(k)) {
			out.Set(k, n.V(k))
		}
	}
	return out
}

// checkReferences refuses the fields of collection/id when a reference leaf doesn't name an
// existing entry of its target collection: a dangling reference fails the site build.
func checkReferences(root string, c *Collection, id string, fields any) error {
	type leaf struct {
		path   []any
		target string
		value  any
	}
	var leaves []leaf
	note := func(desc, value any, p []any) (any, bool) {
		if d := asObj(desc); d.V("type") == "reference" {
			target, _ := asStr(d.V("collection"))
			leaves = append(leaves, leaf{append([]any{}, p...), target, value})
		}
		return nil, false
	}
	if items, ok := asArr(fields); ok {
		for i, it := range items {
			rewriteValue(c.Fields, it, []any{jsonIndex(i)}, note)
		}
	} else {
		rewriteValue(c.Fields, fields, []any{}, note)
	}
	if len(leaves) == 0 {
		return nil
	}
	collections, err := ListCollections(root)
	if err != nil {
		return err
	}
	known := map[string][]string{}
	issues := []any{}
	for _, l := range leaves {
		ids, ok := known[l.target]
		if !ok {
			ids = []string{}
			for _, other := range collections {
				if other.Name == l.target {
					list, err := entries(root, other)
					if err != nil {
						return err
					}
					for _, e := range list {
						ids = append(ids, e.ID)
					}
					break
				}
			}
			// An entry may reference itself, including one being created.
			if l.target == c.Name {
				ids = append(ids, id)
			}
			known[l.target] = ids
		}
		name, isStr := asStr(l.value)
		var message string
		switch {
		case !isStr || name == "":
			message = "Choose a " + l.target + " entry"
		case !contains(ids, name):
			message = fmt.Sprintf("No %s entry named %q", l.target, name)
		default:
			continue
		}
		issues = append(issues, obj("path", l.path, "message", message))
	}
	return refuse(issues)
}

// proseLinks: local Markdown links (`](url)`) whose target is url, ignoring a trailing slash,
// fragment or query.
func proseLinks(source, url string) [][2]any {
	var found [][2]any
	for n, line := range linesOf(source) {
		rest := line
		for {
			at := strings.Index(rest, "](")
			if at < 0 {
				break
			}
			rest = rest[at+2:]
			end := strings.IndexFunc(rest, func(c rune) bool { return c == ')' || isWhitespace(c) })
			if end < 0 {
				end = len(rest)
			}
			target := rest[:end]
			bare := target
			if i := strings.IndexAny(bare, "#?"); i >= 0 {
				bare = bare[:i]
			}
			if strings.TrimRight(bare, "/") == url {
				found = append(found, [2]any{n + 1, target})
			}
		}
	}
	return found
}

func isWhitespace(c rune) bool { return unicode.IsSpace(c) }

// linesOf splits like Rust's str::lines: on \n, dropping a trailing \r and a final empty line.
func linesOf(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// ownedAssets: the files in an owned asset directory, refusing symlinks on or under it.
func ownedAssets(root, rel string) ([]string, error) {
	var walk func(dir, rel string, out *[]string) error
	walk = func(dir, rel string, out *[]string) error {
		list, err := os.ReadDir(dir)
		if err != nil {
			return platform.FromIO(err)
		}
		names := make([]string, len(list))
		for i, e := range list {
			names[i] = e.Name()
		}
		sort.Strings(names)
		for _, name := range names {
			p, child := filepath.Join(dir, name), rel+"/"+name
			meta, err := os.Lstat(p)
			switch {
			case err != nil:
				return platform.FromIO(err)
			case meta.Mode()&fs.ModeSymlink != 0:
				return unsafePath("owned asset directories cannot contain symlinks")
			case meta.IsDir():
				if err := walk(p, child, out); err != nil {
					return err
				}
			case meta.Mode().IsRegular():
				*out = append(*out, child)
			default:
				return unsafePath("owned assets must be regular files")
			}
		}
		return nil
	}
	dir, err := resolveAs(root, rel, leafDir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	if _, err := os.Stat(dir); err == nil {
		if err := walk(dir, rel, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// scan reads every entry of every editable collection (symlinked entries are refused).
func scan(root string, collections []*Collection) ([]scanned, error) {
	var out []scanned
	for _, c := range collections {
		if !c.Editable {
			continue
		}
		list, err := entries(root, c)
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			target, err := resolveEntry(root, e.Path)
			if err != nil {
				return nil, err
			}
			source, err := readCurrent(target)
			if err != nil {
				return nil, err
			}
			fields, _ := c.parse(source)
			out = append(out, scanned{c.Name, c.Fields, c.Kind, e.ID, e.Path, source, fields})
		}
	}
	return out, nil
}

// analyze: references to collection/id from other entries, their rewrites to newID when
// renaming (nil for a delete), owned assets, and prose links to the entry's public URL.
func analyze(root string, collections []*Collection, collection, id string, newID *string) (*Impact, []rewriteJob, error) {
	url := publicURL(collection, id)
	assets, err := ownedAssets(root, assetDir(sitePrefix(root), collection, id))
	if err != nil {
		return nil, nil, err
	}
	impact := &Impact{References: []Reference{}, Assets: assets, ProseLinks: []ProseLink{}}
	var jobs []rewriteJob
	all, err := scan(root, collections)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range all {
		if url != "" && e.kind != "json" {
			for _, l := range proseLinks(e.source, url) {
				impact.ProseLinks = append(impact.ProseLinks, ProseLink{e.collection, e.id, e.path, l[1].(string), l[0].(int)})
			}
		}
		if e.collection == collection && e.id == id {
			continue // Self-references move with the entry.
		}
		var hits []string
		next, ok := rewriteValue(e.descriptor, e.fields, []any{}, func(desc, value any, p []any) (any, bool) {
			d := asObj(desc)
			if s, isStr := asStr(value); d.V("type") != "reference" || d.V("collection") != collection || !isStr || s != id {
				return nil, false
			}
			if f := fieldName(p); !contains(hits, f) {
				hits = append(hits, f)
			}
			if newID == nil {
				return nil, false
			}
			return *newID, true
		})
		for _, f := range hits {
			impact.References = append(impact.References, Reference{e.collection, e.id, e.path, f})
		}
		if fields := changedFields(e.fields, next, ok); fields.Len() > 0 {
			jobs = append(jobs, rewriteJob{e, fields})
		}
	}
	return impact, jobs, nil
}

// inspectImpact is the dry run shown before a rename or delete is confirmed.
func inspectImpact(root, collection, id string) (*Impact, error) {
	collections, err := ListCollections(root)
	if err != nil {
		return nil, err
	}
	c, err := editableIn(collections, collection)
	if err != nil {
		return nil, err
	}
	if err := validateID(id); err != nil {
		return nil, err
	}
	rel, err := defaultEntryPath(c, id)
	if err != nil {
		return nil, err
	}
	target, err := resolveEntry(root, rel)
	if err != nil {
		return nil, err
	}
	if _, err := readCurrent(target); err != nil {
		return nil, err
	}
	impact, _, err := analyze(root, collections, c.Name, id, nil)
	return impact, err
}

// guardLifecycle: a singleton's entry can't be renamed or deleted, nor can a collection's whose
// operations or filename template rule it out.
func guardLifecycle(c *Collection, verb string) error {
	if c.Singleton != nil {
		return protected(c.Name + " cannot be " + verb)
	}
	allowed := true
	if c.Operations != nil {
		switch verb {
		case "renamed":
			allowed = c.Operations.Rename
		case "deleted":
			allowed = c.Operations.Delete
		}
	}
	if !allowed {
		return protected(c.Name + " does not allow entries to be " + verb)
	}
	if verb == "renamed" && c.Filename != nil {
		if spec, err := filenameSpecOf(c.Filename); err == nil && spec.field == filenameHidden {
			return protected(c.Name + " names files from a template")
		}
	}
	return nil
}

// assetsTaken: the new slug's asset folder exists without an entry; never merge into it.
func assetsTaken(rel string) error {
	return platform.Conflict(rel + " already exists; choose another slug").WithReason("duplicate_slug")
}

// inEntry names the entry whose candidate failed validation.
func inEntry(err error, collection, id string) error {
	var e *platform.Error
	if errors.As(err, &e) {
		c := *e
		c.Message = collection + "/" + id + ": " + e.Message
		return &c
	}
	return err
}

func modeOf(p string) (fs.FileMode, error) {
	meta, err := os.Stat(p)
	if err != nil {
		return 0, platform.FromIO(err)
	}
	return meta.Mode().Perm(), nil
}

const (
	undoWrite = iota
	undoRemove
	undoRemoveDir
	undoMove
)

// undo is one applied file-system step: restore bytes at path (write), remove a created file
// (remove), remove a created directory if empty again (removeDir), or move from back to path.
type undo struct {
	kind  int
	path  string
	bytes string
	mode  fs.FileMode
	from  string
}

// journal is the undo log for applied steps, replayed in reverse on failure.
type journal struct{ steps []undo }

func (j *journal) push(u undo) { j.steps = append(j.steps, u) }

// fail rolls back and returns cause, extended with every rollback step that failed.
func (j *journal) fail(cause error) error {
	var failures []string
	for i := len(j.steps) - 1; i >= 0; i-- {
		s := j.steps[i]
		var err error
		switch s.kind {
		case undoWrite:
			err = writeAtomic(s.path, []byte(s.bytes), s.mode)
		case undoRemove:
			err = os.Remove(s.path)
		case undoRemoveDir:
			err = os.Remove(s.path)
		case undoMove:
			err = os.Rename(s.from, s.path)
		}
		if err != nil {
			failures = append(failures, s.path+": "+errMessage(err))
		}
	}
	if len(failures) == 0 {
		return cause
	}
	details := make([]any, len(failures))
	for i, f := range failures {
		details[i] = f
	}
	return platform.IOErr(fmt.Sprintf("%s; rollback failed, check these paths: %s", errMessage(cause), strings.Join(failures, "; "))).
		WithReason("rollback_failed").WithDetails(details)
}

func errMessage(err error) string {
	var e *platform.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

// emitPaths announces each path as modified or removed.
func (h handlers) emitPaths(project, root string, paths []string) {
	for _, p := range paths {
		kind := "remove"
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			kind = "modify"
		}
		h.emit("fs.change", map[string]any{"projectId": project, "path": p, "kind": kind})
	}
}

// verifyUnchanged fails unless every file still has the bytes it was analyzed with.
func verifyUnchanged(root string, files [][2]string) error {
	for _, f := range files {
		target, err := resolveEntry(root, f[0])
		if err != nil {
			return err
		}
		current, err := readCurrent(target)
		if err != nil {
			return err
		}
		if current != f[1] {
			return stale()
		}
	}
	return nil
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

type renameRequest struct {
	project, collection, id, slug, branch, hash string
	message                                     *string
}

type deleteRequest struct {
	project, collection, id, branch, hash string
	message                               *string
}

func sameAssets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// renameEntry renames collection/id to slug with its owned assets and every reference.
func (h handlers) renameEntry(req *renameRequest) (*Entry, error) {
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
	id, slug := req.id, req.slug
	if err := guardLifecycle(c, "renamed"); err != nil {
		return nil, err
	}
	if c.Subfolders {
		bad := id == ""
		for _, part := range strings.Split(id, "/") {
			bad = bad || part == "" || part == "." || part == ".." || strings.Contains(part, "\\")
		}
		if bad {
			return nil, invalidSlug("invalid entry id")
		}
		if !validRelID(slug, true) {
			return nil, invalidSlug("Slugs use lowercase letters, digits, and single hyphens")
		}
	} else {
		if err := validateID(id); err != nil {
			return nil, err
		}
		if err := validateSlug(slug); err != nil {
			return nil, err
		}
	}
	if slug == id {
		return nil, invalidSlug("Choose a different slug")
	}
	if err := refuseTranslationName(c, slug); err != nil {
		return nil, err
	}
	oldRel, err := defaultEntryPath(c, id)
	if err != nil {
		return nil, err
	}
	newRel, err := defaultEntryPath(c, slug)
	if err != nil {
		return nil, err
	}
	oldTarget, err := resolveEntry(root, oldRel)
	if err != nil {
		return nil, err
	}
	source, err := readCurrent(oldTarget)
	if err != nil {
		return nil, err
	}
	if hashOf(source) != req.hash {
		return nil, stale()
	}
	if t, err := resolveEntry(root, newRel); err != nil {
		return nil, err
	} else if exists(t) {
		return nil, duplicateSlug(c, slug)
	}
	prefix := sitePrefix(root)
	oldAssets, newAssets := assetDir(prefix, c.Name, id), assetDir(prefix, c.Name, slug)
	if d, err := resolveAs(root, newAssets, leafDir); err != nil {
		return nil, err
	} else if exists(d) {
		return nil, assetsTaken(newAssets)
	}
	impact, jobs, err := analyze(root, collections, c.Name, id, &slug)
	if err != nil {
		return nil, err
	}

	// Stage: the renamed entry's owned image paths and self-references, then every reference
	// holder. Settings-backed collections are patched locally; others need /__orso.
	named := func(name string) *Collection {
		for _, x := range collections {
			if x.Name == name {
				return x
			}
		}
		return nil
	}
	needsEndpoint := !c.fromSettings
	for _, j := range jobs {
		if t := named(j.entry.collection); t == nil || !t.fromSettings {
			needsEndpoint = true
		}
	}
	var ep *Endpoint
	if needsEndpoint {
		if ep, err = h.endpoint(req.project); err != nil {
			return nil, err
		}
		if ep == nil {
			return nil, devserverErr(PreviewSaveReason)
		}
	}
	entryDir := path.Dir(oldRel)
	oldPrefix, newPrefix := relative(entryDir, oldAssets)+"/", relative(entryDir, newAssets)+"/"
	parsed := buildEntry(c.Name, id, oldRel, c.Kind, source, branch)
	moved, ok := rewriteValue(c.Fields, parsed.Fields, []any{}, func(desc, value any, _ []any) (any, bool) {
		text, isStr := asStr(value)
		if !isStr {
			return nil, false
		}
		d := asObj(desc)
		if d.V("type") == "image" {
			if rest, ok := strings.CutPrefix(text, oldPrefix); ok {
				return newPrefix + rest, true
			}
			return nil, false
		}
		if d.V("type") == "reference" && d.V("collection") == c.Name && text == id {
			return slug, true
		}
		return nil, false
	})
	fields := changedFields(parsed.Fields, moved, ok)
	var body *string
	if b := strings.ReplaceAll(parsed.Body, "]("+oldPrefix, "]("+newPrefix); c.Kind != "json" && b != parsed.Body {
		body = &b
	}
	var newSource string
	if c.fromSettings {
		newSource, err = patchLocal(c, source, fields, body)
	} else {
		newSource, err = integrationPatch(ep, c.Name, source, fields, nil, body)
	}
	if err != nil {
		return nil, inEntry(err, c.Name, id)
	}
	type stagedRewrite struct {
		e    scanned
		next string
	}
	var staged []stagedRewrite
	for _, j := range jobs {
		var next string
		if t := named(j.entry.collection); t != nil && t.fromSettings {
			next, err = patchLocal(t, j.entry.source, j.fields, nil)
		} else {
			next, err = integrationPatch(ep, j.entry.collection, j.entry.source, j.fields, nil, nil)
		}
		if err != nil {
			return nil, inEntry(err, j.entry.collection, j.entry.id)
		}
		staged = append(staged, stagedRewrite{j.entry, next})
	}

	// Re-verify immediately before mutating: the endpoint ran outside git's view.
	if _, err := requireContentChange(root, req.branch); err != nil {
		return nil, err
	}
	expected := [][2]string{{oldRel, source}}
	for _, s := range staged {
		expected = append(expected, [2]string{s.e.path, s.e.source})
	}
	if err := verifyUnchanged(root, expected); err != nil {
		return nil, err
	}
	if now, err := ownedAssets(root, oldAssets); err != nil {
		return nil, err
	} else if !sameAssets(now, impact.Assets) {
		return nil, stale()
	}
	newTarget, err := resolveEntry(root, newRel)
	if err != nil {
		return nil, err
	}
	newAssetsDir, err := resolveAs(root, newAssets, leafDir)
	if err != nil {
		return nil, err
	}
	if exists(newTarget) {
		return nil, duplicateSlug(c, slug)
	}
	if exists(newAssetsDir) {
		return nil, assetsTaken(newAssets)
	}
	if oldTarget, err = resolveEntry(root, oldRel); err != nil {
		return nil, err
	}
	mode, err := modeOf(oldTarget)
	if err != nil {
		return nil, err
	}
	j := &journal{}
	applied := func() error {
		if err := writeAtomic(newTarget, []byte(newSource), mode); err != nil {
			return err
		}
		j.push(undo{kind: undoRemove, path: newTarget})
		from, err := resolveAs(root, oldAssets, leafDir)
		if err != nil {
			return err
		}
		if exists(from) {
			if err := os.Rename(from, newAssetsDir); err != nil {
				return platform.FromIO(err)
			}
			j.push(undo{kind: undoMove, from: newAssetsDir, path: from})
		}
		for _, s := range staged {
			target, err := resolveEntry(root, s.e.path)
			if err != nil {
				return err
			}
			m, err := modeOf(target)
			if err != nil {
				return err
			}
			if err := writeAtomic(target, []byte(s.next), m); err != nil {
				return err
			}
			j.push(undo{kind: undoWrite, path: target, bytes: s.e.source, mode: m})
		}
		if err := os.Remove(oldTarget); err != nil {
			return platform.FromIO(err)
		}
		j.push(undo{kind: undoWrite, path: oldTarget, bytes: source, mode: mode})
		return nil
	}()
	if applied != nil {
		return nil, j.fail(applied)
	}

	paths := []string{oldRel, newRel}
	for _, a := range impact.Assets {
		paths = append(paths, a, newAssets+a[len(oldAssets):])
	}
	for _, s := range staged {
		paths = append(paths, s.e.path)
	}
	cp, err := h.commitContent(root, contentCommit{project: req.project, collection: c.Name, branch: req.branch,
		fallback: fmt.Sprintf("Rename %s/%s to %s", c.Name, id, slug), tokens: tokensForRename(c.Name, oldRel, newRel),
		custom: req.message, paths: paths})
	if err != nil {
		return nil, j.fail(err)
	}
	h.emitPaths(req.project, root, paths)
	h.emitCheckpoint(req.project, cp)
	return buildEntry(c.Name, slug, newRel, c.Kind, newSource, branch), nil
}

var trashCounter atomic.Uint64

// deleteEntry removes collection/id and its owned assets; a referenced entry is refused.
func (h handlers) deleteEntry(req *deleteRequest) error {
	p, err := h.projects.Get(req.project)
	if err != nil {
		return err
	}
	root := p.Dir
	unlock := lockContent(root)
	defer unlock()
	cleanupOrphans(root)
	if _, err := requireContentChange(root, req.branch); err != nil {
		return err
	}
	collections, err := ListCollections(root)
	if err != nil {
		return err
	}
	c, err := editableIn(collections, req.collection)
	if err != nil {
		return err
	}
	id := req.id
	if err := guardLifecycle(c, "deleted"); err != nil {
		return err
	}
	if err := validateID(id); err != nil {
		return err
	}
	rel, err := defaultEntryPath(c, id)
	if err != nil {
		return err
	}
	target, err := resolveEntry(root, rel)
	if err != nil {
		return err
	}
	source, err := readCurrent(target)
	if err != nil {
		return err
	}
	if hashOf(source) != req.hash {
		return stale()
	}
	assetsRel := assetDir(sitePrefix(root), c.Name, id)
	impact, _, err := analyze(root, collections, c.Name, id, nil)
	if err != nil {
		return err
	}
	if len(impact.References) > 0 {
		return platform.Conflict(fmt.Sprintf("%s/%s is still referenced; remove those references first", c.Name, id)).
			WithReason("entry_referenced").WithDetails(impact.References)
	}
	if _, err := requireContentChange(root, req.branch); err != nil {
		return err
	}
	if err := verifyUnchanged(root, [][2]string{{rel, source}}); err != nil {
		return err
	}
	if now, err := ownedAssets(root, assetsRel); err != nil {
		return err
	} else if !sameAssets(now, impact.Assets) {
		return stale()
	}
	if target, err = resolveEntry(root, rel); err != nil {
		return err
	}
	mode, err := modeOf(target)
	if err != nil {
		return err
	}
	j := &journal{}
	trash := ""
	applied := func() error {
		dir, err := resolveAs(root, assetsRel, leafDir)
		if err != nil {
			return err
		}
		if exists(dir) {
			// Move aside rather than delete so a failed checkpoint can put it back.
			aside := filepath.Join(filepath.Dir(dir), fmt.Sprintf(".%s.%d-%d%s", id, os.Getpid(), trashCounter.Add(1)-1, trashSuffix))
			if err := os.Rename(dir, aside); err != nil {
				return platform.FromIO(err)
			}
			j.push(undo{kind: undoMove, from: aside, path: dir})
			trash = aside
		}
		if err := os.Remove(target); err != nil {
			return platform.FromIO(err)
		}
		j.push(undo{kind: undoWrite, path: target, bytes: source, mode: mode})
		return nil
	}()
	if applied != nil {
		return j.fail(applied)
	}
	paths := append([]string{rel}, impact.Assets...)
	cp, err := h.commitContent(root, contentCommit{project: req.project, collection: c.Name, branch: req.branch,
		fallback: fmt.Sprintf("Delete %s/%s", c.Name, id), tokens: tokensForPath("delete", c.Name, rel),
		custom: req.message, paths: paths})
	if err != nil {
		return j.fail(err)
	}
	if trash != "" {
		if err := os.RemoveAll(trash); err != nil {
			// The delete is committed; only the set-aside copy remains on disk.
			fmt.Fprintf(os.Stderr, "orso: deleted %s/%s but could not remove %s: %v\n", c.Name, id, trash, err)
		}
	}
	h.emitPaths(req.project, root, paths)
	h.emitCheckpoint(req.project, cp)
	return nil
}
