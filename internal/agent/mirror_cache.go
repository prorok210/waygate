package agent

import (
	"container/list"
	"crypto/sha256"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/sub"
)

const (
	// HeaderMirrorCache reports mirror cache diagnostic status when serving a cached stale response.
	HeaderMirrorCache = "X-Waygate-Mirror-Cache"
	// MirrorCacheStatusStale indicates the response was served from MirrorServer's bounded stale-if-error cache.
	MirrorCacheStatusStale = "STALE"

	// DefaultMirrorCacheStaleTTL is the maximum age of a cached subscription snapshot served on upstream outage.
	DefaultMirrorCacheStaleTTL = 24 * time.Hour
	// DefaultMirrorCacheMaxEntries caps the number of cached (mirror_id, token_hash, format) snapshots.
	DefaultMirrorCacheMaxEntries = 1024
	// DefaultMirrorCacheMaxBytes caps total in-memory bytes retained across all cached responses.
	DefaultMirrorCacheMaxBytes int64 = 16 << 20 // 16 MiB
	// DefaultMirrorCacheMaxEntryBytes caps the size of any single cached subscription response.
	DefaultMirrorCacheMaxEntryBytes int64 = 512 << 10 // 512 KiB

	// MinMirrorCacheStaleTTL and MaxMirrorCacheStaleTTL bound configurable stale TTLs.
	MinMirrorCacheStaleTTL = time.Second
	MaxMirrorCacheStaleTTL = 7 * 24 * time.Hour
	// MaxMirrorCacheMaxEntries bounds the configurable LRU entry count.
	MaxMirrorCacheMaxEntries = 65536
	// MinMirrorCacheMaxBytes and MaxMirrorCacheMaxBytes bound the configurable cache byte budget.
	MinMirrorCacheMaxBytes int64 = 1 << 10   // 1 KiB
	MaxMirrorCacheMaxBytes int64 = 128 << 20 // 128 MiB
)

// MirrorStaleCacheConfig configures the bounded in-memory stale-if-error cache in MirrorServer.
type MirrorStaleCacheConfig struct {
	Enabled       bool
	StaleTTL      time.Duration
	MaxEntries    int
	MaxBytes      int64
	MaxEntryBytes int64
}

// MirrorStaleCacheStats reports current cache occupancy and limits without exposing subscription tokens.
type MirrorStaleCacheStats struct {
	Enabled    bool
	Entries    int
	Bytes      int64
	MaxEntries int
	MaxBytes   int64
}

// DefaultMirrorStaleCacheConfig returns the default bounded stale-if-error cache settings.
func DefaultMirrorStaleCacheConfig() MirrorStaleCacheConfig {
	return MirrorStaleCacheConfig{
		Enabled:       true,
		StaleTTL:      DefaultMirrorCacheStaleTTL,
		MaxEntries:    DefaultMirrorCacheMaxEntries,
		MaxBytes:      DefaultMirrorCacheMaxBytes,
		MaxEntryBytes: DefaultMirrorCacheMaxEntryBytes,
	}
}

func normalizeMirrorStaleCacheConfig(cfg *MirrorStaleCacheConfig) MirrorStaleCacheConfig {
	if cfg == nil {
		return DefaultMirrorStaleCacheConfig()
	}
	if !cfg.Enabled {
		return MirrorStaleCacheConfig{Enabled: false}
	}
	out := *cfg
	if out.StaleTTL <= 0 {
		out.StaleTTL = DefaultMirrorCacheStaleTTL
	}
	if out.StaleTTL > MaxMirrorCacheStaleTTL {
		out.StaleTTL = MaxMirrorCacheStaleTTL
	}
	if out.MaxEntries <= 0 {
		out.MaxEntries = DefaultMirrorCacheMaxEntries
	}
	if out.MaxEntries > MaxMirrorCacheMaxEntries {
		out.MaxEntries = MaxMirrorCacheMaxEntries
	}
	if out.MaxBytes <= 0 {
		out.MaxBytes = DefaultMirrorCacheMaxBytes
	}
	if out.MaxBytes > MaxMirrorCacheMaxBytes {
		out.MaxBytes = MaxMirrorCacheMaxBytes
	}
	if out.MaxEntryBytes <= 0 {
		out.MaxEntryBytes = DefaultMirrorCacheMaxEntryBytes
	}
	if out.MaxEntryBytes > out.MaxBytes {
		out.MaxEntryBytes = out.MaxBytes
	}
	return out
}

