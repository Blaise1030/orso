package content

// Port of the read-side tests in src/content/shape.rs.

import "testing"

func TestGlobstarNeedsSubfoldersAndFlatGlobsStay(t *testing.T) {
	for _, c := range []struct {
		kind, pattern string
		sub, want     bool
	}{
		{"markdown", "*.md", false, true},
		{"markdown", "**/*.md", false, false},
		{"markdown", "**/*.md", true, true},
		{"code", "*.ts", false, true},
		{"datagrid", "*.csv", false, true},
		{"json", "site.json", false, true},
		{"markdown", "*.json", false, false},
	} {
		if patternOK(c.kind, c.pattern, c.sub) != c.want {
			t.Fatalf("%+v", c)
		}
	}
}

func TestListingSkipsExcludedAndNestedUntilAsked(t *testing.T) {
	if !listed("hello.md", "*.md", false, nil) || listed("guides/hello.md", "*.md", false, nil) ||
		!listed("guides/hello.md", "*.md", true, nil) || listed("README.md", "*.md", false, []string{"README.md"}) {
		t.Fatal("listed")
	}
	if idOf("guides/hello.md") != "guides/hello" {
		t.Fatal(idOf("guides/hello.md"))
	}
}

func TestFrontmatterDelimitersAndCSVParse(t *testing.T) {
	fields, body := parseDocument("markdown", nil, &delimiters{"+++", "+++"}, "+++\ntitle: Hi\n+++\nBody\n")
	if dig(fields, "title") != "Hi" || body != "Body\n" {
		t.Fatal(wire(fields), body)
	}
	rows, _ := parseDocument("datagrid", nil, nil, "title,note\nHello,\"a, b\"\n")
	if dig(asArrIdx(rows, 0), "title") != "Hello" || dig(asArrIdx(rows, 0), "note") != "a, b" {
		t.Fatal(wire(rows))
	}
}
