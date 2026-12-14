package github

// Ports of the src/github/cache.rs unit tests.

import (
	"fmt"
	"strings"
	"testing"
)

func TestFreshThenStaleThenRevalidated(t *testing.T) {
	c := newGetCache(CacheTTL)
	k := cacheKey("t", "u")
	if c.lookup(k).kind != miss {
		t.Fatal("want miss")
	}
	c.store(k, "u", []byte("a"), `"e1"`, "")
	if l := c.lookup(k); l.kind != fresh || string(l.body) != "a" {
		t.Fatalf("want fresh a: %+v", l)
	}
	c.setTTL(0)
	if l := c.lookup(k); l.kind != stale || l.etag != `"e1"` {
		t.Fatalf("want stale e1: %+v", l)
	}
	if b, ok := c.revalidated(k); !ok || string(b) != "a" {
		t.Fatal("revalidated")
	}
}

func TestKeysDifferByTokenAndHideIt(t *testing.T) {
	a, b := cacheKey("tok-a", "https://api/x"), cacheKey("tok-b", "https://api/x")
	if a == b || strings.Contains(a, "tok-a") {
		t.Fatal(a, b)
	}
}

func TestEvictsTheLeastRecentlyUsedPastCapacity(t *testing.T) {
	c := newGetCache(CacheTTL)
	for n := range cacheCapacity {
		c.store(fmt.Sprintf("k%d", n), "u", []byte("x"), "", "")
	}
	// Touch k0 so k1 is now the oldest.
	if c.lookup("k0").kind != fresh {
		t.Fatal("k0")
	}
	c.store("new", "u", []byte("x"), "", "")
	if c.len() != cacheCapacity || c.lookup("k0").kind != fresh || c.lookup("k1").kind != miss {
		t.Fatal("eviction order")
	}
}

func TestInvalidatesARepositoryAndNothingElse(t *testing.T) {
	c := newGetCache(CacheTTL)
	api := "https://api.github.com"
	for k, u := range map[string]string{
		"a": api + "/repos/o/site/pulls?state=open&page=1",
		"b": api + "/repos/o/site/issues/3/comments",
		"c": api + "/repos/o/site",
		"d": api + "/repos/o/site-two/pulls",
		"e": api + "/user",
	} {
		c.store(k, u, []byte("x"), "", "")
	}
	c.invalidate(api + "/repos/o/site")
	for k, want := range map[string]lookupKind{"a": miss, "b": miss, "c": miss, "d": fresh, "e": fresh} {
		if got := c.lookup(k).kind; got != want {
			t.Errorf("%s: got %v want %v", k, got, want)
		}
	}
}

func TestRepoPrefixOfPaths(t *testing.T) {
	for path, want := range map[string]string{"/repos/o/n/pulls/3": "/repos/o/n", "/repos/o/n": "/repos/o/n", "/repos/o/n?x=1": "/repos/o/n", "/user": "", "/repos/o": ""} {
		if got, _ := repoPrefix(path); got != want {
			t.Errorf("%s: %q want %q", path, got, want)
		}
	}
}