type mirrorCacheKey struct {
	mirrorID  int64
	tokenHash [sha256.Size]byte
	format    string
}

type mirrorTokenKey struct {
	mirrorID  int64
	tokenHash [sha256.Size]byte
}

type mirrorCacheEntry struct {
	key       mirrorCacheKey
	headers   http.Header
	body      []byte
	sizeBytes int64
	storedAt  time.Time
	expiresAt time.Time
}

type mirrorCacheLookup struct {
	mirrorID  int64
	tokenHash [sha256.Size]byte
	hasToken  bool
	key       mirrorCacheKey
	canCache  bool
}

type mirrorStaleCache struct {
	mu            sync.Mutex
	staleTTL      time.Duration
	maxEntries    int
	maxBytes      int64
	maxEntryBytes int64

	totalBytes int64
	lru        *list.List
	entries    map[mirrorCacheKey]*list.Element
	byToken    map[mirrorTokenKey]map[string]struct{}
	byMirror   map[int64]map[mirrorCacheKey]struct{}
}

func newMirrorStaleCache(cfg *MirrorStaleCacheConfig) *mirrorStaleCache {
	norm := normalizeMirrorStaleCacheConfig(cfg)
	if !norm.Enabled {
		return nil
	}
	return &mirrorStaleCache{
		staleTTL:      norm.StaleTTL,
		maxEntries:    norm.MaxEntries,
		maxBytes:      norm.MaxBytes,
		maxEntryBytes: norm.MaxEntryBytes,
		lru:           list.New(),
		entries:       make(map[mirrorCacheKey]*list.Element),
		byToken:       make(map[mirrorTokenKey]map[string]struct{}),
		byMirror:      make(map[int64]map[mirrorCacheKey]struct{}),
	}
}

func (c *mirrorStaleCache) MaxEntryBytes() int64 {
	if c == nil {
		return 0
	}
	return c.maxEntryBytes
}

func (c *mirrorStaleCache) Stats() MirrorStaleCacheStats {
	if c == nil {
		return MirrorStaleCacheStats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return MirrorStaleCacheStats{
		Enabled:    true,
		Entries:    len(c.entries),
		Bytes:      c.totalBytes,
		MaxEntries: c.maxEntries,
		MaxBytes:   c.maxBytes,
	}
}

func (c *mirrorStaleCache) Get(key mirrorCacheKey, now time.Time) (http.Header, []byte, bool) {
	if c == nil {
		return nil, nil, false
	}
	nowUTC := now.UTC()

	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		return nil, nil, false
	}
	entry, ok := elem.Value.(*mirrorCacheEntry)
	if !ok {
		return nil, nil, false
	}
	if !nowUTC.Before(entry.expiresAt) {
		c.removeElementLocked(elem)
		return nil, nil, false
	}
	c.lru.MoveToFront(elem)
	return entry.headers, entry.body, true
}

func (c *mirrorStaleCache) Put(key mirrorCacheKey, headers http.Header, body []byte, now time.Time) bool {
	if c == nil {
		return false
	}
	clonedHeaders := cloneCacheableHeaders(headers)
	bodyCopy := make([]byte, len(body))
	copy(bodyCopy, body)
	sizeBytes := int64(len(bodyCopy)) + headerBytesSize(clonedHeaders)

	nowUTC := now.UTC()
	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.entries[key]; ok {
		c.removeElementLocked(existing)
	}
	if sizeBytes > c.maxEntryBytes || sizeBytes > c.maxBytes {
		return false
	}

	c.evictForSpaceLocked(nowUTC, sizeBytes)
	if len(c.entries) >= c.maxEntries || c.totalBytes+sizeBytes > c.maxBytes {
		return false
	}

	entry := &mirrorCacheEntry{
		key:       key,
		headers:   clonedHeaders,
		body:      bodyCopy,
		sizeBytes: sizeBytes,
		storedAt:  nowUTC,
		expiresAt: nowUTC.Add(c.staleTTL),
	}
	elem := c.lru.PushFront(entry)
	c.entries[key] = elem
	c.totalBytes += sizeBytes

	tokKey := mirrorTokenKey{mirrorID: key.mirrorID, tokenHash: key.tokenHash}
	formats := c.byToken[tokKey]
	if formats == nil {
		formats = make(map[string]struct{})
		c.byToken[tokKey] = formats
	}
	formats[key.format] = struct{}{}

	mirrorKeys := c.byMirror[key.mirrorID]
	if mirrorKeys == nil {
		mirrorKeys = make(map[mirrorCacheKey]struct{})
		c.byMirror[key.mirrorID] = mirrorKeys
	}
	mirrorKeys[key] = struct{}{}
	return true
}

