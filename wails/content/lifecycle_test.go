package content

// Port of tests/content/content_lifecycle.rs. The History-restore halves call the checkpoints
// module's route (another package); here they check the parent commit is the base instead.

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const (
	blogHello  = "src/content/blog/en/hello.md"
	blogLaunch = "src/content/blog/en/launch.md"
	coverPNG   = "src/assets/blog/welcome/cover.png"
	diagramPNG = "src/assets/blog/welcome/diagram.png"
)

const welcomeSource = `---
title: Welcome to the blog
description: News, ideas, and updates from the Acme team.
pubDate: "2026-10-11"
coverImage: ../../../assets/blog/welcome/cover.png
coverAlt: A cover
tags: [news]
---

## Welcome

![Diagram](../../../assets/blog/welcome/diagram.png)
`

const launchSource = `---
title: Launch
description: Launch notes
pubDate: "2026-10-12"
# Related reading stays commented.
relatedPosts: [welcome]
---
Read [the welcome post](/blog/welcome) first.
`

func lifecycleEnv(t *testing.T, change bool) (*env, *previews, *events) {
	e, p, ev := previewEnv(t, change)
	write(t, filepath.Join(e.dir, coverPNG), "cover")
	write(t, filepath.Join(e.dir, diagramPNG), "diagram")
	write(t, filepath.Join(e.dir, blogWelcome), welcomeSource)
	write(t, filepath.Join(e.dir, blogLaunch), launchSource)
	run(t, e.dir, "add", "-A", "src")
	run(t, e.dir, "commit", "-qm", "fixture")
	return e, p, ev
}

func (e *env) rename(collection, id, slug string) (int, any) {
	hash := dig(e.read(collection, id), "hash")
	return e.call("POST", "/api/content/entry/rename", obj("project", "site", "collection", collection, "id", id,
		"slug", slug, "branch", e.branch(), "hash", hash))
}

func (e *env) delete(collection, id string) (int, any) {
	hash := dig(e.read(collection, id), "hash")
	return e.call("DELETE", "/api/content/entry", obj("project", "site", "collection", collection, "id", id,
		"branch", e.branch(), "hash", hash))
}

func (e *env) committed() []string {
	out := strings.Split(run(e.t, e.dir, "show", "--format=", "--name-only", "--no-renames", "HEAD"), "\n")
	sort.Strings(out)
	return out
}

// snapshot: every file under src with its bytes.
func (e *env) snapshot() map[string]string {
	out := map[string]string{}
	_ = filepath.Walk(filepath.Join(e.dir, "src"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(e.dir, p)
		if info.Mode()&os.ModeSymlink != 0 {
			out[rel] = "<symlink>"
		} else {
			out[rel] = string(must(os.ReadFile(p)))
		}
		return nil
	})
	return out
}

func (e *env) unchanged(before map[string]string, base string) {
	e.t.Helper()
	if !reflect.DeepEqual(e.snapshot(), before) {
		e.t.Fatal("files changed")
	}
	if base != "" && e.head() != base {
		e.t.Fatal("HEAD moved")
	}
}

func TestRenameAndDeleteRequireAnActiveChange(t *testing.T) {
	e, _, _ := lifecycleEnv(t, false)
	before := e.snapshot()
	for _, f := range []func() (int, any){
		func() (int, any) { return e.rename("blog", "launch", "renamed") },
		func() (int, any) { return e.delete("blog", "launch") },
	} {
		code, v := f()
		if code != 409 || dig(v, "error", "code") != "CHANGE_REQUIRED" {
			t.Fatal(code, toJSON(v, ""))
		}
	}
	e.unchanged(before, "")
}

func TestImpactReportsSchemaReferencesOwnedAssetsAndProseLinks(t *testing.T) {
	e, _, _ := lifecycleEnv(t, true)
	code, v := e.call("POST", "/api/content/entry/impact", obj("project", "site", "collection", "blog", "id", "welcome"))
	expect(t, code, v, 200)
	eqJSON(t, dig(v, "references"), `[{"collection":"blog","id":"launch","path":"`+blogLaunch+`","field":"relatedPosts"}]`)
	eqJSON(t, dig(v, "assets"), `["`+coverPNG+`","`+diagramPNG+`"]`)
	eqJSON(t, dig(v, "proseLinks"), `[{"collection":"blog","id":"launch","path":"`+blogLaunch+`","url":"/blog/welcome","line":8}]`)
}

