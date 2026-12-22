package h2cgrpc

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUnaryHandler func(ctx context.Context, req []byte) ([]byte, error)

func startMockH2CGRPCServer(t *testing.T, handlers map[string]mockUnaryHandler, trailersOnlyErr bool) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, 2, r.ProtoMajor, "must arrive over HTTP/2 h2c")

		fn, ok := handlers[r.URL.Path]
		if !ok {
			writeGRPCTrailersOnlyError(w, CodeUnimplemented, "method not found: "+r.URL.Path)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeGRPCTrailersOnlyError(w, CodeInternal, "read body failed")
			return
		}
		payload, err := UnframeMessage(body, defaultMaxRecvBytes)
		if err != nil {
			writeGRPCTrailersOnlyError(w, CodeInvalidArgument, err.Error())
			return
		}

		respPayload, callErr := fn(r.Context(), payload)
		if callErr != nil {
			code := CodeUnknown
			msg := callErr.Error()
			var st *StatusError
			if errors.As(callErr, &st) {
				code = st.Code
				msg = st.Message
			}
			if trailersOnlyErr {
				writeGRPCTrailersOnlyError(w, code, msg)
				return
			}
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Add("Trailer", "Grpc-Status")
			w.Header().Add("Trailer", "Grpc-Message")
			w.WriteHeader(http.StatusOK)
			w.Header().Set("Grpc-Status", strconv.FormatUint(uint64(code), 10))
			w.Header().Set("Grpc-Message", EncodeGRPCMessage(msg))
			return
		}

		framed, err := FrameMessage(respPayload)
		if err != nil {
			writeGRPCTrailersOnlyError(w, CodeInternal, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Add("Trailer", "Grpc-Status")
		w.Header().Add("Trailer", "Grpc-Message")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(framed)
		w.Header().Set("Grpc-Status", "0")
	})

	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Handler:           mux,
		Protocols:         &protocols,
		ReadHeaderTimeout: 5 * time.Second,
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
	})
	return ln.Addr().String()
}

func writeGRPCTrailersOnlyError(w http.ResponseWriter, code Code, msg string) {
	w.Header().Set("Content-Type", "application/grpc")
	w.Header().Set("Grpc-Status", strconv.FormatUint(uint64(code), 10))
	if msg != "" {
		w.Header().Set("Grpc-Message", EncodeGRPCMessage(msg))
	}
	w.WriteHeader(http.StatusOK)
}

