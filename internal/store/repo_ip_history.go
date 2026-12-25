package store

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// SubscriptionIPObservation represents a single observed client IP sighting for a subscription xray_email.
// When Heartbeat is true, an existing (subscription, ip) row refreshes last_seen_at / last_node_id
// without incrementing seen_count.
type SubscriptionIPObservation struct {
	XrayEmail  string
	IP         string
	NodeID     int64
	ObservedAt time.Time
	Heartbeat  bool
}

// SubscriptionIPHistoryEntry represents a persisted per-subscription client IP history record.
type SubscriptionIPHistoryEntry struct {
	ID               int64
	SubscriptionID   int64
	SubscriptionName string
	XrayEmail        string
	IP               string
	LastNodeID       *int64
	LastNodeName     string
	FirstSeenAt      time.Time
	LastSeenAt       time.Time
	SeenCount        int64
}

// DefaultIPHistoryPageLimit is the default page size for IP history listings.
const (
	DefaultIPHistoryPageLimit = 50
	MaxIPHistoryPageLimit     = 200
)

func normalizeIPHistoryPage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = DefaultIPHistoryPageLimit
	}
	if limit > MaxIPHistoryPageLimit {
		limit = MaxIPHistoryPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func scanSubscriptionIPHistory(scanner pgx.Row) (SubscriptionIPHistoryEntry, error) {
	var e SubscriptionIPHistoryEntry
	if err := scanner.Scan(
		&e.ID,
		&e.SubscriptionID,
		&e.SubscriptionName,
		&e.XrayEmail,
		&e.IP,
		&e.LastNodeID,
		&e.LastNodeName,
		&e.FirstSeenAt,
		&e.LastSeenAt,
		&e.SeenCount,
	); err != nil {
		return SubscriptionIPHistoryEntry{}, err
	}
	e.FirstSeenAt = utcTime(e.FirstSeenAt)
	e.LastSeenAt = utcTime(e.LastSeenAt)
	return e, nil
}

func deduplicateIPObservations(observations []SubscriptionIPObservation) (sightings, heartbeats []SubscriptionIPObservation) {
	type obsKey struct {
		email string
		ip    string
	}
	dedup := make(map[obsKey]SubscriptionIPObservation, len(observations))
	for _, obs := range observations {
		email := strings.TrimSpace(obs.XrayEmail)
		if email == "" {
			continue
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(obs.IP))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if addr.IsLoopback() || addr.IsUnspecified() {
			continue
		}
		ts := obs.ObservedAt.UTC()
		if ts.IsZero() {
			ts = time.Now().UTC()
		}
		norm := SubscriptionIPObservation{
			XrayEmail:  email,
			IP:         addr.String(),
			NodeID:     obs.NodeID,
			ObservedAt: ts,
			Heartbeat:  obs.Heartbeat,
		}
		key := obsKey{email: norm.XrayEmail, ip: norm.IP}
		prev, exists := dedup[key]
		if !exists {
			dedup[key] = norm
			continue
		}
		// A non-heartbeat sighting takes precedence over a heartbeat in the same batch.
		if !norm.Heartbeat {
			prev.Heartbeat = false
		}
		if norm.ObservedAt.After(prev.ObservedAt) || (norm.ObservedAt.Equal(prev.ObservedAt) && norm.NodeID > prev.NodeID) {
			prev.ObservedAt = norm.ObservedAt
			prev.NodeID = norm.NodeID
		}
		dedup[key] = prev
	}
	for _, obs := range dedup {
		if obs.Heartbeat {
			heartbeats = append(heartbeats, obs)
		} else {
			sightings = append(sightings, obs)
		}
	}
	return sightings, heartbeats
}

func (s *Store) upsertIPObservationBatch(ctx context.Context, batch []SubscriptionIPObservation, incrementSeen bool) (int64, error) {
	if len(batch) == 0 {
		return 0, nil
	}
	emails := make([]string, len(batch))
	ips := make([]string, len(batch))
	nodeIDs := make([]int64, len(batch))
	observedAt := make([]time.Time, len(batch))
	for i, obs := range batch {
		emails[i] = obs.XrayEmail
		ips[i] = obs.IP
		nodeIDs[i] = obs.NodeID
		observedAt[i] = obs.ObservedAt
	}

	seenUpdate := "subscription_ip_history.seen_count"
	if incrementSeen {
		seenUpdate = "subscription_ip_history.seen_count + 1"
	}

	tag, err := s.pool.Exec(ctx, `
		INSERT INTO subscription_ip_history (
			subscription_id, ip, last_node_id, first_seen_at, last_seen_at, seen_count
		)
		SELECT
			s.id,
			v.ip,
			n.id,
			v.observed_at,
			v.observed_at,
			1
		FROM UNNEST($1::text[], $2::text[], $3::bigint[], $4::timestamptz[])
			AS v(xray_email, ip, node_id, observed_at)
		JOIN subscriptions s ON s.xray_email = v.xray_email
		LEFT JOIN nodes n ON n.id = NULLIF(v.node_id, 0)
		ON CONFLICT (subscription_id, ip) DO UPDATE
		SET last_seen_at = GREATEST(subscription_ip_history.last_seen_at, EXCLUDED.last_seen_at),
		    first_seen_at = LEAST(subscription_ip_history.first_seen_at, EXCLUDED.first_seen_at),
		    last_node_id = CASE
		        WHEN EXCLUDED.last_seen_at >= subscription_ip_history.last_seen_at AND EXCLUDED.last_node_id IS NOT NULL
		            THEN EXCLUDED.last_node_id
		        ELSE subscription_ip_history.last_node_id
		    END,
		    seen_count = `+seenUpdate,
		emails, ips, nodeIDs, observedAt,
	)
	if err != nil {
		return 0, mapDBError("store: record subscription ip observations", err)
	}
	return tag.RowsAffected(), nil
}

// RecordSubscriptionIPObservations upserts a batch of observed client IP sightings
// using batched UNNEST SQL statements. Unknown subscriptions are ignored cleanly, and
// missing/deleted node IDs degrade to NULL last_node_id without failing the batch.
func (s *Store) RecordSubscriptionIPObservations(ctx context.Context, observations []SubscriptionIPObservation) (int64, error) {
	if len(observations) == 0 {
		return 0, nil
	}
	sightings, heartbeats := deduplicateIPObservations(observations)
	var total int64
	if len(sightings) > 0 {
		n, err := s.upsertIPObservationBatch(ctx, sightings, true)
		if err != nil {
			return total, err
		}
		total += n
	}
	if len(heartbeats) > 0 {
		n, err := s.upsertIPObservationBatch(ctx, heartbeats, false)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func (s *Store) listIPHistoryByScope(ctx context.Context, op, countSQL, listSQL string, scopeID int64, limit, offset int) ([]SubscriptionIPHistoryEntry, int, error) {
	limit, offset = normalizeIPHistoryPage(limit, offset)

	var total int
	if err := s.pool.QueryRow(ctx, countSQL, scopeID).Scan(&total); err != nil {
		return nil, 0, mapDBError("store: count "+op, err)
	}
	if total == 0 || offset >= total {
		return []SubscriptionIPHistoryEntry{}, total, nil
	}

	rows, err := s.pool.Query(ctx, listSQL, scopeID, limit, offset)
	if err != nil {
		return nil, 0, mapDBError("store: list "+op, err)
	}
	defer rows.Close()

	items := make([]SubscriptionIPHistoryEntry, 0, min(limit, total-offset))
	for rows.Next() {
		entry, scanErr := scanSubscriptionIPHistory(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("store: scan %s: %w", op, scanErr)
		}
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate %s: %w", op, err)
	}
	return items, total, nil
}

const subscriptionIPHistorySelectFrom = `
	SELECT
		h.id,
		h.subscription_id,
		s.name,
		s.xray_email,
		h.ip,
		h.last_node_id,
		COALESCE(n.name, ''),
		h.first_seen_at,
		h.last_seen_at,
		h.seen_count
	FROM subscription_ip_history h
	JOIN subscriptions s ON s.id = h.subscription_id
	LEFT JOIN nodes n ON n.id = h.last_node_id`

// ListSubscriptionIPHistory returns paginated IP history entries for one subscription,
// ordered by most recently seen first, along with the total matching count.
func (s *Store) ListSubscriptionIPHistory(ctx context.Context, subID int64, limit, offset int) ([]SubscriptionIPHistoryEntry, int, error) {
	if subID <= 0 {
		return nil, 0, fmt.Errorf("%w: subscription_id must be > 0", ErrInvalidInput)
	}
	return s.listIPHistoryByScope(
		ctx,
		"subscription ip history",
		`SELECT COUNT(*)::int FROM subscription_ip_history WHERE subscription_id = $1`,
		subscriptionIPHistorySelectFrom+` WHERE h.subscription_id = $1 ORDER BY h.last_seen_at DESC, h.id DESC LIMIT $2 OFFSET $3`,
		subID,
		limit,
		offset,
	)
}

// ListUserIPHistory returns paginated IP history entries across all subscriptions belonging
// to userID, ordered by most recently seen first, along with the total matching count.
func (s *Store) ListUserIPHistory(ctx context.Context, userID int64, limit, offset int) ([]SubscriptionIPHistoryEntry, int, error) {
	if userID <= 0 {
		return nil, 0, fmt.Errorf("%w: user_id must be > 0", ErrInvalidInput)
	}
	return s.listIPHistoryByScope(
		ctx,
		"user ip history",
		`SELECT COUNT(*)::int FROM subscription_ip_history h JOIN subscriptions s ON s.id = h.subscription_id WHERE s.user_id = $1`,
		subscriptionIPHistorySelectFrom+` WHERE s.user_id = $1 ORDER BY h.last_seen_at DESC, h.id DESC LIMIT $2 OFFSET $3`,
		userID,
		limit,
		offset,
	)
}

// PruneSubscriptionIPHistory removes IP history entries whose last_seen_at is older
// than before in bounded chunks and returns the total rows deleted.
func (s *Store) PruneSubscriptionIPHistory(ctx context.Context, before time.Time) (int64, error) {
	return s.PruneSubscriptionIPHistoryBatched(ctx, before, DefaultPruneBatchSize)
}

// PruneSubscriptionIPHistoryBatched deletes subscription_ip_history rows with
// last_seen_at < before using at most batchSize rows per statement.
func (s *Store) PruneSubscriptionIPHistoryBatched(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	return s.execBatchedDelete(ctx, "store: prune subscription ip history", `
		DELETE FROM subscription_ip_history
		WHERE id IN (
			SELECT id
			FROM subscription_ip_history
			WHERE last_seen_at < $1
			ORDER BY last_seen_at ASC, id ASC
			LIMIT $2
		)`, utcTime(before), batchSize)
}
