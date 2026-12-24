package platform

// Port of src/setup_prefs.rs: durable app-wide preferences (first-run dismissal, assistant
// order, rail tab order, keybinding overrides, tours seen, experimental features, the version whose update notice was closed). The desktop
// UI's origin is ephemeral so localStorage does not survive relaunch; these live next to the
// managed runtimes in the per-user orso data dir.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	dismissFile        = "setup-dismissed"
	assistantOrderFile = "assistant-order.json"
	railOrderFile      = "rail-order.json"
	keybindingsFile    = "keybindings.json"
	toursSeenFile      = "tours-seen.json"
	featuresFile       = "features.json"
	updateDismissFile  = "update-dismissed.json"
	updateAttemptFile  = "update-attempt.json"
)

// Keybindings maps an action id to a key string such as "Mod+Shift+O", or nil for no key.
type Keybindings = map[string]*string

// PrefsDir holds app-wide prefs (the parent of runtimes/).
func PrefsDir() string { return filepath.Dir(DefaultRuntimeDir()) }

// IsDismissed reports whether onboarding was dismissed on this machine.
func IsDismissed(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, dismissFile))
	return err == nil && fi.Mode().IsRegular()
}

// Dismiss persists dismissal so the wizard stays hidden across restarts.
func Dismiss(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, dismissFile), []byte("1"), 0o644)
}

// AssistantOrder is the saved order, first choice first; ok=false until the user reorders
// (or when the file is unreadable).
func AssistantOrder(dir string) ([]string, bool) { return readJSON[[]string](dir, assistantOrderFile) }
func SaveAssistantOrder(dir string, order []string) error {
	return writeJSON(dir, assistantOrderFile, list(order))
}

// RailOrder is the saved rail tab order; ok=false until the user reorders.
func RailOrder(dir string) ([]string, bool) { return readJSON[[]string](dir, railOrderFile) }
func SaveRailOrder(dir string, order []string) error {
	return writeJSON(dir, railOrderFile, list(order))
}

// KeybindingOverrides is the saved map; ok=false until the user changes one, or when the file
// is not a map of key strings.
func KeybindingOverrides(dir string) (Keybindings, bool) {
	return readJSON[Keybindings](dir, keybindingsFile)
}
func SaveKeybindings(dir string, overrides Keybindings) error {
	if overrides == nil {
		overrides = Keybindings{}
	}
	return writeJSON(dir, keybindingsFile, overrides)
}

// ToursSeen lists the first-run tours already finished or skipped; empty until one is.
func ToursSeen(dir string) []string {
	v, _ := readJSON[[]string](dir, toursSeenFile)
	return list(v)
}
func SaveToursSeen(dir string, tours []string) error {
	return writeJSON(dir, toursSeenFile, list(tours))
}

// Features lists the experimental features turned on; empty until one is.
func Features(dir string) []string {
	v, _ := readJSON[[]string](dir, featuresFile)
	return list(v)
}
func SaveFeatures(dir string, enabled []string) error {
	return writeJSON(dir, featuresFile, list(enabled))
}

// DismissedUpdate is the version whose update notice was closed; "" until one is.
func DismissedUpdate(dir string) string {
	v, _ := readJSON[string](dir, updateDismissFile)
	return v
}
func SaveDismissedUpdate(dir, version string) error {
	return writeJSON(dir, updateDismissFile, version)
}

// UpdateAttempt is the version the app last closed to install; "" when none is, or when it worked.
func UpdateAttempt(dir string) string {
	v, _ := readJSON[string](dir, updateAttemptFile)
	return v
}
func SaveUpdateAttempt(dir, version string) error {
	return writeJSON(dir, updateAttemptFile, version)
}

// ClearUpdateAttempt deletes the file, which also works on a full disk.
func ClearUpdateAttempt(dir string) error {
	if err := os.Remove(filepath.Join(dir, updateAttemptFile)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// list keeps a nil slice serialising as [] like Rust's Vec.
func list(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func readJSON[T any](dir, file string) (T, bool) {
	var p *T // stays nil on JSON null, which serde rejects too
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil || json.Unmarshal(b, &p) != nil || p == nil {
		var zero T
		return zero, false
	}
	return *p, true
}

// writeJSON writes a temp file and renames it, so a crash never leaves half a file behind.
func writeJSON(dir, file string, v any) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, file+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, file))
}
