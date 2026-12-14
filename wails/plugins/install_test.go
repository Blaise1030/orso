package plugins

// Ports of the src/plugins/install.rs unit tests.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// ent is one tarball entry: a file, a link, or a raw header written byte for byte.
type ent struct {
	name, link string
	data       []byte
	size       int64 // zero-filled payload of this size when data is nil
	typ        byte
	raw        bool
}

func file(name, data string) ent { return ent{name: name, data: []byte(data), typ: tar.TypeReg} }
func sym(name, to string) ent    { return ent{name: name, link: to, typ: tar.TypeSymlink} }
func hard(name, to string) ent   { return ent{name: name, link: to, typ: tar.TypeLink} }
func rawFile(name, d string) ent {
	return ent{name: name, data: []byte(d), typ: tar.TypeReg, raw: true}
}
func big(name string, n int64) ent { return ent{name: name, size: n, typ: tar.TypeReg} }

// rawHeader is a ustar header with no validation, so tests can write what tar.Writer refuses.
func rawHeader(name string, typ byte, size int64) []byte {
	h := make([]byte, 512)
	copy(h, name)
	copy(h[100:], "0000644\x00")
	copy(h[108:], "0000000\x00")
	copy(h[116:], "0000000\x00")
	copy(h[124:], fmt.Sprintf("%011o\x00", size))
	copy(h[136:], "00000000000\x00")
	h[156] = typ
	copy(h[257:], "ustar\x0000")
	copy(h[148:], "        ")
	sum := 0
	for _, b := range h {
		sum += int(b)
	}
	copy(h[148:], fmt.Sprintf("%06o\x00 ", sum))
	return h
}

func pad(n int64) []byte { return make([]byte, (512-n%512)%512) }

func gz(raw []byte) []byte {
	var buf bytes.Buffer
	w, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	w.Write(raw)
	w.Close()
	return buf.Bytes()
}

func tarball(entries ...ent) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		size := int64(len(e.data))
		if e.data == nil {
			size = e.size
		}
		var payload io.Reader = bytes.NewReader(e.data)
		if e.data == nil {
			payload = io.LimitReader(zeros{}, size)
		}
		if e.raw {
			tw.Flush()
			buf.Write(rawHeader(e.name, e.typ, size))
			io.Copy(&buf, payload)
			buf.Write(pad(size))
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: e.name, Linkname: e.link, Typeflag: e.typ, Size: size, Mode: 0o644, Format: tar.FormatGNU}); err != nil {
			panic(err)
		}
		io.Copy(tw, payload)
	}
	tw.Close()
	return gz(buf.Bytes())
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func leftovers(t *testing.T, dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func isUnsafe(err error) bool {
	var e *platform.Error
	return errors.As(err, &e) && e.Reason == "unsafe_skill"
}

func rejected(t *testing.T, tgz []byte) {
	t.Helper()
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "resend")
	if err := UnpackSkill(tgz, dest, tmp); !isUnsafe(err) {
		t.Fatal(err)
	}
	if l := leftovers(t, tmp); len(l) != 0 {
		t.Fatal(l)
	}
}

func TestValidTreeUnpacks(t *testing.T) {
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "resend")
	if err := UnpackSkill(tarball(file("SKILL.md", "hi"), file("refs/a.md", "a")), dest, tmp); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dest, "SKILL.md"))
	b, _ := os.ReadFile(filepath.Join(dest, "refs/a.md"))
	if string(a) != "hi" || string(b) != "a" || fmt.Sprint(leftovers(t, tmp)) != "[resend]" {
		t.Fatal(string(a), string(b), leftovers(t, tmp))
	}
}

func TestDuplicateNameIsRejectedAsUnsafe(t *testing.T) {
	rejected(t, tarball(file("SKILL.md", "a"), file("SKILL.md", "b")))
	rejected(t, tarball(file("a", "a"), file("a/b", "b")))
}

func TestOversizedLongNameOrDirectoryPayloadIsRejected(t *testing.T) {
	for _, typ := range []byte{tar.TypeGNULongName, tar.TypeDir} {
		var buf bytes.Buffer
		buf.Write(rawHeader("d/", typ, maxStreamBytes+1))
		io.Copy(&buf, io.LimitReader(zeros{}, maxStreamBytes+1))
		buf.Write(pad(maxStreamBytes + 1))
		buf.Write(make([]byte, 1024))
		rejected(t, gz(buf.Bytes()))
	}
}

func TestMissingParentsAreNotLeftBehindOnRejection(t *testing.T) {
	tmp := t.TempDir()
	dest := filepath.Join(tmp, ".agents/skills/resend")
	if err := UnpackSkill(tarball(file("SKILL.md", "x"), sym("l", "/etc/passwd")), dest, tmp); err == nil {
		t.Fatal("accepted")
	}
	if l := leftovers(t, tmp); len(l) != 0 {
		t.Fatal(l)
	}
	if err := UnpackSkill(tarball(file("SKILL.md", "x")), dest, tmp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestPaxGlobalHeaderIsSkipped(t *testing.T) {
	var buf bytes.Buffer
	payload := "52 comment=0123456789abcdef0123456789abcdef01234567\n"
	buf.Write(rawHeader("pax_global_header", tar.TypeXGlobalHeader, int64(len(payload))))
	buf.WriteString(payload)
	buf.Write(pad(int64(len(payload))))
	buf.Write(rawHeader("SKILL.md", tar.TypeReg, 2))
	buf.WriteString("hi")
	buf.Write(pad(2))
	buf.Write(make([]byte, 1024))
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "resend")
	if err := UnpackSkill(gz(buf.Bytes()), dest, tmp); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "SKILL.md")); string(got) != "hi" || len(leftovers(t, dest)) != 1 {
		t.Fatal(string(got), leftovers(t, dest))
	}
}

func TestSymlinkIsRejected(t *testing.T) {
	rejected(t, tarball(file("SKILL.md", "x"), sym("l", "/etc/passwd")))
}

func TestHardlinkIsRejected(t *testing.T) {
	rejected(t, tarball(file("SKILL.md", "x"), hard("h", "SKILL.md")))
}

func TestParentDirIsRejected(t *testing.T) {
	rejected(t, tarball(file("SKILL.md", "x"), rawFile("../x", "y")))
	rejected(t, tarball(rawFile("a/../../x", "y")))
}

func TestAbsolutePathIsRejected(t *testing.T) {
	rejected(t, tarball(file("SKILL.md", "x"), rawFile("/etc/x", "y")))
}

func TestOversizeIsRejected(t *testing.T) {
	rejected(t, tarball(big("big.bin", MaxUnpackedBytes+1)))
}

func TestTotalAcrossFilesIsCapped(t *testing.T) {
	half := MaxUnpackedBytes/2 + 1
	rejected(t, tarball(big("a", half), big("b", half)))
}

func TestNotAGzipTarballIsRejected(t *testing.T) {
	rejected(t, []byte("nope"))
}
