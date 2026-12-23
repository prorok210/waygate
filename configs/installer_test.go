package configs_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallAgentScriptContract(t *testing.T) {
	scriptPath := filepath.Join("..", "scripts", "install-agent.sh")
	info, err := os.Lstat(scriptPath)
	require.NoError(t, err, "stat scripts/install-agent.sh")
	require.True(t, info.Mode().IsRegular(), "scripts/install-agent.sh must be a regular file")
	assert.NotZero(t, info.Mode().Perm()&0o111, "scripts/install-agent.sh must be executable")
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm(), "scripts/install-agent.sh should be 0755")

	script := readAndValidatePOSIXScript(t, scriptPath)

	// Strict POSIX hardening and env/token handling.
	assert.Contains(t, script, "\nset -eu\numask 077\n")
	assert.Contains(t, script, `WORKDIR="$(mktemp -d)"`)
	assert.NotContains(t, script, "TMPDIR=")
	assert.Contains(t, script, "WAYGATE_JOIN_TOKEN")
	assert.Contains(t, script, "--token|--token=*)")
	assert.Contains(t, script, "SHA256SUMS")
	assert.Contains(t, script, "amd64")
	assert.Contains(t, script, "arm64")
	assert.Contains(t, script, "--proto '=https' --tlsv1.2")
	assert.Contains(t, script, "--proto '=http,https'")
	assert.Contains(t, script, `authority="${url#http://}"`)
	assert.Contains(t, script, `grep -Eq '^(127\.0\.0\.1|localhost|\[::1\])(:[0-9]+)?$'`)
	assert.Contains(t, script, `*@*`)

	// User/group nologin lookup order matching postinst.
	nologinBlock := strings.Join([]string{
		`  if [ -x /usr/sbin/nologin ]; then`,
		`    NOLOGIN="/usr/sbin/nologin"`,
		`  elif command -v nologin >/dev/null 2>&1; then`,
		`    NOLOGIN="$(command -v nologin)"`,
		`  elif [ -x /sbin/nologin ]; then`,
		`    NOLOGIN="/sbin/nologin"`,
		`  else`,
		`    NOLOGIN="/usr/sbin/nologin"`,
		`  fi`,
	}, "\n")
	assert.Contains(t, script, nologinBlock)

	// Symlink-refusing ensure_dir helper and all 11 0700 directories.
	assert.Contains(t, script, `if [ -L "$d" ]; then`)
	assert.Contains(t, script, `mkdir -p -m "$mode" "$d"`)
	assert.Contains(t, script, `if [ ! -L "$d" ]; then`)
	expectedDirs := []string{
		`ensure_dir "$config_dir" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "$data_dir" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/pki" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/cores" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/runtime" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/runtime/xray" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/runtime/singbox" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/runtime/haproxy" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/logs" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/tls-certs" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
		`ensure_dir "${data_dir}/mirrors" "${AGENT_USER}:${AGENT_GROUP}" 0700`,
	}
	for _, dirLine := range expectedDirs {
		assert.Contains(t, script, dirLine)
	}
	assert.NotContains(t, script, `${config_dir}/pki`)
	assert.Contains(t, script, `--pki-dir "${data_dir}/pki"`)
	assert.Contains(t, script, `ReadWritePaths=${data_dir}`)
	assert.Contains(t, script, `ReadOnlyPaths=${config_dir}`)

	// Non-root enrollment and fail-closed systemd activation.
	assert.Contains(t, script, `runuser -u "$AGENT_USER" -- "$@"`)
	assert.Contains(t, script, `su -s /bin/sh "$AGENT_USER" -c 'if [ "${1:-}" = "--" ]; then shift; fi; exec "$@"' sh -- "$@"`)
	assert.Contains(t, script, "systemctl daemon-reload")
	assert.Contains(t, script, "systemctl enable --now waygate-agent")
	assert.NotContains(t, script, "systemctl enable --now waygate-agent || true")

	// Zero unexpected URLs or non-RFC IP literals.
	urlRe := regexp.MustCompile(`https?://[^\s'"\\]+`)
	for _, rawURL := range urlRe.FindAllString(script, -1) {
		u := strings.TrimRight(rawURL, "),:}")
		switch {
		case strings.HasPrefix(u, "https://github.com/prorok210/waygate"):
		case strings.HasPrefix(u, "http://127.0.0.1"):
		case strings.HasPrefix(u, "http://localhost"):
		case strings.HasPrefix(u, "http://'[::1]'"):
		case u == "https://", u == "http://", u == "https://*", u == "http://*":
		default:
			t.Errorf("unexpected URL in install-agent.sh: %s", rawURL)
		}
	}

	ipRe := regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	for _, ip := range ipRe.FindAllString(script, -1) {
		assert.Equal(t, "127.0.0.1", ip, "only loopback 127.0.0.1 literal allowed in install-agent.sh")
	}
}

func TestInstallAgentEmbeddedSystemdUnitMatchesTemplate(t *testing.T) {
	scriptBytes, err := os.ReadFile(filepath.Join("..", "scripts", "install-agent.sh"))
	require.NoError(t, err)
	script := string(scriptBytes)

	startMarker := `cat >"$TMP_UNIT" <<EOF` + "\n"
	startIdx := strings.Index(script, startMarker)
	require.NotEqual(t, -1, startIdx, "embedded systemd unit heredoc not found")
	rest := script[startIdx+len(startMarker):]
	endIdx := strings.Index(rest, "\nEOF\n")
	require.NotEqual(t, -1, endIdx, "embedded systemd unit heredoc terminator not found")
	embedded := rest[:endIdx]

	rendered := strings.NewReplacer(
		"${config_dir}", "/etc/waygate-agent",
		"${data_dir}", "/var/lib/waygate-agent",
		`\$MAINPID`, "$MAINPID",
	).Replace(embedded)

	templateBytes, err := os.ReadFile(filepath.Join("..", "deploy", "systemd", "waygate-agent.service"))
	require.NoError(t, err)

	extractDirectives := func(s string) []string {
		var out []string
		for _, line := range strings.Split(s, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			out = append(out, trimmed)
		}
		return out
	}

	assert.Equal(
		t,
		extractDirectives(string(templateBytes)),
		extractDirectives(rendered),
		"embedded systemd unit in install-agent.sh must match deploy/systemd/waygate-agent.service directives",
	)
}

func TestGoreleaserIncludesInstallAgentScript(t *testing.T) {
	rawBytes, err := os.ReadFile(filepath.Join("..", ".goreleaser.yaml"))
	require.NoError(t, err)
	content := string(rawBytes)

	for _, section := range []string{"checksum:", "release:"} {
		t.Run(section, func(t *testing.T) {
			block := extractTopLevelYAMLBlock(content, section)
			require.NotEmpty(t, block, "missing top-level section %s in .goreleaser.yaml", section)
			assert.Contains(t, block, "extra_files:")
			assert.Contains(t, block, "- glob: ./scripts/install-agent.sh")
		})
	}
}

func extractTopLevelYAMLBlock(raw, header string) string {
	lines := strings.Split(raw, "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == header && !strings.HasPrefix(line, " ") {
			start = i
			break
		}
	}
	if start == -1 {
		return ""
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if lines[i] != "" && !strings.HasPrefix(lines[i], " ") && !strings.HasPrefix(lines[i], "#") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}
