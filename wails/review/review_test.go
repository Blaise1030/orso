package review

// Ports of the src/review/mod.rs and src/review/shots.rs unit tests (plus image_type.rs's).

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, s string) {
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture: a clone on main rooted at site/, plus a bare origin holding refs/pull/7/head (edits
// site/a.md, adds binary site/logo.png and outside.txt); origin's main then gains a commit the
// clone is behind.
func fixture(t *testing.T) (string, string) {
	tmp := t.TempDir()
	origin, work := filepath.Join(tmp, "origin.git"), filepath.Join(tmp, "work")
	os.MkdirAll(origin, 0o755)
	git(t, origin, "init", "--bare", "-b", "main")
	os.MkdirAll(filepath.Join(work, "site"), 0o755)
	git(t, work, "init", "-b", "main")
	git(t, work, "remote", "add", "origin", origin)
	write(t, filepath.Join(work, "orso.json"), `{"root":"site"}`)
	write(t, filepath.Join(work, "site/a.md"), "one\n")
	write(t, filepath.Join(work, "site/astro.config.mjs"), "export default {};\n")
	git(t, work, "add", ".")
	git(t, work, "commit", "-m", "base")
	git(t, work, "push", "origin", "main")

	git(t, work, "checkout", "-b", "pr")
	write(t, filepath.Join(work, "site/a.md"), "one\ntwo\n")
	write(t, filepath.Join(work, "site/logo.png"), string([]byte{0, 1, 2, 3, 0, 255}))
	write(t, filepath.Join(work, "outside.txt"), "pr outside\n")
	git(t, work, "add", ".")
	git(t, work, "commit", "-m", "pr")
	sha := git(t, work, "rev-parse", "HEAD")
	git(t, work, "push", "origin", "pr:refs/pull/7/head")

	git(t, work, "checkout", "main")
	git(t, work, "branch", "-D", "pr")
	write(t, filepath.Join(work, "unrelated.txt"), "later\n")
	write(t, filepath.Join(work, "site/b.md"), "later site\n")
	git(t, work, "add", ".")
	git(t, work, "commit", "-m", "unrelated")
	git(t, work, "push", "origin", "main")
	git(t, work, "reset", "--hard", "HEAD~1")
	return work, sha
}

func refs(t *testing.T, dir, pattern string) string {
	return git(t, dir, "for-each-ref", "--format=%(refname)", pattern)
}

func TestFetchHeadStoresRefWithoutTouchingCheckout(t *testing.T) {
	work, sha := fixture(t)
	heads, status, branch := refs(t, work, "refs/heads/"), git(t, work, "status", "--porcelain"), git(t, work, "branch", "--show-current")
	got, err := FetchHead(work, 7, nil)
	if err != nil || got != sha || refs(t, work, "refs/orso/review/") != "refs/orso/review/7" ||
		git(t, work, "status", "--porcelain") != status || git(t, work, "branch", "--show-current") != branch ||
		refs(t, work, "refs/heads/") != heads {
		t.Fatal(got, err)
	}
}

func TestDiffIsHeadAgainstMergeBaseScopedToSiteRoot(t *testing.T) {
	work, _ := fixture(t)
	sha, err := FetchHead(work, 7, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Diff(work, sha, "site/") // settings.SitePrefix for this fixture
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"site/a.md", "+two", "Binary files", "site/logo.png"} {
		if !strings.Contains(out, want) {
			t.Error(want, out)
		}
	}
	for _, not := range []string{"unrelated.txt", "site/b.md", "outside.txt"} {
		if strings.Contains(out, not) {
			t.Error(not, out)
		}
	}
}

func TestFetchHeadOfMissingPRIsNoLongerWaiting(t *testing.T) {
	work, _ := fixture(t)
	for _, env := range [][]string{nil, {"LC_ALL=fr_FR.UTF-8", "LANG=fr_FR.UTF-8"}} {
		_, err := FetchHead(work, 99, env)
		var e *platform.Error
		if !errors.As(err, &e) || e.Message != "This change is no longer waiting" || e.Code != "ENOENT" {
			t.Fatal(env, err)
		}
	}
}

func TestFetchEnvForcesTheCLocale(t *testing.T) {
	if got := untranslated([]string{"LC_ALL=de_DE.UTF-8", "GIT_ASKPASS=x"}); !reflect.DeepEqual(got, []string{"GIT_ASKPASS=x", "LC_ALL=C"}) {
		t.Fatal(got)
	}
}

func TestFetchWithoutReachableOriginIsNotReportedAsGone(t *testing.T) {
	work, _ := fixture(t)
	git(t, work, "remote", "set-url", "origin", "/nonexistent/origin.git")
	_, err := FetchHead(work, 7, nil)
	if err == nil || err.Error() == gone || !strings.Contains(err.Error(), "fetch") {
		t.Fatal(err)
	}
}

func TestPruneRefsDropsClosedReviews(t *testing.T) {
	work, sha := fixture(t)
	git(t, work, "update-ref", "refs/orso/review/7", sha)
	git(t, work, "update-ref", "refs/orso/review/8", sha)
	PruneRefs(work, []uint64{8})
	if got := refs(t, work, "refs/orso/review/"); got != "refs/orso/review/8" {
		t.Fatal(got)
	}
}

// --- shots ---

func png() []byte { return append(append([]byte{}, pngMagic...), "rest"...) }

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func ptr(s string) *string { return &s }

func item(img []byte, mime, note string) ShotItemIn {
	it := ShotItemIn{Note: note, Path: "/pricing", Side: SideChange, Viewport: "desktop"}
	if img != nil {
		it.ImageBase64, it.Mime = ptr(b64(img)), ptr(mime)
	}
	return it
}

func req(event, body string, items ...ShotItemIn) ShotReviewIn {
	return ShotReviewIn{Event: event, Body: body, HeadSha: "h", Items: items}
}

func msg(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestImageTypesComeFromTheBytes(t *testing.T) {
	if ImageMime(png()) != "image/png" || ImageMime([]byte{0xFF, 0xD8, 0xFF, 0}) != "image/jpeg" ||
		ImageMime([]byte("GIF89a..")) != "image/gif" || ImageMime([]byte("RIFF\x00\x00\x00\x00WEBPVP8 ")) != "image/webp" ||
		ImageMime([]byte("<svg onload=alert(1)>")) != "" {
		t.Fatal()
	}
}

func TestAcceptsPngJpegAndNotesWithoutImages(t *testing.T) {
	items, err := Validate(req(EventComment, "", item(png(), "image/png", "Hero is cut off"),
		item([]byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2}, "image/jpeg", ""), item(nil, "", "No shot, just a note")))
	if err != nil || items[0].Image.Ext != "png" || items[1].Image.Ext != "jpg" || items[2].Image != nil {
		t.Fatal(items, err)
	}
}

func TestRefusesBadRequests(t *testing.T) {
	bad := func(r ShotReviewIn) string { _, err := Validate(r); return msg(err) }
	var many []ShotItemIn
	for range 11 {
		many = append(many, item(nil, "", "x"))
	}
	huge := png()
	huge = append(huge, make([]byte, MaxImageBytes+1-len(huge))...)
	for _, c := range []struct {
		r    ShotReviewIn
		want string
	}{
		{req(EventComment, ""), "Nothing to send"},
		{req(EventRequestChanges, " ", item(nil, "", "x")), "needs changing"},
		{req(EventComment, "", many...), "at most 10"},
		{req(EventComment, "", item([]byte("GIF89a...."), "image/png", "x")), "isn't the image type"},
		{req(EventComment, "", item(png(), "image/gif", "x")), "PNG or JPEG"},
		{req(EventComment, "", item(huge, "image/png", "x")), "larger than 2 MB"},
		{req(EventComment, "", item(nil, "", "  ")), "neither"},
	} {
		if got := bad(c.r); !strings.Contains(got, c.want) {
			t.Errorf("%q: %q", c.want, got)
		}
	}
}

func TestAssetPathsAreDatedAndUnique(t *testing.T) {
	if got := AssetPath("shots", 83, 1_795_089_600, "abc", "png"); got != "shots/83/2026-11-19/abc.png" {
		t.Fatal(got)
	}
	if got := AssetPath("uploads", 1, 0, "x", "jpg"); got != "uploads/1/1970-01-01/x.jpg" {
		t.Fatal(got)
	}
	a, b := NewID(), NewID()
	if a == b || len(a) != 36 || a[14:15] != "4" {
		t.Fatal(a, b)
	}
}

func TestMarkdownNumbersEachItemWithItsPageAndImage(t *testing.T) {
	items := []ShotItem{
		{Note: "Hero is cut off\nOn mobile too", Path: "/pricing", Side: SideChange, Viewport: "mobile 390px", Image: &Image{png(), "png"}},
		{Note: "Old copy here", Path: "/", Side: SideLive, Viewport: "desktop"},
	}
	md := ReviewMarkdown("Two things.", items, []*string{ptr("https://github.com/o/r/blob/c1/shots/a.png?raw=true"), nil})
	want := "Two things.\n\n### 1. Hero is cut off\n\nHero is cut off\nOn mobile too\n\n" +
		"Page: `/pricing` (change, mobile 390px)\n\n" +
		"![screenshot](https://github.com/o/r/blob/c1/shots/a.png?raw=true)\n\n" +
		"### 2. Old copy here\n\nOld copy here\n\nPage: `/` (live, desktop)"
	if md != want {
		t.Fatalf("%q", md)
	}
}

func TestOnlyOrsoAssetPathsAndShasAreServed(t *testing.T) {
	id := "0f8fad5b-d9cb-469f-a165-70867728950e"
	if !IsAssetPath("shots/83/2026-11-19/"+id+".png") || !IsAssetPath("uploads/7/2026-01-02/"+id+".webp") {
		t.Fatal()
	}
	for _, bad := range []string{
		"site/83/2026-11-19/" + id + ".png", "shots/../2026-11-19/" + id + ".png", "shots/83/2026-11-19/" + id + ".svg",
		"shots/83/26-11-19/" + id + ".png", "shots/83/2026-11-19/x.png", "shots/83/2026-11-19/" + id + ".png/extra",
		".github/workflows/x.yml",
	} {
		if IsAssetPath(bad) {
			t.Error(bad)
		}
	}
	if !IsSha("abc1234") || IsSha("main") || IsSha("abc") {
		t.Fatal()
	}
}

func TestCommentImagesAllowGifAndWebpUpTo5MBAndTen(t *testing.T) {
	up := func(b []byte, m string) UploadIn { return UploadIn{b64(b), m, "x"} }
	ok, err := ValidateUploads([]UploadIn{up(png(), "image/png"), up([]byte("GIF89a...."), "image/gif"), up([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "image/webp")})
	if err != nil || ok[0].Ext != "png" || ok[1].Ext != "gif" || ok[2].Ext != "webp" {
		t.Fatal(ok, err)
	}
	e := func(_ []Image, err error) string { return msg(err) }
	big := png()
	big = append(big, make([]byte, MaxUploadBytes+1-len(big))...)
	var many []UploadIn
	for range 11 {
		many = append(many, up(png(), "image/png"))
	}
	for want, got := range map[string]string{
		"PNG, JPEG, GIF or WebP": e(ValidateUploads([]UploadIn{up([]byte("<svg/>"), "image/svg+xml")})),
		"isn't the image type":   e(ValidateUploads([]UploadIn{up([]byte("GIF89a"), "image/png")})),
		"larger than 5 MB":       e(ValidateUploads([]UploadIn{up(big, "image/png")})),
		"at most 10":             e(ValidateUploads(many)),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q: %q", want, got)
		}
	}
}

func TestCommentMarkdownAppendsEachImage(t *testing.T) {
	urls := []string{"https://u/1", "https://u/2"}
	if got := CommentMarkdown(" Look ", urls); got != "Look\n\n![image](https://u/1)\n\n![image](https://u/2)" {
		t.Fatal(got)
	}
	if got := CommentMarkdown("", urls[:1]); got != "![image](https://u/1)" {
		t.Fatal(got)
	}
}

func TestAreasAreCheckedAndRounded(t *testing.T) {
	with := func(x, y, w, h float64) ([]ShotItem, error) {
		i := item(nil, "", "x")
		i.Area = &AreaIn{x, y, w, h}
		return Validate(req(EventComment, "", i))
	}
	ok, err := with(10.4, 2400.6, 200, 99.5)
	if err != nil || *ok[0].Area != (Area{10, 2401, 200, 100}) {
		t.Fatal(ok, err)
	}
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range [][4]float64{{nan, 0, 10, 10}, {-1, 0, 10, 10}, {0, 0, 0, 10}, {0, 1e9, 10, 10}, {0, 0, inf, 10}} {
		if _, err := with(c[0], c[1], c[2], c[3]); !strings.Contains(msg(err), "area") {
			t.Error(c, err)
		}
	}
}

func TestMarkdownKeepsEachAreaInAHiddenPin(t *testing.T) {
	items := []ShotItem{{Note: "Hero", Path: "/a-->b<script>", Side: SideLive, Viewport: "mobile 390px", Area: &Area{1, 2, 3, 4}}}
	var line string
	for _, l := range strings.Split(ReviewMarkdown("", items, []*string{nil}), "\n") {
		if strings.HasPrefix(l, "<!-- orso:pin ") {
			line = l
		}
	}
	if !strings.HasSuffix(line, " -->") {
		t.Fatal(line)
	}
	j := line[len("<!-- orso:pin ") : len(line)-len(" -->")]
	if strings.ContainsAny(j, "<>") {
		t.Fatal(j)
	}
	var pin map[string]any
	if err := json.Unmarshal([]byte(j), &pin); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"n": 1.0, "path": "/a-->b<script>", "side": "live", "viewport": "mobile 390px", "x": 1.0, "y": 2.0, "w": 3.0, "h": 4.0}
	if !reflect.DeepEqual(pin, want) || !strings.HasPrefix(j, `{"n":1,"path":`) {
		t.Fatal(j)
	}
	items[0].Area = nil
	if strings.Contains(ReviewMarkdown("", items, []*string{nil}), "orso:pin") {
		t.Fatal("pin without area")
	}
}

func TestPathsAreOneLineAndRooted(t *testing.T) {
	if cleanPath("pricing") != "/pricing" || cleanPath("/a`b\n/c") != "/ab /c" {
		t.Fatal(cleanPath("/a`b\n/c"))
	}
}

func TestPreviewStatePrefersADeploymentThenTheDeployCheck(t *testing.T) {
	if previewState(ptr("https://x"), "failed") != "ready" || previewState(nil, "building") != "deploying" ||
		previewState(nil, "failed") != "failed" || previewState(nil, "live") != "none" || previewState(nil, "unknown") != "none" ||
		previewState(nil, "not_set_up") != "none" {
		t.Fatal()
	}
}
