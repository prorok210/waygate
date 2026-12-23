package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

const topologyAdvisoryUnlockTimeout = 5 * time.Second

// ClusterSnapshot holds a consistent point-in-time snapshot of all topology-relevant
// tables loaded within a single PostgreSQL REPEATABLE READ transaction.
type ClusterSnapshot struct {
	Nodes               []Node
	Subscriptions       []Subscription
	Chains              []Chain
	Gateways            []ExternalGateway
	SubscriptionChains  []SubscriptionChain
	AccessGroupChains   []AccessGroupChain
	Mirrors             []SubscriptionMirror
	RoutingProfiles     []RoutingProfile
	NodeRoutingProfiles []NodeRoutingProfile
}

// SubscriptionBindingsUpdate describes an atomic replacement of subscription_chains rows
// for one subscription inside a TopologyTx.
type SubscriptionBindingsUpdate struct {
	SubscriptionID int64
	Bindings       []SubscriptionChain
}

// TopologyTx executes snapshot reads and atomic topology mutations (chains, hops,
// subscription bindings, external gateways) inside a single serialized REPEATABLE READ
// PostgreSQL transaction.
type TopologyTx struct {
	tx pgx.Tx
}

// LoadClusterSnapshot loads a consistent read-only REPEATABLE READ snapshot of all
// cluster topology tables in a single PostgreSQL transaction.
func (s *Store) LoadClusterSnapshot(ctx context.Context) (*ClusterSnapshot, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
		IsoLevel:   pgx.RepeatableRead,
	})
	if err != nil {
		return nil, mapDBError("store: begin cluster snapshot", err)
	}
	defer func() { rollbackTxDetached(ctx, tx) }()

	return loadClusterSnapshotBatch(ctx, tx)
}

func rollbackTxDetached(ctx context.Context, tx pgx.Tx) {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), topologyAdvisoryUnlockTimeout)
	defer cancel()
	_ = tx.Rollback(rbCtx)
}

// WithTopologyTx acquires a schema-scoped PostgreSQL advisory lock, starts a fresh
// post-lock REPEATABLE READ transaction, and runs fn. Commits only when fn returns nil.
func (s *Store) WithTopologyTx(ctx context.Context, fn func(txCtx context.Context, tx *TopologyTx) error) error {
	if fn == nil {
		return fmt.Errorf("%w: topology transaction callback is required", ErrInvalidInput)
	}
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return mapDBError("store: acquire topology tx connection", err)
	}

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('waygate:topology'), hashtext(current_schema()))`); err != nil {
		conn.Release()
		return mapDBError("store: lock topology advisory lock", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), topologyAdvisoryUnlockTimeout)
		defer cancel()
		if _, uerr := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext('waygate:topology'), hashtext(current_schema()))`); uerr != nil {
			// Never return a connection with a still-held session advisory lock to the pool.
			_ = conn.Conn().Close(unlockCtx)
		}
		conn.Release()
	}()

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return mapDBError("store: begin topology tx", err)
	}
	committed := false
	defer func() {
		if !committed {
			rollbackTxDetached(ctx, tx)
		}
	}()

	if err := fn(ctx, &TopologyTx{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit topology tx", err)
	}
	committed = true
	return nil
}

// LoadSnapshot loads all topology-relevant tables from the transaction's consistent snapshot.
func (t *TopologyTx) LoadSnapshot(ctx context.Context) (*ClusterSnapshot, error) {
	return loadClusterSnapshotBatch(ctx, t.tx)
}

