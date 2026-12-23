package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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
	} else {
		sub.CreatedAt = utcTime(sub.CreatedAt)
	}
	if sub.UpdatedAt.IsZero() {
		sub.UpdatedAt = sub.CreatedAt
	} else {
		sub.UpdatedAt = utcTime(sub.UpdatedAt)
	}
	sub.LastResetAt = utcPtrTime(sub.LastResetAt)
	sub.ExpireAt = utcPtrTime(sub.ExpireAt)
	if sub.Status == "" {
		sub.Status = "active"
	}
	if sub.TrafficResetStrategy == "" {
		sub.TrafficResetStrategy = "none"
	}
	if sub.HWIDMode == "" {
		sub.HWIDMode = HWIDModeOff
	}
	if !ValidHWIDMode(sub.HWIDMode) {
		return fmt.Errorf("%w: invalid hwid_mode", ErrInvalidInput)
	}
	if sub.MaxDevices < 0 {
		return fmt.Errorf("%w: max_devices must be >= 0", ErrInvalidInput)
	}
	return nil
}

func insertSubscriptionTx(ctx context.Context, q rowQuerier, sub *Subscription) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO subscriptions(
			user_id, access_group_id, name, xray_email, vless_uuid, sub_token, status,
			traffic_limit_bytes, traffic_used_bytes, traffic_reset_strategy,
			max_devices, hwid_mode,
			last_reset_at, expire_at,
			note, created_at, updated_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		RETURNING id`,
		sub.UserID, sub.AccessGroupID, sub.Name, sub.XrayEmail, sub.VLESSUUID, sub.SubToken, sub.Status,
		sub.TrafficLimitBytes, sub.TrafficUsedBytes, sub.TrafficResetStrategy,
		sub.MaxDevices, sub.HWIDMode,
		sub.LastResetAt, sub.ExpireAt,
		sub.Note, sub.CreatedAt, sub.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return 0, mapDBError("store: create subscription", err)
	}
	return id, nil
}

// CreateSubscription inserts a new VPN subscription profile belonging to an existing user.
func (s *Store) CreateSubscription(ctx context.Context, sub *Subscription) error {
	if err := prepareNewSubscription(sub, true); err != nil {
		return err
	}
	id, err := insertSubscriptionTx(ctx, s.pool, sub)
	if err != nil {
		return err
	}
	sub.ID = id
	joined, err := s.GetSubscriptionByID(ctx, id)
	if err == nil {
		sub.Username = joined.Username
		sub.UserDisplayName = joined.UserDisplayName
		sub.UserStatus = joined.UserStatus
		sub.AccessGroupName = joined.AccessGroupName
	}
	return nil
}

const subscriptionSelectColumns = `
	s.id, s.user_id, u.username, u.display_name, u.status,
	s.access_group_id, COALESCE(ag.name, ''),
	s.name, s.xray_email, s.vless_uuid, s.sub_token, s.status,
	s.traffic_limit_bytes, s.traffic_used_bytes, s.traffic_reset_strategy,
	s.max_devices, s.hwid_mode,
	s.last_reset_at, s.expire_at,
	s.note, s.created_at, s.updated_at`

const subscriptionFromJoin = `
	FROM subscriptions s
	JOIN users u ON u.id = s.user_id
	LEFT JOIN access_groups ag ON ag.id = s.access_group_id`

func scanSubscription(scanner pgx.Row) (*Subscription, error) {
	var sub Subscription
	if err := scanner.Scan(
		&sub.ID, &sub.UserID, &sub.Username, &sub.UserDisplayName, &sub.UserStatus,
		&sub.AccessGroupID, &sub.AccessGroupName,
		&sub.Name, &sub.XrayEmail, &sub.VLESSUUID, &sub.SubToken, &sub.Status,
		&sub.TrafficLimitBytes, &sub.TrafficUsedBytes, &sub.TrafficResetStrategy,
		&sub.MaxDevices, &sub.HWIDMode,
		&sub.LastResetAt, &sub.ExpireAt,
		&sub.Note, &sub.CreatedAt, &sub.UpdatedAt,
	); err != nil {
		return nil, err
	}
	sub.LastResetAt = utcPtrTime(sub.LastResetAt)
	sub.ExpireAt = utcPtrTime(sub.ExpireAt)
	sub.CreatedAt = utcTime(sub.CreatedAt)
	sub.UpdatedAt = utcTime(sub.UpdatedAt)
	return &sub, nil
}

// GetSubscriptionByID fetches a subscription joined with its parent user by ID.
func (s *Store) GetSubscriptionByID(ctx context.Context, id int64) (*Subscription, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.id = $1`, id)
	sub, err := scanSubscription(row)
	if err != nil {
		return nil, mapDBError("store: get subscription by id", err)
	}
	return sub, nil
}

