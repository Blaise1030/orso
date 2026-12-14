package github

// Port of src/github/cache.rs: a small cache for GitHub REST GETs made with a token.
//
//   - A response younger than the TTL is reused without a request.
//   - An older one is revalidated with If-None-Match / If-Modified-Since; GitHub answers 304
//     without counting it against the rate limit, and the stored body is reused.
//   - Concurrent identical GETs share one request: the second waits for the first, then finds
//     its fresh entry.
//   - Writes drop every entry for the repository they touched.
//
// Entries are keyed by a hash of the token plus the full URL, so two accounts never see each
// other's responses. Only 2xx bodies are stored, at most cacheCapacity of them (LRU evicted).

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"time"
)

// CacheTTL is how long a response is reused without asking GitHub at all.
const CacheTTL = 15 * time.Second

// cacheCapacity is the most responses kept at once.
const cacheCapacity = 500

type cacheEntry struct {
	url, etag, lastModified string
	body                    []byte
	fetched                 time.Time
	used                    uint64
}

type lookupKind int

const (
	miss lookupKind = iota
	fresh
	stale
)

// lookupResult: fresh carries the body; stale carries the validators (either may be "").
type lookupResult struct {
	kind               lookupKind
	body               []byte
	etag, lastModified string
}

type flightLock struct {
	mu      sync.Mutex
	waiting int
}

type getCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]*cacheEntry
	clock   uint64

	fmu     sync.Mutex
	flights map[string]*flightLock
}

func newGetCache(ttl time.Duration) *getCache {
	return &getCache{ttl: ttl, entries: map[string]*cacheEntry{}, flights: map[string]*flightLock{}}
}

// cacheKey is the key for url fetched with token; the token itself is not kept.
func cacheKey(token, url string) string {
	h := sha256.Sum256([]byte(token))
	return fmt.Sprintf("%x %s", h[:8], url)
}

func (c *getCache) setTTL(ttl time.Duration) {
	c.mu.Lock()
	c.ttl = ttl
	c.mu.Unlock()
}

// flight waits until no other GET for key is in flight, then claims it; call the returned
// func to land it.
func (c *getCache) flight(key string) func() {
	c.fmu.Lock()
	f := c.flights[key]
	if f == nil {
		f = &flightLock{}
		c.flights[key] = f
	}
	f.waiting++
	c.fmu.Unlock()
	f.mu.Lock()
	return func() {
		f.mu.Unlock()
		c.fmu.Lock()
		if f.waiting--; f.waiting == 0 {
			delete(c.flights, key)
		}
		c.fmu.Unlock()
	}
}

func (c *getCache) lookup(key string) lookupResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clock++
	e := c.entries[key]
	if e == nil {
		return lookupResult{kind: miss}
	}
	e.used = c.clock
	if time.Since(e.fetched) < c.ttl {
		return lookupResult{kind: fresh, body: e.body}
	}
	return lookupResult{kind: stale, etag: e.etag, lastModified: e.lastModified}
}

// revalidated: GitHub said the stored body is still current; reuse it and restart its TTL.
func (c *getCache) revalidated(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clock++
	e := c.entries[key]
	if e == nil {
		return nil, false
	}
	e.fetched = time.Now()
	e.used = c.clock
	return e.body, true
}

// store keeps a 2xx body for url under key.
func (c *getCache) store(key, url string, body []byte, etag, lastModified string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clock++
	c.entries[key] = &cacheEntry{url: url, body: body, etag: etag, lastModified: lastModified, fetched: time.Now(), used: c.clock}
	for len(c.entries) > cacheCapacity {
		oldest, min := "", ^uint64(0)
		for k, e := range c.entries {
			if e.used < min {
				oldest, min = k, e.used
			}
		}
		delete(c.entries, oldest)
	}
}

// invalidate drops every entry whose URL is prefix or lies under prefix/ (or prefix?).
func (c *getCache) invalidate(prefix string) {
	prefix = strings.TrimRight(prefix, "/")
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if e.url == prefix || strings.HasPrefix(e.url, prefix+"/") || strings.HasPrefix(e.url, prefix+"?") {
			delete(c.entries, k)
		}
	}
}

func (c *getCache) clear() {
	c.mu.Lock()
	c.entries = map[string]*cacheEntry{}
	c.mu.Unlock()
}

func (c *getCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// repoPrefix is the /repos/{owner}/{name} part of an API path, if it names one.
func repoPrefix(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, "/repos/")
	if !ok {
		return "", false
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	name, _, _ := strings.Cut(parts[1], "?")
	return path[:len("/repos/")+len(parts[0])+1+len(name)], true
}
