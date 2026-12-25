package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxCoreSpecAndPatchRealitySync(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// 1. GET /api/v1/cores lists node-level REALITY fields for singbox.
	coresRec := env.doReq(http.MethodGet, "/api/v1/cores", nil, sess)
	require.Equal(t, http.StatusOK, coresRec.Code, coresRec.Body.String())
	var coresResp listCoresResponse
	require.NoError(t, json.Unmarshal(coresRec.Body.Bytes(), &coresResp))
	var sbSpec CoreSpecDTO
	for _, item := range coresResp.Items {
		if item.Type == core.CoreTypeSingbox {
			sbSpec = item
			break
		}
	}
	assert.Equal(t, topology.RealityModeSelfSteal, sbSpec.DefaultConfig["reality_mode"])
	fieldNames := make(map[string]bool, len(sbSpec.Fields))
	for _, f := range sbSpec.Fields {
		fieldNames[f.Name] = true
	}
	for _, want := range []string{"reality_mode", "reality_sni", "reality_dest", "cover_tls_port"} {
		assert.True(t, fieldNames[want], "singbox spec missing field %s", want)
	}

	// 2. Create singbox node -> PATCH node REALITY fields syncs into core_config.
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":           "sb-patch-reality",
		"agent_addr":     "10.250.0.88:9223",
		"core_type":      "singbox",
		"public_ipv4":    "198.51.100.88",
		"reality_sni":    "initial.example.com",
		"cover_tls_port": 9443,
		"core_config": map[string]any{
			"transit_port": 8444,
		},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	assert.Equal(t, "initial.example.com", created.RealitySNI)
	assert.Equal(t, 9443, created.CoverTLSPort)
	assert.Contains(t, string(created.CoreConfig), `"reality_sni":"initial.example.com"`)
	assert.Contains(t, string(created.CoreConfig), `"cover_tls_port":9443`)

	path := "/api/v1/nodes/" + strconv.FormatInt(created.ID, 10)
	patchRec := env.doReq(http.MethodPatch, path, map[string]any{
		"reality_mode":   "external",
		"reality_sni":    "cdn.example.com",
		"reality_dest":   "cdn.example.com:443",
		"cover_tls_port": 0,
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code, patchRec.Body.String())
	var patched NodeDTO
	require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &patched))
	assert.Equal(t, topology.RealityModeExternal, patched.RealityMode)
	assert.Equal(t, "cdn.example.com", patched.RealitySNI)
	assert.Equal(t, "cdn.example.com:443", patched.RealityDest)
	assert.Equal(t, 0, patched.CoverTLSPort)
	assert.Contains(t, string(patched.CoreConfig), `"reality_mode":"external"`)
	assert.Contains(t, string(patched.CoreConfig), `"reality_dest":"cdn.example.com:443"`)
	assert.NotContains(t, string(patched.CoreConfig), `"cover_tls_port"`)

	// 3. PATCH via core_config with explicit empty strings clears top-level node fields.
	clearRec := env.doReq(http.MethodPatch, path, map[string]any{
		"core_config": map[string]any{
			"transit_port":   8444,
			"reality_mode":   "self_steal",
			"reality_sni":    "",
			"reality_dest":   "",
			"cover_tls_port": 0,
		},
	}, sess)
	require.Equal(t, http.StatusOK, clearRec.Code, clearRec.Body.String())
	var cleared NodeDTO
	require.NoError(t, json.Unmarshal(clearRec.Body.Bytes(), &cleared))
	assert.Equal(t, topology.RealityModeSelfSteal, cleared.RealityMode)
	assert.Empty(t, cleared.RealitySNI)
	assert.Empty(t, cleared.RealityDest)
	assert.Equal(t, 0, cleared.CoverTLSPort)

	// 4. PATCH mode switch clears mutually exclusive field without caller passing it explicitly.
	setSelfRec := env.doReq(http.MethodPatch, path, map[string]any{
		"reality_mode":   "self_steal",
		"reality_sni":    "self.example.com",
		"cover_tls_port": 9443,
	}, sess)
	require.Equal(t, http.StatusOK, setSelfRec.Code, setSelfRec.Body.String())
	var selfNode NodeDTO
	require.NoError(t, json.Unmarshal(setSelfRec.Body.Bytes(), &selfNode))
	assert.Equal(t, topology.RealityModeSelfSteal, selfNode.RealityMode)
	assert.Empty(t, selfNode.RealityDest)
	assert.Equal(t, 9443, selfNode.CoverTLSPort)

	switchExtRec := env.doReq(http.MethodPatch, path, map[string]any{
		"reality_mode": "external",
		"reality_dest": "cdn.example.com:443",
	}, sess)
	require.Equal(t, http.StatusOK, switchExtRec.Code, switchExtRec.Body.String())
	var extNode NodeDTO
	require.NoError(t, json.Unmarshal(switchExtRec.Body.Bytes(), &extNode))
	assert.Equal(t, topology.RealityModeExternal, extNode.RealityMode)
	assert.Equal(t, "cdn.example.com:443", extNode.RealityDest)
	assert.Equal(t, 0, extNode.CoverTLSPort)
	assert.NotContains(t, string(extNode.CoreConfig), `"cover_tls_port"`)

	// 5. PATCH rejects invalid reality_mode, IP reality_sni, private reality_dest, and colliding cover_tls_port.
	for _, body := range []map[string]any{
		{"reality_mode": "invalid"},
		{"reality_sni": "198.51.100.1"},
		{"reality_mode": "external", "reality_dest": "127.0.0.1:443"},
		{"reality_mode": "self_steal", "cover_tls_port": 8444},
	} {
		rec := env.doReq(http.MethodPatch, path, body, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body=%v resp=%s", body, rec.Body.String())
	}
}
