package preview

// Screenshots the agent asks for (`orso ctl screenshot`), src/preview/screenshots.rs.
//
// The daemon can't see the page, so it asks the app: a `preview.capture` event goes out, an app
// window answers POST /api/projects/{id}/screenshots/{requestId}, and the waiting command gets
// the path of the saved PNG. One request per project at a time. Files go to
// {state dir}/{project}/screenshots/, named by the daemon, never by anything the app sent.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// MaxPNGBytes is the largest PNG accepted.
const MaxPNGBytes = 4 * 1024 * 1024

// shotWait: how long a command waits for a window, inside the CLI's own 10-second limit.
const shotWait = 9 * time.Second

const notSaved = "The screenshot couldn't be saved."

const messageMax = 300

// NoWindow is what the waiting command is told when no window answered in time.
const NoWindow = "No orso window took the screenshot. Open this project in orso, then try again."

var pngMagic = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

// Shot is a saved screenshot.
type Shot struct {
	Path   string `json:"path"`
	Width  uint32 `json:"width"`
	Height uint32 `json:"height"`
}

type outcome struct {
	shot Shot
	err  string // a window's message, or notSaved
}

type slot struct {
	requestID string
	answer    chan outcome // buffered 1
}

// Screenshots is the one-slot-per-project request registry plus the store.
type Screenshots struct {
	StateDir string
	Events   Events

	mu    sync.Mutex
	slots map[string]slot
	wait  time.Duration
}

func NewScreenshots(stateDir string, events Events) *Screenshots {
	return &Screenshots{StateDir: stateDir, Events: events, slots: map[string]slot{}, wait: shotWait}
}

// SetWait changes how long a command waits for a window (tests shorten it).
func (s *Screenshots) SetWait(d time.Duration) {
	s.mu.Lock()
	s.wait = d
	s.mu.Unlock()
}

func (s *Screenshots) begin(project string) (slot, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.slots[project]; busy {
		return slot{}, 0, platform.Conflict("A screenshot is already being taken, try again.")
	}
	sl := slot{requestID: randomToken(), answer: make(chan outcome, 1)}
	s.slots[project] = sl
	return sl, s.wait, nil
}

func (s *Screenshots) isWaiting(project, requestID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.slots[project]
	return ok && sl.requestID == requestID
}

// take forgets the project's request if it is still requestID, handing back its answer channel.
func (s *Screenshots) take(project, requestID string) (chan outcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.slots[project]
	if !ok || sl.requestID != requestID {
		return nil, false
	}
	delete(s.slots, project)
	return sl.answer, true
}

// ShotDevices are the sizes a screenshot is laid out at: the preview's own devices.
var ShotDevices = []string{"desktop", "tablet", "mobile"}

const shotPathMax = 2048

// ShotTarget checks the page and size an agent asked for, filling in the home page at desktop
// size. The path must stay on the project's preview (no scheme or host), so it starts with one
// "/" and has no backslash (browsers read `/\x` as "//x"), spaces or hidden characters.
func ShotTarget(path, device string) (string, string, error) {
	if path == "" {
		path = "/"
	}
	if device == "" {
		device = "desktop"
	}
	if !slices.Contains(ShotDevices, device) {
		return "", "", platform.BadReq(fmt.Sprintf("--device must be desktop, tablet or mobile, not %q", device))
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || len(path) > shotPathMax ||
		strings.ContainsFunc(path, func(c rune) bool { return c == '\\' || unicode.IsSpace(c) || hidden(c) }) {
		return "", "", platform.BadReq("--path must be a path on the project's preview, like /about (no scheme or host)")
	}
	return path, device, nil
}

// Request asks the app for a picture of path on the project's preview, laid out at device, and
// waits. Both come checked by ShotTarget. ctx ending (the command went away) forgets the
// request like the deadline does.
func (s *Screenshots) Request(ctx context.Context, project, path, device string) (Shot, error) {
	sl, wait, err := s.begin(project)
	if err != nil {
		return Shot{}, err
	}
	defer s.take(project, sl.requestID)
	s.Events.Emit("preview.capture", map[string]any{
		"projectId": project, "requestId": sl.requestID, "path": path, "device": device,
	})
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case o := <-sl.answer:
		if o.err != "" {
			return Shot{}, platform.AgentErr(o.err)
		}
		return o.shot, nil
	case <-timer.C:
	case <-ctx.Done():
	}
	return Shot{}, platform.AgentErr(NoWindow).WithStatus(504)
}

