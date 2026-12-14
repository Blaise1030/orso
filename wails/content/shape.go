package content

// Port of the read-side helpers in src/content/shape.rs: patterns, ids and document parsing.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

func inferKind(patternOrPath string) string {
	name := patternOrPath[strings.LastIndex(patternOrPath, "/")+1:]
	switch {
	case strings.HasSuffix(name, ".mdx"):
		return "mdx"
	case strings.HasSuffix(name, ".json"):
		return "json"
	case strings.HasSuffix(name, ".yml"), strings.HasSuffix(name, ".yaml"):
		return "yaml"
	case strings.HasSuffix(name, ".toml"):
		return "toml"
	case strings.HasSuffix(name, ".csv"):
		return "datagrid"
	}
	return "markdown"
}

func defaultPattern(kind string) string {
	switch kind {
	case "mdx":
		return "*.mdx"
	case "json":
		return "*.json"
	case "yaml":
		return "*.yml"
	case "toml":
		return "*.toml"
	case "datagrid":
		return "*.csv"
	case "code", "raw":
		return "*.txt"
	}
	return "*.md"
}

// kindForFormat: format plus an optional kind must agree. Frontmatter formats are markdown,
// unless kind is explicitly mdx.
func kindForFormat(format string, kind *string) (string, error) {
	var implied string
	switch format {
	case "yaml-frontmatter", "json-frontmatter", "toml-frontmatter":
		implied = "markdown"
	case "yaml", "json", "toml", "datagrid", "code", "raw":
		implied = format
	default:
		return "", errorf("format %s is not supported", quote(format))
	}
	switch {
	case kind == nil:
		return implied, nil
	case *kind == "mdx" && implied == "markdown":
		return "mdx", nil
	case *kind == implied:
		return implied, nil
	}
	return "", errorf("kind %s does not match format %s", quote(*kind), quote(format))
}

func listFormatOK(kind string, format *string) bool {
	if format != nil {
		return *format == "json" || *format == "yaml" || *format == "datagrid"
	}
	return kind == "json" || kind == "yaml" || kind == "datagrid"
}

func patternOK(kind, pattern string, subfolders bool) bool {
	if pattern == "" || strings.ContainsAny(pattern, "\x00\\") || strings.Contains(pattern, "..") {
		return false
	}
	recursive := strings.HasPrefix(pattern, "**/")
	if recursive && !subfolders {
		return false
	}
	body := strings.TrimPrefix(pattern, "**/")
	literal := func(exts ...string) bool {
		if recursive || strings.Contains(body, "*") {
			return false
		}
		for _, e := range exts {
			if strings.HasSuffix(body, e) {
				return true
			}
		}
		return false
	}
	switch kind {
	case "json":
		return body == "*.json" || literal(".json")
	case "markdown":
		return body == "*.md"
	case "mdx":
		return body == "*.mdx"
	case "yaml":
		return body == "*.yml" || body == "*.yaml" || literal(".yml", ".yaml")
	case "toml":
		return body == "*.toml" || literal(".toml")
	case "datagrid":
		return body == "*.csv" || literal(".csv")
	case "code", "raw":
		return simpleGlob(body, recursive)
	}
	return false
}

func simpleGlob(body string, recursive bool) bool {
	if ext, ok := strings.CutPrefix(body, "*."); ok {
		if ext == "" {
			return false
		}
		for _, c := range ext {
			if !(c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9')) {
				return false
			}
		}
		return true
	}
	return !recursive && !strings.Contains(body, "*") && !strings.Contains(body, "/") && strings.Contains(body, ".")
}

// listed: whether rel (relative to the collection directory) is an entry of pattern.
func listed(rel, pattern string, subfolders bool, exclude []string) bool {
	if rel == "" {
		return false
	}
	for _, p := range strings.Split(rel, "/") {
		if p == "." || p == ".." {
			return false
		}
	}
	name := rel[strings.LastIndex(rel, "/")+1:]
	for _, e := range exclude {
		if e == name || e == rel {
			return false
		}
	}
	nested := strings.Contains(rel, "/")
	recursive := subfolders || strings.HasPrefix(pattern, "**/")
	if nested && !recursive {
		return false
	}
	body := strings.TrimPrefix(pattern, "**/")
	if ext, ok := strings.CutPrefix(body, "*"); ok {
		return strings.HasPrefix(ext, ".") && strings.HasSuffix(name, ext)
	}
	return !nested && name == body
}

