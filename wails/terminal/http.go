package terminal

import (
	"encoding/json"
	"net/http"
	"strconv"

	"golang.org/x/net/websocket"

	"github.com/Blaise1030/orso/wails/platform"
)

// Register adds WS /ws/terminal?command=…&cols=…&rows=… (src/terminal/http.rs). origin is the
// configured app origin for the WS Origin check; auth is the REST middleware's, around mux.
//
// Server → client: binary frames are terminal output, then one text frame
// {"type":"exit","code":n|null}. Client → server: text frames {"type":"input","data":"…"} and
// {"type":"resize","cols":n,"rows":n}.
func Register(mux *http.ServeMux, origin string) {
	mux.HandleFunc("GET /ws/terminal", func(w http.ResponseWriter, r *http.Request) {
		var o *string
		if v, ok := r.Header["Origin"]; ok && len(v) > 0 {
			o = &v[0]
		}
		if !platform.WSOriginAllowed(o, origin) {
			e := platform.Unauth("origin not allowed")
			e.Status = http.StatusForbidden
			platform.Reply(w, 0, nil, e)
			return
		}
		q := r.URL.Query()
		command, err := platform.Query(r, "command")
		cols, rows := uint16(80), uint16(24)
		for _, p := range []struct {
			name string
			v    *uint16
		}{{"cols", &cols}, {"rows", &rows}} {
			if err == nil && q.Has(p.name) {
				n, perr := strconv.ParseUint(q.Get(p.name), 10, 16)
				if perr != nil {
					err = platform.BadReq("invalid query: " + p.name + " must be a number 0-65535")
				}
				*p.v = uint16(n)
			}
		}
		// Refuse before upgrading, so a disallowed command is a plain HTTP error.
		var session *Session
		if err == nil {
			session, err = Start(command, cols, rows)
		}
		if err != nil {
			platform.Reply(w, 0, nil, err)
			return
		}
		// The Origin was checked above; x/net's default handshake would demand one.
		websocket.Server{
			Handshake: func(*websocket.Config, *http.Request) error { return nil },
			Handler:   func(ws *websocket.Conn) { pump(ws, session) },
		}.ServeHTTP(w, r)
		session.Close() // no-op after pump; covers a failed upgrade
	})
}

// frame is one received message with its type, so binary frames from the client are ignored.
type frame struct {
	text bool
	data []byte
}

var frames = websocket.Codec{
	Marshal: func(v any) ([]byte, byte, error) { return nil, 0, nil },
	Unmarshal: func(data []byte, payloadType byte, v any) error {
		*v.(*frame) = frame{payloadType == websocket.TextFrame, data}
		return nil
	},
}

type clientMessage struct {
	Type       string
	Data       *string
	Cols, Rows *uint16
}

func pump(ws *websocket.Conn, s *Session) {
	defer s.Close() // the page closed or navigated away: hang up the command
	incoming, stop := make(chan frame), make(chan struct{})
	defer close(stop)
	go func() {
		defer close(incoming)
		for {
			var f frame
			if frames.Receive(ws, &f) != nil {
				return
			}
			select {
			case incoming <- f:
			case <-stop:
				return
			}
		}
	}()
	// Forward output until the command (and anything it started) has closed the terminal.
	for out := s.Output; out != nil; {
		select {
		case chunk, ok := <-out:
			if !ok {
				out = nil
				break
			}
			if websocket.Message.Send(ws, chunk) != nil {
				return
			}
		case f, ok := <-incoming:
			if !ok {
				return
			}
			var m clientMessage
			if !f.text || json.Unmarshal(f.data, &m) != nil {
				continue
			}
			switch {
			case m.Type == "input" && m.Data != nil:
				_ = s.Input([]byte(*m.Data))
			case m.Type == "resize" && m.Cols != nil && m.Rows != nil:
				s.Resize(*m.Cols, *m.Rows)
			}
		}
	}
	done, _ := json.Marshal(map[string]any{"type": "exit", "code": <-s.Exit})
	_ = websocket.Message.Send(ws, string(done))
	ws.Close()
}
