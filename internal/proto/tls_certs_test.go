package proto

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTLSCertDomainSlugAndPaths(t *testing.T) {
	slug, err := TLSCertDomainSlug("Edge1.Example.COM")
	require.NoError(t, err)
	assert.Equal(t, "edge1.example.com", slug)

	certPath, keyPath, err := TLSCertPathsForDomain("", "Edge1.Example.COM")
	require.NoError(t, err)
	assert.Equal(t, DefaultTLSCertsDir+"/edge1.example.com.crt", certPath)
	assert.Equal(t, DefaultTLSCertsDir+"/edge1.example.com.key", keyPath)

	certPath, keyPath, err = TLSCertPathsForDomain("/etc/waygate/tls-certs/", "edge2.example.com")
	require.NoError(t, err)
	assert.Equal(t, "/etc/waygate/tls-certs/edge2.example.com.crt", certPath)
	assert.Equal(t, "/etc/waygate/tls-certs/edge2.example.com.key", keyPath)

	badDomains := []string{
		"",
		" edge.example.com ",
		"192.0.2.10",
		"2001:db8::1",
		"localhost",
		"*.example.com",
		"../etc/passwd",
		"edge.example.com:443",
		"https://edge.example.com",
	}
	for _, d := range badDomains {
		_, err := TLSCertDomainSlug(d)
		require.Errorf(t, err, "expected error for domain %q", d)
	}

	_, _, err = TLSCertPathsForDomain("relative/dir", "edge.example.com")
	require.Error(t, err)
	_, _, err = TLSCertPathsForDomain("/var/lib/../etc", "edge.example.com")
	require.Error(t, err)
	_, _, err = TLSCertPathsForDomain("/", "edge.example.com")
	require.Error(t, err)
}

func TestAgentClientSyncTLSCerts(t *testing.T) {
	var (
		received  SyncTLSCertsRequest
		decodeErr error
	)
	srv, tlsCfg, _ := setupMTLSAgentServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, PathTLSCertsSync, r.URL.Path)
		decodeErr = json.NewDecoder(r.Body).Decode(&received)
		WriteJSON(w, http.StatusOK, SyncTLSCertsResponse{
			Synced: []SyncedTLSCertInfo{{
				Domain:            received.Certs[0].Domain,
				CertPath:          "/var/lib/waygate-agent/tls-certs/edge1.example.com.crt",
				KeyPath:           "/var/lib/waygate-agent/tls-certs/edge1.example.com.key",
				FingerprintSHA256: strings.Repeat("a", 64),
				Changed:           true,
			}},
			Changed:      true,
			CoreReloaded: true,
		})
	}))
	defer srv.Close()

	client, err := NewAgentClient(srv.URL, tlsCfg, 0)
	require.NoError(t, err)

	resp, err := client.SyncTLSCerts(context.Background(), &SyncTLSCertsRequest{
		Certs: []TLSCertSyncItem{{
			Domain:  "EDGE1.example.com",
			CertPEM: "CERT",
			KeyPEM:  "KEY",
		}},
	})
	require.NoError(t, err)
	require.NoError(t, decodeErr)
	require.Len(t, resp.Synced, 1)
	assert.Equal(t, "edge1.example.com", received.Certs[0].Domain)
	assert.True(t, resp.Changed)
	assert.True(t, resp.CoreReloaded)

	_, err = client.SyncTLSCerts(context.Background(), &SyncTLSCertsRequest{
		Certs: []TLSCertSyncItem{{
			Domain:  "192.0.2.1",
			CertPEM: "CERT",
			KeyPEM:  "KEY",
		}},
	})
	require.ErrorIs(t, err, ErrInvalidRequest)

	_ = httptest.NewRecorder()
}
