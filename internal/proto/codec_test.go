package proto

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGzipEncodeDecodeStrictLargePayloadAndZipBombDefense(t *testing.T) {
	t.Parallel()

	// >4 MiB valid JSON payload round-trips under MaxCoreConfigBodyBytes with gzip compression.
	bigPayload := ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       strings.Repeat("a", (5<<20)+128),
		ExpectedHash: strings.Repeat("0", 64),
	}
	raw, err := json.Marshal(bigPayload)
	require.NoError(t, err)
	require.Greater(t, int64(len(raw)), DefaultMaxBodyBytes)
	require.Less(t, int64(len(raw)), MaxCoreConfigBodyBytes)

	compressed, err := EncodeGzip(raw)
	require.NoError(t, err)
	require.Less(t, len(compressed), len(raw)/10, "compressible JSON should shrink significantly under gzip")

	var decoded ApplyCoreConfigRequest
	require.NoError(t, DecodeStrictWithEncoding(bytes.NewReader(compressed), "gzip", &decoded, MaxCoreConfigBodyBytes))
	assert.Equal(t, bigPayload.Config, decoded.Config)

	// Same compressed payload MUST fail closed when capped at DefaultMaxBodyBytes (zip-bomb defense).
	var cappedDst ApplyCoreConfigRequest
	err = DecodeStrictWithEncoding(bytes.NewReader(compressed), "gzip", &cappedDst, DefaultMaxBodyBytes)
	require.ErrorIs(t, err, ErrBodyTooLarge)

	// Unsupported Content-Encoding is rejected explicitly.
	err = DecodeStrictWithEncoding(bytes.NewReader(raw), "br", &cappedDst, MaxCoreConfigBodyBytes)
	require.ErrorIs(t, err, ErrUnsupportedEncoding)

	// Explicit identity encoding works cleanly.
	var identDst ApplyCoreConfigRequest
	require.NoError(t, DecodeStrictWithEncoding(bytes.NewReader(raw), "identity", &identDst, MaxCoreConfigBodyBytes))
	assert.Equal(t, bigPayload.ExpectedHash, identDst.ExpectedHash)

	// Streaming gzip input exceeding maxCompressed returns ErrBodyTooLarge even when decompressed JSON is small.
	var paddedGzip bytes.Buffer
	gw := gzip.NewWriter(&paddedGzip)
	gw.Extra = bytes.Repeat([]byte{1}, int(gzipMaxOverheadSlack)+4096)
	_, err = gw.Write([]byte(`{}`))
	require.NoError(t, err)
	require.NoError(t, gw.Close())
	var smallDst struct{}
	err = DecodeStrictWithEncoding(bytes.NewReader(paddedGzip.Bytes()), "gzip", &smallDst, 1024)
	require.ErrorIs(t, err, ErrBodyTooLarge)
}

func TestAcceptsGzipAndWriteJSONForRequest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		header string
		want   bool
	}{
		{"", false},
		{"gzip", true},
		{"deflate, gzip;q=0.5", true},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"gzip;q=0.5;ext=1", true},
		{"gzip;ext=1;q=0.5", true},
		{"gzip;ext=1;q=0", false},
		{"gzip;ext=1", true},
		{"br, identity", false},
		{"GZIP", true},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, PathHealth, nil)
		if tc.header != "" {
			req.Header.Set("Accept-Encoding", tc.header)
		}
		assert.Equal(t, tc.want, AcceptsGzip(req), "Accept-Encoding: %q", tc.header)
	}

	// Small response stays uncompressed even when client accepts gzip.
	smallReq := httptest.NewRequest(http.MethodGet, PathHealth, nil)
	smallReq.Header.Set("Accept-Encoding", "gzip")
	smallRec := httptest.NewRecorder()
	WriteJSONForRequest(smallRec, smallReq, http.StatusOK, ErrorResponse{Code: "ok", Error: "small"})
	assert.Empty(t, smallRec.Header().Get("Content-Encoding"))

	// Large response >= DefaultGzipThresholdBytes is gzip-compressed when accepted.
	largeReq := httptest.NewRequest(http.MethodGet, PathCoreConfig, nil)
	largeReq.Header.Set("Accept-Encoding", "gzip")
	largeRec := httptest.NewRecorder()
	largeVal := GetCoreConfigResponse{
		CoreType: CoreTypeSingbox,
		Config:   strings.Repeat("x", DefaultGzipThresholdBytes+4096),
	}
	WriteJSONForRequest(largeRec, largeReq, http.StatusOK, largeVal)
	assert.Equal(t, "gzip", largeRec.Header().Get("Content-Encoding"))
	assert.Equal(t, "Accept-Encoding", largeRec.Header().Get("Vary"))

	var got GetCoreConfigResponse
	require.NoError(t, DecodeStrictResponse(largeRec.Result(), &got, MaxCoreConfigBodyBytes))
	assert.Equal(t, largeVal.Config, got.Config)
}

