package haproxy

import (
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/topology"
)

func collectHAProxyRoutingRules(profiles []topology.RoutingProfileConfig) (
	rateLimits []topology.RoutingRuleConfig,
	cidrRejects []topology.RoutingRuleConfig,
	sniRejects []topology.RoutingRuleConfig,
	sniBackends []topology.RoutingRuleConfig,
	err error,
) {
	for _, p := range profiles {
		cp := p
		if err = topology.ValidateRoutingProfile(&cp); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("core: haproxy routing profile %q: %w", p.Name, err)
		}
		for _, r := range cp.Rules {
			switch r.Action {
			case topology.HAProxyActionRateLimit:
				rateLimits = append(rateLimits, r)
			case topology.HAProxyActionReject:
				// Keep combined source_cidrs + sni rejects together at the SNI stage so
				// they act as logical AND rather than two unconditional rejects.
				if len(r.SNI) > 0 {
					sniRejects = append(sniRejects, r)
				} else if len(r.SourceCIDRs) > 0 {
					cidrRejects = append(cidrRejects, r)
				}
			case topology.HAProxyActionBackend:
				sniBackends = append(sniBackends, r)
			}
		}
	}
	if err = validateHAProxyRateLimitWindows(rateLimits); err != nil {
		return nil, nil, nil, nil, err
	}
	return rateLimits, cidrRejects, sniRejects, sniBackends, nil
}

func validateHAProxyRateLimitWindows(rateLimits []topology.RoutingRuleConfig) error {
	seenWin := 0
	for _, r := range rateLimits {
		if r.RateLimitPerSec <= 0 {
			continue
		}
		win := r.RateLimitWindowS
		if win <= 0 {
			win = 10
		}
		if seenWin == 0 {
			seenWin = win
			continue
		}
		if win != seenWin {
			return fmt.Errorf("core: haproxy rate_limit rules sharing a frontend must use the same rate_limit_window_sec (got %ds and %ds)", seenWin, win)
		}
	}
	return nil
}

func summarizeHAProxyRateLimits(rateLimits []topology.RoutingRuleConfig) (hasConn, hasRate bool, maxWin int) {
	for _, r := range rateLimits {
		if r.MaxConn > 0 {
			hasConn = true
		}
		if r.RateLimitPerSec > 0 {
			hasRate = true
			win := r.RateLimitWindowS
			if win <= 0 {
				win = 10
			}
			if win > maxWin {
				maxWin = win
			}
		}
	}
	if maxWin <= 0 {
		maxWin = 10
	}
	return hasConn, hasRate, maxWin
}

func writeHAProxyRateLimitRule(b *strings.Builder, idx int, r topology.RoutingRuleConfig, maxWin int) {
	if r.MaxConn <= 0 && r.RateLimitPerSec <= 0 {
		return
	}
	aclPrefix := ""
	if len(r.SourceCIDRs) > 0 {
		aclName := fmt.Sprintf("rp_rl_src_%d", idx)
		fmt.Fprintf(b, "    acl %s src %s\n", aclName, strings.Join(r.SourceCIDRs, " "))
		aclPrefix = aclName + " "
	}
	if r.MaxConn > 0 {
		fmt.Fprintf(b, "    tcp-request connection reject if %s{ sc_conn_cur(0) gt %d }\n", aclPrefix, r.MaxConn)
	}
	if r.RateLimitPerSec > 0 {
		windowLimit := int64(r.RateLimitPerSec) * int64(maxWin)
		fmt.Fprintf(b, "    tcp-request connection reject if %s{ sc_conn_rate(0) gt %d }\n", aclPrefix, windowLimit)
	}
}

func writeHAProxyPreSNIRules(
	b *strings.Builder,
	rateLimits []topology.RoutingRuleConfig,
	cidrRejects []topology.RoutingRuleConfig,
) {
	hasConn, hasRate, maxWin := summarizeHAProxyRateLimits(rateLimits)
	if hasConn || hasRate {
		var store []string
		if hasConn {
			store = append(store, "conn_cur")
		}
		if hasRate {
			store = append(store, fmt.Sprintf("conn_rate(%ds)", maxWin))
		}
		// HAProxy permits at most one stick-table per frontend; type ipv6 tracks both IPv4 and IPv6.
		fmt.Fprintf(b, "    stick-table type ipv6 size 100k expire %ds store %s\n", max(maxWin*6, 60), strings.Join(store, ","))
		b.WriteString("    tcp-request connection track-sc0 src\n")
		for idx, r := range rateLimits {
			writeHAProxyRateLimitRule(b, idx, r, maxWin)
		}
	}

	for _, r := range cidrRejects {
		fmt.Fprintf(b, "    tcp-request connection reject if { src %s }\n", strings.Join(r.SourceCIDRs, " "))
	}
}

func writeHAProxySNIRejectRules(
	b *strings.Builder,
	nodeName string,
	port int,
	sniRejects []topology.RoutingRuleConfig,
) error {
	for idx, r := range sniRejects {
		aclPrefix := ""
		if len(r.SourceCIDRs) > 0 {
			aclName := fmt.Sprintf("rp_rej_src_%d", idx)
			fmt.Fprintf(b, "    acl %s src %s\n", aclName, strings.Join(r.SourceCIDRs, " "))
			aclPrefix = aclName + " "
		}
		for _, sni := range r.SNI {
			if err := validateHAProxySNI(nodeName, port, sni); err != nil {
				return err
			}
			fmt.Fprintf(b, "    tcp-request content reject if %s{ req.ssl_sni -i %s }\n", aclPrefix, sni)
		}
	}
	return nil
}

func writeHAProxySNIBackendRules(
	b *strings.Builder,
	nodeName string,
	port int,
	edgesOnPort []core.HAProxyEdge,
	sniBackends []topology.RoutingRuleConfig,
) error {
	backendByNodeID := make(map[int64]int64, len(edgesOnPort))
	ambiguousNodeIDs := make(map[int64]bool)
	for _, e := range edgesOnPort {
		if e.NextHopNodeID <= 0 {
			continue
		}
		if prevChainID, exists := backendByNodeID[e.NextHopNodeID]; exists && prevChainID != e.ChainID {
			ambiguousNodeIDs[e.NextHopNodeID] = true
			continue
		}
		backendByNodeID[e.NextHopNodeID] = e.ChainID
	}
	for _, r := range sniBackends {
		if ambiguousNodeIDs[r.BackendNodeID] {
			return fmt.Errorf("core: haproxy node %q port %d routing rule targets ambiguous backend_node_id %d referenced by multiple chains", nodeName, port, r.BackendNodeID)
		}
		chainID, ok := backendByNodeID[r.BackendNodeID]
		if !ok {
			continue
		}
		for _, sni := range r.SNI {
			if err := validateHAProxySNI(nodeName, port, sni); err != nil {
				return err
			}
			fmt.Fprintf(b, "    use_backend bk_chain_%d if { req.ssl_sni -i %s }\n", chainID, sni)
		}
	}
	return nil
}

func validateHAProxyBackendTargets(nodeName string, edges []core.HAProxyEdge, sniBackends []topology.RoutingRuleConfig) error {
	known := make(map[int64]struct{}, len(edges))
	for _, e := range edges {
		if e.NextHopNodeID > 0 {
			known[e.NextHopNodeID] = struct{}{}
		}
	}
	for _, r := range sniBackends {
		if _, ok := known[r.BackendNodeID]; !ok {
			return fmt.Errorf("core: haproxy node %q routing rule targets backend_node_id %d which has no chain edge on this node", nodeName, r.BackendNodeID)
		}
	}
	return nil
}
