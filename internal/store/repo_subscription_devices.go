package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const subscriptionDeviceSelectColumns = `
	id, subscription_id, hwid_hash, hwid_prefix, device_label, user_agent, first_seen_at, last_seen_at`

func scanSubscriptionDevice(scanner pgx.Row) (*SubscriptionDevice, error) {
	var d SubscriptionDevice
	if err := scanner.Scan(
		&d.ID,
		&d.SubscriptionID,
		&d.HWIDHash,
		&d.HWIDPrefix,
		&d.DeviceLabel,
		&d.UserAgent,
		&d.FirstSeenAt,
		&d.LastSeenAt,
	); err != nil {
		return nil, err
	}
	d.FirstSeenAt = utcTime(d.FirstSeenAt)
	d.LastSeenAt = utcTime(d.LastSeenAt)
	return &d, nil
}

// ListSubscriptionDevices returns recorded hashed HWID bindings for a subscription,
// ordered by most recently seen first.
func (s *Store) ListSubscriptionDevices(ctx context.Context, subID int64) ([]SubscriptionDevice, error) {
	if subID <= 0 {
		return nil, fmt.Errorf("%w: subscription_id must be > 0", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+subscriptionDeviceSelectColumns+`
		FROM subscription_devices
		WHERE subscription_id = $1
		ORDER BY last_seen_at DESC, id DESC`, subID)
	if err != nil {
		return nil, mapDBError("store: list subscription devices", err)
	}
	defer rows.Close()

	out := make([]SubscriptionDevice, 0)
	for rows.Next() {
		d, scanErr := scanSubscriptionDevice(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan subscription device: %w", scanErr)
		}
		out = append(out, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscription devices: %w", err)
	}
	return out, nil
}

// CountSubscriptionDevicesBySubIDs returns recorded device counts keyed by subscription ID.
func (s *Store) CountSubscriptionDevicesBySubIDs(ctx context.Context, subIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int, len(subIDs))
	if len(subIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT subscription_id, COUNT(*)::int
		FROM subscription_devices
		WHERE subscription_id = ANY($1)
		GROUP BY subscription_id`, subIDs)
	if err != nil {
		return nil, mapDBError("store: count subscription devices", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		var cnt int
		if err := rows.Scan(&sid, &cnt); err != nil {
			return nil, fmt.Errorf("store: scan subscription device count: %w", err)
		}
		out[sid] = cnt
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscription device counts: %w", err)
	}
	return out, nil
}

// DeleteSubscriptionDevice removes a single recorded device binding scoped to subID.
func (s *Store) DeleteSubscriptionDevice(ctx context.Context, subID, deviceID int64) error {
	if subID <= 0 || deviceID <= 0 {
		return fmt.Errorf("%w: subscription_id and device_id must be > 0", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM subscription_devices
		WHERE id = $1 AND subscription_id = $2`, deviceID, subID)
	if err != nil {
		return mapDBError("store: delete subscription device", err)
	}
	return requireAffected(tag)
}

// CheckAndRecordSubscriptionDevice atomically checks HWID quota limits for the subscription
// identified by subToken and inserts/updates the SHA-256 device record.
// In enforce mode, a new unbound device is rejected without inserting when total >= max_devices.
func (s *Store) CheckAndRecordSubscriptionDevice(
	ctx context.Context,
	subToken, hwidHash, hwidPrefix, deviceLabel, userAgent string,
	now time.Time,
) (SubscriptionDeviceResult, error) {
	if strings.TrimSpace(subToken) == "" || len(hwidHash) != 64 {
		return SubscriptionDeviceResult{}, fmt.Errorf("%w: valid sub_token and SHA-256 hwid_hash are required", ErrInvalidInput)
	}
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SubscriptionDeviceResult{}, mapDBError("store: begin device check", err)
	}
	committed := false
	defer func() {
		if !committed {
			rollbackTxDetached(ctx, tx)
		}
	}()

	var subID int64
	var maxDevices int
	var hwidMode string
	if err := tx.QueryRow(ctx, `
		SELECT id, max_devices, hwid_mode
		FROM subscriptions
		WHERE sub_token = $1 FOR UPDATE`, subToken).Scan(&subID, &maxDevices, &hwidMode); err != nil {
		return SubscriptionDeviceResult{}, mapDBError("store: lock subscription for device check", err)
	}

	res, err := upsertSubscriptionDeviceTx(ctx, tx, subID, maxDevices, hwidMode, hwidHash, hwidPrefix, deviceLabel, userAgent, now)
	if err != nil {
		return SubscriptionDeviceResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SubscriptionDeviceResult{}, mapDBError("store: commit device check", err)
	}
	committed = true
	return res, nil
}

func upsertSubscriptionDeviceTx(
	ctx context.Context,
	tx pgx.Tx,
	subID int64,
	maxDevices int,
	hwidMode, hwidHash, hwidPrefix, deviceLabel, userAgent string,
	now time.Time,
) (SubscriptionDeviceResult, error) {
	var existingID int64
	err := tx.QueryRow(ctx, `
		SELECT id FROM subscription_devices
		WHERE subscription_id = $1 AND hwid_hash = $2`, subID, hwidHash).Scan(&existingID)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SubscriptionDeviceResult{}, mapDBError("store: lookup subscription device", err)
	}

	var total int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM subscription_devices WHERE subscription_id = $1`, subID).Scan(&total); err != nil {
		return SubscriptionDeviceResult{}, mapDBError("store: count subscription devices in tx", err)
	}

	if found {
		dev, uErr := scanSubscriptionDevice(tx.QueryRow(ctx, `
			UPDATE subscription_devices
			SET last_seen_at = $1,
			    user_agent = CASE WHEN $2 <> '' THEN $2 ELSE user_agent END,
			    device_label = CASE WHEN $3 <> '' THEN $3 ELSE device_label END
			WHERE id = $4
			RETURNING `+subscriptionDeviceSelectColumns,
			now, userAgent, deviceLabel, existingID))
		if uErr != nil {
			return SubscriptionDeviceResult{}, mapDBError("store: update subscription device", uErr)
		}
		return SubscriptionDeviceResult{
			Allowed:      true,
			Exceeded:     maxDevices > 0 && total > maxDevices,
			TotalDevices: total,
			MaxDevices:   maxDevices,
			HWIDMode:     hwidMode,
			Device:       dev,
		}, nil
	}

	exceeded := maxDevices > 0 && total >= maxDevices
	if exceeded && hwidMode == HWIDModeEnforce {
		return SubscriptionDeviceResult{
			Allowed:      false,
			Exceeded:     true,
			TotalDevices: total,
			MaxDevices:   maxDevices,
			HWIDMode:     hwidMode,
		}, nil
	}

	dev, iErr := scanSubscriptionDevice(tx.QueryRow(ctx, `
		INSERT INTO subscription_devices(
			subscription_id, hwid_hash, hwid_prefix, device_label, user_agent, first_seen_at, last_seen_at
		) VALUES($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+subscriptionDeviceSelectColumns,
		subID, hwidHash, hwidPrefix, deviceLabel, userAgent, now, now))
	if iErr != nil {
		return SubscriptionDeviceResult{}, mapDBError("store: insert subscription device", iErr)
	}
	return SubscriptionDeviceResult{
		Allowed:      true,
		Created:      true,
		Exceeded:     exceeded,
		TotalDevices: total + 1,
		MaxDevices:   maxDevices,
		HWIDMode:     hwidMode,
		Device:       dev,
	}, nil
}