func TestComputeUsersHashCanonical(t *testing.T) {
	t.Parallel()

	a := []InboundUsers{
		{
			Tag: "client-b",
			Users: []XrayUser{
				{UUID: "22222222-2222-4222-8222-222222222222", Email: "bob/main", Flow: "xtls-rprx-vision"},
				{UUID: "11111111-1111-4111-8111-111111111111", Email: "alice/main"},
			},
		},
		{Tag: "client-empty", Users: nil},
		{
			Tag: "client-a",
			Users: []XrayUser{
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
			},
		},
	}
	b := []InboundUsers{
		{
			Tag: "client-a",
			Users: []XrayUser{
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
			},
		},
		{
			Tag: "client-b",
			Users: []XrayUser{
				{UUID: "11111111-1111-4111-8111-111111111111", Email: "alice/main"},
				{UUID: "22222222-2222-4222-8222-222222222222", Email: "bob/main", Flow: "xtls-rprx-vision"},
			},
		},
	}
	hashA := ComputeUsersHash(a)
	hashB := ComputeUsersHash(b)
	require.Len(t, hashA, 64)
	assert.Equal(t, hashA, hashB)

	// Changing Flow or UUID must alter the hash.
	b[1].Users[1].Flow = ""
	assert.NotEqual(t, hashA, ComputeUsersHash(b))

	// Duplicate emails within a tag are deduplicated canonically.
	withDup := []InboundUsers{
		{
			Tag: "client-a",
			Users: []XrayUser{
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
			},
		},
	}
	withoutDup := []InboundUsers{
		{
			Tag: "client-a",
			Users: []XrayUser{
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
			},
		},
	}
	assert.Equal(t, ComputeUsersHash(withoutDup), ComputeUsersHash(withDup))

	// Duplicate emails with conflicting UUID or Flow must NOT collide with a single entry.
	dupConflictUUID := []InboundUsers{
		{
			Tag: "client-a",
			Users: []XrayUser{
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
				{UUID: "44444444-4444-4444-8444-444444444444", Email: "carol/main"},
			},
		},
	}
	dupConflictFlow := []InboundUsers{
		{
			Tag: "client-a",
			Users: []XrayUser{
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main"},
				{UUID: "33333333-3333-4333-8333-333333333333", Email: "carol/main", Flow: "xtls-rprx-vision"},
			},
		},
	}
	baseHash := ComputeUsersHash(withoutDup)
	assert.NotEqual(t, baseHash, ComputeUsersHash(dupConflictUUID))
	assert.NotEqual(t, baseHash, ComputeUsersHash(dupConflictFlow))
	assert.NotEqual(t, ComputeUsersHash(dupConflictUUID), ComputeUsersHash(dupConflictFlow))
}

