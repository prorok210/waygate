package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultMasqueradeRootDir = "/var/lib/waygate-agent/masquerade"
	forbiddenTLSCertsRootDir = "/var/lib/waygate-agent/tls-certs"
	maxMasqueradeTreeEntries = 4096
	maxMasqueradeTreeDepth   = 16
)

// verifySingboxMasqueradeConfig validates all Hysteria 2 file-based masquerade directories
// in a candidate sing-box JSON document before passing the config to sing-box.
func verifySingboxMasqueradeConfig(raw []byte) error {
	return verifySingboxMasqueradeConfigWithRoot(raw, defaultMasqueradeRootDir)
}

func verifySingboxMasqueradeConfigWithRoot(raw []byte, allowedRoot string) error {
	var doc struct {
		Inbounds []struct {
			Tag        string          `json:"tag"`
			Type       string          `json:"type"`
			Masquerade json.RawMessage `json:"masquerade"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("%w: parse masquerade config: %w", ErrInvalidPath, err)
	}
	for _, inb := range doc.Inbounds {
		if !strings.EqualFold(strings.TrimSpace(inb.Type), "hysteria2") || len(inb.Masquerade) == 0 {
			continue
		}
		dir, isFile, err := extractMasqueradeFileDir(inb.Masquerade)
		if err != nil {
			return fmt.Errorf("inbound %q: %w", inb.Tag, err)
		}
		if !isFile {
			continue
		}
		if err := verifySingboxMasqueradeDirWithRoot(dir, allowedRoot); err != nil {
			return fmt.Errorf("inbound %q masquerade: %w", inb.Tag, err)
		}
	}
	return nil
}

func extractMasqueradeFileDir(rawMasq json.RawMessage) (string, bool, error) {
	trimmed := strings.TrimSpace(string(rawMasq))
	if trimmed == "" || trimmed == "null" {
		return "", false, nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(rawMasq, &s); err != nil {
			return "", false, fmt.Errorf("%w: invalid masquerade string", ErrInvalidPath)
		}
		s = strings.TrimSpace(s)
		if !strings.HasPrefix(strings.ToLower(s), "file:") {
			return "", false, nil
		}
		dir, err := parseStrictFileURLDir(s)
		if err != nil {
			return "", false, err
		}
		return dir, true, nil
	}
	if trimmed[0] != '{' {
		return "", false, fmt.Errorf("%w: masquerade must be string or object", ErrInvalidPath)
	}
	var obj struct {
		Type      string `json:"type"`
		Directory string `json:"directory"`
	}
	if err := json.Unmarshal(rawMasq, &obj); err != nil {
		return "", false, fmt.Errorf("%w: invalid masquerade object", ErrInvalidPath)
	}
	if !strings.EqualFold(strings.TrimSpace(obj.Type), "file") {
		return "", false, nil
	}
	return strings.TrimSpace(obj.Directory), true, nil
}

func parseStrictFileURLDir(raw string) (string, error) {
	if !strings.HasPrefix(raw, "file:///") || strings.ContainsAny(raw, "?#") {
		return "", fmt.Errorf("%w: masquerade file:// URL must be an absolute path without query or fragment", ErrInvalidPath)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Host != "" || u.Opaque != "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", fmt.Errorf("%w: invalid masquerade file:// URL", ErrInvalidPath)
	}
	rawPath := strings.TrimPrefix(raw, "file://")
	if err := validateMasqueradeSyntax(rawPath); err != nil {
		return "", err
	}
	if err := validateMasqueradeSyntax(u.Path); err != nil {
		return "", err
	}
	return u.Path, nil
}

func validateMasqueradeSyntax(raw string) error {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.ContainsRune(raw, 0) {
		return fmt.Errorf("%w: empty or malformed masquerade directory", ErrInvalidPath)
	}
	if strings.ContainsAny(raw, "\"'`\\;") {
		return fmt.Errorf("%w: masquerade directory contains forbidden characters", ErrInvalidPath)
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: masquerade directory contains control characters", ErrInvalidPath)
		}
	}
	if !strings.HasPrefix(raw, "/") {
		return fmt.Errorf("%w: masquerade directory must be absolute", ErrInvalidPath)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return fmt.Errorf("%w: masquerade directory must not contain '..'", ErrInvalidPath)
		}
	}
	return nil
}

