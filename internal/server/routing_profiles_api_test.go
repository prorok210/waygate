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

	// Missing gateway_id on POST -> 400.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "bad-gw-post", "core_type": "xray",
		"rules": []map[string]any{{"action": "gateway", "gateway_id": 999999, "domains": []string{"gw.example.com"}}},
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

	// Missing gateway_id on PATCH -> 400 (consistent with POST); missing profile ID -> 404.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/routing-profiles/%d", created.ID), map[string]any{
		"rules": []map[string]any{{"action": "gateway", "gateway_id": 999999, "domains": []string{"gw.example.com"}}},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPatch, "/api/v1/routing-profiles/999999", map[string]any{
		"description": "missing",
	}, ownerSess).Code)

	// Binding Xray profile to HAProxy node -> 400.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", haNode.ID), map[string]any{
		"bindings": []map[string]any{{"profile_id": created.ID, "priority": 10}},
	}, ownerSess).Code)

	// Over-limit bindings slice (> 64) -> 400.
	tooMany := make([]map[string]any, 65)
	for i := range tooMany {
		tooMany[i] = map[string]any{"profile_id": int64(i + 1), "priority": i}
	}
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", xrayNode.ID), map[string]any{
		"bindings": tooMany,
	}, ownerSess).Code)

	// Binding Xray profile to Xray node -> 200; deleting while bound -> 409.
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", xrayNode.ID), map[string]any{
		"bindings": []map[string]any{{"profile_id": created.ID, "priority": 10}},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusConflict, env.doReq(http.MethodDelete, fmt.Sprintf("/api/v1/routing-profiles/%d", created.ID), nil, ownerSess).Code)

	// Switching node core_type while routing profile is bound -> 409 Conflict with descriptive message.
	patchNodeRec := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", xrayNode.ID), map[string]any{
		"core_type": "haproxy",
	}, ownerSess)
	assert.Equal(t, http.StatusConflict, patchNodeRec.Code, patchNodeRec.Body.String())
	assert.Contains(t, patchNodeRec.Body.String(), "routing profile")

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

	// sing-box routing profile CRUD, gateway validation, cross-core rejection, and node binding.
	sbNode := &store.Node{
		Name: "api-rp-sb", AgentAddr: "203.0.113.11:9223", PublicIPv4: "203.0.113.11",
		CoreType: "singbox", ConfigMode: "managed", Enabled: true,
	}
	require.NoError(t, env.st.CreateNode(ctx, sbNode))
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "sb-bad-gw", "core_type": "singbox",
		"rules": []map[string]any{{"action": "gateway", "gateway_id": 999999, "domains": []string{"gw.example.com"}}},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "sb-legacy-geosite", "core_type": "singbox",
		"rules": []map[string]any{{"action": "block", "domains": []string{"geosite:category-ads"}}},
	}, ownerSess).Code)
	sbRec := env.doReq(http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name": "sb-rule-sets", "core_type": "singbox", "description": "sing-box L7",
		"rules": []map[string]any{{"action": "block", "rule_sets": []string{"custom-ads"}}},
	}, ownerSess)
	require.Equal(t, http.StatusCreated, sbRec.Code, sbRec.Body.String())
	var sbCreated RoutingProfileDTO
	require.NoError(t, json.Unmarshal(sbRec.Body.Bytes(), &sbCreated))
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", xrayNode.ID), map[string]any{
		"bindings": []map[string]any{{"profile_id": sbCreated.ID, "priority": 10}},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", sbNode.ID), map[string]any{
		"bindings": []map[string]any{{"profile_id": sbCreated.ID, "priority": 10}},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusConflict, env.doReq(http.MethodDelete, fmt.Sprintf("/api/v1/routing-profiles/%d", sbCreated.ID), nil, ownerSess).Code)
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPut, fmt.Sprintf("/api/v1/nodes/%d/routing-profiles", sbNode.ID), map[string]any{
		"bindings": []any{},
	}, ownerSess).Code)
	assert.Equal(t, http.StatusNoContent, env.doReq(http.MethodDelete, fmt.Sprintf("/api/v1/routing-profiles/%d", sbCreated.ID), nil, ownerSess).Code)

	// Audit log captures create, binding update, and delete actions.
	for _, action := range []string{"routing_profile.created", "node.routing_profiles.updated", "routing_profile.deleted"} {
		rows, aErr := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: action, Limit: 10})
		require.NoError(t, aErr)
		assert.NotEmpty(t, rows, "expected audit log entry for %s", action)
	}
}
