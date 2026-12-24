package platform

// Port of src/events.rs: the event broadcaster that will feed WS /ws/events. Every event is a
// flat JSON object tagged by "type", serialised once and fanned out to every subscriber.

import (
	"encoding/json"
	"sync"
)

// Event kinds other modules publish (see src/events.rs for each payload).
const (
	ChangeMerged    = "change.merged"    // {projectId, repo, pr}
	PreviewCapture  = "preview.capture"  // {projectId, requestId, path, device}
	PreviewAct      = "preview.act"      // {projectId, requestId, action, selector, text}
	PreviewNavigate = "preview.navigate" // {projectId, path}
	PluginInstalled = "plugin.installed" // {projectId, pluginId}
	PluginRemoved   = "plugin.removed"   // {projectId, pluginId}
	UpdateChanged   = "update.changed"   // {state, version?, notesUrl?, dismissed?}, as GET /api/updates
)

// eventCapacity is how many events a subscriber buffers before it starts missing them.
const eventCapacity = 1024

// EventBus fans serialised events out to subscribers. The zero value is ready to use.
type EventBus struct {
	mu   sync.Mutex
	subs map[chan string]struct{}
}

// Emit broadcasts {"type": kind, ...fields}. Having no subscribers is not an error.
// shortcut: a subscriber whose buffer is full misses the new event (tokio's broadcast drops the
// oldest and reports Lagged instead); add a lag signal if the WS endpoint needs to resync.
func (b *EventBus) Emit(kind string, fields map[string]any) {
	obj := make(map[string]any, len(fields)+1)
	for k, v := range fields {
		obj[k] = v
	}
	obj["type"] = kind // set last so fields cannot spoof the tag
	text, err := json.Marshal(obj)
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- string(text):
		default:
		}
	}
}

// Subscribe receives the serialised events emitted from now on, until cancel is called.
func (b *EventBus) Subscribe() (events <-chan string, cancel func()) {
	ch := make(chan string, eventCapacity)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[chan string]struct{}{}
	}
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, ch)
			b.mu.Unlock()
		})
	}
}
