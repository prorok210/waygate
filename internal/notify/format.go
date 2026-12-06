package notify

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
)

const (
	maxTelegramMessageRunes = 4096
	maxFieldRunes           = 128
	maxAlertMessageRunes    = 400
)

// FormatAlert formats a firing or resolved AlertEvent as safe Telegram HTML.
func FormatAlert(event metrics.AlertEvent) string {
	stateLabel := "FIRING"
	if event.State == metrics.AlertStateResolved {
		stateLabel = "RESOLVED"
	}
	sev := event.Severity
	if sev == "" {
		sev = metrics.SeverityWarning
	}
	ruleName := event.RuleName
	if ruleName == "" {
		ruleName = fmt.Sprintf("rule-%d", event.RuleID)
	}
	nodeLabel := event.NodeName
	if nodeLabel == "" && event.NodeID != nil {
		nodeLabel = fmt.Sprintf("node-%d", *event.NodeID)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<b>[%s]</b> (<code>%s</code>)\n",
		html.EscapeString(stateLabel),
		escapeField(sev, 32),
	)
	fmt.Fprintf(&b, "<b>Rule:</b> %s\n", escapeField(ruleName, maxFieldRunes))
	if nodeLabel != "" {
		if event.NodeID != nil {
			fmt.Fprintf(&b, "<b>Node:</b> %s (<code>#%d</code>)\n", escapeField(nodeLabel, maxFieldRunes), *event.NodeID)
		} else {
			fmt.Fprintf(&b, "<b>Node:</b> %s\n", escapeField(nodeLabel, maxFieldRunes))
		}
	}
	fmt.Fprintf(&b, "<b>Value:</b> <code>%s</code>\n", formatFloat(event.Value))
	if strings.TrimSpace(event.Message) != "" {
		fmt.Fprintf(&b, "<b>Detail:</b> %s\n", escapeField(event.Message, maxAlertMessageRunes))
	}
	if !event.FiredAt.IsZero() {
		fmt.Fprintf(&b, "<b>Fired:</b> <code>%s</code>", formatUnixRFC3339(event.FiredAt.UTC().Unix()))
		if event.ResolvedAt != nil && !event.ResolvedAt.IsZero() {
			fmt.Fprintf(&b, "\n<b>Resolved:</b> <code>%s</code>", formatUnixRFC3339(event.ResolvedAt.UTC().Unix()))
		}
	} else if event.ResolvedAt != nil && !event.ResolvedAt.IsZero() {
		fmt.Fprintf(&b, "<b>Resolved:</b> <code>%s</code>", formatUnixRFC3339(event.ResolvedAt.UTC().Unix()))
	}

	return strings.TrimRight(b.String(), "\n")
}

func formatStart() string {
	return "<b>Waygate Monitoring Bot</b>\nRead-only status and alerting interface.\n\n" + formatHelpBody()
}

func formatHelp() string {
	return "<b>Available Read-Only Commands</b>\n" + formatHelpBody()
}

func formatHelpBody() string {
	return strings.Join([]string{
		"<code>/status</code> - Cluster overview",
		"<code>/nodes</code> - Node health and resources",
		"<code>/alerts</code> - Active firing alerts",
		"<code>/help</code> - Show this help message",
	}, "\n")
}

func formatUnknownCommand() string {
	return "Unknown command. Only read-only commands are supported.\nUse <code>/help</code> to list available commands."
}

