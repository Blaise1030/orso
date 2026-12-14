package chat

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// Model lists (src/chat/models.rs): which models each chat CLI offers, as {id, name} where id
// is what its model flag takes.

const listTimeout = 20 * time.Second

type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// asked caches non-empty `<cli> models` lists by provider id for the daemon's life.
var asked = struct {
	sync.Mutex
	m map[string][]Model
}{m: map[string][]Model{}}

// ListModels is what provider offers; empty when unknown or the CLI could not list them.
// command is the provider CLI argv. Cursor and OpenCode are asked once per run; Codex's own
// models_cache.json is read each time; Claude has no list command, so it gets its aliases.
func ListModels(providerID string, command []string) []Model {
	switch providerID {
	case "claude":
		return claudeModels()
	case "codex":
		text, err := os.ReadFile(filepath.Join(codexHome(), "models_cache.json"))
		if err != nil {
			return []Model{}
		}
		return parseCodexCache(string(text))
	case "cursor", "opencode":
		asked.Lock()
		cached, ok := asked.m[providerID]
		asked.Unlock()
		if ok {
			return cached
		}
		stdout := askModels(command)
		models := parseOpencode(stdout)
		if providerID == "cursor" {
			models = parseCursor(stdout)
		}
		if len(models) > 0 {
			asked.Lock()
			asked.m[providerID] = models
			asked.Unlock()
		}
		return models
	}
	return []Model{}
}

// askModels is stdout of `<command> models` through the login shell, "" on failure or timeout.
func askModels(command []string) string {
	if len(command) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	home := os.Getenv("HOME")
	if home == "" {
		home = "/"
	}
	cmd := platform.LoginCommand(ctx, append(append([]string{}, command...), "models"), home, "")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.ToValidUTF8(string(out), "�")
}

func codexHome() string {
	if dir, ok := os.LookupEnv("CODEX_HOME"); ok {
		return dir
	}
	return filepath.Join(os.Getenv("HOME"), ".codex")
}

// stripANSI drops `ESC [ … letter` sequences.
func stripANSI(s string) string {
	var out strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '\x1b' {
			out.WriteRune(rs[i])
			continue
		}
		i++
		if i < len(rs) && rs[i] == '[' {
			for i++; i < len(rs) && !(rs[i] < 128 && unicode.IsLetter(rs[i])); i++ {
			}
		}
	}
	return out.String()
}

func lines(s string) []string {
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimSuffix(l, "\r")
	}
	return ls
}

// parseCursor reads `cursor-agent models`: `id - Name` lines, the default marked `(current, default)`.
func parseCursor(stdout string) []Model {
	models := []Model{}
	for _, line := range lines(stripANSI(stdout)) {
		id, name, ok := strings.Cut(strings.TrimSpace(line), " - ")
		if !ok || id == "" || strings.IndexFunc(id, unicode.IsSpace) >= 0 {
			continue
		}
		if at := strings.LastIndex(name, " ("); at >= 0 {
			if mark := name[at+2:]; strings.Contains(mark, "current") || strings.Contains(mark, "default") {
				name = name[:at]
			}
		}
		models = append(models, Model{id, strings.TrimSpace(name)})
	}
	return models
}

// parseOpencode reads `opencode models`: one provider/model per line.
func parseOpencode(stdout string) []Model {
	models := []Model{}
	for _, line := range lines(stripANSI(stdout)) {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "/") && strings.IndexFunc(line, unicode.IsSpace) < 0 {
			models = append(models, Model{line, line})
		}
	}
	return models
}

// parseCodexCache keeps the models Codex shows in its own picker (visibility "list").
func parseCodexCache(text string) []Model {
	var cache struct {
		Models []struct {
			Slug        any `json:"slug"`
			DisplayName any `json:"display_name"`
			Visibility  any `json:"visibility"`
		} `json:"models"`
	}
	models := []Model{}
	if json.Unmarshal([]byte(text), &cache) != nil {
		return models
	}
	for _, m := range cache.Models {
		id, ok := m.Slug.(string)
		if m.Visibility != "list" || !ok {
			continue
		}
		name, ok := m.DisplayName.(string)
		if !ok {
			name = id
		}
		models = append(models, Model{id, name})
	}
	return models
}

// claudeModels are the `claude --model` aliases for the latest of each family.
func claudeModels() []Model {
	return []Model{{"sonnet", "Sonnet"}, {"opus", "Opus"}, {"haiku", "Haiku"}}
}

// ModelConfig is the model list from an ACP configOptions entry.
type ModelConfig struct {
	ConfigID string  `json:"config_id"` // ACP configOptions id (usually "model")
	Current  string  `json:"current"`
	Options  []Model `json:"options"`
}

// parseModelConfig finds the model select option in an ACP configOptions array.
func parseModelConfig(configOptions any) *ModelConfig {
	list, ok := configOptions.([]any)
	if !ok {
		return nil
	}
	for _, o := range list {
		opt, ok := o.(map[string]any)
		if !ok || !isModelOption(opt) {
			continue
		}
		id, ok := opt["id"].(string)
		if !ok {
			return nil
		}
		cur, ok := opt["currentValue"]
		if !ok {
			cur = opt["value"]
		}
		current, _ := cur.(string)
		var options []Model
		flattenChoices(opt["options"], &options)
		if len(options) == 0 {
			return nil
		}
		return &ModelConfig{id, current, options}
	}
	return nil
}

func flattenChoices(node any, out *[]Model) {
	arr, ok := node.([]any)
	if !ok {
		return
	}
	for _, e := range arr {
		if s, ok := e.(string); ok {
			*out = append(*out, Model{s, s})
			continue
		}
		entry, _ := e.(map[string]any)
		_, hasValue := entry["value"]
		_, hasID := entry["id"]
		if nested, ok := entry["options"].([]any); ok && !hasValue && !hasID {
			flattenChoices(nested, out)
			continue
		}
		v, ok := entry["value"]
		if !ok {
			v = entry["id"]
		}
		id, ok := v.(string)
		if !ok {
			flattenChoices(entry["options"], out) // a group with only a name and nested options
			continue
		}
		n, ok := entry["name"]
		if !ok {
			n = entry["title"]
		}
		name, ok := n.(string)
		if !ok {
			name = id
		}
		*out = append(*out, Model{id, name})
	}
}

func isModelOption(opt map[string]any) bool {
	for _, k := range []string{"id", "category", "name"} {
		if s, _ := opt[k].(string); strings.EqualFold(s, "model") {
			return true
		}
	}
	return false
}