func noneWaiting() error { return platform.Enoent("No screenshot is waiting for that request") }

// Answer is an app window's answer to requestID: a whole PNG (saved and handed to the waiting
// command) or {"error": message}. A refused body doesn't use the request up.
func (s *Screenshots) Answer(project, requestID, contentType string, body []byte) error {
	if !s.isWaiting(project, requestID) {
		return noneWaiting()
	}
	if contentType == "application/json" {
		var v struct {
			Error *string `json:"error"`
		}
		if json.Unmarshal(body, &v) != nil || v.Error == nil || strings.TrimSpace(*v.Error) == "" {
			return platform.BadReq(`expected {"error": "<message>"}`)
		}
		answer, ok := s.take(project, requestID)
		if !ok {
			return noneWaiting()
		}
		answer <- outcome{err: tidy(*v.Error)}
		return nil
	}
	if contentType != "image/png" {
		return platform.BadReq("expected image/png or application/json")
	}
	w, h, err := pngSize(body)
	if err != nil {
		return err
	}
	// Take the request first: an answer that lost the race saves nothing.
	answer, ok := s.take(project, requestID)
	if !ok {
		return noneWaiting()
	}
	dir, err := filepath.Abs(filepath.Join(s.StateDir, project, "screenshots"))
	path := filepath.Join(dir, randomToken()+".png")
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(path, body, 0o644)
	}
	if err != nil {
		// The window did its part: tell the command the real reason.
		answer <- outcome{err: notSaved}
		return platform.IOErr("saving the screenshot failed")
	}
	pruneShots(dir, path)
	// shortcut: Rust removes the file when the command gave up while it was being saved; here
	// the buffered answer is just never read. Add a handshake if orphan files show up.
	answer <- outcome{shot: Shot{Path: path, Width: w, Height: h}}
	return nil
}

// keepShots: how many PNGs a project's screenshots folder keeps.
const keepShots = 10

// pruneShots deletes the oldest PNGs in dir by modified time until keepShots remain. The one
// just saved always stays. Best effort: a file it can't read or delete is left.
func pruneShots(dir, saved string) {
	type shot struct {
		path string
		mod  time.Time
	}
	var older []shot
	entries, _ := os.ReadDir(dir)
	for _, d := range entries {
		p := filepath.Join(dir, d.Name())
		if !d.Type().IsRegular() || filepath.Ext(p) != ".png" || p == saved {
			continue
		}
		if info, err := d.Info(); err == nil {
			older = append(older, shot{p, info.ModTime()})
		}
	}
	slices.SortFunc(older, func(a, b shot) int { return b.mod.Compare(a.mod) })
	for _, s := range older[min(len(older), keepShots-1):] {
		os.Remove(s.path)
	}
}

// hidden: a control character, or one that draws nothing but changes how the text reads.
func hidden(c rune) bool {
	return unicode.IsControl(c) ||
		(c >= 0x200B && c <= 0x200F) || (c >= 0x202A && c <= 0x202E) ||
		(c >= 0x2060 && c <= 0x2064) || (c >= 0x2066 && c <= 0x2069) ||
		c == 0xFEFF || (c >= 0xE0000 && c <= 0xE007F)
}

// tidy: hidden characters become spaces and the message is cut at messageMax characters.
func tidy(message string) string {
	out := []rune(strings.TrimSpace(strings.Map(func(c rune) rune {
		if hidden(c) {
			return ' '
		}
		return c
	}, message)))
	if len(out) > messageMax {
		out = out[:messageMax]
	}
	return string(out)
}

// pngSize: width and height from the IHDR chunk, which is always first.
func pngSize(b []byte) (uint32, uint32, error) {
	notPNG := platform.BadReq("Not a PNG image")
	if len(b) < 24 || !bytes.HasPrefix(b, pngMagic) || string(b[12:16]) != "IHDR" {
		return 0, 0, notPNG
	}
	w, h := binary.BigEndian.Uint32(b[16:20]), binary.BigEndian.Uint32(b[20:24])
	if w == 0 || h == 0 {
		return 0, 0, notPNG
	}
	return w, h, nil
}
