package preview

// Actions the agent takes in the preview (`orso ctl click|hover|type`), the way screenshots.go
// asks for pictures: a `preview.act` event goes out, the window showing the preview acts
// (a visible pointer glides to the element, then the bridge sends the events) and answers
// POST /api/projects/{id}/actions/{requestId}. One action per project at a time.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

// ActKinds are the actions the agent can take.
var ActKinds = []string{"click", "hover", "type"}

const (
	selectorMax = 500
	actTextMax  = 2000
	// actWait: the pointer glides, the page scrolls, text is typed; well inside the CLI's 10 s.
	actWait = 9 * time.Second
)

// NoActor is what the waiting command hears when no window took the action.
const NoActor = "No orso window acted. The agent can only use the preview while this project is open in orso with its preview showing."

// ActResult is what a window reports after acting.
type ActResult struct {
	Action  string `json:"action"`
	Element string `json:"element"`
}

type actOutcome struct {
	res ActResult
	err string
}

// Actions is the one-slot-per-project request registry.
type Actions struct {
	Events Events

	mu    sync.Mutex
	slots map[string]actSlot
	wait  time.Duration
}

type actSlot struct {
	requestID string
	answer    chan actOutcome // buffered 1
	claimed   bool
}

func NewActions(events Events) *Actions {
	return &Actions{Events: events, slots: map[string]actSlot{}, wait: actWait}
}

// SetWait changes how long a command waits for a window (tests shorten it).
func (a *Actions) SetWait(d time.Duration) {
	a.mu.Lock()
	a.wait = d
	a.mu.Unlock()
}

// ActTarget checks an action before any window is asked: a known kind, a CSS selector of
// visible characters, and text only (and always) for type.
func ActTarget(kind, selector, text string) error {
	if !slices.Contains(ActKinds, kind) {
		return platform.BadReq(fmt.Sprintf("the action must be click, hover or type, not %q", kind))
	}
	if strings.TrimSpace(selector) == "" || len(selector) > selectorMax || strings.ContainsFunc(selector, hidden) {
		return platform.BadReq(fmt.Sprintf("--selector must be a CSS selector of up to %d characters", selectorMax))
	}
	if kind == "type" && text == "" {
		return platform.BadReq("type needs --text")
	}
	if kind != "type" && text != "" {
		return platform.BadReq("only type takes --text")
	}
	if utf8.RuneCountInString(text) > actTextMax {
		return platform.BadReq(fmt.Sprintf("--text must be at most %d characters", actTextMax))
	}
	return nil
}

// Request asks the app to act on the project's preview and waits for the result.
func (a *Actions) Request(ctx context.Context, project, kind, selector, text string) (ActResult, error) {
	a.mu.Lock()
	if _, busy := a.slots[project]; busy {
		a.mu.Unlock()
		return ActResult{}, platform.Conflict("The preview is already being used, try again.")
	}
	sl := actSlot{requestID: randomToken(), answer: make(chan actOutcome, 1)}
	a.slots[project] = sl
	wait := a.wait
	a.mu.Unlock()
	defer a.take(project, sl.requestID)

	a.Events.Emit("preview.act", map[string]any{
		"projectId": project, "requestId": sl.requestID, "action": kind, "selector": selector, "text": text,
	})
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case o := <-sl.answer:
		if o.err != "" {
			return ActResult{}, platform.AgentErr(o.err)
		}
		return o.res, nil
	case <-timer.C:
	case <-ctx.Done():
		return ActResult{}, platform.AgentErr("The command was stopped before the preview acted.").WithStatus(504)
	}
	return ActResult{}, platform.AgentErr(NoActor).WithStatus(504)
}

func (a *Actions) take(project, requestID string) (chan actOutcome, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sl, ok := a.slots[project]
	if !ok || sl.requestID != requestID {
		return nil, false
	}
	delete(a.slots, project)
	return sl.answer, true
}

// Answer is a window's report: {"action", "element"} or {"error": message}. Both come from the
// page, so they are tidied before the agent reads them.
func (a *Actions) Answer(project, requestID string, body []byte) error {
	var v struct {
		Action  string  `json:"action"`
		Element string  `json:"element"`
		Error   *string `json:"error"`
	}
	if json.Unmarshal(body, &v) != nil || (v.Error == nil && v.Action == "") {
		return platform.BadReq(`expected {"action", "element"} or {"error": "<message>"}`)
	}
	answer, ok := a.take(project, requestID)
	if !ok {
		return platform.Enoent("No action is waiting for that request")
	}
	if v.Error != nil {
		msg := tidy(*v.Error)
		if msg == "" {
			msg = "The action failed."
		}
		answer <- actOutcome{err: msg}
		return nil
	}
	answer <- actOutcome{res: ActResult{Action: tidy(v.Action), Element: tidy(v.Element)}}
	return nil
}

// Claim lets one window take a request before it acts: every open window hears preview.act, and
// without this each would click its own copy of the page (a form sent twice).
func (a *Actions) Claim(project, requestID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	sl, ok := a.slots[project]
	if !ok || sl.requestID != requestID {
		return platform.Enoent("No action is waiting for that request")
	}
	if sl.claimed {
		return platform.Conflict("another window is taking this action")
	}
	sl.claimed = true
	a.slots[project] = sl
	return nil
}
