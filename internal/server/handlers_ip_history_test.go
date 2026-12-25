package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
)

func TestSubscriptionAndUserIPHistoryAPI(t *testing.T) {
	t.Parallel()
	tracker := NewConnectedIPTracker()
	env := newTestEnv(t, func(c *Config) {
		c.ConnectedIPs = tracker
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "edge-sb-1",
		PublicIPv4: "198.51.100.10",
		AgentAddr:  "127.0.0.1:9223",
		Enabled:    true,
		CoreType:   "singbox",
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	recUser := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "alice",
		"display_name": "Alice",
		"status":       "active",
		"initial_subscription": map[string]any{
			"name":   "phone",
			"status": "active",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, recUser.Code, "body=%s", recUser.Body.String())
	var alice UserDetailDTO
	require.NoError(t, json.Unmarshal(recUser.Body.Bytes(), &alice))
	require.Len(t, alice.Subscriptions, 1)
	subPhone := alice.Subscriptions[0]

	recLaptop := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": alice.ID,
		"name":    "laptop",
		"status":  "active",
	}, sess)
	require.Equal(t, http.StatusCreated, recLaptop.Code, "body=%s", recLaptop.Body.String())
	var subLaptop SubscriptionDTO
	require.NoError(t, json.Unmarshal(recLaptop.Body.Bytes(), &subLaptop))

	t0 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Minute)
	_, err := env.st.RecordSubscriptionIPObservations(ctx, []store.SubscriptionIPObservation{
		{XrayEmail: subPhone.XrayEmail, IP: "198.51.100.72", NodeID: node.ID, ObservedAt: t0},
		{XrayEmail: subPhone.XrayEmail, IP: "203.0.113.44", NodeID: node.ID, ObservedAt: t1},
		{XrayEmail: subLaptop.XrayEmail, IP: "2001:db8::99", NodeID: node.ID, ObservedAt: t0.Add(5 * time.Minute)},
	})
	require.NoError(t, err)

	// Mark only 203.0.113.44 as currently live online.
	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{
			NodeID:    node.ID,
			Reachable: true,
			XrayUp:    true,
			Timestamp: t1.Unix(),
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: subPhone.XrayEmail, IP: "203.0.113.44", LastSeen: t1.Unix()},
			},
		},
	}, t1.Unix())

	// GET /api/v1/subscriptions/{id}/ip-history
	recSubHist := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history?limit=10&offset=0", nil, sess)
	require.Equal(t, http.StatusOK, recSubHist.Code, "body=%s", recSubHist.Body.String())
	var subHist struct {
		Items []SubscriptionIPHistoryEntryDTO `json:"items"`
		Total int                             `json:"total"`
	}
	require.NoError(t, json.Unmarshal(recSubHist.Body.Bytes(), &subHist))
	assert.Equal(t, 2, subHist.Total)
	require.Len(t, subHist.Items, 2)
	assert.Equal(t, "203.0.113.44", subHist.Items[0].IP)
	assert.True(t, subHist.Items[0].Online)
	assert.Equal(t, "edge-sb-1", subHist.Items[0].LastNodeName)
	assert.Equal(t, "198.51.100.72", subHist.Items[1].IP)
	assert.False(t, subHist.Items[1].Online)

	// When both IPs for subPhone are simultaneously active, BOTH history entries must report online=true.
	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{
			NodeID:    node.ID,
			Reachable: true,
			XrayUp:    true,
			Timestamp: t1.Unix(),
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: subPhone.XrayEmail, IP: "203.0.113.44", LastSeen: t1.Unix()},
				{Username: subPhone.XrayEmail, IP: "198.51.100.72", LastSeen: t1.Unix() - 5},
			},
		},
	}, t1.Unix())
	recSubHistMulti := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history?limit=10&offset=0", nil, sess)
	require.Equal(t, http.StatusOK, recSubHistMulti.Code, "body=%s", recSubHistMulti.Body.String())
	var subHistMulti struct {
		Items []SubscriptionIPHistoryEntryDTO `json:"items"`
		Total int                             `json:"total"`
	}
	require.NoError(t, json.Unmarshal(recSubHistMulti.Body.Bytes(), &subHistMulti))
	require.Len(t, subHistMulti.Items, 2)
	assert.True(t, subHistMulti.Items[0].Online)
	assert.True(t, subHistMulti.Items[1].Online)

	// GET /api/v1/users/{id}/ip-history with pagination
	recUserHist := env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history?limit=2&offset=0", nil, sess)
	require.Equal(t, http.StatusOK, recUserHist.Code, "body=%s", recUserHist.Body.String())
	var userHist struct {
		Items []SubscriptionIPHistoryEntryDTO `json:"items"`
		Total int                             `json:"total"`
	}
	require.NoError(t, json.Unmarshal(recUserHist.Body.Bytes(), &userHist))
	assert.Equal(t, 3, userHist.Total)
	require.Len(t, userHist.Items, 2)
	assert.Equal(t, "phone", userHist.Items[0].SubscriptionName)
	assert.Equal(t, "laptop", userHist.Items[1].SubscriptionName)

	// 404 on unknown user/subscription, 400 on invalid IDs & pagination bounds, 405 on POST, 401 unauthenticated.
	recUnauthSub := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, recUnauthSub.Code)

	recUnauthUser := env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, recUnauthUser.Code)

	recNotFoundSub := env.doReq(http.MethodGet, "/api/v1/subscriptions/999999/ip-history", nil, sess)
	assert.Equal(t, http.StatusNotFound, recNotFoundSub.Code)

	recNotFoundUser := env.doReq(http.MethodGet, "/api/v1/users/999999/ip-history", nil, sess)
	assert.Equal(t, http.StatusNotFound, recNotFoundUser.Code)

	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/subscriptions/abc/ip-history", nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/users/0/ip-history", nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history?offset=-1", nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history?limit=0", nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history?limit=201", nil, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history?limit=bad", nil, sess).Code)

	assert.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodPost, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history", nil, sess).Code)
	assert.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodPost, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history", nil, sess).Code)

	// HTTP-level PAT scope enforcement: valid scope succeeds (200), wrong scope is forbidden (403).
	rawSubPAT, _, err := env.srv.Auth().CreateAPIToken(ctx, auth.CreateAPITokenParams{
		AdminID: env.adminID,
		Actor:   "admin",
		Name:    "ip-hist-sub-read",
		Scopes:  []string{auth.ScopeReadSubscriptions},
	})
	require.NoError(t, err)
	rawUserPAT, _, err := env.srv.Auth().CreateAPIToken(ctx, auth.CreateAPITokenParams{
		AdminID: env.adminID,
		Actor:   "admin",
		Name:    "ip-hist-user-read",
		Scopes:  []string{auth.ScopeReadUsers},
	})
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, env.doBearer(http.MethodGet, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history", rawSubPAT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doBearer(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history", rawSubPAT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doBearer(http.MethodGet, "/api/v1/users/"+itoa64(alice.ID)+"/ip-history", rawUserPAT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doBearer(http.MethodGet, "/api/v1/subscriptions/"+itoa64(subPhone.ID)+"/ip-history", rawUserPAT, nil).Code)
}
