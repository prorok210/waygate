package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func normalizeAndValidateNodeCoreType(coreType string) (string, error) {
	if coreType == "" {
		return "xray", nil
	}
	if len(coreType) < 2 || len(coreType) > 32 {
		return "", fmt.Errorf("%w: core_type must be 2-32 characters", ErrInvalidInput)
	}
	for i := 0; i < len(coreType); i++ {
		c := coreType[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLower {
			return "", fmt.Errorf("%w: core_type must start with lowercase ASCII letter", ErrInvalidInput)
		}
		if !isLower && !isDigit && c != '-' && c != '_' {
			return "", fmt.Errorf("%w: core_type contains invalid character", ErrInvalidInput)
		}
	}
	return coreType, nil
}

func normalizeAndValidateNodeConfigMode(mode string) (string, error) {
	if mode == "" {
		return "managed", nil
	}
	if mode != "managed" && mode != "template" && mode != "raw" {
		return "", fmt.Errorf("%w: config_mode must be 'managed', 'template', or 'raw'", ErrInvalidInput)
	}
	return mode, nil
}

func normalizeAndValidateNodeTransport(field, transport string) (string, error) {
	if transport == "" {
		return "xhttp", nil
	}
	if transport != "xhttp" && transport != "vision" {
		return "", fmt.Errorf("%w: %s must be 'xhttp' or 'vision'", ErrInvalidInput, field)
	}
	return transport, nil
}

func normalizeNodeJSONObject(field, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "{}", nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		return "", fmt.Errorf("%w: %s must be a valid JSON object", ErrInvalidInput, field)
	}
	return trimmed, nil
}

func normalizeNodeJSONArray(field, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "[]", nil
	}
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &arr); err != nil || arr == nil {
		return "", fmt.Errorf("%w: %s must be a valid JSON array", ErrInvalidInput, field)
	}
	return trimmed, nil
}

func syncNodeCoreVersionFields(n *Node) {
	if n.LastCoreVersion == "" && n.LastXrayVersion != "" {
		n.LastCoreVersion = n.LastXrayVersion
	} else if n.LastXrayVersion == "" && n.LastCoreVersion != "" {
		n.LastXrayVersion = n.LastCoreVersion
	}
}

func normalizeAndValidateNodeConnectionMode(mode string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(mode))
	if trimmed == "" {
		return NodeConnectionModeDirect, nil
	}
	if trimmed != NodeConnectionModeDirect && trimmed != NodeConnectionModeReverse {
		return "", fmt.Errorf("%w: connection_mode must be 'direct' or 'reverse'", ErrInvalidInput)
	}
	return trimmed, nil
}

func prepareNodeMutableFields(n *Node) error {
	connMode, err := normalizeAndValidateNodeConnectionMode(n.ConnectionMode)
	if err != nil {
		return err
	}
	coreType, err := normalizeAndValidateNodeCoreType(n.CoreType)
	if err != nil {
		return err
	}
	coreConfigJSON, err := normalizeNodeJSONObject("core_config_json", n.CoreConfigJSON)
	if err != nil {
		return err
	}
	configMode, err := normalizeAndValidateNodeConfigMode(n.ConfigMode)
	if err != nil {
		return err
	}
	clientTransport, err := normalizeAndValidateNodeTransport("client_transport", n.ClientTransport)
	if err != nil {
		return err
	}
	transitTransport, err := normalizeAndValidateNodeTransport("transit_transport", n.TransitTransport)
	if err != nil {
		return err
	}
	ipMeta, err := normalizeNodeJSONObject("ip_provider_meta_json", n.IPProviderMetaJSON)
	if err != nil {
		return err
	}
	dnsMeta, err := normalizeNodeJSONObject("dns_provider_meta_json", n.DNSProviderMetaJSON)
	if err != nil {
		return err
	}
	installedCores, err := normalizeNodeJSONArray("installed_cores_json", n.InstalledCoresJSON)
	if err != nil {
		return err
	}
	n.ConnectionMode = connMode
	n.AgentID = strings.TrimSpace(n.AgentID)
	n.CoreType = coreType
	n.CoreConfigJSON = coreConfigJSON
	n.ConfigMode = configMode
	n.InstalledCoresJSON = installedCores
	n.ClientTransport = clientTransport
	n.TransitTransport = transitTransport
	n.IPProviderMetaJSON = ipMeta
	n.DNSProviderMetaJSON = dnsMeta
	syncNodeCoreVersionFields(n)
	return nil
}

