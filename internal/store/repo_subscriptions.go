package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func prepareNewSubscription(sub *Subscription, requireUserID bool) error {
	if sub == nil || sub.Name == "" || sub.XrayEmail == "" || sub.VLESSUUID == "" || sub.SubToken == "" {
		return fmt.Errorf("%w: subscription name, xray_email, vless_uuid, and sub_token are required", ErrInvalidInput)
	}
	if requireUserID && sub.UserID <= 0 {
		return fmt.Errorf("%w: subscription user_id must be > 0", ErrInvalidInput)
	}
	now := nowUTC()
	if sub.CreatedAt.IsZero() {
		sub.CreatedAt = now
	}
	if sub.UpdatedAt.IsZero() {
		sub.UpdatedAt = sub.CreatedAt
	}
	if sub.Status == "" {
		sub.Status = "active"
	}
	if sub.TrafficResetStrategy == "" {
		sub.TrafficResetStrategy = "none"
	}
	return nil
}

func insertSubscriptionTx(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, sub *Subscription) (int64, error) {
	res, err := exec.ExecContext(ctx, `
		INSERT INTO subscriptions(
			user_id, name, xray_email, vless_uuid, sub_token, status,
			traffic_limit_bytes, traffic_used_bytes, traffic_reset_strategy,
			last_reset_at, expire_at, assigned_slot, allow_direct,
			note, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub.UserID, sub.Name, sub.XrayEmail, sub.VLESSUUID, sub.SubToken, sub.Status,
		sub.TrafficLimitBytes, sub.TrafficUsedBytes, sub.TrafficResetStrategy,
		formatNullTime(sub.LastResetAt), formatNullTime(sub.ExpireAt), sub.AssignedSlot, boolToInt(sub.AllowDirect),
		sub.Note, formatTime(sub.CreatedAt), formatTime(sub.UpdatedAt),
	)
	if err != nil {
		return 0, mapDBError("store: create subscription", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: create subscription last insert id: %w", err)
	}
	return id, nil
}

// CreateSubscription inserts a new VPN subscription profile belonging to an existing user.
func (s *Store) CreateSubscription(ctx context.Context, sub *Subscription) error {
	if err := prepareNewSubscription(sub, true); err != nil {
		return err
	}
	id, err := insertSubscriptionTx(ctx, s.db, sub)
	if err != nil {
		return err
	}
	sub.ID = id
	joined, err := s.GetSubscriptionByID(ctx, id)
	if err == nil {
		sub.Username = joined.Username
		sub.UserDisplayName = joined.UserDisplayName
		sub.UserStatus = joined.UserStatus
	}
	return nil
}

const subscriptionSelectColumns = `
	s.id, s.user_id, u.username, u.display_name, u.status,
	s.name, s.xray_email, s.vless_uuid, s.sub_token, s.status,
	s.traffic_limit_bytes, s.traffic_used_bytes, s.traffic_reset_strategy,
	s.last_reset_at, s.expire_at, s.assigned_slot, s.allow_direct,
	s.note, s.created_at, s.updated_at`

const subscriptionFromJoin = `
	FROM subscriptions s
	JOIN users u ON u.id = s.user_id`

func scanSubscription(scanner interface{ Scan(...any) error }) (*Subscription, error) {
	var (
		sub           Subscription
		lastResetNS   sql.NullString
		expireNS      sql.NullString
		allowDirectIn int
		createdRaw    string
		updatedRaw    string
	)
	if err := scanner.Scan(
		&sub.ID, &sub.UserID, &sub.Username, &sub.UserDisplayName, &sub.UserStatus,
		&sub.Name, &sub.XrayEmail, &sub.VLESSUUID, &sub.SubToken, &sub.Status,
		&sub.TrafficLimitBytes, &sub.TrafficUsedBytes, &sub.TrafficResetStrategy,
		&lastResetNS, &expireNS, &sub.AssignedSlot, &allowDirectIn,
		&sub.Note, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	sub.AllowDirect = intToBool(allowDirectIn)
	if sub.LastResetAt, err = parseNullTime(lastResetNS); err != nil {
		return nil, err
	}
	if sub.ExpireAt, err = parseNullTime(expireNS); err != nil {
		return nil, err
	}
	if sub.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if sub.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &sub, nil
}

// GetSubscriptionByID fetches a subscription joined with its parent user by ID.
func (s *Store) GetSubscriptionByID(ctx context.Context, id int64) (*Subscription, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.id = ?`, id)
	sub, err := scanSubscription(row)
	if err != nil {
		return nil, mapDBError("store: get subscription by id", err)
	}
	return sub, nil
}

// GetSubscriptionBySubToken fetches a subscription joined with its parent user via the read pool.
func (s *Store) GetSubscriptionBySubToken(ctx context.Context, subToken string) (*Subscription, error) {
	row := s.reader().QueryRowContext(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.sub_token = ?`, subToken)
	sub, err := scanSubscription(row)
	if err != nil {
		return nil, mapDBError("store: get subscription by sub_token", err)
	}
	return sub, nil
}

// GetSubscriptionByXrayEmail fetches a subscription joined with its parent user by Xray email.
func (s *Store) GetSubscriptionByXrayEmail(ctx context.Context, xrayEmail string) (*Subscription, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.xray_email = ?`, xrayEmail)
	sub, err := scanSubscription(row)
	if err != nil {
		return nil, mapDBError("store: get subscription by xray_email", err)
	}
	return sub, nil
}

