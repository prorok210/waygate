package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListUsersAndSubscriptionsPageWithEscapedILIKE(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	u1 := &User{Username: "alpha_one", DisplayName: "Alpha 100%", TelegramID: "@alpha", Status: "active"}
	u2 := &User{Username: "alphaXone", DisplayName: "Alpha Plain", TelegramID: "@alphax", Status: "active"}
	u3 := &User{Username: "bravo\\ops", DisplayName: "Bravo Team", TelegramID: "@bravo", Status: "disabled"}
	u4 := &User{Username: "charlie", DisplayName: "Charlie", TelegramID: "@charlie", Status: "active"}
	for _, u := range []*User{u1, u2, u3, u4} {
		require.NoError(t, st.CreateUser(ctx, u))
	}

	s1 := &Subscription{UserID: u1.ID, Name: "dev_100%", XrayEmail: "alpha_one/dev_100%", VLESSUUID: "11111111-1111-4111-8111-111111111101", SubToken: "tok-pg-1", Status: "active"}
	s2 := &Subscription{UserID: u2.ID, Name: "devX1000", XrayEmail: "alphaXone/devX1000", VLESSUUID: "11111111-1111-4111-8111-111111111102", SubToken: "tok-pg-2", Status: "active"}
	s3 := &Subscription{UserID: u3.ID, Name: "ops\\edge", XrayEmail: "bravo/ops-edge", VLESSUUID: "11111111-1111-4111-8111-111111111103", SubToken: "tok-pg-3", Status: "disabled"}
	s4 := &Subscription{UserID: u4.ID, Name: "laptop", XrayEmail: "charlie/laptop", VLESSUUID: "11111111-1111-4111-8111-111111111104", SubToken: "tok-pg-4", Status: "active"}
	for _, sub := range []*Subscription{s1, s2, s3, s4} {
		require.NoError(t, st.CreateSubscription(ctx, sub))
	}

	// Deterministic pagination + exact total on users.
	page1, total, err := st.ListUsersPage(ctx, UserFilter{Limit: 2, Offset: 0})
	require.NoError(t, err)
	assert.Equal(t, 4, total)
	require.Len(t, page1, 2)
	assert.Equal(t, "alphaXone", page1[0].Username)
	assert.Equal(t, "alpha_one", page1[1].Username)

	page2, total, err := st.ListUsersPage(ctx, UserFilter{Limit: 2, Offset: 2})
	require.NoError(t, err)
	assert.Equal(t, 4, total)
	require.Len(t, page2, 2)
	assert.Equal(t, "bravo\\ops", page2[0].Username)
	assert.Equal(t, "charlie", page2[1].Username)

	// Empty page past end still reports exact total.
	beyond, total, err := st.ListUsersPage(ctx, UserFilter{Limit: 2, Offset: 10})
	require.NoError(t, err)
	assert.Equal(t, 4, total)
	assert.Empty(t, beyond)

	// Escaped ILIKE metacharacters: '_', '%', '\' must match literally.
	underscoreUsers, total, err := st.ListUsersPage(ctx, UserFilter{Query: "alpha_one"})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, underscoreUsers, 1)
	assert.Equal(t, u1.ID, underscoreUsers[0].ID)

	percentUsers, total, err := st.ListUsersPage(ctx, UserFilter{Query: "100%"})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, percentUsers, 1)
	assert.Equal(t, u1.ID, percentUsers[0].ID)

	backslashUsers, total, err := st.ListUsersPage(ctx, UserFilter{Query: `bravo\`})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, backslashUsers, 1)
	assert.Equal(t, u3.ID, backslashUsers[0].ID)

	// Subscriptions pagination + escaped ILIKE + combined status/user filter.
	subPage, subTotal, err := st.ListSubscriptionsPage(ctx, SubscriptionFilter{Status: "active", Limit: 2, Offset: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, subTotal)
	require.Len(t, subPage, 2)
	assert.Equal(t, "dev_100%", subPage[0].Name)
	assert.Equal(t, "laptop", subPage[1].Name)

	underscoreSubs, subTotal, err := st.ListSubscriptionsPage(ctx, SubscriptionFilter{Query: "dev_100%"})
	require.NoError(t, err)
	assert.Equal(t, 1, subTotal)
	require.Len(t, underscoreSubs, 1)
	assert.Equal(t, s1.ID, underscoreSubs[0].ID)

	backslashSubs, subTotal, err := st.ListSubscriptionsPage(ctx, SubscriptionFilter{Query: `ops\`})
	require.NoError(t, err)
	assert.Equal(t, 1, subTotal)
	require.Len(t, backslashSubs, 1)
	assert.Equal(t, s3.ID, backslashSubs[0].ID)

	// Backward-compatible ListUsers/ListSubscriptions without limit return all rows.
	allUsers, err := st.ListUsers(ctx, UserFilter{})
	require.NoError(t, err)
	assert.Len(t, allUsers, 4)

	allSubs, err := st.ListSubscriptions(ctx, SubscriptionFilter{})
	require.NoError(t, err)
	assert.Len(t, allSubs, 4)
}