func validateNodeProviderBindingTx(ctx context.Context, tx pgx.Tx, field string, providerID *int64, expectedCategory string) error {
	if providerID == nil {
		return nil
	}
	if *providerID <= 0 {
		return fmt.Errorf("%w: %s must be a positive provider id", ErrInvalidInput, field)
	}
	var category string
	err := tx.QueryRow(ctx, `SELECT category FROM providers WHERE id = $1 FOR SHARE`, *providerID).Scan(&category)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s references unknown provider %d", ErrInvalidInput, field, *providerID)
		}
		return mapDBError("store: validate node provider binding", err)
	}
	if category != expectedCategory {
		return fmt.Errorf("%w: %s provider %d has category %q, expected %q", ErrInvalidInput, field, *providerID, category, expectedCategory)
	}
	return nil
}

// ProviderServerBoundError indicates that a cloud provider server_id is already bound to another node.
type ProviderServerBoundError struct {
	ProviderID int64
	ServerID   string
	NodeID     int64
	NodeName   string
}

func (e *ProviderServerBoundError) Error() string {
	return fmt.Sprintf("store: provider %d server %q is already bound to node %q (%d)", e.ProviderID, e.ServerID, e.NodeName, e.NodeID)
}

// Unwrap allows errors.Is(err, ErrConflict) checks to match server binding conflicts.
func (e *ProviderServerBoundError) Unwrap() error {
	return ErrConflict
}

// ExtractProviderServerID parses a provider metadata JSON object and returns
// its trimmed server_id value, or empty string when absent or malformed.
func ExtractProviderServerID(rawJSON string) string {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" || trimmed == "{}" {
		return ""
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(trimmed), &meta); err != nil {
		return ""
	}
	return strings.TrimSpace(meta["server_id"])
}