// idOf: entry id for a collection-relative path; folders stay, the extension goes.
func idOf(rel string) string {
	dir, name := "", rel
	if at := strings.LastIndex(rel, "/"); at >= 0 {
		dir, name = rel[:at], rel[at+1:]
	}
	stem := name
	if at := strings.LastIndex(name, "."); at > 0 {
		stem = name[:at]
	}
	if dir == "" {
		return stem
	}
	return dir + "/" + stem
}

type delimiters struct{ open, close string }

func delimitersOf(v any, present bool) (*delimiters, error) {
	if !present {
		return nil, nil
	}
	ok := func(x any) (string, bool) {
		s, isStr := asStr(x)
		return s, isStr && s != "" && !strings.Contains(s, "\n")
	}
	if s, good := ok(v); good {
		return &delimiters{s, s}, nil
	}
	if items, isArr := asArr(v); isArr && len(items) == 2 {
		open, good1 := ok(items[0])
		closing, good2 := ok(items[1])
		if !good1 || !good2 {
			return nil, errorf("delimiters must be non-empty strings")
		}
		return &delimiters{open, closing}, nil
	}
	return nil, errorf("delimiters must be a string or a pair of strings")
}

func splitFrontmatter(source, open, close string) (fm, body string, ok bool) {
	lines := strings.SplitAfter(source, "\n")
	if len(lines) == 0 || source == "" || strings.TrimRight(lines[0], "\r\n") != open {
		return "", "", false
	}
	start := len(lines[0])
	at := start
	for _, line := range lines[1:] {
		if line == "" {
			break
		}
		if strings.TrimRight(line, "\r\n") == close {
			return source[start:at], source[at+len(line):], true
		}
		at += len(line)
	}
	return "", "", false
}

func effectiveFormat(kind string, format *string) string {
	if format != nil {
		return *format
	}
	switch kind {
	case "json", "yaml", "toml", "datagrid", "code", "raw":
		return kind
	}
	return "yaml-frontmatter"
}

// parseDocument splits source into fields and body; fields are null when they don't parse.
func parseDocument(kind string, format *string, delims *delimiters, source string) (any, string) {
	open, close := "---", "---"
	if delims != nil {
		open, close = delims.open, delims.close
	}
	orNull := func(v any, err error) any {
		if err != nil {
			return nil
		}
		return v
	}
	switch effectiveFormat(kind, format) {
	case "json":
		return orNull(parseJSON([]byte(source))), ""
	case "yaml":
		return orNull(parseYAML(source)), ""
	case "toml":
		return orNull(parseTOMLErr(source)), ""
	case "datagrid":
		return parseCSV(source), ""
	case "code", "raw":
		return NewObj(), source
	case "json-frontmatter":
		if fm, body, ok := splitFrontmatter(source, open, close); ok {
			return orNull(parseJSON([]byte(fm))), body
		}
		return nil, source
	case "toml-frontmatter":
		if fm, body, ok := splitFrontmatter(source, open, close); ok {
			return orNull(parseTOMLErr(fm)), body
		}
		return nil, source
	}
	if fm, body, ok := splitFrontmatter(source, open, close); ok {
		return orNull(parseYAML(fm)), body
	}
	return nil, source
}

func parseCSV(source string) []any {
	rows := csvRows(source)
	out := []any{}
	if len(rows) == 0 || len(rows[0]) == 0 {
		return out
	}
	header := rows[0]
	for _, row := range rows[1:] {
		empty := true
		for _, c := range row {
			empty = empty && c == ""
		}
		if empty {
			continue
		}
		o := NewObj()
		for i, key := range header {
			if key == "" {
				continue
			}
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			o.Set(key, cell)
		}
		out = append(out, o)
	}
	return out
}

func csvRows(source string) [][]string {
	var rows [][]string
	var row []string
	var cell strings.Builder
	quoted := false
	rs := []rune(source)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if quoted {
			if c == '"' {
				if i+1 < len(rs) && rs[i+1] == '"' {
					i++
					cell.WriteRune('"')
				} else {
					quoted = false
				}
			} else {
				cell.WriteRune(c)
			}
			continue
		}
		switch {
		case c == '"' && cell.Len() == 0:
			quoted = true
		case c == ',':
			row = append(row, cell.String())
			cell.Reset()
		case c == '\n':
			row = append(row, cell.String())
			cell.Reset()
			rows = append(rows, row)
			row = nil
		case c == '\r':
		default:
			cell.WriteRune(c)
		}
	}
	if cell.Len() > 0 || len(row) > 0 {
		rows = append(rows, append(row, cell.String()))
	}
	return rows
}

