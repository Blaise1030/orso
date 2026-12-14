package content

// Port of the preview-backed save tests in tests/content/content_mutation.rs.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

func launchFields() *Obj {
	return asObj(js(`{"title":"Launch week","description":"What shipped","pubDate":"2026-10-12","tags":["launch"]}`))
}

func (e *env) post(branch, collection, slug string, fields any, body string) *Obj {
	return obj("project", "site", "collection", collection, "slug", slug, "branch", branch, "fields", fields, "body", body)
}

func (e *env) put(id, branch string, hash any, fields any, extra ...any) *Obj {
	o := obj("project", "site", "collection", "blog", "id", id, "branch", branch, "hash", hash, "fields", fields)
	for i := 0; i+1 < len(extra); i += 2 {
		o.Set(extra[i].(string), extra[i+1])
	}
	return o
}

func (e *env) head() string   { return run(e.t, e.dir, "rev-parse", "HEAD") }
func (e *env) status() string { return run(e.t, e.dir, "status", "--porcelain") }
func (e *env) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(e.dir, rel))
	return err == nil
}

func expect(t *testing.T, code int, v any, status int, path ...any) {
	t.Helper()
	if code != status {
		t.Fatalf("status %d, want %d: %s", code, status, toJSON(v, ""))
	}
	_ = path
}

func reason(v any) any { return dig(v, "error", "reason") }