func TestRenameRewritesReferencesAndOwnedAssetsInOneReversibleCheckpoint(t *testing.T) {
	e, _, ev := lifecycleEnv(t, true)
	write(t, filepath.Join(e.dir, "README.md"), "staged\n")
	run(t, e.dir, "add", "README.md")
	write(t, filepath.Join(e.dir, "README.md"), "staged then unstaged\n")
	write(t, filepath.Join(e.dir, "astro.config.mjs"), "// unstaged\n")
	staged := run(t, e.dir, "diff", "--cached", "--binary")
	unstaged := run(t, e.dir, "diff", "--binary")
	base := e.head()

	code, v := e.rename("blog", "welcome", "hello")
	expect(t, code, v, 200)
	if dig(v, "entry", "id") != "hello" || dig(v, "entry", "path") != blogHello || dig(v, "entry", "branch") != e.branch() {
		t.Fatal(toJSON(v, ""))
	}
	var ids []string
	for _, x := range arr(dig(v, "entries")) {
		ids = append(ids, dig(x, "id").(string))
	}
	if !contains(ids, "hello") || contains(ids, "welcome") {
		t.Fatal(ids)
	}
	if e.exists(blogWelcome) || e.exists("src/assets/blog/welcome") {
		t.Fatal("old files left")
	}
	if e.file(blogHello) != strings.ReplaceAll(welcomeSource, "assets/blog/welcome/", "assets/blog/hello/") {
		t.Fatal(e.file(blogHello))
	}
	if e.file("src/assets/blog/hello/cover.png") != "cover" {
		t.Fatal("cover")
	}
	if e.file(blogLaunch) != strings.Replace(launchSource, "[welcome]", "[hello]", 1) {
		t.Fatal(e.file(blogLaunch))
	}
	if run(t, e.dir, "rev-parse", "HEAD^") != base {
		t.Fatal("not one checkpoint")
	}
	want := []string{"src/assets/blog/hello/cover.png", "src/assets/blog/hello/diagram.png", coverPNG, diagramPNG, blogHello, blogLaunch, blogWelcome}
	if !reflect.DeepEqual(e.committed(), want) {
		t.Fatal(e.committed())
	}
	if run(t, e.dir, "diff", "--cached", "--binary") != staged || run(t, e.dir, "diff", "--binary") != unstaged {
		t.Fatal("unrelated changes lost")
	}
	if !ev.has("fs.change") || !ev.has("checkpoint.created") {
		t.Fatal(ev.kinds)
	}
	// Reversible: the parent checkpoint still holds the original files.
	if run(t, e.dir, "show", base+":"+blogWelcome) != strings.TrimSuffix(welcomeSource, "\n") {
		t.Fatal("base lost welcome")
	}
}

func TestDeleteRefusesReferencedEntriesAndRemovesEntryAndAssetsReversibly(t *testing.T) {
	e, _, _ := lifecycleEnv(t, true)
	before, base := e.snapshot(), e.head()
	code, v := e.delete("blog", "welcome")
	if code != 409 || reason(v) != "entry_referenced" || dig(arr(dig(v, "error", "details"))[0], "id") != "launch" {
		t.Fatal(code, toJSON(v, ""))
	}
	e.unchanged(before, base)
	code, v = e.delete("blog", "launch")
	expect(t, code, v, 200)
	code, v = e.delete("blog", "welcome")
	expect(t, code, v, 200)
	for _, x := range arr(dig(v, "entries")) {
		if dig(x, "id") == "welcome" {
			t.Fatal(toJSON(v, ""))
		}
	}
	if e.exists(blogWelcome) || e.exists("src/assets/blog/welcome") {
		t.Fatal("left behind")
	}
	if !reflect.DeepEqual(e.committed(), []string{coverPNG, diagramPNG, blogWelcome}) {
		t.Fatal(e.committed())
	}
	if run(t, e.dir, "status", "--porcelain", "--", "src") != "" {
		t.Fatal("dirty")
	}
	if left := must(os.ReadDir(filepath.Join(e.dir, "src/assets/blog"))); len(left) != 0 {
		t.Fatal(left)
	}
	if run(t, e.dir, "show", "HEAD^:"+coverPNG) != "cover" {
		t.Fatal("parent lost cover")
	}
}

func TestRenameIsAllOrNothingWhenAReferenceFailsValidation(t *testing.T) {
	e, _, _ := lifecycleEnv(t, true)
	write(t, filepath.Join(e.dir, "src/content/blog/en/broken.md"), "---\ntitle: Broken\npubDate: \"2026-10-12\"\nrelatedPosts: [welcome]\n---\n")
	run(t, e.dir, "add", "-A", "src")
	run(t, e.dir, "commit", "-qm", "broken")
	before, base := e.snapshot(), e.head()
	code, v := e.rename("blog", "welcome", "hello")
	if code != 422 || reason(v) != "invalid_schema" || !strings.Contains(dig(v, "error", "message").(string), "blog/broken") {
		t.Fatal(code, toJSON(v, ""))
	}
	e.unchanged(before, base)
}

func TestFailedCheckpointRollsBackRenameAndDelete(t *testing.T) {
	e, _, _ := lifecycleEnv(t, true)
	before, base := e.snapshot(), e.head()
	lock := filepath.Join(e.dir, ".git/index.lock")
	write(t, lock, "")
	for _, f := range []func() (int, any){
		func() (int, any) { return e.rename("blog", "welcome", "hello") },
		func() (int, any) { return e.delete("blog", "launch") },
	} {
		code, v := f()
		if code != 500 || dig(v, "error", "code") != "GIT_ERR" || !strings.Contains(dig(v, "error", "message").(string), "cannot lock project index") {
			t.Fatal(code, toJSON(v, ""))
		}
		if asObj(dig(v, "error")).Has("reason") {
			t.Fatal(toJSON(v, ""))
		}
		e.unchanged(before, "")
	}
	must(0, os.Remove(lock))
	if e.head() != base || run(t, e.dir, "status", "--porcelain", "--", "src") != "" {
		t.Fatal("not rolled back")
	}
}

