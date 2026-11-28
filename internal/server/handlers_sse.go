package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) routeEventsStream(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	client, err := s.sseHub.Subscribe()
	if err != nil {
		if errors.Is(err, ErrSSETooManyClients) {
			w.Header().Set("Retry-After", strconv.Itoa(DefaultSSERetryAfterSec))
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many active event stream connections")
			return
		}
		writeServiceUnavailable(w, "event stream is shutting down")
		return
	}
	defer s.sseHub.Unsubscribe(client)

	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to initialize event stream")
		return
	}

	h := w.Header()
	setBaseSecurityHeaders(h)
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if !writeSSEPrelude(w, rc, s.sseHub.RetryMS(), s.sseHub.FrameWriteTimeout()) {
		return
	}
	streamSSELoop(r.Context(), w, rc, s.sseHub, client)
}

func writeSSEPrelude(w http.ResponseWriter, rc *http.ResponseController, retryMS int, frameWriteTimeout time.Duration) bool {
	prelude := fmt.Sprintf("retry: %d\n\n: connected\n\n", retryMS)
	return writeSSEFrame(w, rc, []byte(prelude), frameWriteTimeout)
}

func writeSSEFrame(w http.ResponseWriter, rc *http.ResponseController, frame []byte, timeout time.Duration) bool {
	if timeout > 0 {
		if err := rc.SetWriteDeadline(time.Now().Add(timeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
	}
	if _, err := w.Write(frame); err != nil {
		return false
	}
	if err := rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return false
	}
	if timeout > 0 {
		if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
	}
	return true
}

func streamSSELoop(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, hub *SSEHub, client *SSEClient) {
	ticker := time.NewTicker(hub.HeartbeatInterval())
	defer ticker.Stop()
	frameTimeout := hub.FrameWriteTimeout()

	for {
		select {
		case <-ctx.Done():
			return
		case <-hub.Done():
			return
		case <-client.evicted:
			return
		default:
		}

		select {
		case <-ctx.Done():
			return
		case <-hub.Done():
			return
		case <-client.evicted:
			return
		case frame := <-client.ch:
			if !writeSSEFrame(w, rc, frame, frameTimeout) {
				return
			}
		case <-ticker.C:
			if !writeSSEFrame(w, rc, []byte(": keepalive\n\n"), frameTimeout) {
				return
			}
		}
	}
}