// CreateChain inserts a new chain and its ordered hops within the active topology transaction.
func (t *TopologyTx) CreateChain(ctx context.Context, c *Chain) error {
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

	var chainID int64
	if err := t.tx.QueryRow(ctx, `
		INSERT INTO chains(name, label, entry_port, client_inbound_tag, egress_mode, gateway_id, enabled, created_at, updated_at)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		c.Name, c.Label, c.EntryPort, c.ClientInboundTag, c.EgressMode, c.GatewayID,
		c.Enabled, c.CreatedAt, c.UpdatedAt,
	).Scan(&chainID); err != nil {
		return mapDBError("store: create chain", err)
	}
	if err := insertChainHopsTx(ctx, t.tx, chainID, c.Hops); err != nil {
		return err
	}
	c.ID = chainID
	return nil
}

// UpdateChainWithBindings atomically updates a chain, replaces its hops, and applies all
// affected subscription_chains reallocations within the active topology transaction.
func (t *TopologyTx) UpdateChainWithBindings(ctx context.Context, c *Chain, updates []SubscriptionBindingsUpdate) error {
	if err := validateAndPrepareChain(c, true); err != nil {
		return err
	}
	for i := range updates {
		if err := validateSubscriptionBindings(updates[i].SubscriptionID, updates[i].Bindings); err != nil {
			return err
		}
	}
	c.UpdatedAt = nowUTC()

	tag, err := t.tx.Exec(ctx, `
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
	if _, err := t.tx.Exec(ctx, `DELETE FROM chain_hops WHERE chain_id = $1`, c.ID); err != nil {
		return mapDBError("store: clear chain hops", err)
	}
	if err := insertChainHopsTx(ctx, t.tx, c.ID, c.Hops); err != nil {
		return err
	}
	return applySubscriptionBindingsUpdatesTx(ctx, t.tx, updates)
}

// DeleteChain deletes a chain by ID within the active topology transaction.
func (t *TopologyTx) DeleteChain(ctx context.Context, id int64) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM chains WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete chain", err)
	}
	return requireAffected(tag)
}

// UpdateExternalGateway updates mutable gateway configuration within the active topology transaction.
func (t *TopologyTx) UpdateExternalGateway(ctx context.Context, gw *ExternalGateway) error {
	if gw == nil || gw.ID <= 0 || gw.Name == "" || gw.Protocol == "" || gw.ConfigEnc == "" {
		return fmt.Errorf("%w: external gateway id, name, protocol, and config_enc are required", ErrInvalidInput)
	}
	if gw.SummaryJSON == "" {
		gw.SummaryJSON = "{}"
	}
	gw.UpdatedAt = nowUTC()

	tag, err := t.tx.Exec(ctx, `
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

func applySubscriptionBindingsUpdatesTx(ctx context.Context, tx pgx.Tx, updates []SubscriptionBindingsUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	sorted := slices.Clone(updates)
	slices.SortStableFunc(sorted, func(a, b SubscriptionBindingsUpdate) int {
		return cmp.Compare(a.SubscriptionID, b.SubscriptionID)
	})
	now := nowUTC()
	for _, upd := range sorted {
		if err := replaceSubscriptionChainsTx(ctx, tx, upd.SubscriptionID, upd.Bindings, now); err != nil {
			return err
		}
	}
	return nil
}

func replaceSubscriptionChainsTx(ctx context.Context, tx pgx.Tx, subID int64, bindings []SubscriptionChain, now time.Time) error {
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
	for i := range bindings {
		b := bindings[i]
		created := now
		if !b.CreatedAt.IsZero() {
			created = utcTime(b.CreatedAt)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
			VALUES($1, $2, $3, $4)`,
			subID, b.ChainID, b.ClientUUID, created,
		); err != nil {
			return mapDBError("store: insert subscription chain", err)
		}
	}
	return nil
}

const (
	// Initial slice capacity allocated lazily once the first row arrives so empty
	// tables allocate zero backing arrays while populated clusters skip tiny 1->2->4->8 growths.
	defaultSnapshotSliceCap = 16

	// Matches routingProfileSelectColumns column order while replacing the correlated
	// COUNT(*) subquery with 0; BoundNodes is tallied in-memory from node_routing_profiles.
	snapshotRoutingProfilesSQL = `
		SELECT rp.id, rp.name, rp.core_type, rp.description, rp.rules_json::text, rp.enabled,
		       0 AS bound_nodes, rp.created_at, rp.updated_at
		FROM routing_profiles rp
		ORDER BY rp.name ASC, rp.id ASC`

	snapshotChainHopsSQL = `
		SELECT id, chain_id, hop_order, kind, node_id, gateway_id, transit_family,
		       transit_inbound_tag, fallback_transit_inbound_tag, transit_uuid,
		       pool_group, pool_strategy, transit_protocol
		FROM chain_hops
		ORDER BY chain_id ASC, hop_order ASC`
)

