package content

// The media library (`media` in the settings file): list, upload and delete the files in its
// `input` folder (src/content/media.rs, src/content/http/media.rs). Paths on the wire are
// relative to the library and checked to stay inside it; uploads and deletes need the active
// change and each is a checkpoint on it.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/platform"
)

const (
	defaultPerPage = 100
	maxPerPage     = 500
)

// MediaFile is a file in the library.
type MediaFile struct {
	Name string `json:"name"`
	Path string `json:"path"` // relative to the library's input folder
	URL  string `json:"url"`  // output + "/" + the encoded path
	Size int64  `json:"size"`
}

// MediaFolder is a subfolder of the library.
type MediaFolder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// MediaListing is one page of a library folder: every subfolder, and a page of its files.
type MediaListing struct {
	Library string        `json:"library"`
	Input   string        `json:"input"`
	Output  string        `json:"output"`
	Path    string        `json:"path"`
	Folders []MediaFolder `json:"folders"`
	Files   []MediaFile   `json:"files"`
	Page    int           `json:"page"`
	PerPage int           `json:"perPage"`
	Total   int           `json:"total"`
}

func noLibrary(m string) error { return platform.Enoent(m).WithReason("no_media_library") }

// library: the library called name in the project's settings.
func library(root, name string) (*MediaConfig, error) {
	libs := mediaLibraries(root)
	if libs == nil {
		return nil, noLibrary("This project has no media library; set media in orso.yml")
	}
	for _, m := range libs {
		if m.Name == name {
			return m, nil
		}
	}
	return nil, noLibrary("no such media library: " + name)
}

// libraryRel checks rel as a path inside a library: no empty, ., .. or hidden parts. "" is
// the library itself, allowed only when rootOK.
func libraryRel(rel string, rootOK bool) (string, error) {
	if rel == "" {
		if rootOK {
			return rel, nil
		}
		return "", unsafePath("name a file in the media library")
	}
	fine := !strings.ContainsAny(rel, "\\\x00")
	for _, part := range strings.Split(rel, "/") {
		fine = fine && part != "" && !strings.HasPrefix(part, ".")
	}
	if !fine {
		return "", unsafePath("media paths stay inside the library")
	}
	return rel, nil
}

func projectRel(m *MediaConfig, rel string) string {
	if rel == "" {
		return m.Input
	}
	return m.Input + "/" + rel
}

func mediaURL(m *MediaConfig, rel string) string {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		parts[i] = urlSegment(p)
	}
	return m.Output + "/" + strings.Join(parts, "/")
}

