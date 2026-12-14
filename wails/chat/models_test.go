package chat

import (
	"encoding/json"
	"reflect"
	"testing"
)

func eqModels(t *testing.T, got []Model, want ...Model) {
	t.Helper()
	if want == nil {
		want = []Model{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestCursorListsIDAndNameWithoutTheCurrentMarker(t *testing.T) {
	out := "Available models\n\nauto - Auto (current, default)\ngpt-5.3-codex - Codex 5.3\ncomposer-2.5 - Composer 2.5\n\nTip: use --model <id> (or /model <id> in interactive mode) to switch.\n"
	eqModels(t, parseCursor(out), Model{"auto", "Auto"}, Model{"gpt-5.3-codex", "Codex 5.3"}, Model{"composer-2.5", "Composer 2.5"})
}

func TestCursorStripsANSIColours(t *testing.T) {
	eqModels(t, parseCursor("\x1b[1mgpt-5.2\x1b[0m - GPT-5.2\n"), Model{"gpt-5.2", "GPT-5.2"})
}

func TestOpencodeListsProviderSlashModelLines(t *testing.T) {
	out := "opencode/big-pickle\nanthropic/claude-sonnet-5\n\nsome warning text\n"
	eqModels(t, parseOpencode(out), Model{"opencode/big-pickle", "opencode/big-pickle"}, Model{"anthropic/claude-sonnet-5", "anthropic/claude-sonnet-5"})
}

func TestCodexCacheKeepsListedModelsOnly(t *testing.T) {
	cache := `{"fetched_at":"x","models":[
		{"slug":"gpt-6.1-sol","display_name":"GPT-6.1-Sol","visibility":"list"},
		{"slug":"gpt-reserve","display_name":"GPT-Reserve","visibility":"hide"},
		{"slug":"gpt-5.6-luna","display_name":"GPT-5.6-Luna","visibility":"list"}]}`
	eqModels(t, parseCodexCache(cache), Model{"gpt-6.1-sol", "GPT-6.1-Sol"}, Model{"gpt-5.6-luna", "GPT-5.6-Luna"})
	eqModels(t, parseCodexCache("not json"))
}

func TestClaudeOffersItsAliases(t *testing.T) {
	var ids []string
	for _, m := range claudeModels() {
		ids = append(ids, m.ID)
	}
	if !reflect.DeepEqual(ids, []string{"sonnet", "opus", "haiku"}) {
		t.Fatal(ids)
	}
}

func cfgOf(t *testing.T, js string) *ModelConfig {
	var v any
	if err := json.Unmarshal([]byte(js), &v); err != nil {
		t.Fatal(err)
	}
	return parseModelConfig(v)
}

func TestParseModelConfigReadsIDModelOptions(t *testing.T) {
	cfg := cfgOf(t, `[
		{"id":"mode","category":"mode","currentValue":"default","options":[{"value":"default","name":"Default"}]},
		{"id":"model","name":"Model","category":"model","currentValue":"fast",
		 "options":[{"value":"fast","name":"Fast"},{"value":"smart","name":"Smart"}]}]`)
	if cfg == nil || cfg.ConfigID != "model" || cfg.Current != "fast" || len(cfg.Options) != 2 || cfg.Options[1].Name != "Smart" {
		t.Fatalf("%+v", cfg)
	}
}

func TestParseModelConfigMatchesCategoryWhenIDDiffers(t *testing.T) {
	cfg := cfgOf(t, `[{"id":"llm","category":"model","currentValue":"a",
		"options":[{"id":"a","title":"Alpha"},{"id":"b","title":"Beta"}]}]`)
	if cfg == nil || cfg.ConfigID != "llm" || cfg.Options[0] != (Model{"a", "Alpha"}) {
		t.Fatalf("%+v", cfg)
	}
}

func TestParseModelConfigReturnsNoneWithoutChoices(t *testing.T) {
	for _, js := range []string{`[]`, `[{"id":"model","currentValue":"x","options":[]}]`, `{"not":"array"}`} {
		if cfg := cfgOf(t, js); cfg != nil {
			t.Fatalf("%s: %+v", js, cfg)
		}
	}
}

func TestParseModelConfigFlattensGroupsAndStringEntries(t *testing.T) {
	cfg := cfgOf(t, `[{"id":"model","name":"Model","currentValue":"auto","options":["auto",
		{"name":"Claude","options":[{"value":"opus","name":"Opus"},{"value":"sonnet","name":"Sonnet"}]}]}]`)
	var ids []string
	for _, o := range cfg.Options {
		ids = append(ids, o.ID)
	}
	if cfg.Current != "auto" || !reflect.DeepEqual(ids, []string{"auto", "opus", "sonnet"}) {
		t.Fatalf("%+v", cfg)
	}
}