func validateNodeServerBindingUniqueTx(ctx context.Context, tx pgx.Tx, ipProviderID *int64, ipProviderMetaJSON string, excludeNodeID int64) error {
	if ipProviderID == nil || *ipProviderID <= 0 {
		return nil
	}
	serverID := ExtractProviderServerID(ipProviderMetaJSON)
	if serverID == "" {
		return nil
	}

	// Serialize concurrent bindings of the same (ip_provider_id, server_id) per schema.
	lockKey := fmt.Sprintf("waygate:node_server:%d:%s", *ipProviderID, serverID)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext(current_schema()))`, lockKey); err != nil {
		return mapDBError("store: lock provider server binding uniqueness", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT id, name, ip_provider_meta_json::text
		FROM nodes
		WHERE ip_provider_id = $1 AND id <> $2
		ORDER BY id ASC`,
		*ipProviderID, excludeNodeID)
	if err != nil {
		return mapDBError("store: check provider server binding uniqueness", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			otherID   int64
			otherName string
			otherMeta string
		)
		if err := rows.Scan(&otherID, &otherName, &otherMeta); err != nil {
			return fmt.Errorf("store: scan provider server binding check: %w", err)
		}
		if ExtractProviderServerID(otherMeta) == serverID {
			return &ProviderServerBoundError{
				ProviderID: *ipProviderID,
				ServerID:   serverID,
				NodeID:     otherID,
				NodeName:   otherName,
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate provider server binding check: %w", err)
	}
	return nil
}

func validateNodeProviderBindingsTx(ctx context.Context, tx pgx.Tx, n *Node) error {
	if err := validateNodeProviderBindingTx(ctx, tx, "ip_provider_id", n.IPProviderID, "vm"); err != nil {
		return err
	}
	return validateNodeProviderBindingTx(ctx, tx, "dns_provider_id", n.DNSProviderID, "dns")
}

func prepareNewNode(n *Node) error {
	if n == nil || n.Name == "" {
		return fmt.Errorf("%w: node name is required", ErrInvalidInput)
	}

	if err := prepareNodeMutableFields(n); err != nil {
		return err
	}
	if n.ConnectionMode == NodeConnectionModeDirect && n.AgentAddr == "" {
		return fmt.Errorf("%w: node agent_addr is required in direct mode", ErrInvalidInput)
	}

	now := nowUTC()
	if n.CreatedAt.IsZero() {
		n.CreatedAt = now
	} else {
		n.CreatedAt = utcTime(n.CreatedAt)
	}
	if n.UpdatedAt.IsZero() {
		n.UpdatedAt = n.CreatedAt
	} else {
		n.UpdatedAt = utcTime(n.UpdatedAt)
	}
	n.LastSeenAt = utcPtrTime(n.LastSeenAt)
	if n.RealityMode == "" {
		n.RealityMode = "self_steal"
	}
	if n.DirectPort == 0 {
		n.DirectPort = 8443
	}
	if n.TransitPort == 0 {
		n.TransitPort = 8444
	}
	return nil
}

func insertNodeTx(ctx context.Context, tx pgx.Tx, n *Node) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO nodes(
			name, connection_mode, agent_id, agent_addr, public_ipv4, public_ipv6, public_domain,
			publish_ipv6, wg_ip,
			core_type, core_config_json, config_mode, config_template_enc,
			agent_version, installed_cores_json, core_running, traffic_stats_mode,
			reality_mode, reality_sni, reality_dest, cover_tls_port,
			exit_sni_mux, direct_port, transit_port,
			client_transport, transit_transport,
			reality_private_key_enc, reality_public_key, reality_short_id,
			host_label_base, ip_provider_id, ip_provider_meta_json,
			dns_provider_id, dns_provider_meta_json,
			enabled, last_seen_at, last_core_version,
			last_config_hash, observed_config_hash, last_structural_hash, last_error, created_at, updated_at
		) VALUES(
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9,
			$10, $11::jsonb, $12, $13,
			$14, $15::jsonb, $16, $17,
			$18, $19, $20, $21,
			$22, $23, $24,
			$25, $26,
			$27, $28, $29,
			$30, $31, $32::jsonb,
			$33, $34::jsonb,
			$35, $36, $37,
			$38, $39, $40, $41, $42, $43
		) RETURNING id`,
		n.Name, n.ConnectionMode, n.AgentID, n.AgentAddr, n.PublicIPv4, n.PublicIPv6, n.PublicDomain,
		n.PublishIPv6, n.WGIP,
		n.CoreType, n.CoreConfigJSON, n.ConfigMode, n.ConfigTemplateEnc,
		n.AgentVersion, n.InstalledCoresJSON, n.CoreRunning, n.TrafficStatsMode,
		n.RealityMode, n.RealitySNI, n.RealityDest, n.CoverTLSPort,
		n.ExitSNIMux, n.DirectPort, n.TransitPort,
		n.ClientTransport, n.TransitTransport,
		n.RealityPrivateKeyEnc, n.RealityPublicKey, n.RealityShortID,
		n.HostLabelBase, n.IPProviderID, n.IPProviderMetaJSON,
		n.DNSProviderID, n.DNSProviderMetaJSON,
		n.Enabled, n.LastSeenAt, n.LastCoreVersion,
		n.LastConfigHash, n.ObservedConfigHash, n.LastStructuralHash, n.LastError, n.CreatedAt, n.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return 0, mapDBError("store: create node", err)
	}
	return id, nil
}

// CreateNode inserts a new cluster node.
func (s *Store) CreateNode(ctx context.Context, n *Node) error {
	if err := prepareNewNode(n); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create node: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := validateNodeProviderBindingsTx(ctx, tx, n); err != nil {
		return err
	}
	if err := validateNodeServerBindingUniqueTx(ctx, tx, n.IPProviderID, n.IPProviderMetaJSON, 0); err != nil {
		return err
	}

	id, err := insertNodeTx(ctx, tx, n)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit create node: %w", err)
	}
	committed = true
	n.ID = id
	return nil
}

const nodeSelectColumns = `
	id, name, connection_mode, agent_id, agent_addr, public_ipv4, public_ipv6, public_domain,
	publish_ipv6, wg_ip,
	core_type, core_config_json::text, config_mode, config_template_enc,
	agent_version, installed_cores_json::text, core_running, traffic_stats_mode,
	reality_mode, reality_sni, reality_dest, cover_tls_port,
	exit_sni_mux, direct_port, transit_port,
	client_transport, transit_transport,
	reality_private_key_enc, reality_public_key, reality_short_id,
	host_label_base, ip_provider_id, ip_provider_meta_json::text,
	dns_provider_id, dns_provider_meta_json::text,
	enabled, last_seen_at, last_core_version,
	last_config_hash, observed_config_hash, last_structural_hash, last_error, created_at, updated_at`

func scanNode(scanner pgx.Row) (*Node, error) {
	var n Node
	if err := scanner.Scan(
		&n.ID, &n.Name, &n.ConnectionMode, &n.AgentID, &n.AgentAddr, &n.PublicIPv4, &n.PublicIPv6, &n.PublicDomain,
		&n.PublishIPv6, &n.WGIP,
		&n.CoreType, &n.CoreConfigJSON, &n.ConfigMode, &n.ConfigTemplateEnc,
		&n.AgentVersion, &n.InstalledCoresJSON, &n.CoreRunning, &n.TrafficStatsMode,
		&n.RealityMode, &n.RealitySNI, &n.RealityDest, &n.CoverTLSPort,
		&n.ExitSNIMux, &n.DirectPort, &n.TransitPort,
		&n.ClientTransport, &n.TransitTransport,
		&n.RealityPrivateKeyEnc, &n.RealityPublicKey, &n.RealityShortID,
		&n.HostLabelBase, &n.IPProviderID, &n.IPProviderMetaJSON,
		&n.DNSProviderID, &n.DNSProviderMetaJSON,
		&n.Enabled, &n.LastSeenAt, &n.LastCoreVersion,
		&n.LastConfigHash, &n.ObservedConfigHash, &n.LastStructuralHash, &n.LastError, &n.CreatedAt, &n.UpdatedAt,
	); err != nil {
		return nil, err
	}
	n.LastXrayVersion = n.LastCoreVersion
	if strings.TrimSpace(n.ConnectionMode) == "" {
		n.ConnectionMode = NodeConnectionModeDirect
	}
	n.CoreConfigJSON = compactJSON(n.CoreConfigJSON)
	if strings.TrimSpace(n.InstalledCoresJSON) == "" {
		n.InstalledCoresJSON = "[]"
	} else {
		n.InstalledCoresJSON = compactJSON(n.InstalledCoresJSON)
	}
	n.IPProviderMetaJSON = compactJSON(n.IPProviderMetaJSON)
	n.DNSProviderMetaJSON = compactJSON(n.DNSProviderMetaJSON)
	syncNodeCoreVersionFields(&n)
	n.LastSeenAt = utcPtrTime(n.LastSeenAt)
	n.CreatedAt = utcTime(n.CreatedAt)
	n.UpdatedAt = utcTime(n.UpdatedAt)
	return &n, nil
}

// GetNodeByID fetches a node by ID.
func (s *Store) GetNodeByID(ctx context.Context, id int64) (*Node, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+nodeSelectColumns+` FROM nodes WHERE id = $1`, id)
	n, err := scanNode(row)
	if err != nil {
		return nil, mapDBError("store: get node by id", err)
	}
	return n, nil
}

// GetNodeByName fetches a node by unique name.
func (s *Store) GetNodeByName(ctx context.Context, name string) (*Node, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+nodeSelectColumns+` FROM nodes WHERE name = $1`, name)
	n, err := scanNode(row)
	if err != nil {
		return nil, mapDBError("store: get node by name", err)
	}
	return n, nil
}

// GetNodeByAgentID fetches a reverse-tunnel node by its immutable certificate agent_id.
func (s *Store) GetNodeByAgentID(ctx context.Context, agentID string) (*Node, error) {
	trimmed := strings.TrimSpace(agentID)
	if trimmed == "" {
		return nil, ErrNotFound
	}
	row := s.pool.QueryRow(ctx, `SELECT `+nodeSelectColumns+` FROM nodes WHERE agent_id = $1`, trimmed)
	n, err := scanNode(row)
	if err != nil {
		return nil, mapDBError("store: get node by agent_id", err)
	}
	return n, nil
}

// ListNodes returns nodes matching optional filter ordered deterministically by name ASC.
func (s *Store) ListNodes(ctx context.Context, filter NodeFilter) ([]Node, error) {
	query := `SELECT ` + nodeSelectColumns + ` FROM nodes`
	if filter.EnabledOnly {
		query += ` WHERE enabled = TRUE`
	}
	query += ` ORDER BY name ASC, id ASC`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, mapDBError("store: list nodes", err)
	}
	defer rows.Close()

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

// UpdateNode updates mutable configuration fields of an existing node.
func (s *Store) UpdateNode(ctx context.Context, n *Node) error {
	if n == nil || n.ID <= 0 {
		return fmt.Errorf("%w: node id is required", ErrInvalidInput)
	}
	if err := prepareNodeMutableFields(n); err != nil {
		return err
	}
	n.UpdatedAt = nowUTC()
	n.LastSeenAt = utcPtrTime(n.LastSeenAt)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin update node: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := validateNodeProviderBindingsTx(ctx, tx, n); err != nil {
		return err
	}
	if err := validateNodeServerBindingUniqueTx(ctx, tx, n.IPProviderID, n.IPProviderMetaJSON, n.ID); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE nodes SET
			name = $1, connection_mode = $2, agent_id = $3, agent_addr = $4, public_ipv4 = $5, public_ipv6 = $6, public_domain = $7,
			publish_ipv6 = $8, wg_ip = $9,
			core_type = $10, core_config_json = $11::jsonb, config_mode = $12, config_template_enc = $13,
			agent_version = $14, installed_cores_json = $15::jsonb, core_running = $16, traffic_stats_mode = $17,
			reality_mode = $18, reality_sni = $19, reality_dest = $20, cover_tls_port = $21,
			exit_sni_mux = $22, direct_port = $23, transit_port = $24,
			client_transport = $25, transit_transport = $26,
			reality_private_key_enc = $27, reality_public_key = $28, reality_short_id = $29,
			host_label_base = $30, ip_provider_id = $31, ip_provider_meta_json = $32::jsonb,
			dns_provider_id = $33, dns_provider_meta_json = $34::jsonb,
			enabled = $35, last_seen_at = $36, last_core_version = $37,
			last_config_hash = $38, observed_config_hash = $39, last_structural_hash = $40, last_error = $41, updated_at = $42
		WHERE id = $43`,
		n.Name, n.ConnectionMode, n.AgentID, n.AgentAddr, n.PublicIPv4, n.PublicIPv6, n.PublicDomain,
		n.PublishIPv6, n.WGIP,
		n.CoreType, n.CoreConfigJSON, n.ConfigMode, n.ConfigTemplateEnc,
		n.AgentVersion, n.InstalledCoresJSON, n.CoreRunning, n.TrafficStatsMode,
		n.RealityMode, n.RealitySNI, n.RealityDest, n.CoverTLSPort,
		n.ExitSNIMux, n.DirectPort, n.TransitPort,
		n.ClientTransport, n.TransitTransport,
		n.RealityPrivateKeyEnc, n.RealityPublicKey, n.RealityShortID,
		n.HostLabelBase, n.IPProviderID, n.IPProviderMetaJSON,
		n.DNSProviderID, n.DNSProviderMetaJSON,
		n.Enabled, n.LastSeenAt, n.LastCoreVersion,
		n.LastConfigHash, n.ObservedConfigHash, n.LastStructuralHash, n.LastError, n.UpdatedAt, n.ID,
	)
	if err != nil {
		return mapDBError("store: update node", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit update node: %w", err)
	}
	committed = true
	return nil
}