func (c *mirrorStaleCache) DeleteKey(key mirrorCacheKey) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.entries[key]; ok {
		c.removeElementLocked(elem)
	}
}

func (c *mirrorStaleCache) InvalidateToken(mirrorID int64, tokenHash [sha256.Size]byte) {
	if c == nil {
		return
	}
	tokKey := mirrorTokenKey{mirrorID: mirrorID, tokenHash: tokenHash}
	c.mu.Lock()
	defer c.mu.Unlock()

	formats, ok := c.byToken[tokKey]
	if !ok {
		return
	}
	keys := make([]mirrorCacheKey, 0, len(formats))
	for format := range formats {
		keys = append(keys, mirrorCacheKey{
			mirrorID:  mirrorID,
			tokenHash: tokenHash,
			format:    format,
		})
	}
	for _, key := range keys {
		if elem, exists := c.entries[key]; exists {
			c.removeElementLocked(elem)
		}
	}
}

func (c *mirrorStaleCache) DeleteMirror(mirrorID int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	mirrorKeys, ok := c.byMirror[mirrorID]
	if !ok {
		return
	}
	keys := make([]mirrorCacheKey, 0, len(mirrorKeys))
	for key := range mirrorKeys {
		keys = append(keys, key)
	}
	for _, key := range keys {
		if elem, exists := c.entries[key]; exists {
			c.removeElementLocked(elem)
		}
	}
}

func (c *mirrorStaleCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lru.Init()
	c.entries = make(map[mirrorCacheKey]*list.Element)
	c.byToken = make(map[mirrorTokenKey]map[string]struct{})
	c.byMirror = make(map[int64]map[mirrorCacheKey]struct{})
	c.totalBytes = 0
}

func (c *mirrorStaleCache) evictForSpaceLocked(now time.Time, neededBytes int64) {
	if len(c.entries) < c.maxEntries && c.totalBytes+neededBytes <= c.maxBytes {
		return
	}
	for elem := c.lru.Back(); elem != nil; {
		prev := elem.Prev()
		entry, ok := elem.Value.(*mirrorCacheEntry)
		if ok && !now.Before(entry.expiresAt) {
			c.removeElementLocked(elem)
		}
		elem = prev
	}
	for len(c.entries) >= c.maxEntries || c.totalBytes+neededBytes > c.maxBytes {
		tail := c.lru.Back()
		if tail == nil {
			break
		}
		c.removeElementLocked(tail)
	}
}

func (c *mirrorStaleCache) removeElementLocked(elem *list.Element) {
	c.lru.Remove(elem)
	entry, ok := elem.Value.(*mirrorCacheEntry)
	if !ok {
		return
	}
	delete(c.entries, entry.key)
	c.totalBytes -= entry.sizeBytes
	if c.totalBytes < 0 {
		c.totalBytes = 0
	}

	tokKey := mirrorTokenKey{mirrorID: entry.key.mirrorID, tokenHash: entry.key.tokenHash}
	if formats, exists := c.byToken[tokKey]; exists {
		delete(formats, entry.key.format)
		if len(formats) == 0 {
			delete(c.byToken, tokKey)
		}
	}
	if mirrorKeys, exists := c.byMirror[entry.key.mirrorID]; exists {
		delete(mirrorKeys, entry.key)
		if len(mirrorKeys) == 0 {
			delete(c.byMirror, entry.key.mirrorID)
		}
	}
}

