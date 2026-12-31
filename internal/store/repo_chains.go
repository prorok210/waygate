package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const externalGatewaySelectColumns = `
	id, name, protocol, config_enc, summary_json::text,
	last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
	last_probe_at, last_probe_error, created_at, updated_at`

func prepareNewExternalGateway(gw *ExternalGateway) error {
	if gw == nil || gw.Name == "" || gw.Protocol == "" || gw.ConfigEnc == "" {
		return fmt.Errorf("%w: external gateway name, protocol, and config_enc are required", ErrInvalidInput)
	}
	if gw.SummaryJSON == "" {
		gw.SummaryJSON = "{}"
	}
	now := nowUTC()
	if gw.CreatedAt.IsZero() {
		gw.CreatedAt = now
	} else {
		gw.CreatedAt = utcTime(gw.CreatedAt)
	}
	if gw.UpdatedAt.IsZero() {
		gw.UpdatedAt = gw.CreatedAt
	} else {
		gw.UpdatedAt = utcTime(gw.UpdatedAt)
	}
	gw.SummaryJSON = compactJSON(gw.SummaryJSON)
	gw.LastProbeAt = utcPtrTime(gw.LastProbeAt)
	return nil
}

func scanExternalGateway(scanner pgx.Row) (*ExternalGateway, error) {
	var gw ExternalGateway
	if err := scanner.Scan(
		&gw.ID, &gw.Name, &gw.Protocol, &gw.ConfigEnc, &gw.SummaryJSON,
		&gw.LastProbeOK, &gw.LastProbeRTTMs, &gw.LastProbeEgressIP,
		&gw.LastProbeAt, &gw.LastProbeError, &gw.CreatedAt, &gw.UpdatedAt,
	); err != nil {
		return nil, err
	}
	gw.SummaryJSON = compactJSON(gw.SummaryJSON)
	gw.LastProbeAt = utcPtrTime(gw.LastProbeAt)
	gw.CreatedAt = utcTime(gw.CreatedAt)
	gw.UpdatedAt = utcTime(gw.UpdatedAt)
	return &gw, nil
}

// CreateExternalGateway inserts a new external gateway configuration.
func (s *Store) CreateExternalGateway(ctx context.Context, gw *ExternalGateway) error {
	if err := prepareNewExternalGateway(gw); err != nil {
		return err
	}
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO external_gateways(
			name, protocol, config_enc, summary_json,
			last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
			last_probe_at, last_probe_error, created_at, updated_at
		) VALUES($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`,
		gw.Name, gw.Protocol, gw.ConfigEnc, gw.SummaryJSON,
		gw.LastProbeOK, gw.LastProbeRTTMs, gw.LastProbeEgressIP,
		gw.LastProbeAt, gw.LastProbeError, gw.CreatedAt, gw.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create external gateway", err)
	}
	gw.ID = id
	return nil
}

// CreateExternalGatewayWithSeal inserts a new external gateway and seals config_enc
// using the assigned gateway ID within the same transaction.
func (s *Store) CreateExternalGatewayWithSeal(
	ctx context.Context,
	gw *ExternalGateway,
	sealConfig func(gatewayID int64) (string, error),
) error {
	if sealConfig == nil {
		return s.CreateExternalGateway(ctx, gw)
	}
	if gw == nil || gw.Name == "" || gw.Protocol == "" {
		return fmt.Errorf("%w: external gateway name and protocol are required", ErrInvalidInput)
	}
	gw.ConfigEnc = "pending"
	if err := prepareNewExternalGateway(gw); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin create external gateway", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO external_gateways(
			name, protocol, config_enc, summary_json,
			last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
			last_probe_at, last_probe_error, created_at, updated_at
		) VALUES($1, $2, '', $3::jsonb, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		gw.Name, gw.Protocol, gw.SummaryJSON,
		gw.LastProbeOK, gw.LastProbeRTTMs, gw.LastProbeEgressIP,
		gw.LastProbeAt, gw.LastProbeError, gw.CreatedAt, gw.UpdatedAt,
	).Scan(&id); err != nil {
		return mapDBError("store: create external gateway", err)
	}
	enc, err := sealConfig(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(enc) == "" {
		return fmt.Errorf("%w: sealed external gateway config_enc must not be empty", ErrInvalidInput)
	}
	if _, err := tx.Exec(ctx, `UPDATE external_gateways SET config_enc = $1 WHERE id = $2`, enc, id); err != nil {
		return mapDBError("store: seal external gateway config", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit create external gateway", err)
	}
	gw.ID = id
	gw.ConfigEnc = enc
	return nil
}

// GetExternalGatewayByID fetches an external gateway by ID.
func (s *Store) GetExternalGatewayByID(ctx context.Context, id int64) (*ExternalGateway, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+externalGatewaySelectColumns+` FROM external_gateways WHERE id = $1`, id)
	gw, err := scanExternalGateway(row)
	if err != nil {
		return nil, mapDBError("store: get external gateway by id", err)
	}
	return gw, nil
}

// GetExternalGatewayByName fetches an external gateway by unique name.
func (s *Store) GetExternalGatewayByName(ctx context.Context, name string) (*ExternalGateway, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+externalGatewaySelectColumns+` FROM external_gateways WHERE name = $1`, name)
	gw, err := scanExternalGateway(row)
	if err != nil {
		return nil, mapDBError("store: get external gateway by name", err)
	}
	return gw, nil
}

// ListExternalGateways returns all external gateways ordered deterministically by name ASC, id ASC.
func (s *Store) ListExternalGateways(ctx context.Context) ([]ExternalGateway, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+externalGatewaySelectColumns+` FROM external_gateways ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, mapDBError("store: list external gateways", err)
	}
	defer rows.Close()

	var out []ExternalGateway
	for rows.Next() {
		gw, err := scanExternalGateway(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan external gateway: %w", err)
		}
		out = append(out, *gw)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate external gateways: %w", err)
	}
	return out, nil
}

