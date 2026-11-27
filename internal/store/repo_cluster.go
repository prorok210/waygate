package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func normalizeAndValidateClientTransport(transport string) (string, error) {
	if transport == "" {
		return "xhttp", nil
	}
	if transport != "xhttp" && transport != "vision" {
		return "", fmt.Errorf("%w: client_transport must be 'xhttp' or 'vision'", ErrInvalidInput)
	}
	return transport, nil
}

func validateTargetExitNodeTx(ctx context.Context, tx *sql.Tx, nodeID int64, role string, targetExitID *int64) error {
	if targetExitID == nil {
		return nil
	}
	if role != "relay" {
		return fmt.Errorf("%w: target_exit_node_id is only allowed for relay nodes", ErrInvalidInput)
	}
	tid := *targetExitID
	if tid <= 0 {
		return fmt.Errorf("%w: target_exit_node_id must be > 0", ErrInvalidInput)
	}
	if nodeID > 0 && tid == nodeID {
		return fmt.Errorf("%w: target_exit_node_id cannot reference the node itself", ErrInvalidInput)
	}
	var targetRole string
	if err := tx.QueryRowContext(ctx, `SELECT role FROM nodes WHERE id = ?`, tid).Scan(&targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: target_exit_node_id %d does not exist", ErrInvalidInput, tid)
		}
		return mapDBError("store: lookup target exit node", err)
	}
	if targetRole != "exit" {
		return fmt.Errorf("%w: target_exit_node_id %d must reference an exit node", ErrInvalidInput, tid)
	}
	return nil
}

func normalizeAndValidateNodeRole(role string) (string, error) {
	if role == "" {
		return "node", nil
	}
	if role != "node" && role != "exit" && role != "relay" {
		return "", fmt.Errorf("%w: node role must be 'node', 'exit', or 'relay'", ErrInvalidInput)
	}
	return role, nil
}

func prepareNewNode(n *Node) error {
	if n == nil || n.Name == "" || n.AgentAddr == "" {
		return fmt.Errorf("%w: node name and agent_addr are required", ErrInvalidInput)
	}
	role, err := normalizeAndValidateNodeRole(n.Role)
	if err != nil {
		return err
	}
	n.Role = role

	clientTransport, err := normalizeAndValidateClientTransport(n.ClientTransport)
	if err != nil {
		return err
	}
	n.ClientTransport = clientTransport

	now := nowUTC()
	if n.CreatedAt.IsZero() {
		n.CreatedAt = now
	}
	if n.UpdatedAt.IsZero() {
		n.UpdatedAt = n.CreatedAt
	}
	if n.RealityMode == "" {
		n.RealityMode = "self_steal"
	}
	if n.RelaySlotPortsJSON == "" {
		n.RelaySlotPortsJSON = "{}"
	}
	if n.DirectPort == 0 {
		n.DirectPort = 8443
	}
	if n.TransitPort == 0 {
		n.TransitPort = 8444
	}
	return nil
}

func insertNodeTx(ctx context.Context, tx *sql.Tx, n *Node) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO nodes(
			name, role, agent_addr, public_ipv4, public_ipv6, public_domain,
			publish_ipv6, wg_ip,
			reality_mode, reality_sni, reality_dest, cover_tls_port,
			exit_sni_mux, direct_port, transit_port, relay_slot_ports_json,
			client_transport, target_exit_node_id,
			reality_private_key_enc, reality_public_key, reality_short_id,
			host_label_base, enabled, last_seen_at, last_xray_version,
			last_config_hash, last_error, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Name, n.Role, n.AgentAddr, n.PublicIPv4, n.PublicIPv6, n.PublicDomain,
		boolToInt(n.PublishIPv6), n.WGIP,
		n.RealityMode, n.RealitySNI, n.RealityDest, n.CoverTLSPort,
		boolToInt(n.ExitSNIMux), n.DirectPort, n.TransitPort, n.RelaySlotPortsJSON,
		n.ClientTransport, nullInt64(n.TargetExitNodeID),
		n.RealityPrivateKeyEnc, n.RealityPublicKey, n.RealityShortID,
		n.HostLabelBase, boolToInt(n.Enabled), formatNullTime(n.LastSeenAt), n.LastXrayVersion,
		n.LastConfigHash, n.LastError, formatTime(n.CreatedAt), formatTime(n.UpdatedAt),
	)
	if err != nil {
		return 0, mapDBError("store: create node", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: create node last insert id: %w", err)
	}
	return id, nil
}

