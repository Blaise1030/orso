package content

// Content commit subjects from `settings.commit` templates and per-node `commit` overrides
// (src/content/commit_message.rs), and the scoped commit that records a content change.

import (
	"path"
	"strconv"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// commitTokens are the values a content commit template may use.
type commitTokens struct {
	action, path, filename                         string
	oldPath, newPath, oldFilename, newFilename     *string
	name, owner, repo, branch, userName, userEmail string
}

func tokensForPath(action, name, rel string) commitTokens {
	return commitTokens{action: action, path: rel, filename: path.Base(rel), name: name}
}

func tokensForRename(name, oldRel, newRel string) commitTokens {
	of, nf := path.Base(oldRel), path.Base(newRel)
	return commitTokens{action: "rename", path: newRel, filename: nf, oldPath: &oldRel, newPath: &newRel,
		oldFilename: &of, newFilename: &nf, name: name}
}

func (t commitTokens) lookup(key string) string {
	opt := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	switch key {
	case "action":
		return t.action
	case "path":
		return t.path
	case "filename":
		return t.filename
	case "oldPath":
		return opt(t.oldPath)
	case "newPath":
		return opt(t.newPath)
	case "oldFilename":
		return opt(t.oldFilename)
	case "newFilename":
		return opt(t.newFilename)
	case "name":
		return t.name
	case "owner":
		return t.owner
	case "repo":
		return t.repo
	case "branch":
		return t.branch
	case "userName":
		return t.userName
	case "userEmail":
		return t.userEmail
	}
	return ""
}

// renderTemplate replaces {token} placeholders; unknown tokens become empty, and a { with no
// closing } stays as written.
func renderTemplate(template string, t commitTokens) string {
	var b strings.Builder
	rest := template
	for {
		start := strings.Index(rest, "{")
		if start < 0 {
			break
		}
		b.WriteString(rest[:start])
		after := rest[start+1:]
		end := strings.Index(after, "}")
		if end < 0 {
			b.WriteByte('{')
			rest = after
			continue
		}
		b.WriteString(t.lookup(after[:end]))
		rest = after[end+1:]
	}
	b.WriteString(rest)
	return b.String()
}

// mergeCommitSettings: a node's `commit` overrides the matching parts of the project's.
func mergeCommitSettings(global commitSettings, node *commitSettings) commitSettings {
	if node == nil {
		return global
	}
	or := func(a, b *string) *string {
		if a != nil {
			return a
		}
		return b
	}
	out := commitSettings{identity: or(node.identity, global.identity), allowCustomMessage: node.allowCustomMessage}
	if out.allowCustomMessage == nil {
		out.allowCustomMessage = global.allowCustomMessage
	}
	g, n := global.templates, node.templates
	if g == nil {
		g = &commitTemplates{}
	}
	if n == nil {
		n = &commitTemplates{}
	}
	out.templates = &commitTemplates{or(n.create, g.create), or(n.update, g.update), or(n.delete, g.delete), or(n.rename, g.rename)}
	return out
}

func (c commitSettings) templateFor(action string) *string {
	if c.templates == nil {
		return nil
	}
	switch action {
	case "create":
		return c.templates.create
	case "update":
		return c.templates.update
	case "delete":
		return c.templates.delete
	case "rename":
		return c.templates.rename
	}
	return nil
}

// contentCommitMessage: the custom message (only when allowCustomMessage is on), else the
// rendered template, else "" so the caller keeps its built-in `checkpoint:` summary.
func contentCommitMessage(s commitSettings, t commitTokens, custom *string) string {
	if s.allowsCustomMessage() && custom != nil {
		if c := strings.TrimSpace(*custom); c != "" {
			return c
		}
	}
	if tpl := s.templateFor(t.action); tpl != nil {
		return strings.TrimSpace(renderTemplate(*tpl, t))
	}
	return ""
}

// commitSettingsFor: the project's commit settings with collection's node override.
func commitSettingsFor(root, collection string) commitSettings {
	s, err := loadSettings(root)
	if err != nil {
		return commitSettings{}
	}
	var node *commitSettings
	if n := findNode(s.content, collection); n != nil {
		if v, ok := n.Get("commit"); ok {
			if c, err := parseCommitSettings(v); err == nil {
				node = &c
			}
		}
	}
	return mergeCommitSettings(s.commit, node)
}

// checkpoint is a created commit, for the checkpoint.created event.
type madeCheckpoint struct {
	sha, summary, author string
	ts                   int64
}

// commitSelected commits only paths with message (prefixed `checkpoint: ` when prefix is
// set), through platform.CheckpointPaths so the user's index and other files are left alone.
// Returns nil when nothing changed.
func commitSelected(root, message string, paths []string, prefix bool) (*madeCheckpoint, error) {
	before, _ := platform.Run(root, "rev-parse", "-q", "--verify", "HEAD")
	if err := platform.CheckpointPaths(root, message, paths); err != nil {
		return nil, err
	}
	after, err := platform.Run(root, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(after) == strings.TrimSpace(before) {
		return nil, nil
	}
	if !prefix {
		// shortcut: platform has no CommitPaths without the `checkpoint:` prefix, so the commit
		// is rewritten with the template's subject (same tree and parent; index untouched). Use
		// a platform.CommitPaths once it exists.
		l := platform.Lock(root)
		l.Lock()
		err := func() error {
			head := strings.TrimSpace(after)
			sha, err := platform.Run(root, "commit-tree", head+"^{tree}", "-p", head+"^", "-m", message)
			if err != nil {
				return err
			}
			_, err = platform.Run(root, "update-ref", "-m", message, "HEAD", strings.TrimSpace(sha), head)
			return err
		}()
		l.Unlock()
		if err != nil {
			return nil, err
		}
	}
	out, err := platform.Run(root, "log", "-1", "--format=%H%x00%s%x00%an%x00%at")
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x00", 4)
	if len(parts) < 4 {
		return nil, platform.GitErr("unexpected git log output")
	}
	ts, _ := strconv.ParseInt(parts[3], 10, 64)
	return &madeCheckpoint{sha: parts[0], summary: parts[1], author: parts[2], ts: ts}, nil
}

// contentCommit is a content create/update/rename/delete commit.
type contentCommit struct {
	project, collection, branch, fallback string
	tokens                                commitTokens
	custom                                *string
	paths                                 []string
}

// commitContent commits the paths with a template or custom message when configured, else the
// built-in `checkpoint: <fallback>` summary.
func (h handlers) commitContent(root string, c contentCommit) (*madeCheckpoint, error) {
	s := commitSettingsFor(root, c.collection)
	t := c.tokens
	t.branch = c.branch
	if p, err := h.projects.Get(c.project); err == nil {
		if owner, repo, ok := strings.Cut(p.Repo, "/"); ok {
			t.owner, t.repo = owner, repo
		}
	}
	if h.deps.Identity != nil {
		t.userName, t.userEmail = h.deps.Identity.Identity()
	}
	if msg := contentCommitMessage(s, t, c.custom); msg != "" {
		return commitSelected(root, msg, c.paths, false)
	}
	return commitSelected(root, c.fallback, c.paths, true)
}

// emitCheckpoint announces a created checkpoint so History refreshes.
func (h handlers) emitCheckpoint(project string, cp *madeCheckpoint) {
	if cp != nil {
		h.emit("checkpoint.created", map[string]any{"projectId": project, "sha": cp.sha, "summary": cp.summary,
			"author": cp.author, "ts": cp.ts, "avatarUrl": nil})
	}
}

func (h handlers) emit(kind string, fields map[string]any) {
	if h.deps.Events != nil {
		h.deps.Events.Emit(kind, fields)
	}
}
