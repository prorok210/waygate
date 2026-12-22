package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) routeEventsStream(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	client, err := s.sseHub.SubscribeWithMeta(SSEClientMeta{
		AdminID:   ac.Admin.ID,
		SessionID: ac.Session.ID,
		ExpiresAt: ac.Session.ExpiresAt,
	})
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
	streamSSELoop(r.Context(), w, rc, s.sseHub, client, s.now)
}

func writeSSEPrelude(w http.ResponseWriter, rc *http.ResponseController, retryMS int, frameWriteTimeout time.Duration) bool {
	prelude := fmt.Sprintf("retry: %d\n\n: connected\n\n", retryMS)
	return writeSSEFrame(w, rc, []byte(prelude), frameWriteTimeout)
}

func writeSSESessionExpired(w http.ResponseWriter, rc *http.ResponseController, reason string, timeout time.Duration) {
	if reason == "" {
		reason = "session_expired"
	}
	payload, err := json.Marshal(struct {
		Reason string `json:"reason"`
	}{Reason: reason})
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", SSEEventSessionExpired, payload))
	_ = writeSSEFrame(w, rc, frame, timeout)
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

func initSSEExpiryTimer(client *SSEClient, nowFn func() time.Time) (*time.Timer, <-chan time.Time, bool) {
	exp := client.ExpiresAt()
	if exp.IsZero() {
		return nil, nil, false
	}
	rem := exp.Sub(nowFn())
	if rem <= 0 {
		return nil, nil, true
	}
	t := time.NewTimer(rem)
	return t, t.C, false
}

func emitSSEEvictionIfReason(w http.ResponseWriter, rc *http.ResponseController, client *SSEClient, timeout time.Duration) {
	if reason := client.DisconnectReason(); reason != "" {
		writeSSESessionExpired(w, rc, reason, timeout)
	}
}

func isSSEClientExpired(client *SSEClient, nowFn func() time.Time) bool {
	exp := client.ExpiresAt()
	return !exp.IsZero() && !nowFn().Before(exp)
}

func sseControlExited(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, hub *SSEHub, client *SSEClient, timeout time.Duration) bool {
	select {
	case <-ctx.Done():
		return true
	case <-hub.Done():
		return true
	case <-client.evicted:
		emitSSEEvictionIfReason(w, rc, client, timeout)
		return true
	default:
		return false
	}
}

func streamSSELoop(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, hub *SSEHub, client *SSEClient, nowFn func() time.Time) {
	if nowFn == nil {
		nowFn = hub.now
	}
	ticker := time.NewTicker(hub.HeartbeatInterval())
	defer ticker.Stop()
	frameTimeout := hub.FrameWriteTimeout()

	expiryTimer, expiryCh, alreadyExpired := initSSEExpiryTimer(client, nowFn)
	if alreadyExpired {
		writeSSESessionExpired(w, rc, "session_expired", frameTimeout)
		return
	}
	if expiryTimer != nil {
		defer expiryTimer.Stop()
	}

	for {
		if sseControlExited(ctx, w, rc, hub, client, frameTimeout) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-hub.Done():
			return
		case <-client.evicted:
			emitSSEEvictionIfReason(w, rc, client, frameTimeout)
			return
		case <-expiryCh:
			writeSSESessionExpired(w, rc, "session_expired", frameTimeout)
			return
		case frame := <-client.ch:
			if !writeSSEFrame(w, rc, frame, frameTimeout) {
				return
			}
		case <-ticker.C:
			if isSSEClientExpired(client, nowFn) {
				writeSSESessionExpired(w, rc, "session_expired", frameTimeout)
				return
			}
			if !writeSSEFrame(w, rc, []byte(": keepalive\n\n"), frameTimeout) {
				return
			}
		}
	}
}
