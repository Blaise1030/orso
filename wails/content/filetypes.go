package content

// File-type categories and upload naming for media libraries (src/content/file_types.rs, Pages
// CMS parity). `categories` expand to the table below; an explicit `extensions` list overrides
// them. With neither, a library accepts images only.

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

var extensionCategories = []struct {
	name string
	exts []string
}{
	{"image", []string{"jpg", "jpeg", "apng", "png", "gif", "svg", "ico", "avif", "bmp", "tif", "tiff", "webp"}},
	{"document", []string{"pdf", "doc", "docx", "ppt", "pptx", "xls", "xlsx", "txt", "rtf"}},
	{"video", []string{"mp4", "avi", "mov", "wmv", "flv", "mpeg", "webm", "ogv", "ts", "3gp", "3g2"}},
	{"audio", []string{"mp3", "wav", "aac", "ogg", "flac", "weba", "oga", "opus", "mid", "midi", "3gp", "3g2"}},
	{"compressed", []string{"zip", "rar", "7z", "tar", "gz", "tgz", "bz", "bz2"}},
	{"code", []string{"js", "jsx", "ts", "tsx", "html", "css", "scss", "json", "xml", "yaml", "yml", "md",
		"py", "rb", "php", "java", "c", "cpp", "h", "cs", "go", "rs", "sql"}},
	{"font", []string{"ttf", "otf", "woff", "woff2", "eot"}},
	{"spreadsheet", []string{"csv", "tsv", "ods"}},
}

func categoryExtensions(category string) []string {
	for _, c := range extensionCategories {
		if c.name == category {
			return c.exts
		}
	}
	return nil
}

// extensionsForCategories: the union of every listed category's extensions, sorted unique.
func extensionsForCategories(categories []string) ([]string, error) {
	var out []string
	for _, c := range categories {
		exts := categoryExtensions(c)
		if exts == nil {
			return nil, errorf("unknown media category %s; use image, document, video, audio, compressed, code, font, or spreadsheet", quote(c))
		}
		for _, e := range exts {
			if !contains(out, e) {
				out = append(out, e)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// How uploads are named in a media library.
const (
	renameKeep   = "keep"   // the client's file name (wire: false)
	renameSafe   = "safe"   // URL-safe slug of the stem (true or "safe")
	renameRandom = "random" // random hex stem, extension kept
)

func renameWire(r string) any {
	if r == renameKeep || r == "" {
		return false
	}
	return r
}

func renameFromValue(v any) (string, error) {
	switch v {
	case false, nil, "false":
		return renameKeep, nil
	case true, "safe":
		return renameSafe, nil
	case "random":
		return renameRandom, nil
	}
	return "", errorf("rename must be false, true, \"safe\", or \"random\", not %s", toJSON(v, ""))
}

// splitExt splits base into a stem and extension when the extension is 1–8 ASCII
// alphanumerics and the stem isn't blank.
func splitExt(base string) (string, string, bool) {
	i := strings.LastIndex(base, ".")
	if i < 0 {
		return base, "", false
	}
	stem, ext := base[:i], base[i+1:]
	if strings.TrimSpace(stem) == "" || len(ext) < 1 || len(ext) > 8 || !asciiAlnum(ext) {
		return base, "", false
	}
	return stem, ext, true
}

func asciiAlnum(s string) bool {
	for _, c := range []byte(s) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func lastSegment(name string) string {
	if i := strings.LastIndexAny(name, "/\\"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func dropControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// renameFilename applies rename to a client's file name; seed makes `random` stable for the
// same upload.
func renameFilename(filename, rename, seed string) string {
	base := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(dropControl(lastSegment(filename))), "."))
	stem, ext := base, ""
	if s, e, ok := splitExt(base); ok {
		stem, ext = strings.TrimSpace(s), "."+strings.ToLower(e)
	}
	switch rename {
	case renameSafe:
		return slugStem(stem) + ext
	case renameRandom:
		h := sha256.New()
		h.Write([]byte(seed))
		h.Write([]byte{0})
		h.Write([]byte(filename))
		return hex.EncodeToString(h.Sum(nil)[:12]) + ext
	}
	if stem == "" {
		stem = "file"
	}
	if ext == "" {
		ext = ".bin"
	}
	return stem + ext
}

func slugStem(stem string) string {
	var b strings.Builder
	for _, c := range stem {
		if c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b.WriteRune(unicode.ToLower(c))
		} else if !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 120 {
		slug = slug[:120]
	}
	if slug == "" {
		return "file"
	}
	return slug
}

// fileExtension: the lowercased extension of a file name, or "".
func fileExtension(filename string) string {
	base := lastSegment(filename)
	i := strings.LastIndex(base, ".")
	if i < 0 {
		return ""
	}
	stem, ext := base[:i], base[i+1:]
	if stem == "" || strings.HasPrefix(stem, ".") || len(ext) < 1 || len(ext) > 8 || !asciiAlnum(ext) {
		return ""
	}
	return strings.ToLower(ext)
}

// allowedExtensions: explicit extensions, else categories, else images only.
func allowedExtensions(categories, extensions []string) ([]string, error) {
	if extensions != nil {
		var out []string
		for _, e := range extensions {
			if e = strings.ToLower(strings.TrimLeft(e, ".")); e != "" && !contains(out, e) {
				out = append(out, e)
			}
		}
		sort.Strings(out)
		if out == nil {
			out = []string{}
		}
		return out, nil
	}
	if len(categories) > 0 {
		return extensionsForCategories(categories)
	}
	return append([]string{}, categoryExtensions("image")...), nil
}

func extensionAllowed(filename string, allowed []string) bool {
	ext := fileExtension(filename)
	return ext != "" && contains(allowed, ext)
}

// bytesMatchExtension checks the bytes match a known type for ext when it can (PDF, images,
// zip-based documents); unknown types pass on extension alone.
func bytesMatchExtension(b []byte, ext string) bool {
	has := func(p string) bool { return strings.HasPrefix(string(b), p) }
	switch ext {
	case "png":
		return has("\x89PNG\r\n\x1a\n")
	case "jpg", "jpeg":
		return has("\xFF\xD8\xFF")
	case "gif":
		return has("GIF87a") || has("GIF89a")
	case "webp":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	case "pdf":
		return has("%PDF")
	case "zip", "docx", "xlsx", "pptx":
		return has("PK")
	}
	return true
}

// refuseDisallowed refuses an upload whose extension isn't allowed, or whose bytes don't match
// a known type.
func refuseDisallowed(filename string, b []byte, allowed []string) error {
	ext := fileExtension(filename)
	if ext == "" || !contains(allowed, ext) {
		kinds := strings.Join(allowed, ", ")
		if len(allowed) > 8 {
			kinds = strings.Join(allowed[:6], ", ") + ", …"
		}
		return platform.BadReq(filename + ": only these types are allowed here: " + kinds).WithReason("unsupported_media")
	}
	if !bytesMatchExtension(b, ext) {
		return platform.BadReq(filename + ": the file is not a valid " + ext).WithReason("unsupported_media")
	}
	return nil
}