// CreateNode inserts a new cluster node (relay or exit).
func (s *Store) CreateNode(ctx context.Context, n *Node) error {
	if err := prepareNewNode(n); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin create node: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := validateTargetExitNodeTx(ctx, tx, 0, n.Role, n.TargetExitNodeID); err != nil {
		return err
	}
	id, err := insertNodeTx(ctx, tx, n)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit create node: %w", err)
	}
	committed = true
	n.ID = id
	return nil
}

const nodeSelectColumns = `
	id, name, role, agent_addr, public_ipv4, public_ipv6, public_domain,
	publish_ipv6, wg_ip,
	reality_mode, reality_sni, reality_dest, cover_tls_port,
	exit_sni_mux, direct_port, transit_port, relay_slot_ports_json,
	client_transport, target_exit_node_id,
	reality_private_key_enc, reality_public_key, reality_short_id,
	host_label_base, enabled, last_seen_at, last_xray_version,
	last_config_hash, last_error, created_at, updated_at`

func scanNode(scanner interface{ Scan(...any) error }) (*Node, error) {
	var (
		n            Node
		pubV6Int     int
		muxInt       int
		targetExitID sql.NullInt64
		enabledInt   int
		seenNS       sql.NullString
		createdRaw   string
		updatedRaw   string
	)
	if err := scanner.Scan(
		&n.ID, &n.Name, &n.Role, &n.AgentAddr, &n.PublicIPv4, &n.PublicIPv6, &n.PublicDomain,
		&pubV6Int, &n.WGIP,
		&n.RealityMode, &n.RealitySNI, &n.RealityDest, &n.CoverTLSPort,
		&muxInt, &n.DirectPort, &n.TransitPort, &n.RelaySlotPortsJSON,
		&n.ClientTransport, &targetExitID,
		&n.RealityPrivateKeyEnc, &n.RealityPublicKey, &n.RealityShortID,
		&n.HostLabelBase, &enabledInt, &seenNS, &n.LastXrayVersion,
		&n.LastConfigHash, &n.LastError, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	n.PublishIPv6 = intToBool(pubV6Int)
	n.ExitSNIMux = intToBool(muxInt)
	n.TargetExitNodeID = ptrInt64(targetExitID)
	n.Enabled = intToBool(enabledInt)
	if n.LastSeenAt, err = parseNullTime(seenNS); err != nil {
		return nil, err
	}
	if n.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if n.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &n, nil
}

// GetNodeByID fetches a node by ID.
func (s *Store) GetNodeByID(ctx context.Context, id int64) (*Node, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+nodeSelectColumns+` FROM nodes WHERE id = ?`, id)
	n, err := scanNode(row)
	if err != nil {
		return nil, mapDBError("store: get node by id", err)
	}
	return n, nil
}

// GetNodeByName fetches a node by unique name.
func (s *Store) GetNodeByName(ctx context.Context, name string) (*Node, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+nodeSelectColumns+` FROM nodes WHERE name = ?`, name)
	n, err := scanNode(row)
	if err != nil {
		return nil, mapDBError("store: get node by name", err)
	}
	return n, nil
}

// ListNodes returns nodes matching optional filter ordered deterministically by name ASC.
func (s *Store) ListNodes(ctx context.Context, filter NodeFilter) ([]Node, error) {
	var where []string
	var args []any
	if filter.Role != "" {
		where = append(where, "role = ?")
		args = append(args, filter.Role)
	}
	if filter.EnabledOnly {
		where = append(where, "enabled = 1")
	}

	query := `SELECT ` + nodeSelectColumns + ` FROM nodes`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` ORDER BY name ASC, id ASC`

	rows, err := s.reader().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list nodes", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan node: %w", err)
		}
		out = append(out, *n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate nodes: %w", err)
	}
	return out, nil
}

