package singbox

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

func (a *singboxPlanAccumulator) appendRoutingProfiles(hasFreedomEgress bool) error {
	profiles := topology.ResolveNodeRoutingProfiles(a.state, a.vn.Cfg.ID, topology.RoutingCoreTypeSingbox)
	if len(profiles) == 0 {
		return nil
	}
	rules, refs, err := compileSingboxRoutingProfiles(a, profiles, hasFreedomEgress)
	if err != nil {
		return err
	}
	a.plan.RoutingRules = rules
	a.plan.ReferencedRuleSets = refs
	return nil
}

func compileSingboxRoutingProfiles(
	a *singboxPlanAccumulator,
	profiles []topology.RoutingProfileConfig,
	hasFreedomEgress bool,
) ([]map[string]any, []string, error) {
	var out []map[string]any
	seenRS := make(map[string]struct{})
	var refs []string
	for _, p := range profiles {
		cp := p
		if err := topology.ValidateRoutingProfile(&cp); err != nil {
			return nil, nil, fmt.Errorf("singbox: node %q routing profile %q: %w", a.vn.Cfg.Name, p.Name, err)
		}
		for i, r := range cp.Rules {
			actionFields, err := a.resolveRoutingProfileAction(cp.Name, i, r, hasFreedomEgress)
			if err != nil {
				return nil, nil, err
			}
			compiledRule, ruleRefs, err := compileSingboxRoutingRule(a.vn.Cfg.Name, cp.Name, i, r, actionFields)
			if err != nil {
				return nil, nil, err
			}
			out = append(out, compiledRule)
			for _, tag := range ruleRefs {
				if _, exists := seenRS[tag]; !exists {
					seenRS[tag] = struct{}{}
					refs = append(refs, tag)
				}
			}
		}
	}
	return out, refs, nil
}

func (a *singboxPlanAccumulator) resolveRoutingProfileAction(
	profileName string,
	ruleIdx int,
	r topology.RoutingRuleConfig,
	hasFreedomEgress bool,
) (map[string]any, error) {
	switch r.Action {
	case topology.RoutingActionBlock:
		return map[string]any{"action": "reject"}, nil
	case topology.RoutingActionDirect:
		if !hasFreedomEgress {
			return nil, fmt.Errorf("singbox: node %q routing profile %q rule[%d] action 'direct' is forbidden on relay/non-exit nodes", a.vn.Cfg.Name, profileName, ruleIdx)
		}
		return map[string]any{"action": "route", "outbound": "direct"}, nil
	case topology.RoutingActionGateway:
		tag := fmt.Sprintf("rp-gw-%d", r.GatewayID)
		if _, exists := a.seenOut[tag]; !exists {
			gwCfg := a.state.RoutingGatewayConfigs[r.GatewayID]
			if gwCfg == nil {
				return nil, fmt.Errorf("singbox: node %q routing profile %q rule[%d] references missing gateway_id %d", a.vn.Cfg.Name, profileName, ruleIdx, r.GatewayID)
			}
			a.seenOut[tag] = struct{}{}
			a.plan.GatewayOutbounds = append(a.plan.GatewayOutbounds, GatewayOutboundPlan{
				Tag:           tag,
				GatewayConfig: gwCfg,
			})
		}
		return map[string]any{"action": "route", "outbound": tag}, nil
	default:
		return nil, fmt.Errorf("singbox: node %q routing profile %q rule[%d] unsupported action %q", a.vn.Cfg.Name, profileName, ruleIdx, r.Action)
	}
}

func compileSingboxRoutingRule(
	nodeName, profileName string,
	ruleIdx int,
	r topology.RoutingRuleConfig,
	actionFields map[string]any,
) (map[string]any, []string, error) {
	groups, err := buildSingboxRuleConditionGroups(r)
	if err != nil {
		return nil, nil, fmt.Errorf("singbox: node %q routing profile %q rule[%d]: %w", nodeName, profileName, ruleIdx, err)
	}
	if len(groups) == 0 {
		return nil, nil, fmt.Errorf("singbox: node %q routing profile %q rule[%d] must specify at least one match condition", nodeName, profileName, ruleIdx)
	}
	rule := combineSingboxConditionGroups(groups)
	for k, v := range actionFields {
		rule[k] = v
	}
	return rule, append([]string(nil), r.RuleSets...), nil
}

func buildSingboxRuleConditionGroups(r topology.RoutingRuleConfig) ([]map[string]any, error) {
	var groups []map[string]any
	if domCond := buildSingboxDomainCondition(r.Domains); domCond != nil {
		groups = append(groups, domCond)
	}
	if ipCond := buildSingboxIPCondition(r.IPs); ipCond != nil {
		groups = append(groups, ipCond)
	}
	if len(r.RuleSets) > 0 {
		groups = append(groups, map[string]any{"rule_set": append([]string(nil), r.RuleSets...)})
	}
	if r.Ports != "" {
		portCond, err := buildSingboxPortCondition(r.Ports)
		if err != nil {
			return nil, err
		}
		if portCond != nil {
			groups = append(groups, portCond)
		}
	}
	if len(r.Protocols) > 0 {
		groups = append(groups, map[string]any{"protocol": append([]string(nil), r.Protocols...)})
	}
	if r.Network != "" {
		groups = append(groups, buildSingboxNetworkCondition(r.Network))
	}
	return groups, nil
}

