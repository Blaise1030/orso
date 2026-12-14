package assistant

// Port of src/assistant/runtime/archive.rs: safe extraction for the archives the runtime lock
// pins. Every entry is checked before anything is written: absolute paths, `..`, links,
// devices, duplicate paths, unexpected roots and oversized trees are rejected. Only the paths
// in ExtractOptions.Executables get 0o755; every other regular file gets 0o644.

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultMaxFiles      = 20_000
	DefaultMaxTotalBytes = 2 * 1024 * 1024 * 1024
	DefaultMaxFileBytes  = 512 * 1024 * 1024
)

// ArchiveFormat is the archive container.
type ArchiveFormat int

const (
	TarGz ArchiveFormat = iota
	Zip
)

// ArchiveFormatFromPath guesses from a file name or URL path.
func ArchiveFormatFromPath(path string) ArchiveFormat {
	if strings.HasSuffix(strings.ToLower(filepath.Base(path)), ".zip") {
		return Zip
	}
	return TarGz
}

// ParseArchiveFormat parses the lock file's format value.
func ParseArchiveFormat(value string) (ArchiveFormat, bool) {
	switch strings.ToLower(value) {
	case "tar.gz", "tgz", "tar":
		return TarGz, true
	case "zip":
		return Zip, true
	}
	return 0, false
}

// SymlinkPolicy says what to do with symbolic link entries.
type SymlinkPolicy int

const (
	// SymlinkReject rejects the archive (the default).
	SymlinkReject SymlinkPolicy = iota
	// SymlinkSkip ignores the entry (Node's bin/npm and bin/npx).
	SymlinkSkip
)

// Limits are size and entry limits for one extraction.
type Limits struct {
	MaxFiles      int
	MaxTotalBytes uint64
	MaxFileBytes  uint64
}

func DefaultLimits() Limits {
	return Limits{MaxFiles: DefaultMaxFiles, MaxTotalBytes: DefaultMaxTotalBytes, MaxFileBytes: DefaultMaxFileBytes}
}

// ExtractOptions says how to unpack one runtime archive. ExpectedRoot "" means any root.
type ExtractOptions struct {
	ExpectedRoot    string
	StripComponents int
	Executables     []string
	Symlinks        SymlinkPolicy
	Limits          Limits
}

// NewExtractOptions is options for a runtime archive with one documented executable.
func NewExtractOptions(expectedRoot, executable string) ExtractOptions {
	strip := 0
	if expectedRoot != "" {
		strip = 1
	}
	return ExtractOptions{ExpectedRoot: expectedRoot, StripComponents: strip, Executables: []string{executable}, Limits: DefaultLimits()}
}

// Extract unpacks archive into dest, guessing the container from its name.
func Extract(archive, dest string, opts ExtractOptions) error {
	return ExtractFormat(archive, dest, opts, ArchiveFormatFromPath(archive))
}

// ExtractFormat unpacks with an explicit format (downloads keep a .partial suffix).
func ExtractFormat(archive, dest string, opts ExtractOptions, format ArchiveFormat) error {
	if format == Zip {
		return extractZip(archive, dest, opts)
	}
	return extractTarGz(archive, dest, opts)
}

func extractTarGz(archive, dest string, opts ExtractOptions) error {
	f, err := os.Open(archive)
	if err != nil {
		return ioErr(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return ioErr(err)
	}
	tr := tar.NewReader(gz)
	b := newBudget(opts)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return ioErr(err)
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		// ErrInsecurePath still returns the header; normalize gives the precise reason.
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return ioErr(err)
		}
		raw := h.Name
		switch h.Typeflag {
		case tar.TypeSymlink:
			if opts.Symlinks == SymlinkSkip {
				continue
			}
			return errArchive("symbolic link is not allowed: %s", raw)
		case tar.TypeLink:
			return errArchive("hard link is not allowed: %s", raw)
		case tar.TypeDir:
			rel, err := b.normalize(raw)
			if err != nil {
				return err
			}
			if rel != "" {
				if err := os.MkdirAll(filepath.Join(dest, rel), 0o755); err != nil {
					return ioErr(err)
				}
			}
			continue
		case tar.TypeReg, '\x00', tar.TypeCont:
		default:
			return errArchive("special file is not allowed: %s", raw)
		}
		rel, err := b.normalize(raw)
		if err != nil {
			return err
		}
		if rel == "" {
			continue
		}
		if err := b.reserve(rel, uint64(max(h.Size, 0))); err != nil {
			return err
		}
		if err := b.write(tr, dest, rel); err != nil {
			return err
		}
	}
	return b.finish(dest)
}