func TestWireCodecRoundTripAndEdgeCases(t *testing.T) {
	var buf []byte
	buf = AppendTag(buf, 1, WireBytes)
	buf = AppendString(buf, "alice@example.com")
	buf = AppendTag(buf, 2, WireVarint)
	buf = AppendVarint(buf, 123456789)
	buf = AppendTag(buf, 3, WireBytes)
	buf = AppendBytes(buf, []byte{0xde, 0xad, 0xbe, 0xef})
	// Unknown fixed64, fixed32, and nested group fields to test SkipFieldValue.
	buf = AppendTag(buf, 4, WireFixed64)
	buf = binary.LittleEndian.AppendUint64(buf, 42)
	buf = AppendTag(buf, 5, WireFixed32)
	buf = binary.LittleEndian.AppendUint32(buf, 7)
	buf = AppendTag(buf, 6, WireStartGroup)
	buf = AppendTag(buf, 1, WireVarint)
	buf = AppendVarint(buf, 99)
	buf = AppendTag(buf, 6, WireEndGroup)
	buf = AppendTag(buf, 7, WireVarint)
	neg := int64(-42)
	//nolint:gosec // intentional two's complement protobuf int64 test
	buf = AppendVarint(buf, uint64(neg))

	var gotStr string
	var gotU64 uint64
	var gotBytes []byte
	var gotNeg int64

	rem := buf
	for len(rem) > 0 {
		num, typ, n, err := ConsumeTag(rem)
		require.NoError(t, err)
		rem = rem[n:]
		switch num {
		case 1:
			require.Equal(t, WireBytes, typ)
			gotStr, n, err = ConsumeString(rem)
			require.NoError(t, err)
			rem = rem[n:]
		case 2:
			require.Equal(t, WireVarint, typ)
			gotU64, n, err = ConsumeVarint(rem)
			require.NoError(t, err)
			rem = rem[n:]
		case 3:
			require.Equal(t, WireBytes, typ)
			gotBytes, n, err = ConsumeBytes(rem)
			require.NoError(t, err)
			rem = rem[n:]
		case 7:
			require.Equal(t, WireVarint, typ)
			v, m, verr := ConsumeVarint(rem)
			require.NoError(t, verr)
			//nolint:gosec // intentional two's complement protobuf int64 test
			gotNeg = int64(v)
			rem = rem[m:]
		default:
			m, serr := SkipFieldValue(rem, num, typ)
			require.NoError(t, serr)
			rem = rem[m:]
		}
	}

	assert.Equal(t, "alice@example.com", gotStr)
	assert.Equal(t, uint64(123456789), gotU64)
	assert.Equal(t, []byte{0xde, 0xad, 0xbe, 0xef}, gotBytes)
	assert.Equal(t, int64(-42), gotNeg)

	// Truncated / malformed wire payloads fail closed.
	_, _, _, err := ConsumeTag([]byte{0x80})
	require.Error(t, err)
	_, _, _, err = ConsumeTag([]byte{0x00}) // field 0 invalid
	require.Error(t, err)
	_, _, err = ConsumeBytes([]byte{0x05, 0x01, 0x02}) // claims 5 bytes, only 2 present
	require.Error(t, err)
	_, _, err = ConsumeVarint([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	require.Error(t, err)
	_, err = SkipFieldValue([]byte{0x01}, 1, WireFixed64)
	require.Error(t, err)
	_, err = SkipFieldValue([]byte{0x01}, 1, WireFixed32)
	require.Error(t, err)
	_, err = SkipFieldValue(nil, 1, WireEndGroup)
	require.Error(t, err)
	_ = math.MaxInt64
}

func TestH2CClientInvokeRoundTripTrailersAndErrors(t *testing.T) {
	addr := startMockH2CGRPCServer(t, map[string]mockUnaryHandler{
		"/test.Svc/Echo": func(_ context.Context, req []byte) ([]byte, error) {
			return append([]byte("echo:"), req...), nil
		},
		"/test.Svc/Empty": func(_ context.Context, _ []byte) ([]byte, error) {
			return nil, nil
		},
		"/test.Svc/FailNotFound": func(_ context.Context, _ []byte) ([]byte, error) {
			return nil, NewStatusError(CodeNotFound, "user alice%20bob not found\nline2")
		},
	}, false)

	client, err := NewClient(addr, 1<<20)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Concurrent calls under -race verify safe HTTP/2 multiplexing.
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload := fmt.Appendf(nil, "msg-%d", idx)
			resp, invErr := client.Invoke(ctx, "/test.Svc/Echo", payload)
			if assert.NoError(t, invErr) {
				assert.Equal(t, append([]byte("echo:"), payload...), resp)
			}
		}(i)
	}
	wg.Wait()

	// Empty payload response round-trip.
	emptyResp, err := client.Invoke(ctx, "/test.Svc/Empty", nil)
	require.NoError(t, err)
	assert.Empty(t, emptyResp)

	// Non-OK status via HTTP/2 trailers with percent-encoding round-trip.
	_, err = client.Invoke(ctx, "/test.Svc/FailNotFound", nil)
	require.Error(t, err)
	code, ok := StatusCode(err)
	require.True(t, ok)
	assert.Equal(t, CodeNotFound, code)
	assert.Contains(t, err.Error(), "user alice%20bob not found\nline2")

	// Unimplemented method via Trailers-Only response.
	_, err = client.Invoke(ctx, "/test.Svc/Missing", nil)
	require.Error(t, err)
	code, ok = StatusCode(err)
	require.True(t, ok)
	assert.Equal(t, CodeUnimplemented, code)
}

