package preview

// Canvas comment pins, {state_dir}/{project}/pins.json (src/preview/pins.rs).
//
// The file holds the project's pins and the next pin number, which only ever goes up. Every
// read and write takes that file's lock; a write goes to a temp file renamed over the old one;
// a file that isn't valid JSON is moved aside to pins.json.bad and the store starts empty.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const pinsFile = "pins.json"

// Pin is one canvas pin; Number is its identity within the project.
type Pin struct {
	Number    uint64  `json:"number"`
	Path      string  `json:"path"`
	Device    string  `json:"device"`
	Selector  string  `json:"selector"`
	File      *string `json:"file,omitempty"`
	Loc       *string `json:"loc,omitempty"`
	FX        float64 `json:"fx"`
	FY        float64 `json:"fy"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	SessionID string  `json:"sessionId"`
	Note      string  `json:"note"`
	CreatedAt uint64  `json:"createdAt"`
	Resolved  bool    `json:"resolved"`
}

// NewPin is what a caller supplies; the store adds the number, time and state.
type NewPin struct {
	Path      string
	Device    string
	Selector  string
	File      *string
	Loc       *string
	FX, FY    float64
	X, Y      float64
	SessionID string
	Note      string
}

type storedPins struct {
	Next uint64 `json:"next"`
	Pins []Pin  `json:"pins"`
}

var pinLocks sync.Map // file path -> *sync.Mutex

func pinLock(file string) func() {
	l, _ := pinLocks.LoadOrStore(file, &sync.Mutex{})
	m := l.(*sync.Mutex)
	m.Lock()
	return m.Unlock
}

func pinsPath(stateDir, project string) string {
	return filepath.Join(stateDir, project, pinsFile)
}

// readPins: a missing file is empty; one that isn't valid JSON is moved to pins.json.bad. Any
// other read error is returned, so a good file is never moved for a passing I/O failure.
func readPins(file string) (storedPins, error) {
	empty := storedPins{Next: 1, Pins: []Pin{}}
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	var s storedPins
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&s); err != nil || s.Pins == nil || dec.More() {
		_ = os.Rename(file, file+".bad")
		return empty, nil
	}
	return s, nil
}

func writePins(file string, s storedPins) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// ListPins: the project's pins in the order they were made; an unreadable file lists as empty.
func ListPins(stateDir, project string) []Pin {
	file := pinsPath(stateDir, project)
	defer pinLock(file)()
	s, _ := readPins(file)
	return s.Pins
}

// CreatePin saves a pin under the project's next number. On an error nothing is saved and the
// number is not used up.
func CreatePin(stateDir, project string, n NewPin) (Pin, error) {
	file := pinsPath(stateDir, project)
	defer pinLock(file)()
	s, err := readPins(file)
	if err != nil {
		return Pin{}, err
	}
	pin := Pin{Number: s.Next, Path: n.Path, Device: n.Device, Selector: n.Selector, File: n.File,
		Loc: n.Loc, FX: n.FX, FY: n.FY, X: n.X, Y: n.Y, SessionID: n.SessionID, Note: n.Note,
		CreatedAt: uint64(time.Now().UnixMilli())}
	s.Next++
	s.Pins = append(s.Pins, pin)
	return pin, writePins(file, s)
}

// DeletePin removes a pin; the counter is untouched. false when there was no such pin.
func DeletePin(stateDir, project string, number uint64) (bool, error) {
	file := pinsPath(stateDir, project)
	defer pinLock(file)()
	s, err := readPins(file)
	if err != nil {
		return false, err
	}
	kept := s.Pins[:0:0]
	for _, p := range s.Pins {
		if p.Number != number {
			kept = append(kept, p)
		}
	}
	if len(kept) == len(s.Pins) {
		return false, nil
	}
	s.Pins = kept
	return true, writePins(file, s)
}

// SetPinResolved sets or clears a pin's resolved flag; nil when there was no such pin.
func SetPinResolved(stateDir, project string, number uint64, resolved bool) (*Pin, error) {
	file := pinsPath(stateDir, project)
	defer pinLock(file)()
	s, err := readPins(file)
	if err != nil {
		return nil, err
	}
	for i := range s.Pins {
		if s.Pins[i].Number == number {
			s.Pins[i].Resolved = resolved
			pin := s.Pins[i]
			return &pin, writePins(file, s)
		}
	}
	return nil, nil
}