// loadClusterSnapshotBatch pipelines all 10 snapshot queries in a single pgx.Batch
// round-trip inside the caller's REPEATABLE READ transaction, preserving identical
// ordering, nil-vs-empty slice semantics, and point-in-time isolation.
func loadClusterSnapshotBatch(ctx context.Context, tx pgx.Tx) (*ClusterSnapshot, error) {
	var batch pgx.Batch
	batch.Queue(`SELECT ` + nodeSelectColumns + ` FROM nodes ORDER BY name ASC, id ASC`)
	batch.Queue(`SELECT ` + subscriptionSelectColumns + subscriptionFromJoin + ` ORDER BY u.username ASC, s.name ASC, s.id ASC`)
	batch.Queue(`SELECT ` + chainSelectColumns + ` FROM chains c ORDER BY c.name ASC, c.id ASC`)
	batch.Queue(snapshotChainHopsSQL)
	batch.Queue(`SELECT ` + externalGatewaySelectColumns + ` FROM external_gateways ORDER BY name ASC, id ASC`)
	batch.Queue(`SELECT subscription_id, chain_id, client_uuid, created_at FROM subscription_chains ORDER BY subscription_id ASC, chain_id ASC`)
	batch.Queue(`SELECT group_id, chain_id FROM access_group_chains ORDER BY group_id ASC, chain_id ASC`)
	batch.Queue(`SELECT ` + mirrorSelectColumns + ` FROM subscription_mirrors m JOIN nodes n ON n.id = m.node_id ORDER BY m.id ASC`)
	batch.Queue(snapshotRoutingProfilesSQL)
	batch.Queue(`SELECT node_id, profile_id, priority FROM node_routing_profiles ORDER BY node_id ASC, priority ASC, profile_id ASC`)

	br := tx.SendBatch(ctx, &batch)
	closed := false
	defer func() {
		if !closed {
			_ = br.Close()
		}
	}()

	snap, err := readClusterSnapshotBatchResults(br)
	if err != nil {
		return nil, err
	}
	closed = true
	if err := br.Close(); err != nil {
		return nil, mapDBError("store: close cluster snapshot batch", err)
	}
	return snap, nil
}

func readClusterSnapshotBatchResults(br pgx.BatchResults) (*ClusterSnapshot, error) {
	nodes, err := readBatchSlice(br, "nodes", false, func(rows pgx.Rows) (Node, error) {
		n, serr := scanNode(rows)
		if serr != nil {
			return Node{}, serr
		}
		return *n, nil
	})
	if err != nil {
		return nil, err
	}
	subs, err := readBatchSlice(br, "subscriptions", false, func(rows pgx.Rows) (Subscription, error) {
		sub, serr := scanSubscription(rows)
		if serr != nil {
			return Subscription{}, serr
		}
		return *sub, nil
	})
	if err != nil {
		return nil, err
	}
	chains, err := readBatchSlice(br, "chains", false, func(rows pgx.Rows) (Chain, error) {
		c, serr := scanChain(rows)
		if serr != nil {
			return Chain{}, serr
		}
		return *c, nil
	})
	if err != nil {
		return nil, err
	}
	if err := readChainHopsInto(br, chains); err != nil {
		return nil, err
	}
	return readClusterSnapshotSecondaryResults(br, &ClusterSnapshot{
		Nodes:         nodes,
		Subscriptions: subs,
		Chains:        chains,
	})
}

