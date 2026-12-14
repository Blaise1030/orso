//go:build unix

package platform

// Port of src/fs.rs: sandboxed, read-only file access for the UI (tree, file, raw blob).
//
// Every path is client-supplied and relative to the project dir. Defence in depth:
//  1. Lexical check: no absolute paths, "..", NULs, or VCS-metadata components.
//  2. Canonicalise-and-contain: the joined path is canonicalised (resolving symlinks) and must
//     still live under the canonical project dir.
//  3. Verify what was actually opened: the path is opened with O_NOFOLLOW and the open
//     descriptor's real path is re-checked for containment. All metadata comes from the fd and
//     reads are capped at MaxFileBytes whatever fstat said.
//
// VCS metadata dirs (.git, .hg, .svn, ...) are refused at any depth and hidden from listings.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unicode/utf8"
)

// MaxFileBytes is the largest file ReadFile/ReadRaw will return.
const MaxFileBytes int64 = 5 * 1024 * 1024

// VCS dir names (vcsDirs, in git.go) are blocked at every depth, case-insensitively.

// TreeEntry is one listing row; Kind is "file" or "dir", Size is null for dirs.
type TreeEntry struct {
	Name string `json:"name"`
	Path string `json:"path"` // project-relative, "/"-separated
	Kind string `json:"kind"`
	Size *int64 `json:"size"`
}

// FileContent is a file read as text; Content is null when it is not valid UTF-8.
type FileContent struct {
	Path    string  `json:"path"`
	Size    int64   `json:"size"`
	Content *string `json:"content"`
	Binary  bool    `json:"binary"`
}

const (
	escapes = "path escapes the project"
	vcsMsg  = "version-control metadata is not accessible"
)

func isVCSName(name string) bool {
	for _, v := range vcsDirs {
		if asciiEqualFold(v, name) {
			return true
		}
	}
	return false
}

func asciiEqualFold(a, b string) bool {
	return len(a) == len(b) && asciiLower(a) == asciiLower(b)
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func hasVCSComponent(p string) bool {
	for _, c := range strings.Split(p, "/") {
		if isVCSName(c) {
			return true
		}
	}
	return false
}

// within returns p relative to root when p is root or under it (component-wise).
func within(root, p string) (string, bool) {
	if p == root {
		return "", true
	}
	prefix := strings.TrimSuffix(root, "/") + "/"
	if !strings.HasPrefix(p, prefix) {
		return "", false
	}
	return p[len(prefix):], true
}

func ioErr(err error, what string) error {
	switch {
	case errors.Is(err, syscall.ELOOP):
		// O_NOFOLLOW on a symlink: the target changed under us or is a link we refuse to open.
		return Sandbox(escapes)
	case errors.Is(err, syscall.ENOTDIR):
		return BadReq("not a directory: " + what)
	case errors.Is(err, os.ErrNotExist):
		return Enoent("no such path: " + what)
	case err != nil && strings.Contains(err.Error(), "too many links"): // filepath.EvalSymlinks' own loop error
		return Sandbox(escapes)
	}
	return FromIO(err)
}

func canonicalize(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// verifyFD asserts an open descriptor really lives inside canonRoot (and outside VCS dirs) and
// returns its root-relative path.
func verifyFD(f *os.File, canonRoot string) (string, error) {
	real, err := fdPath(f)
	if err != nil {
		return "", IOErr(fmt.Sprintf("cannot verify opened path: %v", err))
	}
	rel, ok := within(canonRoot, real)
	if !ok {
		return "", Sandbox(escapes)
	}
	if hasVCSComponent(rel) {
		return "", Sandbox(vcsMsg)
	}
	return rel, nil
}

// resolve is the lexical validation + canonicalisation; it returns (canonicalRoot, canonicalTarget).
func resolve(root, rel string) (string, string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", "", BadReq("invalid path")
	}
	if strings.HasPrefix(rel, "/") {
		return "", "", Sandbox("absolute paths are not allowed")
	}
	for _, c := range strings.Split(rel, "/") {
		if c == ".." {
			return "", "", Sandbox(escapes)
		}
	}
	if hasVCSComponent(rel) {
		return "", "", Sandbox(vcsMsg)
	}
	canonRoot, err := canonicalize(root)
	if err != nil {
		return "", "", ioErr(err, "project")
	}
	canon, err := canonicalize(filepath.Join(canonRoot, rel))
	if err != nil {
		return "", "", ioErr(err, rel)
	}
	inside, ok := within(canonRoot, canon)
	if !ok {
		return "", "", Sandbox(escapes)
	}
	// A contained symlink may still point into a VCS dir.
	if hasVCSComponent(inside) {
		return "", "", Sandbox(vcsMsg)
	}
	return canonRoot, canon, nil
}

// openVerified opens path (already canonical) without following a final symlink, then verifies
// the descriptor's real location. dir selects O_DIRECTORY.
func openVerified(canonRoot, path string, dir bool) (*os.File, string, error) {
	flags := syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_CLOEXEC
	if dir {
		flags |= syscall.O_DIRECTORY
	}
	fd, err := syscall.Open(path, flags, 0)
	if err != nil {
		// macOS reports ENOTDIR (not ELOOP) for O_DIRECTORY|O_NOFOLLOW on a symlink.
		if fi, lerr := os.Lstat(path); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return nil, "", Sandbox(escapes)
		}
		return nil, "", ioErr(&os.PathError{Op: "open", Path: path, Err: err}, path)
	}
	f := os.NewFile(uintptr(fd), path)
	rel, err := verifyFD(f, canonRoot)
	if err != nil {
		f.Close()
		return nil, "", err
	}
	return f, rel, nil
}

