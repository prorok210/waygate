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

	return loadClusterSnapshotQuery(ctx, tx)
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
	return loadClusterSnapshotQuery(ctx, t.tx)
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

func loadClusterSnapshotQuery(ctx context.Context, q pgQuerier) (*ClusterSnapshot, error) {
	nodes, err := listNodesQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	subs, err := listSubscriptionsQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	chains, err := listChainsQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	gateways, err := listExternalGatewaysQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	subChains, err := listSubscriptionChainsQuery(ctx, q, "")
	if err != nil {
		return nil, err
	}
	groupChains, err := listAllAccessGroupChainsQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	mirrors, err := listMirrorsQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	routingProfiles, err := listRoutingProfilesQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	nodeRoutingProfiles, err := listAllNodeRoutingProfilesQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	return &ClusterSnapshot{
		Nodes:               nodes,
		Subscriptions:       subs,
		Chains:              chains,
		Gateways:            gateways,
		SubscriptionChains:  subChains,
		AccessGroupChains:   groupChains,
		Mirrors:             mirrors,
		RoutingProfiles:     routingProfiles,
		NodeRoutingProfiles: nodeRoutingProfiles,
	}, nil
}

func listNodesQuery(ctx context.Context, q pgQuerier) ([]Node, error) {
	rows, err := q.Query(ctx, `SELECT `+nodeSelectColumns+` FROM nodes ORDER BY name ASC, id ASC`)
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

func listSubscriptionsQuery(ctx context.Context, q pgQuerier) ([]Subscription, error) {
	rows, err := q.Query(ctx, `SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` ORDER BY u.username ASC, s.name ASC, s.id ASC`)
	if err != nil {
		return nil, mapDBError("store: list subscriptions", err)
	}
	defer rows.Close()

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

func listChainsQuery(ctx context.Context, q pgQuerier) ([]Chain, error) {
	rows, err := q.Query(ctx, `SELECT `+chainSelectColumns+` FROM chains c ORDER BY c.name ASC, c.id ASC`)
	if err != nil {
		return nil, mapDBError("store: list chains", err)
	}
	var out []Chain
	for rows.Next() {
		c, scanErr := scanChain(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("store: scan chain: %w", scanErr)
		}
		out = append(out, *c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate chains: %w", err)
	}
	if err := hydrateChainsHops(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

func listExternalGatewaysQuery(ctx context.Context, q pgQuerier) ([]ExternalGateway, error) {
	rows, err := q.Query(ctx, `SELECT `+externalGatewaySelectColumns+` FROM external_gateways ORDER BY name ASC, id ASC`)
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

func listMirrorsQuery(ctx context.Context, q pgQuerier) ([]SubscriptionMirror, error) {
	rows, err := q.Query(ctx, `
		SELECT `+mirrorSelectColumns+`
		FROM subscription_mirrors m
		JOIN nodes n ON n.id = m.node_id
		ORDER BY m.id ASC`)
	if err != nil {
		return nil, mapDBError("store: list mirrors", err)
	}
	defer rows.Close()

	out := make([]SubscriptionMirror, 0)
	for rows.Next() {
		item, err := scanSubscriptionMirror(rows)
		if err != nil {
			return nil, mapDBError("store: scan mirror", err)
		}
		out = append(out, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError("store: iterate mirrors", err)
	}
	return out, nil
}
