package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
)

func TestConnectedIPTrackerSnapshotLifecycle(t *testing.T) {
	t.Parallel()
	tracker := NewConnectedIPTracker()
	assert.Empty(t, tracker.ConnectedIPByEmail("alice/main"))
	assert.Nil(t, tracker.SnapshotConnectedIPs())

	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{
			NodeID:    1,
			Reachable: true,
			XrayUp:    true,
			Timestamp: 1710000100,
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "alice/main#c1", IP: "198.51.100.72", LastSeen: 1710000100},
				{Username: "bob/laptop", IP: "127.0.0.1", LastSeen: 1710000900}, // loopback rejected
			},
		},
		{
			NodeID:    2,
			Reachable: true,
			XrayUp:    true,
			Timestamp: 1710000200,
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "alice/main#c2", IP: "203.0.113.44", LastSeen: 1710000200},
				{Username: "carol/work", IP: "2001:db8::55", LastSeen: 1710000150},
			},
		},
		{
			NodeID:    3,
			Reachable: false, // unreachable node must be ignored
			XrayUp:    false,
			Timestamp: 1710000300,
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "ghost/sub", IP: "192.0.2.99", LastSeen: 1710000300},
			},
		},
	}, 1710000300)

	assert.Equal(t, "203.0.113.44", tracker.ConnectedIPByEmail("alice/main"))
	assert.Equal(t, "2001:db8::55", tracker.ConnectedIPByEmail("carol/work"))
	assert.Empty(t, tracker.ConnectedIPByEmail("bob/laptop"))
	assert.Empty(t, tracker.ConnectedIPByEmail("ghost/sub"))
	assert.Equal(t, map[string][]ObservedOnlineIP{
		"alice/main": {
			{IP: "203.0.113.44", LastSeen: 1710000200},
			{IP: "198.51.100.72", LastSeen: 1710000100},
		},
		"carol/work": {
			{IP: "2001:db8::55", LastSeen: 1710000150},
		},
	}, tracker.SnapshotObservedOnlineIPs())

	// When the next cycle reports nodes offline / Xray down, stale entries clear immediately.
	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{NodeID: 1, Reachable: true, XrayUp: false, Timestamp: 1710000400},
		{NodeID: 2, Reachable: false, XrayUp: false, Timestamp: 1710000400},
	}, 1710000400)
	assert.Empty(t, tracker.ConnectedIPByEmail("alice/main"))
	assert.Nil(t, tracker.SnapshotConnectedIPs())
	assert.Nil(t, tracker.SnapshotObservedOnlineIPs())
}

