package preview

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestActTarget(t *testing.T) {
	ok := [][3]string{
		{"click", "#buy", ""}, {"hover", "nav a:nth-of-type(2)", ""}, {"type", "input[name=q]", "hello"},
		{"click", strings.Repeat("a", 500), ""},   // the longest selector
		{"type", "#a", strings.Repeat("é", 2000)}, // the longest text, counted in characters
	}
	for _, c := range ok {
		if err := ActTarget(c[0], c[1], c[2]); err != nil {
			t.Errorf("ActTarget%v: %v", c, err)
		}
	}
	bad := [][3]string{
		{"drag", "#a", ""},                        // unknown action
		{"click", "  ", ""},                       // no selector
		{"click", "#a\u202e", ""},                 // hidden character
		{"click", strings.Repeat("a", 501), ""},   // too long
		{"type", "#a", ""},                        // type needs text
		{"click", "#a", "x"},                      // only type takes text
		{"type", "#a", strings.Repeat("é", 2001)}, // text too long
	}
	for _, c := range bad {
		if ActTarget(c[0], c[1], c[2]) == nil {
			t.Errorf("ActTarget%q: want an error", c)
		}
	}
}

type recorder struct{ got chan map[string]any }

func (r recorder) Emit(_ string, fields map[string]any) { r.got <- fields }

func TestActionsRoundTrip(t *testing.T) {
	ev := recorder{make(chan map[string]any, 1)}
	a := NewActions(ev)
	go func() {
		e := <-ev.got
		id := e["requestId"].(string)
		if err := a.Answer("p", "wrong", []byte(`{"action":"click"}`)); err == nil {
			t.Error("an answer to another request must be refused")
		}
		if err := a.Answer("p", id, []byte(`{"action":"click","element":"<button> Buy\u0000"}`)); err != nil {
			t.Error(err)
		}
	}()
	res, err := a.Request(context.Background(), "p", "click", "#buy", "")
	if err != nil || res.Action != "click" || res.Element != "<button> Buy" {
		t.Fatalf("got %+v, %v", res, err)
	}
}

func TestActionsNoWindow(t *testing.T) {
	a := NewActions(recorder{make(chan map[string]any, 1)})
	a.SetWait(10 * time.Millisecond)
	if _, err := a.Request(context.Background(), "p", "hover", "#a", ""); err == nil || !strings.Contains(err.Error(), "No orso window") {
		t.Fatalf("want the no-window error, got %v", err)
	}
}

// Every open window hears preview.act; only the first to claim it acts, so a click lands once.
func TestOnlyTheFirstWindowToClaimAnActionTakesIt(t *testing.T) {
	ev := recorder{make(chan map[string]any, 1)}
	a := NewActions(ev)
	a.SetWait(time.Second)
	go func() {
		id := (<-ev.got)["requestId"].(string)
		if err := a.Claim("p", "other"); err == nil {
			t.Error("a claim for another request must be refused")
		}
		if err := a.Claim("p", id); err != nil {
			t.Error("first claim:", err)
		}
		if err := a.Claim("p", id); err == nil || !strings.Contains(err.Error(), "another window") {
			t.Error("second claim must be refused, got", err)
		}
		_ = a.Answer("p", id, []byte(`{"action":"click","element":"<a>"}`))
	}()
	if _, err := a.Request(context.Background(), "p", "click", "#a", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.Claim("p", "gone"); err == nil {
		t.Fatal("no request is open; a claim must be refused")
	}
}

// The command going away (the agent stopped it) isn't reported as "no window acted".
func TestActionsSaysWhenTheCommandWentAway(t *testing.T) {
	a := NewActions(recorder{make(chan map[string]any, 1)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Request(ctx, "p", "click", "#a", ""); err == nil || strings.Contains(err.Error(), "No orso window") {
		t.Fatalf("want a cancelled error, got %v", err)
	}
}