func formatStatus(st ClusterStatus) string {
	var b strings.Builder
	b.WriteString("<b>Cluster Status</b>\n")
	fmt.Fprintf(&b, "Nodes online: <code>%d/%d</code>\n", st.OnlineNodes, st.TotalNodes)
	fmt.Fprintf(&b, "Xray running: <code>%d/%d</code>\n", st.XrayUpNodes, st.TotalNodes)
	fmt.Fprintf(&b, "Active users: <code>%d</code>\n", st.ActiveUsers)
	fmt.Fprintf(&b, "Active alerts: <code>%d</code>", st.ActiveAlerts)
	if st.TotalMirrors > 0 {
		fmt.Fprintf(&b, "\nMirrors active: <code>%d/%d</code>", st.ActiveMirrors, st.TotalMirrors)
		if st.DownMirrors > 0 {
			fmt.Fprintf(&b, " (<code>%d down</code>)", st.DownMirrors)
		}
		if st.ExpiringMirrors > 0 {
			fmt.Fprintf(&b, " | Certs &lt;14d: <code>%d</code>", st.ExpiringMirrors)
		}
	}
	if st.CheckedAt > 0 {
		fmt.Fprintf(&b, "\nUpdated: <code>%s</code>", formatUnixRFC3339(st.CheckedAt))
	}
	return b.String()
}

