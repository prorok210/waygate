package agent

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent/h2cgrpc"
	"github.com/prorok210/waygate/internal/proto"
)

type fakeGRPCUnaryFunc func(ctx context.Context, reqPayload []byte) ([]byte, error)

// startFakeH2CGRPCServer launches a real loopback HTTP/2 cleartext (h2c) gRPC server
// implementing the 5-byte length-prefixed framing and Grpc-Status/Grpc-Message trailers.
func startFakeH2CGRPCServer(t *testing.T, methods map[string]fakeGRPCUnaryFunc) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fn, ok := methods[r.URL.Path]
		if !ok {
			writeFakeGRPCError(w, h2cgrpc.CodeUnimplemented, "method not found: "+r.URL.Path)
			return
		}
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			writeFakeGRPCError(w, h2cgrpc.CodeInternal, err.Error())
			return
		}
		payload, err := h2cgrpc.UnframeMessage(rawBody, proto.DefaultMaxBodyBytes)
		if err != nil {
			writeFakeGRPCError(w, h2cgrpc.CodeInvalidArgument, err.Error())
			return
		}
		respPayload, callErr := fn(r.Context(), payload)
		if callErr != nil {
			code := h2cgrpc.CodeUnknown
			msg := callErr.Error()
			var st *h2cgrpc.StatusError
			if errors.As(callErr, &st) {
				code = st.Code
				msg = st.Message
			}
			writeFakeGRPCError(w, code, msg)
			return
		}
		framed, err := h2cgrpc.FrameMessage(respPayload)
		if err != nil {
			writeFakeGRPCError(w, h2cgrpc.CodeInternal, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/grpc")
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
	go func() {
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
	})
	return ln.Addr().String()
}

func writeFakeGRPCError(w http.ResponseWriter, code h2cgrpc.Code, msg string) {
	w.Header().Set("Content-Type", "application/grpc")
	w.Header().Set("Grpc-Status", strconv.FormatUint(uint64(code), 10))
	if msg != "" {
		w.Header().Set("Grpc-Message", h2cgrpc.EncodeGRPCMessage(msg))
	}
	w.WriteHeader(http.StatusOK)
}