// GetSubscriptionBySubToken fetches a subscription joined with its parent user.
func (s *Store) GetSubscriptionBySubToken(ctx context.Context, subToken string) (*Subscription, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.sub_token = $1`, subToken)
	sub, err := scanSubscription(row)
	if err != nil {
		return nil, mapDBError("store: get subscription by sub_token", err)
	}
	return sub, nil
}

// GetSubscriptionByXrayEmail fetches a subscription joined with its parent user by Xray email.
func (s *Store) GetSubscriptionByXrayEmail(ctx context.Context, xrayEmail string) (*Subscription, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.xray_email = $1`, xrayEmail)
	sub, err := scanSubscription(row)
	if err != nil {
		return nil, mapDBError("store: get subscription by xray_email", err)
	}
	return sub, nil
}

func buildSubscriptionFilterWhere(filter SubscriptionFilter) (string, []any) {
	var where []string
	var args []any
	if filter.UserID != nil {
		args = append(args, *filter.UserID)
		where = append(where, fmt.Sprintf("s.user_id = $%d", len(args)))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		where = append(where, fmt.Sprintf("s.status = $%d", len(args)))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, escapeILIKEPattern(q))
		placeholder := len(args)
		where = append(where, fmt.Sprintf(
			`(s.name ILIKE $%d ESCAPE '\' OR u.username ILIKE $%d ESCAPE '\' OR u.display_name ILIKE $%d ESCAPE '\' OR s.xray_email ILIKE $%d ESCAPE '\')`,
			placeholder, placeholder, placeholder, placeholder,
		))
	}
	if len(where) == 0 {
		return "", args
	}
	return ` WHERE ` + strings.Join(where, " AND "), args
}

// ListSubscriptions returns subscriptions matching filter joined with parent user fields,
// ordered deterministically by username ASC, name ASC, id ASC.
func (s *Store) ListSubscriptions(ctx context.Context, filter SubscriptionFilter) ([]Subscription, error) {
	items, _, err := s.listSubscriptions(ctx, filter, false)
	return items, err
}

// ListSubscriptionsPage returns a paginated page of subscriptions matching filter together
// with the total unpaginated count, ordered deterministically by username ASC, name ASC, id ASC.
func (s *Store) ListSubscriptionsPage(ctx context.Context, filter SubscriptionFilter) ([]Subscription, int, error) {
	return s.listSubscriptions(ctx, filter, true)
}

func (s *Store) listSubscriptions(ctx context.Context, filter SubscriptionFilter, withTotal bool) ([]Subscription, int, error) {
	whereClause, args := buildSubscriptionFilterWhere(filter)
	total := 0
	if withTotal {
		countQuery := `SELECT COUNT(*)` + subscriptionFromJoin + whereClause
		if err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
			return nil, 0, mapDBError("store: count subscriptions", err)
		}
	}

	query := `SELECT ` + subscriptionSelectColumns + subscriptionFromJoin + whereClause + ` ORDER BY u.username ASC, s.name ASC, s.id ASC`
	query, queryArgs := appendLimitOffset(query, args, filter.Limit, filter.Offset)

	rows, err := s.pool.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, mapDBError("store: list subscriptions", err)
	}
	defer rows.Close()

	var out []Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("store: scan subscription: %w", err)
		}
		out = append(out, *sub)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate subscriptions: %w", err)
	}
	if !withTotal {
		total = len(out)
	}
	return out, total, nil
}

