package review

// Port of src/review/shots.rs: screenshot comments on a change, checked, and written into one
// pull request review. Storing them on the orso-review-assets branch goes with the routes.

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	AssetsBranch  = "orso-review-assets"
	MaxItems      = 10
	MaxImageBytes = 2 * 1024 * 1024
	MaxBodyBytes  = MaxItems*(MaxImageBytes*4/3+4096) + 64*1024
	// MaxUploads / MaxUploadBytes bound the images attached to a comment.
	MaxUploads          = 10
	MaxUploadBytes      = 5 * 1024 * 1024
	MaxCommentBodyBytes = MaxUploads*(MaxUploadBytes*4/3+1024) + 256*1024
	maxAreaPx           = 1_000_000.0
)

// Review events (GitHub's names) and sides (which frame an area was picked on).
const (
	EventComment        = "COMMENT"
	EventApprove        = "APPROVE"
	EventRequestChanges = "REQUEST_CHANGES"
	SideChange          = "change"
	SideLive            = "live"
)

var (
	shotTypes   = []string{"image/png", "image/jpeg"}
	uploadTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}
	pngMagic    = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
)

// AreaIn is a picked area in CSS px of the whole page.
type AreaIn struct{ X, Y, Width, Height float64 }

// Area is a checked area in whole CSS px.
type Area struct{ X, Y, Width, Height uint32 }

// ShotItemIn is one queued item as the web sends it.
type ShotItemIn struct {
	Note, Path, Side, Viewport string
	ImageBase64, Mime          *string
	Area                       *AreaIn
}

// ShotReviewIn is the review-with-shots body.
type ShotReviewIn struct {
	Event, Body, HeadSha string
	Items                []ShotItemIn
}

// Image is decoded image bytes and the file extension they get.
type Image struct {
	Bytes []byte
	Ext   string
}

// ShotItem is a checked item.
type ShotItem struct {
	Note, Path, Side, Viewport string
	Image                      *Image
	Area                       *Area
}

// UploadIn is an image attached to a comment.
type UploadIn struct{ Base64, Mime, Name string }