func ensureExitNotReferencedTx(ctx context.Context, tx *sql.Tx, nodeID int64) error {
	var refCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE target_exit_node_id = ?`, nodeID).Scan(&refCount); err != nil {
		return mapDBError("store: check target exit references", err)
	}
	if refCount > 0 {
		return fmt.Errorf("%w: cannot change role of exit node while %d relay(s) reference it", ErrInvalidInput, refCount)
	}
	return nil
}

// UpdateNode updates mutable configuration fields of an existing node.
func (s *Store) UpdateNode(ctx context.Context, n *Node) error {
	if n == nil || n.ID <= 0 {
		return fmt.Errorf("%w: node id is required", ErrInvalidInput)
	}
	role, err := normalizeAndValidateNodeRole(n.Role)
	if err != nil {
		return err
	}
	n.Role = role

	clientTransport, err := normalizeAndValidateClientTransport(n.ClientTransport)
	if err != nil {
		return err
	}
	n.ClientTransport = clientTransport
	if n.RelaySlotPortsJSON == "" {
		n.RelaySlotPortsJSON = "{}"
	}
	n.UpdatedAt = nowUTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin update node: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := validateTargetExitNodeTx(ctx, tx, n.ID, n.Role, n.TargetExitNodeID); err != nil {
		return err
	}
	if n.Role != "exit" {
		if err := ensureExitNotReferencedTx(ctx, tx, n.ID); err != nil {
			return err
		}
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE nodes SET
			name = ?, role = ?, agent_addr = ?, public_ipv4 = ?, public_ipv6 = ?, public_domain = ?,
			publish_ipv6 = ?, wg_ip = ?,
			reality_mode = ?, reality_sni = ?, reality_dest = ?, cover_tls_port = ?,
			exit_sni_mux = ?, direct_port = ?, transit_port = ?, relay_slot_ports_json = ?,
			client_transport = ?, target_exit_node_id = ?,
			reality_private_key_enc = ?, reality_public_key = ?, reality_short_id = ?,
			host_label_base = ?, enabled = ?, last_seen_at = ?, last_xray_version = ?,
			last_config_hash = ?, last_error = ?, updated_at = ?
		WHERE id = ?`,
		n.Name, n.Role, n.AgentAddr, n.PublicIPv4, n.PublicIPv6, n.PublicDomain,
		boolToInt(n.PublishIPv6), n.WGIP,
		n.RealityMode, n.RealitySNI, n.RealityDest, n.CoverTLSPort,
		boolToInt(n.ExitSNIMux), n.DirectPort, n.TransitPort, n.RelaySlotPortsJSON,
		n.ClientTransport, nullInt64(n.TargetExitNodeID),
		n.RealityPrivateKeyEnc, n.RealityPublicKey, n.RealityShortID,
		n.HostLabelBase, boolToInt(n.Enabled), formatNullTime(n.LastSeenAt), n.LastXrayVersion,
		n.LastConfigHash, n.LastError, formatTime(n.UpdatedAt), n.ID,
	)
	if err != nil {
		return mapDBError("store: update node", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit update node: %w", err)
	}
	committed = true
	return nil
}

// UpdateNodeStatus updates runtime health and sync metadata for a node.
func (s *Store) UpdateNodeStatus(ctx context.Context, id int64, seenAt time.Time, xrayVersion, configHash, lastErr string) error {
	if seenAt.IsZero() {
		seenAt = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET last_seen_at = ?, last_xray_version = ?, last_config_hash = ?, last_error = ?, updated_at = ?
		WHERE id = ?`,
		formatTime(seenAt), xrayVersion, configHash, lastErr, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: update node status", err)
	}
	return requireAffected(res)
}

// UpdateNodeLastError updates only last_error and updated_at for a node without
// overwriting administrative configuration or runtime status columns.
func (s *Store) UpdateNodeLastError(ctx context.Context, id int64, lastError string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET last_error = ?, updated_at = ?
		WHERE id = ?`,
		lastError, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: update node last error", err)
	}
	return requireAffected(res)
}