// UpdateSubscription updates an existing subscription's mutable fields.
func (s *Store) UpdateSubscription(ctx context.Context, sub *Subscription) error {
	if sub == nil || sub.ID <= 0 || sub.Name == "" || sub.XrayEmail == "" || sub.VLESSUUID == "" || sub.SubToken == "" {
		return fmt.Errorf("%w: subscription id, name, xray_email, vless_uuid, and sub_token are required", ErrInvalidInput)
	}
	if sub.HWIDMode == "" {
		sub.HWIDMode = HWIDModeOff
	}
	if !ValidHWIDMode(sub.HWIDMode) {
		return fmt.Errorf("%w: invalid hwid_mode", ErrInvalidInput)
	}
	if sub.MaxDevices < 0 {
		return fmt.Errorf("%w: max_devices must be >= 0", ErrInvalidInput)
	}
	sub.UpdatedAt = nowUTC()
	sub.LastResetAt = utcPtrTime(sub.LastResetAt)
	sub.ExpireAt = utcPtrTime(sub.ExpireAt)

	tag, err := s.pool.Exec(ctx, `
		UPDATE subscriptions SET
			access_group_id = $1, name = $2, xray_email = $3, vless_uuid = $4, sub_token = $5, status = $6,
			traffic_limit_bytes = $7, traffic_used_bytes = $8, traffic_reset_strategy = $9,
			max_devices = $10, hwid_mode = $11,
			last_reset_at = $12, expire_at = $13,
			note = $14, updated_at = $15
		WHERE id = $16`,
		sub.AccessGroupID, sub.Name, sub.XrayEmail, sub.VLESSUUID, sub.SubToken, sub.Status,
		sub.TrafficLimitBytes, sub.TrafficUsedBytes, sub.TrafficResetStrategy,
		sub.MaxDevices, sub.HWIDMode,
		sub.LastResetAt, sub.ExpireAt,
		sub.Note, sub.UpdatedAt, sub.ID,
	)
	if err != nil {
		return mapDBError("store: update subscription", err)
	}
	return requireAffected(tag)
}

// GetSubscriptionsByIDs fetches subscriptions matching ids, ordered by id ASC.
func (s *Store) GetSubscriptionsByIDs(ctx context.Context, ids []int64) ([]Subscription, error) {
	if len(ids) == 0 {
		return []Subscription{}, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.id = ANY($1) ORDER BY s.id ASC`,
		ids)
	if err != nil {
		return nil, mapDBError("store: get subscriptions by ids", err)
	}
	defer rows.Close()

	out := make([]Subscription, 0, len(ids))
	for rows.Next() {
		sub, scanErr := scanSubscription(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan subscription: %w", scanErr)
		}
		out = append(out, *sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscriptions: %w", err)
	}
	return out, nil
}

// ApplySubscriptionsBulkUpdate updates subscription rows and optional chain bindings atomically.
func (s *Store) ApplySubscriptionsBulkUpdate(
	ctx context.Context,
	ids []int64,
	mutate func(sub *Subscription),
	chainUpdates []SubscriptionBindingsUpdate,
) ([]Subscription, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: subscription_ids must not be empty", ErrInvalidInput)
	}
	for i := range chainUpdates {
		if err := validateSubscriptionBindings(chainUpdates[i].SubscriptionID, chainUpdates[i].Bindings); err != nil {
			return nil, err
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("store: begin bulk update subscriptions", err)
	}
	committed := false
	defer func() {
		if !committed {
			rollbackTxDetached(ctx, tx)
		}
	}()

	subs, err := lockSubscriptionsForBulkTx(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	if err := applyBulkSubscriptionMutationsTx(ctx, tx, subs, mutate); err != nil {
		return nil, err
	}
	if err := applySubscriptionBindingsUpdatesTx(ctx, tx, chainUpdates); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("store: commit bulk update subscriptions", err)
	}
	committed = true
	return subs, nil
}

func lockSubscriptionsForBulkTx(ctx context.Context, tx pgx.Tx, ids []int64) ([]Subscription, error) {
	rows, err := tx.Query(ctx,
		`SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` WHERE s.id = ANY($1) ORDER BY s.id ASC FOR UPDATE OF s`,
		ids)
	if err != nil {
		return nil, mapDBError("store: lock subscriptions for bulk update", err)
	}
	subs := make([]Subscription, 0, len(ids))
	for rows.Next() {
		sub, scanErr := scanSubscription(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("store: scan subscription for bulk update: %w", scanErr)
		}
		subs = append(subs, *sub)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscriptions for bulk update: %w", err)
	}
	if len(subs) != len(ids) {
		return nil, ErrNotFound
	}
	return subs, nil
}

