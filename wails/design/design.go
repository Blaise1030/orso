// Package design is a Go port of src/design: the project's DESIGN.md, YAML front matter
// (design tokens) plus a Markdown body, behind GET/PUT /api/design.
//
// Tokens stay a yaml.Node mapping end to end so key order (and keys the editor does not know)
// survive a round trip. Saves follow the content-edit rules: an active change, the branch the
// editor opened, and the hash of the file it read.
package design

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/platform"
	"gopkg.in/yaml.v3"
)

const designFile = "DESIGN.md"

// maxFileBytes matches src/fs.rs MAX_FILE_BYTES.
const maxFileBytes = 5 * 1024 * 1024

// Service serves /api/design. Projects maps a project id to its directory.
type Service struct {
	Projects platform.Projects
	Starter  []byte // the template's DESIGN.md, offered when a project has none

	locks sync.Map // project root -> *sync.Mutex
}

type Doc struct {
	Exists  bool            `json:"exists"`
	Tokens  json.RawMessage `json:"tokens"`
	Body    string          `json:"body"`
	Hash    *string         `json:"hash,omitempty"`
	Branch  string          `json:"branch"`
	Starter *Starter        `json:"starter,omitempty"`
}

type Starter struct {
	Tokens json.RawMessage `json:"tokens"`
	Body   string          `json:"body"`
}

type saveRequest struct {
	Project *string         `json:"project"`
	Branch  *string         `json:"branch"`
	Hash    *string         `json:"hash"` // nil only when creating the file
	Tokens  json.RawMessage `json:"tokens"`
	Body    *string         `json:"body"`
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var doc *Doc
	var err error
	switch r.Method {
	case http.MethodGet:
		var project string
		if project, err = platform.Query(r, "project"); err == nil {
			doc, err = s.read(project)
		}
	case http.MethodPut:
		var req saveRequest
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil || req.Project == nil || req.Branch == nil || req.Tokens == nil || req.Body == nil {
			err = platform.BadReq(fmt.Sprintf("expected JSON body {project, branch, hash?, tokens, body}: %v", e))
		} else {
			doc, err = s.save(req)
		}
	default:
		err = &platform.Error{Status: http.StatusMethodNotAllowed, Code: "BADREQ", Message: "method not allowed"}
	}
	platform.Reply(w, http.StatusOK, doc, err)
}

func (s *Service) root(project string) (string, error) {
	p, err := s.Projects.Get(project)
	return p.Dir, err
}

func (s *Service) read(project string) (*Doc, error) {
	root, err := s.root(project)
	if err != nil {
		return nil, err
	}
	path, err := resolve(root, designFile)
	if err != nil {
		return nil, err
	}
	branch := platform.CurrentBranch(root)
	if _, err := os.Lstat(path); err != nil {
		starter, err := s.starter()
		if err != nil {
			return nil, err
		}
		return &Doc{Tokens: json.RawMessage("{}"), Branch: branch, Starter: starter}, nil
	}
	source, err := readCurrent(path)
	if err != nil {
		return nil, err
	}
	tokens, body, err := split(source)
	if err != nil {
		return nil, withSource(err, source)
	}
	j, err := tokensJSON(tokens)
	if err != nil {
		return nil, invalid(err)
	}
	h := hash(source)
	return &Doc{Exists: true, Tokens: j, Body: body, Hash: &h, Branch: branch}, nil
}

func (s *Service) starter() (*Starter, error) {
	if s.Starter == nil {
		return nil, nil
	}
	tokens, body, err := split(string(s.Starter))
	if err != nil {
		return nil, err
	}
	j, err := tokensJSON(tokens)
	if err != nil {
		return nil, invalid(err)
	}
	return &Starter{Tokens: j, Body: body}, nil
}

func (s *Service) save(req saveRequest) (*Doc, error) {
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
	tokens, err := tokensFromJSON(req.Tokens)
	if err != nil {
		return nil, err
	}
	source, err := render(tokens, *req.Body)
	if err != nil {
		return nil, err
	}
	path, err := resolve(root, designFile)
	if err != nil {
		return nil, err
	}
	var old *string
	mode := fs.FileMode(0o644)
	meta, statErr := os.Lstat(path)
	switch {
	case statErr != nil && req.Hash == nil:
	case statErr == nil && req.Hash != nil && meta.Mode().IsRegular():
		text, err := readCurrent(path)
		if err != nil {
			return nil, err
		}
		if hash(text) != *req.Hash {
			return nil, stale()
		}
		// Never overwrite a document that does not parse; it must be repaired by hand.
		if _, _, err := split(text); err != nil {
			return nil, withSource(err, text)
		}
		old, mode = &text, meta.Mode().Perm()
	default:
		return nil, stale()
	}
	if err := writeAtomic(path, []byte(source), mode); err != nil {
		return nil, err
	}
	// Like content saves: a failed checkpoint must not leave an uncheckpointed write.
	// shortcut: no checkpoint.created event (the mock has no event bus yet), so History won't refresh live.
	if err := platform.CheckpointPaths(root, "Updated design", []string{designFile}); err != nil {
		var undo error
		if old != nil {
			undo = writeAtomic(path, []byte(*old), mode)
		} else {
			undo = os.Remove(path)
		}
		if undo != nil {
			return nil, platform.IOErr(fmt.Sprintf("%s; rollback failed, check these paths: %s: %v", err.Error(), path, undo))
		}
		return nil, err
	}
	return s.read(*req.Project)
}

