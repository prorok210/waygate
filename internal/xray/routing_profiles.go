package xray

import (
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

func (b *graphNodeBuilder) appendRoutingProfileRules(hasFreedomEgress bool) error {
	profiles := topology.ResolveNodeRoutingProfiles(b.state, b.vn.Cfg.ID, topology.RoutingCoreTypeXray)
	if len(profiles) == 0 {
		return nil
	}
	var addedDirect bool
	for _, profile := range profiles {
		if err := topology.ValidateRoutingProfile(&profile); err != nil {
			return fmt.Errorf("xray: node %q routing profile %q: %w", b.vn.Cfg.Name, profile.Name, err)
		}
		for i, r := range profile.Rules {
			targetTag, err := b.resolveRoutingProfileAction(profile.Name, i, r, hasFreedomEgress, &addedDirect)
			if err != nil {
				return err
			}
			xr := RoutingRule{
				Type:        "field",
				Domain:      append([]string(nil), r.Domains...),
				IP:          append([]string(nil), r.IPs...),
				Port:        r.Ports,
				Protocol:    append([]string(nil), r.Protocols...),
				Network:     r.Network,
				OutboundTag: targetTag,
			}
			b.rules = append(b.rules, xr)
		}
	}
	return nil
}

func (b *graphNodeBuilder) resolveRoutingProfileAction(
	profileName string,
	ruleIdx int,
	r topology.RoutingRuleConfig,
	hasFreedomEgress bool,
	addedDirect *bool,
) (string, error) {
	switch r.Action {
	case topology.RoutingActionBlock:
		return "block", nil
	case topology.RoutingActionDirect:
		if !hasFreedomEgress {
			return "", fmt.Errorf("xray: node %q routing profile %q rule[%d] action 'direct' is forbidden on relay/non-exit nodes", b.vn.Cfg.Name, profileName, ruleIdx)
		}
		tag := "rp-direct"
		if !*addedDirect {
			raw, err := marshalFreedomOutbound(tag)
			if err != nil {
				return "", err
			}
			if err := b.appendOutboundUnique(tag, raw); err != nil {
				return "", err
			}
			*addedDirect = true
		}
		return tag, nil
	case topology.RoutingActionGateway:
		tag := fmt.Sprintf("rp-gw-%d", r.GatewayID)
		if _, exists := b.seenOutTags[tag]; !exists {
			gwCfg := b.state.RoutingGatewayConfigs[r.GatewayID]
			if gwCfg == nil {
				return "", fmt.Errorf("xray: node %q routing profile %q rule[%d] references missing gateway_id %d", b.vn.Cfg.Name, profileName, ruleIdx, r.GatewayID)
			}
			raw, err := gwCfg.BuildXrayOutbound(tag)
			if err != nil {
				return "", fmt.Errorf("xray: node %q routing profile %q rule[%d] gateway %d: %w", b.vn.Cfg.Name, profileName, ruleIdx, r.GatewayID, err)
			}
			if err := b.appendOutboundUnique(tag, raw); err != nil {
				return "", err
			}
		}
		return tag, nil
	default:
		return "", fmt.Errorf("xray: node %q routing profile %q rule[%d] unsupported action %q", b.vn.Cfg.Name, profileName, ruleIdx, r.Action)
	}
}

func (b *graphNodeBuilder) appendPoolNextHopOutbounds(
	chainID int64,
	hops []topology.ChainHopConfig,
	firstIdx, lastIdx int,
	dialerTag string,
) error {
	memberTags := make([]string, 0, lastIdx-firstIdx+1)
	for i := firstIdx; i <= lastIdx; i++ {
		nh := hops[i]
		nextVN := b.compiled.NodesByID[nh.NodeID]
		tag := fmt.Sprintf("hop-c%d-h%d", chainID, nh.HopOrder)
		raw, err := b.buildNextHopOutbound(tag, nh, nextVN, dialerTag)
		if err != nil {
			return err
		}
		if err := b.appendOutboundUnique(tag, raw); err != nil {
			return err
		}
		memberTags = append(memberTags, tag)
	}

	balTag := fmt.Sprintf("bal-c%d-h%d", chainID, hops[firstIdx].HopOrder)
	strategy := strings.ToLower(strings.TrimSpace(hops[firstIdx].PoolStrategy))
	bal := BalancerConfig{
		Tag:      balTag,
		Strategy: &BalancerStrategyConfig{Type: "leastPing"},
	}
	if strategy == topology.PoolStrategyFailover && len(memberTags) >= 2 {
		if len(memberTags) > 2 {
			return fmt.Errorf("xray: chain %d failover pool %q supports at most 2 hops (got %d); use urltest for 3+ hops", chainID, hops[firstIdx].PoolGroup, len(memberTags))
		}
		bal.Selector = memberTags[:1]
		bal.FallbackTag = memberTags[1]
		b.observatorySubjects = append(b.observatorySubjects, bal.Selector...)
	} else {
		bal.Selector = memberTags
		b.observatorySubjects = append(b.observatorySubjects, memberTags...)
	}
	return b.appendBalancerUnique(bal)
}
