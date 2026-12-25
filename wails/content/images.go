package content

// Images attached to a content save (src/content/images.rs).
//
// A save may carry uploads keyed by client IDs; the entry names each with an
// `orso-image:<clientId>` (or `orso-file:`) token in its body or string fields. Every image is
// checked from its bytes alone, staged under `.git/orso-staging/`, and given a deterministic
// unique name under `src/assets/<collection>/<slug>/` (or the media library's `input`), where
// tokens become relative paths (or `output/<name>`). Only after validation and the final
// branch/hash checks are the staged files hard-linked into place, never overwriting, under the
// caller's undo journal.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	maxImageBytes = 10 * 1024 * 1024
	// maxSaveBytes: the create/update body limit, the entry plus several maximum-size images.
	maxSaveBytes = 6 * maxImageBytes
	maxImages    = 20
	tokenPrefix  = "orso-image:"
	filePrefix   = "orso-file:"
	stagingDir   = ".git/orso-staging"
	tempSuffix   = ".orso-tmp"
	trashSuffix  = ".orso-trash"
)

type imageFormat string

const (
	formatPNG  imageFormat = "png"
	formatJPEG imageFormat = "jpg"
	formatWebP imageFormat = "webp"
	formatGIF  imageFormat = "gif"
)

func (f imageFormat) acceptsExtension(ext string) bool {
	ext = strings.ToLower(ext)
	if f == formatJPEG {
		return ext == "jpg" || ext == "jpeg"
	}
	return ext == string(f)
}

// ImageMeta is the per-image metadata of the entry part.
type ImageMeta struct {
	ClientID string
	Alt      string
	Filename string
}

// Upload is one uploaded image with its metadata.
type Upload struct {
	ImageMeta
	Bytes []byte
}

func unsupportedImage(m string) *platform.Error {
	return platform.BadReq(m).WithReason("unsupported_image")
}
func invalidImage(m string) *platform.Error { return platform.BadReq(m).WithReason("invalid_image") }

// imageTooLarge refuses a file over maxImageBytes.
func imageTooLarge(filename string) *platform.Error {
	return platform.BadReq(filename + " is larger than 10 MiB").WithReason("image_too_large")
}

// validClientID: client IDs are short opaque keys; `entry` names the JSON part.
func validClientID(id string) bool {
	if len(id) < 1 || len(id) > 64 || id == "entry" {
		return false
	}
	for _, b := range []byte(id) {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_') {
			return false
		}
	}
	return true
}

// collectUploads pairs metadata with uploaded parts; each must have exactly one of the other.
func collectUploads(meta []ImageMeta, parts map[string][]byte) ([]Upload, error) {
	if len(meta) > maxImages {
		return nil, invalidImage(fmt.Sprintf("A save can carry at most %d images", maxImages))
	}
	var out []Upload
	for _, m := range meta {
		if !validClientID(m.ClientID) {
			return nil, invalidImage("invalid image client ID: " + m.ClientID)
		}
		b, ok := parts[m.ClientID]
		if !ok {
			return nil, invalidImage(m.Filename + " was not uploaded")
		}
		delete(parts, m.ClientID)
		out = append(out, Upload{m, b})
	}
	for id := range parts {
		return nil, invalidImage("image part " + id + " has no metadata")
	}
	return out, nil
}

// ---- Byte inspection -----------------------------------------------------------------------

func be32(b []byte, at int) (uint32, bool) {
	if at < 0 || at+4 > len(b) {
		return 0, false
	}
	return binary.BigEndian.Uint32(b[at:]), true
}
func le32(b []byte, at int) (uint32, bool) {
	if at < 0 || at+4 > len(b) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b[at:]), true
}
func be16(b []byte, at int) (uint16, bool) {
	if at < 0 || at+2 > len(b) {
		return 0, false
	}
	return binary.BigEndian.Uint16(b[at:]), true
}
func le16(b []byte, at int) (uint16, bool) {
	if at < 0 || at+2 > len(b) {
		return 0, false
	}
	return binary.LittleEndian.Uint16(b[at:]), true
}
func byteAt(b []byte, at int) (byte, bool) {
	if at < 0 || at >= len(b) {
		return 0, false
	}
	return b[at], true
}

