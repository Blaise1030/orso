package content

// Port of the #[cfg(test)] tests in src/content/commit_message.rs.

import "testing"

func TestRendersPagesCmsTokens(t *testing.T) {
	tok := commitTokens{action: "create", path: "content/notes/hello.md", filename: "hello.md", name: "notes",
		owner: "acme", repo: "site", branch: "content/edit", userName: "Ada", userEmail: "ada@example.com"}
	for tpl, want := range map[string]string{
		"content: {action} {filename}":                                         "content: create hello.md",
		"{owner}/{repo}@{branch} by {userName} <{userEmail}>: {path} ({name})": "acme/site@content/edit by Ada <ada@example.com>: content/notes/hello.md (notes)",
		"x{unknown}y": "xy",
	} {
		if got := renderTemplate(tpl, tok); got != want {
			t.Fatal(got)
		}
	}
	rename := tokensForRename("notes", "content/notes/a.md", "content/notes/b.md")
	if got := renderTemplate("rename {oldPath} to {newPath} ({oldFilename}->{newFilename})", rename); got != "rename content/notes/a.md to content/notes/b.md (a.md->b.md)" {
		t.Fatal(got)
	}
}

func templates(create, update, del, rename string) *commitTemplates {
	p := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	return &commitTemplates{p(create), p(update), p(del), p(rename)}
}

func TestNodeCommitTemplatesOverrideSettings(t *testing.T) {
	global := commitSettings{templates: templates("global: {filename}", "global-update: {filename}", "", ""), allowCustomMessage: boolp(false), identity: strp("app")}
	node := commitSettings{templates: templates("node: {filename}", "", "", ""), allowCustomMessage: boolp(true), identity: strp("user")}
	r := mergeCommitSettings(global, &node)
	if got := contentCommitMessage(r, tokensForPath("create", "notes", "content/notes/hello.md"), nil); got != "node: hello.md" {
		t.Fatal(got)
	}
	if got := contentCommitMessage(r, tokensForPath("update", "notes", "content/notes/hello.md"), nil); got != "global-update: hello.md" {
		t.Fatal(got)
	}
	if !*r.allowCustomMessage || *r.identity != "user" {
		t.Fatal(r)
	}
}

func TestCustomMessageBeatsTemplateWhenAllowed(t *testing.T) {
	s := commitSettings{allowCustomMessage: boolp(true), templates: templates("", "content: {action} {filename}", "", "")}
	tok := tokensForPath("update", "notes", "a.md")
	if got := contentCommitMessage(s, tok, strp("  custom note  ")); got != "custom note" {
		t.Fatal(got)
	}
	if got := contentCommitMessage(s, tok, strp("   ")); got != "content: update a.md" {
		t.Fatal(got)
	}
}

func TestCustomMessageIgnoredWhenDisallowed(t *testing.T) {
	s := commitSettings{allowCustomMessage: boolp(false), templates: templates("", "content: {action} {filename}", "", "")}
	if got := contentCommitMessage(s, tokensForPath("update", "notes", "a.md"), strp("custom note")); got != "content: update a.md" {
		t.Fatal(got)
	}
}

func TestEmptyTemplateRenderFallsThroughToBuiltin(t *testing.T) {
	s := commitSettings{templates: templates("   {unknown}  ", "", "", "")}
	if got := contentCommitMessage(s, tokensForPath("create", "notes", "a.md"), nil); got != "" {
		t.Fatal(got)
	}
}

func TestMissingTemplateKeepsBuiltinSummary(t *testing.T) {
	if got := contentCommitMessage(commitSettings{}, tokensForPath("create", "notes", "a.md"), nil); got != "" {
		t.Fatal(got)
	}
}

func TestDeleteAndRenameTemplatesRenderAndNodeOverridesThem(t *testing.T) {
	global := commitSettings{templates: templates("", "", "global-del: {filename}", "global-ren: {oldFilename}->{newFilename}")}
	node := commitSettings{templates: templates("", "", "node-del: {path}", "node-ren: {action} {filename}")}
	r := mergeCommitSettings(global, &node)
	if got := contentCommitMessage(r, tokensForPath("delete", "notes", "content/notes/gone.md"), nil); got != "node-del: content/notes/gone.md" {
		t.Fatal(got)
	}
	if got := contentCommitMessage(r, tokensForRename("notes", "content/notes/a.md", "content/notes/b.md"), nil); got != "node-ren: rename b.md" {
		t.Fatal(got)
	}
}

func TestIdentityDoesNotChangeRenderedCommitMessage(t *testing.T) {
	tpl := templates("", "content: {action} {filename}", "", "")
	tok := tokensForPath("update", "notes", "a.md")
	a := contentCommitMessage(commitSettings{identity: strp("app"), templates: tpl}, tok, nil)
	u := contentCommitMessage(commitSettings{identity: strp("user"), templates: tpl}, tok, nil)
	if a != u || a != "content: update a.md" {
		t.Fatal(a, u)
	}
}