func combineSingboxConditionGroups(groups []map[string]any) map[string]any {
	hasLogical := false
	for _, g := range groups {
		if g["type"] == "logical" {
			hasLogical = true
			break
		}
	}
	if !hasLogical {
		merged := make(map[string]any)
		for _, g := range groups {
			for k, v := range g {
				merged[k] = v
			}
		}
		return merged
	}
	if len(groups) == 1 {
		return groups[0]
	}
	rules := make([]any, len(groups))
	for i, g := range groups {
		rules[i] = g
	}
	return map[string]any{
		"type":  "logical",
		"mode":  "and",
		"rules": rules,
	}
}

func buildSingboxDomainCondition(domains []string) map[string]any {
	if len(domains) == 0 {
		return nil
	}
	var exact, suffix, keyword, regex []string
	for _, raw := range domains {
		switch {
		case strings.HasPrefix(raw, "full:"):
			exact = append(exact, strings.TrimPrefix(raw, "full:"))
		case strings.HasPrefix(raw, "domain:"):
			suffix = append(suffix, strings.TrimPrefix(raw, "domain:"))
		case strings.HasPrefix(raw, "keyword:"):
			keyword = append(keyword, strings.TrimPrefix(raw, "keyword:"))
		case strings.HasPrefix(raw, "regexp:"):
			regex = append(regex, strings.TrimPrefix(raw, "regexp:"))
		default:
			suffix = append(suffix, raw)
		}
	}
	var branches []map[string]any
	if len(exact) > 0 {
		branches = append(branches, map[string]any{"domain": exact})
	}
	if len(suffix) > 0 {
		branches = append(branches, map[string]any{"domain_suffix": suffix})
	}
	if len(keyword) > 0 {
		branches = append(branches, map[string]any{"domain_keyword": keyword})
	}
	if len(regex) > 0 {
		branches = append(branches, map[string]any{"domain_regex": regex})
	}
	return orConditions(branches)
}

func buildSingboxIPCondition(ips []string) map[string]any {
	if len(ips) == 0 {
		return nil
	}
	var cidrs []string
	isPrivate := false
	for _, ip := range ips {
		if ip == "geoip:private" {
			isPrivate = true
			continue
		}
		cidrs = append(cidrs, ip)
	}
	var branches []map[string]any
	if isPrivate {
		branches = append(branches, map[string]any{"ip_is_private": true})
	}
	if len(cidrs) > 0 {
		branches = append(branches, map[string]any{"ip_cidr": cidrs})
	}
	return orConditions(branches)
}

func buildSingboxPortCondition(rawPorts string) (map[string]any, error) {
	var singlePorts []int
	var ranges []string
	for _, part := range strings.Split(rawPorts, ",") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		if strings.Contains(tok, "-") {
			bounds := strings.SplitN(tok, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || lo < 1 || hi > 65535 || lo > hi {
				return nil, fmt.Errorf("invalid port range %q", tok)
			}
			ranges = append(ranges, fmt.Sprintf("%d:%d", lo, hi))
			continue
		}
		p, err := strconv.Atoi(tok)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid port %q", tok)
		}
		singlePorts = append(singlePorts, p)
	}
	var branches []map[string]any
	if len(singlePorts) > 0 {
		branches = append(branches, map[string]any{"port": singlePorts})
	}
	if len(ranges) > 0 {
		branches = append(branches, map[string]any{"port_range": ranges})
	}
	return orConditions(branches), nil
}

func buildSingboxNetworkCondition(raw string) map[string]any {
	if raw == "tcp,udp" {
		return map[string]any{"network": []string{"tcp", "udp"}}
	}
	return map[string]any{"network": raw}
}

func orConditions(branches []map[string]any) map[string]any {
	if len(branches) == 0 {
		return nil
	}
	if len(branches) == 1 {
		return branches[0]
	}
	rules := make([]any, len(branches))
	for i, b := range branches {
		rules[i] = b
	}
	return map[string]any{
		"type":  "logical",
		"mode":  "or",
		"rules": rules,
	}
}

func validateReferencedSingboxRuleSets(doc map[string]any, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	defined := make(map[string]struct{})
	if routeMap := core.MapVal(doc["route"]); routeMap != nil {
		for _, rs := range core.SliceOfMaps(routeMap["rule_set"]) {
			tagVal, ok, err := topology.LookupCaseInsensitiveField(rs, "tag")
			if err != nil {
				return fmt.Errorf("singbox: routing profile rule_set tag invalid: %w", err)
			}
			if ok {
				if tag := strings.TrimSpace(core.StrVal(tagVal)); tag != "" {
					defined[tag] = struct{}{}
				}
			}
		}
	}
	for _, ref := range refs {
		if _, ok := defined[ref]; !ok {
			return fmt.Errorf("singbox: routing profile references undefined rule_set %q; declare it in route.rule_set using config_mode 'template'", ref)
		}
	}
	return nil
}
