package content

// Field descriptors: settings `fields` (flat `[{name, type, ...}]`) to the editor's
// FieldDescriptor tree. Port of the descriptor half of src/content/catalog.rs.

var knownFieldTypes = []string{"string", "boolean", "number", "date", "literal", "enum", "array",
	"object", "union", "reference", "image", "select", "text", "rich-text", "unsupported", "block",
	"code", "file", "uuid", "color"}

func emptyDescriptor() *Obj {
	return obj("type", "object", "required", true, "properties", NewObj())
}

// fieldsToDescriptor turns a settings fields list into an object descriptor.
func fieldsToDescriptor(fields any, components *Obj) (*Obj, error) {
	return fieldsInner(fields, components, nil)
}

func fieldsInner(fields any, components *Obj, stack []string) (*Obj, error) {
	arr, ok := asArr(fields)
	if !ok {
		return emptyDescriptor(), nil
	}
	properties := NewObj()
	var hidden []any
	for _, field := range arr {
		f := asObj(field)
		if f == nil {
			continue
		}
		name, ok := asStr(f.V("name"))
		if !ok || name == "body" {
			continue
		}
		// Not shown in the form, but named so a save with contentMerge: false keeps its value.
		if isTrue(f.V("hidden")) {
			hidden = append(hidden, name)
			continue
		}
		desc, err := fieldInner(f, components, stack)
		if err != nil {
			return nil, err
		}
		properties.Set(name, desc)
	}
	desc := obj("type", "object", "required", true, "properties", properties)
	if len(hidden) > 0 {
		desc.Set("hiddenKeys", hidden)
	}
	return desc, nil
}

// normalizeField reads Pages CMS spellings as orso's: options.{values,collection,format} become
// the flat values/collection/language, and list: true | {min, max, default, collapsible} (or
// multiple: true) becomes type: array with the field itself as items.
func normalizeField(in *Obj) *Obj {
	field := in.Clone()
	if options := asObj(field.V("options")); options != nil {
		for _, r := range [][2]string{{"values", "values"}, {"collection", "collection"}, {"format", "language"}, {"multiple", "multiple"}} {
			if v, ok := options.Get(r[0]); ok {
				field.SetDefault(r[1], clone(v))
			}
		}
	}
	multiple := isTrue(field.V("multiple"))
	var list *Obj
	switch l := field.V("list").(type) {
	case bool:
		if l {
			list = NewObj()
		} else if multiple {
			list = NewObj()
		}
	case *Obj:
		list = l.Clone()
	default:
		if multiple {
			list = NewObj()
		}
	}
	if list == nil {
		return field
	}
	outer := obj("type", "array")
	for _, k := range []string{"name", "label", "description", "required", "hidden", "localized"} {
		if v, ok := field.Delete(k); ok {
			outer.Set(k, v)
		}
	}
	// The item keeps the list's name too, so a problem with it can say which field it is.
	if v, ok := outer.Get("name"); ok {
		field.Set("name", v)
	}
	// required: true on the field means each item must be filled in too.
	if isTrue(outer.V("required")) {
		field.Set("required", true)
	}
	for _, k := range []string{"min", "max", "default", "collapsible"} {
		if v, ok := list.Get(k); ok {
			outer.Set(k, v)
		}
	}
	field.Delete("list")
	field.Delete("multiple")
	// Other options (a media library, say) still apply to each item.
	if options := asObj(field.V("options")); options != nil {
		options.Delete("multiple")
	}
	outer.Set("items", field)
	return outer
}