func TestH2CClientFramingAndSizeGuards(t *testing.T) {
	// Compressed flag rejected.
	_, err := UnframeMessage([]byte{1, 0, 0, 0, 1, 'a'}, 1024)
	require.Error(t, err)
	// Truncated header rejected.
	_, err = UnframeMessage([]byte{0, 0, 0}, 1024)
	require.Error(t, err)
	// Truncated body rejected.
	_, err = UnframeMessage([]byte{0, 0, 0, 0, 4, 'a', 'b'}, 1024)
	require.Error(t, err)
	// Trailing garbage rejected.
	_, err = UnframeMessage([]byte{0, 0, 0, 0, 1, 'a', 'b'}, 1024)
	require.Error(t, err)
	// Oversized response rejected by client.
	addr := startMockH2CGRPCServer(t, map[string]mockUnaryHandler{
		"/test.Svc/Big": func(_ context.Context, _ []byte) ([]byte, error) {
			return make([]byte, 2048), nil
		},
	}, true)
	client, err := NewClient(addr, 128)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	_, err = client.Invoke(context.Background(), "/test.Svc/Big", nil)
	require.Error(t, err)
	code, ok := StatusCode(err)
	require.True(t, ok)
	assert.Equal(t, CodeResourceExhausted, code)
}

func TestH2CClientUnreachableMapsToUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	client, err := NewClient(closedAddr, 1<<20)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	_, err = client.Invoke(context.Background(), "/test.Svc/Echo", nil)
	require.Error(t, err)
	code, ok := StatusCode(err)
	require.True(t, ok)
	assert.Equal(t, CodeUnavailable, code)
}

func TestH2CClientDisableCompressionAndMidStreamTimeoutCancel(t *testing.T) {
	var (
		mu              sync.Mutex
		acceptEncodings []string
		headersFlushed  = make(chan struct{}, 2)
	)
	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Protocols:         &protocols,
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			acceptEncodings = append(acceptEncodings, r.Header.Get("Accept-Encoding"))
			mu.Unlock()

			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Trailer", "Grpc-Status, Grpc-Message")
			w.WriteHeader(http.StatusOK)
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			headersFlushed <- struct{}{}
			// Block until the client cancels or times out mid-stream (before body/trailers).
			<-r.Context().Done()
		}),
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		<-done
	})

	client, err := NewClient(ln.Addr().String(), 1<<20)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	// 1. Mid-stream deadline expiry after HTTP 200 headers flush must map to CodeDeadlineExceeded.
	timeoutCtx, timeoutCancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer timeoutCancel()
	_, err = client.Invoke(timeoutCtx, "/test.Svc/Hang", []byte("req"))
	require.Error(t, err)
	code, ok := StatusCode(err)
	require.True(t, ok)
	assert.Equal(t, CodeDeadlineExceeded, code)
	<-headersFlushed

	// 2. Mid-stream explicit cancellation after HTTP 200 headers flush must map to CodeCanceled.
	cancelCtx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, invErr := client.Invoke(cancelCtx, "/test.Svc/Hang", []byte("req"))
		errCh <- invErr
	}()
	<-headersFlushed
	cancel()
	err = <-errCh
	require.Error(t, err)
	code, ok = StatusCode(err)
	require.True(t, ok)
	assert.Equal(t, CodeCanceled, code)

	// 3. DisableCompression must prevent net/http from injecting Accept-Encoding: gzip.
	mu.Lock()
	gotEncodings := append([]string(nil), acceptEncodings...)
	mu.Unlock()
	require.Len(t, gotEncodings, 2)
	for _, enc := range gotEncodings {
		assert.Empty(t, enc, "DisableCompression must prevent net/http from sending Accept-Encoding: gzip")
	}
}