func crc32(b []byte) uint32 {
	crc := ^uint32(0)
	for _, x := range b {
		crc ^= uint32(x)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xEDB88320
			} else {
				crc >>= 1
			}
		}
	}
	return ^crc
}

func alphabetic(b []byte) bool {
	for _, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// pngOK: a valid IHDR (with CRC) first, at least one IDAT, IEND exactly at the end.
func pngOK(b []byte) bool {
	at, first, data := 8, true, false
	for {
		l, ok := be32(b, at)
		if !ok || at+8 > len(b) {
			return false
		}
		n := int(l)
		kind := string(b[at+4 : at+8])
		end := at + 12 + n
		if n < 0 || end > len(b) || end < at || !alphabetic(b[at+4:at+8]) {
			return false
		}
		if first {
			ihdr := b[at+8 : at+8+n]
			w, _ := be32(ihdr, 0)
			h, _ := be32(ihdr, 4)
			crc, _ := be32(b, at+8+n)
			if kind != "IHDR" || n != 13 || w == 0 || h == 0 ||
				!bytes.ContainsRune([]byte{1, 2, 4, 8, 16}, rune(ihdr[8])) ||
				!bytes.ContainsRune([]byte{0, 2, 3, 4, 6}, rune(ihdr[9])) ||
				ihdr[10] != 0 || ihdr[11] != 0 || ihdr[12] > 1 ||
				crc32(b[at+4:at+8+n]) != crc {
				return false
			}
			first = false
		}
		data = data || kind == "IDAT"
		at = end
		if kind == "IEND" {
			return data && n == 0 && at == len(b)
		}
	}
}

// jpegOK walks segments to the first scan: a frame header with nonzero width and components,
// then an end-of-image marker after the entropy-coded data.
func jpegOK(b []byte) bool {
	at, frame := 2, false
	for {
		c, ok := byteAt(b, at)
		if !ok || c != 0xFF {
			return false
		}
		for {
			c, ok := byteAt(b, at)
			if !ok {
				return false
			}
			if c != 0xFF {
				break
			}
			at++
		}
		marker := b[at]
		at++
		switch {
		case marker == 0xD8 || marker == 0xD9:
			return false
		case marker == 0x01 || marker >= 0xD0 && marker <= 0xD7:
			continue
		}
		l, ok := be16(b, at)
		n := int(l)
		if !ok || n < 2 || at+n > len(b) {
			return false
		}
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			w, ok := be16(b, at+5)
			frame = ok && n >= 8 && w > 0 && b[at+7] > 0
			if !frame {
				return false
			}
		}
		at += n
		if marker == 0xDA {
			// Inside entropy-coded data 0xFF is stuffed, so FF D9 only appears as EOI.
			return frame && bytes.Contains(b[at:], []byte{0xFF, 0xD9})
		}
	}
}

// gifOK walks blocks: logical screen, colour tables, at least one image, then the trailer.
func gifOK(b []byte) bool {
	subBlocks := func(at int) (int, bool) {
		for {
			size, ok := byteAt(b, at)
			if !ok {
				return 0, false
			}
			at += 1 + int(size)
			if size == 0 {
				return at, true
			}
		}
	}
	w, ok1 := le16(b, 6)
	h, ok2 := le16(b, 8)
	flags, ok3 := byteAt(b, 10)
	if !ok1 || !ok2 || w == 0 || h == 0 || !ok3 {
		return false
	}
	at := 13
	if flags&0x80 != 0 {
		at += 3 << ((flags & 7) + 1)
	}
	images := 0
	for {
		c, ok := byteAt(b, at)
		if !ok {
			return false
		}
		switch c {
		case 0x2C:
			iw, ok1 := le16(b, at+5)
			ih, ok2 := le16(b, at+7)
			if !ok1 || !ok2 || iw == 0 || ih == 0 {
				return false
			}
			local, ok := byteAt(b, at+9)
			if !ok {
				return false
			}
			at += 10
			if local&0x80 != 0 {
				at += 3 << ((local & 7) + 1)
			}
			lzw, ok := byteAt(b, at)
			if !ok || lzw < 1 || lzw > 12 {
				return false
			}
			if at, ok = subBlocks(at + 1); !ok {
				return false
			}
			images++
		case 0x21:
			if at, ok = subBlocks(at + 2); !ok {
				return false
			}
		case 0x3B:
			return images > 0
		default:
			return false
		}
	}
}