func verifySingboxMasqueradeDirWithRoot(rawDir, allowedRoot string) error {
	if err := validateMasqueradeSyntax(rawDir); err != nil {
		return err
	}
	cleanRoot := filepath.Clean(allowedRoot)
	cleanDir := filepath.Clean(rawDir)
	lowerDir := strings.ToLower(cleanDir)
	if lowerDir == forbiddenTLSCertsRootDir || strings.HasPrefix(lowerDir, forbiddenTLSCertsRootDir+"/") {
		return fmt.Errorf("%w: masquerade directory must not reference %s", ErrInvalidPath, forbiddenTLSCertsRootDir)
	}
	if !isWithinRoot(cleanDir, cleanRoot) {
		return fmt.Errorf("%w: masquerade directory must be within %s/", ErrInvalidPath, cleanRoot)
	}

	if err := checkNoSymlinkUpToRoot(cleanDir, cleanRoot); err != nil {
		return err
	}

	//nolint:gosec // G304: path is lexically contained, symlink-checked, and opened with O_NOFOLLOW|O_NONBLOCK
	f, err := os.OpenFile(cleanDir, os.O_RDONLY|openNoFollow|openNonBlock, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cleanDir))
		}
		return fmt.Errorf("%w: open masquerade directory: %w", ErrInvalidPath, err)
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cleanDir))
	}
	if !fi.IsDir() {
		return fmt.Errorf("%w: masquerade path is not a directory", ErrInvalidPath)
	}

	canonRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		return fmt.Errorf("%w: resolve masquerade root: %w", ErrInvalidPath, err)
	}
	canonDir, err := filepath.EvalSymlinks(cleanDir)
	if err != nil {
		return fmt.Errorf("%w: resolve masquerade directory: %w", ErrInvalidPath, err)
	}
	if !isWithinRoot(canonDir, canonRoot) {
		return fmt.Errorf("%w: masquerade directory escapes allowed root %s", ErrSymlink, canonRoot)
	}

	seen := 0
	return verifyMasqueradeTreeNoSymlink(canonDir, canonRoot, 0, &seen)
}

func checkNoSymlinkUpToRoot(cleanDir, cleanRoot string) error {
	components, cur := splitPathComponents(cleanDir)
	passedRoot := cur == cleanRoot
	for _, part := range components {
		if cur == "" {
			cur = part
		} else {
			cur = filepath.Join(cur, part)
		}
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("%w: masquerade directory does not exist", ErrInvalidPath)
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if !passedRoot && isAllowedDarwinSystemSymlink(cur) {
				continue
			}
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(cur))
		}
		if cur == cleanRoot {
			passedRoot = true
		}
	}
	return nil
}

func verifyMasqueradeTreeNoSymlink(dir, canonRoot string, depth int, seen *int) error {
	if depth > maxMasqueradeTreeDepth {
		return fmt.Errorf("%w: masquerade directory nesting exceeds %d", ErrInvalidPath, maxMasqueradeTreeDepth)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		*seen++
		if *seen > maxMasqueradeTreeEntries {
			return fmt.Errorf("%w: masquerade directory exceeds %d entries", ErrInvalidPath, maxMasqueradeTreeEntries)
		}
		fullPath := filepath.Join(dir, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, entry.Name())
		}
		info, lerr := os.Lstat(fullPath)
		if lerr != nil {
			return lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, entry.Name())
		}
		if info.IsDir() {
			if err := verifyMasqueradeSubdir(fullPath, canonRoot, depth+1, seen); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: masquerade entry %q is not a regular file", ErrInvalidPath, entry.Name())
		}
		if err := checkNoHardLinks(info, entry.Name()); err != nil {
			return err
		}
		if err := verifyOpenedEntryNoSymlink(fullPath, false); err != nil {
			return err
		}
	}
	return nil
}

func verifyMasqueradeSubdir(fullPath, canonRoot string, nextDepth int, seen *int) error {
	if err := verifyOpenedEntryNoSymlink(fullPath, true); err != nil {
		return err
	}
	canonSub, err := filepath.EvalSymlinks(fullPath)
	if err != nil {
		return err
	}
	if !isWithinRoot(canonSub, canonRoot) {
		return fmt.Errorf("%w: masquerade subdirectory escapes allowed root", ErrSymlink)
	}
	return verifyMasqueradeTreeNoSymlink(canonSub, canonRoot, nextDepth, seen)
}

func verifyOpenedEntryNoSymlink(fullPath string, expectDir bool) error {
	//nolint:gosec // G304: path is inside validated masquerade root and opened with O_NOFOLLOW|O_NONBLOCK
	f, err := os.OpenFile(fullPath, os.O_RDONLY|openNoFollow|openNonBlock, 0)
	if err != nil {
		if isSymlinkOpenErr(err) {
			return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(fullPath))
		}
		return err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlink, filepath.Base(fullPath))
	}
	if expectDir && !fi.IsDir() {
		return fmt.Errorf("%w: expected directory %q", ErrInvalidPath, filepath.Base(fullPath))
	}
	if !expectDir {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%w: expected regular file %q", ErrInvalidPath, filepath.Base(fullPath))
		}
		if err := checkNoHardLinks(fi, filepath.Base(fullPath)); err != nil {
			return err
		}
	}
	return nil
}

func isWithinRoot(candidate, root string) bool {
	if candidate == root {
		return true
	}
	sep := string(filepath.Separator)
	if strings.HasSuffix(root, sep) {
		return strings.HasPrefix(candidate, root)
	}
	return strings.HasPrefix(candidate, root+sep)
}