// ListSubscriptions returns subscriptions matching filter joined with parent user fields,
// ordered deterministically by username ASC, name ASC, id ASC.
func (s *Store) ListSubscriptions(ctx context.Context, filter SubscriptionFilter) ([]Subscription, error) {
	var where []string
	var args []any
	if filter.UserID != nil {
		where = append(where, "s.user_id = ?")
		args = append(args, *filter.UserID)
	}
	if filter.Status != "" {
		where = append(where, "s.status = ?")
		args = append(args, filter.Status)
	}
	if filter.AssignedSlot != nil {
		where = append(where, "s.assigned_slot = ?")
		args = append(args, *filter.AssignedSlot)
	}

	query := `SELECT ` + subscriptionSelectColumns + subscriptionFromJoin
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` ORDER BY u.username ASC, s.name ASC, s.id ASC`

	rows, err := s.reader().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list subscriptions", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan subscription: %w", err)
		}
		out = append(out, *sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscriptions: %w", err)
	}
	return out, nil
}

// UpdateSubscription updates an existing subscription's mutable fields.
func (s *Store) UpdateSubscription(ctx context.Context, sub *Subscription) error {
	if sub == nil || sub.ID <= 0 || sub.Name == "" || sub.XrayEmail == "" || sub.VLESSUUID == "" || sub.SubToken == "" {
		return fmt.Errorf("%w: subscription id, name, xray_email, vless_uuid, and sub_token are required", ErrInvalidInput)
	}
	sub.UpdatedAt = nowUTC()

	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions SET
			name = ?, xray_email = ?, vless_uuid = ?, sub_token = ?, status = ?,
			traffic_limit_bytes = ?, traffic_used_bytes = ?, traffic_reset_strategy = ?,
			last_reset_at = ?, expire_at = ?, assigned_slot = ?, allow_direct = ?,
			note = ?, updated_at = ?
		WHERE id = ?`,
		sub.Name, sub.XrayEmail, sub.VLESSUUID, sub.SubToken, sub.Status,
		sub.TrafficLimitBytes, sub.TrafficUsedBytes, sub.TrafficResetStrategy,
		formatNullTime(sub.LastResetAt), formatNullTime(sub.ExpireAt), sub.AssignedSlot, boolToInt(sub.AllowDirect),
		sub.Note, formatTime(sub.UpdatedAt), sub.ID,
	)
	if err != nil {
		return mapDBError("store: update subscription", err)
	}
	return requireAffected(res)
}

// AddSubscriptionTraffic atomically increments traffic_used_bytes for a subscription by deltaBytes (>= 0).
func (s *Store) AddSubscriptionTraffic(ctx context.Context, id int64, deltaBytes int64) error {
	if deltaBytes < 0 {
		return fmt.Errorf("%w: traffic delta must be non-negative", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = traffic_used_bytes + ?, updated_at = ?
		WHERE id = ?`,
		deltaBytes, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: add subscription traffic", err)
	}
	return requireAffected(res)
}

// AddSubscriptionTrafficByXrayEmail atomically increments traffic_used_bytes for a subscription
// identified by its unique xray_email.
func (s *Store) AddSubscriptionTrafficByXrayEmail(ctx context.Context, xrayEmail string, deltaBytes int64) error {
	if deltaBytes < 0 {
		return fmt.Errorf("%w: traffic delta must be non-negative", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = traffic_used_bytes + ?, updated_at = ?
		WHERE xray_email = ?`,
		deltaBytes, formatTime(nowUTC()), xrayEmail)
	if err != nil {
		return mapDBError("store: add subscription traffic by xray_email", err)
	}
	return requireAffected(res)
}

// ResetSubscriptionTraffic sets traffic_used_bytes to 0 and records last_reset_at.
func (s *Store) ResetSubscriptionTraffic(ctx context.Context, id int64, resetAt time.Time) error {
	if resetAt.IsZero() {
		resetAt = nowUTC()
	}
	ts := formatTime(resetAt)
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = 0, last_reset_at = ?, updated_at = ?
		WHERE id = ?`,
		ts, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: reset subscription traffic", err)
	}
	return requireAffected(res)
}

// RotateSubscriptionToken replaces a subscription's sub_token independently of its VLESS UUID.
func (s *Store) RotateSubscriptionToken(ctx context.Context, id int64, newSubToken string) error {
	if newSubToken == "" {
		return fmt.Errorf("%w: sub_token must not be empty", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions SET sub_token = ?, updated_at = ? WHERE id = ?`,
		newSubToken, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: rotate subscription sub_token", err)
	}
	return requireAffected(res)
}

// DeleteSubscription removes a subscription by ID.
func (s *Store) DeleteSubscription(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM subscriptions WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete subscription", err)
	}
	return requireAffected(res)
}
