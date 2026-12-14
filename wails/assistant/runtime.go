// Package assistant is the port of src/assistant: the provider registry (which coding CLIs the
// daemon can launch, providers.go) and the managed runtimes it downloads, verifies and resolves
// for them (runtime.go, descriptors.go, archive.go, resolve.go, adapter.go, login.go,
// manager.go, acp_registry.go). It has no routes of its own; the setup routes live in settings.
package assistant

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// ErrKind is src/assistant/runtime/mod.rs RuntimeError's variant.
type ErrKind int

const (
	ErrBusy ErrKind = iota + 1
	ErrCanceled
	ErrNotFound
	ErrUnsupportedTarget
	ErrInvalidLock
	ErrInvalidManifest
	ErrIO
	ErrHTTP
	ErrHashMismatch
	ErrSizeMismatch
	ErrDiskFull
	ErrArchive
	ErrVersionMismatch
	ErrAdapter
	ErrNotExecutable
	ErrLock
)

// RuntimeError is everything the runtime store can fail with. Message is the Rust Display text.
type RuntimeError struct {
	Kind    ErrKind
	Message string
	Err     error // the underlying error for ErrIO
}

func (e *RuntimeError) Error() string { return e.Message }
func (e *RuntimeError) Unwrap() error { return e.Err }

func rtErr(kind ErrKind, format string, args ...any) *RuntimeError {
	return &RuntimeError{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

func errBusy(id RuntimeID) error { return rtErr(ErrBusy, "%s is already being set up", id) }

var errCanceled = &RuntimeError{Kind: ErrCanceled, Message: "download cancelled"}

func errNotFound(msg string) error { return rtErr(ErrNotFound, "%s", msg) }
func errInvalidLock(msg string) error {
	return rtErr(ErrInvalidLock, "invalid runtime lock file: %s", msg)
}
func errInvalidManifest(msg string) error {
	return rtErr(ErrInvalidManifest, "invalid install manifest: %s", msg)
}
func errHTTP(msg string) error { return rtErr(ErrHTTP, "download failed: %s", msg) }
func errHash(expected, actual string) error {
	return rtErr(ErrHashMismatch, "downloaded file does not match its checksum (expected %s, got %s)", expected, actual)
}
func errSize(expected, actual uint64) error {
	return rtErr(ErrSizeMismatch, "downloaded %d bytes, expected %d", actual, expected)
}
func errDiskFull(required, available uint64) error {
	return rtErr(ErrDiskFull, "not enough disk space: %d bytes needed, %d bytes available", required, available)
}
func errArchive(format string, args ...any) error {
	return rtErr(ErrArchive, "cannot unpack the download: %s", fmt.Sprintf(format, args...))
}
func errVersion(expected, actual string) error {
	return rtErr(ErrVersionMismatch, "installed version is %s, expected %s", actual, expected)
}
func errAdapter(msg string) error { return rtErr(ErrAdapter, "%s", msg) }
func errNotExecutable(path string) error {
	return rtErr(ErrNotExecutable, "%s is missing or not executable", path)
}

// ioErr wraps a filesystem error as RuntimeError::Io (From<std::io::Error>). nil stays nil.
func ioErr(err error) error {
	if err == nil {
		return nil
	}
	var re *RuntimeError
	if errors.As(err, &re) {
		return err
	}
	return &RuntimeError{Kind: ErrIO, Message: err.Error(), Err: err}
}

// KindOf is the RuntimeError variant of err, or 0.
func KindOf(err error) ErrKind {
	var re *RuntimeError
	if errors.As(err, &re) {
		return re.Kind
	}
	return 0
}

// jsonText is serde_json::to_string: no HTML escaping, no trailing newline.
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return ""
	}
	return string(bytes.TrimRight(b.Bytes(), "\n"))
}

// jsonPretty is serde_json::to_string_pretty (two-space indent).
func jsonPretty(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return string(bytes.TrimRight(b.Bytes(), "\n")), nil
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

var nextNonce atomic.Uint64

// nonce is unique per call within the process (staging/replaced dir names).
func nonce() uint64 {
	n := nextNonce.Add(1)
	return uint64(time.Now().UnixNano()) ^ (n<<17 | n>>47)
}

// replaceDir swaps staging into finalDir, parking the old one at store/<prefix>-… and restoring
// it if the swap fails.
func replaceDir(staging, finalDir, store, prefix string) error {
	if err := os.MkdirAll(filepath.Dir(finalDir), 0o755); err != nil {
		return ioErr(err)
	}
	replaced := filepath.Join(store, fmt.Sprintf("%s-%d-%d", prefix, os.Getpid(), nonce()))
	if exists(finalDir) {
		if err := os.Rename(finalDir, replaced); err != nil {
			return ioErr(err)
		}
	}
	if err := os.Rename(staging, finalDir); err != nil {
		if exists(replaced) {
			_ = os.Rename(replaced, finalDir)
		}
		return ioErr(err)
	}
	_ = os.RemoveAll(replaced)
	return nil
}