func applyBulkSubscriptionMutationsTx(ctx context.Context, tx pgx.Tx, subs []Subscription, mutate func(sub *Subscription)) error {
	if mutate == nil {
		return nil
	}
	now := nowUTC()
	for i := range subs {
		mutate(&subs[i])
		subs[i].UpdatedAt = now
		subs[i].LastResetAt = utcPtrTime(subs[i].LastResetAt)
		subs[i].ExpireAt = utcPtrTime(subs[i].ExpireAt)
		if _, err := tx.Exec(ctx, `
			UPDATE subscriptions SET
				access_group_id = $1, status = $2,
				traffic_used_bytes = $3, last_reset_at = $4,
				expire_at = $5, updated_at = $6
			WHERE id = $7`,
			subs[i].AccessGroupID, subs[i].Status,
			subs[i].TrafficUsedBytes, subs[i].LastResetAt,
			subs[i].ExpireAt, subs[i].UpdatedAt, subs[i].ID,
		); err != nil {
			return mapDBError("store: bulk update subscription row", err)
		}
	}
	return nil
}

// AddSubscriptionTraffic atomically increments traffic_used_bytes for a subscription by deltaBytes (>= 0).
func (s *Store) AddSubscriptionTraffic(ctx context.Context, id int64, deltaBytes int64) error {
	if deltaBytes < 0 {
		return fmt.Errorf("%w: traffic delta must be non-negative", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = traffic_used_bytes + $1, updated_at = $2
		WHERE id = $3`,
		deltaBytes, nowUTC(), id)
	if err != nil {
		return mapDBError("store: add subscription traffic", err)
	}
	return requireAffected(tag)
}

// AddSubscriptionTrafficByXrayEmail atomically increments traffic_used_bytes for a subscription
// identified by its unique xray_email.
func (s *Store) AddSubscriptionTrafficByXrayEmail(ctx context.Context, xrayEmail string, deltaBytes int64) error {
	if deltaBytes < 0 {
		return fmt.Errorf("%w: traffic delta must be non-negative", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = traffic_used_bytes + $1, updated_at = $2
		WHERE xray_email = $3`,
		deltaBytes, nowUTC(), xrayEmail)
	if err != nil {
		return mapDBError("store: add subscription traffic by xray_email", err)
	}
	return requireAffected(tag)
}

// ResetSubscriptionTraffic sets traffic_used_bytes to 0 and records last_reset_at.
func (s *Store) ResetSubscriptionTraffic(ctx context.Context, id int64, resetAt time.Time) error {
	if resetAt.IsZero() {
		resetAt = nowUTC()
	} else {
		resetAt = utcTime(resetAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE subscriptions
		SET traffic_used_bytes = 0, last_reset_at = $1, updated_at = $2
		WHERE id = $3`,
		resetAt, nowUTC(), id)
	if err != nil {
		return mapDBError("store: reset subscription traffic", err)
	}
	return requireAffected(tag)
}

// RotateSubscriptionToken replaces a subscription's sub_token independently of its VLESS UUID.
func (s *Store) RotateSubscriptionToken(ctx context.Context, id int64, newSubToken string) error {
	if newSubToken == "" {
		return fmt.Errorf("%w: sub_token must not be empty", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE subscriptions SET sub_token = $1, updated_at = $2 WHERE id = $3`,
		newSubToken, nowUTC(), id)
	if err != nil {
		return mapDBError("store: rotate subscription sub_token", err)
	}
	return requireAffected(tag)
}

// RotateSubscriptionCredentials atomically rotates a subscription's sub_token, vless_uuid,
// and every bound subscription_chains.client_uuid in a single PostgreSQL transaction,
// returning the previous sub_token so callers can invalidate mirror caches.
func (s *Store) RotateSubscriptionCredentials(
	ctx context.Context,
	id int64,
	newSubToken string,
	newVLESSUUID string,
	preferredChainUUIDs map[int64]string,
	genChainUUID func() (string, error),
) (string, error) {
	if id <= 0 || newSubToken == "" || newVLESSUUID == "" {
		return "", fmt.Errorf("%w: subscription id, sub_token, and vless_uuid are required", ErrInvalidInput)
	}
	if genChainUUID == nil {
		return "", fmt.Errorf("%w: chain uuid generator is required", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", mapDBError("store: begin rotate subscription credentials", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var oldSubToken string
	if err := tx.QueryRow(ctx, `
		SELECT sub_token FROM subscriptions WHERE id = $1 FOR UPDATE`, id).Scan(&oldSubToken); err != nil {
		return "", mapDBError("store: lock subscription for credential rotation", err)
	}

	now := nowUTC()
	if _, err := tx.Exec(ctx, `
		UPDATE subscriptions
		SET sub_token = $1, vless_uuid = $2, updated_at = $3
		WHERE id = $4`,
		newSubToken, newVLESSUUID, now, id); err != nil {
		return "", mapDBError("store: rotate subscription credentials", err)
	}

	chainIDs, err := listSubscriptionChainIDsForUpdateTx(ctx, tx, id)
	if err != nil {
		return "", err
	}

	if err := rotateSubscriptionChainUUIDsTx(ctx, tx, id, newVLESSUUID, chainIDs, preferredChainUUIDs, genChainUUID); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", mapDBError("store: commit rotate subscription credentials", err)
	}
	committed = true
	return oldSubToken, nil
}

func listSubscriptionChainIDsForUpdateTx(ctx context.Context, tx pgx.Tx, subID int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT chain_id FROM subscription_chains WHERE subscription_id = $1 ORDER BY chain_id FOR UPDATE`, subID)
	if err != nil {
		return nil, mapDBError("store: lock subscription chains for credential rotation", err)
	}
	defer rows.Close()

	var chainIDs []int64
	for rows.Next() {
		var cid int64
		if scanErr := rows.Scan(&cid); scanErr != nil {
			return nil, mapDBError("store: scan subscription chain id for credential rotation", scanErr)
		}
		chainIDs = append(chainIDs, cid)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError("store: iterate subscription chains for credential rotation", err)
	}
	return chainIDs, nil
}

func rotateSubscriptionChainUUIDsTx(
	ctx context.Context,
	tx pgx.Tx,
	subID int64,
	newVLESSUUID string,
	chainIDs []int64,
	preferredChainUUIDs map[int64]string,
	genChainUUID func() (string, error),
) error {
	usedUUIDs := map[string]struct{}{newVLESSUUID: {}}
	for _, cid := range chainIDs {
		nextUUID := strings.TrimSpace(preferredChainUUIDs[cid])
		if nextUUID != "" {
			usedUUIDs[nextUUID] = struct{}{}
		} else {
			var err error
			nextUUID, err = allocateUniqueChainUUID(usedUUIDs, genChainUUID)
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE subscription_chains
			SET client_uuid = $1
			WHERE subscription_id = $2 AND chain_id = $3`,
			nextUUID, subID, cid); err != nil {
			return mapDBError("store: rotate subscription chain client_uuid", err)
		}
	}
	return nil
}

func allocateUniqueChainUUID(used map[string]struct{}, gen func() (string, error)) (string, error) {
	for range 8 {
		candidate, err := gen()
		if err != nil {
			return "", fmt.Errorf("store: generate chain client_uuid: %w", err)
		}
		if candidate == "" {
			return "", fmt.Errorf("%w: generated empty chain client_uuid", ErrInvalidInput)
		}
		if _, dup := used[candidate]; !dup {
			used[candidate] = struct{}{}
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w: failed to allocate unique chain client_uuid", ErrInvalidInput)
}

// DeleteSubscription removes a subscription by ID.
func (s *Store) DeleteSubscription(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM subscriptions WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete subscription", err)
	}
	return requireAffected(tag)
}
