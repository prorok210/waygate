package proto

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentClientSelfUpdateValidationAndRoundTrip(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, PathSelfUpdate, r.URL.Path)

		var req SelfUpdateRequest
		if !assert.NoError(t, DecodeStrictHTTP(r, &req, DefaultMaxBodyBytes)) {
			http.Error(w, "decode failed", http.StatusBadRequest)
			return
		}
		assert.Equal(t, "v1.4.2", req.Version)
		assert.True(t, req.Restart)

		WriteJSON(w, http.StatusOK, SelfUpdateResponse{
			Updated:          true,
			PreviousVersion:  "v1.4.1",
			Version:          req.Version,
			BinaryPath:       "/usr/local/bin/waygate-agent",
			BackupPath:       "/usr/local/bin/waygate-agent.prev",
			RestartScheduled: true,
		})
	}))
	defer srv.Close()

	tr, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	client, err := NewAgentClient(srv.URL, &tls.Config{
		MinVersion: tls.VersionTLS13,
		RootCAs:    tr.TLSClientConfig.RootCAs,
	}, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	// Validation rejects nil, whitespace-padded, and traversal versions before hitting the network.
	_, err = client.SelfUpdate(context.Background(), nil)
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.SelfUpdate(context.Background(), &SelfUpdateRequest{Version: " v1.4.2"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.SelfUpdate(context.Background(), &SelfUpdateRequest{Version: "../v1.4.2"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	_, err = client.SelfUpdate(context.Background(), &SelfUpdateRequest{Version: "v1.4.2/bad"})
	require.ErrorIs(t, err, ErrInvalidRequest)

	resp, err := client.SelfUpdate(context.Background(), &SelfUpdateRequest{
		Version: "v1.4.2",
		Restart: true,
	})
	require.NoError(t, err)
	assert.True(t, resp.Updated)
	assert.Equal(t, "v1.4.1", resp.PreviousVersion)
	assert.Equal(t, "v1.4.2", resp.Version)
	assert.True(t, resp.RestartScheduled)

	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	var decoded SelfUpdateResponse
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, *resp, decoded)
}
