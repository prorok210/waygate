package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
)

func TestRoutingProfilesAPI_RBAC_PAT_Conflict_AndCacheInvalidation(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := context.Background()

	var topologyBumps atomic.Int32
	env.srv.onTopologyChanged = func() { topologyBumps.Add(1) }

	owner, ownerSess := createAdminSessionWithRole(t, env, "rp-owner", "StrongPass#123456", auth.RoleOwner)
	_, viewerSess := createAdminSessionWithRole(t, env, "rp-viewer", "StrongPass#123456", auth.RoleViewer)

	xrayNode := &store.Node{
		Name: "api-rp-xray", AgentAddr: "192.0.2.11:9223", PublicIPv4: "192.0.2.11",
		CoreType: "xray", ConfigMode: "managed", Enabled: true,
	}
	require.NoError(t, env.st.CreateNode(ctx, xrayNode))
	haNode := &store.Node{
		Name: "api-rp-ha", AgentAddr: "198.51.100.11:9223", PublicIPv4: "198.51.100.11",
		CoreType: "haproxy", ConfigMode: "managed", Enabled: true,
	}
	require.NoError(t, env.st.CreateNode(ctx, haNode))

	// Viewer can list (200) but cannot create (403).
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodGet, "/api/v1/routing-profiles", nil, viewerSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "denied", "core_type": "xray", "rules": []any{},
	}, viewerSess).Code)

	// Cross-layer L4 field on Xray profile -> 400.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "bad-cross", "core_type": "xray",
		"rules": []map[string]any{{"action": "block", "sni": []string{"x.example.com"}}},
	}, ownerSess).Code)

	// Create valid Xray profile -> 201 + cache invalidation.
	rec := env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "ads-block", "core_type": "xray", "description": "block ads",
		"rules": []map[string]any{{"action": "block", "domains": []string{"geosite:category-ads"}}},
	}, ownerSess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created RoutingProfileDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.Positive(t, created.ID)
	assert.GreaterOrEqual(t, topologyBumps.Load(), int32(1))

	// Binding Xray profile to HAProxy node -> 400.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", haNode.ID), map[string]any{
		"bindings": []map[string]any{{"profile_id": created.ID, "priority": 10}},
	}, ownerSess).Code)

	// Binding Xray profile to Xray node -> 200; deleting while bound -> 409.
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", xrayNode.ID), map[string]any{
		"bindings": []map[string]any{{"profile_id": created.ID, "priority": 10}},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusConflict, env.doReq(http.MethodDelete, fmt.Sprintf("/api/v1/routing-profiles/%d", created.ID), nil, ownerSess).Code)

	// PAT scope enforcement: read:chains allows GET, denies POST (403).
	readPAT, _, err := env.srv.Auth().CreateAPIToken(ctx, auth.CreateAPITokenParams{
		AdminID: owner.ID, Actor: owner.Username, Name: "ro-chains", Scopes: []string{auth.ScopeReadChains},
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, env.doBearer(http.MethodGet, "/api/v1/routing-profiles", readPAT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doBearer(http.MethodPost, "/api/v1/routing-profiles", readPAT, map[string]any{
		"name": "pat-denied", "core_type": "xray", "rules": []any{},
	}).Code)

	// Unbind and delete cleanly -> 204.
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", xrayNode.ID), map[string]any{
		"bindings": []any{},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusNoContent, env.doReq(http.MethodDelete, fmt.Sprintf("/api/v1/routing-profiles/%d", created.ID), nil, ownerSess).Code)
}