// UpdateNodeStatus updates runtime health and sync metadata for a node.
func (s *Store) UpdateNodeStatus(ctx context.Context, id int64, seenAt time.Time, xrayVersion, configHash, lastErr string) error {
	if seenAt.IsZero() {
		seenAt = nowUTC()
	} else {
		seenAt = utcTime(seenAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes
		SET last_seen_at = $1, last_core_version = $2,
		    last_config_hash = $3, observed_config_hash = $3,
		    last_error = $4, updated_at = $5
		WHERE id = $6`,
		seenAt, xrayVersion, configHash, lastErr, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node status", err)
	}
	return requireAffected(tag)
}

// UpdateNodeAppliedStatus updates runtime health, applied full config hash, and applied
// structural hash for a node after a successful config apply.
func (s *Store) UpdateNodeAppliedStatus(ctx context.Context, id int64, seenAt time.Time, coreVersion, configHash, structuralHash, lastErr string) error {
	if seenAt.IsZero() {
		seenAt = nowUTC()
	} else {
		seenAt = utcTime(seenAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes
		SET last_seen_at = $1, last_core_version = $2,
		    last_config_hash = $3, observed_config_hash = $3,
		    last_structural_hash = $4, last_error = $5, updated_at = $6
		WHERE id = $7`,
		seenAt, coreVersion, configHash, structuralHash, lastErr, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node applied status", err)
	}
	return requireAffected(tag)
}

// UpdateNodeStructuralHash updates only last_structural_hash and updated_at for a node
// without touching last_error or administrative configuration columns.
func (s *Store) UpdateNodeStructuralHash(ctx context.Context, id int64, structuralHash string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes
		SET last_structural_hash = $1, updated_at = $2
		WHERE id = $3`,
		structuralHash, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node structural hash", err)
	}
	return requireAffected(tag)
}

// UpdateNodeLastError updates only last_error and updated_at for a node without
// overwriting administrative configuration or runtime status columns.
func (s *Store) UpdateNodeLastError(ctx context.Context, id int64, lastError string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes
		SET last_error = $1, updated_at = $2
		WHERE id = $3`,
		lastError, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node last error", err)
	}
	return requireAffected(tag)
}