// UpdateExternalGateway updates mutable configuration fields of an external gateway.
func (s *Store) UpdateExternalGateway(ctx context.Context, gw *ExternalGateway) error {
	if gw == nil || gw.ID <= 0 || gw.Name == "" || gw.Protocol == "" || gw.ConfigEnc == "" {
		return fmt.Errorf("%w: external gateway id, name, protocol, and config_enc are required", ErrInvalidInput)
	}
	if gw.SummaryJSON == "" {
		gw.SummaryJSON = "{}"
	}
	gw.UpdatedAt = nowUTC()

	tag, err := s.pool.Exec(ctx, `
		UPDATE external_gateways
		SET name = $1, protocol = $2, config_enc = $3, summary_json = $4::jsonb, updated_at = $5
		WHERE id = $6`,
		gw.Name, gw.Protocol, gw.ConfigEnc, gw.SummaryJSON, gw.UpdatedAt, gw.ID,
	)
	if err != nil {
		return mapDBError("store: update external gateway", err)
	}
	return requireAffected(tag)
}

// UpdateExternalGatewayProbe records the latest probe result for an external gateway.
func (s *Store) UpdateExternalGatewayProbe(
	ctx context.Context,
	id int64,
	ok bool,
	rttMs int64,
	egressIP string,
	probedAt time.Time,
	probeErr string,
) error {
	if probedAt.IsZero() {
		probedAt = nowUTC()
	} else {
		probedAt = utcTime(probedAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE external_gateways
		SET last_probe_ok = $1, last_probe_rtt_ms = $2, last_probe_egress_ip = $3,
		    last_probe_at = $4, last_probe_error = $5, updated_at = $6
		WHERE id = $7`,
		ok, rttMs, egressIP, probedAt, probeErr, nowUTC(), id,
	)
	if err != nil {
		return mapDBError("store: update external gateway probe", err)
	}
	return requireAffected(tag)
}

// DeleteExternalGateway deletes an external gateway by ID, returning ErrConflict if used by any chain.
func (s *Store) DeleteExternalGateway(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin delete external gateway: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM external_gateways WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
		return mapDBError("store: lock external gateway for delete", err)
	}

	var refCount int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM chains c
		WHERE c.gateway_id = $1
		   OR EXISTS (SELECT 1 FROM chain_hops ch WHERE ch.chain_id = c.id AND ch.gateway_id = $1)`,
		id,
	).Scan(&refCount); err != nil {
		return mapDBError("store: check external gateway references", err)
	}
	if refCount > 0 {
		return fmt.Errorf("store: delete external gateway: %w: gateway is referenced by %d chain(s)", ErrConflict, refCount)
	}

	var profileRefCount int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM routing_profiles rp
		WHERE jsonb_typeof(rp.rules_json) = 'array'
		  AND EXISTS (
			SELECT 1
			FROM jsonb_array_elements(rp.rules_json) AS rule
			WHERE rule->>'action' = 'gateway'
			  AND rule->'gateway_id' = to_jsonb($1::bigint)
		  )`,
		id,
	).Scan(&profileRefCount); err != nil {
		return mapDBError("store: check external gateway routing profile references", err)
	}
	if profileRefCount > 0 {
		return fmt.Errorf("store: delete external gateway: %w: gateway is referenced by %d routing profile(s)", ErrConflict, profileRefCount)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM external_gateways WHERE id = $1`, id)
	if err != nil {
		return mapDeleteDBError("store: delete external gateway", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit delete external gateway: %w", err)
	}
	committed = true
	return nil
}

const chainSelectColumns = `
	c.id, c.name, c.label, c.entry_port, c.client_inbound_tag, c.egress_mode, c.gateway_id,
	c.enabled, c.last_probe_ok, c.last_probe_status, c.last_probe_rtt_ms, c.last_probe_error, c.last_probe_at,
	c.created_at, c.updated_at`

func validateChainClientInboundTag(raw string) (string, error) {
	return validateChainNamedInboundTag(raw, "client_inbound_tag", false)
}

func validateChainTransitInboundTag(raw string) (string, error) {
	return validateChainNamedInboundTag(raw, "transit_inbound_tag", true)
}

func validateChainFallbackTransitInboundTag(raw string) (string, error) {
	return validateChainNamedInboundTag(raw, "fallback_transit_inbound_tag", true)
}

func validateChainNamedInboundTag(raw, field string, rejectTransitSuffixes bool) (string, error) {
	tag := strings.TrimSpace(raw)
	if tag == "" {
		return "", nil
	}
	if len(tag) > 32 {
		return "", fmt.Errorf("%w: %s must be at most 32 characters", ErrInvalidInput, field)
	}
	if err := validateChainInboundTagChars(tag, field); err != nil {
		return "", err
	}
	if isReservedChainInboundTag(tag, rejectTransitSuffixes) {
		return "", fmt.Errorf("%w: %s %q is reserved", ErrInvalidInput, field, tag)
	}
	return tag, nil
}

func validateChainInboundTagChars(tag, field string) error {
	for i := 0; i < len(tag); i++ {
		ch := tag[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '_' && ch != '-' {
			return fmt.Errorf("%w: %s must contain only lowercase letters, digits, '-' or '_'", ErrInvalidInput, field)
		}
		if i == 0 && !isAlphaNum {
			return fmt.Errorf("%w: %s must start with a lowercase letter or digit", ErrInvalidInput, field)
		}
		if ch == '-' && (i == len(tag)-1 || tag[i+1] == '-') {
			return fmt.Errorf("%w: %s must not end with '-' or contain '--'", ErrInvalidInput, field)
		}
	}
	return nil
}

func isReservedChainInboundTag(tag string, rejectTransitSuffixes bool) bool {
	switch tag {
	case "default", "primary", "api", "client", "transit", "direct", "block", "blackhole":
		return true
	}
	if rejectTransitSuffixes {
		switch tag {
		case "v4", "v6", "wg", "wg-tcp":
			return true
		}
		for _, sfx := range []string{"-v4", "-v6", "-wg", "-wg-tcp"} {
			if strings.HasSuffix(tag, sfx) {
				return true
			}
		}
	}
	for _, pfx := range []string{"client-", "transit", "api-", "egress-", "chain-"} {
		if strings.HasPrefix(tag, pfx) {
			return true
		}
	}
	return false
}

func normalizeTransitFamily(family string) (string, error) {
	if family == "" {
		return "ipv4", nil
	}
	switch family {
	case "ipv4", "ipv6", "ipv6_prefer", "ipv4_prefer", "wg0":
		return family, nil
	default:
		return "", fmt.Errorf("%w: transit_family must be 'ipv4', 'ipv6', 'ipv6_prefer', 'ipv4_prefer', or 'wg0'", ErrInvalidInput)
	}
}

func validateChainEgress(mode string, gatewayID *int64) error {
	switch mode {
	case "direct", "blackhole":
		if gatewayID != nil {
			return fmt.Errorf("%w: gateway_id is only allowed when egress_mode is 'gateway'", ErrInvalidInput)
		}
		return nil
	case "gateway":
		if gatewayID == nil || *gatewayID <= 0 {
			return fmt.Errorf("%w: gateway_id > 0 is required when egress_mode is 'gateway'", ErrInvalidInput)
		}
		return nil
	default:
		return fmt.Errorf("%w: egress_mode must be 'direct', 'gateway', or 'blackhole'", ErrInvalidInput)
	}
}

func validateAndNormalizeNodeHop(idx int, prev *ChainHop, h *ChainHop, seenNodes map[int64]bool) error {
	if h.GatewayID != nil {
		return fmt.Errorf("%w: hop %d gateway_id must be nil for node hop", ErrInvalidInput, idx)
	}
	if h.NodeID == nil || *h.NodeID <= 0 {
		return fmt.Errorf("%w: hop %d node_id must be > 0", ErrInvalidInput, idx)
	}
	if seenNodes[*h.NodeID] {
		return fmt.Errorf("%w: duplicate node_id %d in chain", ErrInvalidInput, *h.NodeID)
	}
	seenNodes[*h.NodeID] = true

	tf, err := normalizeTransitFamily(h.TransitFamily)
	if err != nil {
		return err
	}
	if idx > 0 && prev != nil && prev.Kind == ChainHopKindGateway && tf == "wg0" {
		return fmt.Errorf("%w: hop %d transit_family cannot be 'wg0' immediately after a gateway hop", ErrInvalidInput, idx)
	}
	h.TransitFamily = tf

	transitTag, err := validateChainTransitInboundTag(h.TransitInboundTag)
	if err != nil {
		return err
	}
	h.TransitInboundTag = transitTag

	fallbackTag, err := validateChainFallbackTransitInboundTag(h.FallbackTransitInboundTag)
	if err != nil {
		return err
	}
	h.FallbackTransitInboundTag = fallbackTag

	return validateNodeHopPlacementFields(idx, h)
}

func validateNodeHopPoolAndProtocol(idx int, h *ChainHop) error {
	poolGroup, err := normalizeStorePoolGroup(idx, h.PoolGroup)
	if err != nil {
		return err
	}
	h.PoolGroup = poolGroup

	strategy, err := normalizeStorePoolStrategy(idx, poolGroup, h.PoolStrategy)
	if err != nil {
		return err
	}
	h.PoolStrategy = strategy

	tp, err := normalizeStoreTransitProtocol(idx, h.TransitFamily, h.TransitProtocol)
	if err != nil {
		return err
	}
	h.TransitProtocol = tp
	return nil
}

func normalizeStorePoolGroup(idx int, raw string) (string, error) {
	poolGroup := strings.TrimSpace(strings.ToLower(raw))
	if poolGroup == "" {
		return "", nil
	}
	if idx == 0 {
		return "", fmt.Errorf("%w: hop 0 pool_group must be empty", ErrInvalidInput)
	}
	if len(poolGroup) > 32 {
		return "", fmt.Errorf("%w: hop %d pool_group must be at most 32 characters", ErrInvalidInput, idx)
	}
	for i := 0; i < len(poolGroup); i++ {
		ch := poolGroup[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || (i > 0 && (ch == '-' || ch == '_'))
		if !ok {
			return "", fmt.Errorf("%w: hop %d pool_group contains invalid characters", ErrInvalidInput, idx)
		}
	}
	return poolGroup, nil
}

func normalizeStorePoolStrategy(idx int, poolGroup, raw string) (string, error) {
	strategy := strings.TrimSpace(strings.ToLower(raw))
	switch strategy {
	case "":
		if poolGroup != "" {
			return "urltest", nil
		}
		return "", nil
	case "failover", "urltest":
		if poolGroup == "" {
			return "", fmt.Errorf("%w: hop %d pool_strategy requires pool_group", ErrInvalidInput, idx)
		}
		return strategy, nil
	default:
		return "", fmt.Errorf("%w: hop %d pool_strategy must be 'failover' or 'urltest'", ErrInvalidInput, idx)
	}
}

func normalizeStoreTransitProtocol(idx int, transitFamily, raw string) (string, error) {
	tp := strings.TrimSpace(strings.ToLower(raw))
	switch tp {
	case "":
		return "", nil
	case "vless", "anytls", "hysteria2":
		if idx == 0 {
			return "", fmt.Errorf("%w: hop 0 transit_protocol must be empty", ErrInvalidInput)
		}
		if tp == "hysteria2" && transitFamily == "wg0" {
			return "", fmt.Errorf("%w: hop %d transit_protocol 'hysteria2' is incompatible with transit_family 'wg0'", ErrInvalidInput, idx)
		}
		return tp, nil
	default:
		return "", fmt.Errorf("%w: hop %d transit_protocol must be 'vless', 'anytls', or 'hysteria2'", ErrInvalidInput, idx)
	}
}

func validateNodeHopPlacementFields(idx int, h *ChainHop) error {
	if err := validateNodeHopPoolAndProtocol(idx, h); err != nil {
		return err
	}
	if idx == 0 {
		if strings.TrimSpace(h.TransitUUID) != "" {
			return fmt.Errorf("%w: hop 0 transit_uuid must be empty", ErrInvalidInput)
		}
		if h.TransitInboundTag != "" {
			return fmt.Errorf("%w: hop 0 transit_inbound_tag must be empty", ErrInvalidInput)
		}
		if h.FallbackTransitInboundTag != "" {
			return fmt.Errorf("%w: hop 0 fallback_transit_inbound_tag must be empty", ErrInvalidInput)
		}
		h.TransitUUID = ""
		return nil
	}
	if h.TransitFamily == "wg0" && h.TransitInboundTag != "" {
		return fmt.Errorf("%w: hop %d transit_inbound_tag must be empty when transit_family is 'wg0'", ErrInvalidInput, idx)
	}
	if h.TransitFamily == "wg0" && h.FallbackTransitInboundTag != "" {
		return fmt.Errorf("%w: hop %d fallback_transit_inbound_tag must be empty when transit_family is 'wg0'", ErrInvalidInput, idx)
	}
	if h.FallbackTransitInboundTag != "" && h.FallbackTransitInboundTag == h.TransitInboundTag {
		return fmt.Errorf("%w: hop %d fallback_transit_inbound_tag must differ from transit_inbound_tag", ErrInvalidInput, idx)
	}
	if strings.TrimSpace(h.TransitUUID) == "" {
		return fmt.Errorf("%w: hop %d transit_uuid is required", ErrInvalidInput, idx)
	}
	return nil
}

func validateAndNormalizeGatewayHop(
	idx int,
	h *ChainHop,
	seenGateways map[int64]bool,
	egressMode string,
	chainGatewayID *int64,
) error {
	if h.NodeID != nil {
		return fmt.Errorf("%w: hop %d node_id must be nil for gateway hop", ErrInvalidInput, idx)
	}
	if h.GatewayID == nil || *h.GatewayID <= 0 {
		return fmt.Errorf("%w: hop %d gateway_id must be > 0", ErrInvalidInput, idx)
	}
	if seenGateways[*h.GatewayID] {
		return fmt.Errorf("%w: duplicate gateway_id %d in chain", ErrInvalidInput, *h.GatewayID)
	}
	if egressMode == "gateway" && chainGatewayID != nil && *chainGatewayID == *h.GatewayID {
		return fmt.Errorf("%w: hop %d gateway_id %d duplicates chain egress gateway_id", ErrInvalidInput, idx, *h.GatewayID)
	}
	if strings.TrimSpace(h.TransitInboundTag) != "" {
		return fmt.Errorf("%w: hop %d gateway hop must not specify transit_inbound_tag", ErrInvalidInput, idx)
	}
	if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
		return fmt.Errorf("%w: hop %d gateway hop must not specify fallback_transit_inbound_tag", ErrInvalidInput, idx)
	}
	if strings.TrimSpace(h.PoolGroup) != "" || strings.TrimSpace(h.PoolStrategy) != "" {
		return fmt.Errorf("%w: hop %d gateway hop must not specify pool_group or pool_strategy", ErrInvalidInput, idx)
	}
	if strings.TrimSpace(h.TransitProtocol) != "" {
		return fmt.Errorf("%w: hop %d gateway hop must not specify transit_protocol", ErrInvalidInput, idx)
	}
	seenGateways[*h.GatewayID] = true
	h.TransitFamily = "auto"
	h.TransitInboundTag = ""
	h.FallbackTransitInboundTag = ""
	h.TransitUUID = ""
	h.PoolGroup = ""
	h.PoolStrategy = ""
	h.TransitProtocol = ""
	return nil
}

func validateAndNormalizeChainHops(hops []ChainHop, egressMode string, chainGatewayID *int64) error {
	if len(hops) < 1 || len(hops) > MaxChainHops {
		return fmt.Errorf("%w: chain must have between 1 and %d hops", ErrInvalidInput, MaxChainHops)
	}
	seenNodes := make(map[int64]bool, len(hops))
	seenGateways := make(map[int64]bool, len(hops))
	for i := range hops {
		if hops[i].HopOrder != i {
			return fmt.Errorf("%w: chain hops must have contiguous hop_order 0..%d", ErrInvalidInput, len(hops)-1)
		}
		if hops[i].Kind == "" {
			hops[i].Kind = ChainHopKindNode
		}
		if i == 0 && hops[i].Kind != ChainHopKindNode {
			return fmt.Errorf("%w: hop 0 must have kind %q", ErrInvalidInput, ChainHopKindNode)
		}
		var prev *ChainHop
		if i > 0 {
			prev = &hops[i-1]
		}
		switch hops[i].Kind {
		case ChainHopKindNode:
			if err := validateAndNormalizeNodeHop(i, prev, &hops[i], seenNodes); err != nil {
				return err
			}
		case ChainHopKindGateway:
			if err := validateAndNormalizeGatewayHop(i, &hops[i], seenGateways, egressMode, chainGatewayID); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: hop %d kind must be %q or %q", ErrInvalidInput, i, ChainHopKindNode, ChainHopKindGateway)
		}
	}
	return validateChainHopPools(hops)
}

func validateChainHopPools(hops []ChainHop) error {
	seenGroups := make(map[string]struct{})
	for i := 0; i < len(hops); {
		g := hops[i].PoolGroup
		if g == "" {
			i++
			continue
		}
		if _, dup := seenGroups[g]; dup {
			return fmt.Errorf("%w: pool_group %q must consist of contiguous hops", ErrInvalidInput, g)
		}
		seenGroups[g] = struct{}{}
		strategy := hops[i].PoolStrategy
		j := i + 1
		for j < len(hops) && hops[j].PoolGroup == g {
			if hops[j].PoolStrategy != strategy {
				return fmt.Errorf("%w: pool_group %q hops must share the same pool_strategy", ErrInvalidInput, g)
			}
			j++
		}
		if j-i < 2 {
			return fmt.Errorf("%w: pool_group %q must contain at least 2 contiguous node hops", ErrInvalidInput, g)
		}
		i = j
	}
	return nil
}

func validateAndPrepareChain(c *Chain, requireID bool) error {
	if c == nil || c.Name == "" {
		return fmt.Errorf("%w: chain name is required", ErrInvalidInput)
	}
	if requireID && c.ID <= 0 {
		return fmt.Errorf("%w: chain id must be > 0", ErrInvalidInput)
	}
	if c.EntryPort < 0 || c.EntryPort > 65535 {
		return fmt.Errorf("%w: entry_port must be between 0 and 65535", ErrInvalidInput)
	}
	tag, err := validateChainClientInboundTag(c.ClientInboundTag)
	if err != nil {
		return err
	}
	c.ClientInboundTag = tag
	if c.EgressMode == "" {
		c.EgressMode = "direct"
	}
	if err := validateChainEgress(c.EgressMode, c.GatewayID); err != nil {
		return err
	}
	return validateAndNormalizeChainHops(c.Hops, c.EgressMode, c.GatewayID)
}

func insertChainHopsTx(ctx context.Context, tx pgx.Tx, chainID int64, hops []ChainHop) error {
	for i := range hops {
		var hopID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_inbound_tag, fallback_transit_inbound_tag, transit_uuid, pool_group, pool_strategy, transit_protocol)
			VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id`,
			chainID, hops[i].HopOrder, hops[i].Kind, hops[i].NodeID, hops[i].GatewayID,
			hops[i].TransitFamily, hops[i].TransitInboundTag, hops[i].FallbackTransitInboundTag, hops[i].TransitUUID,
			hops[i].PoolGroup, hops[i].PoolStrategy, hops[i].TransitProtocol,
		).Scan(&hopID)
		if err != nil {
			return mapDBError("store: insert chain hop", err)
		}
		hops[i].ID = hopID
		hops[i].ChainID = chainID
	}
	return nil
}

// CreateChain atomically creates a Chain and its 1..16 ordered hops.
func (s *Store) CreateChain(ctx context.Context, c *Chain) error {
	if err := validateAndPrepareChain(c, false); err != nil {
		return err
	}
	now := nowUTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	} else {
		c.CreatedAt = utcTime(c.CreatedAt)
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = c.CreatedAt
	} else {
		c.UpdatedAt = utcTime(c.UpdatedAt)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create chain: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var chainID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO chains(name, label, entry_port, client_inbound_tag, egress_mode, gateway_id, enabled, created_at, updated_at)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		c.Name, c.Label, c.EntryPort, c.ClientInboundTag, c.EgressMode, c.GatewayID,
		c.Enabled, c.CreatedAt, c.UpdatedAt,
	).Scan(&chainID); err != nil {
		return mapDBError("store: create chain", err)
	}
	if err := insertChainHopsTx(ctx, tx, chainID, c.Hops); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit create chain: %w", err)
	}
	committed = true
	c.ID = chainID
	return nil
}

func scanChain(scanner pgx.Row) (*Chain, error) {
	var c Chain
	if err := scanner.Scan(
		&c.ID, &c.Name, &c.Label, &c.EntryPort, &c.ClientInboundTag, &c.EgressMode, &c.GatewayID,
		&c.Enabled, &c.LastProbeOK, &c.LastProbeStatus, &c.LastProbeRTTMs, &c.LastProbeError, &c.LastProbeAt,
		&c.CreatedAt, &c.UpdatedAt,
	); err != nil {
		return nil, err
	}
	c.LastProbeAt = utcPtrTime(c.LastProbeAt)
	c.CreatedAt = utcTime(c.CreatedAt)
	c.UpdatedAt = utcTime(c.UpdatedAt)
	return &c, nil
}

func scanChainHop(scanner pgx.Row) (ChainHop, error) {
	var h ChainHop
	if err := scanner.Scan(
		&h.ID, &h.ChainID, &h.HopOrder, &h.Kind, &h.NodeID, &h.GatewayID,
		&h.TransitFamily, &h.TransitInboundTag, &h.FallbackTransitInboundTag, &h.TransitUUID,
		&h.PoolGroup, &h.PoolStrategy, &h.TransitProtocol,
	); err != nil {
		return ChainHop{}, err
	}
	return h, nil
}

func fetchChainHops(ctx context.Context, q pgQuerier, chainID int64) ([]ChainHop, error) {
	rows, err := q.Query(ctx, `
		SELECT id, chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_inbound_tag, fallback_transit_inbound_tag, transit_uuid, pool_group, pool_strategy, transit_protocol
		FROM chain_hops
		WHERE chain_id = $1
		ORDER BY hop_order ASC`, chainID)
	if err != nil {
		return nil, mapDBError("store: list chain hops", err)
	}
	defer rows.Close()

	var hops []ChainHop
	for rows.Next() {
		h, err := scanChainHop(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan chain hop: %w", err)
		}
		hops = append(hops, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate chain hops: %w", err)
	}
	return hops, nil
}

func (s *Store) getChainByQuery(ctx context.Context, op, query string, arg any) (*Chain, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, fmt.Errorf("%s: begin read tx: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, query, arg)
	c, err := scanChain(row)
	if err != nil {
		return nil, mapDBError(op, err)
	}
	hops, err := fetchChainHops(ctx, tx, c.ID)
	if err != nil {
		return nil, err
	}
	c.Hops = hops
	return c, nil
}

// GetChainByID fetches a chain and its ordered hops by ID.
func (s *Store) GetChainByID(ctx context.Context, id int64) (*Chain, error) {
	return s.getChainByQuery(ctx, "store: get chain by id",
		`SELECT `+chainSelectColumns+` FROM chains c WHERE c.id = $1`, id)
}

// GetChainByName fetches a chain and its ordered hops by unique name.
func (s *Store) GetChainByName(ctx context.Context, name string) (*Chain, error) {
	return s.getChainByQuery(ctx, "store: get chain by name",
		`SELECT `+chainSelectColumns+` FROM chains c WHERE c.name = $1`, name)
}

func hydrateChainsHops(ctx context.Context, q pgQuerier, chains []Chain) error {
	if len(chains) == 0 {
		return nil
	}
	ids := make([]int64, len(chains))
	idxByID := make(map[int64]int, len(chains))
	for i := range chains {
		ids[i] = chains[i].ID
		idxByID[chains[i].ID] = i
	}
	rows, err := q.Query(ctx, `
		SELECT id, chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_inbound_tag, fallback_transit_inbound_tag, transit_uuid, pool_group, pool_strategy, transit_protocol
		FROM chain_hops
		WHERE chain_id = ANY($1)
		ORDER BY chain_id ASC, hop_order ASC`, ids)
	if err != nil {
		return mapDBError("store: list chain hops", err)
	}
	defer rows.Close()

	for rows.Next() {
		h, err := scanChainHop(rows)
		if err != nil {
			return fmt.Errorf("store: scan chain hop: %w", err)
		}
		if idx, ok := idxByID[h.ChainID]; ok {
			chains[idx].Hops = append(chains[idx].Hops, h)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate all chain hops: %w", err)
	}
	return nil
}

type chainListFilter struct {
	nodeID      *int64
	gatewayID   *int64
	enabledOnly bool
}

func buildChainListQuery(filter chainListFilter) (string, []any) {
	var (
		b        strings.Builder
		args     []any
		hasWhere bool
	)
	b.WriteString(`SELECT `)
	b.WriteString(chainSelectColumns)
	b.WriteString(` FROM chains c`)

	addClause := func(clause string) {
		if hasWhere {
			b.WriteString(` AND `)
		} else {
			b.WriteString(` WHERE `)
			hasWhere = true
		}
		b.WriteString(clause)
	}

	if filter.nodeID != nil {
		args = append(args, *filter.nodeID)
		addClause(fmt.Sprintf(`EXISTS (SELECT 1 FROM chain_hops ch WHERE ch.chain_id = c.id AND ch.node_id = $%d)`, len(args)))
	}
	if filter.gatewayID != nil {
		args = append(args, *filter.gatewayID)
		p := len(args)
		addClause(fmt.Sprintf(`(c.gateway_id = $%d OR EXISTS (SELECT 1 FROM chain_hops ch WHERE ch.chain_id = c.id AND ch.gateway_id = $%d))`, p, p))
	}
	if filter.enabledOnly {
		addClause(`c.enabled = TRUE`)
	}
	b.WriteString(` ORDER BY c.name ASC, c.id ASC`)
	return b.String(), args
}

func (s *Store) listChainsWithFilter(ctx context.Context, op string, filter chainListFilter) ([]Chain, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, fmt.Errorf("%s: begin read tx: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query, args := buildChainListQuery(filter)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(op, err)
	}
	var out []Chain
	for rows.Next() {
		c, scanErr := scanChain(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("%s: scan chain: %w", op, scanErr)
		}
		out = append(out, *c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: iterate chains: %w", op, err)
	}

	if err := hydrateChainsHops(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListChains returns all chains with their ordered hops, sorted by name ASC, id ASC.
func (s *Store) ListChains(ctx context.Context) ([]Chain, error) {
	return s.listChainsWithFilter(ctx, "store: list chains", chainListFilter{})
}

// ListChainsUsingNode returns chains containing a hop referencing nodeID.
func (s *Store) ListChainsUsingNode(ctx context.Context, nodeID int64, enabledOnly bool) ([]Chain, error) {
	return s.listChainsWithFilter(ctx, "store: list chains using node", chainListFilter{
		nodeID:      &nodeID,
		enabledOnly: enabledOnly,
	})
}

// ListChainsUsingGateway returns chains referencing gatewayID.
func (s *Store) ListChainsUsingGateway(ctx context.Context, gatewayID int64, enabledOnly bool) ([]Chain, error) {
	return s.listChainsWithFilter(ctx, "store: list chains using gateway", chainListFilter{
		gatewayID:   &gatewayID,
		enabledOnly: enabledOnly,
	})
}

// UpdateChain atomically updates a chain's metadata and replaces all of its hops.
func (s *Store) UpdateChain(ctx context.Context, c *Chain) error {
	if err := validateAndPrepareChain(c, true); err != nil {
		return err
	}
	c.UpdatedAt = nowUTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin update chain: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	tag, err := tx.Exec(ctx, `
		UPDATE chains
		SET name = $1, label = $2, entry_port = $3, client_inbound_tag = $4, egress_mode = $5, gateway_id = $6,
		    enabled = $7, updated_at = $8
		WHERE id = $9`,
		c.Name, c.Label, c.EntryPort, c.ClientInboundTag, c.EgressMode, c.GatewayID,
		c.Enabled, c.UpdatedAt, c.ID,
	)
	if err != nil {
		return mapDBError("store: update chain", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM chain_hops WHERE chain_id = $1`, c.ID); err != nil {
		return mapDBError("store: clear chain hops", err)
	}
	if err := insertChainHopsTx(ctx, tx, c.ID, c.Hops); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit update chain: %w", err)
	}
	committed = true
	return nil
}