func TestUsersAndSubscriptionsConnectedIPAPI(t *testing.T) {
	t.Parallel()
	tracker := NewConnectedIPTracker()
	env := newTestEnv(t, func(c *Config) {
		c.ConnectedIPs = tracker
	})
	sess := env.fastLogin(t)

	// Create active user alice with initial subscription "main" and second subscription "backup".
	rec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "alice",
		"display_name": "Alice",
		"status":       "active",
		"initial_subscription": map[string]any{
			"name":   "main",
			"status": "active",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, "body=%s", rec.Body.String())

	var createdAlice UserDetailDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &createdAlice))
	require.Len(t, createdAlice.Subscriptions, 1)
	aliceMain := createdAlice.Subscriptions[0]
	assert.Empty(t, createdAlice.ConnectedIP)
	assert.Empty(t, aliceMain.ConnectedIP)

	// Create a second disabled subscription for active user alice to verify disabled subscriptions omit connected_ip.
	recAliceDisabled := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": createdAlice.ID,
		"name":    "backup",
		"status":  "disabled",
	}, sess)
	require.Equal(t, http.StatusCreated, recAliceDisabled.Code, "body=%s", recAliceDisabled.Body.String())
	var aliceBackup SubscriptionDTO
	require.NoError(t, json.Unmarshal(recAliceDisabled.Body.Bytes(), &aliceBackup))

	// Create disabled user bob with an active subscription to ensure disabled users omit connected_ip.
	recBob := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "bob",
		"status":   "disabled",
		"initial_subscription": map[string]any{
			"name":   "main",
			"status": "active",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, recBob.Code, "body=%s", recBob.Body.String())
	var createdBob UserDetailDTO
	require.NoError(t, json.Unmarshal(recBob.Body.Bytes(), &createdBob))
	require.Len(t, createdBob.Subscriptions, 1)
	bobMain := createdBob.Subscriptions[0]

	// Feed live online IPs (RFC 5737 only), including multiple concurrent IPs for alice/main.
	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{
			NodeID:    1,
			Reachable: true,
			XrayUp:    true,
			Timestamp: 1710001000,
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: aliceMain.XrayEmail, IP: "198.51.100.72", LastSeen: 1710001050},
				{Username: aliceMain.XrayEmail, IP: "203.0.113.44", LastSeen: 1710001000},
				{Username: aliceBackup.XrayEmail, IP: "192.0.2.88", LastSeen: 1710001000},
				{Username: bobMain.XrayEmail, IP: "203.0.113.19", LastSeen: 1710001000},
			},
		},
	}, 1710001050)

	// GET /api/v1/subscriptions/{id} returns connected_ip and online_ips for active online subscription
	// and omits them for disabled subscriptions or subscriptions owned by disabled users.
	recSub := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(aliceMain.ID), nil, sess)
	require.Equal(t, http.StatusOK, recSub.Code)
	var subDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(recSub.Body.Bytes(), &subDTO))
	assert.Equal(t, "198.51.100.72", subDTO.ConnectedIP)
	assert.Equal(t, []string{"198.51.100.72", "203.0.113.44"}, subDTO.OnlineIPs)

	recDisabledSub := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(aliceBackup.ID), nil, sess)
	require.Equal(t, http.StatusOK, recDisabledSub.Code)
	var disabledSubDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(recDisabledSub.Body.Bytes(), &disabledSubDTO))
	assert.Empty(t, disabledSubDTO.ConnectedIP)
	assert.Empty(t, disabledSubDTO.OnlineIPs)

	recBobSub := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(bobMain.ID), nil, sess)
	require.Equal(t, http.StatusOK, recBobSub.Code)
	var bobSubDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(recBobSub.Body.Bytes(), &bobSubDTO))
	assert.Empty(t, bobSubDTO.ConnectedIP)
	assert.Empty(t, bobSubDTO.OnlineIPs)

	// GET /api/v1/users aggregates connected_ip and online_ips for active alice and omits them for disabled bob.
	recUsers := env.doReq(http.MethodGet, "/api/v1/users", nil, sess)
	require.Equal(t, http.StatusOK, recUsers.Code)
	var usersList struct {
		Items []UserDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(recUsers.Body.Bytes(), &usersList))
	byUsername := make(map[string]UserDTO, len(usersList.Items))
	for _, u := range usersList.Items {
		byUsername[u.Username] = u
	}
	assert.Equal(t, "198.51.100.72", byUsername["alice"].ConnectedIP)
	assert.Equal(t, []string{"198.51.100.72", "203.0.113.44"}, byUsername["alice"].OnlineIPs)
	assert.Empty(t, byUsername["bob"].ConnectedIP)
	assert.Empty(t, byUsername["bob"].OnlineIPs)

	// GET /api/v1/users/{id} returns aggregated connected_ip + online_ips on UserDetailDTO and only active SubscriptionDTOs.
	recDetail := env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(createdAlice.ID), nil, sess)
	require.Equal(t, http.StatusOK, recDetail.Code)
	var detail UserDetailDTO
	require.NoError(t, json.Unmarshal(recDetail.Body.Bytes(), &detail))
	assert.Equal(t, "198.51.100.72", detail.ConnectedIP)
	assert.Equal(t, []string{"198.51.100.72", "203.0.113.44"}, detail.OnlineIPs)
	require.Len(t, detail.Subscriptions, 2)
	subsByName := make(map[string]SubscriptionDTO, len(detail.Subscriptions))
	for _, s := range detail.Subscriptions {
		subsByName[s.Name] = s
	}
	assert.Equal(t, "198.51.100.72", subsByName["main"].ConnectedIP)
	assert.Equal(t, []string{"198.51.100.72", "203.0.113.44"}, subsByName["main"].OnlineIPs)
	assert.Empty(t, subsByName["backup"].ConnectedIP)
	assert.Empty(t, subsByName["backup"].OnlineIPs)

	recBobDetail := env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(createdBob.ID), nil, sess)
	require.Equal(t, http.StatusOK, recBobDetail.Code)
	var bobDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(recBobDetail.Body.Bytes(), &bobDetail))
	assert.Empty(t, bobDetail.ConnectedIP)
	assert.Empty(t, bobDetail.OnlineIPs)
	require.Len(t, bobDetail.Subscriptions, 1)
	assert.Empty(t, bobDetail.Subscriptions[0].ConnectedIP)
	assert.Empty(t, bobDetail.Subscriptions[0].OnlineIPs)

	// Clear online IPs -> connected_ip and online_ips are cleanly omitted from JSON.
	tracker.UpdateFromSnapshots(nil, 1710002000)
	recOffline := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+itoa64(aliceMain.ID), nil, sess)
	require.Equal(t, http.StatusOK, recOffline.Code)
	var rawSub map[string]any
	require.NoError(t, json.Unmarshal(recOffline.Body.Bytes(), &rawSub))
	_, exists := rawSub["connected_ip"]
	assert.False(t, exists, "connected_ip must be omitted when offline")
	_, existsOnline := rawSub["online_ips"]
	assert.False(t, existsOnline, "online_ips must be omitted when offline")

	// Cross-subscription recency sorting: when a second active subscription has a newer IP
	// than the alphabetically earlier subscription, UserDTO orders most-recent IP first.
	recAliceZebra := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": createdAlice.ID,
		"name":    "zebra",
		"status":  "active",
	}, sess)
	require.Equal(t, http.StatusCreated, recAliceZebra.Code)
	var aliceZebra SubscriptionDTO
	require.NoError(t, json.Unmarshal(recAliceZebra.Body.Bytes(), &aliceZebra))

	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{
			NodeID:    1,
			Reachable: true,
			XrayUp:    true,
			Timestamp: 1710003000,
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: aliceMain.XrayEmail, IP: "198.51.100.72", LastSeen: 1710003000},
				{Username: aliceZebra.XrayEmail, IP: "2001:db8::99", LastSeen: 1710003500},
			},
		},
	}, 1710003500)

	recOrderedDetail := env.doReq(http.MethodGet, "/api/v1/users/"+itoa64(createdAlice.ID), nil, sess)
	require.Equal(t, http.StatusOK, recOrderedDetail.Code)
	var orderedDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(recOrderedDetail.Body.Bytes(), &orderedDetail))
	assert.Equal(t, "2001:db8::99", orderedDetail.ConnectedIP)
	assert.Equal(t, []string{"2001:db8::99", "198.51.100.72"}, orderedDetail.OnlineIPs)
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