// UpdateNodeRuntimeStatus updates only last_seen_at, last_xray_version, last_config_hash,
// and updated_at for a node without touching last_error or administrative configuration columns.
func (s *Store) UpdateNodeRuntimeStatus(ctx context.Context, id int64, lastSeenAt time.Time, xrayVersion, configHash string) error {
	if lastSeenAt.IsZero() {
		lastSeenAt = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE nodes
		SET last_seen_at = ?, last_xray_version = ?, last_config_hash = ?, updated_at = ?
		WHERE id = ?`,
		formatTime(lastSeenAt), xrayVersion, configHash, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: update node runtime status", err)
	}
	return requireAffected(res)
}

// UpdateNodeIPs updates a node's public IPv4 and IPv6 addresses.
func (s *Store) UpdateNodeIPs(ctx context.Context, id int64, ipv4, ipv6 string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE nodes SET public_ipv4 = ?, public_ipv6 = ?, updated_at = ? WHERE id = ?`,
		ipv4, ipv6, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: update node ips", err)
	}
	return requireAffected(res)
}

// DeleteNode removes a node by ID, returning ErrConflict if referenced by any chain hop.
func (s *Store) DeleteNode(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin delete node: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var hopCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM chain_hops WHERE node_id = ?`, id).Scan(&hopCount); err != nil {
		return mapDBError("store: check node chain references", err)
	}
	if hopCount > 0 {
		return fmt.Errorf("store: delete node: %w: node is referenced by %d chain hop(s)", ErrConflict, hopCount)
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete node", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit delete node: %w", err)
	}
	committed = true
	return nil
}

func prepareNewUser(u *User) error {
	if u == nil || u.Username == "" {
		return fmt.Errorf("%w: user username is required", ErrInvalidInput)
	}
	now := nowUTC()
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = u.CreatedAt
	}
	if u.Status == "" {
		u.Status = "active"
	}
	return nil
}

func insertUserTx(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, u *User) (int64, error) {
	res, err := exec.ExecContext(ctx, `
		INSERT INTO users(
			username, display_name, telegram_id, status, note, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.DisplayName, u.TelegramID, u.Status, u.Note,
		formatTime(u.CreatedAt), formatTime(u.UpdatedAt),
	)
	if err != nil {
		return 0, mapDBError("store: create user", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: create user last insert id: %w", err)
	}
	return id, nil
}

// CreateUser inserts a new VPN user account.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	if err := prepareNewUser(u); err != nil {
		return err
	}
	id, err := insertUserTx(ctx, s.db, u)
	if err != nil {
		return err
	}
	u.ID = id
	return nil
}

// CreateUserWithSubscription atomically inserts a new User and its initial Subscription
// inside a single SQLite transaction.
func (s *Store) CreateUserWithSubscription(ctx context.Context, u *User, sub *Subscription) error {
	if err := prepareNewUser(u); err != nil {
		return err
	}
	if err := prepareNewSubscription(sub, false); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin create user with subscription: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	userID, err := insertUserTx(ctx, tx, u)
	if err != nil {
		return err
	}
	sub.UserID = userID
	subID, err := insertSubscriptionTx(ctx, tx, sub)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit create user with subscription: %w", err)
	}
	committed = true

	u.ID = userID
	sub.ID = subID
	sub.Username = u.Username
	sub.UserDisplayName = u.DisplayName
	sub.UserStatus = u.Status
	return nil
}

const userSelectColumns = `id, username, display_name, telegram_id, status, note, created_at, updated_at`

func scanUser(scanner interface{ Scan(...any) error }) (*User, error) {
	var (
		u          User
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.TelegramID, &u.Status, &u.Note, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	if u.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if u.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserByID fetches a user by ID.
func (s *Store) GetUserByID(ctx context.Context, id int64) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ?`, id)
	u, err := scanUser(row)
	if err != nil {
		return nil, mapDBError("store: get user by id", err)
	}
	return u, nil
}

// GetUserByUsername fetches a user by unique username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE username = ?`, username)
	u, err := scanUser(row)
	if err != nil {
		return nil, mapDBError("store: get user by username", err)
	}
	return u, nil
}

