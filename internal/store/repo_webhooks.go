package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	eventWebhookSelectColumns = `
		id, name, url, secret_enc, events, enabled, timeout_seconds,
		created_at, updated_at, last_delivery_at, last_status_code, last_error`

	eventWebhookDeliverySelectColumns = `
		id, webhook_id, event_id, event_type, payload_json::text,
		status, attempts, next_attempt_at, http_status, error_message, delivered_at, created_at`
)

func normalizeWebhookTimeout(timeout int) (int, error) {
	if timeout == 0 {
		return 10, nil
	}
	if timeout < 1 || timeout > 30 {
		return 0, fmt.Errorf("%w: webhook timeout_seconds must be between 1 and 30", ErrInvalidInput)
	}
	return timeout, nil
}

func validateWebhookDeliveryStatus(status string) error {
	switch status {
	case WebhookDeliveryPending, WebhookDeliveryDelivered, WebhookDeliveryFailed, WebhookDeliveryDead:
		return nil
	default:
		return fmt.Errorf("%w: invalid webhook delivery status %q", ErrInvalidInput, status)
	}
}

func scanEventWebhook(row pgx.Row) (*EventWebhook, error) {
	var w EventWebhook
	if err := row.Scan(
		&w.ID, &w.Name, &w.URL, &w.SecretEnc, &w.Events, &w.Enabled, &w.TimeoutSeconds,
		&w.CreatedAt, &w.UpdatedAt, &w.LastDeliveryAt, &w.LastStatusCode, &w.LastError,
	); err != nil {
		return nil, err
	}
	if w.Events == nil {
		w.Events = []string{}
	}
	w.CreatedAt = utcTime(w.CreatedAt)
	w.UpdatedAt = utcTime(w.UpdatedAt)
	w.LastDeliveryAt = utcPtrTime(w.LastDeliveryAt)
	return &w, nil
}

func scanEventWebhookDelivery(row pgx.Row) (*EventWebhookDelivery, error) {
	var d EventWebhookDelivery
	if err := row.Scan(
		&d.ID, &d.WebhookID, &d.EventID, &d.EventType, &d.PayloadJSON,
		&d.Status, &d.Attempts, &d.NextAttemptAt, &d.HTTPStatus, &d.ErrorMessage, &d.DeliveredAt, &d.CreatedAt,
	); err != nil {
		return nil, err
	}
	d.PayloadJSON = compactJSON(d.PayloadJSON)
	d.NextAttemptAt = utcTime(d.NextAttemptAt)
	d.DeliveredAt = utcPtrTime(d.DeliveredAt)
	d.CreatedAt = utcTime(d.CreatedAt)
	return &d, nil
}