func formatNodes(nodes []NodeSummary) string {
	if len(nodes) == 0 {
		return "<b>Nodes</b>\nNo nodes configured."
	}
	var b strings.Builder
	b.WriteString("<b>Nodes</b>\n")
	const reserveFooter = 64

	for i, n := range nodes {
		status := nodeHealthLabel(n)
		name := n.Name
		if name == "" {
			name = fmt.Sprintf("node-%d", n.NodeID)
		}
		var entry strings.Builder
		if n.Role != "" {
			fmt.Fprintf(&entry, "• <b>%s</b> (<code>%s</code>) [<b>%s</b>]\n",
				escapeField(name, 64),
				escapeField(n.Role, 32),
				status,
			)
		} else {
			fmt.Fprintf(&entry, "• <b>%s</b> [<b>%s</b>]\n",
				escapeField(name, 64),
				status,
			)
		}
		fmt.Fprintf(&entry, "  CPU <code>%s%%</code> | RAM <code>%s%%</code> | Disk <code>%s%%</code> | Users <code>%d</code>\n",
			formatFloat(n.CPUPct),
			formatFloat(n.MemUsedPct),
			formatFloat(n.DiskUsedPct),
			n.ActiveUsers,
		)
		fmt.Fprintf(&entry, "  Xray: <code>%s</code> | Transit: <code>%s</code> | IP: <code>%s</code>",
			boolStatus(n.XrayUp),
			transitStatus(n.TransitOK, n.TransitDegraded),
			boolStatus(n.IPHealthy),
		)
		if n.LastSeenUnix > 0 {
			fmt.Fprintf(&entry, "\n  Seen: <code>%s</code>", formatUnixRFC3339(n.LastSeenUnix))
		}
		if i < len(nodes)-1 {
			entry.WriteString("\n")
		}

		if len([]rune(b.String()))+len([]rune(entry.String()))+reserveFooter > maxTelegramMessageRunes {
			remaining := len(nodes) - i
			fmt.Fprintf(&b, "\n<i>... and %d more node(s)</i>", remaining)
			break
		}
		b.WriteString(entry.String())
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatAlerts(alerts []metrics.AlertEvent) string {
	if len(alerts) == 0 {
		return "<b>Active Alerts</b>\nNo active alerts."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Active Alerts (%d)</b>\n", len(alerts))
	const reserveFooter = 64

	for i, ev := range alerts {
		sev := ev.Severity
		if sev == "" {
			sev = metrics.SeverityWarning
		}
		ruleName := ev.RuleName
		if ruleName == "" {
			ruleName = fmt.Sprintf("rule-%d", ev.RuleID)
		}
		nodeName := ev.NodeName
		if nodeName == "" && ev.NodeID != nil {
			nodeName = fmt.Sprintf("node-%d", *ev.NodeID)
		}

		var entry strings.Builder
		fmt.Fprintf(&entry, "• [<code>%s</code>] <b>%s</b>",
			escapeField(sev, 32),
			escapeField(ruleName, 128),
		)
		if nodeName != "" {
			fmt.Fprintf(&entry, " on <b>%s</b>", escapeField(nodeName, 64))
		}
		fmt.Fprintf(&entry, " (val=<code>%s</code>)", formatFloat(ev.Value))
		if !ev.FiredAt.IsZero() {
			fmt.Fprintf(&entry, " since <code>%s</code>", formatUnixRFC3339(ev.FiredAt.UTC().Unix()))
		}
		if strings.TrimSpace(ev.Message) != "" {
			fmt.Fprintf(&entry, "\n  %s", escapeField(ev.Message, 256))
		}
		if i < len(alerts)-1 {
			entry.WriteString("\n")
		}

		if len([]rune(b.String()))+len([]rune(entry.String()))+reserveFooter > maxTelegramMessageRunes {
			remaining := len(alerts) - i
			fmt.Fprintf(&b, "\n<i>... and %d more alert(s)</i>", remaining)
			break
		}
		b.WriteString(entry.String())
	}
	return strings.TrimRight(b.String(), "\n")
}

func escapeField(s string, maxRunes int) string {
	normalized := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	return html.EscapeString(truncateRunes(normalized, maxRunes))
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func formatFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", v)
}

func formatUnixRFC3339(ts int64) string {
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

func boolStatus(ok bool) string {
	if ok {
		return "ok"
	}
	return "fail"
}

func transitStatus(ok, degraded bool) string {
	if !ok {
		return "fail"
	}
	if degraded {
		return "degraded"
	}
	return "ok"
}

const maxTelegramCaptionRunes = 1024

func formatClusterOverview(ov ClusterOverview) string {
	var b strings.Builder
	b.WriteString("<b>Cluster Overview</b>\n")
	fmt.Fprintf(&b, "Nodes online: <code>%d/%d</code> | Xray up: <code>%d/%d</code>\n",
		ov.OnlineNodes, ov.TotalNodes, ov.XrayUpNodes, ov.TotalNodes)
	fmt.Fprintf(&b, "Users: <code>%d/%d</code> active\n", ov.ActiveUsers, ov.TotalUsers)
	fmt.Fprintf(&b, "Subscriptions: <code>%d/%d</code> active\n", ov.ActiveSubscriptions, ov.TotalSubscriptions)
	fmt.Fprintf(&b, "Chains: <code>%d/%d</code> enabled\n", ov.EnabledChains, ov.TotalChains)
	fmt.Fprintf(&b, "Active alerts: <code>%d</code>", ov.ActiveAlerts)
	if ov.CheckedAt > 0 {
		fmt.Fprintf(&b, "\nUpdated: <code>%s</code>", formatUnixRFC3339(ov.CheckedAt))
	}
	return b.String()
}

func formatNodesPage(nodes []NodeSummary, page, pageSize int) string {
	if len(nodes) == 0 {
		return "<b>Nodes</b>\nNo nodes configured."
	}
	clampedPage, start, end, totalPages := clampPage(len(nodes), page, pageSize)
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Nodes</b> (page %d/%d, total %d)\n", clampedPage+1, totalPages, len(nodes))
	for i := start; i < end; i++ {
		n := nodes[i]
		status := nodeHealthLabel(n)
		name := n.Name
		if name == "" {
			name = fmt.Sprintf("node-%d", n.NodeID)
		}
		fmt.Fprintf(&b, "• <b>%s</b> [<b>%s</b>] CPU <code>%s%%</code> RAM <code>%s%%</code>",
			escapeField(name, 48), status, formatFloat(n.CPUPct), formatFloat(n.MemUsedPct))
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func nodeHealthLabel(n NodeSummary) string {
	if !n.Reachable {
		return "DOWN"
	}
	if !n.XrayUp || !n.TransitOK || n.TransitDegraded || !n.IPHealthy {
		return "DEGRADED"
	}
	return "UP"
}

func formatNodeDetail(d NodeDetail) string {
	name := d.Summary.Name
	if name == "" {
		name = fmt.Sprintf("node-%d", d.Summary.NodeID)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Node: %s</b> [<b>%s</b>]\n", escapeField(name, 64), nodeHealthLabel(d.Summary))
	fmt.Fprintf(&b, "Enabled: <code>%t</code> | Xray: <code>%s</code> | Transit: <code>%s</code> | IP: <code>%s</code>\n",
		d.Enabled, boolStatus(d.Summary.XrayUp), transitStatus(d.Summary.TransitOK, d.Summary.TransitDegraded), boolStatus(d.Summary.IPHealthy))
	if strings.TrimSpace(d.TransitDetail) != "" {
		fmt.Fprintf(&b, "Transit detail: <code>%s</code>\n", escapeField(d.TransitDetail, 160))
	}
	fmt.Fprintf(&b, "CPU: <code>%s%%</code> | RAM: <code>%s%%</code> | Disk: <code>%s%%</code> | Load1: <code>%s</code>\n",
		formatFloat(d.Summary.CPUPct), formatFloat(d.Summary.MemUsedPct),
		formatFloat(d.Summary.DiskUsedPct), formatFloat(d.Load1))
	fmt.Fprintf(&b, "Net RX: <code>%s/s</code> | TX: <code>%s/s</code> | Users: <code>%d</code>\n",
		formatRateUint64(d.NetRxBps),
		formatRateUint64(d.NetTxBps),
		d.Summary.ActiveUsers)
	appendNodeNetworkInfo(&b, d)
	if d.LastXrayVersion != "" {
		fmt.Fprintf(&b, "\nXray version: <code>%s</code>", escapeField(d.LastXrayVersion, 32))
	}
	if d.Summary.LastSeenUnix > 0 {
		fmt.Fprintf(&b, "\nLast seen: <code>%s</code>", formatUnixRFC3339(d.Summary.LastSeenUnix))
	}
	if strings.TrimSpace(d.LastError) != "" {
		fmt.Fprintf(&b, "\nLast error: <code>%s</code>", escapeField(d.LastError, 160))
	}
	return strings.TrimRight(b.String(), "\n")
}

func appendNodeNetworkInfo(b *strings.Builder, d NodeDetail) {
	var parts []string
	if d.PublicIPv4 != "" {
		parts = append(parts, "IPv4: <code>"+escapeField(d.PublicIPv4, 48)+"</code>")
	}
	if d.PublicIPv6 != "" {
		parts = append(parts, "IPv6: <code>"+escapeField(d.PublicIPv6, 64)+"</code>")
	}
	if d.PublicDomain != "" {
		parts = append(parts, "Domain: <code>"+escapeField(d.PublicDomain, 64)+"</code>")
	}
	if d.WGIP != "" {
		parts = append(parts, "WG: <code>"+escapeField(d.WGIP, 48)+"</code>")
	}
	if len(parts) > 0 {
		b.WriteString(strings.Join(parts, " | "))
	}
}

func formatUsersPage(users []UserSummary, total, page, pageSize int) string {
	if total <= 0 {
		return "<b>Users</b>\nNo users configured."
	}
	clampedPage, _, _, totalPages := clampPage(total, page, pageSize)
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Users</b> (page %d/%d, total %d)\n", clampedPage+1, totalPages, total)
	if len(users) == 0 {
		b.WriteString("No users on this page.")
		return b.String()
	}
	for i, u := range users {
		fmt.Fprintf(&b, "• <b>%s</b> [<code>%s</code>] subs <code>%d/%d</code> (%s)",
			escapeField(u.Username, 48),
			escapeField(u.Status, 24),
			u.ActiveSubscriptionsCount,
			u.SubscriptionsCount,
			formatTrafficQuota(u.TotalTrafficUsedBytes, u.TotalTrafficLimitBytes),
		)
		if i < len(users)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func formatUserDetail(d UserDetail) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<b>User: %s</b> [<code>%s</code>]\n",
		escapeField(d.User.Username, 64), escapeField(d.User.Status, 24))
	if d.User.DisplayName != "" {
		fmt.Fprintf(&b, "Name: %s\n", escapeField(d.User.DisplayName, 64))
	}
	fmt.Fprintf(&b, "Subscriptions: <code>%d/%d</code> active\n",
		d.User.ActiveSubscriptionsCount, d.User.SubscriptionsCount)
	fmt.Fprintf(&b, "Total traffic: <code>%s</code>",
		formatTrafficQuota(d.User.TotalTrafficUsedBytes, d.User.TotalTrafficLimitBytes))
	if len(d.Subscriptions) == 0 {
		b.WriteString("\nNo subscriptions for this user.")
		return b.String()
	}
	b.WriteString("\n\n<b>Subscriptions:</b>")
	for _, s := range d.Subscriptions {
		fmt.Fprintf(&b, "\n• <b>%s</b> [<code>%s</code>] <code>%s</code>",
			escapeField(s.Name, 48),
			escapeField(s.Status, 24),
			formatTrafficQuota(s.TrafficUsedBytes, s.TrafficLimitBytes),
		)
	}
	return b.String()
}

func formatSubscriptionDetail(d SubscriptionDetail) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Subscription: %s</b>\n", escapeField(d.Summary.Name, 64))
	fmt.Fprintf(&b, "User: <b>%s</b> | Status: <code>%s</code>\n",
		escapeField(d.Summary.Username, 48), escapeField(d.Summary.Status, 24))
	fmt.Fprintf(&b, "Traffic: <code>%s</code>\n",
		formatTrafficQuota(d.Summary.TrafficUsedBytes, d.Summary.TrafficLimitBytes))
	if d.TrafficResetStrategy != "" {
		fmt.Fprintf(&b, "Reset policy: <code>%s</code>\n", escapeField(d.TrafficResetStrategy, 24))
	}
	if d.LastResetAt != nil && !d.LastResetAt.IsZero() {
		fmt.Fprintf(&b, "Last reset: <code>%s</code>\n", formatUnixRFC3339(d.LastResetAt.UTC().Unix()))
	}
	if d.Summary.ExpireAt != nil && !d.Summary.ExpireAt.IsZero() {
		fmt.Fprintf(&b, "Expires: <code>%s</code>\n", formatUnixRFC3339(d.Summary.ExpireAt.UTC().Unix()))
	}
	if len(d.Chains) > 0 {
		escaped := make([]string, 0, len(d.Chains))
		for _, ch := range d.Chains {
			escaped = append(escaped, escapeField(ch, 40))
		}
		fmt.Fprintf(&b, "Chains: <code>%s</code>\n", strings.Join(escaped, ", "))
	}
	if !d.SubBaseURLConfigured {
		b.WriteString("<i>Note: sub_base_url is unset; QR encodes relative path.</i>")
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatChainsPage(chains []ChainSummary, page, pageSize int) string {
	if len(chains) == 0 {
		return "<b>Chains</b>\nNo chains configured."
	}
	clampedPage, start, end, totalPages := clampPage(len(chains), page, pageSize)
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Chains</b> (page %d/%d, total %d)\n", clampedPage+1, totalPages, len(chains))
	for i := start; i < end; i++ {
		c := chains[i]
		state := "disabled"
		if c.Enabled {
			state = "enabled"
		}
		fmt.Fprintf(&b, "• <b>%s</b> [<code>%s</code>] port <code>%d</code> | %s (%d hop)",
			escapeField(c.Name, 48), state, c.EntryPort, escapeField(c.EgressMode, 24), c.HopCount)
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func formatChainDetail(d ChainDetail) string {
	state := "disabled"
	if d.Summary.Enabled {
		state = "enabled"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<b>Chain: %s</b> [<code>%s</code>]\n", escapeField(d.Summary.Name, 64), state)
	if d.Summary.Label != "" {
		fmt.Fprintf(&b, "Label: %s\n", escapeField(d.Summary.Label, 64))
	}
	fmt.Fprintf(&b, "Entry port: <code>%d</code> | Egress: <code>%s</code>\n",
		d.Summary.EntryPort, escapeField(d.Summary.EgressMode, 24))
	if d.GatewayName != "" {
		probe := "unknown"
		if d.GatewayProbeOK != nil {
			probe = boolStatus(*d.GatewayProbeOK)
		}
		fmt.Fprintf(&b, "Gateway: <b>%s</b> (<code>%s</code>, probe=<code>%s</code>)\n",
			escapeField(d.GatewayName, 48), escapeField(d.GatewayProtocol, 24), probe)
	}
	b.WriteString("<b>Hops:</b>")
	for _, h := range d.Hops {
		if h.Kind == "gateway" {
			name := h.GatewayName
			if name == "" {
				if h.GatewayID != nil {
					name = fmt.Sprintf("gateway-%d", *h.GatewayID)
				} else {
					name = "gateway"
				}
			}
			fmt.Fprintf(&b, "\n%d. [gw] <b>%s</b> (<code>%s</code>)",
				h.HopOrder+1, escapeField(name, 48), escapeField(h.TransitFamily, 16))
			continue
		}
		name := h.NodeName
		if name == "" {
			if h.NodeID != nil {
				name = fmt.Sprintf("node-%d", *h.NodeID)
			} else {
				name = "node"
			}
		}
		fmt.Fprintf(&b, "\n%d. <b>%s</b> (<code>%s</code>)",
			h.HopOrder+1, escapeField(name, 48), escapeField(h.TransitFamily, 16))
	}
	return b.String()
}

func formatAlertsMenu(alerts []metrics.AlertEvent, alertsAvailable bool, overviewActiveAlerts int, rules []metrics.AlertRule, now time.Time, page, pageSize int) string {
	var b strings.Builder
	switch {
	case !alertsAvailable && overviewActiveAlerts > 0:
		fmt.Fprintf(&b, "<b>Active Alerts (%d)</b>\nAlert details are currently unavailable.", overviewActiveAlerts)
	case !alertsAvailable:
		b.WriteString("<b>Active Alerts</b>\nActive alert details are currently unavailable.")
	case len(alerts) == 0:
		b.WriteString("<b>Active Alerts</b>\nNo active firing alerts.")
	default:
		b.WriteString(formatAlerts(alerts))
	}
	if len(rules) == 0 {
		return fitMessageHTML(b.String(), maxTelegramMessageRunes)
	}
	clampedPage, start, end, totalPages := clampPage(len(rules), page, pageSize)
	fmt.Fprintf(&b, "\n\n<b>Alert Rules</b> (page %d/%d)\n", clampedPage+1, totalPages)
	for i := start; i < end; i++ {
		r := rules[i]
		muteStr := "active"
		if r.IsMuted(now) && r.MutedUntil != nil {
			muteStr = "muted until " + formatUnixRFC3339(r.MutedUntil.UTC().Unix())
		} else if !r.Enabled {
			muteStr = "disabled"
		}
		fmt.Fprintf(&b, "• <b>%s</b> [<code>%s</code>] (<code>%s</code>)",
			escapeField(r.Name, 48), escapeField(r.Severity, 16), muteStr)
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	return fitMessageHTML(b.String(), maxTelegramMessageRunes)
}

func fitMessageHTML(s string, maxRunes int) string {
	if len([]rune(s)) <= maxRunes {
		return s
	}
	lines := strings.Split(s, "\n")
	for len(lines) > 1 && len([]rune(strings.Join(lines, "\n"))) > maxRunes {
		lines = lines[:len(lines)-1]
	}
	out := strings.Join(lines, "\n")
	if len([]rune(out)) <= maxRunes {
		return out
	}
	return truncateRunes(out, maxRunes)
}

func fitCaptionHTML(s string) string {
	return fitMessageHTML(s, maxTelegramCaptionRunes)
}

func formatTrafficQuota(used, limit int64) string {
	if limit <= 0 {
		return formatRateBytes(used) + " / unlim"
	}
	return fmt.Sprintf("%s / %s", formatRateBytes(used), formatRateBytes(limit))
}

func clampPage(total, page, pageSize int) (clampedPage, start, end, totalPages int) {
	if pageSize <= 0 {
		pageSize = 5
	}
	if total < 0 {
		total = 0
	}
	totalPages = (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	start = page * pageSize
	if start > total {
		start = total
	}
	end = start + pageSize
	if end > total {
		end = total
	}
	return page, start, end, totalPages
}