// mediaList lists the folder rel of the library: subfolders, then perPage files from page
// (from 1). Hidden files and symlinks are left out; a missing folder lists nothing.
func mediaList(root, name, rel string, page, perPage *int) (*MediaListing, error) {
	m, err := library(root, name)
	if err != nil {
		return nil, err
	}
	if rel, err = libraryRel(rel, true); err != nil {
		return nil, err
	}
	dir, err := resolveAs(root, projectRel(m, rel), leafDir)
	if err != nil {
		return nil, err
	}
	folders, files := []MediaFolder{}, []MediaFile{}
	if list, err := os.ReadDir(dir); err == nil {
		for _, e := range list {
			n := e.Name()
			if strings.HasPrefix(n, ".") {
				continue
			}
			meta, err := os.Lstat(filepath.Join(dir, n))
			if err != nil {
				return nil, platform.FromIO(err)
			}
			p := inFolder(rel, n)
			if meta.IsDir() {
				folders = append(folders, MediaFolder{n, p})
			} else if meta.Mode().IsRegular() {
				files = append(files, MediaFile{n, p, mediaURL(m, p), meta.Size()})
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, platform.FromIO(err)
	}
	sort.Slice(folders, func(i, j int) bool { return folders[i].Name < folders[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	pg, per := 1, defaultPerPage
	if page != nil && *page > 1 {
		pg = *page
	}
	if perPage != nil {
		per = min(max(*perPage, 1), maxPerPage)
	}
	total := len(files)
	start := min((pg-1)*per, total)
	return &MediaListing{name, m.Input, m.Output, rel, folders, files[start:min(start+per, total)], pg, per, total}, nil
}

// MediaUpload is an uploaded file: the client's name and its bytes.
type MediaUpload struct {
	Filename string
	Bytes    []byte
}

// mediaUpload writes uploads into the folder rel of the library under names shaped by its
// `rename` (-2, -3… on a clash) and commits them on the active change. Every file's type must
// be allowed by the library, checked from the name and bytes; nothing is written unless every
// upload is accepted.
func (h handlers) mediaUpload_(project, name, branch, rel string, uploads []MediaUpload) ([]MediaFile, error) {
	p, err := h.projects.Get(project)
	if err != nil {
		return nil, err
	}
	root := p.Dir
	unlock := lockContent(root)
	defer unlock()
	m, err := library(root, name)
	if err != nil {
		return nil, err
	}
	allowed, err := m.allowedExtensions()
	if err != nil {
		return nil, platform.BadReq(err.Error())
	}
	if rel, err = libraryRel(rel, true); err != nil {
		return nil, err
	}
	folderRel := projectRel(m, rel)
	dir, err := resolveAs(root, folderRel, leafDir)
	if err != nil {
		return nil, err
	}
	if len(uploads) == 0 {
		return nil, platform.BadReq("choose at least one file to upload")
	}
	if len(uploads) > maxImages {
		return nil, platform.BadReq(fmt.Sprintf("upload at most %d files at once", maxImages))
	}
	imageExts := categoryExtensions("image")
	formats := make([]imageFormat, len(uploads))
	for i, u := range uploads {
		if len(u.Bytes) > maxImageBytes {
			return nil, imageTooLarge(u.Filename)
		}
		// Detect image bytes first so a cleaned name (.hidden.png → hidden.png) is used for the
		// type check, matching how the file will be stored.
		detected, _ := validateUpload(u.Bytes)
		probe := mediaName(u.Filename, detected)
		if err := refuseDisallowed(probe, u.Bytes, allowed); err != nil {
			return nil, err
		}
		// Image extensions still get the full structural check and a corrected extension.
		if contains(imageExts, fileExtension(probe)) {
			if detected == "" {
				if _, err := validateUpload(u.Bytes); err != nil {
					e := err.(*platform.Error)
					e.Message = u.Filename + ": " + e.Message
					return nil, e
				}
			}
			formats[i] = detected
		}
	}
	if _, err := changes.RequireOpened(root, p.Repo, branch); err != nil {
		return nil, err
	}

	// Names as a save would choose them, compared case-insensitively.
	taken := map[string]bool{}
	if list, err := os.ReadDir(dir); err == nil {
		for _, e := range list {
			taken[strings.ToLower(e.Name())] = true
		}
	}
	names := make([]string, len(uploads))
	for i, u := range uploads {
		// Seed with name + content hash so identical names in one batch still diverge for random.
		sum := sha256.Sum256(append([]byte(u.Filename), u.Bytes...))
		renamed := renameFilename(u.Filename, m.Rename, hex.EncodeToString(sum[:]))
		base := mediaName(renamed, formats[i])
		if m.Rename != renameKeep {
			if a, b := strings.LastIndex(renamed, "."), strings.LastIndex(base, "."); a >= 0 && b >= 0 {
				base = renamed[:a] + "." + base[b+1:]
			}
		}
		// Never hidden: the library neither lists nor deletes a name starting with a dot.
		if rest := strings.TrimLeft(base, ". "); rest != "" && rest[0] != '.' && strings.Contains(rest, ".") {
			base = rest
		} else if formats[i] != "" {
			base = "image." + string(formats[i])
		} else {
			base = "file.bin"
		}
		names[i] = freeName(base, taken)
	}

	j := &journal{}
	applied := func() error {
		var created []string
		dir, err := createDirs(root, folderRel, &created)
		for _, d := range created {
			j.push(undo{kind: undoRemoveDir, path: d})
		}
		if err != nil {
			return err
		}
		for i, u := range uploads {
			target := filepath.Join(dir, names[i])
			if err := writeNew(target, u.Bytes); err != nil {
				if os.IsExist(err) {
					return platform.Conflict(names[i] + " appeared during the upload; upload again").WithReason("stale_content")
				}
				return platform.FromIO(err)
			}
			j.push(undo{kind: undoRemove, path: target})
		}
		return nil
	}()
	if applied != nil {
		return nil, j.fail(applied)
	}
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = folderRel + "/" + n
	}
	summary := fmt.Sprintf("Upload %d files to media", len(names))
	if len(names) == 1 {
		summary = "Upload " + names[0] + " to media"
	}
	cp, err := commitSelected(root, summary, paths, true)
	if err != nil {
		return nil, j.fail(err)
	}
	for _, p := range paths {
		h.emit("fs.change", map[string]any{"projectId": project, "path": p, "kind": "create"})
	}
	h.emitCheckpoint(project, cp)
	out := make([]MediaFile, len(names))
	for i, n := range names {
		p := inFolder(rel, n)
		out[i] = MediaFile{n, p, mediaURL(m, p), int64(len(uploads[i].Bytes))}
	}
	return out, nil
}

func uncommitted(rel string) error {
	return platform.Conflict(rel + " has changes that aren't saved in the project's history, so a delete couldn't be undone; save or discard them first").WithReason("uncommitted_media")
}

var asideCounter atomic.Uint64

// mediaDelete deletes the library file rel and commits the removal on the active change. Only a
// regular file inside the library, committed as it is (so history can restore it), can go. It
// is set aside until the commit lands, so a failed commit puts it back.
func (h handlers) mediaDelete_(project, name, branch, rel string) error {
	p, err := h.projects.Get(project)
	if err != nil {
		return err
	}
	root := p.Dir
	unlock := lockContent(root)
	defer unlock()
	cleanupOrphans(root)
	m, err := library(root, name)
	if err != nil {
		return err
	}
	if rel, err = libraryRel(rel, false); err != nil {
		return err
	}
	fileRel := projectRel(m, rel)
	target, err := resolveEntry(root, fileRel)
	if err != nil {
		return err
	}
	if !exists(target) {
		return platform.Enoent(rel + " is not in the media library")
	}
	if _, err := changes.RequireOpened(root, p.Repo, branch); err != nil {
		return err
	}
	// Only a file committed as it is can come back from history; anything else would be lost.
	status, err := platform.Git(root, "", []string{"GIT_LITERAL_PATHSPECS=1"}, "status", "--porcelain", "--ignored", "--", fileRel)
	if err != nil {
		return platform.AsGitErr(err)
	}
	if strings.TrimSpace(status) != "" {
		return uncommitted(rel)
	}
	// Set aside in the staging folder (same filesystem; swept by the next content mutation if
	// the process dies before the commit).
	staging, err := resolveAs(root, stagingDir, leafDir)
	if err != nil {
		return err
	}
	if err := os.Mkdir(staging, 0o755); err != nil && !os.IsExist(err) {
		return platform.FromIO(err)
	}
	aside := filepath.Join(staging, fmt.Sprintf("%d-%d-deleted", os.Getpid(), asideCounter.Add(1)-1))
	// Resolve again under the lock: the folders on the way could have changed while git ran.
	if again, err := resolveEntry(root, fileRel); err != nil {
		return err
	} else if again != target {
		return unsafePath("the media folder changed during the delete; try again")
	}
	if err := os.Rename(target, aside); err != nil {
		return platform.FromIO(err)
	}
	j := &journal{[]undo{{kind: undoMove, from: aside, path: target}}}
	cp, err := commitSelected(root, "Delete "+rel+" from media", []string{fileRel}, true)
	if err != nil {
		return j.fail(err)
	}
	if cp == nil {
		// No commit means nothing in history holds the file: put it back.
		return j.fail(uncommitted(rel))
	}
	if err := os.Remove(aside); err != nil {
		fmt.Fprintf(os.Stderr, "orso: deleted %s but could not remove %s: %v\n", fileRel, aside, err)
	}
	h.emit("fs.change", map[string]any{"projectId": project, "path": fileRel, "kind": "remove"})
	h.emitCheckpoint(project, cp)
	return nil
}

func readAllLimited(r *http.Request, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("length limit exceeded")
	}
	return data, nil
}

// GET /api/projects/{id}/media/{library}?path=&page=&perPage= → a MediaListing.
func (h handlers) mediaList(w http.ResponseWriter, r *http.Request) {
	body, err := func() (*MediaListing, error) {
		p, err := h.projects.Get(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		num := func(k string) (*int, error) {
			if !q.Has(k) {
				return nil, nil
			}
			n, err := strconv.ParseUint(q.Get(k), 10, 31) // 31 bits: page*perPage can't overflow
			if err != nil {
				return nil, platform.BadReq("Failed to deserialize query string: " + k + ": invalid digit found in string")
			}
			v := int(n)
			return &v, nil
		}
		page, err := num("page")
		if err != nil {
			return nil, err
		}
		per, err := num("perPage")
		if err != nil {
			return nil, err
		}
		return mediaList(p.Dir, r.PathValue("library"), q.Get("path"), page, per)
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// POST /api/projects/{id}/media/{library}: multipart with a `branch` part, an optional `path`
// part (folder) and one `file` part per upload → {files}.
func (h handlers) mediaUpload(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || params["boundary"] == "" {
			return nil, platform.BadReq("invalid multipart body: expected multipart/form-data")
		}
		form := multipart.NewReader(http.MaxBytesReader(w, r.Body, maxSaveBytes), params["boundary"])
		formErr := func(err error) error {
			e := platform.BadReq("invalid multipart body: " + err.Error())
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				e.Status = http.StatusRequestEntityTooLarge
				e.Reason = "request_too_large"
			}
			return e
		}
		var branch *string
		folder := ""
		var uploads []MediaUpload
		for {
			part, err := form.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, formErr(err)
			}
			switch part.FormName() {
			case "branch", "path":
				b, err := io.ReadAll(io.LimitReader(part, maxRequestBody))
				if err != nil {
					return nil, formErr(err)
				}
				if s := string(b); part.FormName() == "branch" {
					branch = &s
				} else {
					folder = s
				}
			case "file":
				if len(uploads) >= maxImages {
					return nil, platform.BadReq(fmt.Sprintf("upload at most %d files at once", maxImages))
				}
				filename := part.FileName()
				if filename == "" {
					filename = "file"
				}
				data, err := io.ReadAll(io.LimitReader(part, maxImageBytes+1))
				if err != nil {
					return nil, formErr(err)
				}
				if len(data) > maxImageBytes {
					return nil, imageTooLarge(filename)
				}
				uploads = append(uploads, MediaUpload{filename, data})
			default:
				return nil, platform.BadReq(fmt.Sprintf("unexpected multipart part %q", part.FormName()))
			}
		}
		if branch == nil {
			return nil, platform.BadReq("branch is required")
		}
		files, err := h.mediaUpload_(r.PathValue("id"), r.PathValue("library"), *branch, folder, uploads)
		if err != nil {
			return nil, err
		}
		return map[string]any{"files": files}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}

// DELETE /api/projects/{id}/media/{library} with JSON {branch, path} → {path}.
func (h handlers) mediaDelete(w http.ResponseWriter, r *http.Request) {
	body, err := func() (any, error) {
		_, f, err := jsonBody(r, "branch, path", "branch", "path")
		if err != nil {
			return nil, err
		}
		if err := h.mediaDelete_(r.PathValue("id"), r.PathValue("library"), f[0], f[1]); err != nil {
			return nil, err
		}
		return map[string]any{"path": f[1]}, nil
	}()
	platform.Reply(w, http.StatusOK, body, err)
}