// UpdateNodeRuntimeStatus updates only last_seen_at, last_core_version,
// last_config_hash, observed_config_hash, and updated_at for a node without touching
// last_error or administrative configuration columns.
func (s *Store) UpdateNodeRuntimeStatus(ctx context.Context, id int64, lastSeenAt time.Time, xrayVersion, configHash string) error {
	if lastSeenAt.IsZero() {
		lastSeenAt = nowUTC()
	} else {
		lastSeenAt = utcTime(lastSeenAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes
		SET last_seen_at = $1, last_core_version = $2,
		    last_config_hash = $3, observed_config_hash = $3,
		    updated_at = $4
		WHERE id = $5`,
		lastSeenAt, xrayVersion, configHash, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node runtime status", err)
	}
	return requireAffected(tag)
}

// UpdateNodeAgentRuntimeStatus updates runtime telemetry fields reported by waygate-agent
// (last_seen_at, agent_version, last_core_version, observed_config_hash,
// installed_cores_json, core_running, traffic_stats_mode) without touching last_config_hash,
// last_error, or administrative configuration columns.
func (s *Store) UpdateNodeAgentRuntimeStatus(ctx context.Context, id int64, st NodeRuntimeStatus) error {
	seenAt := st.LastSeenAt
	if seenAt.IsZero() {
		seenAt = nowUTC()
	} else {
		seenAt = utcTime(seenAt)
	}
	var installedJSON *string
	if st.HasInstalledCores || strings.TrimSpace(st.InstalledCoresJSON) != "" {
		norm, err := normalizeNodeJSONArray("installed_cores_json", st.InstalledCoresJSON)
		if err != nil {
			return err
		}
		installedJSON = &norm
	}
	var statsMode *string
	if st.HasTrafficStatsMode || strings.TrimSpace(st.TrafficStatsMode) != "" {
		mode := strings.ToLower(strings.TrimSpace(st.TrafficStatsMode))
		switch mode {
		case "", "v2ray_api", "clash_api", "unavailable":
		default:
			return fmt.Errorf("%w: invalid traffic_stats_mode %q", ErrInvalidInput, st.TrafficStatsMode)
		}
		statsMode = &mode
	}
	agentVer := strings.TrimSpace(st.AgentVersion)
	coreVer := st.LastCoreVersion
	if coreVer == "" {
		coreVer = st.LastXrayVersion
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes
		SET last_seen_at = $1,
		    agent_version = CASE WHEN $2 <> '' THEN $2 ELSE agent_version END,
		    last_core_version = $3,
		    observed_config_hash = $4,
		    installed_cores_json = COALESCE($5::jsonb, installed_cores_json),
		    core_running = $6,
		    traffic_stats_mode = COALESCE($7, traffic_stats_mode),
		    updated_at = $8
		WHERE id = $9`,
		seenAt,
		agentVer,
		coreVer,
		st.ObservedConfigHash,
		installedJSON,
		st.CoreRunning,
		statsMode,
		nowUTC(),
		id,
	)
	if err != nil {
		return mapDBError("store: update node agent runtime status", err)
	}
	return requireAffected(tag)
}

// UpdateNodeIPs updates a node's public IPv4 and IPv6 addresses.
func (s *Store) UpdateNodeIPs(ctx context.Context, id int64, ipv4, ipv6 string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes SET public_ipv4 = $1, public_ipv6 = $2, updated_at = $3 WHERE id = $4`,
		ipv4, ipv6, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node ips", err)
	}
	return requireAffected(tag)
}

// UpdateNodeIPProviderMeta narrowly updates a node's ip_provider_meta_json without touching
// core_config_json or other concurrently edited node columns.
func (s *Store) UpdateNodeIPProviderMeta(ctx context.Context, id int64, metaJSON string) error {
	normalized, err := normalizeNodeJSONObject("ip_provider_meta_json", metaJSON)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE nodes SET ip_provider_meta_json = $1, updated_at = $2 WHERE id = $3`,
		normalized, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update node ip_provider_meta_json", err)
	}
	return requireAffected(tag)
}

