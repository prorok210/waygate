package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/proto"
)

type binaryStatIdentity struct {
	canonicalPath string
	modTimeNano   int64
	size          int64
}

func statBinaryIdentity(binToken string, lookPath func(string) (string, error)) (string, binaryStatIdentity, bool) {
	bin := strings.TrimSpace(binToken)
	if bin == "" || validateExecutableToken(bin) != nil {
		return "", binaryStatIdentity{}, false
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	resolved, err := lookPath(bin)
	if err != nil {
		return "", binaryStatIdentity{}, false
	}
	id, ok := statResolvedBinaryIdentity(resolved)
	return resolved, id, ok
}

func statResolvedBinaryIdentity(resolved string) (binaryStatIdentity, bool) {
	if strings.TrimSpace(resolved) == "" {
		return binaryStatIdentity{}, false
	}
	fi, err := os.Stat(resolved)
	if err != nil || fi.IsDir() {
		return binaryStatIdentity{}, false
	}
	canonical := resolved
	if evalPath, evalErr := filepath.EvalSymlinks(resolved); evalErr == nil && evalPath != "" {
		canonical = evalPath
	}
	return binaryStatIdentity{
		canonicalPath: canonical,
		modTimeNano:   fi.ModTime().UnixNano(),
		size:          fi.Size(),
	}, true
}

type binaryVersionCacheEntry struct {
	identity binaryStatIdentity
	output   string
}

// binaryVersionCache caches raw CLI version output per resolved binary path,
// invalidated automatically whenever the target symlink, mtime, or file size changes.
// The zero value is ready for concurrent use.
type binaryVersionCache struct {
	mu      sync.Mutex
	entries map[string]binaryVersionCacheEntry
}

func (c *binaryVersionCache) Lookup(resolved string, id binaryStatIdentity) (string, bool) {
	if c == nil || resolved == "" {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[resolved]
	if !ok || entry.identity != id {
		return "", false
	}
	return entry.output, true
}

func (c *binaryVersionCache) Store(resolved string, id binaryStatIdentity, output string) {
	if c == nil || resolved == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]binaryVersionCacheEntry, 4)
	}
	c.entries[resolved] = binaryVersionCacheEntry{
		identity: id,
		output:   output,
	}
}

type coreProbeCacheKey struct {
	coreType string
	resolved string
}

type coreProbeCacheEntry struct {
	identity  binaryStatIdentity
	version   string
	buildTags *proto.CoreBuildTags
}

// coreProbeCache caches CoreController installed-core version/build-tag probe
// results keyed by (coreType, resolved path) and validated against (canonical path,
// mtime, size) so periodic /agent/v1/health checks avoid repeated fork+exec.
// The zero value is ready for concurrent use.
type coreProbeCache struct {
	mu      sync.Mutex
	entries map[coreProbeCacheKey]coreProbeCacheEntry
}

func (c *coreProbeCache) Lookup(coreType, resolved string, id binaryStatIdentity) (string, *proto.CoreBuildTags, bool) {
	if c == nil || coreType == "" || resolved == "" {
		return "", nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[coreProbeCacheKey{coreType: coreType, resolved: resolved}]
	if !ok || entry.identity != id {
		return "", nil, false
	}
	return entry.version, cloneCoreBuildTags(entry.buildTags), true
}

func (c *coreProbeCache) Store(coreType, resolved string, id binaryStatIdentity, version string, tags *proto.CoreBuildTags) {
	if c == nil || coreType == "" || resolved == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[coreProbeCacheKey]coreProbeCacheEntry, 4)
	}
	c.entries[coreProbeCacheKey{coreType: coreType, resolved: resolved}] = coreProbeCacheEntry{
		identity:  id,
		version:   version,
		buildTags: cloneCoreBuildTags(tags),
	}
}

func cloneCoreBuildTags(tags *proto.CoreBuildTags) *proto.CoreBuildTags {
	if tags == nil {
		return nil
	}
	cp := *tags
	return &cp
}