// webpOK walks RIFF: the container size fits the bytes, every chunk fits the container, and
// the first chunk is a VP8/VP8L bitstream header (or VP8X followed by image data).
func webpOK(b []byte) bool {
	size, ok := le32(b, 4)
	if !ok {
		return false
	}
	riffEnd := 8 + int(size)
	if riffEnd > len(b) || riffEnd < 20 {
		return false
	}
	at, first, image := 12, true, false
	for at < riffEnd {
		if at+8 > len(b) {
			return false
		}
		kind := string(b[at : at+4])
		l, _ := le32(b, at+4)
		n := int(l)
		if n < 0 || at+8+n > len(b) || at+8+n > riffEnd {
			return false
		}
		data := b[at+8 : at+8+n]
		switch {
		case kind == "VP8 ":
			if n < 10 || !bytes.Equal(data[3:6], []byte{0x9D, 0x01, 0x2A}) {
				return false
			}
			w, _ := le16(data, 6)
			h, _ := le16(data, 8)
			if w&0x3FFF == 0 || h&0x3FFF == 0 {
				return false
			}
			image = true
		case kind == "VP8L":
			if n < 5 || data[0] != 0x2F || data[4]>>5 != 0 {
				return false
			}
			image = true
		case kind == "ANMF":
			image = true
		case kind == "VP8X" && first && n >= 10:
		case first:
			return false
		}
		first = false
		at += 8 + n + n&1
	}
	return image
}

// validateUpload decides an upload's format from its bytes alone, checking its structure.
func validateUpload(b []byte) (imageFormat, error) {
	if len(b) > maxImageBytes {
		return "", imageTooLarge("The image")
	}
	var format imageFormat
	var ok bool
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		format, ok = formatPNG, pngOK(b)
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		format, ok = formatJPEG, jpegOK(b)
	case bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")):
		format, ok = formatGIF, gifOK(b)
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		format, ok = formatWebP, webpOK(b)
	default:
		return "", unsupportedImage("Only PNG, JPEG, WebP, and GIF images can be uploaded")
	}
	if !ok {
		return "", unsupportedImage("The file is not a valid " + strings.ToUpper(string(format)) + " image")
	}
	return format, nil
}

// assetName: a safe file name from the client's filename stem and the detected format.
func assetName(filename string, format imageFormat) string {
	base := lastSegment(filename)
	stem := base
	if i := strings.LastIndex(base, "."); i > 0 {
		stem = base[:i]
	}
	var b strings.Builder
	for _, c := range stem {
		if c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b.WriteRune(c | 0x20)
		} else if !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 60 {
		slug = slug[:60]
	}
	slug = strings.TrimRight(slug, "-")
	if slug == "" {
		slug = "image"
	}
	return slug + "." + string(format)
}

// mediaName: the name an upload keeps in a media library: its own name minus any folder part,
// control characters and leading dots. An image's extension must match its bytes; other files
// keep theirs (or get .bin). format is "" for a file that isn't an image.
func mediaName(filename string, format imageFormat) string {
	isSpace := func(r rune) bool {
		return r == '.' || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v'
	}
	base := strings.TrimSpace(strings.TrimLeftFunc(strings.TrimSpace(dropControl(lastSegment(filename))), isSpace))
	stem, ext, hasExt := splitExt(base)
	if hasExt {
		stem = strings.TrimSpace(stem)
	}
	stem = strings.TrimLeftFunc(stem, isSpace)
	if r := []rune(stem); len(r) > 120 {
		stem = string(r[:120])
	}
	if format != "" {
		if stem == "" {
			stem = "image"
		}
		if !hasExt || !format.acceptsExtension(ext) {
			ext = string(format)
		}
	} else {
		if stem == "" {
			stem = "file"
		}
		if !hasExt {
			ext = "bin"
		}
	}
	return stem + "." + ext
}