// ImageMime is the image type of b by its first bytes (src/infrastructure/image_type.rs).
func ImageMime(b []byte) string {
	switch {
	case bytes.HasPrefix(b, pngMagic):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

func extension(mime string) string {
	switch mime {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	}
	return "webp"
}

func typeNames(allowed []string) string {
	var n []string
	for _, m := range allowed {
		n = append(n, map[string]string{"image/png": "PNG", "image/jpeg": "JPEG", "image/gif": "GIF"}[m])
		if n[len(n)-1] == "" {
			n[len(n)-1] = "WebP"
		}
	}
	if len(n) > 1 {
		return strings.Join(n[:len(n)-1], ", ") + " or " + n[len(n)-1]
	}
	return strings.Join(n, "")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// DecodeImage decodes b64 and checks it is one of allowed by its own bytes and at most max bytes.
func DecodeImage(b64 string, mime *string, allowed []string, max int, label string) (*Image, error) {
	if mime == nil || !contains(allowed, *mime) {
		return nil, platform.BadReq(fmt.Sprintf("%s must be a %s image", label, typeNames(allowed)))
	}
	tooBig := platform.BadReq(fmt.Sprintf("%s is larger than %d MB", label, max/(1024*1024)))
	// Over the limit before decoding is over the limit after it.
	if len(b64) > max*4/3+4 {
		return nil, tooBig
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, platform.BadReq(label + " isn't valid base64")
	}
	if len(b) > max {
		return nil, tooBig
	}
	if ImageMime(b) != *mime {
		return nil, platform.BadReq(label + " isn't the image type it says it is")
	}
	return &Image{b, extension(*mime)}, nil
}

// ValidateUploads checks a comment's images: at most 10, PNG/JPEG/GIF/WebP by their bytes, 5 MB each.
func ValidateUploads(images []UploadIn) ([]Image, error) {
	if len(images) > MaxUploads {
		return nil, platform.BadReq(fmt.Sprintf("Attach at most %d images to a comment", MaxUploads))
	}
	var out []Image
	for i, img := range images {
		m := img.Mime
		d, err := DecodeImage(img.Base64, &m, uploadTypes, MaxUploadBytes, fmt.Sprintf("Image %d", i+1))
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, nil
}

// CommentMarkdown is a comment's text with one ![image](url) per image appended.
func CommentMarkdown(body string, urls []string) string {
	out := strings.TrimSpace(body)
	for _, u := range urls {
		if out != "" {
			out += "\n\n"
		}
		out += "![image](" + u + ")"
	}
	return out
}

func checkArea(a AreaIn, n int) (*Area, error) {
	for _, v := range []float64{a.X, a.Y, a.Width, a.Height} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxAreaPx {
			return nil, platform.BadReq(fmt.Sprintf("Comment %d has an area that isn't on the page", n))
		}
	}
	if a.Width < 1 || a.Height < 1 {
		return nil, platform.BadReq(fmt.Sprintf("Comment %d has an area that isn't on the page", n))
	}
	px := func(v float64) uint32 { return uint32(math.Round(v)) }
	return &Area{px(a.X), px(a.Y), px(a.Width), px(a.Height)}, nil
}

// Validate checks a review: at most 10 items, PNG or JPEG by their bytes, 2 MB each, a summary
// when sending back, and something to say at all.
func Validate(req ShotReviewIn) ([]ShotItem, error) {
	if len(req.Items) > MaxItems {
		return nil, platform.BadReq(fmt.Sprintf("Send at most %d screenshot comments at a time", MaxItems))
	}
	if req.Event == EventRequestChanges && strings.TrimSpace(req.Body) == "" {
		return nil, platform.BadReq("Say what needs changing before sending it back")
	}
	if req.Event == EventComment && strings.TrimSpace(req.Body) == "" && len(req.Items) == 0 {
		return nil, platform.BadReq("Nothing to send")
	}
	var out []ShotItem
	for i, item := range req.Items {
		n := i + 1
		var img *Image
		if item.ImageBase64 != nil {
			var err error
			if img, err = DecodeImage(*item.ImageBase64, item.Mime, shotTypes, MaxImageBytes, fmt.Sprintf("Screenshot %d", n)); err != nil {
				return nil, err
			}
		}
		if img == nil && strings.TrimSpace(item.Note) == "" {
			return nil, platform.BadReq(fmt.Sprintf("Comment %d has neither a note nor a screenshot", n))
		}
		s := ShotItem{Note: strings.TrimSpace(item.Note), Path: cleanPath(item.Path), Side: item.Side,
			Viewport: oneLine(item.Viewport), Image: img}
		if item.Area != nil {
			a, err := checkArea(*item.Area, n)
			if err != nil {
				return nil, err
			}
			s.Area = a
		}
		out = append(out, s)
	}
	return out, nil
}

func cleanPath(p string) string {
	p = strings.ReplaceAll(oneLine(p), "`", "")
	if strings.HasPrefix(p, "/") {
		return p
	}
	return "/" + p
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func allBytes(s string, ok func(byte) bool) bool {
	for i := 0; i < len(s); i++ {
		if !ok(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
func isHex(b byte) bool   { return isDigit(b) || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F' }

// IsAssetPath: shots/ or uploads/, then {pr}/{yyyy-mm-dd}/{uuid}.{png|jpg|gif|webp}.
func IsAssetPath(path string) bool {
	parts := strings.Split(path, "/")
	if len(parts) != 4 {
		return false
	}
	kind, pr, date, file := parts[0], parts[1], parts[2], parts[3]
	dateOK := len(date) == 10
	for i := 0; dateOK && i < 10; i++ {
		dateOK = (i == 4 || i == 7) == (date[i] == '-') && (i == 4 || i == 7 || isDigit(date[i]))
	}
	dot := strings.LastIndexByte(file, '.')
	if dot < 0 {
		return false
	}
	stem, ext := file[:dot], file[dot+1:]
	return (kind == "shots" || kind == "uploads") && pr != "" && allBytes(pr, isDigit) && dateOK &&
		len(stem) == 36 && allBytes(stem, func(b byte) bool { return isHex(b) || b == '-' }) &&
		contains([]string{"png", "jpg", "gif", "webp"}, ext)
}

// IsSha: 7 to 40 hex digits.
func IsSha(s string) bool { return len(s) >= 7 && len(s) <= 40 && allBytes(s, isHex) }

// AssetPath is {folder}/{pr}/{yyyy-mm-dd}/{id}.{ext} for an image saved at unixSecs.
func AssetPath(folder string, pr, unixSecs uint64, id, ext string) string {
	y, m, d := civilDate(unixSecs / 86_400)
	return fmt.Sprintf("%s/%d/%04d-%02d-%02d/%s.%s", folder, pr, y, m, d, id, ext)
}

// NewID is a random v4 UUID.
func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// civilDate: days since 1970-01-01 → (y, m, d), Howard Hinnant's algorithm.
func civilDate(days uint64) (int64, int64, int64) {
	z := int64(days) + 719_468
	era := z / 146_097 // z >= 0, so truncation is floor
	doe := z - era*146_097
	yoe := (doe - doe/1460 + doe/36_524 - doe/146_096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if mp >= 10 {
		m = mp - 9
	}
	y := yoe + era*400
	if m <= 2 {
		y++
	}
	return y, m, d
}

// pinComment is the area as an HTML comment GitHub hides; < and > are escaped so nothing in it
// can close the comment early.
func pinComment(n int, item ShotItem, a Area) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // serde_json leaves & alone; only < and > are escaped below
	_ = enc.Encode(struct {
		N        int    `json:"n"`
		Path     string `json:"path"`
		Side     string `json:"side"`
		Viewport string `json:"viewport"`
		X        uint32 `json:"x"`
		Y        uint32 `json:"y"`
		W        uint32 `json:"w"`
		H        uint32 `json:"h"`
	}{n, item.Path, item.Side, item.Viewport, a.X, a.Y, a.Width, a.Height})
	j := strings.TrimSpace(buf.String())
	j = strings.NewReplacer("<", `\u003c`, ">", `\u003e`).Replace(j)
	return "<!-- orso:pin " + j + " -->"
}

// ReviewMarkdown is the summary, then each item as a numbered section with its note, page,
// hidden pin and screenshot (urls[i], when it has one).
func ReviewMarkdown(summary string, items []ShotItem, urls []*string) string {
	out := strings.TrimSpace(summary)
	for i, item := range items {
		if out != "" {
			out = strings.TrimRight(out, " \t\n\r") + "\n\n"
		}
		title := strings.TrimSpace(strings.SplitN(item.Note, "\n", 2)[0])
		if title == "" {
			title = "Screenshot"
		}
		out += fmt.Sprintf("### %d. %s\n", i+1, title)
		if item.Note != "" {
			out += "\n" + item.Note + "\n"
		}
		place := item.Side
		if item.Viewport != "" {
			place += ", " + item.Viewport
		}
		out += fmt.Sprintf("\nPage: `%s` (%s)\n", item.Path, place)
		if item.Area != nil {
			out += pinComment(i+1, item, *item.Area) + "\n"
		}
		if i < len(urls) && urls[i] != nil {
			out += "\n![screenshot](" + *urls[i] + ")\n"
		}
	}
	return strings.TrimRight(out, " \t\n\r")
}

// previewState (src/review/http.rs preview_state): a successful deployment wins; otherwise the
// head's deploy check ("building", "failed", "live", "unknown") says whether one is coming.
// Returns the PreviewState wire value: deploying, ready, failed or none.
func previewState(url *string, deploy string) string {
	switch {
	case url != nil:
		return "ready"
	case deploy == "building":
		return "deploying"
	case deploy == "failed":
		return "failed"
	}
	// A deploy check that was skipped, or passed without recording a deployment, has no URL to show.
	return "none"
}
