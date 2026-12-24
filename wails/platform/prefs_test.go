package platform

// Port of the #[cfg(test)] block in src/setup_prefs.rs.

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDismissPersistsAcrossReads(t *testing.T) {
	dir := t.TempDir()
	if IsDismissed(dir) {
		t.Fatal("dismissed")
	}
	if err := Dismiss(dir); err != nil || !IsDismissed(dir) {
		t.Fatal(err)
	}
}

func TestAssistantOrderRoundTrips(t *testing.T) {
	dir := t.TempDir()
	if _, ok := AssistantOrder(dir); ok {
		t.Fatal("order before save")
	}
	order := []string{"claude", "opencode"}
	SaveAssistantOrder(dir, order)
	if got, ok := AssistantOrder(dir); !ok || !reflect.DeepEqual(got, order) {
		t.Fatal(got)
	}
}

func TestUpdateAttemptIsForgottenOnceCleared(t *testing.T) {
	dir := t.TempDir()
	if err := ClearUpdateAttempt(dir); err != nil {
		t.Fatalf("nothing to clear: %v", err)
	}
	if err := SaveUpdateAttempt(dir, "0.2.0"); err != nil || UpdateAttempt(dir) != "0.2.0" {
		t.Fatalf("attempt = %q (%v), want 0.2.0", UpdateAttempt(dir), err)
	}
	if err := ClearUpdateAttempt(dir); err != nil || UpdateAttempt(dir) != "" {
		t.Fatalf("attempt after clearing = %q (%v), want none", UpdateAttempt(dir), err)
	}
}

func TestToursSeenRoundTripAndStartEmpty(t *testing.T) {
	dir := t.TempDir()
	if len(ToursSeen(dir)) != 0 {
		t.Fatal("not empty")
	}
	SaveToursSeen(dir, []string{"modes"})
	if got := ToursSeen(dir); !reflect.DeepEqual(got, []string{"modes"}) {
		t.Fatal(got)
	}
}

func TestRailOrderRoundTripsApartFromTheAssistantOrder(t *testing.T) {
	dir := t.TempDir()
	if _, ok := RailOrder(dir); ok {
		t.Fatal("order before save")
	}
	order := []string{"history", "preview"}
	SaveRailOrder(dir, order)
	if got, ok := RailOrder(dir); !ok || !reflect.DeepEqual(got, order) {
		t.Fatal(got)
	}
	if _, ok := AssistantOrder(dir); ok {
		t.Fatal("assistant order leaked")
	}
}

func TestKeybindingsRoundTripKeepingNullAsNoKey(t *testing.T) {
	dir := t.TempDir()
	if _, ok := KeybindingOverrides(dir); ok {
		t.Fatal("overrides before save")
	}
	key := "Mod+Shift+K"
	m := Keybindings{"newTask": &key, "chat": nil}
	SaveKeybindings(dir, m)
	if got, ok := KeybindingOverrides(dir); !ok || !reflect.DeepEqual(got, m) {
		t.Fatal(got)
	}
	if _, ok := RailOrder(dir); ok {
		t.Fatal("rail order leaked")
	}
}

func TestAnEmptyKeybindingsMapIsSavedAndDiffersFromNone(t *testing.T) {
	dir := t.TempDir()
	SaveKeybindings(dir, Keybindings{})
	if got, ok := KeybindingOverrides(dir); !ok || len(got) != 0 {
		t.Fatal(got, ok)
	}
}

func TestKeybindingsThatAreNotAMapOfStringsReadAsNone(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{`{not json`, `["Mod+K"]`, `{"newTask": 7}`, `{"newTask": ["Mod+K"]}`, ` null`} {
		os.WriteFile(filepath.Join(dir, keybindingsFile), []byte(bad), 0o644)
		if _, ok := KeybindingOverrides(dir); ok {
			t.Error(bad)
		}
	}
}

func TestUnreadableAssistantOrderReadsAsNone(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, assistantOrderFile), []byte("{not json"), 0o644)
	if _, ok := AssistantOrder(dir); ok {
		t.Fatal("read garbage")
	}
}

func TestDismissedUpdateRoundTripsAndStartsEmpty(t *testing.T) {
	dir := t.TempDir()
	if got := DismissedUpdate(dir); got != "" {
		t.Fatal(got)
	}
	if err := SaveDismissedUpdate(dir, "0.1.42"); err != nil {
		t.Fatal(err)
	}
	if got := DismissedUpdate(dir); got != "0.1.42" {
		t.Fatalf("got %q, want 0.1.42", got)
	}
}