func (s *Store) prepareEventWebhookForCreate(w *EventWebhook) (int, time.Time, time.Time, error) {
	if s == nil || s.pool == nil {
		return 0, time.Time{}, time.Time{}, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if w == nil || strings.TrimSpace(w.Name) == "" || strings.TrimSpace(w.URL) == "" {
		return 0, time.Time{}, time.Time{}, fmt.Errorf("%w: webhook name and url are required", ErrInvalidInput)
	}
	timeout, err := normalizeWebhookTimeout(w.TimeoutSeconds)
	if err != nil {
		return 0, time.Time{}, time.Time{}, err
	}
	if w.Events == nil {
		w.Events = []string{}
	}
	now := nowUTC()
	if !w.CreatedAt.IsZero() {
		now = utcTime(w.CreatedAt)
	}
	updated := now
	if !w.UpdatedAt.IsZero() {
		updated = utcTime(w.UpdatedAt)
	}
	return timeout, now, updated, nil
}

// CreateEventWebhookWithSeal inserts a webhook row and seals its secret atomically with the assigned row ID.
// If sealFn fails or returns an error, the entire transaction rolls back cleanly.
func (s *Store) CreateEventWebhookWithSeal(
	ctx context.Context,
	w *EventWebhook,
	sealFn func(webhookID int64) (string, error),
) error {
	timeout, now, updated, err := s.prepareEventWebhookForCreate(w)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin create event webhook tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO event_webhooks(
			name, url, secret_enc, events, enabled, timeout_seconds, created_at, updated_at
		) VALUES($1, $2, '', $3, $4, $5, $6, $7)
		RETURNING id`,
		strings.TrimSpace(w.Name), strings.TrimSpace(w.URL), w.Events, w.Enabled, timeout, now, updated,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create event webhook", err)
	}

	secretEnc := w.SecretEnc
	if sealFn != nil {
		secretEnc, err = sealFn(id)
		if err != nil {
			return err
		}
	}
	if secretEnc != "" {
		if _, err := tx.Exec(ctx, `UPDATE event_webhooks SET secret_enc = $1 WHERE id = $2`, secretEnc, id); err != nil {
			return mapDBError("store: seal event webhook secret", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit create event webhook tx", err)
	}
	w.ID = id
	w.Name = strings.TrimSpace(w.Name)
	w.URL = strings.TrimSpace(w.URL)
	w.SecretEnc = secretEnc
	w.TimeoutSeconds = timeout
	w.CreatedAt = now
	w.UpdatedAt = updated
	return nil
}

// GetEventWebhookByID returns a single webhook by primary key.
func (s *Store) GetEventWebhookByID(ctx context.Context, id int64) (*EventWebhook, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: webhook id must be positive", ErrInvalidInput)
	}
	row := s.pool.QueryRow(ctx, `SELECT `+eventWebhookSelectColumns+` FROM event_webhooks WHERE id = $1`, id)
	w, err := scanEventWebhook(row)
	if err != nil {
		return nil, mapDBError("store: get event webhook", err)
	}
	return w, nil
}

// ListEventWebhooks returns all configured event webhooks ordered by id ASC.
func (s *Store) ListEventWebhooks(ctx context.Context) ([]EventWebhook, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+eventWebhookSelectColumns+` FROM event_webhooks ORDER BY id ASC`)
	if err != nil {
		return nil, mapDBError("store: list event webhooks", err)
	}
	defer rows.Close()

	out := []EventWebhook{}
	for rows.Next() {
		w, err := scanEventWebhook(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan event webhook: %w", err)
		}
		out = append(out, *w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate event webhooks: %w", err)
	}
	return out, nil
}

// ListEnabledEventWebhooksForEvent returns enabled webhooks subscribed to eventType.
func (s *Store) ListEnabledEventWebhooksForEvent(ctx context.Context, eventType string) ([]EventWebhook, error) {
	et := strings.TrimSpace(eventType)
	if et == "" {
		return nil, fmt.Errorf("%w: event_type is required", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+eventWebhookSelectColumns+`
		FROM event_webhooks
		WHERE enabled = TRUE AND $1 = ANY(events)
		ORDER BY id ASC`, et)
	if err != nil {
		return nil, mapDBError("store: list enabled event webhooks for event", err)
	}
	defer rows.Close()

	out := []EventWebhook{}
	for rows.Next() {
		w, err := scanEventWebhook(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan event webhook: %w", err)
		}
		out = append(out, *w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate enabled event webhooks: %w", err)
	}
	return out, nil
}

// PatchEventWebhook locks the webhook row with FOR UPDATE, invokes apply, and persists changes atomically.
func (s *Store) PatchEventWebhook(
	ctx context.Context,
	id int64,
	apply func(w *EventWebhook) error,
) (*EventWebhook, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: webhook id must be positive", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("store: begin patch event webhook tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `SELECT `+eventWebhookSelectColumns+` FROM event_webhooks WHERE id = $1 FOR UPDATE`, id)
	existing, err := scanEventWebhook(row)
	if err != nil {
		return nil, mapDBError("store: lock event webhook for patch", err)
	}
	if err := apply(existing); err != nil {
		return nil, err
	}
	timeout, err := normalizeWebhookTimeout(existing.TimeoutSeconds)
	if err != nil {
		return nil, err
	}
	events := existing.Events
	if events == nil {
		events = []string{}
	}
	updated := nowUTC()
	if !existing.UpdatedAt.IsZero() {
		updated = utcTime(existing.UpdatedAt)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE event_webhooks
		SET name = $1, url = $2, events = $3, enabled = $4, timeout_seconds = $5, updated_at = $6
		WHERE id = $7`,
		strings.TrimSpace(existing.Name), strings.TrimSpace(existing.URL), events, existing.Enabled, timeout, updated, existing.ID,
	); err != nil {
		return nil, mapDBError("store: patch event webhook", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("store: commit patch event webhook tx", err)
	}
	existing.Name = strings.TrimSpace(existing.Name)
	existing.URL = strings.TrimSpace(existing.URL)
	existing.Events = events
	existing.TimeoutSeconds = timeout
	existing.UpdatedAt = updated
	return existing, nil
}

// UpdateEventWebhook updates mutable configuration fields (never altering secret_enc or delivery metadata).
func (s *Store) UpdateEventWebhook(ctx context.Context, w *EventWebhook) error {
	if w == nil || w.ID <= 0 {
		return fmt.Errorf("%w: webhook id must be positive", ErrInvalidInput)
	}
	if strings.TrimSpace(w.Name) == "" || strings.TrimSpace(w.URL) == "" {
		return fmt.Errorf("%w: webhook name and url are required", ErrInvalidInput)
	}
	timeout, err := normalizeWebhookTimeout(w.TimeoutSeconds)
	if err != nil {
		return err
	}
	events := w.Events
	if events == nil {
		events = []string{}
	}
	updated := nowUTC()
	if !w.UpdatedAt.IsZero() {
		updated = utcTime(w.UpdatedAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE event_webhooks
		SET name = $1, url = $2, events = $3, enabled = $4, timeout_seconds = $5, updated_at = $6
		WHERE id = $7`,
		strings.TrimSpace(w.Name), strings.TrimSpace(w.URL), events, w.Enabled, timeout, updated, w.ID,
	)
	if err != nil {
		return mapDBError("store: update event webhook", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	w.Name = strings.TrimSpace(w.Name)
	w.URL = strings.TrimSpace(w.URL)
	w.Events = events
	w.TimeoutSeconds = timeout
	w.UpdatedAt = updated
	return nil
}

// RotateEventWebhookSecret atomically replaces secret_enc and updates updated_at.
func (s *Store) RotateEventWebhookSecret(ctx context.Context, id int64, secretEnc string, updatedAt time.Time) error {
	if id <= 0 || strings.TrimSpace(secretEnc) == "" {
		return fmt.Errorf("%w: webhook id and sealed secret are required", ErrInvalidInput)
	}
	if updatedAt.IsZero() {
		updatedAt = nowUTC()
	} else {
		updatedAt = utcTime(updatedAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE event_webhooks
		SET secret_enc = $1, updated_at = $2
		WHERE id = $3`, secretEnc, updatedAt, id)
	if err != nil {
		return mapDBError("store: rotate event webhook secret", err)
	}
	return requireAffected(tag)
}

// DeleteEventWebhook deletes a webhook and cascades to its delivery history.
func (s *Store) DeleteEventWebhook(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: webhook id must be positive", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM event_webhooks WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete event webhook", err)
	}
	return requireAffected(tag)
}

