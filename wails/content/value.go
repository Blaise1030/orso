package content

// Ordered JSON values. The Rust daemon builds serde_json with preserve_order, so object key order
// (form field order, front-matter order) is user-visible; Go maps would shuffle it.
//
// A value is nil, bool, json.Number, string, []any or *Obj.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Obj is a JSON object that keeps insertion order.
type Obj struct {
	keys []string
	m    map[string]any
}

func NewObj() *Obj { return &Obj{m: map[string]any{}} }

// obj builds an Obj from key, value pairs.
func obj(kv ...any) *Obj {
	o := NewObj()
	for i := 0; i < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

func (o *Obj) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

func (o *Obj) Keys() []string {
	if o == nil {
		return nil
	}
	return o.keys
}

func (o *Obj) Get(k string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.m[k]
	return v, ok
}

// V is Get without the presence flag.
func (o *Obj) V(k string) any { v, _ := o.Get(k); return v }

func (o *Obj) Has(k string) bool { _, ok := o.Get(k); return ok }

// Set replaces k in place, or appends it.
func (o *Obj) Set(k string, v any) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

// SetDefault sets k only when it is missing (serde's entry().or_insert).
func (o *Obj) SetDefault(k string, v any) {
	if !o.Has(k) {
		o.Set(k, v)
	}
}

// Delete removes k, returning its value (serde_json shift_remove keeps the others in order).
func (o *Obj) Delete(k string) (any, bool) {
	v, ok := o.m[k]
	if !ok {
		return nil, false
	}
	delete(o.m, k)
	for i, key := range o.keys {
		if key == k {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			break
		}
	}
	return v, true
}

// Clone is a deep copy.
func (o *Obj) Clone() *Obj { return clone(o).(*Obj) }

func clone(v any) any {
	switch t := v.(type) {
	case *Obj:
		if t == nil {
			return (*Obj)(nil)
		}
		c := NewObj()
		for _, k := range t.keys {
			c.Set(k, clone(t.m[k]))
		}
		return c
	case []any:
		c := make([]any, len(t))
		for i, x := range t {
			c[i] = clone(x)
		}
		return c
	}
	return v
}

func (o *Obj) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		b.Write(key)
		b.WriteByte(':')
		val, err := json.Marshal(o.m[k])
		if err != nil {
			return nil, err
		}
		b.Write(val)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (o *Obj) UnmarshalJSON(data []byte) error {
	v, err := parseJSON(data)
	if err != nil {
		return err
	}
	got, ok := v.(*Obj)
	if !ok {
		return errors.New("expected an object")
	}
	*o = *got
	return nil
}

// Small accessors in the spirit of serde_json's as_str/as_bool/as_object/as_array.

func asStr(v any) (string, bool)     { s, ok := v.(string); return s, ok }
func asBool(v any) (bool, bool)      { b, ok := v.(bool); return b, ok }
func asObj(v any) *Obj               { o, _ := v.(*Obj); return o }
func asArr(v any) ([]any, bool)      { a, ok := v.([]any); return a, ok }
func isTrue(v any) bool              { b, ok := v.(bool); return ok && b }
func isFalse(v any) bool             { b, ok := v.(bool); return ok && !b }
func getStr(o *Obj, k string) string { s, _ := asStr(o.V(k)); return s }

// asU64 is serde's as_u64: a non-negative integer.
func asU64(v any) (uint64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	u, err := strconv.ParseUint(n.String(), 10, 64)
	return u, err == nil
}

// dig walks objects only (serde's v["a"]["b"] on objects).
func dig(v any, keys ...string) any {
	for _, k := range keys {
		v = asObj(v).V(k)
	}
	return v
}

// jsonEqual is serde_json's ==: objects compare without regard to key order.
func jsonEqual(a, b any) bool {
	switch x := a.(type) {
	case *Obj:
		y, ok := b.(*Obj)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for _, k := range x.Keys() {
			v, ok := y.Get(k)
			if !ok || !jsonEqual(x.V(k), v) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !jsonEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	return a == b
}

// parseJSON decodes one JSON document into ordered values, refusing trailing data like serde.
func parseJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := readValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("trailing characters")
	}
	return v, nil
}

func readValue(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := t.(type) {
	case json.Delim:
		if v == '{' {
			o := NewObj()
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				child, err := readValue(dec)
				if err != nil {
					return nil, err
				}
				o.Set(k.(string), child)
			}
			_, err := dec.Token()
			return o, err
		}
		a := []any{}
		for dec.More() {
			child, err := readValue(dec)
			if err != nil {
				return nil, err
			}
			a = append(a, child)
		}
		_, err := dec.Token()
		return a, err
	case json.Number:
		return normalNumber(v), nil
	}
	return t, nil
}

