package settings

import (
	_ "embed"
	"encoding/json"
)

// SchemaJSON is the shipped JSON schema for orso.yml (mod.rs SCHEMA_JSON); `orso init` writes it
// to SchemaPath.
//
// shortcut: a copy of the repo-root schemas/orso.schema.json (go:embed can't leave wails/);
// TestEmbeddedSchemaMatchesTheRepo fails when they drift.
//
//go:embed schemas/orso.schema.json
var SchemaJSON string

// MediaLibraries is the project's media libraries as content's wire JSON (one per library), nil
// when media is unset or the settings don't load. Content's typed MediaConfig is content's own.
func MediaLibraries(project string, content ContentParser) []json.RawMessage {
	s, errs := Load(project, content)
	if errs != nil || s.Media == nil {
		return nil
	}
	var libs []json.RawMessage
	if json.Unmarshal(s.Media, &libs) != nil {
		return nil
	}
	return libs
}

// Media is the first media library (fields default to it), nil when media is unset.
func Media(project string, content ContentParser) json.RawMessage {
	if libs := MediaLibraries(project, content); len(libs) > 0 {
		return libs[0]
	}
	return nil
}

// MediaNamed is the library named name, nil when missing.
func MediaNamed(project string, content ContentParser, name string) json.RawMessage {
	for _, lib := range MediaLibraries(project, content) {
		var named struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(lib, &named) == nil && named.Name == name {
			return lib
		}
	}
	return nil
}

// MediaForField resolves a field's options.media: omitted (nil) → the first library, a name →
// that library, false → none, anything else → the first library.
func MediaForField(project string, content ContentParser, choice json.RawMessage) json.RawMessage {
	var v any
	if choice == nil || json.Unmarshal(choice, &v) != nil {
		return Media(project, content)
	}
	switch c := v.(type) {
	case bool:
		if !c {
			return nil
		}
	case string:
		return MediaNamed(project, content, c)
	}
	return Media(project, content)
}