// split separates front-matter tokens from the body. Front matter is present only when the
// source starts with "---\n" and a later line is exactly "---"; the first such line closes it,
// so a horizontal rule in the body is left alone.
func split(source string) (*yaml.Node, string, error) {
	var rest string
	switch {
	case strings.HasPrefix(source, "---\r\n"):
		rest = source[5:]
	case strings.HasPrefix(source, "---\n"):
		rest = source[4:]
	default:
		return emptyMap(), source, nil
	}
	for pos := 0; pos < len(rest); {
		line := rest[pos:]
		if i := strings.IndexByte(line, '\n'); i >= 0 {
			line = line[:i+1]
		}
		text := line
		if strings.HasSuffix(text, "\r\n") {
			text = text[:len(text)-2]
		} else if strings.HasSuffix(text, "\n") {
			text = text[:len(text)-1]
		}
		if text == "---" {
			var doc yaml.Node
			if err := yaml.Unmarshal([]byte(rest[:pos]), &doc); err != nil {
				return nil, "", invalid(err)
			}
			if doc.Kind == 0 || len(doc.Content) == 0 {
				return emptyMap(), rest[pos+len(line):], nil
			}
			switch n := doc.Content[0]; {
			case n.Kind == yaml.MappingNode:
				return n, rest[pos+len(line):], nil
			case n.Kind == yaml.ScalarNode && n.Tag == "!!null":
				return emptyMap(), rest[pos+len(line):], nil
			}
			return nil, "", invalid("expected a mapping")
		}
		pos += len(line)
	}
	return emptyMap(), source, nil
}

// render is the inverse of split: no tokens means no front matter, unless the body itself
// opens with a "---" line, which would otherwise be read back as front matter.
func render(tokens *yaml.Node, body string) (string, error) {
	if len(tokens.Content) == 0 {
		if strings.HasPrefix(body, "---\n") || strings.HasPrefix(body, "---\r\n") {
			return "---\n---\n" + body, nil
		}
		return body, nil
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(tokens); err != nil {
		return "", invalid(err)
	}
	_ = enc.Close()
	return "---\n" + b.String() + "---\n" + body, nil
}

func emptyMap() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }

// tokensJSON writes a YAML node as JSON, keeping mapping order.
func tokensJSON(n *yaml.Node) (json.RawMessage, error) {
	var b bytes.Buffer
	if err := writeJSON(n, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeJSON(n *yaml.Node, b *bytes.Buffer) error {
	switch n.Kind {
	case yaml.AliasNode:
		return writeJSON(n.Alias, b)
	case yaml.MappingNode, yaml.SequenceNode:
		open, close, step := byte('['), byte(']'), 1
		if n.Kind == yaml.MappingNode {
			open, close, step = '{', '}', 2
		}
		b.WriteByte(open)
		for i := 0; i < len(n.Content); i += step {
			if i > 0 {
				b.WriteByte(',')
			}
			if step == 2 {
				key, _ := json.Marshal(n.Content[i].Value)
				b.Write(key)
				b.WriteByte(':')
			}
			if err := writeJSON(n.Content[i+step-1], b); err != nil {
				return err
			}
		}
		b.WriteByte(close)
		return nil
	default:
		var v any
		if err := n.Decode(&v); err != nil {
			return err
		}
		j, err := json.Marshal(v)
		if err != nil {
			return err
		}
		b.Write(j)
		return nil
	}
}

// tokensFromJSON reads a JSON object into a YAML mapping, keeping key order.
func tokensFromJSON(raw json.RawMessage) (*yaml.Node, error) {
	if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] != '{' {
		return nil, platform.BadReq("tokens must be an object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	n, err := readNode(dec)
	if err != nil {
		return nil, platform.BadReq("tokens: " + err.Error())
	}
	return n, nil
}

func readNode(dec *json.Decoder) (*yaml.Node, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	scalar := func(tag, value string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
	}
	switch v := t.(type) {
	case json.Delim:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		if v == '{' {
			n = emptyMap()
		}
		for dec.More() {
			if v == '{' {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				n.Content = append(n.Content, scalar("!!str", k.(string)))
			}
			child, err := readNode(dec)
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, child)
		}
		_, err := dec.Token() // closing delimiter
		return n, err
	case string:
		return scalar("!!str", v), nil
	case json.Number:
		if strings.ContainsAny(v.String(), ".eE") {
			return scalar("!!float", v.String()), nil
		}
		return scalar("!!int", v.String()), nil
	case bool:
		return scalar("!!bool", fmt.Sprint(v)), nil
	default:
		return scalar("!!null", "null"), nil
	}
}

func hash(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

// resolve finds name under the canonical root, refusing a symlink or non-regular file
// (src/content/mutation.rs resolve, for the single-component paths this package uses).
func resolve(root, name string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", platform.FromIO(err)
	}
	canon, err := filepath.EvalSymlinks(abs)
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

// requireContentChange: content edits need an active change, and it must be the branch the
// editor opened.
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

func invalid(cause any) error {
	return platform.BadReq(fmt.Sprintf("DESIGN.md front matter is invalid: %v", cause)).WithReason("invalid_design")
}

// withSource attaches the raw source to an invalid_design error so the tab can show it read-only.
func withSource(err error, source string) error {
	if e, ok := err.(*platform.Error); ok {
		e.WithDetails([]any{map[string]any{"path": []string{"source"}, "message": source}})
	}
	return err
}