func readClusterSnapshotSecondaryResults(br pgx.BatchResults, snap *ClusterSnapshot) (*ClusterSnapshot, error) {
	gateways, err := readBatchSlice(br, "external gateways", false, func(rows pgx.Rows) (ExternalGateway, error) {
		gw, serr := scanExternalGateway(rows)
		if serr != nil {
			return ExternalGateway{}, serr
		}
		return *gw, nil
	})
	if err != nil {
		return nil, err
	}
	subChains, err := readBatchSlice(br, "subscription chains", false, func(rows pgx.Rows) (SubscriptionChain, error) {
		var sc SubscriptionChain
		if serr := rows.Scan(&sc.SubscriptionID, &sc.ChainID, &sc.ClientUUID, &sc.CreatedAt); serr != nil {
			return SubscriptionChain{}, serr
		}
		sc.CreatedAt = utcTime(sc.CreatedAt)
		return sc, nil
	})
	if err != nil {
		return nil, err
	}
	groupChains, err := readBatchSlice(br, "access group chains", true, func(rows pgx.Rows) (AccessGroupChain, error) {
		var link AccessGroupChain
		if serr := rows.Scan(&link.GroupID, &link.ChainID); serr != nil {
			return AccessGroupChain{}, serr
		}
		return link, nil
	})
	if err != nil {
		return nil, err
	}
	mirrors, err := readBatchSlice(br, "mirrors", true, func(rows pgx.Rows) (SubscriptionMirror, error) {
		item, serr := scanSubscriptionMirror(rows)
		if serr != nil {
			return SubscriptionMirror{}, serr
		}
		return *item, nil
	})
	if err != nil {
		return nil, err
	}
	routingProfiles, err := readBatchSlice(br, "routing profiles", true, func(rows pgx.Rows) (RoutingProfile, error) {
		p, serr := scanRoutingProfile(rows)
		if serr != nil {
			return RoutingProfile{}, serr
		}
		return *p, nil
	})
	if err != nil {
		return nil, err
	}
	nodeRoutingProfiles, err := readBatchSlice(br, "node routing profiles", true, func(rows pgx.Rows) (NodeRoutingProfile, error) {
		var b NodeRoutingProfile
		if serr := rows.Scan(&b.NodeID, &b.ProfileID, &b.Priority); serr != nil {
			return NodeRoutingProfile{}, serr
		}
		return b, nil
	})
	if err != nil {
		return nil, err
	}
	populateRoutingProfileBoundCounts(routingProfiles, nodeRoutingProfiles)
	snap.Gateways = gateways
	snap.SubscriptionChains = subChains
	snap.AccessGroupChains = groupChains
	snap.Mirrors = mirrors
	snap.RoutingProfiles = routingProfiles
	snap.NodeRoutingProfiles = nodeRoutingProfiles
	return snap, nil
}

func readBatchSlice[T any](br pgx.BatchResults, label string, emptyNonNil bool, scan func(pgx.Rows) (T, error)) ([]T, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, mapDBError("store: list "+label, err)
	}
	defer rows.Close()

	var out []T
	if emptyNonNil {
		out = make([]T, 0)
	}
	for rows.Next() {
		item, serr := scan(rows)
		if serr != nil {
			return nil, fmt.Errorf("store: scan %s: %w", label, serr)
		}
		if len(out) == 0 {
			out = make([]T, 0, defaultSnapshotSliceCap)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate %s: %w", label, err)
	}
	return out, nil
}

func readChainHopsInto(br pgx.BatchResults, chains []Chain) error {
	rows, err := br.Query()
	if err != nil {
		return mapDBError("store: list chain hops", err)
	}
	defer rows.Close()

	var idxByID map[int64]int
	if len(chains) > 0 {
		idxByID = make(map[int64]int, len(chains))
		for i := range chains {
			idxByID[chains[i].ID] = i
		}
	}
	for rows.Next() {
		h, serr := scanChainHop(rows)
		if serr != nil {
			return fmt.Errorf("store: scan chain hop: %w", serr)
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

func populateRoutingProfileBoundCounts(profiles []RoutingProfile, bindings []NodeRoutingProfile) {
	if len(profiles) == 0 || len(bindings) == 0 {
		return
	}
	counts := make(map[int64]int, len(profiles))
	for i := range bindings {
		counts[bindings[i].ProfileID]++
	}
	for i := range profiles {
		profiles[i].BoundNodes = counts[profiles[i].ID]
	}
}