// urlSegment percent-encodes name as a URL path segment; unreserved and sub-delimiter
// characters stay.
func urlSegment(name string) string {
	var b strings.Builder
	for _, c := range []byte(name) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~!$&'*+,;=:@", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ---- Tokens --------------------------------------------------------------------------------

// nextToken finds the first image or file token in text: its offset, prefix, client ID and the
// ID's length.
func nextToken(text string) (int, string, string, bool) {
	at, prefix := -1, ""
	for _, p := range []string{tokenPrefix, filePrefix} {
		if i := strings.Index(text, p); i >= 0 && (at < 0 || i < at) {
			at, prefix = i, p
		}
	}
	if at < 0 {
		return 0, "", "", false
	}
	rest := text[at+len(prefix):]
	end := strings.IndexFunc(rest, func(c rune) bool {
		return !(c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') || c == '-' || c == '_')
	})
	if end < 0 {
		end = len(rest)
	}
	return at, prefix, rest[:end], true
}

func eachToken(text string, f func(prefix, id string)) {
	for {
		at, prefix, id, ok := nextToken(text)
		if !ok {
			return
		}
		f(prefix, id)
		text = text[at+len(prefix)+len(id):]
	}
}

func substitute(text string, links map[string]string) string {
	var b strings.Builder
	for {
		at, prefix, id, ok := nextToken(text)
		if !ok {
			break
		}
		b.WriteString(text[:at])
		b.WriteString(links[id])
		text = text[at+len(prefix)+len(id):]
	}
	b.WriteString(text)
	return b.String()
}

func rawAssetName(filename string) string {
	base := lastSegment(filename)
	stem, ext := base, "bin"
	if i := strings.LastIndex(base, "."); i >= 0 {
		if e := base[i+1:]; e != "" && len(e) <= 8 && asciiAlnum(e) {
			stem, ext = base[:i], strings.ToLower(e)
		}
	}
	var b strings.Builder
	for _, c := range stem {
		if c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b.WriteRune(c | 0x20)
		} else {
			b.WriteByte('-')
		}
	}
	slug := b.String()
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	if slug = strings.Trim(slug, "-"); slug == "" {
		slug = "file"
	}
	return slug + "." + ext
}

// eachString calls f with every string inside v (objects and arrays walked), letting f
// replace it.
func eachString(v any, f func(string) string) any {
	switch t := v.(type) {
	case string:
		return f(t)
	case []any:
		for i, x := range t {
			t[i] = eachString(x, f)
		}
	case *Obj:
		for _, k := range t.Keys() {
			t.Set(k, eachString(t.V(k), f))
		}
	}
	return v
}

// ---- Staging and placement -----------------------------------------------------------------

var stagingCounter atomic.Uint64

type staged struct {
	path, name, clientID, link string
}

// SavedImage is where a saved upload went: its project-relative path and its link from the
// entry.
type SavedImage struct {
	Path string `json:"path"`
	Link string `json:"link"`
}

// prepared holds a save's validated, staged images with their final names chosen.
type prepared struct {
	staging  string
	assetDir string
	staged   []staged
}

// release removes the staging directory (Rust drops it when the save ends).
func (p *prepared) release() {
	if p != nil {
		_ = os.RemoveAll(p.staging)
	}
}

// placement: where a save's uploads go and how the entry links them: the project's media
// library when set, else the entry's own asset folder.
type placement struct {
	dir      string
	output   *string
	entryDir string
	rename   string
}

func placementFor(root, collection, id, entryRel string) placement {
	entryDir := filepath.ToSlash(filepath.Dir(entryRel))
	if entryDir == "." {
		entryDir = ""
	}
	if libs := mediaLibraries(root); len(libs) > 0 {
		// `input` is relative to the repository root even when `root` is set (Pages CMS).
		m := libs[0]
		out := m.Output
		return placement{dir: m.Input, output: &out, entryDir: entryDir, rename: m.Rename}
	}
	return placement{dir: sitePrefix(root) + "src/assets/" + collection + "/" + id, entryDir: entryDir, rename: renameKeep}
}

func (p placement) name(filename string, format imageFormat) string {
	switch {
	case p.output != nil:
		renamed := renameFilename(filename, p.rename, filename)
		cleaned := mediaName(renamed, format)
		if p.rename == renameKeep {
			return cleaned
		}
		i, j := strings.LastIndex(renamed, "."), strings.LastIndex(cleaned, ".")
		if i >= 0 && j >= 0 {
			return renamed[:i] + "." + cleaned[j+1:]
		}
		return cleaned
	case format != "":
		return assetName(filename, format)
	}
	return rawAssetName(filename)
}

func (p placement) link(name string) string {
	if p.output != nil {
		return *p.output + "/" + urlSegment(name)
	}
	return relative(p.entryDir, p.dir+"/"+name)
}

// prepareImages validates uploads, replaces their tokens in fields, items and body with links, and
// stages the bytes. No upload means nothing to do.
func prepareImages(root, collection, id, entryRel string, uploads []Upload, fields *Obj, items []any, body *string) (*prepared, error) {
	if len(uploads) == 0 {
		return nil, nil
	}
	fileIDs := map[string]bool{}
	noteFiles := func(text string) string {
		eachToken(text, func(prefix, id string) {
			if prefix == filePrefix {
				fileIDs[id] = true
			}
		})
		return text
	}
	if body != nil {
		noteFiles(*body)
	}
	for _, k := range fields.Keys() {
		eachString(fields.V(k), noteFiles)
	}
	eachString(items, noteFiles)
	formats := make([]imageFormat, len(uploads))
	ids := map[string]bool{}
	for i, u := range uploads {
		if ids[u.ClientID] {
			return nil, invalidImage("duplicate image client ID " + u.ClientID)
		}
		ids[u.ClientID] = true
		if fileIDs[u.ClientID] {
			if len(u.Bytes) > maxImageBytes {
				return nil, imageTooLarge(u.Filename)
			}
			continue
		}
		if strings.TrimSpace(u.Alt) == "" {
			return nil, platform.BadReq(u.Filename + ": describe the image (alt text)").WithReason("missing_alt")
		}
		f, err := validateUpload(u.Bytes)
		if err != nil {
			e := err.(*platform.Error)
			e.Message = u.Filename + ": " + e.Message
			return nil, e
		}
		formats[i] = f
	}

	// Every token names an upload and every upload is used, so no orphan asset is written.
	used := map[string]bool{}
	unknown := ""
	note := func(text string) string {
		eachToken(text, func(_, t string) {
			if ids[t] {
				used[t] = true
			} else if unknown == "" {
				unknown = t
			}
		})
		return text
	}
	if body != nil {
		note(*body)
	}
	for _, k := range fields.Keys() {
		eachString(fields.V(k), note)
	}
	eachString(items, note)
	if unknown != "" {
		return nil, invalidImage("the entry names image " + unknown + ", which was not uploaded")
	}
	for _, u := range uploads {
		if !used[u.ClientID] {
			return nil, invalidImage(u.Filename + " is not used in the entry")
		}
	}

	// Deterministic names: the first free name.ext, name-2.ext, … in upload order. Existing
	// names are compared case-insensitively for case-insensitive filesystems.
	place := placementFor(root, collection, id, entryRel)
	dir, err := resolveAs(root, place.dir, leafDir)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	if list, err := os.ReadDir(dir); err == nil {
		for _, e := range list {
			taken[strings.ToLower(e.Name())] = true
		}
	}
	names := make([]string, len(uploads))
	links := map[string]string{}
	for i, u := range uploads {
		names[i] = freeName(place.name(u.Filename, formats[i]), taken)
		links[u.ClientID] = place.link(names[i])
	}
	if body != nil {
		*body = substitute(*body, links)
	}
	link := func(s string) string { return substitute(s, links) }
	for _, k := range fields.Keys() {
		fields.Set(k, eachString(fields.V(k), link))
	}
	eachString(items, link)

	staging, err := createStaging(root)
	if err != nil {
		return nil, err
	}
	p := &prepared{staging: staging, assetDir: place.dir}
	for i, u := range uploads {
		path := filepath.Join(staging, fmt.Sprint(i))
		if err := writeNew(path, u.Bytes); err != nil {
			p.release()
			return nil, platform.FromIO(err)
		}
		p.staged = append(p.staged, staged{path, names[i], u.ClientID, links[u.ClientID]})
	}
	return p, nil
}

// freeName: base, or base-2, base-3, … with the same extension, the first one not taken.
func freeName(base string, taken map[string]bool) string {
	stem, ext := base, ""
	if i := strings.LastIndex(base, "."); i >= 0 {
		stem, ext = base[:i], base[i+1:]
	}
	name := base
	for n := 2; taken[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s-%d.%s", stem, n, ext)
	}
	taken[strings.ToLower(name)] = true
	return name
}

func createStaging(root string) (string, error) {
	base, err := resolveAs(root, stagingDir, leafDir)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(base, 0o755); err != nil && !os.IsExist(err) {
		return "", platform.FromIO(err)
	}
	dir := filepath.Join(base, fmt.Sprintf("%d-%d", os.Getpid(), stagingCounter.Add(1)-1))
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", platform.FromIO(err)
	}
	return dir, nil
}

