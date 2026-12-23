package mirror

import (
	"container/list"
	"crypto/sha256"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/subutil"
)

const (
	// HeaderMirrorCache reports mirror cache diagnostic status when serving a cached stale response.
	HeaderMirrorCache = "X-Waygate-Mirror-Cache"
	// MirrorCacheStatusStale indicates the response was served from Server's bounded stale-if-error cache.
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

// StaleCacheConfig configures the bounded in-memory stale-if-error cache in Server.
type StaleCacheConfig struct {
	Enabled       bool
	StaleTTL      time.Duration
	MaxEntries    int
	MaxBytes      int64
	MaxEntryBytes int64
}

// StaleCacheStats reports current cache occupancy and limits without exposing subscription tokens.
type StaleCacheStats struct {
	Enabled    bool
	Entries    int
	Bytes      int64
	MaxEntries int
	MaxBytes   int64
}

// DefaultMirrorStaleCacheConfig returns the default bounded stale-if-error cache settings.
func DefaultMirrorStaleCacheConfig() StaleCacheConfig {
	return StaleCacheConfig{
		Enabled:       true,
		StaleTTL:      DefaultMirrorCacheStaleTTL,
		MaxEntries:    DefaultMirrorCacheMaxEntries,
		MaxBytes:      DefaultMirrorCacheMaxBytes,
		MaxEntryBytes: DefaultMirrorCacheMaxEntryBytes,
	}
}

func normalizeMirrorStaleCacheConfig(cfg *StaleCacheConfig) StaleCacheConfig {
	if cfg == nil {
		return DefaultMirrorStaleCacheConfig()
	}
	if !cfg.Enabled {
		return StaleCacheConfig{Enabled: false}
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

type mirrorCacheEntry struct {
	key       mirrorCacheKey
	headers   http.Header
	body      []byte
	sizeBytes int64
	expiresAt time.Time
}

type mirrorCacheLookup struct {
	tokenHash [sha256.Size]byte
	hasToken  bool
	key       mirrorCacheKey
	canCache  bool
}

type inFlightTokenGroup struct {
	refs int
	gen  uint64
}

type mirrorTokenLease struct {
	cache     *mirrorStaleCache
	tokenHash [sha256.Size]byte
	gen       uint64
	active    bool
}

func (l *mirrorTokenLease) Release() {
	if l == nil || !l.active || l.cache == nil {
		return
	}
	l.active = false
	l.cache.releaseInFlight(l.tokenHash)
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
	byToken    map[[sha256.Size]byte]map[mirrorCacheKey]struct{}
	byMirror   map[int64]map[mirrorCacheKey]struct{}
	inFlight   map[[sha256.Size]byte]*inFlightTokenGroup
}

func newMirrorStaleCache(cfg *StaleCacheConfig) *mirrorStaleCache {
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
		byToken:       make(map[[sha256.Size]byte]map[mirrorCacheKey]struct{}),
		byMirror:      make(map[int64]map[mirrorCacheKey]struct{}),
		inFlight:      make(map[[sha256.Size]byte]*inFlightTokenGroup),
	}
}

func (c *mirrorStaleCache) MaxEntryBytes() int64 {
	if c == nil {
		return 0
	}
	return c.maxEntryBytes
}

func (c *mirrorStaleCache) Stats() StaleCacheStats {
	if c == nil {
		return StaleCacheStats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return StaleCacheStats{
		Enabled:    true,
		Entries:    len(c.entries),
		Bytes:      c.totalBytes,
		MaxEntries: c.maxEntries,
		MaxBytes:   c.maxBytes,
	}
}

// BeginInFlight registers an active request for tokenHash and snapshots its invalidation generation.
// Callers must pair every BeginInFlight call with Release() via defer.
func (c *mirrorStaleCache) BeginInFlight(tokenHash [sha256.Size]byte) *mirrorTokenLease {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	g := c.inFlight[tokenHash]
	if g == nil {
		g = &inFlightTokenGroup{}
		c.inFlight[tokenHash] = g
	}
	g.refs++
	return &mirrorTokenLease{
		cache:     c,
		tokenHash: tokenHash,
		gen:       g.gen,
		active:    true,
	}
}

func (c *mirrorStaleCache) releaseInFlight(tokenHash [sha256.Size]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.inFlight[tokenHash]
	if !ok {
		return
	}
	g.refs--
	if g.refs <= 0 {
		delete(c.inFlight, tokenHash)
	}
}

func (c *mirrorStaleCache) isLeaseValidLocked(tokenHash [sha256.Size]byte, lease *mirrorTokenLease) bool {
	if lease == nil || !lease.active || lease.cache != c || lease.tokenHash != tokenHash {
		return false
	}
	g, ok := c.inFlight[tokenHash]
	return ok && g.gen == lease.gen
}

func (c *mirrorStaleCache) GetIfValid(
	key mirrorCacheKey,
	now time.Time,
	lease *mirrorTokenLease,
) (http.Header, []byte, bool) {
	if c == nil {
		return nil, nil, false
	}
	nowUTC := now.UTC()

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.isLeaseValidLocked(key.tokenHash, lease) {
		return nil, nil, false
	}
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

func (c *mirrorStaleCache) PutIfValid(
	key mirrorCacheKey,
	headers http.Header,
	body []byte,
	now time.Time,
	lease *mirrorTokenLease,
) bool {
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

	if !c.isLeaseValidLocked(key.tokenHash, lease) {
		return false
	}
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
		expiresAt: nowUTC.Add(c.staleTTL),
	}
	elem := c.lru.PushFront(entry)
	c.entries[key] = elem
	c.totalBytes += sizeBytes

	tokenKeys := c.byToken[key.tokenHash]
	if tokenKeys == nil {
		tokenKeys = make(map[mirrorCacheKey]struct{})
		c.byToken[key.tokenHash] = tokenKeys
	}
	tokenKeys[key] = struct{}{}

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

// InvalidateToken removes every cached format across all mirrors hosted by this agent
// for the given SHA-256 subscription token hash and bumps its in-flight generation so
// concurrent pre-revocation responses cannot repopulate the cache.
func (c *mirrorStaleCache) InvalidateToken(tokenHash [sha256.Size]byte) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if g, ok := c.inFlight[tokenHash]; ok {
		g.gen++
	}
	c.removeKeySetLocked(c.byToken[tokenHash])
}

func (c *mirrorStaleCache) DeleteMirror(mirrorID int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	c.removeKeySetLocked(c.byMirror[mirrorID])
}

func (c *mirrorStaleCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range c.inFlight {
		g.gen++
	}
	c.lru.Init()
	c.entries = make(map[mirrorCacheKey]*list.Element)
	c.byToken = make(map[[sha256.Size]byte]map[mirrorCacheKey]struct{})
	c.byMirror = make(map[int64]map[mirrorCacheKey]struct{})
	c.totalBytes = 0
}

func (c *mirrorStaleCache) removeKeySetLocked(keySet map[mirrorCacheKey]struct{}) {
	if len(keySet) == 0 {
		return
	}
	keys := make([]mirrorCacheKey, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	for _, key := range keys {
		if elem, exists := c.entries[key]; exists {
			c.removeElementLocked(elem)
		}
	}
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

	if tokenKeys, exists := c.byToken[entry.key.tokenHash]; exists {
		delete(tokenKeys, entry.key)
		if len(tokenKeys) == 0 {
			delete(c.byToken, entry.key.tokenHash)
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
	if r == nil || r.URL == nil || cm == nil || subutil.HasUnsafePath(r.URL) {
		return mirrorCacheLookup{}
	}
	token, ok := extractMirrorSubToken(r.URL.Path, cm.item.SubPrefix)
	if !ok {
		return mirrorCacheLookup{}
	}
	tokenHash := sha256.Sum256([]byte(token))
	lookup := mirrorCacheLookup{
		tokenHash: tokenHash,
		hasToken:  true,
	}
	if hasMirrorHWIDHeader(r) {
		// Never share or serve cached {mirrorID, tokenHash, format} entries for
		// HWID-bearing requests so device-limit tracking is always evaluated live.
		return lookup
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
	format, explicit, err := subutil.ResolveFormatWithExplicit(r)
	if err != nil {
		return "", false
	}
	if format == subutil.FormatSingBox {
		compat, err := subutil.ResolveSingBoxCompat(r)
		if err != nil {
			return "", false
		}
		if !explicit {
			// Auto-detected sing-box can fall back to VLESS on waygated when a profile
			// contains XHTTP endpoints, whereas explicit ?format=singbox forces sing-box JSON.
			return string(format) + ":auto:" + compat, true
		}
		return string(format) + ":" + compat, true
	}
	if format == subutil.FormatHTML {
		if lang := subutil.NegotiatePageLang(r.Header.Get("Accept-Language")); lang != "" {
			return string(format) + ":" + lang, true
		}
	}
	return string(format), true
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

func hasMirrorHWIDHeader(r *http.Request) bool {
	// Treat any X-HWID header occurrence (including whitespace-only) as cache-bypassing fail-closed.
	return r != nil && len(r.Header.Values(headerHWID)) > 0
}

func isHWIDBoundResponse(h http.Header) bool {
	if len(h) == 0 {
		return false
	}
	if strings.TrimSpace(h.Get(headerDeviceWarning)) != "" {
		return true
	}
	for _, raw := range h.Values("Vary") {
		for _, tok := range strings.Split(raw, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), headerHWID) {
				return true
			}
		}
	}
	return false
}

func isExcludedMirrorCacheHeader(k string) bool {
	switch strings.ToLower(k) {
	case "date", "set-cookie", "content-length",
		strings.ToLower(HeaderMirrorCache),
		strings.ToLower(subutil.HeaderTokenInactive):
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
	//nolint:gosec // G705: serves cached read-only subscription body with its validated upstream Content-Type and CSP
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