// Tree lists a directory ("" = project root): dirs first, then files, each sorted by name.
// Symlinks are shown only if they resolve inside the project; VCS dirs are never shown.
func Tree(root, rel string) ([]TreeEntry, error) {
	canonRoot, dir, err := resolve(root, rel)
	if err != nil {
		return nil, err
	}
	f, dirRel, err := openVerified(canonRoot, dir, true)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, FromIO(err)
	}
	entries := []TreeEntry{}
	for _, name := range names {
		if isVCSName(name) {
			continue
		}
		kind, size, ok := classify(canonRoot, filepath.Join(canonRoot, dirRel), name)
		if !ok {
			continue
		}
		entries = append(entries, TreeEntry{Name: name, Path: strings.TrimPrefix(dirRel+"/"+name, "/"), Kind: kind, Size: size})
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if (a.Kind == "file") != (b.Kind == "file") {
			return b.Kind == "file"
		}
		return a.Name < b.Name
	})
	return entries, nil
}

// classify returns the kind/size of name inside dir; ok=false hides the entry. Plain entries
// use lstat; a symlink must resolve inside the project and outside VCS dirs.
// shortcut: path-based lstat/stat rather than Rust's fstatat/openat on the listed dir's fd, so a
// swap mid-listing can leak a sibling's kind/size (never contents: reads go through openVerified);
// move to golang.org/x/sys/unix Fstatat/Openat if that dependency is approved.
func classify(canonRoot, dir, name string) (string, *int64, bool) {
	p := filepath.Join(dir, name)
	fi, err := os.Lstat(p)
	if err != nil {
		return "", nil, false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", nil, false // dangling
		}
		rel, ok := within(canonRoot, target)
		if !ok || hasVCSComponent(rel) {
			return "", nil, false
		}
		if fi, err = os.Stat(target); err != nil {
			return "", nil, false
		}
	}
	switch {
	case fi.IsDir():
		return "dir", nil, true
	case fi.Mode().IsRegular():
		size := fi.Size()
		return "file", &size, true
	}
	return "", nil, false
}

// openFile opens a regular file safely and returns it with its verified size; >5 MB is refused.
func openFile(root, rel string) (*os.File, int64, error) {
	canonRoot, path, err := resolve(root, rel)
	if err != nil {
		return nil, 0, err
	}
	f, _, err := openVerified(canonRoot, path, false)
	if err != nil {
		return nil, 0, err
	}
	// fstat on the descriptor we will read from, not a second path lookup.
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, FromIO(err)
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, 0, BadReq("not a file: " + rel)
	}
	if fi.Size() > MaxFileBytes {
		f.Close()
		return nil, 0, tooLarge(fi.Size())
	}
	return f, fi.Size(), nil
}

func tooLarge(size int64) *Error {
	e := BadReq(fmt.Sprintf("file too large (%d bytes, max %d)", size, MaxFileBytes))
	e.Status = 413
	return e
}

// readLimited reads at most max bytes; more (e.g. the file grew after fstat) is an error.
func readLimited(r io.Reader, max int64) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, FromIO(err)
	}
	if int64(len(buf)) > max {
		return nil, tooLarge(int64(len(buf)))
	}
	return buf, nil
}

func readCapped(root, rel string) ([]byte, error) {
	f, _, err := openFile(root, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readLimited(f, MaxFileBytes)
}

// ReadFile reads a file as UTF-8 text, or flags it binary.
func ReadFile(root, rel string) (*FileContent, error) {
	b, err := readCapped(root, rel)
	if err != nil {
		return nil, err
	}
	fc := &FileContent{Path: strings.Trim(rel, "/"), Size: int64(len(b)), Binary: !utf8.Valid(b)}
	if !fc.Binary {
		s := string(b)
		fc.Content = &s
	}
	return fc, nil
}

// ReadRaw reads a file's raw bytes plus a best-effort content type.
func ReadRaw(root, rel string) ([]byte, string, error) {
	b, err := readCapped(root, rel)
	if err != nil {
		return nil, "", err
	}
	return b, contentType(rel), nil
}

func contentType(path string) string {
	switch asciiLower(strings.TrimPrefix(filepath.Ext(path), ".")) {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "avif":
		return "image/avif"
	case "ico":
		return "image/x-icon"
	case "svg":
		return "image/svg+xml"
	case "woff2":
		return "font/woff2"
	case "woff":
		return "font/woff"
	case "pdf":
		return "application/pdf"
	case "json":
		return "application/json"
	case "css":
		return "text/css; charset=utf-8"
	case "html":
		return "text/html; charset=utf-8"
	case "md", "mdx", "txt", "astro", "ts", "js", "mjs", "toml", "yaml", "yml":
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

// WritePrivate writes bytes to path readable only by this user, atomically: a "<name>.tmp"
// sibling is created 0600, synced and renamed over path.
func WritePrivate(path string, data []byte) error {
	name := filepath.Base(path)
	if name == "." || name == "/" || name == "" {
		return BadReq("path has no file name")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return FromIO(err)
	}
	tmp := filepath.Join(filepath.Dir(path), name+".tmp")
	// A leftover file could carry looser permissions; O_EXCL also refuses a symlink.
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return FromIO(err)
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return FromIO(err)
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	return FromIO(err)
}