func TestTunnelAgentClientGzipFallbackUsersHashCloseAndScale(t *testing.T) {
	t.Parallel()

	var (
		sawUsersHash atomic.Bool
		gzipReqs     atomic.Int32
		plainReqs    atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case PathHealth:
			sawUsersHash.Store(r.Header.Get(HeaderIncludeUsersHash) == "1")
			WriteJSON(w, http.StatusOK, HealthResponse{AgentVersion: "tunnel-test"})
		case PathCoreConfig:
			if r.Method == http.MethodPut {
				if r.Header.Get("Content-Encoding") == "gzip" {
					gzipReqs.Add(1)
					WriteError(w, http.StatusBadRequest, "bad_request", "invalid JSON: legacy agent")
					return
				}
				plainReqs.Add(1)
				var req ApplyCoreConfigRequest
				if err := DecodeStrictHTTP(r, &req, MaxCoreConfigBodyBytes); err != nil {
					WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
					return
				}
				WriteJSONForRequest(w, r, http.StatusOK, ApplyCoreConfigResponse{
					Applied:    true,
					CoreType:   req.CoreType,
					ConfigHash: req.ExpectedHash,
				})
				return
			}
			WriteJSONForRequest(w, r, http.StatusOK, GetCoreConfigResponse{
				CoreType: CoreTypeSingbox,
				Config:   strings.Repeat("x", (5<<20)+16),
			})
		case PathCoreConnectionsClose:
			var req CloseConnectionsRequest
			if err := DecodeStrictHTTP(r, &req, DefaultMaxBodyBytes); err != nil {
				WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			}
			WriteJSON(w, http.StatusOK, CloseConnectionsResponse{Closed: len(req.Emails)})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, err := NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}, 10*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	_, err = client.Health(ctx)
	require.NoError(t, err)
	assert.True(t, sawUsersHash.Load(), "tunnel client Health must send X-Waygate-Include-Users-Hash: 1")

	largeCfg := `{"pad":"` + strings.Repeat("m", 5<<20) + `"}`
	req := &ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       largeCfg,
		ExpectedHash: strings.Repeat("a", 64),
	}
	// First apply hits legacy 400 on gzip, retries uncompressed, and caches gzipReqDisabled.
	resp1, err := client.ApplyCoreConfig(ctx, req)
	require.NoError(t, err)
	assert.True(t, resp1.Applied)
	assert.Equal(t, int32(1), gzipReqs.Load())
	assert.Equal(t, int32(1), plainReqs.Load())

	// Second apply skips gzip immediately because fallback capability was remembered.
	resp2, err := client.ApplyCoreConfig(ctx, req)
	require.NoError(t, err)
	assert.True(t, resp2.Applied)
	assert.Equal(t, int32(1), gzipReqs.Load())
	assert.Equal(t, int32(2), plainReqs.Load())

	// >4 MiB response decodes cleanly under MaxCoreConfigBodyBytes with gzip.
	getResp, err := client.GetCoreConfig(ctx)
	require.NoError(t, err)
	assert.Len(t, getResp.Config, (5<<20)+16)

	// CloseConnections works over reverse-tunnel client.
	closeResp, err := client.CloseConnections(ctx, &CloseConnectionsRequest{Emails: []string{"alice/main"}})
	require.NoError(t, err)
	assert.Equal(t, 1, closeResp.Closed)
}

func TestShouldRetryUncompressedRejectsSemantic400Errors(t *testing.T) {
	t.Parallel()

	assert.True(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusBadRequest, Code: "bad_request"}, true, http.StatusBadRequest))
	assert.True(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusUnsupportedMediaType, Code: "unsupported_encoding"}, true, http.StatusUnsupportedMediaType))
	assert.False(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusBadRequest, Code: "invalid_config"}, true, http.StatusBadRequest))
	assert.False(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusBadRequest, Code: "invalid_request"}, true, http.StatusBadRequest))
	assert.False(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusBadRequest, Code: "protected_inbound"}, true, http.StatusBadRequest))
	assert.False(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusBadRequest, Code: "http_error"}, true, http.StatusBadRequest))
	assert.False(t, shouldRetryUncompressed(&APIError{StatusCode: http.StatusBadRequest, Code: "bad_request"}, false, http.StatusBadRequest))

	// End-to-end: semantic 400 errors must NOT retry uncompressed and must NOT latch gzipReqDisabled.
	var (
		errCode  atomic.Value
		gzipReqs atomic.Int32
		plainReq atomic.Int32
	)
	errCode.Store("invalid_config")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Encoding") == "gzip" {
			gzipReqs.Add(1)
		} else {
			plainReq.Add(1)
		}
		code, _ := errCode.Load().(string)
		WriteError(w, http.StatusBadRequest, code, "rejected")
	}))
	defer srv.Close()

	client, err := NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}, 10*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	req := &ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       `{"pad":"` + strings.Repeat("z", DefaultGzipThresholdBytes+1024) + `"}`,
		ExpectedHash: strings.Repeat("b", 64),
	}
	for _, code := range []string{"invalid_config", "invalid_request", "protected_inbound"} {
		errCode.Store(code)
		_, callErr := client.ApplyCoreConfig(context.Background(), req)
		require.Error(t, callErr)
		var apiErr *APIError
		require.ErrorAs(t, callErr, &apiErr)
		assert.Equal(t, code, apiErr.Code)
	}
	assert.Equal(t, int32(3), gzipReqs.Load(), "each semantic 400 must still send gzip without latching fallback")
	assert.Equal(t, int32(0), plainReq.Load(), "semantic 400 must not trigger uncompressed retry")
	assert.False(t, client.gzipReqDisabled.Load())
}
