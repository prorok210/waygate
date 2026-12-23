package sync

import (
	"crypto/sha256"
	"fmt"

	"github.com/prorok210/waygate/internal/store"
)

// mergeEffectiveSubscriptionChains combines explicit per-subscription bindings with
// chains inherited from each subscription's assigned access_group_id.
// Explicit direct bindings always take precedence for the same (subscription_id, chain_id).
// Inherited bindings derive a deterministic, collision-free UUID from (sub.VLESSUUID, chainID)
// so rotating the subscription's credentials rotates inherited chain UUIDs automatically.
func mergeEffectiveSubscriptionChains(
	subs []store.Subscription,
	direct []store.SubscriptionChain,
	groupChains []store.AccessGroupChain,
) []store.SubscriptionChain {
	if len(groupChains) == 0 {
		return direct
	}
	chainsByGroup := make(map[int64][]int64)
	for _, gc := range groupChains {
		chainsByGroup[gc.GroupID] = append(chainsByGroup[gc.GroupID], gc.ChainID)
	}
	type bindingKey struct {
		subID   int64
		chainID int64
	}
	seen := make(map[bindingKey]struct{}, len(direct))
	out := make([]store.SubscriptionChain, 0, len(direct))
	for _, sc := range direct {
		seen[bindingKey{subID: sc.SubscriptionID, chainID: sc.ChainID}] = struct{}{}
		out = append(out, sc)
	}
	for _, sub := range subs {
		if sub.AccessGroupID == nil || *sub.AccessGroupID <= 0 {
			continue
		}
		cids := chainsByGroup[*sub.AccessGroupID]
		for _, cid := range cids {
			key := bindingKey{subID: sub.ID, chainID: cid}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, store.SubscriptionChain{
				SubscriptionID: sub.ID,
				ChainID:        cid,
				ClientUUID:     deriveGroupChainClientUUID(sub.VLESSUUID, cid),
			})
		}
	}
	return out
}

// deriveGroupChainClientUUID computes a deterministic RFC 4122 v4-shaped UUID from a
// subscription's primary VLESS UUID and chain ID so inherited chains never collide on
// shared entry ports and rotate automatically when VLESSUUID rotates.
func deriveGroupChainClientUUID(subVLESSUUID string, chainID int64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "waygate:group-chain:%s:%d", subVLESSUUID, chainID))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