// DeleteNode removes a node by ID, returning ErrConflict if referenced by any chain hop.
func (s *Store) DeleteNode(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin delete node: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM nodes WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
		return mapDBError("store: lock node for delete", err)
	}

	var hopCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM chain_hops WHERE node_id = $1`, id).Scan(&hopCount); err != nil {
		return mapDBError("store: check node chain references", err)
	}
	if hopCount > 0 {
		return fmt.Errorf("store: delete node: %w: node is referenced by %d chain hop(s)", ErrConflict, hopCount)
	}

	rows, err := tx.Query(ctx, `
		SELECT DISTINCT rule_id
		FROM alert_events
		WHERE node_id = $1 AND source = 'rule' AND state = 'firing' AND rule_id IS NOT NULL`, id)
	if err != nil {
		return mapDBError("store: list node firing alert rules", err)
	}
	var affectedRuleIDs []int64
	for rows.Next() {
		var ruleID int64
		if err := rows.Scan(&ruleID); err != nil {
			rows.Close()
			return mapDBError("store: scan node firing alert rule", err)
		}
		affectedRuleIDs = append(affectedRuleIDs, ruleID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return mapDBError("store: iterate node firing alert rules", err)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM nodes WHERE id = $1`, id)
	if err != nil {
		return mapDeleteDBError("store: delete node", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}

	for _, ruleID := range affectedRuleIDs {
		if _, err := tx.Exec(ctx, `
			DELETE FROM alert_mutes
			WHERE rule_id = $1 AND node_id IS NULL AND mode = 'until_resolved'
			  AND NOT EXISTS (
				SELECT 1 FROM alert_events
				WHERE rule_id = $1 AND source = 'rule' AND state = 'firing'
			  )`, ruleID); err != nil {
			return mapDBError("store: clear orphaned rule until_resolved mutes", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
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
	} else {
		u.CreatedAt = utcTime(u.CreatedAt)
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = u.CreatedAt
	} else {
		u.UpdatedAt = utcTime(u.UpdatedAt)
	}
	if u.Status == "" {
		u.Status = "active"
	}
	return nil
}

func insertUserTx(ctx context.Context, q rowQuerier, u *User) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO users(
			username, display_name, telegram_id, status, note, created_at, updated_at
		) VALUES($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		u.Username, u.DisplayName, u.TelegramID, u.Status, u.Note,
		u.CreatedAt, u.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return 0, mapDBError("store: create user", err)
	}
	return id, nil
}

// CreateUser inserts a new VPN user account.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	if err := prepareNewUser(u); err != nil {
		return err
	}
	id, err := insertUserTx(ctx, s.pool, u)
	if err != nil {
		return err
	}
	u.ID = id
	return nil
}