// writeNew creates target with data, never replacing or following anything already there. The
// error is the raw os error, so callers can tell an existing file apart.
func writeNew(target string, data []byte) error {
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(target)
	}
	return err
}

// saved: each upload's final path and link, by client ID.
func (p *prepared) saved() map[string]SavedImage {
	out := map[string]SavedImage{}
	if p == nil {
		return out
	}
	for _, s := range p.staged {
		out[s.clientID] = SavedImage{p.assetDir + "/" + s.name, s.link}
	}
	return out
}

// place links the staged files into the asset directory, never replacing an existing file;
// every created directory and file goes into journal. Returns the new project-relative paths.
func (p *prepared) place(root string, j *journal) ([]string, error) {
	var created []string
	dir, err := createDirs(root, p.assetDir, &created)
	for _, d := range created {
		j.push(undo{kind: undoRemoveDir, path: d})
	}
	if err != nil {
		return nil, err
	}
	var placed []string
	for _, s := range p.staged {
		target := filepath.Join(dir, s.name)
		if err := os.Link(s.path, target); err != nil {
			if os.IsExist(err) {
				return nil, platform.Conflict(p.assetDir + "/" + s.name + " appeared during the save; save again").WithReason("stale_content")
			}
			return nil, platform.FromIO(err)
		}
		j.push(undo{kind: undoRemove, path: target})
		placed = append(placed, p.assetDir+"/"+s.name)
	}
	return placed, nil
}

