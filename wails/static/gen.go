//go:build ignore

// Copies the files src/static.rs embeds into embedded/, because go:embed cannot reach outside
// wails/. Run with `go generate ./static` from wails/ (after `pnpm -C web build` for the SPA).
// The excludes mirror the RustEmbed attributes; symlinks are followed like rust-embed does.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

type tree struct {
	src, dst string
	exclude  []string // paths relative to src (RustEmbed `dir/**` / `file` excludes)
	optional bool     // web/dist: allow_missing
}

var trees = []tree{
	{"web/dist", "web", nil, true},
	{"packages/bridge", "bridge", []string{"test"}, false},
	{"skills/vendor/vibesdk", "skills", []string{"README.md"}, false},
	{"skills/send-orso-feedback", "skills/send-orso-feedback", nil, false},
}

func main() {
	root, err := filepath.Abs("../..")
	check(err)
	out := "embedded"
	entries, _ := os.ReadDir(out)
	for _, e := range entries {
		if e.Name() != ".gitignore" {
			check(os.RemoveAll(filepath.Join(out, e.Name())))
		}
	}
	for _, t := range trees {
		src := filepath.Join(root, t.src)
		if _, err := os.Stat(src); err != nil && t.optional {
			fmt.Fprintf(os.Stderr, "static: %s missing (run `pnpm -C web build`); the daemon will answer with a build hint\n", t.src)
			continue
		}
		check(copyTree(src, filepath.Join(out, t.dst), t.exclude))
	}
	for src, dst := range map[string]string{"schemas/orso.schema.json": "orso.schema.json", "templates/astro-starter/DESIGN.md": "DESIGN.md"} {
		data, err := os.ReadFile(filepath.Join(root, src))
		check(err)
		check(os.WriteFile(filepath.Join(out, dst), data, 0o644))
	}
}

// copyTree copies src into dst, skipping excluded paths and every .DS_Store.
func copyTree(src, dst string, exclude []string) error {
	return walk(src, dst, func(rel string) bool {
		return filepath.Base(rel) == ".DS_Store" || slices.Contains(exclude, filepath.ToSlash(rel))
	}, "")
}

func walk(src, dst string, skip func(string) bool, rel string) error {
	entries, err := os.ReadDir(filepath.Join(src, rel))
	if err != nil {
		return err
	}
	for _, e := range entries {
		r := filepath.Join(rel, e.Name())
		if skip(r) {
			continue
		}
		fi, err := os.Stat(filepath.Join(src, r)) // follows symlinks
		if err != nil {
			return err
		}
		if fi.IsDir() {
			if err := walk(src, dst, skip, r); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, r))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dst, filepath.Dir(r)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, r), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "static:", err)
		os.Exit(1)
	}
}
