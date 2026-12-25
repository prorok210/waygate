package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0019NodeCertsAndIndexHygiene(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st := openStoreThroughMigration(t, 18)
	baseTime := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	futureExp := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)

	// Seed nodes: active cert, already-revoked cert, NULL-expiry cert, and empty cert.
	var activeNodeID, revokedNodeID, nullExpNodeID, emptyNodeID int64
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO nodes(name, connection_mode, agent_id, agent_addr, last_cert_serial_hex, last_cert_expires_at, created_at, updated_at)
		VALUES('m19-active', 'reverse', 'agent-m19-active', '', '00:AA:11:BB', $1, $2, $2)
		RETURNING id`, futureExp, baseTime).Scan(&activeNodeID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO nodes(name, connection_mode, agent_id, agent_addr, last_cert_serial_hex, last_cert_expires_at, created_at, updated_at)
		VALUES('m19-revoked', 'reverse', 'agent-m19-revoked', '', '0x00cc22dd', $1, $2, $2)
		RETURNING id`, futureExp, baseTime).Scan(&revokedNodeID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO nodes(name, connection_mode, agent_id, agent_addr, last_cert_serial_hex, last_cert_expires_at, created_at, updated_at)
		VALUES('m19-null-exp', 'reverse', 'agent-m19-null-exp', '', '00:EE:33:FF', NULL, $1, $1)
		RETURNING id`, baseTime).Scan(&nullExpNodeID))
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO nodes(name, connection_mode, agent_id, agent_addr, last_cert_serial_hex, last_cert_expires_at, created_at, updated_at)
		VALUES('m19-empty', 'reverse', 'agent-m19-empty', '', '', NULL, $1, $1)
		RETURNING id`, baseTime).Scan(&emptyNodeID))

	revTime := baseTime.Add(-time.Hour)
	_, err := st.pool.Exec(ctx, `
		INSERT INTO revoked_cert_serials(serial_hex, subject_cn, reason, revoked_by, revoked_at)
		VALUES('cc22dd', 'agent-m19-revoked', 'pre-0019', 'cli', $1)`, revTime)
	require.NoError(t, err)

	// Seed a provider with legacy category column and an alert rule with active muted_until.
	_, err = st.pool.Exec(ctx, `
		INSERT INTO providers(name, kind, category, config_enc, created_at, updated_at)
		VALUES('m19-dns', 'cloudflare', 'dns', '', $1, $1)`, baseTime)
	require.NoError(t, err)

	var ruleID int64
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO alert_rules(name, metric, operator, threshold, duration_sec, severity, enabled, is_builtin, muted_until)
		VALUES('m19-muted-rule', 'cpu_pct', '>', 90, 0, 'warning', TRUE, FALSE, $1)
		RETURNING id`, futureExp).Scan(&ruleID))

	// Apply migration 0019 via Store.Migrate.
	require.NoError(t, st.Migrate(ctx))
	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 24, ver)

	// 1. Verify node_certificates backfill (normalized serials, revoked_at preserved, empty skipped).
	activeCert, err := st.GetNodeCertificate(ctx, "aa11bb")
	require.NoError(t, err)
	assert.Equal(t, activeNodeID, activeCert.NodeID)
	assert.Nil(t, activeCert.RevokedAt)
	assert.True(t, activeCert.ExpiresAt.Equal(futureExp))

	revokedCert, err := st.GetNodeCertificate(ctx, "cc22dd")
	require.NoError(t, err)
	assert.Equal(t, revokedNodeID, revokedCert.NodeID)
	require.NotNil(t, revokedCert.RevokedAt)
	assert.True(t, revokedCert.RevokedAt.Equal(revTime))

	emptyCerts, err := st.ListNodeCertificates(ctx, emptyNodeID)
	require.NoError(t, err)
	assert.Empty(t, emptyCerts)

	// NULL last_cert_expires_at must NOT be backfilled with a fabricated past expiry.
	nullExpCerts, err := st.ListNodeCertificates(ctx, nullExpNodeID)
	require.NoError(t, err)
	assert.Empty(t, nullExpCerts)

	// 2. Verify indexes created and unused index dropped.
	for _, wantIdx := range []string{"idx_node_certificates_node_revoked", "idx_webauthn_challenges_session_id", "idx_metric_samples_ts", "uq_admins_username_lower"} {
		var count int
		require.NoError(t, st.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1`, wantIdx).Scan(&count))
		assert.Equal(t, 1, count, "expected index %s", wantIdx)
	}
	var droppedSampledIdx int
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = 'idx_metric_samples_sampled_at'`).Scan(&droppedSampledIdx))
	assert.Zero(t, droppedSampledIdx)

	// 3. Verify redundant case-sensitive UNIQUE constraint on admins(username) dropped while CI uniqueness holds.
	var csUniqueCount int
	require.NoError(t, st.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pg_constraint c
		JOIN pg_class tbl ON tbl.oid = c.conrelid
		JOIN pg_namespace ns ON ns.oid = tbl.relnamespace
		JOIN pg_attribute a ON a.attrelid = tbl.oid AND a.attnum = c.conkey[1]
		WHERE ns.nspname = current_schema()
		  AND tbl.relname = 'admins'
		  AND c.contype = 'u'
		  AND array_length(c.conkey, 1) = 1
		  AND a.attname = 'username'`).Scan(&csUniqueCount))
	assert.Zero(t, csUniqueCount)

	require.NoError(t, st.CreateAdmin(ctx, &Admin{Username: "Alice", Role: AdminRoleOwner, PasswordHash: "hash-a"}))
	require.ErrorIs(t, st.CreateAdmin(ctx, &Admin{Username: "ALICE", Role: AdminRoleOwner, PasswordHash: "hash-b"}), ErrConflict)

	// 4. Verify providers.category and alert_rules.muted_until columns dropped and mute backfilled.
	for _, col := range []struct{ tbl, name string }{
		{"providers", "category"},
		{"alert_rules", "muted_until"},
	} {
		var cnt int
		require.NoError(t, st.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2`, col.tbl, col.name).Scan(&cnt))
		assert.Zero(t, cnt, "%s.%s should be dropped", col.tbl, col.name)
	}
	provs, err := st.ListProviders(ctx)
	require.NoError(t, err)
	require.Len(t, provs, 1)
	assert.Equal(t, "dns", provs[0].Category)

	gotRule, err := st.GetAlertRuleByID(ctx, ruleID)
	require.NoError(t, err)
	require.NotNil(t, gotRule.MutedUntil)
	assert.True(t, gotRule.MutedUntil.Equal(futureExp))

	// Verify SetAlertRuleMute(nil) clears duration mutes without removing until_resolved mutes.
	_, err = st.pool.Exec(ctx, `
		INSERT INTO alert_mutes(rule_id, node_id, mode, reason, created_by, created_at)
		VALUES($1, NULL, 'until_resolved', 'Keep me', 'test', $2)`, ruleID, baseTime)
	require.NoError(t, err)
	require.NoError(t, st.SetAlertRuleMute(ctx, ruleID, nil))
	gotRule, err = st.GetAlertRuleByID(ctx, ruleID)
	require.NoError(t, err)
	assert.Nil(t, gotRule.MutedUntil)
	stillMuted, err := st.IsAlertMuted(ctx, &ruleID, nil, baseTime.Add(time.Minute))
	require.NoError(t, err)
	assert.True(t, stillMuted)
}

func TestNodeCertificatesMonotonicitySupersedeAndRevokeAll(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	expOld := now.Add(20 * 24 * time.Hour)
	expNew := now.Add(90 * 24 * time.Hour)

	node := &Node{
		Name:              "ledger-node-1",
		ConnectionMode:    NodeConnectionModeReverse,
		AgentID:           "agent-ledger-01",
		CoreType:          "none",
		LastCertSerialHex: "1111",
		LastCertExpiresAt: &expOld,
		Enabled:           true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	otherExp := now.Add(30 * 24 * time.Hour)
	otherNode := &Node{
		Name:              "ledger-node-2",
		ConnectionMode:    NodeConnectionModeReverse,
		AgentID:           "agent-ledger-02",
		CoreType:          "none",
		LastCertSerialHex: "9999",
		LastCertExpiresAt: &otherExp,
		Enabled:           true,
	}
	require.NoError(t, st.CreateNode(ctx, otherNode))

	// Cross-node serial claim fails with ErrConflict.
	require.ErrorIs(t, st.UpdateNodeCertMetadata(ctx, otherNode.ID, "1111", &expNew), ErrConflict)

	// Record newer cert 2222 -> nodes.last_cert_serial_hex advances.
	require.NoError(t, st.UpdateNodeCertMetadata(ctx, node.ID, "2222", &expNew))
	got, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "2222", got.LastCertSerialHex)
	require.NotNil(t, got.LastCertExpiresAt)
	assert.True(t, got.LastCertExpiresAt.Equal(expNew))

	// Attempting to overwrite backwards with older cert 1111 does NOT change nodes.last_cert_serial_hex/expires_at.
	require.NoError(t, st.UpdateNodeCertMetadata(ctx, node.ID, "1111", &expOld))
	got, err = st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "2222", got.LastCertSerialHex)
	require.NotNil(t, got.LastCertExpiresAt)
	assert.True(t, got.LastCertExpiresAt.Equal(expNew))

	// HasNewerActiveNodeCertificate reports true for old cert 1111, false for new cert 2222.
	hasNewer, newerCert, err := st.HasNewerActiveNodeCertificate(ctx, node.ID, "1111")
	require.NoError(t, err)
	assert.True(t, hasNewer)
	require.NotNil(t, newerCert)
	assert.Equal(t, "2222", newerCert.SerialHex)

	hasNewer2, _, err := st.HasNewerActiveNodeCertificate(ctx, node.ID, "2222")
	require.NoError(t, err)
	assert.False(t, hasNewer2)

	// Reconnecting with older cert 1111 does NOT revoke newer cert 2222.
	revokedFromOld, err := st.RevokeOlderActiveNodeCertificates(ctx, node.ID, node.AgentID, "1111", now)
	require.NoError(t, err)
	assert.Empty(t, revokedFromOld)
	is2222Rev, err := st.IsCertSerialRevoked(ctx, "2222")
	require.NoError(t, err)
	assert.False(t, is2222Rev)

	// Connecting with newer cert 2222 automatically revokes older cert 1111 in both tables.
	revokedFromNew, err := st.RevokeOlderActiveNodeCertificates(ctx, node.ID, node.AgentID, "2222", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"1111"}, revokedFromNew)
	is1111Rev, err := st.IsCertSerialRevoked(ctx, "1111")
	require.NoError(t, err)
	assert.True(t, is1111Rev)
	cert1111, err := st.GetNodeCertificate(ctx, "1111")
	require.NoError(t, err)
	assert.NotNil(t, cert1111.RevokedAt)

	// Add cert 3333, then revoke ALL active serials for node (revokes 2222 and 3333).
	exp3 := now.Add(120 * 24 * time.Hour)
	require.NoError(t, st.UpdateNodeCertMetadata(ctx, node.ID, "3333", &exp3))
	revAll, err := st.RevokeAllNodeCertificates(ctx, node.ID, node.AgentID, "node compromise", "admin", now)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"2222", "3333"}, revAll)

	activeLeft, err := st.ListActiveNodeCertificates(ctx, node.ID)
	require.NoError(t, err)
	assert.Empty(t, activeLeft)
	for _, s := range []string{"1111", "2222", "3333"} {
		rev, rerr := st.IsCertSerialRevoked(ctx, s)
		require.NoError(t, rerr)
		assert.True(t, rev, "serial %s must be revoked", s)
	}

	// Re-running RevokeAllNodeCertificates with an already-revoked fallback serial preserves original audit metadata.
	later := now.Add(2 * time.Hour)
	_, err = st.RevokeAllNodeCertificates(ctx, node.ID, node.AgentID, "overwrite attempt", "other-admin", later, "3333")
	require.NoError(t, err)
	revRows, err := st.ListRevokedCertSerials(ctx)
	require.NoError(t, err)
	for _, row := range revRows {
		if row.SerialHex == "3333" {
			assert.Equal(t, "node compromise", row.Reason)
			assert.Equal(t, "admin", row.RevokedBy)
			assert.True(t, row.RevokedAt.Equal(now))
		}
	}

	// Cross-node explicit revocation and extraSerials fail closed with ErrConflict.
	require.ErrorIs(t, st.RevokeNodeCertSerial(ctx, node.ID, &RevokedCertSerial{
		SerialHex: "9999",
		SubjectCN: node.AgentID,
		Reason:    "wrong node",
		RevokedBy: "admin",
		RevokedAt: now,
	}), ErrConflict)
	_, err = st.RevokeAllNodeCertificates(ctx, node.ID, node.AgentID, "wrong extra", "admin", now, "9999")
	require.ErrorIs(t, err, ErrConflict)
	is9999Rev, err := st.IsCertSerialRevoked(ctx, "9999")
	require.NoError(t, err)
	assert.False(t, is9999Rev)

	// New node refuses nil expiry metadata so nodes.last_cert_serial_hex is never untracked.
	untrackedNode := &Node{
		Name:           "ledger-node-untracked",
		ConnectionMode: NodeConnectionModeReverse,
		AgentID:        "agent-ledger-03",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, untrackedNode))
	require.ErrorIs(t, st.UpdateNodeCertMetadata(ctx, untrackedNode.ID, "dead11", nil), ErrInvalidInput)
	reloadedUntracked, err := st.GetNodeByID(ctx, untrackedNode.ID)
	require.NoError(t, err)
	assert.Empty(t, reloadedUntracked.LastCertSerialHex)

	// Out-of-order shorter-expiry cert observed later without NotBefore does not deadlock ordering.
	expShort := now.Add(10 * 24 * time.Hour)
	expLong := now.Add(80 * 24 * time.Hour)
	require.NoError(t, st.UpdateNodeCertMetadata(ctx, untrackedNode.ID, "aaaa", &expLong))
	require.NoError(t, st.UpdateNodeCertMetadata(ctx, untrackedNode.ID, "bbbb", &expShort))
	hasNewerLong, _, err := st.HasNewerActiveNodeCertificate(ctx, untrackedNode.ID, "aaaa")
	require.NoError(t, err)
	assert.False(t, hasNewerLong)
	hasNewerShort, _, err := st.HasNewerActiveNodeCertificate(ctx, untrackedNode.ID, "bbbb")
	require.NoError(t, err)
	assert.True(t, hasNewerShort)
	revokedOld, err := st.RevokeOlderActiveNodeCertificates(ctx, untrackedNode.ID, untrackedNode.AgentID, "aaaa", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"bbbb"}, revokedOld)
	// Concurrent RecordRenewedNodeCert from a single active serial permits exactly one winner.
	expRenew1 := now.Add(120 * 24 * time.Hour)
	expRenew2 := now.Add(121 * 24 * time.Hour)
	var (
		rwg        sync.WaitGroup
		rOK        atomic.Int32
		rSuper     atomic.Int32
		rErrCh     = make(chan error, 2)
		newSerials = []string{"cccc", "dddd"}
		newExps    = []time.Time{expRenew1, expRenew2}
	)
	for i := range 2 {
		rwg.Add(1)
		go func(idx int) {
			defer rwg.Done()
			rerr := st.RecordRenewedNodeCert(ctx, untrackedNode.ID, "aaaa", newSerials[idx], now.Add(time.Duration(idx+1)*time.Minute), newExps[idx])
			switch {
			case rerr == nil:
				rOK.Add(1)
			case errors.Is(rerr, ErrNodeCertSuperseded):
				rSuper.Add(1)
			default:
				rErrCh <- rerr
			}
		}(i)
	}
	rwg.Wait()
	close(rErrCh)
	for rerr := range rErrCh {
		t.Fatalf("unexpected RecordRenewedNodeCert error: %v", rerr)
	}
	assert.Equal(t, int32(1), rOK.Load())
	assert.Equal(t, int32(1), rSuper.Load())
}

func TestCreateWebAuthnChallengeGlobalCapAndConcurrency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	exp := now.Add(5 * time.Minute)
	past := now.Add(-time.Minute)

	// Seed an expired challenge — it must NOT count against caps.
	_, err := st.pool.Exec(ctx, `
		INSERT INTO webauthn_challenges(challenge_hash, purpose, session_data_json, expires_at, created_at)
		VALUES('expired-seed-0', 'login', '{}', $1, $2)`, past, past.Add(-time.Minute))
	require.NoError(t, err)

	// Bulk-insert MaxActiveWebAuthnLoginChallenges - 2 active login rows to verify login cap & reserved headroom.
	loginPrefill := MaxActiveWebAuthnLoginChallenges - 2
	_, err = st.pool.Exec(ctx, `
		INSERT INTO webauthn_challenges(challenge_hash, purpose, session_data_json, expires_at, created_at)
		SELECT 'prefill-login-' || g, 'login', '{}', $1, $2
		FROM generate_series(1, $3) AS g`, exp, now, loginPrefill)
	require.NoError(t, err)

	// Burst 10 concurrent login calls when only 2 login slots remain: exactly 2 succeed, 8 hit ErrWebAuthnChallengeLimitReached.
	var (
		wg      sync.WaitGroup
		okCount atomic.Int32
		capHits atomic.Int32
		errCh   = make(chan error, 10)
	)
	for i := range 10 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cerr := st.CreateWebAuthnChallenge(ctx, &WebAuthnChallenge{
				ChallengeHash:   fmt.Sprintf("burst-hash-%d", idx),
				Purpose:         WebAuthnPurposeLogin,
				SessionDataJSON: "{}",
				ExpiresAt:       exp,
				CreatedAt:       now,
			}, now)
			switch {
			case cerr == nil:
				okCount.Add(1)
			case errors.Is(cerr, ErrWebAuthnChallengeLimitReached):
				capHits.Add(1)
			default:
				errCh <- cerr
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for cerr := range errCh {
		t.Fatalf("unexpected CreateWebAuthnChallenge error: %v", cerr)
	}
	assert.Equal(t, int32(2), okCount.Load())
	assert.Equal(t, int32(8), capHits.Load())

	// Authenticated step_up/register ceremonies still fit in the reserved headroom above MaxActiveWebAuthnLoginChallenges.
	admin := &Admin{Username: "cap-admin", Role: AdminRoleOwner, PasswordHash: "hash-cap"}
	require.NoError(t, st.CreateAdmin(ctx, admin))
	sess := &Session{AdminID: admin.ID, TokenHash: "cap-sess-hash", CSRFToken: "cap-csrf-token", ExpiresAt: exp.Add(time.Hour)}
	require.NoError(t, st.CreateSession(ctx, sess))
	require.NoError(t, st.CreateWebAuthnChallenge(ctx, &WebAuthnChallenge{
		ChallengeHash:   "headroom-step-up",
		Purpose:         WebAuthnPurposeStepUp,
		AdminID:         &admin.ID,
		SessionID:       &sess.ID,
		SessionDataJSON: "{}",
		ExpiresAt:       exp,
		CreatedAt:       now,
	}, now))

	// Fill remaining headroom up to MaxActiveWebAuthnChallenges and confirm step_up is rejected at the global cap.
	remaining := MaxActiveWebAuthnChallenges - MaxActiveWebAuthnLoginChallenges - 1
	_, err = st.pool.Exec(ctx, `
		INSERT INTO webauthn_challenges(challenge_hash, purpose, admin_id, session_id, session_data_json, expires_at, created_at)
		SELECT 'prefill-stepup-' || g, 'step_up', $3, $4, '{}', $1, $2
		FROM generate_series(1, $5) AS g`, exp, now, admin.ID, sess.ID, remaining)
	require.NoError(t, err)
	require.ErrorIs(t, st.CreateWebAuthnChallenge(ctx, &WebAuthnChallenge{
		ChallengeHash:   "over-global-cap",
		Purpose:         WebAuthnPurposeStepUp,
		AdminID:         &admin.ID,
		SessionID:       &sess.ID,
		SessionDataJSON: "{}",
		ExpiresAt:       exp,
		CreatedAt:       now,
	}, now), ErrWebAuthnChallengeLimitReached)

	var activeTotal int
	require.NoError(t, st.pool.QueryRow(ctx, `SELECT COUNT(*) FROM webauthn_challenges WHERE expires_at > $1`, now).Scan(&activeTotal))
	assert.Equal(t, MaxActiveWebAuthnChallenges, activeTotal)
}