// ---- Crash leftovers -----------------------------------------------------------------------

// cleanupOrphans removes staging directories, temporary files and set-aside trash folders a
// crashed or partly failed operation left behind. It runs under the project's content lock,
// so nothing found is in use. Best effort: a failure is logged.
func cleanupOrphans(root string) {
	var sweep func(dir string, depth int) error
	sweep = func(dir string, depth int) error {
		list, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range list {
			path := filepath.Join(dir, e.Name())
			meta, err := os.Lstat(path)
			if err != nil {
				return err
			}
			name := e.Name()
			switch {
			case meta.IsDir() && strings.HasPrefix(name, ".") && strings.HasSuffix(name, trashSuffix):
				if err := os.RemoveAll(path); err != nil {
					return err
				}
			case meta.IsDir() && depth < 16:
				if err := sweep(path, depth+1); err != nil {
					return err
				}
			case meta.Mode().IsRegular() && strings.HasPrefix(name, ".") && strings.HasSuffix(name, tempSuffix):
				if err := os.Remove(path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err := func() error {
		staging, err := resolveAs(root, stagingDir, leafDir)
		if err != nil {
			return err
		}
		if list, err := os.ReadDir(staging); err == nil {
			for _, e := range list {
				if err := os.RemoveAll(filepath.Join(staging, e.Name())); err != nil {
					return err
				}
			}
		}
		prefix := sitePrefix(root)
		for _, rel := range []string{prefix + "src/content", prefix + "src/assets"} {
			// A symlinked or missing tree is never swept.
			if dir, err := resolveAs(root, rel, leafDir); err == nil {
				if _, err := os.Stat(dir); err == nil {
					if err := sweep(dir, 0); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}()
	if err != nil {
		fmt.Fprintf(os.Stderr, "orso: could not clean content leftovers in %s: %v\n", root, err)
	}
}