// CreateUserWithSubscription atomically inserts a new User and its initial Subscription
// inside a single PostgreSQL transaction.
func (s *Store) CreateUserWithSubscription(ctx context.Context, u *User, sub *Subscription) error {
	if err := prepareNewUser(u); err != nil {
		return err
	}
	if err := prepareNewSubscription(sub, false); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create user with subscription: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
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

	if err := tx.Commit(ctx); err != nil {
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

func scanUser(scanner pgx.Row) (*User, error) {
	var u User
	if err := scanner.Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.TelegramID, &u.Status, &u.Note, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return nil, err
	}
	u.CreatedAt = utcTime(u.CreatedAt)
	u.UpdatedAt = utcTime(u.UpdatedAt)
	return &u, nil
}

// GetUserByID fetches a user by ID.
func (s *Store) GetUserByID(ctx context.Context, id int64) (*User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = $1`, id)
	u, err := scanUser(row)
	if err != nil {
		return nil, mapDBError("store: get user by id", err)
	}
	return u, nil
}

// GetUserByUsername fetches a user by unique username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userSelectColumns+` FROM users WHERE username = $1`, username)
	u, err := scanUser(row)
	if err != nil {
		return nil, mapDBError("store: get user by username", err)
	}
	return u, nil
}

func scanUserSummary(scanner pgx.Row) (*UserSummary, error) {
	var us UserSummary
	if err := scanner.Scan(
		&us.ID, &us.Username, &us.DisplayName, &us.TelegramID, &us.Status, &us.Note, &us.CreatedAt, &us.UpdatedAt,
		&us.SubscriptionsCount, &us.ActiveSubscriptionsCount, &us.TotalTrafficUsedBytes, &us.TotalTrafficLimitBytes,
	); err != nil {
		return nil, err
	}
	us.CreatedAt = utcTime(us.CreatedAt)
	us.UpdatedAt = utcTime(us.UpdatedAt)
	return &us, nil
}

// ListUsers returns users enriched with subscription aggregates via SQL LEFT JOIN,
// ordered by username ASC, id ASC.
func (s *Store) ListUsers(ctx context.Context, filter UserFilter) ([]UserSummary, error) {
	var where []string
	var args []any
	if filter.Status != "" {
		args = append(args, filter.Status)
		where = append(where, fmt.Sprintf("u.status = $%d", len(args)))
	}

	query := `
		SELECT
			u.id, u.username, u.display_name, u.telegram_id, u.status, u.note, u.created_at, u.updated_at,
			COUNT(s.id) AS subscriptions_count,
			COALESCE(SUM(CASE WHEN u.status = 'active' AND s.status = 'active' THEN 1 ELSE 0 END), 0) AS active_subscriptions_count,
			COALESCE(SUM(s.traffic_used_bytes), 0)::bigint AS total_traffic_used_bytes,
			COALESCE(SUM(s.traffic_limit_bytes), 0)::bigint AS total_traffic_limit_bytes
		FROM users u
		LEFT JOIN subscriptions s ON s.user_id = u.id`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` GROUP BY u.id ORDER BY u.username ASC, u.id ASC`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list users", err)
	}
	defer rows.Close()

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

	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET
			username = $1, display_name = $2, telegram_id = $3, status = $4, note = $5, updated_at = $6
		WHERE id = $7`,
		u.Username, u.DisplayName, u.TelegramID, u.Status, u.Note, u.UpdatedAt, u.ID,
	)
	if err != nil {
		return mapDBError("store: update user", err)
	}
	return requireAffected(tag)
}

// DeleteUser removes a user by ID (cascading to subscriptions).
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete user", err)
	}
	return requireAffected(tag)
}
