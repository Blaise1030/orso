package content

import "encoding/json"

// Section is content's part of the settings file (src/content/settings.rs ContentSection) as
// JSON, for the settings port's ContentParser. Nil fields are empty/unset.
type Section struct {
	Content      json.RawMessage
	Components   json.RawMessage
	ContentMerge bool
	Media        json.RawMessage
}

// ParseSection is parse_section: raw is the whole settings document as a JSON object; problems
// go into errs under content's keys (content, components, contentMerge, i18n, media).
// shortcut: content nodes are encoded as the validated input objects, not serde's typed
// ContentNode; upgrade if a client reads defaults it would fill in.
func ParseSection(raw json.RawMessage, errs map[string]string) Section {
	v, err := parseJSON(raw)
	o, ok := v.(*Obj)
	if err != nil || !ok {
		o = NewObj()
	}
	components := componentsOf(o, errs)
	nodes := contentOf(o, components, errs)
	merge := contentMergeOf(o, errs)
	i18nOf(o, nodes, errs)
	media := mediaOf(o, errs)
	var s Section
	s.ContentMerge = merge
	if len(nodes) > 0 {
		s.Content, _ = json.Marshal(nodes)
	}
	if components != nil && components.Len() > 0 {
		s.Components, _ = json.Marshal(components)
	}
	if media != nil {
		libs := make([]*Obj, len(media))
		for i, m := range media {
			libs[i] = m.serde()
		}
		s.Media, _ = json.Marshal(libs)
	}
	return s
}

// serde is MediaConfig as Rust serializes it: label, categories, extensions and a kept rename
// are omitted when unset.
func (m *MediaConfig) serde() *Obj {
	o := obj("name", m.Name)
	if m.Label != nil {
		o.Set("label", *m.Label)
	}
	o.Set("input", m.Input)
	o.Set("output", m.Output)
	if len(m.Categories) > 0 {
		o.Set("categories", toAny(m.Categories))
	}
	if m.Extensions != nil {
		o.Set("extensions", toAny(m.Extensions))
	}
	if m.Rename != renameKeep && m.Rename != "" {
		o.Set("rename", renameWire(m.Rename))
	}
	return o
}

func toAny(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}