func buildMirrorCacheLookup(r *http.Request, cm *compiledMirror) mirrorCacheLookup {
	if r == nil || r.URL == nil || cm == nil {
		return mirrorCacheLookup{}
	}
	token, ok := extractMirrorSubToken(r.URL.Path, cm.item.SubPrefix)
	if !ok {
		return mirrorCacheLookup{}
	}
	tokenHash := sha256.Sum256([]byte(token))
	lookup := mirrorCacheLookup{
		mirrorID:  cm.item.ID,
		tokenHash: tokenHash,
		hasToken:  true,
	}
	format, formatOK := normalizeMirrorCacheFormat(r)
	if !formatOK {
		return lookup
	}
	lookup.key = mirrorCacheKey{
		mirrorID:  cm.item.ID,
		tokenHash: tokenHash,
		format:    format,
	}
	lookup.canCache = true
	return lookup
}

func extractMirrorSubToken(reqPath, subPrefix string) (string, bool) {
	if reqPath == "" || reqPath == "/healthz" || subPrefix == "" {
		return "", false
	}
	routePrefix := "/" + subPrefix + "/"
	if !strings.HasPrefix(reqPath, routePrefix) {
		return "", false
	}
	token := reqPath[len(routePrefix):]
	if token == "" || strings.Contains(token, "/") {
		return "", false
	}
	return token, true
}

func normalizeMirrorCacheFormat(r *http.Request) (string, bool) {
	if r == nil || r.URL == nil {
		return "", false
	}
	if r.URL.RawQuery != "" {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return "", false
		}
		if vals, ok := q["format"]; ok {
			if len(vals) != 1 {
				return "", false
			}
			parsed, perr := sub.ParseFormat(vals[0])
			if perr != nil {
				return "", false
			}
			return string(parsed), true
		}
	}
	detected := sub.DetectFormat(r.Header.Get("User-Agent"), r.Header.Get("Accept"))
	if detected == sub.FormatSingBox {
		// Auto-detected sing-box can fall back to VLESS on waygated when a profile
		// contains XHTTP endpoints, whereas explicit ?format=singbox forces sing-box JSON.
		return string(detected) + ":auto", true
	}
	return string(detected), true
}

func cloneCacheableHeaders(src http.Header) http.Header {
	dst := make(http.Header, len(src))
	for k, vals := range src {
		if isHopByHopHeader(k) || isExcludedMirrorCacheHeader(k) {
			continue
		}
		cp := make([]string, len(vals))
		copy(cp, vals)
		dst[k] = cp
	}
	return dst
}

func isExcludedMirrorCacheHeader(k string) bool {
	switch strings.ToLower(k) {
	case "date", "set-cookie", "content-length", strings.ToLower(HeaderMirrorCache):
		return true
	default:
		return false
	}
}

func headerBytesSize(h http.Header) int64 {
	var total int64
	for k, vals := range h {
		total += int64(len(k))
		for _, v := range vals {
			total += int64(len(v))
		}
	}
	return total
}

func isMirrorCacheInvalidatingStatus(code int) bool {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return true
	default:
		return false
	}
}

func isMirrorStaleFallbackStatus(code int) bool {
	switch code {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func writeStaleMirrorResponse(w http.ResponseWriter, r *http.Request, headers http.Header, body []byte) {
	dst := w.Header()
	copyMirrorResponseHeaders(dst, headers)
	dst.Set("Content-Length", strconv.Itoa(len(body)))
	dst.Set(HeaderMirrorCache, MirrorCacheStatusStale)
	w.WriteHeader(http.StatusOK)
	if r != nil && r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func diffInvalidatedMirrorIDs(prev, next []*compiledMirror) []int64 {
	if len(prev) == 0 {
		return nil
	}
	nextByID := make(map[int64]*compiledMirror, len(next))
	for _, cm := range next {
		nextByID[cm.item.ID] = cm
	}
	var invalidated []int64
	for _, old := range prev {
		cur, ok := nextByID[old.item.ID]
		if !ok ||
			cur.item.Domain != old.item.Domain ||
			cur.item.ListenPort != old.item.ListenPort ||
			cur.item.SubPrefix != old.item.SubPrefix {
			invalidated = append(invalidated, old.item.ID)
		}
	}
	return invalidated
}