func scanUserSummary(scanner interface{ Scan(...any) error }) (*UserSummary, error) {
	var (
		us         UserSummary
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&us.ID, &us.Username, &us.DisplayName, &us.TelegramID, &us.Status, &us.Note, &createdRaw, &updatedRaw,
		&us.SubscriptionsCount, &us.ActiveSubscriptionsCount, &us.TotalTrafficUsedBytes, &us.TotalTrafficLimitBytes,
	); err != nil {
		return nil, err
	}
	var err error
	if us.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if us.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &us, nil
}

// ListUsers returns users enriched with subscription aggregates via SQL LEFT JOIN,
// ordered by username ASC, id ASC.
func (s *Store) ListUsers(ctx context.Context, filter UserFilter) ([]UserSummary, error) {
	var where []string
	var args []any
	if filter.Status != "" {
		where = append(where, "u.status = ?")
		args = append(args, filter.Status)
	}

	query := `
		SELECT
			u.id, u.username, u.display_name, u.telegram_id, u.status, u.note, u.created_at, u.updated_at,
			COUNT(s.id) AS subscriptions_count,
			COALESCE(SUM(CASE WHEN u.status = 'active' AND s.status = 'active' THEN 1 ELSE 0 END), 0) AS active_subscriptions_count,
			COALESCE(SUM(s.traffic_used_bytes), 0) AS total_traffic_used_bytes,
			COALESCE(SUM(s.traffic_limit_bytes), 0) AS total_traffic_limit_bytes
		FROM users u
		LEFT JOIN subscriptions s ON s.user_id = u.id`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` GROUP BY u.id ORDER BY u.username ASC, u.id ASC`

	rows, err := s.reader().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list users", err)
	}
	defer func() { _ = rows.Close() }()

	var out []UserSummary
	for rows.Next() {
		us, err := scanUserSummary(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan user summary: %w", err)
		}
		out = append(out, *us)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate users: %w", err)
	}
	return out, nil
}

// UpdateUser updates an existing user's mutable fields.
func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	if u == nil || u.ID <= 0 || u.Username == "" {
		return fmt.Errorf("%w: user id and username are required", ErrInvalidInput)
	}
	u.UpdatedAt = nowUTC()

	res, err := s.db.ExecContext(ctx, `
		UPDATE users SET
			username = ?, display_name = ?, telegram_id = ?, status = ?, note = ?, updated_at = ?
		WHERE id = ?`,
		u.Username, u.DisplayName, u.TelegramID, u.Status, u.Note, formatTime(u.UpdatedAt), u.ID,
	)
	if err != nil {
		return mapDBError("store: update user", err)
	}
	return requireAffected(res)
}

// DeleteUser removes a user by ID (cascading to subscriptions).
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete user", err)
	}
	return requireAffected(res)
}

