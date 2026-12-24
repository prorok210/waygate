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
type SubscriptionIPObservation struct {
	XrayEmail  string
	IP         string
	NodeID     int64
	ObservedAt time.Time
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

func deduplicateIPObservations(observations []SubscriptionIPObservation) []SubscriptionIPObservation {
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
		}
		key := obsKey{email: norm.XrayEmail, ip: norm.IP}
		prev, exists := dedup[key]
		if !exists || norm.ObservedAt.After(prev.ObservedAt) || (norm.ObservedAt.Equal(prev.ObservedAt) && norm.NodeID > prev.NodeID) {
			dedup[key] = norm
		}
	}
	out := make([]SubscriptionIPObservation, 0, len(dedup))
	for _, obs := range dedup {
		out = append(out, obs)
	}
	return out
}

// RecordSubscriptionIPObservations upserts a batch of observed client IP sightings
// in a single UNNEST SQL statement. Unknown subscriptions are ignored cleanly, and
// missing/deleted node IDs degrade to NULL last_node_id without failing the batch.
func (s *Store) RecordSubscriptionIPObservations(ctx context.Context, observations []SubscriptionIPObservation) (int64, error) {
	if len(observations) == 0 {
		return 0, nil
	}
	dedup := deduplicateIPObservations(observations)
	if len(dedup) == 0 {
		return 0, nil
	}

	emails := make([]string, len(dedup))
	ips := make([]string, len(dedup))
	nodeIDs := make([]int64, len(dedup))
	observedAt := make([]time.Time, len(dedup))
	for i, obs := range dedup {
		emails[i] = obs.XrayEmail
		ips[i] = obs.IP
		nodeIDs[i] = obs.NodeID
		observedAt[i] = obs.ObservedAt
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
		    seen_count = subscription_ip_history.seen_count + 1`,
		emails, ips, nodeIDs, observedAt,
	)
	if err != nil {
		return 0, mapDBError("store: record subscription ip observations", err)
	}
	return tag.RowsAffected(), nil
}

// ListSubscriptionIPHistory returns paginated IP history entries for one subscription,
// ordered by most recently seen first, along with the total matching count.
func (s *Store) ListSubscriptionIPHistory(ctx context.Context, subID int64, limit, offset int) ([]SubscriptionIPHistoryEntry, int, error) {
	if subID <= 0 {
		return nil, 0, fmt.Errorf("%w: subscription_id must be > 0", ErrInvalidInput)
	}
	limit, offset = normalizeIPHistoryPage(limit, offset)

	var total int
	if err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*)::int FROM subscription_ip_history WHERE subscription_id = $1`,
		subID,
	).Scan(&total); err != nil {
		return nil, 0, mapDBError("store: count subscription ip history", err)
	}
	if total == 0 || offset >= total {
		return []SubscriptionIPHistoryEntry{}, total, nil
	}

	rows, err := s.pool.Query(ctx, `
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
		LEFT JOIN nodes n ON n.id = h.last_node_id
		WHERE h.subscription_id = $1
		ORDER BY h.last_seen_at DESC, h.id DESC
		LIMIT $2 OFFSET $3`, subID, limit, offset)
	if err != nil {
		return nil, 0, mapDBError("store: list subscription ip history", err)
	}
	defer rows.Close()

	items := make([]SubscriptionIPHistoryEntry, 0, min(limit, total-offset))
	for rows.Next() {
		entry, scanErr := scanSubscriptionIPHistory(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("store: scan subscription ip history: %w", scanErr)
		}
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate subscription ip history: %w", err)
	}
	return items, total, nil
}

// ListUserIPHistory returns paginated IP history entries across all subscriptions belonging
// to userID, ordered by most recently seen first, along with the total matching count.
func (s *Store) ListUserIPHistory(ctx context.Context, userID int64, limit, offset int) ([]SubscriptionIPHistoryEntry, int, error) {
	if userID <= 0 {
		return nil, 0, fmt.Errorf("%w: user_id must be > 0", ErrInvalidInput)
	}
	limit, offset = normalizeIPHistoryPage(limit, offset)

	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM subscription_ip_history h
		JOIN subscriptions s ON s.id = h.subscription_id
		WHERE s.user_id = $1`,
		userID,
	).Scan(&total); err != nil {
		return nil, 0, mapDBError("store: count user ip history", err)
	}
	if total == 0 || offset >= total {
		return []SubscriptionIPHistoryEntry{}, total, nil
	}

	rows, err := s.pool.Query(ctx, `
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
		LEFT JOIN nodes n ON n.id = h.last_node_id
		WHERE s.user_id = $1
		ORDER BY h.last_seen_at DESC, h.id DESC
		LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, 0, mapDBError("store: list user ip history", err)
	}
	defer rows.Close()

	items := make([]SubscriptionIPHistoryEntry, 0, min(limit, total-offset))
	for rows.Next() {
		entry, scanErr := scanSubscriptionIPHistory(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("store: scan user ip history: %w", scanErr)
		}
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate user ip history: %w", err)
	}
	return items, total, nil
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
