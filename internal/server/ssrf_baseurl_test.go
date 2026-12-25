package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
)

type trackingProviderResolver struct {
	calls atomic.Int32
	prov  ipmgmt.DNSProvider
}

func (r *trackingProviderResolver) ResolveProvider(context.Context, store.Provider) (ipmgmt.Provider, error) {
	r.calls.Add(1)
	return r.prov, nil
}

func (r *trackingProviderResolver) ResolveProviderConfig(context.Context, string, map[string]string) (ipmgmt.Provider, error) {
	r.calls.Add(1)
	return r.prov, nil
}

func TestHigh01ProviderBaseURLChangeRequiresFreshToken(t *testing.T) {
	t.Parallel()
	reg := ipmgmt.NewRegistry()

	resolver := &trackingProviderResolver{
		prov: &fakeServerZoneDNSProvider{zones: []ipmgmt.DNSZone{{ID: "zone-1", Name: "example.com"}}},
	}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = resolver
		cfg.AllowedCustomAPIOrigins = []string{
			"https://proxy-a.example.com",
			"https://proxy-b.example.com",
		}
	})
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)

	// 1. Provider created with default base_url.
	createDefault := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-default",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": "tok-default-secret"},
	}, sess)
	require.Equal(t, http.StatusCreated, createDefault.Code, createDefault.Body.String())
	var defProv ProviderDTO
	require.NoError(t, json.Unmarshal(createDefault.Body.Bytes(), &defProv))
	defPath := "/api/v1/providers/" + strconv.FormatInt(defProv.ID, 10)

	// Default -> Custom without api_token MUST fail closed 400 across PATCH, /providers/test, and /providers/zones.
	callsBefore := resolver.calls.Load()
	recPatch := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{"base_url": "https://attacker.example.com/client/v4"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recPatch.Code)
	assert.Contains(t, recPatch.Body.String(), "api_token")

	recTest := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": defProv.ID,
		"config":      map[string]string{"base_url": "https://attacker.example.com/client/v4"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recTest.Code)

	recZones := env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":        "cloudflare",
		"provider_id": defProv.ID,
		"config":      map[string]string{"base_url": "https://attacker.example.com/client/v4"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recZones.Code)
	assert.Equal(t, callsBefore, resolver.calls.Load(), "blocked base_url change must never invoke outbound resolver")

	// Supplying explicit canonical default URL when already default is NOT a change -> allowed without api_token.
	recSameDefault := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{"base_url": ipmgmt.DefaultCloudflareBaseURL + "/", "zone_id": "zone-abc"},
	}, sess)
	require.Equal(t, http.StatusOK, recSameDefault.Code, recSameDefault.Body.String())

	// Default -> Custom WITH fresh api_token succeeds.
	recWithToken := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{
			"api_token": "tok-custom-a",
			"base_url":  "https://proxy-a.example.com/client/v4",
		},
	}, sess)
	require.Equal(t, http.StatusOK, recWithToken.Code, recWithToken.Body.String())

	// Custom A -> Custom B without api_token MUST fail closed 400.
	recAtoB := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{"base_url": "https://proxy-b.example.com/client/v4"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recAtoB.Code)

	// Custom A -> Default (empty string or default URL) without api_token MUST fail closed 400.
	recAtoDefEmpty := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{"base_url": ""},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recAtoDefEmpty.Code)

	recAtoDefURL := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{"base_url": ipmgmt.DefaultCloudflareBaseURL},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recAtoDefURL.Code)

	// Custom A -> Custom B WITH fresh api_token succeeds.
	recAtoBWithTok := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{
			"api_token": "tok-custom-b",
			"base_url":  "https://proxy-b.example.com/client/v4",
		},
	}, sess)
	require.Equal(t, http.StatusOK, recAtoBWithTok.Code, recAtoBWithTok.Body.String())

	// Unlisted custom origin MUST fail closed 400 even when supplying a fresh api_token.
	recUnlisted := env.doReq(http.MethodPatch, defPath, map[string]any{
		"config": map[string]string{
			"api_token": "tok-unlisted",
			"base_url":  "https://attacker.example.com/client/v4",
		},
	}, sess)
	require.Equal(t, http.StatusBadRequest, recUnlisted.Code)
	assert.Contains(t, recUnlisted.Body.String(), "allowed_custom_api_origins")
}

func TestHigh01TelegramAPIBaseURLChangeRequiresFreshToken(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.AllowedCustomAPIOrigins = []string{
			"https://tg-proxy-a.example.com",
			"https://tg-proxy-b.example.com",
		}
	})
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)

	// Configure initial Telegram with default api_base_url and stored bot_token.
	recInit := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        "123456:InitialBotTokenSecret",
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "https://api.telegram.org",
	}, sess)
	require.Equal(t, http.StatusOK, recInit.Code, recInit.Body.String())

	// Default -> Allowed custom without bot_token MUST fail closed 400.
	recDefToCustom := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "https://tg-proxy-a.example.com",
	}, sess)
	require.Equal(t, http.StatusBadRequest, recDefToCustom.Code)
	assert.Contains(t, recDefToCustom.Body.String(), "bot_token")

	// Unlisted custom origin MUST fail closed 400 even WITH a fresh bot_token.
	recUnlistedTG := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        "123456:FreshTokenForAttacker",
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "https://attacker-tg.example.com",
	}, sess)
	require.Equal(t, http.StatusBadRequest, recUnlistedTG.Code)
	assert.Contains(t, recUnlistedTG.Body.String(), "allowed_custom_api_origins")

	// Keeping api_base_url unchanged while updating chat IDs succeeds without resupplying bot_token.
	recSameBase := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"allowed_chat_ids": []int64{42, 43},
		"api_base_url":     "https://api.telegram.org/",
	}, sess)
	require.Equal(t, http.StatusOK, recSameBase.Code, recSameBase.Body.String())

	// Default -> Custom A WITH fresh bot_token succeeds.
	recDefToA := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        "123456:CustomABotTokenSecret",
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "https://tg-proxy-a.example.com",
	}, sess)
	require.Equal(t, http.StatusOK, recDefToA.Code, recDefToA.Body.String())

	// Custom A -> Custom B without bot_token MUST fail closed 400.
	recAtoB := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "https://tg-proxy-b.example.com",
	}, sess)
	require.Equal(t, http.StatusBadRequest, recAtoB.Code)

	// Custom A -> Default without bot_token (and without clear_token) MUST fail closed 400.
	recAtoDef := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "",
	}, sess)
	require.Equal(t, http.StatusBadRequest, recAtoDef.Code)

	// Custom A -> Default WITH clear_token: true and enabled: false succeeds (no stored token remains).
	recClearToDef := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          false,
		"clear_token":      true,
		"allowed_chat_ids": []int64{},
		"api_base_url":     "",
	}, sess)
	require.Equal(t, http.StatusOK, recClearToDef.Code, recClearToDef.Body.String())
}