func fieldInner(in *Obj, components *Obj, stack []string) (*Obj, error) {
	o := normalizeField(in)
	if comp, ok := asStr(o.V("component")); ok {
		if contains(stack, comp) {
			return nil, errorf("component cycle involving %s", quote(comp))
		}
		def, ok := components.Get(comp)
		if !ok {
			return nil, errorf("unknown component %s", quote(comp))
		}
		defObj := asObj(def)
		if defObj == nil {
			return nil, errorf("component %s must be an object", quote(comp))
		}
		desc, err := fieldInner(defObj, components, append(stack, comp))
		if err != nil {
			return nil, err
		}
		if label, ok := o.Get("label"); ok {
			desc.Set("label", label)
		}
		declared, hasDeclared := asBool(o.V("required"))
		desc.Set("required", !hasDeclared || declared)
		if hasDeclared && declared {
			desc.Set("notEmpty", true)
		} else if hasDeclared {
			desc.Delete("notEmpty")
		}
		if isTrue(o.V("readonly")) {
			desc.Set("readonly", true)
		}
		if isTrue(o.V("localized")) {
			desc.Set("localized", true)
		}
		return desc, nil
	}

	rawType, ok := asStr(o.V("type"))
	if !ok {
		rawType = "string"
	}
	required := true
	if b, ok := asBool(o.V("required")); ok {
		required = b
	}

	if rawType == "block" {
		desc, err := blockDescriptor(o, components, stack, required)
		if err != nil {
			return nil, err
		}
		markNotEmpty(o, desc)
		return desc, nil
	}
	if rawType == "union" {
		desc, err := unionDescriptor(o, components, stack, required)
		if err != nil {
			return nil, err
		}
		if desc.V("type") == "union" {
			markNotEmpty(o, desc)
		}
		return desc, nil
	}
	if !contains(knownFieldTypes, rawType) {
		// Keep the collection editable; the entry form shows this field read-only.
		return obj("type", "unsupported", "required", false, "reason", "unknown field type "+quote(rawType)), nil
	}
	mapped := rawType
	switch rawType {
	case "select":
		mapped = "enum"
	case "text", "rich-text":
		mapped = "string"
	}
	desc := obj("type", mapped, "required", required)
	if isTrue(o.V("required")) {
		desc.Set("notEmpty", true)
	}
	if rawType == "text" {
		desc.Set("multiline", true)
	}
	copyFieldMeta(o, desc)
	if v, ok := o.Get("values"); ok {
		desc.Set("values", v)
	}
	if items, ok := o.Get("items"); ok {
		if io := asObj(items); io != nil {
			d, err := fieldInner(io, components, stack)
			if err != nil {
				return nil, err
			}
			desc.Set("items", d)
		} else {
			desc.Set("items", items)
		}
	}
	if nested, ok := o.Get("fields"); ok {
		n, err := fieldsInner(nested, components, stack)
		if err != nil {
			return nil, err
		}
		if p, ok := n.Get("properties"); ok {
			desc.Set("properties", p)
		}
		if h, ok := n.Get("hiddenKeys"); ok {
			desc.Set("hiddenKeys", h)
		}
	} else if p, ok := o.Get("properties"); ok {
		desc.Set("properties", p)
	}
	if c, ok := o.Get("collection"); ok {
		desc.Set("collection", c)
	}
	if mapped == "array" {
		listMeta(o, desc)
	}
	return desc, nil
}

// markNotEmpty: a field the author marked required: true refuses empty values too.
func markNotEmpty(o, desc *Obj) {
	if isTrue(o.V("required")) {
		desc.Set("notEmpty", true)
	}
}

func copyFieldMeta(o, desc *Obj) {
	if label, ok := o.Get("label"); ok && label != nil {
		desc.Set("label", label)
	}
	if d, ok := asStr(o.V("description")); ok {
		desc.Set("description", d)
	}
	// Shown for entries that leave the field out, never written for them.
	if d, ok := o.Get("default"); ok && d != nil {
		desc.Set("default", d)
	}
	switch p := o.V("pattern").(type) {
	case string:
		desc.Set("pattern", p)
	case *Obj:
		if r, ok := p.Get("regex"); ok {
			desc.Set("pattern", r)
		}
		if m, ok := asStr(p.V("message")); ok {
			desc.Set("patternMessage", m)
		}
	}
	// language is orso's key; options.format is the Pages CMS spelling of the same thing.
	language, ok := asStr(o.V("language"))
	if !ok {
		language, ok = asStr(dig(o, "options", "format"))
	}
	if ok {
		desc.Set("language", language)
	}
	if isTrue(o.V("readonly")) {
		desc.Set("readonly", true)
	}
	if isTrue(o.V("localized")) {
		desc.Set("localized", true)
	}
	// A file/image field's media library: a name, or false to hide browse/upload.
	if m, ok := asObj(o.V("options")).Get("media"); ok {
		if _, isStr := asStr(m); isStr || isFalse(m) {
			desc.Set("media", m)
		}
	}
}

// listMeta: min/max → minItems/maxItems, collapsible: true | {collapsed, summary}.
func listMeta(o, desc *Obj) {
	if _, ok := asU64(o.V("min")); ok {
		desc.Set("minItems", o.V("min"))
	}
	if _, ok := asU64(o.V("max")); ok {
		desc.Set("maxItems", o.V("max"))
	}
	switch c := o.V("collapsible").(type) {
	case bool:
		if c {
			desc.Set("collapsed", false)
		}
	case *Obj:
		collapsed, _ := asBool(c.V("collapsed"))
		desc.Set("collapsed", collapsed)
		if s, ok := asStr(c.V("summary")); ok {
			desc.Set("summary", s)
		}
	}
}

func blockDescriptor(o *Obj, components *Obj, stack []string, required bool) (*Obj, error) {
	blocks, ok := asArr(o.V("blocks"))
	if !ok {
		return nil, errorf("block field needs a blocks array")
	}
	variants, err := blockVariants(blocks, "type", components, stack)
	if err != nil {
		return nil, err
	}
	desc := obj("type", "array", "required", required)
	copyFieldMeta(o, desc)
	listMeta(o, desc)
	desc.Set("items", obj("type", "union", "required", true, "discriminator", "type", "variants", variants))
	return desc, nil
}