func TestGithubProjectsRejectWritesOnMain(t *testing.T) {
	e, _, _ := previewEnv(t, false)
	entry := e.read("blog", "welcome")
	bare := filepath.Join(t.TempDir(), "remote.git")
	run(t, e.dir, "clone", "-q", "--bare", e.dir, bare)
	gh := filepath.Join(t.TempDir(), "gh")
	run(t, e.dir, "clone", "-q", bare, gh)
	e2 := envProjects(t, platform.ProjectMap{"gh": {Dir: gh, Repo: "acme/site"}}, gh, Deps{})
	code, v := e2.call("PUT", "/api/content/entry", obj("project", "gh", "collection", "blog", "id", "welcome",
		"branch", "main", "hash", dig(entry, "hash"), "fields", obj("title", "Changed")))
	if code != 409 || dig(v, "error", "code") != "CHANGE_REQUIRED" {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestCreateAndUpdateSucceedOnActiveChangeWithScopedCheckpoints(t *testing.T) {
	e, _, ev := previewEnv(t, true)
	branch := e.branch()
	fields := launchFields()
	fields.Set("coverImage", "./cover.png")
	fields.Set("coverAlt", "A cover")
	code, created := e.call("POST", "/api/content/entry", e.post(branch, "blog", "launch-week", fields, "## Hello\n"))
	expect(t, code, created, 200)
	for k, want := range map[string]string{"path": "src/content/blog/en/launch-week.md", "id": "launch-week", "body": "## Hello\n", "branch": branch} {
		if dig(created, k) != want {
			t.Fatal(k, toJSON(created, ""))
		}
	}
	if dig(created, "fields", "title") != "Launch week" {
		t.Fatal(toJSON(created, ""))
	}
	src := dig(created, "source").(string)
	if !strings.Contains(src, "pubDate: \"2026-10-12\"\n") {
		t.Fatal(src)
	}
	if got := run(t, e.dir, "show", "--format=", "--name-only", "HEAD"); got != "src/content/blog/en/launch-week.md" {
		t.Fatal(got)
	}
	if !ev.has("checkpoint.created") || !ev.has("fs.change") {
		t.Fatal(ev.kinds)
	}
	code, updated := e.call("PUT", "/api/content/entry", e.put("launch-week", branch, dig(created, "hash"), obj("title", "Launch week recap")))
	expect(t, code, updated, 200)
	if dig(updated, "source") != strings.ReplaceAll(src, "Launch week", "Launch week recap") {
		t.Fatal(dig(updated, "source"))
	}
	code, cleared := e.call("PUT", "/api/content/entry", e.put("launch-week", branch, dig(updated, "hash"), NewObj(),
		"unset", []any{"coverImage", "coverAlt"}))
	expect(t, code, cleared, 200)
	if f := asObj(dig(cleared, "fields")); f.Has("coverImage") || f.Has("coverAlt") || dig(cleared, "body") != "## Hello\n" {
		t.Fatal(toJSON(cleared, ""))
	}
	if e.status() != "" {
		t.Fatal(e.status())
	}
}

func TestStaleHashAndChangedBranchRejectWithoutWrites(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch := e.branch()
	entry := e.read("blog", "welcome")
	before, base := e.file(blogWelcome), e.head()
	for _, c := range []struct {
		body   *Obj
		reason string
	}{
		{e.put("welcome", branch, strings.Repeat("0", 64), obj("title", "X")), "stale_content"},
		{e.put("welcome", "content/other", dig(entry, "hash"), obj("title", "X")), "branch_changed"},
	} {
		code, v := e.call("PUT", "/api/content/entry", c.body)
		if code != 409 || reason(v) != c.reason {
			t.Fatal(code, toJSON(v, ""))
		}
	}
	code, v := e.call("POST", "/api/content/entry", e.post("content/other", "blog", "fresh", launchFields(), ""))
	if code != 409 || reason(v) != "branch_changed" {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.exists("src/content/blog/en/fresh.md") || e.file(blogWelcome) != before || e.head() != base {
		t.Fatal("wrote")
	}
}

func TestDuplicateAndInvalidSlugsReject(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch, base := e.branch(), e.head()
	code, v := e.call("POST", "/api/content/entry", e.post(branch, "blog", "welcome", launchFields(), ""))
	if code != 409 || reason(v) != "duplicate_slug" {
		t.Fatal(code, toJSON(v, ""))
	}
	for _, slug := range []string{"Bad Slug", "../escape", "a/b", "", "-lead", "trail-", "UPPER", "a..b", "x\x00y"} {
		code, v := e.call("POST", "/api/content/entry", e.post(branch, "blog", slug, launchFields(), ""))
		if code != 400 || reason(v) != "invalid_slug" {
			t.Fatalf("%q: %d %s", slug, code, toJSON(v, ""))
		}
	}
	code, v = e.call("POST", "/api/content/entry", e.post(branch, "nope", "x", NewObj(), ""))
	if code != 400 || reason(v) != "unsupported_collection" {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.head() != base || e.status() != "" {
		t.Fatal("wrote")
	}
}

func detailPaths(v any) []string {
	var out []string
	for _, d := range arr(dig(v, "error", "details")) {
		out = append(out, toJSON(dig(d, "path"), ""))
	}
	return out
}

func TestSchemaErrorsContainFieldPathsAndLeaveFilesUntouched(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch := e.branch()
	entry := e.read("blog", "welcome")
	before := e.file(blogWelcome)
	code, v := e.call("PUT", "/api/content/entry", e.put("welcome", branch, dig(entry, "hash"), obj("pubDate", "2026-02-30")))
	if code != 422 || reason(v) != "invalid_schema" || detailPaths(v)[0] != `["pubDate"]` {
		t.Fatal(code, toJSON(v, ""))
	}
	if _, ok := asStr(dig(arr(dig(v, "error", "details"))[0], "message")); !ok || e.file(blogWelcome) != before {
		t.Fatal(toJSON(v, ""))
	}
	code, v = e.call("POST", "/api/content/entry", e.post(branch, "blog", "partial", obj("title", "Only"), ""))
	if code != 422 || !contains(detailPaths(v), `["description"]`) {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.exists("src/content/blog/en/partial.md") || e.status() != "" {
		t.Fatal("wrote")
	}
}

func TestSymlinkEscapesRejectWithoutWritingOutside(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch := e.branch()
	outside := t.TempDir()
	secret := "---\ntitle: T\ndescription: D\npubDate: \"2026-10-11\"\n---\n"
	write(t, filepath.Join(outside, "secret.md"), secret)
	sum := sha256.Sum256([]byte(secret))
	hash := hex.EncodeToString(sum[:])
	must(0, os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(e.dir, "src/content/blog/en/evil.md")))
	code, v := e.call("PUT", "/api/content/entry", e.put("evil", branch, hash, obj("title", "Owned")))
	if code != 403 || reason(v) != "unsafe_path" {
		t.Fatal(code, toJSON(v, ""))
	}
	blog := filepath.Join(e.dir, "src/content/blog/en")
	must(0, os.RemoveAll(blog))
	must(0, os.Symlink(outside, blog))
	code, v = e.call("POST", "/api/content/entry", e.post(branch, "blog", "escape", launchFields(), ""))
	if code != 403 || reason(v) != "unsafe_path" {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.call("PUT", "/api/content/entry", e.put("secret", branch, hash, obj("title", "Owned")))
	if code != 403 {
		t.Fatal(code, toJSON(v, ""))
	}
	if string(must(os.ReadFile(filepath.Join(outside, "secret.md")))) != secret {
		t.Fatal("secret changed")
	}
	if list := must(os.ReadDir(outside)); len(list) != 1 {
		t.Fatal(list)
	}
}

func TestUnchangedSavePreservesMtimeAndCreatesNoCheckpoint(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch := e.branch()
	entry := e.read("blog", "welcome")
	mtime := must(os.Stat(filepath.Join(e.dir, blogWelcome))).ModTime()
	base := e.head()
	code, v := e.call("PUT", "/api/content/entry", e.put("welcome", branch, dig(entry, "hash"), dig(entry, "fields"), "body", dig(entry, "body")))
	expect(t, code, v, 200)
	if dig(v, "hash") != dig(entry, "hash") || !must(os.Stat(filepath.Join(e.dir, blogWelcome))).ModTime().Equal(mtime) || e.head() != base {
		t.Fatal(toJSON(v, ""))
	}
}

func TestUnrelatedStagedAndUnstagedChangesSurviveASave(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch := e.branch()
	write(t, filepath.Join(e.dir, "README.md"), "staged\n")
	run(t, e.dir, "add", "README.md")
	write(t, filepath.Join(e.dir, "README.md"), "staged then unstaged\n")
	write(t, filepath.Join(e.dir, "astro.config.mjs"), "// unstaged\n")
	staged := run(t, e.dir, "diff", "--cached", "--binary")
	unstaged := run(t, e.dir, "diff", "--binary")
	entry := e.read("blog", "welcome")
	code, v := e.call("PUT", "/api/content/entry", e.put("welcome", branch, dig(entry, "hash"), obj("title", "New title"), "body", "Rewritten\n"))
	expect(t, code, v, 200)
	if !strings.HasSuffix(dig(v, "source").(string), "---\nRewritten\n") {
		t.Fatal(dig(v, "source"))
	}
	if got := run(t, e.dir, "show", "--format=", "--name-only", "HEAD"); got != blogWelcome {
		t.Fatal(got)
	}
	if run(t, e.dir, "diff", "--cached", "--binary") != staged || run(t, e.dir, "diff", "--binary") != unstaged {
		t.Fatal("unrelated changes lost")
	}
}

func TestDanglingAndEmptyReferencesAreRefusedWithoutWrites(t *testing.T) {
	e, _, _ := previewEnv(t, true)
	branch := e.branch()
	welcome := e.read("blog", "welcome")
	before := e.file(blogWelcome)
	for _, c := range [][2]string{{`["welcome","missing-post"]`, "missing-post"}, {`["welcome",""]`, "Choose"}} {
		code, v := e.call("PUT", "/api/content/entry", e.put("welcome", branch, dig(welcome, "hash"), obj("relatedPosts", js(c[0]))))
		if code != 422 || reason(v) != "invalid_schema" || detailPaths(v)[0] != `["relatedPosts",1]` {
			t.Fatal(code, toJSON(v, ""))
		}
		if m, _ := asStr(dig(arr(dig(v, "error", "details"))[0], "message")); !strings.Contains(m, c[1]) {
			t.Fatal(toJSON(v, ""))
		}
		if e.file(blogWelcome) != before {
			t.Fatal("wrote")
		}
	}
	fields := launchFields()
	fields.Set("relatedPosts", js(`["welcome","missing-post"]`))
	code, v := e.call("POST", "/api/content/entry", e.post(branch, "blog", "related", fields.Clone(), ""))
	if code != 422 || detailPaths(v)[0] != `["relatedPosts",1]` {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.exists("src/content/blog/en/related.md") || e.status() != "" {
		t.Fatal("wrote")
	}
	fields.Set("relatedPosts", js(`["welcome"]`))
	code, v = e.call("POST", "/api/content/entry", e.post(branch, "blog", "related", fields, ""))
	expect(t, code, v, 200)
	code, v = e.call("PUT", "/api/content/entry", e.put("welcome", branch, dig(welcome, "hash"), obj("relatedPosts", js(`["related"]`))))
	expect(t, code, v, 200)
}

func TestWithoutAReadyPreviewCollectionsAreReadOnlyAndSavesWriteNothing(t *testing.T) {
	e, p, _ := previewEnv(t, true)
	manifest := filepath.Join(e.dir, manifestFile)
	m := asObj(js(e.file(manifestFile)))
	pages := manifestEntry("pages", "src/content/pages", "*.md", "markdown", NewObj())
	pages.Set("supportedForEditing", false)
	pages.Set("reason", "Uses a custom loader")
	m.Set("collections", append(arr(m.V("collections")), pages))
	write(t, manifest, toJSON(m, ""))
	branch := e.branch()
	entry := e.read("blog", "welcome")
	p.stop()

	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	expect(t, code, v, 200)
	cs := arr(dig(v, "collections"))
	if len(cs) != 3 {
		t.Fatal(toJSON(v, ""))
	}
	for _, c := range cs {
		want := PreviewReason
		if dig(c, "name") == "pages" {
			want = "Uses a custom loader"
		}
		if dig(c, "editable") != false || dig(c, "reason") != want {
			t.Fatal(toJSON(c, ""))
		}
	}
	before, base := e.file(blogWelcome), e.head()
	code, v = e.call("PUT", "/api/content/entry", e.put("welcome", branch, dig(entry, "hash"), obj("title", "Changed")))
	if code != 502 || dig(v, "error", "code") != "DEVSERVER_ERR" || dig(v, "error", "message") != PreviewSaveReason {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.call("POST", "/api/content/entry", e.post(branch, "blog", "fresh", launchFields(), ""))
	if code != 502 || dig(v, "error", "code") != "DEVSERVER_ERR" {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.file(blogWelcome) != before || e.exists("src/content/blog/en/fresh.md") || e.head() != base || e.status() != "" {
		t.Fatal("wrote")
	}
}

func treeEnv(t *testing.T, filename any) *env {
	settings := obj("content", []any{obj("name", "posts", "path", "src/content/posts", "filename", filename,
		"fields", js(`[{"name":"title","type":"string","required":true},{"name":"section","type":"string","required":false}]`),
		"view", js(`{"layout":"tree","node":"index.md","foldersFirst":true}`))})
	e := settingsEnv(t, toJSON(settings, ""), "---\ntitle: Hello\n---\nBody\n")
	write(t, filepath.Join(e.dir, "src/content/posts/a/index.md"), "---\ntitle: A\n---\n")
	return e
}

func (e *env) createIn(folder *string, title string) (int, any) {
	body := obj("project", "site", "collection", "posts", "slug", "untitled", "branch", e.branch(),
		"fields", obj("title", title), "body", "Hi\n")
	if folder != nil {
		body.Set("folder", *folder)
	}
	return e.call("POST", "/api/content/entry", body)
}

func TestATreeCollectionListsEntriesInFolders(t *testing.T) {
	e := treeEnv(t, "{primary}.md")
	code, v := e.call("GET", "/api/content/entries?project=site&collection=posts", nil)
	expect(t, code, v, 200)
	var ids []string
	for _, x := range arr(dig(v, "entries")) {
		ids = append(ids, dig(x, "id").(string))
	}
	if !contains(ids, "a/index") || !contains(ids, "hello") {
		t.Fatal(ids)
	}
}

func TestANewEntryIsNamedInsideTheFolderItWasMadeFrom(t *testing.T) {
	e := treeEnv(t, "{primary}.md")
	code, v := e.createIn(strp("a"), "Nested Page")
	if code != 200 || dig(v, "id") != "a/nested-page" || !e.exists("src/content/posts/a/nested-page.md") {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.createIn(nil, "Top")
	if code != 200 || !e.exists("src/content/posts/top.md") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestALeadingSlashNamesTheEntryFromTheCollectionRoot(t *testing.T) {
	e := treeEnv(t, "/{year}/{primary}.md")
	code, v := e.createIn(strp("a"), "Hello Again")
	expect(t, code, v, 200)
	id := dig(v, "id").(string)
	year, name, _ := strings.Cut(id, "/")
	if name != "hello-again" || year != time.Now().UTC().Format("2006") || !e.exists("src/content/posts/"+id+".md") {
		t.Fatal(id)
	}
}

func TestAFolderThatLeavesTheCollectionIsRefused(t *testing.T) {
	e := treeEnv(t, "{primary}.md")
	for _, f := range []string{"../escape", "a/../..", "/abs", "a\\b", ".git", "a/.hidden", "My Docs/*", "GIT~1", "a:b", "trailing."} {
		code, v := e.createIn(strp(f), "Sneaky")
		if code != 400 || dig(v, "error", "message") != "invalid folder" {
			t.Fatalf("%s: %d %s", f, code, toJSON(v, ""))
		}
	}
	if e.exists("src/content/escape") || e.exists("src/content/posts/.git") || e.exists("src/content/posts/a/.hidden") {
		t.Fatal("wrote outside")
	}
	if code, v := e.createIn(strp("a"), "Sneaky"); code != 200 {
		t.Fatal(code, toJSON(v, ""))
	}
	for _, f := range []string{"Getting_Started/v1.2", "My Docs", "café", "_drafts"} {
		code, v := e.createIn(strp(f), "Sneaky")
		if code != 200 || dig(v, "id") != f+"/sneaky" {
			t.Fatalf("%s: %d %s", f, code, toJSON(v, ""))
		}
	}
}

func TestAnEmptyGeneratedSegmentIsRefused(t *testing.T) {
	e := treeEnv(t, "{fields.section}/{primary}.md")
	code, v := e.createIn(nil, "Orphan")
	if code != 400 || dig(v, "error", "message") != "The filename template did not produce a usable name" {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.call("POST", "/api/content/entry", obj("project", "site", "collection", "posts", "slug", "untitled",
		"branch", e.branch(), "fields", obj("title", "Orphan", "section", "Guides"), "body", "Hi\n"))
	if code != 200 || dig(v, "id") != "guides/orphan" {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestALeadingSlashStartsFromTheRootEvenWhenTheNameIsTyped(t *testing.T) {
	e := treeEnv(t, obj("template", "/{primary}.md", "field", "create"))
	code, v := e.call("POST", "/api/content/entry", obj("project", "site", "collection", "posts", "slug", "typed-name",
		"folder", "a", "branch", e.branch(), "fields", obj("title", "Whatever"), "body", "Hi\n"))
	if code != 200 || dig(v, "id") != "typed-name" || !e.exists("src/content/posts/typed-name.md") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestANewListFileIsNamedFromItsFirstItem(t *testing.T) {
	e := settingsEnv(t, `{"content":[{"name":"lists","path":"src/content/lists","kind":"json","list":true,
		"filename":"{primary}.json","fields":[{"name":"title","type":"string","required":true}]}]}`, "---\ntitle: Hello\n---\nBody\n")
	code, v := e.call("POST", "/api/content/entry", obj("project", "site", "collection", "lists", "slug", "untitled",
		"branch", e.branch(), "fields", NewObj(), "items", js(`[{"title":"My List"}]`)))
	if code != 200 || dig(v, "id") != "my-list" || !e.exists("src/content/lists/my-list.json") {
		t.Fatal(code, toJSON(v, ""))
	}
}