func TestRenameRejectsStaleBranchDuplicateAndInvalidSlugs(t *testing.T) {
	e, _, _ := lifecycleEnv(t, true)
	before := e.snapshot()
	entry := e.read("blog", "welcome")
	body := obj("project", "site", "collection", "blog", "id", "welcome", "slug", "hello", "branch", e.branch(), "hash", "0")
	code, v := e.call("POST", "/api/content/entry/rename", body)
	if code != 409 || reason(v) != "stale_content" {
		t.Fatal(code, toJSON(v, ""))
	}
	body.Set("hash", dig(entry, "hash"))
	body.Set("branch", "content/other")
	code, v = e.call("POST", "/api/content/entry/rename", body)
	if code != 409 || reason(v) != "branch_changed" {
		t.Fatal(code, toJSON(v, ""))
	}
	del := body.Clone()
	del.Delete("slug")
	code, v = e.call("DELETE", "/api/content/entry", del)
	if code != 409 || reason(v) != "branch_changed" {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.rename("blog", "welcome", "launch")
	if code != 409 || reason(v) != "duplicate_slug" {
		t.Fatal(code, toJSON(v, ""))
	}
	for _, slug := range []string{"Bad Slug", "../escape", "welcome"} {
		code, v := e.rename("blog", "welcome", slug)
		if code != 400 || reason(v) != "invalid_slug" {
			t.Fatalf("%s: %d %s", slug, code, toJSON(v, ""))
		}
	}
	e.unchanged(before, "")
}

func TestRenameWithoutAReadyPreviewChangesNothing(t *testing.T) {
	e, p, _ := lifecycleEnv(t, true)
	before, base := e.snapshot(), e.head()
	hash := dig(e.read("blog", "welcome"), "hash")
	p.stop()
	code, v := e.call("POST", "/api/content/entry/rename", obj("project", "site", "collection", "blog", "id", "welcome",
		"slug", "hello", "branch", e.branch(), "hash", hash))
	if code != 502 || dig(v, "error", "code") != "DEVSERVER_ERR" || dig(v, "error", "message") != PreviewSaveReason {
		t.Fatal(code, toJSON(v, ""))
	}
	e.unchanged(before, base)
}

func TestSymlinkedOwnedAssetDirectoryIsRejectedWithoutTouchingOutside(t *testing.T) {
	e, _, _ := lifecycleEnv(t, true)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret.png"), "secret")
	owned := filepath.Join(e.dir, "src/assets/blog/launch")
	must(0, os.Symlink(outside, owned))
	before, base := e.snapshot(), e.head()
	for _, f := range []func() (int, any){
		func() (int, any) { return e.rename("blog", "launch", "renamed") },
		func() (int, any) { return e.delete("blog", "launch") },
	} {
		code, v := f()
		if code != 403 || reason(v) != "unsafe_path" {
			t.Fatal(code, toJSON(v, ""))
		}
	}
	code, v := e.call("POST", "/api/content/entry/impact", obj("project", "site", "collection", "blog", "id", "launch"))
	if code != 403 {
		t.Fatal(code, toJSON(v, ""))
	}
	must(0, os.Remove(owned))
	link := filepath.Join(e.dir, "src/assets/blog/welcome/link.png")
	must(0, os.Symlink(filepath.Join(outside, "secret.png"), link))
	code, v = e.rename("blog", "welcome", "hello")
	if code != 403 || reason(v) != "unsafe_path" {
		t.Fatal(code, toJSON(v, ""))
	}
	must(0, os.Remove(link))
	must(0, os.Symlink(outside, owned))
	e.unchanged(before, base)
	if list := must(os.ReadDir(outside)); len(list) != 1 || string(must(os.ReadFile(filepath.Join(outside, "secret.png")))) != "secret" {
		t.Fatal("outside touched")
	}
}

func TestRenameSettingsBackedWithoutPreview(t *testing.T) {
	e := settingsEnv(t, `{"content":[{"name":"notes","path":"src/content/notes","pattern":"*.md","kind":"markdown",
		"fields":[{"name":"title","type":"string","required":true},{"name":"body","type":"rich-text"}]}]}`, "")
	write(t, filepath.Join(e.dir, "src/content/notes/hello.md"), "---\ntitle: Hello\n---\nBody\n")
	run(t, e.dir, "add", "-A")
	run(t, e.dir, "commit", "-qm", "notes")
	before := e.file("src/content/notes/hello.md")
	code, v := e.rename("notes", "hello", "renamed")
	expect(t, code, v, 200)
	if e.exists("src/content/notes/hello.md") || e.file("src/content/notes/renamed.md") != before || dig(v, "entry", "id") != "renamed" {
		t.Fatal(toJSON(v, ""))
	}
	if c := e.committed(); !contains(c, "src/content/notes/hello.md") && !contains(c, "src/content/notes/renamed.md") {
		t.Fatal(c)
	}
}