// documentKind: kinds that store a structured document and have no Markdown body.
func documentKind(kind string) bool {
	return kind == "json" || kind == "yaml" || kind == "toml" || kind == "datagrid"
}

// renderDocument is the inverse of parseDocument.
func renderDocument(kind string, format *string, delims *delimiters, fields any, body string) (string, error) {
	open, close := "---", "---"
	if delims != nil {
		open, close = delims.open, delims.close
	}
	f := effectiveFormat(kind, format)
	switch f {
	case "json", "yaml", "toml", "datagrid":
		if body != "" {
			names := map[string]string{"json": "JSON", "yaml": "YAML", "toml": "TOML", "datagrid": "datagrid"}
			return "", errorf("%s entries have no body", names[f])
		}
	}
	switch f {
	case "json":
		return toJSON(fields, "  ") + "\n", nil
	case "yaml":
		return toYAML(fields)
	case "toml":
		return toTOML(fields)
	case "datagrid":
		rows, ok := asArr(fields)
		if !ok {
			rows = []any{}
			if o := asObj(fields); o != nil {
				rows = []any{o}
			}
		}
		return writeCSV(rows), nil
	case "code", "raw":
		return body, nil
	}
	m := asObj(fields)
	if m == nil {
		return "", errorf("frontmatter entries are objects")
	}
	var fm string
	switch f {
	case "json-frontmatter":
		fm = toJSON(m, "  ")
	case "toml-frontmatter":
		var err error
		if fm, err = toTOML(m); err != nil {
			return "", err
		}
	default:
		fm = yamlFlow(m)
	}
	return open + "\n" + strings.TrimRight(fm, "\n") + "\n" + close + "\n" + body, nil
}

// yamlFlow writes JSON-looking YAML so YAML 1.1 parsers (Astro) do not reinterpret dates.
func yamlFlow(fields *Obj) string {
	var b strings.Builder
	for _, key := range fields.Keys() {
		plain := key != ""
		for i, c := range key {
			alpha := c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z')
			digit := c >= '0' && c <= '9'
			plain = plain && (alpha || c == '_' || (i > 0 && digit))
		}
		k := key
		if !plain {
			k = toJSON(key, "")
		}
		b.WriteString(k + ": " + toJSON(fields.V(key), "") + "\n")
	}
	return b.String()
}

// toYAML writes a whole YAML document.
// shortcut: yaml.v3's layout (sequence indent, quoting) differs from serde_yaml's in places; the
// data round-trips but the bytes of a YAML-document save may differ from the Rust daemon's.
func toYAML(v any) (string, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(toNode(v)); err != nil {
		return "", err
	}
	_ = enc.Close()
	return b.String(), nil
}

func toNode(v any) *yaml.Node {
	scalar := func(tag, value string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value} }
	switch t := v.(type) {
	case nil:
		return scalar("!!null", "null")
	case bool:
		return scalar("!!bool", fmt.Sprint(t))
	case json.Number:
		if strings.ContainsAny(t.String(), ".eE") {
			return scalar("!!float", t.String())
		}
		return scalar("!!int", t.String())
	case string:
		return scalar("!!str", t)
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, x := range t {
			n.Content = append(n.Content, toNode(x))
		}
		return n
	case *Obj:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, k := range t.Keys() {
			n.Content = append(n.Content, scalar("!!str", k), toNode(t.V(k)))
		}
		return n
	}
	return scalar("!!str", fmt.Sprint(v))
}

func writeCSV(rows []any) string {
	var headers []string
	for _, r := range rows {
		for _, k := range asObj(r).Keys() {
			if !contains(headers, k) {
				headers = append(headers, k)
			}
		}
	}
	var b strings.Builder
	pushCSVRow(&b, headers)
	for _, r := range rows {
		m := asObj(r)
		cells := make([]string, len(headers))
		for i, k := range headers {
			switch v := m.V(k).(type) {
			case string:
				cells[i] = v
			case nil:
			default:
				cells[i] = toJSON(v, "")
			}
		}
		pushCSVRow(&b, cells)
	}
	return b.String()
}

func pushCSVRow(b *strings.Builder, cells []string) {
	for i, c := range cells {
		if i > 0 {
			b.WriteByte(',')
		}
		if strings.ContainsAny(c, ",\"\n\r") {
			b.WriteString(`"` + strings.ReplaceAll(c, `"`, `""`) + `"`)
		} else {
			b.WriteString(c)
		}
	}
	b.WriteByte('\n')
}
