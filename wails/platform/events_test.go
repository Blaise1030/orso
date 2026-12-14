package platform

// Port of the #[cfg(test)] block in src/events.rs.

import (
	"encoding/json"
	"testing"
)

func TestEventsAreFlatAndTagged(t *testing.T) {
	var bus EventBus
	rx, cancel := bus.Subscribe()
	defer cancel()
	bus.Emit("fs.change", map[string]any{"path": "a.md", "type": "spoofed"})
	var v map[string]any
	if err := json.Unmarshal([]byte(<-rx), &v); err != nil {
		t.Fatal(err)
	}
	if v["path"] != "a.md" || v["type"] != "fs.change" {
		t.Fatal(v)
	}
}

func TestEmitWithoutSubscribersIsFine(t *testing.T) {
	var bus EventBus
	bus.Emit("x", map[string]any{})
	_, cancel := bus.Subscribe()
	cancel()
	cancel()
	bus.Emit("x", nil)
}