// blockVariants: one object descriptor per {name, label?, fields} block, its discriminator key
// fixed to the block's name.
func blockVariants(blocks []any, discriminator string, components *Obj, stack []string) ([]any, error) {
	variants := []any{}
	for _, b := range blocks {
		block := asObj(b)
		if block == nil {
			return nil, errorf("block entries must be objects")
		}
		name, _ := asStr(block.V("name"))
		if name == "" {
			return nil, errorf("each block needs a name")
		}
		fields, ok := block.Get("fields")
		if !ok {
			fields = []any{}
		}
		nested, err := fieldsInner(fields, components, stack)
		if err != nil {
			return nil, err
		}
		if props := asObj(nested.V("properties")); props != nil {
			props.Set(discriminator, literal(name))
		}
		if label, ok := asStr(block.V("label")); ok {
			nested.Set("label", label)
		}
		variants = append(variants, nested)
	}
	return variants, nil
}

func literal(name string) *Obj {
	return obj("type", "literal", "required", true, "values", []any{name})
}

// unionDescriptor: one object the author shapes by picking a variant. A union whose variants
// can't be used is shown read-only with the reason, so the collection still loads.
func unionDescriptor(o *Obj, components *Obj, stack []string, required bool) (*Obj, error) {
	discriminator, _ := asStr(o.V("discriminator"))
	if discriminator == "" {
		discriminator = "type"
	}
	fieldName, ok := asStr(o.V("name"))
	if !ok {
		fieldName = "union"
	}
	variants, reason, err := unionVariants(o, discriminator, components, stack)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return obj("type", "unsupported", "required", false,
			"reason", "union field "+quote(fieldName)+": "+reason), nil
	}
	desc := obj("type", "union", "required", required)
	copyFieldMeta(o, desc)
	desc.Set("discriminator", discriminator)
	desc.Set("variants", variants)
	return desc, nil
}

// unionVariants returns the variants, or why they can't be used (reason). err is a problem inside
// a variant's own fields.
func unionVariants(o *Obj, discriminator string, components *Obj, stack []string) ([]any, string, error) {
	var blocks []any
	if bs, ok := asArr(o.V("blocks")); ok {
		for _, b := range bs {
			if !isTrue(asObj(b).V("hidden")) {
				blocks = append(blocks, b)
			}
		}
	}
	fields, _ := asArr(o.V("fields"))
	var variants []any
	var names []string
	clash := func(name string) string {
		return "variant " + quote(name) + " has a field named " + quote(discriminator) +
			", which the discriminator uses; set discriminator to another key"
	}
	if len(blocks) > 0 {
		for _, b := range blocks {
			name := variantName(b)
			if name == "" {
				return nil, "each variant needs a name", nil
			}
			names = append(names, name)
		}
		var err error
		if variants, err = blockVariants(blocks, discriminator, components, stack); err != nil {
			return nil, "", err
		}
	} else if len(fields) > 0 {
		for _, f := range fields {
			name := variantName(f)
			if name == "" {
				return nil, "each variant needs a name", nil
			}
			field := asObj(f)
			if isTrue(field.V("hidden")) {
				continue
			}
			variant, err := fieldInner(field, components, stack)
			if err != nil {
				return nil, "", err
			}
			if variant.V("type") != "object" {
				return nil, "variant " + quote(name) + " must be an object field", nil
			}
			props := asObj(variant.V("properties"))
			if props == nil {
				props = NewObj()
				variant.Set("properties", props)
			}
			hiddenClash := false
			if keys, ok := asArr(variant.V("hiddenKeys")); ok {
				for _, k := range keys {
					hiddenClash = hiddenClash || k == discriminator
				}
			}
			if props.Has(discriminator) || hiddenClash {
				return nil, clash(name), nil
			}
			props.Set(discriminator, literal(name))
			variant.Set("required", true)
			names = append(names, name)
			variants = append(variants, variant)
		}
	}
	if len(variants) == 0 {
		return nil, "needs variants in blocks or fields", nil
	}
	for i, name := range names {
		if contains(names[:i], name) {
			return nil, "two variants are named " + quote(name), nil
		}
	}
	// A block's own field named like the discriminator would be replaced by the literal.
	for i, b := range blocks {
		fs, _ := asArr(asObj(b).V("fields"))
		for _, f := range fs {
			if n, ok := asStr(asObj(f).V("name")); ok && n == discriminator {
				return nil, clash(names[i]), nil
			}
		}
	}
	return variants, "", nil
}

// variantName: a variant's name when it is an object with a non-empty one.
func variantName(v any) string {
	o := asObj(v)
	if o == nil {
		return ""
	}
	s, _ := asStr(o.V("name"))
	return s
}

// requiredUnsupported: a required unsupported field anywhere locks the collection.
func requiredUnsupported(field any) bool {
	f := asObj(field)
	if f == nil || isFalse(f.V("required")) {
		return false
	}
	if f.V("type") == "unsupported" {
		return true
	}
	if props := asObj(f.V("properties")); props != nil {
		for _, k := range props.Keys() {
			if requiredUnsupported(props.V(k)) {
				return true
			}
		}
	}
	if items, ok := f.Get("items"); ok && requiredUnsupported(items) {
		return true
	}
	if vs, ok := asArr(f.V("variants")); ok {
		for _, v := range vs {
			if requiredUnsupported(v) {
				return true
			}
		}
	}
	return false
}
