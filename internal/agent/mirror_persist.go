package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	mirrorStateFileName  = "mirrors.json"
	maxMirrorStateBytes  = 1 << 20
	maxMirrorSecretBytes = 512 << 10
)

type persistedMirrorManifest struct {
	Mirrors           []persistedMirrorEntry  `json:"mirrors"`
	SNIMux            *proto.SNIMuxXrayTarget `json:"sni_mux,omitempty"`
	HAProxyMirrorPort int                     `json:"haproxy_mirror_port,omitempty"`
}

type persistedMirrorEntry struct {
	ID         int64  `json:"id"`
	Domain     string `json:"domain"`
	ListenMode string `json:"listen_mode"`
	ListenPort int    `json:"listen_port"`
	SubPrefix  string `json:"sub_prefix"`
	CertFile   string `json:"cert_file"`
	KeyFile    string `json:"key_file"`
}

func mirrorAssetDigest(certPEM, keyPEM string) string {
	sum := sha256.Sum256([]byte(certPEM + "\x00" + keyPEM))
	return hex.EncodeToString(sum[:6])
}

func persistMirrorState(stateDir string, req proto.SyncMirrorsRequest) error {
	if strings.TrimSpace(stateDir) == "" {
		return nil
	}
	if err := ensureDirNoSymlink(stateDir); err != nil {
		return fmt.Errorf("ensure mirror state dir: %w", err)
	}

	manifest := persistedMirrorManifest{
		Mirrors:           make([]persistedMirrorEntry, 0, len(req.Mirrors)),
		SNIMux:            req.SNIMux,
		HAProxyMirrorPort: req.HAProxyMirrorPort,
	}
	keepFiles := map[string]struct{}{
		mirrorStateFileName: {},
	}

	for _, item := range req.Mirrors {
		tag := mirrorAssetDigest(item.CertPEM, item.KeyPEM)
		certName := fmt.Sprintf("mirror-%d-%s.crt", item.ID, tag)
		keyName := fmt.Sprintf("mirror-%d-%s.key", item.ID, tag)

		if err := writeFileAtomic0600(filepath.Join(stateDir, certName), []byte(item.CertPEM)); err != nil {
			return fmt.Errorf("persist cert for mirror %d: %w", item.ID, err)
		}
		if err := writeFileAtomic0600(filepath.Join(stateDir, keyName), []byte(item.KeyPEM)); err != nil {
			return fmt.Errorf("persist key for mirror %d: %w", item.ID, err)
		}

		keepFiles[certName] = struct{}{}
		keepFiles[keyName] = struct{}{}
		manifest.Mirrors = append(manifest.Mirrors, persistedMirrorEntry{
			ID:         item.ID,
			Domain:     item.Domain,
			ListenMode: item.ListenMode,
			ListenPort: item.ListenPort,
			SubPrefix:  item.SubPrefix,
			CertFile:   certName,
			KeyFile:    keyName,
		})
	}

	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode mirror state: %w", err)
	}
	if err := writeFileAtomic0600(filepath.Join(stateDir, mirrorStateFileName), append(raw, '\n')); err != nil {
		return fmt.Errorf("write %s: %w", mirrorStateFileName, err)
	}

	pruneStaleMirrorAssets(stateDir, keepFiles)
	return nil
}

func loadPersistedMirrorState(stateDir string) (proto.SyncMirrorsRequest, error) {
	if strings.TrimSpace(stateDir) == "" {
		return proto.SyncMirrorsRequest{}, nil
	}
	manifestPath := filepath.Join(stateDir, mirrorStateFileName)
	raw, err := ReadSecretFileNoSymlink(manifestPath, maxMirrorStateBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return proto.SyncMirrorsRequest{}, nil
		}
		return proto.SyncMirrorsRequest{}, fmt.Errorf("read %s: %w", mirrorStateFileName, err)
	}

	var manifest persistedMirrorManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return proto.SyncMirrorsRequest{}, fmt.Errorf("parse %s: %w", mirrorStateFileName, err)
	}

	items := make([]proto.MirrorSyncItem, 0, len(manifest.Mirrors))
	for _, entry := range manifest.Mirrors {
		certName := filepath.Base(entry.CertFile)
		keyName := filepath.Base(entry.KeyFile)
		if certName != entry.CertFile || keyName != entry.KeyFile || certName == "." || keyName == "." {
			return proto.SyncMirrorsRequest{}, fmt.Errorf("invalid persisted mirror asset filename for mirror %d", entry.ID)
		}
		certPEM, err := ReadSecretFileNoSymlink(filepath.Join(stateDir, certName), maxMirrorSecretBytes)
		if err != nil {
			return proto.SyncMirrorsRequest{}, fmt.Errorf("read cert for mirror %d: %w", entry.ID, err)
		}
		keyPEM, err := ReadSecretFileNoSymlink(filepath.Join(stateDir, keyName), maxMirrorSecretBytes)
		if err != nil {
			return proto.SyncMirrorsRequest{}, fmt.Errorf("read key for mirror %d: %w", entry.ID, err)
		}
		items = append(items, proto.MirrorSyncItem{
			ID:         entry.ID,
			Domain:     entry.Domain,
			ListenMode: entry.ListenMode,
			ListenPort: entry.ListenPort,
			CertPEM:    string(certPEM),
			KeyPEM:     string(keyPEM),
			SubPrefix:  entry.SubPrefix,
		})
	}
	return proto.SyncMirrorsRequest{
		Mirrors:           items,
		SNIMux:            manifest.SNIMux,
		HAProxyMirrorPort: manifest.HAProxyMirrorPort,
	}, nil
}

func pruneStaleMirrorAssets(stateDir string, keep map[string]struct{}) {
	entries, err := os.ReadDir(stateDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if _, ok := keep[name]; ok {
			continue
		}
		if strings.HasPrefix(name, "mirror-") && (strings.HasSuffix(name, ".crt") || strings.HasSuffix(name, ".key")) {
			_ = os.Remove(filepath.Join(stateDir, name))
		}
	}
}