// UpsertEgressSlot inserts or updates an egress slot definition.
func (s *Store) UpsertEgressSlot(ctx context.Context, slot *EgressSlot) error {
	if slot == nil || slot.Slot < 0 || slot.Mode == "" || slot.TransitUUID == "" {
		return fmt.Errorf("%w: slot >= 0, mode, and transit_uuid are required", ErrInvalidInput)
	}
	if slot.UpdatedAt.IsZero() {
		slot.UpdatedAt = nowUTC()
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO egress_slots(slot, mode, active_upstream_id, transit_uuid, label, updated_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(slot) DO UPDATE SET
			mode = excluded.mode,
			active_upstream_id = excluded.active_upstream_id,
			transit_uuid = excluded.transit_uuid,
			label = excluded.label,
			updated_at = excluded.updated_at`,
		slot.Slot, slot.Mode, nullInt64(slot.ActiveUpstreamID),
		slot.TransitUUID, slot.Label, formatTime(slot.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: upsert egress slot", err)
	}
	return nil
}

func scanEgressSlot(scanner interface{ Scan(...any) error }) (*EgressSlot, error) {
	var (
		es         EgressSlot
		upID       sql.NullInt64
		updatedRaw string
	)
	if err := scanner.Scan(&es.Slot, &es.Mode, &upID, &es.TransitUUID, &es.Label, &updatedRaw); err != nil {
		return nil, err
	}
	var err error
	es.ActiveUpstreamID = ptrInt64(upID)
	if es.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &es, nil
}

// GetEgressSlot fetches an egress slot by slot index.
func (s *Store) GetEgressSlot(ctx context.Context, slot int) (*EgressSlot, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT slot, mode, active_upstream_id, transit_uuid, label, updated_at
		FROM egress_slots WHERE slot = ?`, slot)
	es, err := scanEgressSlot(row)
	if err != nil {
		return nil, mapDBError("store: get egress slot", err)
	}
	return es, nil
}

// ListEgressSlots returns all egress slots ordered by slot ASC.
func (s *Store) ListEgressSlots(ctx context.Context) ([]EgressSlot, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT slot, mode, active_upstream_id, transit_uuid, label, updated_at
		FROM egress_slots ORDER BY slot ASC`)
	if err != nil {
		return nil, mapDBError("store: list egress slots", err)
	}
	defer func() { _ = rows.Close() }()

	var out []EgressSlot
	for rows.Next() {
		es, err := scanEgressSlot(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan egress slot: %w", err)
		}
		out = append(out, *es)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate egress slots: %w", err)
	}
	return out, nil
}

// DeleteEgressSlot deletes an egress slot by index.
func (s *Store) DeleteEgressSlot(ctx context.Context, slot int) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM egress_slots WHERE slot = ?`, slot)
	if err != nil {
		return mapDBError("store: delete egress slot", err)
	}
	return requireAffected(res)
}

