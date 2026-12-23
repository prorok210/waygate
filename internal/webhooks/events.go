// Package webhooks implements HMAC-SHA256 signed outbound event webhooks with
// strict SSRF/DNS-rebinding protection and a PostgreSQL-backed retry queue.
package webhooks

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Canonical outbound event webhook type identifiers.
const (
	EventNodeOnline          = "node.online"
	EventNodeOffline         = "node.offline"
	EventAlertFired          = "alert.fired"
	EventAlertResolved       = "alert.resolved"
	EventUserCreated         = "user.created"
	EventUserDeleted         = "user.deleted"
	EventSubscriptionCreated = "subscription.created"
	EventSubscriptionDeleted = "subscription.deleted"
	EventNodeCertRotated     = "node.cert_rotated"
	EventNodeCertRevoked     = "node.cert_revoked"
	EventClusterApplyFailed  = "cluster.apply_failed"

	// EventTest is sent on demand by POST /api/v1/webhooks/{id}/test.
	// It is not required in a webhook's subscribed events list.
	EventTest = "webhook.test"
)

var subscribableEvents = []string{
	EventNodeOnline,
	EventNodeOffline,
	EventAlertFired,
	EventAlertResolved,
	EventUserCreated,
	EventUserDeleted,
	EventSubscriptionCreated,
	EventSubscriptionDeleted,
	EventNodeCertRotated,
	EventNodeCertRevoked,
	EventClusterApplyFailed,
}

var subscribableEventSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(subscribableEvents))
	for _, ev := range subscribableEvents {
		m[ev] = struct{}{}
	}
	return m
}()

// AllEventTypes returns a copy of the canonical list of subscribable event types.
func AllEventTypes() []string {
	return slices.Clone(subscribableEvents)
}

// IsValidEventType reports whether eventType is a known subscribable event type.
func IsValidEventType(eventType string) bool {
	_, ok := subscribableEventSet[strings.TrimSpace(eventType)]
	return ok
}

// ValidateEvents validates, trims, and deduplicates webhook event subscriptions.
func ValidateEvents(events []string) ([]string, error) {
	if len(events) == 0 {
		return nil, errors.New("at least one event type is required")
	}
	seen := make(map[string]struct{}, len(events))
	out := make([]string, 0, len(events))
	for _, raw := range events {
		ev := strings.TrimSpace(raw)
		if !IsValidEventType(ev) {
			return nil, fmt.Errorf("unknown webhook event type %q", ev)
		}
		if _, dup := seen[ev]; dup {
			continue
		}
		seen[ev] = struct{}{}
		out = append(out, ev)
	}
	return out, nil
}

// EventEnvelope is the JSON body signed and delivered to outbound webhook receivers.
type EventEnvelope struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}

// NewEventID returns a random RFC 4122 version 4 UUID string.
func NewEventID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("webhooks: generate event id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	var out [36]byte
	hex.Encode(out[0:8], b[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], b[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], b[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], b[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], b[10:16])
	return string(out[:]), nil
}
