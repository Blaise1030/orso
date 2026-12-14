package content

// Port of the parts of src/fs.rs the content reads use: a sandboxed directory listing and file
// read under the project root.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

// maxFileBytes matches src/fs.rs MAX_FILE_BYTES.
const maxFileBytes = 5 * 1024 * 1024

var vcsDirs = []string{".git", ".hg", ".svn", ".bzr", "_darcs", ".fossil", ".jj"}

func isVCS(name string) bool {
	for _, v := range vcsDirs {
		if strings.EqualFold(v, name) {
			return true
		}
	}
	return false
}

func hasVCS(rel string) bool {
	for _, p := range strings.Split(filepath.ToSlash(rel), "/") {
		if isVCS(p) {
			return true
		}
	}
	return false
}

func sortStrings(s []string)                             { sort.Strings(s) }
func asPlatform(err error, target **platform.Error) bool { return errors.As(err, target) }
func utf8Valid(b []byte) bool                            { return utf8.Valid(b) }

func errorf(format string, a ...any) error { return errors.New(fmt.Sprintf(format, a...)) }

// quote is Rust's {:?} for a string.
func quote(s string) string { return strconv.Quote(s) }

func ioErr(err error, what string) error {
	if errors.Is(err, fs.ErrNotExist) {
		return platform.Enoent("no such path: " + what)
	}
	return platform.IOErr(err.Error())
}

// resolveIn validates rel lexically, then canonicalises it; the target must stay inside the
// canonical root and out of version-control metadata. Returns (canonical root, target).
func resolveIn(root, rel string) (string, string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", "", platform.BadReq("invalid path")
	}
	if filepath.IsAbs(rel) {
		return "", "", platform.Sandbox("absolute paths are not allowed")
	}
	for _, p := range strings.Split(rel, "/") {
		if p == ".." {
			return "", "", platform.Sandbox("path escapes the project")
		}
	}
	if hasVCS(rel) {
		return "", "", platform.Sandbox("version-control metadata is not accessible")
	}
	canonRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", ioErr(err, "project")
	}
	if canonRoot, err = filepath.Abs(canonRoot); err != nil {
		return "", "", ioErr(err, "project")
	}
	canon, err := filepath.EvalSymlinks(filepath.Join(canonRoot, rel))
	if err != nil {
		return "", "", ioErr(err, rel)
	}
	inside, ok := within(canonRoot, canon)
	if !ok {
		return "", "", platform.Sandbox("path escapes the project")
	}
	if hasVCS(inside) {
		return "", "", platform.Sandbox("version-control metadata is not accessible")
	}
	return canonRoot, canon, nil
}

// within: target's path relative to root, when it is root or under it.
func within(root, target string) (string, bool) {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return "", false
	}
	if rel == "." {
		rel = ""
	}
	return filepath.ToSlash(rel), true
}

type treeEntry struct {
	name, path string
	dir        bool
}

// tree lists a directory: dirs first, then files, each by name. Symlinks are shown only when
// they resolve inside the project; VCS dirs never are. Paths are the real ones, root-relative.
func tree(root, rel string) ([]treeEntry, error) {
	canonRoot, dir, err := resolveIn(root, rel)
	if err != nil {
		return nil, err
	}
	meta, err := os.Stat(dir)
	if err != nil {
		return nil, ioErr(err, rel)
	}
	if !meta.IsDir() {
		return nil, platform.BadReq("not a directory: " + rel)
	}
	dirRel, _ := within(canonRoot, dir)
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, ioErr(err, rel)
	}
	var out []treeEntry
	for _, item := range items {
		name := item.Name()
		if isVCS(name) {
			continue
		}
		full := filepath.Join(dir, name)
		info, err := os.Lstat(full)
		if err != nil {
			continue
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			real, err := filepath.EvalSymlinks(full)
			if err != nil {
				continue // dangling
			}
			inside, ok := within(canonRoot, real)
			if !ok || hasVCS(inside) {
				continue
			}
			if info, err = os.Stat(real); err != nil {
				continue
			}
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			continue
		}
		p := name
		if dirRel != "" {
			p = dirRel + "/" + name
		}
		out = append(out, treeEntry{name: name, path: p, dir: info.IsDir()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

// readFile reads a regular file inside the project, at most maxFileBytes. ok is false when the
// file is not UTF-8.
func readFile(root, rel string) (string, bool, error) {
	_, target, err := resolveIn(root, rel)
	if err != nil {
		return "", false, err
	}
	f, err := os.Open(target)
	if err != nil {
		return "", false, ioErr(err, rel)
	}
	defer f.Close()
	meta, err := f.Stat()
	if err != nil {
		return "", false, ioErr(err, rel)
	}
	if !meta.Mode().IsRegular() {
		return "", false, platform.BadReq("not a file: " + rel)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return "", false, ioErr(err, rel)
	}
	if len(b) > maxFileBytes {
		e := platform.BadReq(fmt.Sprintf("file too large (%d bytes, max %d)", len(b), maxFileBytes))
		e.Status = 413
		return "", false, e
	}
	return string(b), utf8Valid(b), nil
}
