package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
)

const (
	sseSessionCheckTimeout          = 2 * time.Second
	defaultSSESessionReverifyPeriod = 2 * time.Minute
)

type sseSessionCheckStatus uint8

const (
	sseSessionCheckExpired sseSessionCheckStatus = iota
	sseSessionCheckActive
	sseSessionCheckFailed
)

type sseSessionExpiryCheck func(ctx context.Context, now time.Time) (nextExpiresAt time.Time, status sseSessionCheckStatus)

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
	streamSSELoop(r.Context(), w, rc, s.sseHub, client, s.now, s.makeSSESessionExpiryCheck(ac))
}

func (s *Server) makeSSESessionExpiryCheck(ac *auth.AuthContext) sseSessionExpiryCheck {
	if ac == nil || ac.IsPAT || s == nil || s.store == nil || ac.Session.TokenHash == "" {
		return nil
	}
	tokenHash := ac.Session.TokenHash
	sessionID := ac.Session.ID
	adminID := ac.Admin.ID
	var maxTTL time.Duration
	if s.auth != nil {
		maxTTL = s.auth.SessionMaxTTL()
	}
	return func(ctx context.Context, now time.Time) (time.Time, sseSessionCheckStatus) {
		checkCtx, cancel := context.WithTimeout(ctx, sseSessionCheckTimeout)
		defer cancel()
		sess, err := s.store.GetSessionByTokenHash(checkCtx, tokenHash)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return time.Time{}, sseSessionCheckExpired
			}
			s.effectiveLogger().Warn("sse session expiry check failed; closing stream", "admin_id", adminID, "session_id", sessionID, "err", err)
			return time.Time{}, sseSessionCheckFailed
		}
		if !isSSESessionActive(sess, sessionID, adminID, now, maxTTL) {
			return time.Time{}, sseSessionCheckExpired
		}
		return sess.ExpiresAt.UTC(), sseSessionCheckActive
	}
}

func isSSESessionActive(sess *store.Session, sessionID, adminID int64, now time.Time, maxTTL time.Duration) bool {
	if sess == nil || sess.ID != sessionID || sess.AdminID != adminID || !now.Before(sess.ExpiresAt) {
		return false
	}
	if maxTTL > 0 && !sess.CreatedAt.IsZero() && !now.Before(sess.CreatedAt.Add(maxTTL)) {
		return false
	}
	return true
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

func rearmSSEExpiryTimer(timer *time.Timer, rem time.Duration) (*time.Timer, <-chan time.Time) {
	if timer == nil {
		t := time.NewTimer(rem)
		return t, t.C
	}
	timer.Reset(rem)
	return timer, timer.C
}

func emitSSEEvictionIfReason(w http.ResponseWriter, rc *http.ResponseController, client *SSEClient, timeout time.Duration) {
	if reason := client.DisconnectReason(); reason != "" {
		writeSSESessionExpired(w, rc, reason, timeout)
	}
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

type sseExpiryTracker struct {
	nowFn            func() time.Time
	checkExpiry      sseSessionExpiryCheck
	expiresAt        time.Time
	reverifyInterval time.Duration
	lastCheckedAt    time.Time
	timer            *time.Timer
	ch               <-chan time.Time
}

func newSSEExpiryTracker(client *SSEClient, nowFn func() time.Time, checkExpiry sseSessionExpiryCheck) (*sseExpiryTracker, bool) {
	return newSSEExpiryTrackerWithReverify(client, nowFn, checkExpiry, defaultSSESessionReverifyPeriod)
}

func newSSEExpiryTrackerWithReverify(client *SSEClient, nowFn func() time.Time, checkExpiry sseSessionExpiryCheck, reverifyInterval time.Duration) (*sseExpiryTracker, bool) {
	timer, ch, alreadyExpired := initSSEExpiryTimer(client, nowFn)
	return &sseExpiryTracker{
		nowFn:            nowFn,
		checkExpiry:      checkExpiry,
		expiresAt:        client.ExpiresAt(),
		reverifyInterval: reverifyInterval,
		lastCheckedAt:    nowFn(),
		timer:            timer,
		ch:               ch,
	}, alreadyExpired
}

func (tr *sseExpiryTracker) stop() {
	if tr.timer != nil {
		tr.timer.Stop()
	}
}

func (tr *sseExpiryTracker) handle(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, frameTimeout time.Duration) bool {
	if tr.expiresAt.IsZero() {
		return false
	}
	now := tr.nowFn()
	dueForReverify := tr.checkExpiry != nil && tr.reverifyInterval > 0 && !tr.lastCheckedAt.IsZero() && now.Sub(tr.lastCheckedAt) >= tr.reverifyInterval
	if now.Before(tr.expiresAt) && !dueForReverify {
		return false
	}
	if tr.checkExpiry == nil {
		writeSSESessionExpired(w, rc, "session_expired", frameTimeout)
		return true
	}
	tr.lastCheckedAt = now
	nextExp, status := tr.checkExpiry(ctx, now)
	if status == sseSessionCheckFailed {
		return true
	}
	if status != sseSessionCheckActive || !now.Before(nextExp) {
		writeSSESessionExpired(w, rc, "session_expired", frameTimeout)
		return true
	}
	if !nextExp.UTC().Equal(tr.expiresAt) {
		tr.expiresAt = nextExp.UTC()
		tr.timer, tr.ch = rearmSSEExpiryTimer(tr.timer, tr.expiresAt.Sub(now))
	}
	return false
}

func (tr *sseExpiryTracker) writeKeepalive(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, frameTimeout time.Duration) bool {
	return !tr.handle(ctx, w, rc, frameTimeout) && writeSSEFrame(w, rc, []byte(": keepalive\n\n"), frameTimeout)
}

func streamSSELoop(
	ctx context.Context,
	w http.ResponseWriter,
	rc *http.ResponseController,
	hub *SSEHub,
	client *SSEClient,
	nowFn func() time.Time,
	checkExpiry sseSessionExpiryCheck,
) {
	if nowFn == nil {
		nowFn = hub.now
	}
	ticker := time.NewTicker(hub.HeartbeatInterval())
	defer ticker.Stop()
	frameTimeout := hub.FrameWriteTimeout()

	exp, alreadyExpired := newSSEExpiryTracker(client, nowFn, checkExpiry)
	defer exp.stop()
	if alreadyExpired && exp.handle(ctx, w, rc, frameTimeout) {
		return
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
		case <-exp.ch:
			if exp.handle(ctx, w, rc, frameTimeout) {
				return
			}
		case frame := <-client.ch:
			if !writeSSEFrame(w, rc, frame, frameTimeout) {
				return
			}
		case <-ticker.C:
			if !exp.writeKeepalive(ctx, w, rc, frameTimeout) {
				return
			}
		}
	}
}