// normalNumber keeps integers as written and prints floats the way serde_json does.
func normalNumber(n json.Number) any {
	s := n.String()
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	if _, err := strconv.ParseUint(s, 10, 64); err == nil {
		return n
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return floatNumber(f)
}

// floatNumber prints f like serde_json (ryu): 1.0, 0.5, 1e20. NaN and infinity are null.
// shortcut: exponent formatting approximates ryu's; exact only for everyday numbers.
func floatNumber(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	abs := math.Abs(f)
	if abs != 0 && (abs < 1e-5 || abs >= 1e16) {
		s := strconv.FormatFloat(f, 'e', -1, 64)
		return json.Number(strings.Replace(s, "e+", "e", 1))
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return json.Number(s)
}

// parseYAML reads one YAML document as serde_yaml would into a serde_json Value: an empty
// document is null.
func parseYAML(text string) (any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, nil
	}
	return fromYAML(doc.Content[0])
}

func fromYAML(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.AliasNode:
		return fromYAML(n.Alias)
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return fromYAML(n.Content[0])
	case yaml.MappingNode:
		o := NewObj()
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			for k.Kind == yaml.AliasNode {
				k = k.Alias
			}
			if k.Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("line %d: mapping keys must be scalars", k.Line)
			}
			v, err := fromYAML(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			o.Set(k.Value, v)
		}
		return o, nil
	case yaml.SequenceNode:
		a := []any{}
		for _, c := range n.Content {
			v, err := fromYAML(c)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		return a, nil
	}
	switch n.ShortTag() {
	case "!!null":
		return nil, nil
	case "!!bool":
		var b bool
		err := n.Decode(&b)
		return b, err
	case "!!int":
		var i int64
		if err := n.Decode(&i); err == nil {
			return json.Number(strconv.FormatInt(i, 10)), nil
		}
		var u uint64
		if err := n.Decode(&u); err == nil {
			return json.Number(strconv.FormatUint(u, 10)), nil
		}
		var f float64
		err := n.Decode(&f)
		return floatNumber(f), err
	case "!!float":
		var f float64
		err := n.Decode(&f)
		return floatNumber(f), err
	}
	// Strings, and timestamps, which serde_yaml leaves as strings.
	return n.Value, nil
}

// toJSON writes v as serde_json does: compact when indent is "", else pretty with that indent.
// Unlike encoding/json it leaves <, > and & unescaped, so saved files match the Rust daemon's.
func toJSON(v any, indent string) string {
	var b strings.Builder
	writeValue(&b, v, indent, 0)
	return b.String()
}

func writeValue(b *strings.Builder, v any, indent string, depth int) {
	nl := func(d int) {
		if indent != "" {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(indent, d))
		}
	}
	sep := ":"
	if indent != "" {
		sep = ": "
	}
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case json.Number:
		b.WriteString(t.String())
	case string:
		writeString(b, t)
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(depth + 1)
			writeValue(b, x, indent, depth+1)
		}
		nl(depth)
		b.WriteByte(']')
	case *Obj:
		if t.Len() == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, k := range t.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(depth + 1)
			writeString(b, k)
			b.WriteString(sep)
			writeValue(b, t.V(k), indent, depth+1)
		}
		nl(depth)
		b.WriteByte('}')
	default:
		j, _ := json.Marshal(t)
		b.Write(j)
	}
}

func writeString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
