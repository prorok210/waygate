package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
)

func TestUsersAndSubscriptionsPaginationAndSearchAPI(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	_, sess := createAdminSessionWithRole(t, env, "pag-admin", "TestPass#12345", auth.RoleOwner)

	for _, name := range []string{"alice_one", "aliceXone", "bravo"} {
		rec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
			"username":     name,
			"display_name": "Display " + name,
			"status":       "active",
			"initial_subscription": map[string]any{
				"name":   "sub-" + name,
				"status": "active",
			},
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code)
	}

	// Default (omitted limit/offset/q) returns all rows + accurate total.
	var usersAll PagedListEnvelope[UserDTO]
	rec := env.doReq(http.MethodGet, "/api/v1/users", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usersAll))
	assert.Equal(t, 3, usersAll.Total)
	assert.Len(t, usersAll.Items, 3)

	// Paginated users query.
	var usersPage PagedListEnvelope[UserDTO]
	rec = env.doReq(http.MethodGet, "/api/v1/users?limit=2&offset=1", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usersPage))
	assert.Equal(t, 3, usersPage.Total)
	require.Len(t, usersPage.Items, 2)
	assert.Equal(t, "alice_one", usersPage.Items[0].Username)
	assert.Equal(t, "bravo", usersPage.Items[1].Username)

	// Escaped ILIKE search via q and legacy search alias.
	var usersQ PagedListEnvelope[UserDTO]
	rec = env.doReq(http.MethodGet, "/api/v1/users?q=alice_one", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usersQ))
	assert.Equal(t, 1, usersQ.Total)
	require.Len(t, usersQ.Items, 1)
	assert.Equal(t, "alice_one", usersQ.Items[0].Username)

	var usersLegacy PagedListEnvelope[UserDTO]
	rec = env.doReq(http.MethodGet, "/api/v1/users?search=bravo", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usersLegacy))
	assert.Equal(t, 1, usersLegacy.Total)
	require.Len(t, usersLegacy.Items, 1)
	assert.Equal(t, "bravo", usersLegacy.Items[0].Username)

	// Explicit empty q= overrides deprecated search=.
	var usersEmptyQ PagedListEnvelope[UserDTO]
	rec = env.doReq(http.MethodGet, "/api/v1/users?q=&search=bravo", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usersEmptyQ))
	assert.Equal(t, 3, usersEmptyQ.Total)
	assert.Len(t, usersEmptyQ.Items, 3)

	// Subscriptions pagination & search.
	var subsPage PagedListEnvelope[SubscriptionDTO]
	rec = env.doReq(http.MethodGet, "/api/v1/subscriptions?limit=1&offset=2", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &subsPage))
	assert.Equal(t, 3, subsPage.Total)
	require.Len(t, subsPage.Items, 1)
	assert.Equal(t, "sub-bravo", subsPage.Items[0].Name)

	var subsQ PagedListEnvelope[SubscriptionDTO]
	rec = env.doReq(http.MethodGet, "/api/v1/subscriptions?q=sub-alice_one", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &subsQ))
	assert.Equal(t, 1, subsQ.Total)
	require.Len(t, subsQ.Items, 1)
	assert.Equal(t, "sub-alice_one", subsQ.Items[0].Name)

	// Bounds validation: 400 on invalid limit/offset.
	for _, path := range []string{
		"/api/v1/users?offset=-1",
		"/api/v1/users?offset=abc",
		"/api/v1/users?limit=0",
		"/api/v1/users?limit=-5",
		"/api/v1/users?limit=501",
		"/api/v1/users?limit=xyz",
		"/api/v1/subscriptions?offset=-1",
		"/api/v1/subscriptions?offset=abc",
		"/api/v1/subscriptions?limit=0",
		"/api/v1/subscriptions?limit=-5",
		"/api/v1/subscriptions?limit=501",
		"/api/v1/subscriptions?limit=xyz",
	} {
		badRec := env.doReq(http.MethodGet, path, nil, sess)
		assert.Equal(t, http.StatusBadRequest, badRec.Code, "expected 400 for %s", path)
	}
}
