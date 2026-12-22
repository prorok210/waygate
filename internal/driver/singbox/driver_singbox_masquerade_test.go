package singbox_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxDriverRenderMasqueradeVariants(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)

	tests := []struct {
		name       string
		masquerade string
		want       any
		omit       bool
	}{
		{
			name:       "omitted when empty",
			masquerade: `""`,
			omit:       true,
		},
		{
			name:       "legacy https string",
			masquerade: `"https://example.com"`,
			want:       "https://example.com",
		},
		{
			name:       "local file URL string",
			masquerade: `"file:///var/lib/waygate-agent/masquerade/cover-site"`,
			want:       "file:///var/lib/waygate-agent/masquerade/cover-site",
		},
		{
			name:       "structured file object",
			masquerade: `{"type":"file","directory":"/var/lib/waygate-agent/masquerade/cover-site"}`,
			want: map[string]any{
				"type":      "file",
				"directory": "/var/lib/waygate-agent/masquerade/cover-site",
			},
		},
		{
			name:       "structured proxy object with rewrite_host",
			masquerade: `{"type":"proxy","url":"https://example.com","rewrite_host":true}`,
			want: map[string]any{
				"type":         "proxy",
				"url":          "https://example.com",
				"rewrite_host": true,
			},
		},
		{
			name:       "structured string object",
			masquerade: `{"type":"string","status_code":200,"headers":{"Content-Type":"text/plain"},"content":"ok"}`,
			want: map[string]any{
				"type":        "string",
				"status_code": float64(200),
				"headers":     map[string]any{"Content-Type": "text/plain"},
				"content":     "ok",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfgJSON := `{
				"client_inbounds": [{
					"tag": "hy2-443",
					"protocol": "hysteria2",
					"port": 443,
					"tls_cert_file": "/etc/ssl/certs/node.pem",
					"tls_key_file": "/etc/ssl/private/node.key",
					"tls_sni": "hy2.example.com",
					"masquerade": ` + tc.masquerade + `
				}]
			}`
			norm, err := drv.NormalizeCoreConfig(cfgJSON)
			require.NoError(t, err)

			state := topology.ClusterState{
				Nodes: []topology.NodeConfig{{
					ID:                1,
					Name:              "sb-1",
					Enabled:           true,
					CoreType:          core.CoreTypeSingbox,
					PublicIPv4:        "198.51.100.10",
					RealityMode:       topology.RealityModeExternal,
					RealitySNI:        "cdn.example.com",
					RealityDest:       "cdn.example.com:443",
					RealityPrivateKey: priv,
					RealityPublicKey:  pub,
					RealityShortID:    "a1b2c3d4",
					CoreConfigJSON:    norm,
				}},
				Chains: []topology.ChainConfig{{
					ID: 1, Name: "c-hy2", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-443",
					Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
				}},
				Bindings: []topology.SubscriptionBinding{{
					ChainID: 1, ClientUUID: "11111111-2222-4333-8444-555555555555",
					XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true,
				}},
			}

			rendered, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-1"})
			require.NoError(t, err)

			var wireDoc map[string]any
			require.NoError(t, json.Unmarshal(rendered.WireConfig, &wireDoc))
			inbs := sliceOfMaps(wireDoc["inbounds"])
			require.Len(t, inbs, 1)
			got, exists := inbs[0]["masquerade"]
			if tc.omit {
				assert.False(t, exists)
				return
			}
			assert.True(t, exists)
			assert.Equal(t, tc.want, got)

			var redactedDoc map[string]any
			require.NoError(t, json.Unmarshal(rendered.RedactedWireConfig, &redactedDoc))
			redInbs := sliceOfMaps(redactedDoc["inbounds"])
			require.Len(t, redInbs, 1)
			assert.Equal(t, tc.want, redInbs[0]["masquerade"])
		})
	}
}

func TestSingboxCheckMasqueradeVariants(t *testing.T) {
	bin := os.Getenv("WAYGATE_TEST_SINGBOX_BIN")
	if bin == "" {
		var err error
		bin, err = exec.LookPath("sing-box")
		if err != nil {
			t.Skip("sing-box binary not installed; set WAYGATE_TEST_SINGBOX_BIN to run live sing-box check")
		}
	}

	tmpDir := t.TempDir()
	coverDir := filepath.Join(topology.MasqueradeRootDir, "test-cover-site")
	hasCoverDir := false
	if mkErr := os.MkdirAll(coverDir, 0o700); mkErr == nil {
		if wErr := os.WriteFile(filepath.Join(coverDir, "index.html"), []byte("<h1>ok</h1>"), 0o600); wErr == nil {
			hasCoverDir = true
			t.Cleanup(func() { _ = os.RemoveAll(coverDir) })
		}
	}

	certPath, keyPath := writeTestSelfSignedCert(t, tmpDir)
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)

	variants := []struct {
		name       string
		masquerade string
		needsDir   bool
	}{
		{name: "file_url", masquerade: `"file://` + filepath.ToSlash(coverDir) + `"`, needsDir: true},
		{name: "file_obj", masquerade: `{"type":"file","directory":"` + filepath.ToSlash(coverDir) + `"}`, needsDir: true},
		{name: "proxy_obj", masquerade: `{"type":"proxy","url":"https://example.com","rewrite_host":true}`},
		{name: "string_obj", masquerade: `{"type":"string","status_code":200,"headers":{"Content-Type":"text/plain"},"content":"ok"}`},
	}

	for _, tc := range variants {
		t.Run(tc.name, func(t *testing.T) {
			if tc.needsDir && !hasCoverDir {
				t.Skip("masquerade root directory is not writable in this environment")
			}
			cfgJSON := `{
				"client_inbounds": [{
					"tag": "hy2-443",
					"protocol": "hysteria2",
					"port": 443,
					"tls_cert_file": "` + filepath.ToSlash(certPath) + `",
					"tls_key_file": "` + filepath.ToSlash(keyPath) + `",
					"tls_sni": "hy2.example.com",
					"masquerade": ` + tc.masquerade + `
				}]
			}`
			state := topology.ClusterState{
				Nodes: []topology.NodeConfig{{
					ID: 1, Name: "sb-1", Enabled: true, CoreType: core.CoreTypeSingbox,
					PublicIPv4: "198.51.100.10", RealityMode: topology.RealityModeExternal,
					RealitySNI: "cdn.example.com", RealityDest: "cdn.example.com:443",
					RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: "a1b2c3d4",
					CoreConfigJSON: cfgJSON,
				}},
				Chains: []topology.ChainConfig{{
					ID: 1, Name: "c-hy2", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-443",
					Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
				}},
				Bindings: []topology.SubscriptionBinding{{
					ChainID: 1, ClientUUID: "11111111-2222-4333-8444-555555555555",
					XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true,
				}},
			}
			rendered, err := drv.Render(core.RenderContext{State: state, NodeName: "sb-1"})
			require.NoError(t, err)

			cfgPath := filepath.Join(tmpDir, tc.name+".json")
			require.NoError(t, os.WriteFile(cfgPath, rendered.WireConfig, 0o600))

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			//nolint:gosec // test explicitly executes user-selected or PATH-resolved sing-box binary on temp config
			out, err := exec.CommandContext(ctx, bin, "check", "-c", cfgPath).CombinedOutput()
			require.NoError(t, err, "sing-box check failed: %s", string(out))
		})
	}
}

func writeTestSelfSignedCert(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "hy2.example.com"},
		DNSNames:     []string{"hy2.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)

	certPath = filepath.Join(dir, "cert.pem")
	keyPath = filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certPath, keyPath
}
