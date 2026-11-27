package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var rfc4122UUIDv4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestMigrationV6ToV7LosslessUpgrade(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "upgrade", "v6.db")
	require.NoError(t, ensureSecureParentDir(filepath.Dir(dbPath)))

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, "PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;")
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`)
	require.NoError(t, err)

	allMigs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range allMigs {
		if m.version >= 7 {
			continue
		}
		_, execErr := rawDB.ExecContext(ctx, m.sql)
		require.NoError(t, execErr, "apply v%d", m.version)
		_, execErr = rawDB.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`,
			m.version, "2026-01-01T00:00:00.000000000Z",
		)
		require.NoError(t, execErr)
	}

	ts1 := "2026-05-01T10:00:00.000000000Z"
	ts2 := "2026-05-02T12:00:00.000000000Z"

	// Insert exit with id=5 and relays with ids 2 & 3 (relay id < exit id tests self-FK ordering).
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(
			id, name, role, agent_addr, public_ipv4, public_ipv6, public_domain,
			relay_slot_ports_json, client_transport, target_exit_node_id, enabled, created_at, updated_at
		) VALUES
			(5, 'Exit-EU', 'exit', '10.250.0.5:9223', '198.51.100.5', '2001:db8::5', 'exit.example.com', '{}', 'xhttp', NULL, 1, ?, ?),
			(2, 'Relay-MSK', 'relay', '10.250.0.2:9223', '192.0.2.2', '', '', '{"1":4443}', 'vision', 5, 1, ?, ?),
			(3, 'Relay-Auto', 'relay', '10.250.0.3:9223', '192.0.2.3', '', '', '{}', 'xhttp', NULL, 1, ?, ?)`,
		ts1, ts2, ts1, ts2, ts1, ts2,
	)
	require.NoError(t, err)

	// Historical FK-referencing records across all 4 rebuilt child tables.
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO metric_samples(id, node_id, ts, cpu_pct, mem_used_bytes, mem_total_bytes, net_rx_bps, net_tx_bps, disk_used_pct, load1, xray_up, active_users)
		VALUES (10, 2, 1777600000, 33.5, 512, 1024, 100, 200, 25.0, 0.75, 1, 4),
		       (11, 5, 1777600060, 12.5, 256, 1024, 300, 400, 30.0, 0.25, 1, 2)`)
	require.NoError(t, err)

	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO alert_rules(id, name, metric, operator, threshold, duration_sec, severity, enabled)
		VALUES (4, 'cpu-high', 'cpu_pct', '>', 80.0, 60, 'warning', 1)`)
	require.NoError(t, err)

	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO alert_events(id, rule_id, node_id, state, value, message, fired_at, resolved_at)
		VALUES (7, 4, 2, 'firing', 85.0, 'high cpu', ?, NULL),
		       (8, 4, NULL, 'resolved', 10.0, 'cluster ok', ?, ?)`,
		ts1, ts1, ts2,
	)
	require.NoError(t, err)

	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO ip_checks(id, node_id, ip, family, port, ok, rtt_ms, detail, checked_at)
		VALUES (20, 5, '198.51.100.5', 'ipv4', 443, 1, 15, 'ok', ?),
		       (21, 5, '2001:db8::5', 'ipv6', 443, 1, 22, 'v6 ok', ?)`,
		ts1, ts2,
	)
	require.NoError(t, err)

	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO providers(id, name, kind, category, config_enc, created_at, updated_at)
		VALUES (3, 'manual-vm', 'manual', 'vm', 'v1:prov', ?, ?)`,
		ts1, ts1,
	)
	require.NoError(t, err)

	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO ip_rotations(id, node_id, provider_id, state, old_ipv4, new_ipv4, plan_json, rollback_json, error, created_at, updated_at)
		VALUES (9, 5, 3, 'completed', '198.51.100.4', '198.51.100.5', '{"ok":true}', '{}', '', ?, ?)`,
		ts1, ts2,
	)
	require.NoError(t, err)

	// Upstreams: duplicate name across slots 0 & 1 plus one unique name.
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO upstreams(id, slot, name, protocol, config_enc, summary_json, last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip, last_probe_at, last_probe_error, created_at)
		VALUES
			(2, 0, 'shared-gw', 'socks', 'v1:gw0', '{"host":"203.0.113.2"}', 0, 0, '', ?, 'timeout', ?),
			(5, 1, 'shared-gw', 'vless', 'v1:gw1', '{"host":"203.0.113.5"}', 1, 35, '203.0.113.5', ?, '', ?),
			(8, 1, 'unique-gw', 'http',  'v1:gw8', '{"host":"203.0.113.8"}', NULL, 0, '', NULL, '', ?)`,
		ts1, ts1, ts2, ts1, ts2,
	)
	require.NoError(t, err)

	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO egress_slots(slot, mode, active_upstream_id, transit_uuid, label, updated_at)
		VALUES
			(0, 'direct', NULL, ?, 'Direct', ?),
			(1, 'upstream', 5, ?, 'EU Socks', ?)`,
		testUUID(t), ts1, testUUID(t), ts2,
	)
	require.NoError(t, err)

	uuidAlice := testUUID(t)
	uuidBob := testUUID(t)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO users(id, username, display_name, telegram_id, status, note, created_at, updated_at)
		VALUES (1, 'alice', 'Alice', '', 'active', '', ?, ?),
		       (2, 'bob', 'Bob', '', 'active', '', ?, ?)`,
		ts1, ts1, ts1, ts1,
	)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO subscriptions(id, user_id, name, xray_email, vless_uuid, sub_token, status, assigned_slot, allow_direct, created_at, updated_at)
		VALUES
			(10, 1, 'phone', 'alice/phone', ?, 'tok-alice', 'active', 0, 0, ?, ?),
			(11, 2, 'laptop', 'bob/laptop', ?, 'tok-bob', 'active', 1, 1, ?, ?)`,
		uuidAlice, ts1, ts2, uuidBob, ts1, ts2,
	)
	require.NoError(t, err)

	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 7, ver)

	// Zero foreign_key_check violations and zero *_legacy tables left behind.
	fkRows, err := st.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	require.NoError(t, err)
	assert.False(t, fkRows.Next(), "expected zero foreign_key_check violations")
	require.NoError(t, fkRows.Err())
	require.NoError(t, fkRows.Close())

	for _, legacyTbl := range []string{
		"nodes_legacy", "metric_samples_legacy", "alert_events_legacy", "ip_checks_legacy", "ip_rotations_legacy",
	} {
		var cnt int
		require.NoError(t, st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, legacyTbl).Scan(&cnt))
		assert.Zero(t, cnt, "legacy table %s should be dropped", legacyTbl)
	}

	// Verify nodes preserved IDs and fields + new columns defaulted safely.
	exitNode, err := st.GetNodeByID(ctx, 5)
	require.NoError(t, err)
	assert.Equal(t, "Exit-EU", exitNode.Name)
	assert.Equal(t, "exit.example.com", exitNode.PublicDomain)
	assert.False(t, exitNode.PublishIPv6)
	assert.Empty(t, exitNode.WGIP)

	relayMSK, err := st.GetNodeByID(ctx, 2)
	require.NoError(t, err)
	require.NotNil(t, relayMSK.TargetExitNodeID)
	assert.Equal(t, int64(5), *relayMSK.TargetExitNodeID)

	// Verify 100% of historical rows preserved across all 4 rebuilt child tables.
	samples, err := st.ListMetricSamples(ctx, 2, 1777599999, 1777600100)
	require.NoError(t, err)
	require.Len(t, samples, 1)
	assert.Equal(t, int64(10), samples[0].ID)
	assert.InDelta(t, 33.5, samples[0].CPUPct, 1e-9)

	alerts, err := st.ListAlertEvents(ctx, "", 10)
	require.NoError(t, err)
	require.Len(t, alerts, 2)

	checks, err := st.ListIPChecks(ctx, 5, 10)
	require.NoError(t, err)
	require.Len(t, checks, 2)

	rot, err := st.GetIPRotationByID(ctx, 9)
	require.NoError(t, err)
	assert.Equal(t, int64(5), rot.NodeID)
	require.NotNil(t, rot.ProviderID)
	assert.Equal(t, int64(3), *rot.ProviderID)

	// Verify sqlite_sequence preserved above legacy max IDs across all rebuilt tables.
	seqWant := map[string]int64{
		"nodes":             5,
		"metric_samples":    11,
		"alert_events":      8,
		"ip_checks":         21,
		"ip_rotations":      9,
		"external_gateways": 8,
	}
	for tbl, minSeq := range seqWant {
		var seq int64
		require.NoError(t, st.db.QueryRowContext(ctx, `SELECT seq FROM sqlite_sequence WHERE name = ?`, tbl).Scan(&seq))
		assert.GreaterOrEqual(t, seq, minSeq, "sqlite_sequence for %s", tbl)
	}

	// Verify external_gateways migrated from upstreams with duplicate names disambiguated.
	gws, err := st.ListExternalGateways(ctx)
	require.NoError(t, err)
	require.Len(t, gws, 3)

	gw2, err := st.GetExternalGatewayByID(ctx, 2)
	require.NoError(t, err)
	assert.Equal(t, "shared-gw #2", gw2.Name)
	assert.Equal(t, ts1, formatTime(gw2.UpdatedAt))

	gw5, err := st.GetExternalGatewayByID(ctx, 5)
	require.NoError(t, err)
	assert.Equal(t, "shared-gw #5", gw5.Name)
	assert.Equal(t, ts1, formatTime(gw5.UpdatedAt))
	require.NotNil(t, gw5.LastProbeOK)
	assert.True(t, *gw5.LastProbeOK)
	assert.Equal(t, "203.0.113.5", gw5.LastProbeEgressIP)

	gw8, err := st.GetExternalGatewayByID(ctx, 8)
	require.NoError(t, err)
	assert.Equal(t, "unique-gw", gw8.Name)

	// Verify migrated chains:
	// - relay-msk-to-exit-eu-s0 (2-hop, legacy_slot=0)
	// - relay-msk-to-exit-eu-s1 (2-hop, entry_port=4443, egress_mode=gateway, gateway_id=5, legacy_slot=1)
	// - relay-auto-to-exit-eu-s0 (2-hop, auto-resolved exit 5, legacy_slot=0)
	// - exit-eu-direct (1-hop, legacy_slot=nil)
	chains, err := st.ListChains(ctx)
	require.NoError(t, err)
	require.Len(t, chains, 4)

	cMskS0, err := st.GetChainByName(ctx, "relay-msk-to-exit-eu-s0")
	require.NoError(t, err)
	assert.Equal(t, 0, cMskS0.EntryPort)
	assert.Equal(t, "direct", cMskS0.EgressMode)
	require.NotNil(t, cMskS0.LegacySlot)
	assert.Equal(t, 0, *cMskS0.LegacySlot)
	require.Len(t, cMskS0.Hops, 2)
	assert.Equal(t, int64(2), cMskS0.Hops[0].NodeID)
	assert.Empty(t, cMskS0.Hops[0].TransitUUID)
	assert.Equal(t, int64(5), cMskS0.Hops[1].NodeID)
	assert.Equal(t, "ipv4", cMskS0.Hops[1].TransitFamily)
	assert.Regexp(t, rfc4122UUIDv4Re, cMskS0.Hops[1].TransitUUID)

	cMskS1, err := st.GetChainByName(ctx, "relay-msk-to-exit-eu-s1")
	require.NoError(t, err)
	assert.Equal(t, 4443, cMskS1.EntryPort)
	assert.Equal(t, "gateway", cMskS1.EgressMode)
	require.NotNil(t, cMskS1.GatewayID)
	assert.Equal(t, int64(5), *cMskS1.GatewayID)
	require.NotNil(t, cMskS1.LegacySlot)
	assert.Equal(t, 1, *cMskS1.LegacySlot)
	require.Len(t, cMskS1.Hops, 2)
	assert.Regexp(t, rfc4122UUIDv4Re, cMskS1.Hops[1].TransitUUID)
	assert.NotEqual(t, cMskS0.Hops[1].TransitUUID, cMskS1.Hops[1].TransitUUID)

	cAutoS0, err := st.GetChainByName(ctx, "relay-auto-to-exit-eu-s0")
	require.NoError(t, err)
	require.Len(t, cAutoS0.Hops, 2)
	assert.Equal(t, int64(3), cAutoS0.Hops[0].NodeID)
	assert.Equal(t, int64(5), cAutoS0.Hops[1].NodeID)

	cExitDirect, err := st.GetChainByName(ctx, "exit-eu-direct")
	require.NoError(t, err)
	assert.Nil(t, cExitDirect.LegacySlot)
	assert.Equal(t, "direct", cExitDirect.EgressMode)
	require.Len(t, cExitDirect.Hops, 1)
	assert.Equal(t, int64(5), cExitDirect.Hops[0].NodeID)

	// Verify subscription_chains preserved vless_uuid and slot/allow_direct semantics.
	aliceBindings, err := st.ListSubscriptionChains(ctx, 10)
	require.NoError(t, err)
	require.Len(t, aliceBindings, 2)
	aliceChainIDs := map[int64]bool{}
	for _, b := range aliceBindings {
		assert.Equal(t, uuidAlice, b.ClientUUID)
		aliceChainIDs[b.ChainID] = true
	}
	assert.True(t, aliceChainIDs[cMskS0.ID])
	assert.True(t, aliceChainIDs[cAutoS0.ID])
	assert.False(t, aliceChainIDs[cExitDirect.ID], "allow_direct=0 must not bind 1-hop exit chain")

	bobBindings, err := st.ListSubscriptionChains(ctx, 11)
	require.NoError(t, err)
	require.Len(t, bobBindings, 2)
	bobChainIDs := map[int64]bool{}
	for _, b := range bobBindings {
		assert.Equal(t, uuidBob, b.ClientUUID)
		bobChainIDs[b.ChainID] = true
	}
	assert.True(t, bobChainIDs[cMskS1.ID])
	assert.True(t, bobChainIDs[cExitDirect.ID], "allow_direct=1 must bind 1-hop exit chain")

	// Inserting a new node & gateway above migrated max IDs succeeds cleanly.
	newNode := &Node{Name: "node-universal", AgentAddr: "10.250.0.20:9223", PublishIPv6: true, WGIP: "10.250.0.20", Enabled: true}
	require.NoError(t, st.CreateNode(ctx, newNode))
	assert.Greater(t, newNode.ID, int64(5))
	assert.Equal(t, "node", newNode.Role)

	newGW := &ExternalGateway{Name: "post-upgrade-gw", Protocol: "socks", ConfigEnc: "v1:new"}
	require.NoError(t, st.CreateExternalGateway(ctx, newGW))
	assert.Greater(t, newGW.ID, int64(8))
}

func (s *StoreSuite) TestUniversalNodesExternalGatewaysChainsAndBindingsCRUD() {
	// 1. Universal Node defaults role="" -> "node", persists publish_ipv6 and wg_ip.
	uNode1 := &Node{
		Name:        "uni-1",
		AgentAddr:   "10.250.0.101:9223",
		PublicIPv4:  "192.0.2.101",
		PublicIPv6:  "2001:db8::101",
		PublishIPv6: true,
		WGIP:        "10.250.0.101",
		Enabled:     true,
	}
	uNode2 := &Node{
		Name:        "uni-2",
		Role:        "node",
		AgentAddr:   "10.250.0.102:9223",
		PublicIPv4:  "192.0.2.102",
		PublicIPv6:  "2001:db8::102",
		PublishIPv6: false,
		WGIP:        "10.250.0.102",
		Enabled:     true,
	}
	uNode3 := &Node{
		Name:       "uni-3",
		Role:       "node",
		AgentAddr:  "10.250.0.103:9223",
		PublicIPv4: "198.51.100.103",
		WGIP:       "10.250.0.103",
		Enabled:    true,
	}
	uNode4 := &Node{
		Name:       "uni-4",
		Role:       "node",
		AgentAddr:  "10.250.0.104:9223",
		PublicIPv4: "203.0.113.104",
		WGIP:       "10.250.0.104",
		Enabled:    true,
	}
	for _, n := range []*Node{uNode1, uNode2, uNode3, uNode4} {
		s.Require().NoError(s.store.CreateNode(s.ctx, n))
	}

	gotN1, err := s.store.GetNodeByID(s.ctx, uNode1.ID)
	s.Require().NoError(err)
	s.Equal("node", gotN1.Role)
	s.True(gotN1.PublishIPv6)
	s.Equal("10.250.0.101", gotN1.WGIP)

	universalList, err := s.store.ListNodes(s.ctx, NodeFilter{Role: "node", EnabledOnly: true})
	s.Require().NoError(err)
	s.Len(universalList, 4)

	// UpdateNode updates publish_ipv6 and wg_ip.
	gotN1.PublishIPv6 = false
	gotN1.WGIP = "fd00:db8::101"
	s.Require().NoError(s.store.UpdateNode(s.ctx, gotN1))
	reloadedN1, err := s.store.GetNodeByName(s.ctx, "uni-1")
	s.Require().NoError(err)
	s.False(reloadedN1.PublishIPv6)
	s.Equal("fd00:db8::101", reloadedN1.WGIP)

	// 2. ExternalGateway CRUD, probe updates, duplicate conflict, and validation.
	gw := &ExternalGateway{
		Name:        "eu-wg",
		Protocol:    "wireguard",
		ConfigEnc:   "v1:wg-secret",
		SummaryJSON: `{"endpoint":"203.0.113.200:51820"}`,
	}
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw))
	s.Require().ErrorIs(s.store.CreateExternalGateway(s.ctx, &ExternalGateway{
		Name: "eu-wg", Protocol: "socks", ConfigEnc: "v1:dup",
	}), ErrConflict)
	s.Require().ErrorIs(s.store.CreateExternalGateway(s.ctx, &ExternalGateway{
		Name: "bad-proto", Protocol: "ftp", ConfigEnc: "v1:bad",
	}), ErrInvalidInput)

	probeAt := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateExternalGatewayProbe(s.ctx, gw.ID, true, 28, "203.0.113.200", probeAt, ""))
	gotGW, err := s.store.GetExternalGatewayByName(s.ctx, "eu-wg")
	s.Require().NoError(err)
	s.Require().NotNil(gotGW.LastProbeOK)
	s.True(*gotGW.LastProbeOK)
	s.Equal(int64(28), gotGW.LastProbeRTTMs)
	s.Equal("203.0.113.200", gotGW.LastProbeEgressIP)

	gotGW.Name = "eu-wg-renamed"
	gotGW.Protocol = "socks"
	gotGW.ConfigEnc = "v1:socks-secret"
	s.Require().NoError(s.store.UpdateExternalGateway(s.ctx, gotGW))
	gotGWByID, err := s.store.GetExternalGatewayByID(s.ctx, gw.ID)
	s.Require().NoError(err)
	s.Equal("eu-wg-renamed", gotGWByID.Name)
	s.Equal("socks", gotGWByID.Protocol)

	// 3. Chain CRUD: 1-hop, 2-hop gateway, 4-hop wg0/ipv6/ipv4, validation, queries.
	c1 := &Chain{
		Name:       "c-direct-1hop",
		Label:      "Direct 1-Hop",
		EntryPort:  0,
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c1))
	s.Equal("ipv4", c1.Hops[0].TransitFamily)

	c4 := &Chain{
		Name:       "c-4hop-wg0",
		Label:      "Four Hop WG0",
		EntryPort:  8445,
		EgressMode: "gateway",
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID, TransitFamily: "ipv4"},
			{HopOrder: 1, NodeID: uNode2.ID, TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
			{HopOrder: 2, NodeID: uNode3.ID, TransitFamily: "ipv6", TransitUUID: testUUID(s.T())},
			{HopOrder: 3, NodeID: uNode4.ID, TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c4))

	gotC4, err := s.store.GetChainByID(s.ctx, c4.ID)
	s.Require().NoError(err)
	s.Require().Len(gotC4.Hops, 4)
	s.Equal("wg0", gotC4.Hops[1].TransitFamily)
	s.Equal("ipv6", gotC4.Hops[2].TransitFamily)
	s.Equal("wg0", gotC4.Hops[3].TransitFamily)
	s.Require().NotNil(gotC4.GatewayID)
	s.Equal(gw.ID, *gotC4.GatewayID)

	// Fail-closed validation cases for CreateChain.
	invalidChains := []*Chain{
		{Name: "zero-hops", EgressMode: "direct", Hops: nil},
		{Name: "five-hops", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 1, NodeID: uNode2.ID, TransitUUID: testUUID(s.T())},
			{HopOrder: 2, NodeID: uNode3.ID, TransitUUID: testUUID(s.T())},
			{HopOrder: 3, NodeID: uNode4.ID, TransitUUID: testUUID(s.T())},
			{HopOrder: 4, NodeID: uNode1.ID, TransitUUID: testUUID(s.T())},
		}},
		{Name: "dup-node", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 1, NodeID: uNode1.ID, TransitUUID: testUUID(s.T())},
		}},
		{Name: "gap-order", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 2, NodeID: uNode2.ID, TransitUUID: testUUID(s.T())},
		}},
		{Name: "missing-transit-uuid", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 1, NodeID: uNode2.ID, TransitUUID: ""},
		}},
		{Name: "bad-transit-family", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID, TransitFamily: "quic"},
		}},
		{Name: "gw-mode-missing-id", EgressMode: "gateway", GatewayID: nil, Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		}},
		{Name: "direct-mode-with-gw-id", EgressMode: "direct", GatewayID: &gw.ID, Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		}},
		{Name: "bad-port", EntryPort: 70000, EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		}},
	}
	for _, bad := range invalidChains {
		s.Require().ErrorIs(s.store.CreateChain(s.ctx, bad), ErrInvalidInput, "chain %s", bad.Name)
	}
	// Duplicate chain name returns ErrConflict.
	s.Require().ErrorIs(s.store.CreateChain(s.ctx, &Chain{
		Name: "c-direct-1hop", EgressMode: "direct", Hops: []ChainHop{{HopOrder: 0, NodeID: uNode2.ID}},
	}), ErrConflict)

	// Delete conflict on node and gateway referenced by active chains.
	s.Require().ErrorIs(s.store.DeleteNode(s.ctx, uNode4.ID), ErrConflict)
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gw.ID), ErrConflict)

	// UpdateChain atomically replaces hops (4-hop -> 2-hop) and updates enabled/mode.
	c4.Enabled = false
	c4.EgressMode = "blackhole"
	c4.GatewayID = nil
	c4.Hops = []ChainHop{
		{HopOrder: 0, NodeID: uNode1.ID, TransitFamily: "ipv4"},
		{HopOrder: 1, NodeID: uNode2.ID, TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
	}
	s.Require().NoError(s.store.UpdateChain(s.ctx, c4))
	updatedC4, err := s.store.GetChainByID(s.ctx, c4.ID)
	s.Require().NoError(err)
	s.False(updatedC4.Enabled)
	s.Equal("blackhole", updatedC4.EgressMode)
	s.Nil(updatedC4.GatewayID)
	s.Len(updatedC4.Hops, 2)

	// After removing uNode4 and gw from c4, both can be deleted cleanly.
	s.Require().NoError(s.store.DeleteNode(s.ctx, uNode4.ID))
	s.Require().NoError(s.store.DeleteExternalGateway(s.ctx, gw.ID))
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gw.ID), ErrNotFound)

	// Re-create gateway & re-bind c4 as enabled gateway chain for ListChainsUsing* tests.
	gw2 := &ExternalGateway{Name: "gw-2", Protocol: "vless", ConfigEnc: "v1:gw2"}
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw2))
	c4.Enabled = true
	c4.EgressMode = "gateway"
	c4.GatewayID = &gw2.ID
	s.Require().NoError(s.store.UpdateChain(s.ctx, c4))

	usingN2, err := s.store.ListChainsUsingNode(s.ctx, uNode2.ID, true)
	s.Require().NoError(err)
	s.Require().Len(usingN2, 1)
	s.Equal(c4.ID, usingN2[0].ID)

	usingGW2, err := s.store.ListChainsUsingGateway(s.ctx, gw2.ID, true)
	s.Require().NoError(err)
	s.Require().Len(usingGW2, 1)
	s.Equal(c4.ID, usingGW2[0].ID)

	// Disabled filter hides c4 when enabledOnly=true.
	c4.Enabled = false
	s.Require().NoError(s.store.UpdateChain(s.ctx, c4))
	usingN2Enabled, err := s.store.ListChainsUsingNode(s.ctx, uNode2.ID, true)
	s.Require().NoError(err)
	s.Empty(usingN2Enabled)
	usingN2All, err := s.store.ListChainsUsingNode(s.ctx, uNode2.ID, false)
	s.Require().NoError(err)
	s.Len(usingN2All, 1)

	// 4. SubscriptionChains atomic replace & cascade delete.
	user := &User{Username: "chainuser", Status: "active"}
	sub := &Subscription{
		Name: "laptop", XrayEmail: "chainuser/laptop", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16), Status: "active",
	}
	s.Require().NoError(s.store.CreateUserWithSubscription(s.ctx, user, sub))

	uuid1 := testUUID(s.T())
	uuid2 := testUUID(s.T())
	s.Require().NoError(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: uuid1},
		{ChainID: c4.ID, ClientUUID: uuid2},
	}))
	bindings, err := s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Require().Len(bindings, 2)
	s.Equal(uuid1, bindings[0].ClientUUID)
	s.Equal(uuid2, bindings[1].ClientUUID)

	allBindings, err := s.store.ListAllSubscriptionChains(s.ctx)
	s.Require().NoError(err)
	s.Len(allBindings, 2)

	// Reject invalid bindings and missing subscription IDs.
	s.Require().ErrorIs(s.store.SetSubscriptionChains(s.ctx, 99999, nil), ErrNotFound)
	s.Require().ErrorIs(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: ""},
	}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: uuid1},
		{ChainID: c1.ID, ClientUUID: uuid2},
	}), ErrInvalidInput)

	// Replace with single binding.
	s.Require().NoError(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c4.ID, ClientUUID: uuid2},
	}))
	bindings, err = s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Require().Len(bindings, 1)
	s.Equal(c4.ID, bindings[0].ChainID)

	// Deleting c4 cascades to subscription_chains and frees uNode1/uNode2 from c4.
	s.Require().NoError(s.store.DeleteChain(s.ctx, c4.ID))
	bindings, err = s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Empty(bindings)
}
