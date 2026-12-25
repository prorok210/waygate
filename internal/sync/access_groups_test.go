package sync

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
)

func TestMergeEffectiveSubscriptionChains_DeterministicAndDirectPrecedence(t *testing.T) {
	t.Parallel()
	gid := int64(7)
	subs := []store.Subscription{
		{ID: 1, AccessGroupID: &gid, VLESSUUID: "11111111-1111-4111-8111-111111111111"},
		{ID: 2, AccessGroupID: nil, VLESSUUID: "22222222-2222-4222-8222-222222222222"},
	}
	direct := []store.SubscriptionChain{
		{SubscriptionID: 1, ChainID: 10, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"},
	}
	groupChains := []store.AccessGroupChain{
		{GroupID: 7, ChainID: 10}, // overlaps with direct binding
		{GroupID: 7, ChainID: 20}, // inherited
	}

	merged := mergeEffectiveSubscriptionChains(subs, direct, groupChains)
	require.Len(t, merged, 2)
	assert.Equal(t, int64(10), merged[0].ChainID)
	assert.Equal(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", merged[0].ClientUUID, "direct binding must win")
	assert.Equal(t, int64(20), merged[1].ChainID)
	assert.Len(t, merged[1].ClientUUID, 36)
	assert.NotEqual(t, subs[0].VLESSUUID, merged[1].ClientUUID)

	// Rotating VLESSUUID rotates the derived inherited chain UUID automatically.
	subs[0].VLESSUUID = "33333333-3333-4333-8333-333333333333"
	merged2 := mergeEffectiveSubscriptionChains(subs, direct, groupChains)
	require.Len(t, merged2, 2)
	assert.NotEqual(t, merged[1].ClientUUID, merged2[1].ClientUUID)
}
