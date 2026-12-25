package content

// Port of tests/content/content_images.rs: image saves through multipart create/update, and the
// media library routes.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func fixture(name string) []byte {
	return must(os.ReadFile(filepath.Join("testdata/images", name)))
}

var (
	pngBytes      = fixture("pixel.png")
	jpegBytes     = fixture("pixel.jpg")
	webpBytes     = fixture("pixel.webp")
	webpLossless  = fixture("pixel-lossless.webp")
	gifBytes      = fixture("pixel.gif")
	svgBytes      = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="3"><script>alert(1)</script></svg>`)
	pdfBytes      = []byte("%PDF-1.1\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	testBoundary  = "orso-test-boundary-7MA4YWxk"
	multipartType = "multipart/form-data; boundary=" + testBoundary
)

// paddedPNG: a structurally valid PNG padded with a private ancillary chunk to exactly n bytes.
func paddedPNG(n int) []byte {
	iend := len(pngBytes) - 12
	pad := n - len(pngBytes) - 12
	out := append([]byte{}, pngBytes[:iend]...)
	out = binary.BigEndian.AppendUint32(out, uint32(pad))
	out = append(out, "zzZz"...)
	out = append(out, make([]byte, pad)...)
	out = append(out, 0, 0, 0, 0)
	out = append(out, pngBytes[iend:]...)
	if len(out) != n {
		panic("paddedPNG")
	}
	return out
}

type part struct {
	name, filename string
	data           []byte
}

func multipartBody(entry any, parts []part) []byte {
	var b bytes.Buffer
	if entry != nil {
		fmt.Fprintf(&b, "--%s\r\nContent-Disposition: form-data; name=\"entry\"\r\nContent-Type: application/json\r\n\r\n%s\r\n", testBoundary, toJSON(entry, ""))
	}
	for _, p := range parts {
		if p.filename == "" {
			fmt.Fprintf(&b, "--%s\r\nContent-Disposition: form-data; name=%q\r\n\r\n%s\r\n", testBoundary, p.name, p.data)
			continue
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Disposition: form-data; name=\"%s\"; filename=\"%s\"\r\nContent-Type: image/png\r\n\r\n", testBoundary, p.name, p.filename)
		b.Write(p.data)
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "--%s--\r\n", testBoundary)
	return b.Bytes()
}

func (e *env) send(method, uri, contentType string, body []byte) (int, any) {
	r := httptest.NewRequest(method, uri, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	v, _ := parseJSON(w.Body.Bytes())
	return w.Code, v
}

func (e *env) saveImages(method string, entry any, parts ...part) (int, any) {
	return e.send(method, "/api/content/entry", multipartType, multipartBody(entry, parts))
}

func (e *env) update(opened any, fields any, body *string, images string) *Obj {
	v := obj("project", "site", "collection", "blog", "id", "welcome", "branch", dig(opened, "branch"),
		"hash", dig(opened, "hash"), "fields", fields, "images", js(images))
	if body != nil {
		v.Set("body", *body)
	}
	return v
}

func img(id, alt, filename string) string {
	return toJSON(obj("clientId", id, "alt", alt, "filename", filename), "")
}

func imgs(list ...string) string { return "[" + strings.Join(list, ",") + "]" }

func (e *env) stagingEmpty() bool {
	list, err := os.ReadDir(filepath.Join(e.dir, ".git/orso-staging"))
	return err != nil || len(list) == 0
}

type imageSnap struct{ entry, head string }

func (e *env) imageSnap() imageSnap { return imageSnap{e.file(blogWelcome), e.head()} }

func (e *env) untouched(s imageSnap) {
	e.t.Helper()
	if e.file(blogWelcome) != s.entry || e.head() != s.head || e.exists("src/assets/blog/welcome") || !e.stagingEmpty() {
		e.t.Fatal("failed save left changes")
	}
}

func (e *env) setMedia(media any) {
	file := "orso.yml"
	if e.exists("orso.json") {
		file = "orso.json"
	}
	settings := asObj(must(parseYAML(e.file(file))))
	if settings == nil {
		settings = NewObj()
	}
	settings.Set("media", media)
	write(e.t, filepath.Join(e.dir, file), toJSON(settings, ""))
}

func (e *env) committedNames() []string {
	out := strings.Split(run(e.t, e.dir, "show", "--format=", "--name-only", "HEAD"), "\n")
	sort.Strings(out)
	return out
}

func imageEnv(t *testing.T) *env { e, _ := previewEnv(t, true); return e }

// subfolderEnv: the fixture site under site/ with orso.json {"root":"site"}.
func subfolderEnv(t *testing.T) *env {
	dir := t.TempDir()
	gitInit(t, dir)
	write(t, filepath.Join(dir, ".gitignore"), ".astro/\nnode_modules/\n")
	write(t, filepath.Join(dir, "site/astro.config.mjs"), "export default {}\n")
	writeFixtureContent(t, dir, "site/")
	seedFixtureContent(t, dir, "site/")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "seed", "--allow-empty")
	run(t, dir, "checkout", "-q", "-b", "content/add-images")
	return envWith(t, dir, Deps{})
}

func TestByteInspectionAcceptsRealImagesUpToTenMiB(t *testing.T) {
	for f, want := range map[string]imageFormat{"pixel.png": formatPNG, "pixel.jpg": formatJPEG, "pixel.webp": formatWebP, "pixel-lossless.webp": formatWebP, "pixel.gif": formatGIF} {
		if got, err := validateUpload(fixture(f)); err != nil || got != want {
			t.Fatal(f, got, err)
		}
	}
	if maxImageBytes != 10*1024*1024 {
		t.Fatal(maxImageBytes)
	}
	if got, err := validateUpload(paddedPNG(maxImageBytes)); err != nil || got != formatPNG {
		t.Fatal(got, err)
	}
}

func TestByteInspectionRejectsSvgArbitraryTruncatedAndOversizedBytes(t *testing.T) {
	reasonOf := func(b []byte) string {
		_, err := validateUpload(b)
		if err == nil {
			return ""
		}
		var pe *platform.Error
		if !asPlatform(err, &pe) {
			return "not a platform error"
		}
		return pe.Reason
	}
	corrupt := append([]byte{}, pngBytes...)
	corrupt[20] ^= 0xff
	for i, b := range [][]byte{svgBytes, []byte("hello, I am not an image"), {}, pngBytes[:20], jpegBytes[:len(jpegBytes)-40],
		gifBytes[:len(gifBytes)-1], webpBytes[:30], corrupt} {
		if r := reasonOf(b); r != "unsupported_image" {
			t.Fatal(i, r)
		}
	}
	if r := reasonOf(paddedPNG(maxImageBytes + 1)); r != "image_too_large" {
		t.Fatal(r)
	}
}

func TestAssetNamesAreSanitizedAndUseTheDetectedExtension(t *testing.T) {
	for _, c := range []struct {
		in   string
		f    imageFormat
		want string
	}{{"My Photo (1).JPEG", formatPNG, "my-photo-1.png"}, {"../../etc/passwd", formatGIF, "passwd.gif"}, {"", formatWebP, "image.webp"}, {"日本.png", formatJPEG, "image.jpg"}} {
		if got := assetName(c.in, c.f); got != c.want {
			t.Fatal(c.in, got)
		}
	}
}

func TestMediaNamesKeepTheOriginalNameWithAnExtensionThatMatchesTheBytes(t *testing.T) {
	for _, c := range []struct {
		in   string
		f    imageFormat
		want string
	}{
		{"My Photo (1).PNG", formatPNG, "My Photo (1).PNG"}, {"pic.jpeg", formatJPEG, "pic.jpeg"}, {"pic.JPG", formatJPEG, "pic.JPG"},
		{"photo.gif", formatWebP, "photo.webp"}, {"photo", formatGIF, "photo.gif"}, {"../../etc/passwd.png", formatPNG, "passwd.png"},
		{"C:\\x\\y.png", formatPNG, "y.png"}, {".hidden.png", formatPNG, "hidden.png"}, {"", formatPNG, "image.png"},
		{"a\nb.png", formatPNG, "ab.png"}, {"Report 2026.pdf", "", "Report 2026.pdf"}, {"notes", "", "notes.bin"},
	} {
		if got := mediaName(c.in, c.f); got != c.want {
			t.Fatalf("%q: %q", c.in, got)
		}
	}
}

func (e *env) catalog() any {
	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	expect(e.t, code, v, 200)
	return v
}

func TestCatalogNamesTheMediaLibraryOnlyWhenConfigured(t *testing.T) {
	e := imageEnv(t)
	if asObj(e.catalog()).Has("media") {
		t.Fatal("media without settings")
	}
	e.setMedia("/public/uploads/")
	m := dig(e.catalog(), "media")
	if dig(m, "input") != "public/uploads" || dig(m, "output") != "/public/uploads" || dig(m, "name") != "default" {
		t.Fatal(toJSON(m, ""))
	}
}

func TestMediaUploadsGoToInputAndTheEntryStoresOutputUrls(t *testing.T) {
	e := imageEnv(t)
	e.setMedia(obj("input", "public/uploads", "output", "/uploads"))
	write(t, filepath.Join(e.dir, "public/uploads/photo.png"), "existing")
	opened := e.read("blog", "welcome")
	body := dig(opened, "body").(string) + "\n![One](orso-image:a)\n![Two](orso-image:b)\n"
	code, v := e.saveImages("PUT", e.update(opened, obj("coverImage", "orso-image:cover", "coverAlt", "Cover"), &body,
		imgs(img("a", "One", "Photo.png"), img("b", "Two", "My Photo.png"), img("cover", "Cover", "cover.png"))),
		part{"a", "Photo.png", pngBytes}, part{"b", "My Photo.png", pngBytes}, part{"cover", "cover.png", pngBytes})
	expect(t, code, v, 200)
	if e.file("public/uploads/photo.png") != "existing" || e.file("public/uploads/Photo-2.png") != string(pngBytes) ||
		e.file("public/uploads/My Photo.png") != string(pngBytes) || e.file("public/uploads/cover.png") != string(pngBytes) || e.exists("src/assets/blog/welcome") {
		t.Fatal("files")
	}
	eqJSON(t, dig(v, "images", "a"), `{"path":"public/uploads/Photo-2.png","link":"/uploads/Photo-2.png"}`)
	b := dig(v, "body").(string)
	if !strings.Contains(b, "![One](/uploads/Photo-2.png)") || !strings.Contains(b, "![Two](/uploads/My%20Photo.png)") || dig(v, "fields", "coverImage") != "/uploads/cover.png" {
		t.Fatal(toJSON(v, ""))
	}
	if c := e.committedNames(); !reflect.DeepEqual(c, []string{"public/uploads/My Photo.png", "public/uploads/Photo-2.png", "public/uploads/cover.png", blogWelcome}) {
		t.Fatal(c)
	}
	if !e.stagingEmpty() {
		t.Fatal("staging")
	}
}

func TestMediaShorthandAndFullUrlOutput(t *testing.T) {
	e := imageEnv(t)
	e.setMedia("/public/img/")
	opened := e.read("blog", "welcome")
	body := "![One](orso-image:a)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("a", "One", "a.png"))), part{"a", "a.png", pngBytes})
	expect(t, code, v, 200)
	if e.file("public/img/a.png") != string(pngBytes) || !strings.Contains(dig(v, "body").(string), "![One](/public/img/a.png)") {
		t.Fatal(toJSON(v, ""))
	}
	e.setMedia(obj("input", "public/img", "output", "https://cdn.example.com/img/"))
	opened = e.read("blog", "welcome")
	body = "![Two](orso-image:b)\n"
	code, v = e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("b", "Two", "a.png"))), part{"b", "a.png", pngBytes})
	expect(t, code, v, 200)
	if !strings.Contains(dig(v, "body").(string), "![Two](https://cdn.example.com/img/a-2.png)") {
		t.Fatal(toJSON(v, ""))
	}
}

func TestMediaInputIsRelativeToTheRepositoryRootEvenWithRootSet(t *testing.T) {
	e := subfolderEnv(t)
	e.setMedia(obj("input", "public/uploads", "output", "/uploads"))
	opened := e.read("blog", "welcome")
	body := "![A pixel](orso-image:img-1)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("img-1", "A pixel", "pixel.png"))), part{"img-1", "pixel.png", pngBytes})
	expect(t, code, v, 200)
	if e.file("public/uploads/pixel.png") != string(pngBytes) || e.exists("site/public/uploads") {
		t.Fatal("placement")
	}
	eqJSON(t, dig(v, "images", "img-1"), `{"path":"public/uploads/pixel.png","link":"/uploads/pixel.png"}`)
}

func TestMediaFolderThatIsASymlinkIsRefused(t *testing.T) {
	e := imageEnv(t)
	e.setMedia(obj("input", "public/uploads", "output", "/uploads"))
	outside := t.TempDir()
	must(0, os.MkdirAll(filepath.Join(e.dir, "public"), 0o755))
	must(0, os.Symlink(outside, filepath.Join(e.dir, "public/uploads")))
	opened := e.read("blog", "welcome")
	body := "![A](orso-image:a)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("a", "A", "a.png"))), part{"a", "a.png", pngBytes})
	if code == 200 || len(must(os.ReadDir(outside))) != 0 {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestMarkdownImageSavesEntryAndAssetInOneScopedCheckpoint(t *testing.T) {
	e := imageEnv(t)
	write(t, filepath.Join(e.dir, "README.md"), "unrelated\n")
	opened := e.read("blog", "welcome")
	body := dig(opened, "body").(string) + "\n![A \\[red\\] pixel](orso-image:img-1)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("img-1", "A [red] pixel", "My Photo.png"))), part{"img-1", "My Photo.png", pngBytes})
	expect(t, code, v, 200)
	asset := "src/assets/blog/welcome/my-photo.png"
	if e.file(asset) != string(pngBytes) {
		t.Fatal("asset")
	}
	eqJSON(t, dig(v, "images", "img-1"), `{"path":"`+asset+`","link":"../../../assets/blog/welcome/my-photo.png"}`)
	link := "![A \\[red\\] pixel](../../../assets/blog/welcome/my-photo.png)"
	if src := e.file(blogWelcome); !strings.Contains(dig(v, "body").(string), link) || !strings.Contains(src, link) || strings.Contains(src, "orso-image:") {
		t.Fatal(src)
	}
	if c := e.committedNames(); !reflect.DeepEqual(c, []string{asset, blogWelcome}) {
		t.Fatal(c)
	}
	if !strings.Contains(e.status(), "README.md") || !e.stagingEmpty() {
		t.Fatal(e.status())
	}
}

func TestAssetsUnderSubfolderRoot(t *testing.T) {
	e := subfolderEnv(t)
	opened := e.read("blog", "welcome")
	body := dig(opened, "body").(string) + "\n![A pixel](orso-image:img-1)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("img-1", "A pixel", "My Photo.png"))), part{"img-1", "My Photo.png", pngBytes})
	expect(t, code, v, 200)
	asset := "site/src/assets/blog/welcome/my-photo.png"
	if e.file(asset) != string(pngBytes) {
		t.Fatal("asset")
	}
	eqJSON(t, dig(v, "images", "img-1"), `{"path":"`+asset+`","link":"../../../assets/blog/welcome/my-photo.png"}`)
	if c := e.committedNames(); !reflect.DeepEqual(c, []string{asset, "site/src/content/blog/en/welcome.md"}) {
		t.Fatal(c)
	}
}

func TestFrontmatterImageFieldGetsRelativePathWithAltCompanion(t *testing.T) {
	e := imageEnv(t)
	opened := e.read("blog", "welcome")
	code, v := e.saveImages("PUT", e.update(opened, obj("coverImage", "orso-image:cover", "coverAlt", "Team photo"), nil,
		imgs(img("cover", "Team photo", "cover.jpg"))), part{"cover", "cover.jpg", jpegBytes})
	expect(t, code, v, 200)
	if dig(v, "fields", "coverImage") != "../../../assets/blog/welcome/cover.jpg" || dig(v, "fields", "coverAlt") != "Team photo" ||
		e.file("src/assets/blog/welcome/cover.jpg") != string(jpegBytes) {
		t.Fatal(toJSON(v, ""))
	}
}

func TestCollisionsGetDeterministicUniqueNamesAndExtensionFollowsBytes(t *testing.T) {
	e := imageEnv(t)
	write(t, filepath.Join(e.dir, "src/assets/blog/welcome/photo.png"), "existing")
	opened := e.read("blog", "welcome")
	body := "![One](orso-image:a)\n![Two](orso-image:b)\n![Three](orso-image:c)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("a", "One", "Photo.PNG"), img("b", "Two", "photo.png"), img("c", "Three", "photo.gif"))),
		part{"a", "Photo.PNG", pngBytes}, part{"b", "photo.png", pngBytes}, part{"c", "photo.gif", webpBytes})
	expect(t, code, v, 200)
	dir := "src/assets/blog/welcome/"
	if e.file(dir+"photo.png") != "existing" || e.file(dir+"photo-2.png") != string(pngBytes) || e.file(dir+"photo-3.png") != string(pngBytes) || e.file(dir+"photo.webp") != string(webpBytes) {
		t.Fatal("files")
	}
	b := dig(v, "body").(string)
	for _, s := range []string{"![One](../../../assets/blog/welcome/photo-2.png)", "![Two](../../../assets/blog/welcome/photo-3.png)", "![Three](../../../assets/blog/welcome/photo.webp)"} {
		if !strings.Contains(b, s) {
			t.Fatal(b)
		}
	}
}

func TestCreateWithImagePlacesItUnderTheNewSlug(t *testing.T) {
	e := imageEnv(t)
	entry := obj("project", "site", "collection", "blog", "slug", "launch", "branch", dig(e.read("blog", "welcome"), "branch"),
		"fields", js(`{"title":"Launch","description":"New","pubDate":"2026-10-12","coverImage":"orso-image:hero","coverAlt":"Hero"}`),
		"body", "Hello\n\n![Chart](orso-image:chart)\n", "images", js(imgs(img("hero", "Hero", "hero.gif"), img("chart", "Chart", "chart.png"))))
	big := paddedPNG(3 * 1024 * 1024)
	code, v := e.saveImages("POST", entry, part{"hero", "hero.gif", gifBytes}, part{"chart", "chart.png", big})
	expect(t, code, v, 200)
	if dig(v, "fields", "coverImage") != "../../../assets/blog/launch/hero.gif" || !strings.Contains(dig(v, "body").(string), "![Chart](../../../assets/blog/launch/chart.png)") ||
		e.file("src/assets/blog/launch/chart.png") != string(big) || len(e.committedNames()) != 3 {
		t.Fatal(toJSON(v, ""))
	}
}

func TestListFileItemUploadsAreSavedOnCreateAndUpdate(t *testing.T) {
	e := settingsEnv(t, `{"content":[{"name":"lists","path":"src/content/lists","kind":"json","list":true,
		"fields":[{"name":"title","type":"string","required":true},{"name":"photo","type":"image","required":false},{"name":"cv","type":"file","required":false}]}]}`, "---\ntitle: Hello\n---\nBody\n")
	list := "src/content/lists/team.json"
	create := func(images string, parts ...part) (int, any) {
		return e.saveImages("POST", obj("project", "site", "collection", "lists", "slug", "team", "branch", e.branch(), "fields", NewObj(),
			"items", js(`[{"title":"Ann"},{"title":"Ben","photo":"orso-image:ben"}]`), "images", js(images)), parts...)
	}
	head := e.head()
	code, v := create(imgs(img("ben", "Ben", "ben.png")), part{"ben", "ben.png", svgBytes})
	if code != 400 || reason(v) != "unsupported_image" || e.exists(list) || e.exists("src/assets") || e.head() != head || !e.stagingEmpty() {
		t.Fatal(code, toJSON(v, ""))
	}

	code, v = create(imgs(img("ben", "Ben", "ben.png")), part{"ben", "ben.png", pngBytes})
	expect(t, code, v, 200)
	link := "../../assets/lists/team/ben.png"
	eqJSON(t, must(parseJSON([]byte(e.file(list)))), `[{"title":"Ann"},{"title":"Ben","photo":"`+link+`"}]`)
	if e.file("src/assets/lists/team/ben.png") != string(pngBytes) || !reflect.DeepEqual(e.committedNames(), []string{"src/assets/lists/team/ben.png", list}) {
		t.Fatal(e.committedNames())
	}

	code, v = e.saveImages("PUT", obj("project", "site", "collection", "lists", "id", "team", "branch", e.branch(), "hash", dig(v, "hash"), "fields", NewObj(),
		"items", js(`[{"title":"Ann","photo":"orso-image:ann","cv":"orso-file:cv"},{"title":"Ben","photo":"`+link+`"}]`), "images", js(imgs(img("ann", "Ann", "ann.gif"), img("cv", "", "cv.pdf")))),
		part{"ann", "ann.gif", gifBytes}, part{"cv", "cv.pdf", pdfBytes})
	expect(t, code, v, 200)
	eqJSON(t, must(parseJSON([]byte(e.file(list)))), `[{"title":"Ann","photo":"../../assets/lists/team/ann.gif","cv":"../../assets/lists/team/cv.pdf"},{"title":"Ben","photo":"`+link+`"}]`)
	if e.file("src/assets/lists/team/ann.gif") != string(gifBytes) || e.file("src/assets/lists/team/cv.pdf") != string(pdfBytes) {
		t.Fatal("asset")
	}
}

func TestAnUploadNamedOnlyInItemsIsRefusedOutsideListFiles(t *testing.T) {
	e := imageEnv(t)
	before := e.imageSnap()
	entry := e.update(e.read("blog", "welcome"), NewObj(), nil, imgs(img("a", "A", "a.png")))
	entry.Set("items", js(`[{"photo":"orso-image:a"}]`))
	code, v := e.saveImages("PUT", entry, part{"a", "a.png", pngBytes})
	if code != 400 || reason(v) != "invalid_image" {
		t.Fatal(code, toJSON(v, ""))
	}
	e.untouched(before)
}

func TestMislabeledSvgOrArbitraryBytesRollBackEverything(t *testing.T) {
	e := imageEnv(t)
	before := e.imageSnap()
	opened := e.read("blog", "welcome")
	for _, bad := range [][]byte{svgBytes, []byte("GIF89a but not really"), pngBytes[:30]} {
		body := "![Good](orso-image:good)\n![Bad](orso-image:bad)\n"
		code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("good", "Good", "good.png"), img("bad", "Bad", "bad.png"))),
			part{"good", "good.png", pngBytes}, part{"bad", "bad.png", bad})
		if code != 400 || reason(v) != "unsupported_image" || !strings.Contains(errMsg(v), "bad.png") {
			t.Fatal(code, toJSON(v, ""))
		}
		e.untouched(before)
	}
}

func TestOversizedImageIsRejectedWithAClearReason(t *testing.T) {
	e := imageEnv(t)
	before := e.imageSnap()
	opened := e.read("blog", "welcome")
	body := "![Big](orso-image:big)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("big", "Big", "big.png"))), part{"big", "big.png", paddedPNG(maxImageBytes + 1)})
	if code != 400 || reason(v) != "image_too_large" || !strings.Contains(errMsg(v), "10 MiB") {
		t.Fatal(code, toJSON(v, ""))
	}
	e.untouched(before)
}

func TestBlankAltUnknownAndUnusedImagesAreRejected(t *testing.T) {
	e := imageEnv(t)
	before := e.imageSnap()
	opened := e.read("blog", "welcome")
	for _, c := range []struct{ body, images, reason string }{
		{"![x](orso-image:a)\n", imgs(img("a", "  ", "a.png")), "missing_alt"},
		{"![x](orso-image:zzz)\n", imgs(img("a", "A", "a.png")), "invalid_image"},
		{"No image\n", imgs(img("a", "A", "a.png")), "invalid_image"},
		{"![x](orso-image:a)\n![y](orso-image:b)\n", imgs(img("a", "A", "a.png"), img("b", "B", "b.png")), "invalid_image"},
	} {
		body := c.body
		code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, c.images), part{"a", "a.png", pngBytes})
		if code != 400 || reason(v) != c.reason {
			t.Fatal(code, toJSON(v, ""))
		}
		e.untouched(before)
	}
}

func TestSchemaValidationFailureRollsBackStagedAssets(t *testing.T) {
	e := imageEnv(t)
	before := e.imageSnap()
	opened := e.read("blog", "welcome")
	code, v := e.saveImages("PUT", e.update(opened, obj("coverImage", "orso-image:cover", "tags", "not-a-list"), nil, imgs(img("cover", "Cover", "cover.png"))), part{"cover", "cover.png", pngBytes})
	if code != 422 || reason(v) != "invalid_schema" {
		t.Fatal(code, toJSON(v, ""))
	}
	e.untouched(before)
	if e.exists("src/assets") {
		t.Fatal("assets dir left")
	}
}

func TestIOFailureAfterPlacingAssetsRollsThemBack(t *testing.T) {
	e := imageEnv(t)
	before := e.imageSnap()
	opened := e.read("blog", "welcome")
	dir := filepath.Join(e.dir, "src/content/blog/en")
	must(0, os.Chmod(dir, 0o555))
	body := "![A](orso-image:a)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("a", "A", "a.png"))), part{"a", "a.png", pngBytes})
	must(0, os.Chmod(dir, 0o755))
	if code != 500 {
		t.Fatal(code, toJSON(v, ""))
	}
	e.untouched(before)
	if e.exists("src/assets") {
		t.Fatal("created directories left")
	}
}

func TestCreateThatFailsAfterPlacingImagesLeavesNothingBehind(t *testing.T) {
	e := imageEnv(t)
	head := e.head()
	dir := filepath.Join(e.dir, "src/content/blog/en")
	must(0, os.Chmod(dir, 0o555))
	code, v := e.saveImages("POST", obj("project", "site", "collection", "blog", "slug", "launch", "branch", e.branch(),
		"fields", js(`{"title":"Launch","description":"New","pubDate":"2026-10-12"}`), "body", "![A](orso-image:a)\n", "images", js(imgs(img("a", "A", "a.png")))),
		part{"a", "a.png", pngBytes})
	must(0, os.Chmod(dir, 0o755))
	if code != 500 {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.exists("src/assets") || e.exists("src/content/blog/en/launch.md") || e.head() != head || e.status() != "" || !e.stagingEmpty() {
		t.Fatal("failed create left files: " + e.status())
	}
}

func symlinkRefused(t *testing.T, link string) {
	e := imageEnv(t)
	outside := t.TempDir()
	before := e.imageSnap()
	path := filepath.Join(e.dir, link)
	must(0, os.MkdirAll(filepath.Dir(path), 0o755))
	must(0, os.Symlink(outside, path))
	opened := e.read("blog", "welcome")
	body := "![A](orso-image:a)\n"
	code, v := e.saveImages("PUT", e.update(opened, NewObj(), &body, imgs(img("a", "A", "a.png"))), part{"a", "a.png", pngBytes})
	if code != 403 || reason(v) != "unsafe_path" {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.file(blogWelcome) != before.entry || e.head() != before.head || len(must(os.ReadDir(outside))) != 0 || !e.stagingEmpty() {
		t.Fatal("wrote")
	}
}

func TestSymlinkedCollectionAssetDirectoryIsRefused(t *testing.T) {
	symlinkRefused(t, "src/assets/blog")
}
func TestSymlinkedSlugAssetDirectoryIsRefused(t *testing.T) {
	symlinkRefused(t, "src/assets/blog/welcome")
}

func TestOrphanStagingAndTempFilesAreCleanedOnTheNextOperation(t *testing.T) {
	e := imageEnv(t)
	at := func(rel string) string { return filepath.Join(e.dir, rel) }
	write(t, at(".git/orso-staging/crashed-op/0"), string(pngBytes))
	entryTmp := at("src/content/blog/en/.welcome.md.99999-0.orso-tmp")
	write(t, entryTmp, "half")
	assetTmp := at("src/assets/blog/welcome/.photo.png.99999-1.orso-tmp")
	write(t, assetTmp, "half")
	keep := at("src/assets/blog/welcome/notes.orso-tmp.png")
	write(t, keep, "keep")
	trash := at("src/assets/blog/.old-post.99999-0.orso-trash")
	write(t, filepath.Join(trash, "nested/photo.png"), string(pngBytes))
	keepDir := at("src/assets/blog/kept.orso-trash")
	must(0, os.MkdirAll(keepDir, 0o755))
	opened := e.read("blog", "welcome")
	code, v := e.call("PUT", "/api/content/entry", e.put("welcome", dig(opened, "branch").(string), dig(opened, "hash"), obj("title", "Renamed title")))
	expect(t, code, v, 200)
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if asObj(v).Has("images") || !e.stagingEmpty() || exists(entryTmp) || exists(assetTmp) || !exists(keep) || exists(trash) || !exists(keepDir) {
		t.Fatal(toJSON(v, ""))
	}
}

// ---- Media library routes ----

func (e *env) uploadsLibrary() string {
	e.setMedia(obj("input", "public/uploads", "output", "/uploads"))
	lib := filepath.Join(e.dir, "public/uploads")
	must(0, os.MkdirAll(lib, 0o755))
	return lib
}

func (e *env) listMedia(library, query string) (int, any) {
	return e.call("GET", "/api/projects/site/media/"+library+"?"+query, nil)
}

func (e *env) uploadMedia(library, branch string, folder *string, files ...part) (int, any) {
	parts := []part{{name: "branch", data: []byte(branch)}}
	if folder != nil {
		parts = append(parts, part{name: "path", data: []byte(*folder)})
	}
	for _, f := range files {
		parts = append(parts, part{"file", f.filename, f.data})
	}
	return e.send("POST", "/api/projects/site/media/"+library, multipartType, multipartBody(nil, parts))
}

func (e *env) deleteMedia(library string, body any) (int, any) {
	return e.call("DELETE", "/api/projects/site/media/"+library, body)
}

func file(name string, data []byte) part { return part{"file", name, data} }

func fileNames(v any, key string) []string {
	out := []string{}
	for _, f := range arr(dig(v, key)) {
		out = append(out, dig(f, "name").(string))
	}
	return out
}

func (e *env) commitLibrary() {
	run(e.t, e.dir, "add", "public/uploads")
	run(e.t, e.dir, "commit", "-qm", "seed")
}

func TestMediaListPagesTheFilesInsideTheLibraryOnly(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	for _, n := range []string{"c.png", "a.png", "B b.png", ".hidden.png", "sub/d.png"} {
		write(t, filepath.Join(lib, n), string(pngBytes))
	}
	must(0, os.Symlink(filepath.Join(e.dir, "orso.yml"), filepath.Join(lib, "settings.png")))
	must(0, os.Symlink(filepath.Join(e.dir, "src"), filepath.Join(lib, "elsewhere")))
	code, v := e.listMedia("default", "page=1&perPage=2")
	expect(t, code, v, 200)
	if n := fileNames(v, "files"); !reflect.DeepEqual(n, []string{"B b.png", "a.png"}) {
		t.Fatal(n)
	}
	if toJSON(dig(v, "total"), "") != "3" || toJSON(dig(v, "page"), "") != "1" || toJSON(dig(v, "perPage"), "") != "2" ||
		dig(v, "input") != "public/uploads" || dig(v, "output") != "/uploads" {
		t.Fatal(toJSON(v, ""))
	}
	eqJSON(t, arr(dig(v, "files"))[0], fmt.Sprintf(`{"name":"B b.png","path":"B b.png","url":"/uploads/B%%20b.png","size":%d}`, len(pngBytes)))
	eqJSON(t, dig(v, "folders"), `[{"name":"sub","path":"sub"}]`)
	_, v = e.listMedia("default", "page=2&perPage=2")
	if n := fileNames(v, "files"); !reflect.DeepEqual(n, []string{"c.png"}) {
		t.Fatal(n)
	}
	code, v = e.listMedia("default", "path=sub")
	expect(t, code, v, 200)
	eqJSON(t, dig(v, "files"), fmt.Sprintf(`[{"name":"d.png","path":"sub/d.png","url":"/uploads/sub/d.png","size":%d}]`, len(pngBytes)))
	if dig(v, "path") != "sub" {
		t.Fatal(toJSON(v, ""))
	}
}

func TestMediaListHandlesPageNumbersPastTheEnd(t *testing.T) {
	e := imageEnv(t)
	write(t, filepath.Join(e.uploadsLibrary(), "a.png"), string(pngBytes))
	code, v := e.listMedia("default", "page=2147483647&perPage=200")
	expect(t, code, v, 200)
	if n := fileNames(v, "files"); len(n) != 0 {
		t.Fatal(n)
	}
	// Large enough to overflow (page-1)*perPage: refused, not a panic.
	code, v = e.listMedia("default", "page=4611686018427387904&perPage=200")
	expect(t, code, v, 400)
}

func TestMediaListRefusesPathsThatLeaveTheLibrary(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	must(0, os.Symlink(filepath.Join(e.dir, "src"), filepath.Join(lib, "elsewhere")))
	for _, p := range []string{"..", "../../src", "/etc", "sub/../..", "elsewhere", ".git"} {
		code, v := e.listMedia("default", "path="+p)
		if code != 403 || reason(v) != "unsafe_path" {
			t.Fatal(p, code, toJSON(v, ""))
		}
	}
}

func TestMediaListNeedsAConfiguredLibrary(t *testing.T) {
	e := imageEnv(t)
	code, v := e.listMedia("default", "")
	if code != 404 || reason(v) != "no_media_library" {
		t.Fatal(code, toJSON(v, ""))
	}
	e.uploadsLibrary()
	code, v = e.listMedia("docs", "")
	if code != 404 || reason(v) != "no_media_library" {
		t.Fatal(code, toJSON(v, ""))
	}
	must(0, os.Remove(filepath.Join(e.dir, "public/uploads")))
	code, v = e.listMedia("default", "")
	if code != 200 || toJSON(dig(v, "files"), "") != "[]" || toJSON(dig(v, "total"), "") != "0" {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestMediaUploadCommitsFilesUnderTheirOwnNamesOnTheChange(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	write(t, filepath.Join(lib, "team.png"), "existing")
	code, v := e.uploadMedia("default", e.branch(), nil, file("team.png", pngBytes), file("Cover Photo.png", pngBytes))
	expect(t, code, v, 200)
	if n := fileNames(v, "files"); !reflect.DeepEqual(n, []string{"team-2.png", "Cover Photo.png"}) || dig(arr(dig(v, "files"))[1], "url") != "/uploads/Cover%20Photo.png" {
		t.Fatal(toJSON(v, ""))
	}
	if e.file("public/uploads/team.png") != "existing" || e.file("public/uploads/team-2.png") != string(pngBytes) {
		t.Fatal("files")
	}
	if c := e.committedNames(); !reflect.DeepEqual(c, []string{"public/uploads/Cover Photo.png", "public/uploads/team-2.png"}) {
		t.Fatal(c)
	}
	code, v = e.uploadMedia("default", e.branch(), strp("sub"), file("x.png", pngBytes))
	if code != 200 || dig(arr(dig(v, "files"))[0], "path") != "sub/x.png" || !e.exists("public/uploads/sub/x.png") {
		t.Fatal(code, toJSON(v, ""))
	}
	if c := run(t, e.dir, "show", "--format=", "--name-only", "HEAD"); c != "public/uploads/sub/x.png" {
		t.Fatal(c)
	}
}

func TestMediaUploadRefusesNonImagesTraversalAndNoChange(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	before := e.head()
	code, v := e.uploadMedia("default", e.branch(), nil, file("a.png", pngBytes), file("x.png", svgBytes))
	if code != 400 || reason(v) != "unsupported_media" {
		t.Fatal(code, toJSON(v, ""))
	}
	must(0, os.Symlink(filepath.Join(e.dir, "src"), filepath.Join(lib, "elsewhere")))
	for _, f := range []string{"../../src", "elsewhere", ".git", "/tmp"} {
		code, v := e.uploadMedia("default", e.branch(), strp(f), file("a.png", pngBytes))
		if code != 403 || reason(v) != "unsafe_path" {
			t.Fatal(f, code, toJSON(v, ""))
		}
	}
	if e.exists("src/a.png") || e.exists("public/uploads/.git") {
		t.Fatal("wrote")
	}
	must(0, os.Remove(filepath.Join(lib, "elsewhere")))
	code, v = e.uploadMedia("default", "main", nil, file("a.png", pngBytes))
	if code != 409 || reason(v) != "branch_changed" {
		t.Fatal(code, toJSON(v, ""))
	}
	if len(must(os.ReadDir(lib))) != 0 || e.head() != before {
		t.Fatal("wrote")
	}
}

func TestMediaUploadKeepsOnlyTheFileNameOfWhatTheBrowserSends(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	code, v := e.uploadMedia("default", e.branch(), nil, file("../../src/evil.png", pngBytes), file("/etc/abs.png", pngBytes), file(".hidden.png", pngBytes))
	expect(t, code, v, 200)
	if n := fileNames(v, "files"); !reflect.DeepEqual(n, []string{"evil.png", "abs.png", "hidden.png"}) {
		t.Fatal(n)
	}
	var listed []string
	for _, f := range must(os.ReadDir(lib)) {
		listed = append(listed, f.Name())
	}
	if !reflect.DeepEqual(listed, []string{"abs.png", "evil.png", "hidden.png"}) || e.exists("src/evil.png") {
		t.Fatal(listed)
	}
}

func TestMediaDeleteRemovesAndCommitsALibraryFile(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	write(t, filepath.Join(lib, "a.png"), string(pngBytes))
	write(t, filepath.Join(lib, "b.png"), string(pngBytes))
	e.commitLibrary()
	before := e.head()
	code, v := e.deleteMedia("default", obj("branch", "main", "path", "a.png"))
	if code != 409 || reason(v) != "branch_changed" || !e.exists("public/uploads/a.png") || e.head() != before {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.deleteMedia("default", obj("branch", e.branch(), "path", "a.png"))
	expect(t, code, v, 200)
	eqJSON(t, v, `{"path":"a.png"}`)
	if e.exists("public/uploads/a.png") || !e.exists("public/uploads/b.png") {
		t.Fatal("files")
	}
	if s := run(t, e.dir, "show", "--format=", "--name-status", "HEAD"); s != "D\tpublic/uploads/a.png" {
		t.Fatal(s)
	}
	if s := run(t, e.dir, "status", "--porcelain", "public"); s != "" {
		t.Fatal(s)
	}
}

func TestMediaDeleteRefusesFilesHistoryCouldNotRestore(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	write(t, filepath.Join(lib, "kept.png"), string(pngBytes))
	e.commitLibrary()
	write(t, filepath.Join(lib, "loose.png"), string(pngBytes))
	write(t, filepath.Join(lib, "kept.png"), "edited")
	before := e.head()
	for _, p := range []string{"loose.png", "kept.png"} {
		code, v := e.deleteMedia("default", obj("branch", e.branch(), "path", p))
		if code != 409 || reason(v) != "uncommitted_media" {
			t.Fatal(p, code, toJSON(v, ""))
		}
	}
	if e.file("public/uploads/loose.png") != string(pngBytes) || e.file("public/uploads/kept.png") != "edited" || e.head() != before {
		t.Fatal("changed")
	}
}

func TestMediaDeleteReadsAFileNameLiterallyNotAsAPattern(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	write(t, filepath.Join(lib, "[ab].png"), string(pngBytes))
	write(t, filepath.Join(lib, "a.png"), string(pngBytes))
	e.commitLibrary()
	write(t, filepath.Join(lib, "a.png"), "edited")
	code, v := e.deleteMedia("default", obj("branch", e.branch(), "path", "[ab].png"))
	expect(t, code, v, 200)
	if e.exists("public/uploads/[ab].png") || e.file("public/uploads/a.png") != "edited" {
		t.Fatal("files")
	}
}

func TestMediaUploadRemovesWhatItWroteWhenTheCommitFails(t *testing.T) {
	e := imageEnv(t)
	e.uploadsLibrary()
	before := e.head()
	lock := filepath.Join(e.dir, ".git/index.lock")
	write(t, lock, "")
	code, v := e.uploadMedia("default", e.branch(), strp("new/deeper"), file("a.png", pngBytes))
	must(0, os.Remove(lock))
	if code < 500 || !strings.HasPrefix(errMsg(v), "cannot lock project index") || e.exists("public/uploads/new") || e.head() != before {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestMediaUploadNeverNamesAFileHidden(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	code, v := e.uploadMedia("default", e.branch(), nil, file(". .png", pngBytes), file(". .env.png", pngBytes))
	expect(t, code, v, 200)
	for _, n := range fileNames(v, "files") {
		if strings.HasPrefix(n, ".") || !e.exists(filepath.Join("public/uploads", n)) {
			t.Fatal(n)
		}
	}
	_ = lib
	if _, l := e.listMedia("default", ""); toJSON(dig(l, "total"), "") != "2" {
		t.Fatal(toJSON(l, ""))
	}
}

func TestMediaDeletePutsTheFileBackWhenTheCommitFails(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	write(t, filepath.Join(lib, "a.png"), string(pngBytes))
	e.commitLibrary()
	before := e.head()
	lock := filepath.Join(e.dir, ".git/index.lock")
	write(t, lock, "")
	code, v := e.deleteMedia("default", obj("branch", e.branch(), "path", "a.png"))
	must(0, os.Remove(lock))
	if code < 500 || !strings.HasPrefix(errMsg(v), "cannot lock project index") {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.file("public/uploads/a.png") != string(pngBytes) || !e.stagingEmpty() || e.head() != before {
		t.Fatal("not restored")
	}
}

func TestMediaWritesNeedAChange(t *testing.T) {
	e := imageEnv(t).asGitHub()
	run(t, e.dir, "checkout", "-q", "main")
	lib := e.uploadsLibrary()
	write(t, filepath.Join(lib, "a.png"), string(pngBytes))
	e.commitLibrary()
	before := e.head()
	code, v := e.uploadMedia("default", "main", nil, file("b.png", pngBytes))
	if code != 409 || dig(v, "error", "code") != "CHANGE_REQUIRED" {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.deleteMedia("default", obj("branch", "main", "path", "a.png"))
	if code != 409 || dig(v, "error", "code") != "CHANGE_REQUIRED" || e.exists("public/uploads/b.png") || e.head() != before {
		t.Fatal(code, toJSON(v, ""))
	}
}

// A local-only project (no repo) uploads and deletes on main itself; no draft is started.
func TestLocalProjectsWriteMediaOnMain(t *testing.T) {
	e := imageEnv(t)
	run(t, e.dir, "checkout", "-q", "main")
	e.uploadsLibrary()
	branches := run(t, e.dir, "branch", "--list", "content/*")
	code, v := e.uploadMedia("default", "main", nil, file("a.png", pngBytes))
	if code != 200 || run(t, e.dir, "ls-tree", "-r", "--name-only", "main", "public/uploads") != "public/uploads/a.png" {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.deleteMedia("default", obj("branch", "main", "path", "a.png"))
	if code != 200 || run(t, e.dir, "ls-tree", "-r", "--name-only", "main", "public/uploads") != "" {
		t.Fatal(code, toJSON(v, ""))
	}
	if e.branch() != "main" || run(t, e.dir, "branch", "--list", "content/*") != branches {
		t.Fatal("left main")
	}
}

func TestMediaWritesRefuseAnotherLibrary(t *testing.T) {
	e := imageEnv(t)
	e.uploadsLibrary()
	code, v := e.deleteMedia("docs", obj("branch", e.branch(), "path", "a.png"))
	if code != 404 || reason(v) != "no_media_library" {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestMediaNamedLibraryAcceptsAllowedTypesAndKeepsNames(t *testing.T) {
	e := imageEnv(t)
	e.setMedia(js(`[{"name":"images","input":"public/images","output":"/images","categories":["image"],"rename":"safe"},
		{"name":"docs","input":"public/docs","output":"/docs","categories":["document"],"rename":false}]`))
	must(0, os.MkdirAll(filepath.Join(e.dir, "public/docs"), 0o755))
	must(0, os.MkdirAll(filepath.Join(e.dir, "public/images"), 0o755))
	m := arr(dig(e.catalog(), "media"))
	if len(m) != 2 || dig(m[0], "name") != "images" || dig(m[1], "name") != "docs" {
		t.Fatal(toJSON(m, ""))
	}
	code, v := e.uploadMedia("docs", e.branch(), nil, file("Launch Deck.pdf", pdfBytes))
	if code != 200 || !reflect.DeepEqual(fileNames(v, "files"), []string{"Launch Deck.pdf"}) || e.file("public/docs/Launch Deck.pdf") != string(pdfBytes) {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.uploadMedia("images", e.branch(), nil, file("Launch Deck.png", pngBytes))
	if code != 200 || !reflect.DeepEqual(fileNames(v, "files"), []string{"launch-deck.png"}) || !e.exists("public/images/launch-deck.png") || e.exists("public/images/Launch Deck.png") {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.uploadMedia("docs", e.branch(), nil, file("photo.png", pngBytes))
	if code != 400 || reason(v) != "unsupported_media" || e.exists("public/docs/photo.png") {
		t.Fatal(code, toJSON(v, ""))
	}
	code, v = e.uploadMedia("docs", e.branch(), nil, file("lie.pdf", []byte("not a pdf")))
	if code != 400 || reason(v) != "unsupported_media" || e.exists("public/docs/lie.pdf") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestMediaDeleteNeedsAConfiguredLibrary(t *testing.T) {
	e := imageEnv(t)
	code, v := e.deleteMedia("default", obj("branch", e.branch(), "path", "a.png"))
	if code != 404 || reason(v) != "no_media_library" {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestMediaDeleteRefusesAnythingOutsideTheLibrary(t *testing.T) {
	e := imageEnv(t)
	lib := e.uploadsLibrary()
	must(0, os.Mkdir(filepath.Join(lib, "sub"), 0o755))
	must(0, os.Symlink(filepath.Join(e.dir, "orso.yml"), filepath.Join(lib, "settings.png")))
	must(0, os.Symlink(filepath.Join(e.dir, "src/content/blog/en"), filepath.Join(lib, "elsewhere")))
	before := e.head()
	write(t, filepath.Join(lib, ".hidden.png"), string(pngBytes))
	write(t, filepath.Join(lib, "a.png"), string(pngBytes))
	for _, p := range []string{"../../orso.yml", "/etc/hosts", "settings.png", "sub", "", ".hidden.png", "sub/../a.png", "elsewhere/welcome.md"} {
		code, v := e.deleteMedia("default", obj("branch", e.branch(), "path", p))
		if code != 403 || reason(v) != "unsafe_path" {
			t.Fatalf("%q: %d %s", p, code, toJSON(v, ""))
		}
	}
	code, v := e.deleteMedia("default", obj("branch", e.branch(), "path", "gone.png"))
	if code != 404 || dig(v, "error", "code") != "ENOENT" {
		t.Fatal(code, toJSON(v, ""))
	}
	for _, p := range []string{"public/uploads/.hidden.png", blogWelcome, "public/uploads/a.png", "orso.yml", "public/uploads/settings.png"} {
		if !e.exists(p) {
			t.Fatal(p)
		}
	}
	if e.head() != before {
		t.Fatal("HEAD moved")
	}
}
