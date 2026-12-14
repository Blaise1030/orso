package content

import (
	"net/http"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// PreviewReason is why collections the preview defines are read-only while it is stopped.
const PreviewReason = "Start the preview to edit content"

// Previews finds a project's running preview content endpoint (POST /__orso). The dev-server
// port implements it; it returns nil while no preview with the integration is ready.
type Previews interface {
	ContentEndpoint(project string) (*Endpoint, error)
}

// Events publishes daemon events (checkpoint.created, fs.change); *platform.EventBus has it.
type Events interface {
	Emit(kind string, fields map[string]any)
}

// Identity is the signed-in GitHub user, for the {userName} and {userEmail} commit tokens;
// the github port implements it.
type Identity interface {
	Identity() (name, email string)
}

// Deps are the other modules content works with; nil members mean "none": no preview is ever
// running, events go nowhere, and commit templates get empty user tokens.
type Deps struct {
	Previews Previews
	Events   Events
	Identity Identity
}

// Register adds the /api/content routes (src/content/http) and the media library routes
// (/api/projects/{id}/media/{library}) to mux.
func Register(mux *http.ServeMux, projects platform.Projects, deps Deps) {
	h := handlers{projects, deps}
	mux.HandleFunc("GET /api/content/collections", h.collections)
	mux.HandleFunc("GET /api/content/entries", h.entries)
	mux.HandleFunc("GET /api/content/entry", h.entry)
	mux.HandleFunc("GET /api/content/history", h.history)
	mux.HandleFunc("GET /api/content/history/{sha}", h.version)
	mux.HandleFunc("POST /api/content/entry", h.save(true))
	mux.HandleFunc("PUT /api/content/entry", h.save(false))
	mux.HandleFunc("DELETE /api/content/entry", h.delete)
	mux.HandleFunc("POST /api/content/entry/translation", h.translation)
	mux.HandleFunc("POST /api/content/entry/impact", h.impact)
	mux.HandleFunc("POST /api/content/entry/rename", h.rename)
	mux.HandleFunc("POST /api/content/preview-path", h.previewPath)
	mux.HandleFunc("GET /api/projects/{id}/media/{library}", h.mediaList)
	mux.HandleFunc("POST /api/projects/{id}/media/{library}", h.mediaUpload)
	mux.HandleFunc("DELETE /api/projects/{id}/media/{library}", h.mediaDelete)
}

type handlers struct {
	projects platform.Projects
	deps     Deps
}

type query struct {
	project        platform.Project
	projectID      string
	collection, id *string
	locale         *string
}

// query reads ?project=&collection=&id=&locale= (src/content/http ContentQuery).
func (h handlers) query(r *http.Request) (*query, error) {
	id, err := platform.Query(r, "project")
	if err != nil {
		return nil, err
	}
	p, err := h.projects.Get(id)
	if err != nil {
		return nil, err
	}
	q := &query{project: p, projectID: id}
	values := r.URL.Query()
	opt := func(k string) *string {
		if !values.Has(k) {
			return nil
		}
		v := values.Get(k)
		return &v
	}
	q.collection, q.id, q.locale = opt("collection"), opt("id"), opt("locale")
	return q, nil
}

func (q *query) need() (string, string, error) {
	if q.collection == nil {
		return "", "", platform.BadReq("collection is required")
	}
	if q.id == nil {
		return "", "", platform.BadReq("id is required")
	}
	return *q.collection, *q.id, nil
}

// GET /api/content/collections?project= → {collections, nav, media?}.
func (h handlers) collections(w http.ResponseWriter, r *http.Request) {
	body, err := func() (*Obj, error) {
		q, err := h.query(r)
		if err != nil {
			return nil, err
		}
		collections, nav, err := ListCatalog(q.project.Dir)
		if err != nil {
			return nil, err
		}
		ep, err := h.endpoint(q.projectID)
		if err != nil {
			return nil, err
		}
		if ep == nil {
			for _, c := range collections {
				if c.Editable && !c.fromSettings {
					c.Editable = false
					c.Reason = strp(PreviewReason)
				}
			}
		}
		if collections == nil {
			collections = []*Collection{}
		}
		body := obj("collections", collections, "nav", nav)
		// Where saved uploads live, so the editor can show `output` URLs from the project's files.
		if media := mediaLibraries(q.project.Dir); media != nil {
			// One unnamed library stays an object for older clients; a list is an array.
			if len(media) == 1 && media[0].Name == "default" {
				body.Set("media", media[0].wire(false))
			} else {
				list := make([]any, len(media))
				for i, m := range media {
					list[i] = m.wire(true)
				}
				body.Set("media", list)
			}
		}
		return body, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// GET /api/content/entries?project=&collection= → {entries}.
func (h handlers) entries(w http.ResponseWriter, r *http.Request) {
	var list []EntrySummary
	q, err := h.query(r)
	if err == nil && q.collection == nil {
		err = platform.BadReq("collection is required")
	}
	if err == nil {
		list, err = ListEntries(q.project.Dir, *q.collection)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"entries": list}, err)
}

// GET /api/content/entry?project=&collection=&id=&locale= → the entry.
func (h handlers) entry(w http.ResponseWriter, r *http.Request) {
	var e *Entry
	q, err := h.query(r)
	if err == nil {
		var name, id string
		if name, id, err = q.need(); err == nil {
			e, err = ReadEntryIn(q.project.Dir, name, id, q.locale)
		}
	}
	platform.Reply(w, http.StatusOK, e, err)
}

func (h handlers) historyEntry(r *http.Request) (string, *Entry, error) {
	q, err := h.query(r)
	if err != nil {
		return "", nil, err
	}
	name, id, err := q.need()
	if err != nil {
		return "", nil, err
	}
	e, err := ReadEntry(q.project.Dir, name, id)
	return q.project.Dir, e, err
}

// GET /api/content/history?project=&collection=&id= → {versions}, newest first.
func (h handlers) history(w http.ResponseWriter, r *http.Request) {
	var versions []FileVersion
	dir, e, err := h.historyEntry(r)
	if err == nil {
		versions, err = FileLog(dir, e.Path)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"versions": versions}, err)
}

type versionBody struct {
	Sha       string `json:"sha"`
	Path      string `json:"path"`
	Source    string `json:"source"`
	Fields    any    `json:"fields"`
	Body      string `json:"body"`
	Parseable bool   `json:"parseable"`
}

// GET /api/content/history/{sha}?project=&collection=&id= → the entry as of that version; sha may
// be a prefix.
func (h handlers) version(w http.ResponseWriter, r *http.Request) {
	sha := r.PathValue("sha")
	body, err := func() (*versionBody, error) {
		dir, e, err := h.historyEntry(r)
		if err != nil {
			return nil, err
		}
		log, err := FileLog(dir, e.Path)
		if err != nil {
			return nil, err
		}
		var v *FileVersion
		for i := range log {
			if strings.HasPrefix(log[i].Sha, sha) {
				v = &log[i]
				break
			}
		}
		if v == nil {
			return nil, platform.Enoent("no version " + sha + " of this entry")
		}
		source, err := FileAt(dir, v.Sha, v.Path)
		if err != nil {
			return nil, err
		}
		var old *Entry
		if c, err := collection(dir, e.Collection); err == nil {
			old = c.entry(e.ID, v.Path, source, e.Branch)
		} else {
			old = buildEntry(e.Collection, e.ID, v.Path, e.Kind, source, e.Branch)
		}
		_, isArr := old.Fields.([]any)
		parseable := asObj(old.Fields) != nil || isArr
		return &versionBody{v.Sha, old.Path, old.Source, old.Fields, old.Body, parseable}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// POST /api/content/entry creates an entry; PUT updates the one opened at branch with hash.
func (h handlers) save(create bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e, err := func() (*SavedEntry, error) {
			req, err := readSaveRequest(w, r, create)
			if err != nil {
				return nil, err
			}
			return h.saveEntry(req)
		}()
		platform.Reply(w, http.StatusOK, e, err)
	}
}

// jsonBody reads a JSON object body into its required string fields (serde rejects a missing
// one) and returns the object for the optional ones.
func jsonBody(r *http.Request, shape string, required ...string) (*Obj, []string, error) {
	bad := func(msg string) error { return platform.BadReq("expected JSON body {" + shape + "}: " + msg) }
	data, err := readAllLimited(r, maxEndpointBody)
	if err != nil {
		return nil, nil, bad(err.Error())
	}
	v, err := parseJSON(data)
	if err != nil {
		return nil, nil, bad(err.Error())
	}
	m := asObj(v)
	if m == nil {
		return nil, nil, bad("expected an object")
	}
	out := make([]string, len(required))
	for i, k := range required {
		s, ok := asStr(m.V(k))
		if !ok {
			return nil, nil, bad("missing or invalid field `" + k + "`")
		}
		out[i] = s
	}
	if v, ok := m.Get("message"); ok && v != nil {
		if _, isStr := asStr(v); !isStr {
			return nil, nil, bad("invalid field `message`")
		}
	}
	return m, out, nil
}

func optMessage(m *Obj) *string {
	if s, ok := asStr(m.V("message")); ok {
		return &s
	}
	return nil
}

// POST /api/content/entry/translation copies an entry's default-language file to a missing
// language on the active change.
func (h handlers) translation(w http.ResponseWriter, r *http.Request) {
	e, err := func() (*Entry, error) {
		_, f, err := jsonBody(r, "project, collection, id, locale, branch", "project", "collection", "id", "locale", "branch")
		if err != nil {
			return nil, err
		}
		return h.createTranslation(&translationRequest{f[0], f[1], f[2], f[3], f[4]})
	}()
	platform.Reply(w, http.StatusOK, e, err)
}

// POST /api/content/preview-path resolves the entry's site-relative preview path.
func (h handlers) previewPath(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		_, f, err := jsonBody(r, "project, collection, id", "project", "collection", "id")
		if err != nil {
			return nil, err
		}
		p, err := h.projects.Get(f[0])
		if err != nil {
			return nil, err
		}
		entry, err := ReadEntry(p.Dir, f[1], f[2])
		if err != nil {
			return nil, err
		}
		c, err := collection(p.Dir, f[1])
		if err != nil {
			return nil, err
		}
		fields := asObj(entry.Fields)
		if fields == nil {
			fields = NewObj()
		}
		if c.Preview != nil {
			path, err := previewLink(*c.Preview, entry.ID, c.primaryKey(), fields, time.Now())
			if err != nil {
				return nil, platform.BadReq(err.Error())
			}
			return map[string]any{"path": path}, nil
		}
		ep, err := h.endpoint(f[0])
		if err != nil {
			return nil, err
		}
		if ep == nil {
			return nil, devserverErr(PreviewReason)
		}
		path, err := integrationPreviewPath(ep, f[1], f[2], fields)
		if err != nil {
			return nil, err
		}
		return map[string]any{"path": path}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// POST /api/content/entry/impact is the dry run for a rename or delete confirmation.
func (h handlers) impact(w http.ResponseWriter, r *http.Request) {
	body, err := func() (*Impact, error) {
		_, f, err := jsonBody(r, "project, collection, id", "project", "collection", "id")
		if err != nil {
			return nil, err
		}
		p, err := h.projects.Get(f[0])
		if err != nil {
			return nil, err
		}
		return inspectImpact(p.Dir, f[1], f[2])
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// POST /api/content/entry/rename → {entry, entries} for the renamed collection.
func (h handlers) rename(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		m, f, err := jsonBody(r, "project, collection, id, slug, branch, hash", "project", "collection", "id", "slug", "branch", "hash")
		if err != nil {
			return nil, err
		}
		p, err := h.projects.Get(f[0])
		if err != nil {
			return nil, err
		}
		entry, err := h.renameEntry(&renameRequest{f[0], f[1], f[2], f[3], f[4], f[5], optMessage(m)})
		if err != nil {
			return nil, err
		}
		list, err := ListEntries(p.Dir, f[1])
		if err != nil {
			return nil, err
		}
		return map[string]any{"entry": entry, "entries": list}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// DELETE /api/content/entry → {entries} for the collection.
func (h handlers) delete(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		m, f, err := jsonBody(r, "project, collection, id, branch, hash", "project", "collection", "id", "branch", "hash")
		if err != nil {
			return nil, err
		}
		p, err := h.projects.Get(f[0])
		if err != nil {
			return nil, err
		}
		if err := h.deleteEntry(&deleteRequest{f[0], f[1], f[2], f[3], f[4], optMessage(m)}); err != nil {
			return nil, err
		}
		list, err := ListEntries(p.Dir, f[1])
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": list}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}
