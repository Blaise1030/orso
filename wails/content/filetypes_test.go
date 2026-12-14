package content

// Port of the #[cfg(test)] tests in src/content/file_types.rs and preview_path.rs.

import (
	"reflect"
	"testing"
	"time"
)

func boolp(b bool) *bool { return &b }

func TestCategoriesExpandToThePagesCmsExtensionTable(t *testing.T) {
	image := categoryExtensions("image")
	if !contains(image, "png") || !contains(image, "webp") {
		t.Fatal(image)
	}
	doc := must(extensionsForCategories([]string{"document"}))
	if !contains(doc, "pdf") || !contains(doc, "docx") {
		t.Fatal(doc)
	}
	mixed := must(extensionsForCategories([]string{"image", "document"}))
	if !contains(mixed, "png") || !contains(mixed, "pdf") {
		t.Fatal(mixed)
	}
	if _, err := extensionsForCategories([]string{"nope"}); err == nil {
		t.Fatal("nope accepted")
	}
}

func TestExtensionsOverrideCategories(t *testing.T) {
	allowed := must(allowedExtensions([]string{"image"}, []string{"pdf", "PDF"}))
	if !reflect.DeepEqual(allowed, []string{"pdf"}) || !extensionAllowed("a.PDF", allowed) || extensionAllowed("a.png", allowed) {
		t.Fatal(allowed)
	}
}

func TestWithoutCategoriesOrExtensionsOnlyImagesAreAllowed(t *testing.T) {
	allowed := must(allowedExtensions(nil, nil))
	if !extensionAllowed("a.png", allowed) || extensionAllowed("a.pdf", allowed) {
		t.Fatal(allowed)
	}
}

func TestRenameModesKeepSafeAndRandom(t *testing.T) {
	if got := renameFilename("Launch Deck.pdf", renameKeep, "id"); got != "Launch Deck.pdf" {
		t.Fatal(got)
	}
	if got := renameFilename("Launch Deck.pdf", renameSafe, "id"); got != "launch-deck.pdf" {
		t.Fatal(got)
	}
	a := renameFilename("Launch Deck.pdf", renameRandom, "seed-a")
	b := renameFilename("Launch Deck.pdf", renameRandom, "seed-a")
	c := renameFilename("Launch Deck.pdf", renameRandom, "seed-b")
	if a != b || a == c || len(a) != 24+4 || a[24:] != ".pdf" {
		t.Fatal(a, b, c)
	}
}

func TestDaemonRefusesDisallowedTypesByExtensionAndBytes(t *testing.T) {
	pdfOnly := []string{"pdf"}
	if err := refuseDisallowed("ok.pdf", []byte("%PDF-1.4\n%"), pdfOnly); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string]string{"no.png": "\x89PNG\r\n\x1a\n", "lie.pdf": "not a pdf"} {
		if e := apiErr(t, refuseDisallowed(name, []byte(b), pdfOnly)); e.Reason != "unsupported_media" {
			t.Fatal(name, e)
		}
	}
}

func TestFillsSlugAndFields(t *testing.T) {
	got, err := previewLink("/blog/{category}/{slug}/", "welcome", strp("title"), obj("category", "news"), time.Unix(0, 0))
	if err != nil || got != "/blog/news/welcome/" {
		t.Fatal(got, err)
	}
}

func TestRejectsUnsafePaths(t *testing.T) {
	if _, err := previewLink("/../etc", "a", nil, NewObj(), time.Unix(0, 0)); err == nil {
		t.Fatal("accepted")
	}
}