// CreateEventWebhookDelivery persists a single delivery record.
func (s *Store) CreateEventWebhookDelivery(ctx context.Context, d *EventWebhookDelivery) error {
	if d == nil || d.WebhookID <= 0 || strings.TrimSpace(d.EventID) == "" || strings.TrimSpace(d.EventType) == "" {
		return fmt.Errorf("%w: webhook_id, event_id, and event_type are required", ErrInvalidInput)
	}
	status := d.Status
	if status == "" {
		status = WebhookDeliveryPending
	}
	if err := validateWebhookDeliveryStatus(status); err != nil {
		return err
	}
	if d.Attempts < 0 {
		return fmt.Errorf("%w: attempts must be >= 0", ErrInvalidInput)
	}
	payload := d.PayloadJSON
	if strings.TrimSpace(payload) == "" {
		payload = "{}"
	}
	created := nowUTC()
	if !d.CreatedAt.IsZero() {
		created = utcTime(d.CreatedAt)
	}
	nextAttempt := created
	if !d.NextAttemptAt.IsZero() {
		nextAttempt = utcTime(d.NextAttemptAt)
	}
	deliveredAt := utcPtrTime(d.DeliveredAt)

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO event_webhook_deliveries(
			webhook_id, event_id, event_type, payload_json,
			status, attempts, next_attempt_at, http_status, error_message, delivered_at, created_at
		) VALUES($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`,
		d.WebhookID, strings.TrimSpace(d.EventID), strings.TrimSpace(d.EventType), payload,
		status, d.Attempts, nextAttempt, d.HTTPStatus, d.ErrorMessage, deliveredAt, created,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create event webhook delivery", err)
	}
	d.ID = id
	d.Status = status
	d.PayloadJSON = compactJSON(payload)
	d.CreatedAt = created
	d.NextAttemptAt = nextAttempt
	d.DeliveredAt = deliveredAt
	return nil
}

// EnqueueEventWebhookDeliveries inserts pending deliveries for every enabled webhook subscribed to eventType.
func (s *Store) EnqueueEventWebhookDeliveries(
	ctx context.Context,
	eventID, eventType, payloadJSON string,
	now time.Time,
) (int, error) {
	et := strings.TrimSpace(eventType)
	eid := strings.TrimSpace(eventID)
	if eid == "" || et == "" {
		return 0, fmt.Errorf("%w: event_id and event_type are required", ErrInvalidInput)
	}
	if strings.TrimSpace(payloadJSON) == "" {
		payloadJSON = "{}"
	}
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO event_webhook_deliveries(
			webhook_id, event_id, event_type, payload_json,
			status, attempts, next_attempt_at, created_at
		)
		SELECT id, $1, $2, $3::jsonb, 'pending', 0, $4, $4
		FROM event_webhooks
		WHERE enabled = TRUE AND $2 = ANY(events)`,
		eid, et, payloadJSON, now,
	)
	if err != nil {
		return 0, mapDBError("store: enqueue event webhook deliveries", err)
	}
	return int(tag.RowsAffected()), nil
}

