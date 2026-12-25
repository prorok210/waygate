package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
)

type fakeTunnelRevoker struct {
	snaps          map[int64]TunnelSessionSnapshot
	closedNodes    []int64
	closedSerials  []string
	sessionsClosed int
}

func (f *fakeTunnelRevoker) GetTunnelSession(nodeID int64) (TunnelSessionSnapshot, bool) {
	snap, ok := f.snaps[nodeID]
	return snap, ok
}

func (f *fakeTunnelRevoker) CloseNodeTunnel(nodeID int64) {
	f.closedNodes = append(f.closedNodes, nodeID)
	delete(f.snaps, nodeID)
}

func (f *fakeTunnelRevoker) CloseNodeOrSerial(nodeID int64, serialHex string) int {
	f.closedNodes = append(f.closedNodes, nodeID)
	f.closedSerials = append(f.closedSerials, serialHex)
	closed := 0
	for id, snap := range f.snaps {
		if id == nodeID || (serialHex != "" && snap.PeerCertSerial == serialHex) {
			delete(f.snaps, id)
			closed++
		}
	}
	f.sessionsClosed += closed
	return closed
}

func TestNodePKIRevokeEndpointRBACStepUpAndLiveDrop(t *testing.T) {
	t.Parallel()
	tunnelStub := &fakeTunnelRevoker{
		snaps: map[int64]TunnelSessionSnapshot{},
	}
	var evictedNodes []int64
	var evictedSerials []string

	env := newTestEnv(t, func(cfg *Config) {
		cfg.TunnelStatus = tunnelStub
		cfg.EvictNodeMTLSClient = func(node store.Node, serialHex string) {
			evictedNodes = append(evictedNodes, node.ID)
			evictedSerials = append(evictedSerials, serialHex)
		}
	})
	ctx := context.Background()

	ownerSess := env.fastLogin(t)
	_, opSess := createAdminSessionWithRole(t, env, "pki-operator", "OpPassword#12345", auth.RoleOperator)
	_, viewerSess := createAdminSessionWithRole(t, env, "pki-viewer", "ViewPassword#12345", auth.RoleViewer)

	node := &store.Node{
		Name:           "rev-node-1",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-deadbeef01",
		CoreType:       "xray",
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))
	tunnelStub.snaps[node.ID] = TunnelSessionSnapshot{
		Connected:      true,
		Transport:      "mtls",
		RemoteAddr:     "198.51.100.44:40000",
		PeerCertSerial: "deadbeef1234",
		ConnectedAt:    env.now.UTC().Add(-time.Minute),
		UptimeSec:      60,
	}
	endpoint := "/api/v1/nodes/" + strconv.FormatInt(node.ID, 10) + "/pki/revoke"

	// 1. Viewer & Operator MUST receive 403 forbidden.
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, endpoint, map[string]any{}, viewerSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, endpoint, map[string]any{}, opSess).Code)

	// 2. Owner without active step-up MUST receive 403 step_up_required.
	noStepUpRec := env.doReq(http.MethodPost, endpoint, map[string]any{}, ownerSess)
	assert.Equal(t, http.StatusForbidden, noStepUpRec.Code)
	assert.Contains(t, noStepUpRec.Body.String(), "step_up_required")

	// 3. Complete step-up and revoke without explicit serial_hex -> resolves PeerCertSerial from active session!
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{
		"password": env.adminPwd,
	}, ownerSess).Code)

	okRec := env.doReq(http.MethodPost, endpoint, map[string]any{
		"reason": "compromised host key",
	}, ownerSess)
	require.Equal(t, http.StatusOK, okRec.Code, okRec.Body.String())

	var resp RevokeNodePKIResponse
	require.NoError(t, json.Unmarshal(okRec.Body.Bytes(), &resp))
	assert.True(t, resp.OK)
	assert.Equal(t, node.ID, resp.NodeID)
	assert.Equal(t, "deadbeef1234", resp.SerialHex)
	assert.Equal(t, 1, resp.SessionsClosed)

	// Verify DB revocation, live tunnel drop, direct mTLS eviction, and audit log!
	revoked, err := env.st.IsCertSerialRevoked(ctx, "deadbeef1234")
	require.NoError(t, err)
	assert.True(t, revoked)
	assert.Equal(t, []int64{node.ID}, evictedNodes)
	assert.Equal(t, []string{"deadbeef1234"}, evictedSerials)

	auditRows, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "node.pki.revoke", Limit: 5})
	require.NoError(t, err)
	require.NotEmpty(t, auditRows)

	// 4. Offline node without serial_hex and without local PKI cert returns 400.
	badRec := env.doReq(http.MethodPost, endpoint, map[string]any{}, ownerSess)
	assert.Equal(t, http.StatusBadRequest, badRec.Code)

	// 5. Offline node WITH explicit serial_hex succeeds with sessions_closed=0.
	explicitRec := env.doReq(http.MethodPost, endpoint, map[string]any{
		"serial_hex": "00:AA:BB:CC:DD",
		"reason":     "manual rotation",
	}, ownerSess)
	require.Equal(t, http.StatusOK, explicitRec.Code, explicitRec.Body.String())
	var resp2 RevokeNodePKIResponse
	require.NoError(t, json.Unmarshal(explicitRec.Body.Bytes(), &resp2))
	assert.Equal(t, "aabbccdd", resp2.SerialHex)
	assert.Equal(t, 0, resp2.SessionsClosed)

	// 6. Node-level revoke without serial_hex revokes ALL non-revoked serials in node_certificates.
	multiNode := &store.Node{
		Name:           "rev-multi-node",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-multi-rev-01",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(ctx, multiNode))
	exp1 := env.now.UTC().Add(15 * 24 * time.Hour)
	exp2 := env.now.UTC().Add(90 * 24 * time.Hour)
	require.NoError(t, env.st.UpdateNodeCertMetadata(ctx, multiNode.ID, "112233", &exp1))
	require.NoError(t, env.st.UpdateNodeCertMetadata(ctx, multiNode.ID, "445566", &exp2))
	tunnelStub.snaps[multiNode.ID] = TunnelSessionSnapshot{
		Connected:      true,
		Transport:      "mtls",
		RemoteAddr:     "198.51.100.45:40001",
		PeerCertSerial: "112233",
	}

	multiRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(multiNode.ID, 10)+"/pki/revoke", map[string]any{
		"reason": "compromised multi-cert node",
	}, ownerSess)
	require.Equal(t, http.StatusOK, multiRec.Code, multiRec.Body.String())
	for _, s := range []string{"112233", "445566"} {
		isRev, rerr := env.st.IsCertSerialRevoked(ctx, s)
		require.NoError(t, rerr)
		assert.True(t, isRev, "expected serial %s to be revoked", s)
	}
	activeLeft, err := env.st.ListActiveNodeCertificates(ctx, multiNode.ID)
	require.NoError(t, err)
	assert.Empty(t, activeLeft)

	// 7. Explicit serial_hex belonging to another node is rejected with 409 Conflict.
	otherNode := &store.Node{
		Name:           "rev-other-node",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-other-rev-01",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(ctx, otherNode))
	require.NoError(t, env.st.UpdateNodeCertMetadata(ctx, otherNode.ID, "778899", &exp2))
	crossRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(multiNode.ID, 10)+"/pki/revoke", map[string]any{
		"serial_hex": "778899",
		"reason":     "cross-node attempt",
	}, ownerSess)
	assert.Equal(t, http.StatusConflict, crossRec.Code, crossRec.Body.String())
	stillActive, err := env.st.IsCertSerialRevoked(ctx, "778899")
	require.NoError(t, err)
	assert.False(t, stillActive)
}
