package proto

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
}