// ClaimDueEventWebhookDeliveries atomically locks up to limit due pending/failed deliveries,
// increments their attempt count, and extends next_attempt_at by lease to prevent double delivery.
func (s *Store) ClaimDueEventWebhookDeliveries(
	ctx context.Context,
	now time.Time,
	lease time.Duration,
	limit int,
) ([]ClaimedEventWebhookDelivery, error) {
	if limit <= 0 {
		limit = 25
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	leaseUntil := now.Add(lease)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("store: begin claim webhook deliveries tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		WITH due AS (
			SELECT id
			FROM event_webhook_deliveries
			WHERE status IN ('pending', 'failed') AND event_type <> 'webhook.test' AND next_attempt_at <= $1
			ORDER BY next_attempt_at ASC, id ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		),
		claimed AS (
			UPDATE event_webhook_deliveries d
			SET attempts = d.attempts + 1,
			    next_attempt_at = $3
			FROM due
			WHERE d.id = due.id
			RETURNING d.id, d.webhook_id, d.event_id, d.event_type, d.payload_json::text,
			          d.status, d.attempts, d.next_attempt_at, d.http_status, d.error_message,
			          d.delivered_at, d.created_at
		)
		SELECT c.id, c.webhook_id, c.event_id, c.event_type, c.payload_json,
		       c.status, c.attempts, c.next_attempt_at, c.http_status, c.error_message,
		       c.delivered_at, c.created_at,
		       w.id, w.name, w.url, w.secret_enc, w.events, w.enabled, w.timeout_seconds,
		       w.created_at, w.updated_at, w.last_delivery_at, w.last_status_code, w.last_error
		FROM claimed c
		JOIN event_webhooks w ON w.id = c.webhook_id
		ORDER BY c.id ASC`, now, limit, leaseUntil)
	if err != nil {
		return nil, mapDBError("store: claim due webhook deliveries", err)
	}
	defer rows.Close()

	var out []ClaimedEventWebhookDelivery
	for rows.Next() {
		item, scanErr := scanClaimedEventWebhookDelivery(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan claimed webhook delivery: %w", scanErr)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate claimed webhook deliveries: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("store: commit claim webhook deliveries tx", err)
	}
	return out, nil
}

func scanClaimedEventWebhookDelivery(rows pgx.Row) (ClaimedEventWebhookDelivery, error) {
	var (
		d EventWebhookDelivery
		w EventWebhook
	)
	if err := rows.Scan(
		&d.ID, &d.WebhookID, &d.EventID, &d.EventType, &d.PayloadJSON,
		&d.Status, &d.Attempts, &d.NextAttemptAt, &d.HTTPStatus, &d.ErrorMessage,
		&d.DeliveredAt, &d.CreatedAt,
		&w.ID, &w.Name, &w.URL, &w.SecretEnc, &w.Events, &w.Enabled, &w.TimeoutSeconds,
		&w.CreatedAt, &w.UpdatedAt, &w.LastDeliveryAt, &w.LastStatusCode, &w.LastError,
	); err != nil {
		return ClaimedEventWebhookDelivery{}, err
	}
	d.PayloadJSON = compactJSON(d.PayloadJSON)
	d.NextAttemptAt = utcTime(d.NextAttemptAt)
	d.DeliveredAt = utcPtrTime(d.DeliveredAt)
	d.CreatedAt = utcTime(d.CreatedAt)
	if w.Events == nil {
		w.Events = []string{}
	}
	w.CreatedAt = utcTime(w.CreatedAt)
	w.UpdatedAt = utcTime(w.UpdatedAt)
	w.LastDeliveryAt = utcPtrTime(w.LastDeliveryAt)
	return ClaimedEventWebhookDelivery{Delivery: d, Webhook: w}, nil
}

// RecordEventWebhookDeliveryResult updates a delivery row and its parent webhook's last_delivery_* summary atomically.
func (s *Store) RecordEventWebhookDeliveryResult(
	ctx context.Context,
	deliveryID, webhookID int64,
	status string,
	attempts int,
	nextAttemptAt time.Time,
	httpStatus *int,
	errorMessage string,
	deliveredAt *time.Time,
	attemptedAt time.Time,
) error {
	if deliveryID <= 0 || webhookID <= 0 {
		return fmt.Errorf("%w: delivery_id and webhook_id must be positive", ErrInvalidInput)
	}
	if err := validateWebhookDeliveryStatus(status); err != nil {
		return err
	}
	if attemptedAt.IsZero() {
		attemptedAt = nowUTC()
	} else {
		attemptedAt = utcTime(attemptedAt)
	}
	if nextAttemptAt.IsZero() {
		nextAttemptAt = attemptedAt
	} else {
		nextAttemptAt = utcTime(nextAttemptAt)
	}
	deliveredAt = utcPtrTime(deliveredAt)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin record webhook delivery tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE event_webhook_deliveries
		SET status = $1, attempts = $2, next_attempt_at = $3,
		    http_status = $4, error_message = $5, delivered_at = $6
		WHERE id = $7 AND webhook_id = $8`,
		status, attempts, nextAttemptAt, httpStatus, errorMessage, deliveredAt, deliveryID, webhookID,
	)
	if err != nil {
		return mapDBError("store: update webhook delivery result", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE event_webhooks
		SET last_delivery_at = $1, last_status_code = $2, last_error = $3
		WHERE id = $4 AND (last_delivery_at IS NULL OR last_delivery_at <= $1)`,
		attemptedAt, httpStatus, errorMessage, webhookID,
	); err != nil {
		return mapDBError("store: update webhook last delivery summary", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit record webhook delivery tx", err)
	}
	return nil
}

// ListEventWebhookDeliveries lists delivery records for a webhook ordered newest-first with total count.
func (s *Store) ListEventWebhookDeliveries(ctx context.Context, f EventWebhookDeliveryFilter) ([]EventWebhookDelivery, int, error) {
	if f.WebhookID <= 0 {
		return nil, 0, fmt.Errorf("%w: webhook_id must be positive", ErrInvalidInput)
	}
	if f.Status != "" {
		if err := validateWebhookDeliveryStatus(f.Status); err != nil {
			return nil, 0, err
		}
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := max(f.Offset, 0)

	var (
		where strings.Builder
		args  []any
	)
	where.WriteString(` WHERE webhook_id = $1`)
	args = append(args, f.WebhookID)
	if f.Status != "" {
		args = append(args, f.Status)
		fmt.Fprintf(&where, ` AND status = $%d`, len(args))
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM event_webhook_deliveries`+where.String(), args...).Scan(&total); err != nil {
		return nil, 0, mapDBError("store: count webhook deliveries", err)
	}

	args = append(args, limit, offset)
	query := `SELECT ` + eventWebhookDeliverySelectColumns +
		` FROM event_webhook_deliveries` + where.String() +
		fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, mapDBError("store: list webhook deliveries", err)
	}
	defer rows.Close()

	out := []EventWebhookDelivery{}
	for rows.Next() {
		d, err := scanEventWebhookDelivery(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("store: scan webhook delivery: %w", err)
		}
		out = append(out, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate webhook deliveries: %w", err)
	}
	return out, total, nil
}

// PruneEventWebhookDeliveries removes terminal ('delivered' or 'dead') deliveries older than before
// in bounded batches so pending/failed retries are preserved.
func (s *Store) PruneEventWebhookDeliveries(ctx context.Context, before time.Time) (int64, error) {
	return s.PruneEventWebhookDeliveriesBatched(ctx, before, DefaultPruneBatchSize)
}

// PruneEventWebhookDeliveriesBatched removes terminal deliveries created before before
// using at most batchSize rows per SQL statement.
func (s *Store) PruneEventWebhookDeliveriesBatched(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	return s.execBatchedDelete(
		ctx,
		"store: prune event webhook deliveries",
		`DELETE FROM event_webhook_deliveries
		 WHERE id IN (
			 SELECT id FROM event_webhook_deliveries
			 WHERE status IN ('delivered', 'dead') AND created_at < $1
			 ORDER BY created_at ASC, id ASC
			 LIMIT $2
		 )`,
		utcTime(before),
		batchSize,
	)
}