// UpdateEgressSlotLabel updates the display label and updated_at timestamp of an existing egress slot.
func (s *Store) UpdateEgressSlotLabel(ctx context.Context, slot int, label string) error {
	if slot < 0 {
		return fmt.Errorf("%w: slot must be >= 0", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE egress_slots SET label = ?, updated_at = ? WHERE slot = ?`,
		label, formatTime(nowUTC()), slot)
	if err != nil {
		return mapDBError("store: update egress slot label", err)
	}
	return requireAffected(res)
}

// CreateUpstream inserts an encrypted upstream candidate configuration.
func (s *Store) CreateUpstream(ctx context.Context, u *Upstream) error {
	if u == nil || u.Slot < 0 || u.Name == "" || u.Protocol == "" || u.ConfigEnc == "" {
		return fmt.Errorf("%w: upstream slot >= 0, name, protocol, and config_enc are required", ErrInvalidInput)
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = nowUTC()
	}
	if u.SummaryJSON == "" {
		u.SummaryJSON = "{}"
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO upstreams(
			slot, name, protocol, config_enc, summary_json,
			last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
			last_probe_at, last_probe_error, created_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Slot, u.Name, u.Protocol, u.ConfigEnc, u.SummaryJSON,
		nullBoolToInt(u.LastProbeOK), u.LastProbeRTTMs, u.LastProbeEgressIP,
		formatNullTime(u.LastProbeAt), u.LastProbeError, formatTime(u.CreatedAt),
	)
	if err != nil {
		return mapDBError("store: create upstream", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create upstream last insert id: %w", err)
	}
	u.ID = id
	return nil
}

const upstreamSelectColumns = `
	id, slot, name, protocol, config_enc, summary_json,
	last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
	last_probe_at, last_probe_error, created_at`

func scanUpstream(scanner interface{ Scan(...any) error }) (*Upstream, error) {
	var (
		u          Upstream
		probeOK    sql.NullInt64
		probeAtNS  sql.NullString
		createdRaw string
	)
	if err := scanner.Scan(
		&u.ID, &u.Slot, &u.Name, &u.Protocol, &u.ConfigEnc, &u.SummaryJSON,
		&probeOK, &u.LastProbeRTTMs, &u.LastProbeEgressIP,
		&probeAtNS, &u.LastProbeError, &createdRaw,
	); err != nil {
		return nil, err
	}
	var err error
	u.LastProbeOK = ptrBoolFromNullInt(probeOK)
	if u.LastProbeAt, err = parseNullTime(probeAtNS); err != nil {
		return nil, err
	}
	if u.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUpstreamByID fetches an upstream by ID.
func (s *Store) GetUpstreamByID(ctx context.Context, id int64) (*Upstream, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+upstreamSelectColumns+` FROM upstreams WHERE id = ?`, id)
	u, err := scanUpstream(row)
	if err != nil {
		return nil, mapDBError("store: get upstream by id", err)
	}
	return u, nil
}

// ListUpstreams returns upstreams optionally filtered by slot, ordered by created_at DESC.
func (s *Store) ListUpstreams(ctx context.Context, slot *int) ([]Upstream, error) {
	query := `SELECT ` + upstreamSelectColumns + ` FROM upstreams`
	var args []any
	if slot != nil {
		query += ` WHERE slot = ?`
		args = append(args, *slot)
	}
	query += ` ORDER BY created_at DESC, id DESC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list upstreams", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Upstream
	for rows.Next() {
		u, err := scanUpstream(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan upstream: %w", err)
		}
		out = append(out, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate upstreams: %w", err)
	}
	return out, nil
}

// UpdateUpstreamProbe records the latest probe result for an upstream.
func (s *Store) UpdateUpstreamProbe(ctx context.Context, id int64, ok bool, rttMs int64, egressIP string, probedAt time.Time, probeErr string) error {
	if probedAt.IsZero() {
		probedAt = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE upstreams
		SET last_probe_ok = ?, last_probe_rtt_ms = ?, last_probe_egress_ip = ?,
		    last_probe_at = ?, last_probe_error = ?
		WHERE id = ?`,
		boolToInt(ok), rttMs, egressIP, formatTime(probedAt), probeErr, id)
	if err != nil {
		return mapDBError("store: update upstream probe", err)
	}
	return requireAffected(res)
}

// DeleteUpstream removes an upstream by ID.
func (s *Store) DeleteUpstream(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM upstreams WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete upstream", err)
	}
	return requireAffected(res)
}

// AppendUpstreamHistory inserts a slot transition into upstream_history.
func (s *Store) AppendUpstreamHistory(ctx context.Context, h *UpstreamHistory) error {
	if h == nil || h.Slot < 0 || h.Mode == "" || h.AppliedBy == "" {
		return fmt.Errorf("%w: upstream_history slot >= 0, mode, and applied_by are required", ErrInvalidInput)
	}
	if h.AppliedAt.IsZero() {
		h.AppliedAt = nowUTC()
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO upstream_history(slot, upstream_id, mode, applied_by, applied_at)
		VALUES(?, ?, ?, ?, ?)`,
		h.Slot, nullInt64(h.UpstreamID), h.Mode, h.AppliedBy, formatTime(h.AppliedAt))
	if err != nil {
		return mapDBError("store: append upstream history", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: append upstream history last insert id: %w", err)
	}
	h.ID = id
	return nil
}

// ListUpstreamHistory returns most recent slot transitions for a slot.
func (s *Store) ListUpstreamHistory(ctx context.Context, slot int, limit int) ([]UpstreamHistory, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, slot, upstream_id, mode, applied_by, applied_at
		FROM upstream_history
		WHERE slot = ?
		ORDER BY applied_at DESC, id DESC
		LIMIT ?`, slot, limit)
	if err != nil {
		return nil, mapDBError("store: list upstream history", err)
	}
	defer func() { _ = rows.Close() }()

	var out []UpstreamHistory
	for rows.Next() {
		var (
			h          UpstreamHistory
			upID       sql.NullInt64
			appliedRaw string
		)
		if err := rows.Scan(&h.ID, &h.Slot, &upID, &h.Mode, &h.AppliedBy, &appliedRaw); err != nil {
			return nil, fmt.Errorf("store: scan upstream history: %w", err)
		}
		h.UpstreamID = ptrInt64(upID)
		var err error
		if h.AppliedAt, err = parseTime(appliedRaw); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate upstream history: %w", err)
	}
	return out, nil
}
