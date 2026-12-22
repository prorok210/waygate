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

func nodeHealthLabel(n NodeSummary) string {
	if !n.Reachable {
		return "DOWN"
	}
	if !n.XrayUp || !n.TransitOK || n.TransitDegraded || !n.IPHealthy {
		return "DEGRADED"
	}
	return "UP"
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