// UpdateChainProbe records the latest probe summary for a chain.
func (s *Store) UpdateChainProbe(
	ctx context.Context,
	id int64,
	ok bool,
	status string,
	rttMs int64,
	probeErr string,
	probedAt time.Time,
) error {
	if id <= 0 {
		return fmt.Errorf("%w: chain id must be > 0", ErrInvalidInput)
	}
	switch status {
	case "ok", "degraded":
		if !ok {
			return fmt.Errorf("%w: last_probe_ok must be true when last_probe_status is %q", ErrInvalidInput, status)
		}
	case "failed":
		if ok {
			return fmt.Errorf("%w: last_probe_ok must be false when last_probe_status is 'failed'", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: last_probe_status must be 'ok', 'degraded', or 'failed'", ErrInvalidInput)
	}
	if rttMs < 0 {
		rttMs = 0
	}
	if probedAt.IsZero() {
		probedAt = nowUTC()
	} else {
		probedAt = utcTime(probedAt)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE chains
		SET last_probe_ok = $1, last_probe_status = $2, last_probe_rtt_ms = $3,
		    last_probe_error = $4, last_probe_at = $5
		WHERE id = $6`,
		ok, status, rttMs, probeErr, probedAt, id,
	)
	if err != nil {
		return mapDBError("store: update chain probe", err)
	}
	return requireAffected(tag)
}

// DeleteChain deletes a chain by ID (cascading to chain_hops and subscription_chains).
func (s *Store) DeleteChain(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM chains WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete chain", err)
	}
	return requireAffected(tag)
}

// RestoreChainWithBindings atomically re-inserts a previously deleted Chain with its
// original ID, hops, and subscription bindings (used for fail-closed delete rollback).
func (s *Store) RestoreChainWithBindings(ctx context.Context, c *Chain, bindings []SubscriptionChain) error {
	if err := validateAndPrepareChain(c, true); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin restore chain: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if _, err := tx.Exec(ctx, `
		INSERT INTO chains(
			id, name, label, entry_port, client_inbound_tag, egress_mode, gateway_id, enabled,
			last_probe_ok, last_probe_status, last_probe_rtt_ms, last_probe_error, last_probe_at,
			created_at, updated_at
		)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		c.ID, c.Name, c.Label, c.EntryPort, c.ClientInboundTag, c.EgressMode, c.GatewayID, c.Enabled,
		c.LastProbeOK, c.LastProbeStatus, c.LastProbeRTTMs, c.LastProbeError, utcPtrTime(c.LastProbeAt),
		utcTime(c.CreatedAt), utcTime(c.UpdatedAt),
	); err != nil {
		return mapDBError("store: restore chain", err)
	}
	if _, err := tx.Exec(ctx, `
		SELECT CASE
			WHEN COALESCE(pg_sequence_last_value(pg_get_serial_sequence('chains', 'id')::regclass), 0) < $1
			THEN setval(pg_get_serial_sequence('chains', 'id'), $1, true)
			ELSE 0
		END`,
		c.ID,
	); err != nil {
		return mapDBError("store: sync chains identity sequence", err)
	}
	if err := insertChainHopsTx(ctx, tx, c.ID, c.Hops); err != nil {
		return err
	}
	for i := range bindings {
		created := bindings[i].CreatedAt
		if created.IsZero() {
			created = nowUTC()
		} else {
			created = utcTime(created)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
			VALUES($1, $2, $3, $4)
			ON CONFLICT DO NOTHING`,
			bindings[i].SubscriptionID, c.ID, bindings[i].ClientUUID, created,
		); err != nil {
			return mapDBError("store: restore subscription chain binding", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit restore chain: %w", err)
	}
	committed = true
	return nil
}

func validateSubscriptionBindings(subID int64, bindings []SubscriptionChain) error {
	if subID <= 0 {
		return fmt.Errorf("%w: subscription_id must be > 0", ErrInvalidInput)
	}
	seenChains := make(map[int64]bool, len(bindings))
	for i := range bindings {
		if bindings[i].ChainID <= 0 {
			return fmt.Errorf("%w: binding chain_id must be > 0", ErrInvalidInput)
		}
		if strings.TrimSpace(bindings[i].ClientUUID) == "" {
			return fmt.Errorf("%w: binding client_uuid is required", ErrInvalidInput)
		}
		if seenChains[bindings[i].ChainID] {
			return fmt.Errorf("%w: duplicate chain_id %d in subscription bindings", ErrInvalidInput, bindings[i].ChainID)
		}
		seenChains[bindings[i].ChainID] = true
	}
	return nil
}

// SetSubscriptionChains atomically replaces all chain bindings for a subscription.
func (s *Store) SetSubscriptionChains(ctx context.Context, subID int64, bindings []SubscriptionChain) error {
	if err := validateSubscriptionBindings(subID, bindings); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin set subscription chains: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM subscriptions WHERE id = $1 FOR UPDATE`, subID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return mapDBError("store: lookup subscription", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM subscription_chains WHERE subscription_id = $1`, subID); err != nil {
		return mapDBError("store: clear subscription chains", err)
	}

	now := nowUTC()
	for i := range bindings {
		b := &bindings[i]
		b.SubscriptionID = subID
		if b.CreatedAt.IsZero() {
			b.CreatedAt = now
		} else {
			b.CreatedAt = utcTime(b.CreatedAt)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
			VALUES($1, $2, $3, $4)`,
			subID, b.ChainID, b.ClientUUID, b.CreatedAt,
		); err != nil {
			return mapDBError("store: insert subscription chain", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit set subscription chains: %w", err)
	}
	committed = true
	return nil
}

func listSubscriptionChainsQuery(ctx context.Context, q pgQuerier, where string, args ...any) ([]SubscriptionChain, error) {
	query := `SELECT subscription_id, chain_id, client_uuid, created_at FROM subscription_chains`
	if where != "" {
		query += ` WHERE ` + where
	}
	query += ` ORDER BY subscription_id ASC, chain_id ASC`

	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list subscription chains", err)
	}
	defer rows.Close()

	var out []SubscriptionChain
	for rows.Next() {
		var sc SubscriptionChain
		if err := rows.Scan(&sc.SubscriptionID, &sc.ChainID, &sc.ClientUUID, &sc.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: scan subscription chain: %w", err)
		}
		sc.CreatedAt = utcTime(sc.CreatedAt)
		out = append(out, sc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscription chains: %w", err)
	}
	return out, nil
}

// ListSubscriptionChains returns all chain bindings for a subscription ordered by chain_id ASC.
func (s *Store) ListSubscriptionChains(ctx context.Context, subID int64) ([]SubscriptionChain, error) {
	return listSubscriptionChainsQuery(ctx, s.pool, "subscription_id = $1", subID)
}

// ListAllSubscriptionChains returns all subscription-to-chain bindings ordered by subscription_id ASC, chain_id ASC.
func (s *Store) ListAllSubscriptionChains(ctx context.Context) ([]SubscriptionChain, error) {
	return listSubscriptionChainsQuery(ctx, s.pool, "")
}