func extractZip(archive, dest string, opts ExtractOptions) error {
	zr, err := zip.OpenReader(archive)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return errArchive("invalid zip: %v", err)
	}
	defer zr.Close()
	b := newBudget(opts)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return ioErr(err)
	}
	for _, zf := range zr.File {
		raw := zf.Name
		if strings.HasPrefix(raw, "/") || strings.Contains(raw, "\x00") || strings.Contains(raw, `\`) {
			return errArchive("unsafe zip path: %s", raw)
		}
		if zf.CreatorVersion>>8 == 3 { // unix: the mode is in the high external attrs
			kind := (zf.ExternalAttrs >> 16) & 0o170000
			if kind == 0o120000 {
				if opts.Symlinks == SymlinkSkip {
					continue
				}
				return errArchive("symbolic link is not allowed: %s", raw)
			}
			if kind != 0 && kind != 0o040000 && kind != 0o100000 {
				return errArchive("special file is not allowed: %s", raw)
			}
		}
		rel, err := b.normalize(raw)
		if err != nil {
			return err
		}
		if strings.HasSuffix(raw, "/") {
			if rel != "" {
				if err := os.MkdirAll(filepath.Join(dest, rel), 0o755); err != nil {
					return ioErr(err)
				}
			}
			continue
		}
		if rel == "" {
			continue
		}
		if err := b.reserve(rel, zf.UncompressedSize64); err != nil {
			return err
		}
		r, err := zf.Open()
		if err != nil {
			return errArchive("invalid zip entry: %v", err)
		}
		err = b.write(r, dest, rel)
		r.Close()
		if err != nil {
			return err
		}
	}
	return b.finish(dest)
}

type budget struct {
	opts  ExtractOptions
	files map[string]bool
	total uint64
}

func newBudget(opts ExtractOptions) *budget { return &budget{opts: opts, files: map[string]bool{}} }

// normalize validates, strips and de-duplicates one archive path. "" means the entry is the
// archive's root or a stripped-away directory.
func (b *budget) normalize(raw string) (string, error) {
	if strings.HasPrefix(raw, "/") {
		return "", errArchive("absolute path is not allowed: %s", raw)
	}
	var parts []string
	for _, part := range strings.Split(raw, "/") {
		switch part {
		case "", ".":
		case "..":
			return "", errArchive("path escapes the install directory: %s", raw)
		default:
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	if b.opts.ExpectedRoot != "" && parts[0] != b.opts.ExpectedRoot {
		return "", errArchive("unexpected archive root in %s: expected %s", raw, b.opts.ExpectedRoot)
	}
	if len(parts) <= b.opts.StripComponents {
		return "", nil
	}
	return filepath.Join(parts[b.opts.StripComponents:]...), nil
}

func (b *budget) reserve(rel string, size uint64) error {
	l := b.opts.Limits
	if size > l.MaxFileBytes {
		return errArchive("%s is larger than the per-file limit", rel)
	}
	total := b.total + size
	if total < b.total || total > l.MaxTotalBytes {
		return errArchive("archive is larger than the total size limit")
	}
	if len(b.files) >= l.MaxFiles {
		return errArchive("archive contains too many files")
	}
	if b.files[rel] {
		return errArchive("duplicate path in archive: %s", rel)
	}
	b.files[rel] = true
	b.total = total
	return nil
}

func (b *budget) isExecutable(rel string) bool {
	for _, e := range b.opts.Executables {
		if filepath.Clean(e) == rel {
			return true
		}
	}
	return false
}

func (b *budget) write(r io.Reader, dest, rel string) error {
	path := filepath.Join(dest, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return ioErr(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return ioErr(err)
	}
	limit := b.opts.Limits.MaxFileBytes
	written, err := io.Copy(f, io.LimitReader(r, int64(min(limit+1, 1<<62))))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return ioErr(err)
	}
	if uint64(written) > limit {
		_ = os.Remove(path)
		return errArchive("%s exceeded its declared size", rel)
	}
	mode := os.FileMode(0o644)
	if b.isExecutable(rel) {
		mode = 0o755
	}
	return ioErr(os.Chmod(path, mode))
}

func (b *budget) finish(dest string) error {
	for _, exe := range b.opts.Executables {
		rel, err := checkedRelative(exe)
		if err != nil {
			return err
		}
		path := filepath.Join(dest, rel)
		if !isFile(path) {
			return errArchive("documented executable is missing from the archive: %s", rel)
		}
		if err := os.Chmod(path, 0o755); err != nil {
			return ioErr(err)
		}
	}
	if !isDir(dest) {
		return errArchive("install directory is missing")
	}
	return nil
}

// checkedRelative validates a caller-provided relative path.
func checkedRelative(value string) (string, error) {
	if filepath.IsAbs(value) {
		return "", errArchive("unsafe relative path: %s", value)
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return "", errArchive("unsafe relative path: %s", value)
		}
	}
	return value, nil
}

// ExtractTarGzSize reads a gzip stream to the end and returns the uncompressed size.
func ExtractTarGzSize(archive string) (uint64, error) {
	f, err := os.Open(archive)
	if err != nil {
		return 0, ioErr(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, ioErr(err)
	}
	n, err := io.Copy(io.Discard, gz)
	return uint64(n), ioErr(err)
}
