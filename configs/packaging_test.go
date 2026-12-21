package configs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nfpmPackageSpec struct {
	ID         string
	Scripts    map[string]string
	HasContent bool
	ContentBad []string
}

func TestGoreleaserPackagingScripts(t *testing.T) {
	rawBytes, err := os.ReadFile(filepath.Join("..", ".goreleaser.yaml"))
	require.NoError(t, err, "read .goreleaser.yaml")

	pkgs := parseGoreleaserNfpms(string(rawBytes))
	require.Contains(t, pkgs, "waygated")
	require.Contains(t, pkgs, "waygate-agent")

	expectedDirs := map[string][]string{
		"waygate-agent": {
			"ensure_dir /etc/waygate-agent waygate-agent:waygate-agent 0700",
			"ensure_dir /etc/waygate-agent/pki waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/cores waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/runtime waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/runtime/xray waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/runtime/singbox waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/runtime/haproxy waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/logs waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/tls-certs waygate-agent:waygate-agent 0700",
			"ensure_dir /var/lib/waygate-agent/mirrors waygate-agent:waygate-agent 0700",
		},
		"waygated": {
			"ensure_dir /etc/waygate root:waygate 0750",
			"ensure_dir /var/lib/waygate waygate:waygate 0700",
			"ensure_dir /var/lib/waygate/pki waygate:waygate 0700",
		},
	}

	users := map[string]string{
		"waygate-agent": "waygate-agent",
		"waygated":      "waygate",
	}
	homeDirs := map[string]string{
		"waygate-agent": "/var/lib/waygate-agent",
		"waygated":      "/var/lib/waygate",
	}
	exampleFiles := map[string]string{
		"waygate-agent": "/etc/waygate-agent/agent.example.json",
		"waygated":      "/etc/waygate/waygated.example.json",
	}

	for id, spec := range pkgs {
		t.Run(id, func(t *testing.T) {
			assert.True(t, spec.HasContent, "nfpm %s must declare contents", id)
			assert.Empty(t, spec.ContentBad, "nfpm %s contents must not set user/group in tar headers", id)

			user := users[id]
			for _, key := range []string{"postinstall", "preremove", "postremove"} {
				relPath := spec.Scripts[key]
				require.NotEmpty(t, relPath, "nfpm %s missing scripts.%s", id, key)
				script := readAndValidatePOSIXScript(t, filepath.Join("..", relPath))
				assertNoDestructiveOps(t, relPath, script)

				switch key {
				case "postinstall":
					assertPostinstContract(t, script, user, homeDirs[id], exampleFiles[id], expectedDirs[id])
				case "preremove":
					assertPrermContract(t, script, id+".service")
				case "postremove":
					assertPostrmContract(t, script)
				}
			}
		})
	}
}

func readAndValidatePOSIXScript(t *testing.T, scriptPath string) string {
	t.Helper()
	info, err := os.Lstat(scriptPath)
	require.NoErrorf(t, err, "stat %s", scriptPath)
	require.Truef(t, info.Mode().IsRegular(), "%s must be a regular file (not symlink)", scriptPath)

	raw, err := os.ReadFile(scriptPath)
	require.NoErrorf(t, err, "read %s", scriptPath)
	content := string(raw)

	assert.Truef(t, strings.HasPrefix(content, "#!/bin/sh\n"), "%s must start with #!/bin/sh", scriptPath)
	assert.Containsf(t, content, "\nset -eu\n", "%s must enable set -eu", scriptPath)
	for _, bashism := range []string{"[[ ", "local ", "source ", "pipefail"} {
		assert.NotContainsf(t, content, bashism, "%s must remain POSIX sh (found %q)", scriptPath, bashism)
	}

	shPath, lookErr := exec.LookPath("sh")
	require.NoError(t, lookErr, "sh binary must be available for syntax check")
	cmd := exec.CommandContext(t.Context(), shPath, "-n", scriptPath)
	out, shErr := cmd.CombinedOutput()
	require.NoErrorf(t, shErr, "sh -n %s failed: %s", scriptPath, string(out))

	return content
}

func assertNoDestructiveOps(t *testing.T, relPath, script string) {
	t.Helper()
	for _, forbidden := range []string{
		"rm -rf", "rm -r", "rm ", "rmdir",
		"userdel", "deluser", "groupdel", "delgroup",
		"chown -R", "chmod -R",
	} {
		assert.NotContainsf(t, script, forbidden, "%s must not contain %q", relPath, forbidden)
	}
}

func assertPostinstContract(t *testing.T, script, user, homeDir, exampleFile string, dirs []string) {
	t.Helper()
	assert.Contains(t, script, "command -v nologin")
	assert.Contains(t, script, "/usr/sbin/nologin")
	assert.Contains(t, script, "/sbin/nologin")

	assert.Contains(t, script, "getent group "+user)
	assert.Contains(t, script, "groupadd --system "+user)
	assert.Contains(t, script, "addgroup --system "+user)

	assert.Contains(t, script, "getent passwd "+user)
	assert.Contains(t, script, "useradd --system --gid "+user+" --home-dir "+homeDir+" --no-create-home --shell \"$NOLOGIN\" "+user)

	assert.Contains(t, script, "if [ -L \"$d\" ]; then")
	assert.Contains(t, script, "if [ ! -L \"$d\" ]; then")
	assert.Contains(t, script, "exit 1")

	for _, dirLine := range dirs {
		assert.Contains(t, script, dirLine)
	}

	assert.Contains(t, script, "EXAMPLE_CFG="+exampleFile)
	assert.Contains(t, script, "if [ ! -L \"$EXAMPLE_CFG\" ] && [ -f \"$EXAMPLE_CFG\" ]; then")
	assert.Contains(t, script, "chown root:"+user+" \"$EXAMPLE_CFG\"")
	assert.Contains(t, script, "chmod 0640 \"$EXAMPLE_CFG\"")

	assert.NotContains(t, script, "agent.json")
	assert.NotContains(t, script, "waygated.json")
	assert.Contains(t, script, "if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then")
	assert.Contains(t, script, "systemctl daemon-reload >/dev/null 2>&1 || true")
}

func assertPrermContract(t *testing.T, script, unitName string) {
	t.Helper()
	assert.Contains(t, script, `if [ "${1:-}" = "remove" ] || [ "${1:-}" = "0" ]; then`)
	assert.Contains(t, script, "if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then")
	assert.Contains(t, script, "systemctl stop "+unitName+" >/dev/null 2>&1 || true")
	assert.Contains(t, script, "systemctl disable "+unitName+" >/dev/null 2>&1 || true")
}

func assertPostrmContract(t *testing.T, script string) {
	t.Helper()
	assert.Contains(t, script, "if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then")
	assert.Contains(t, script, "systemctl daemon-reload >/dev/null 2>&1 || true")
}

func parseGoreleaserNfpms(raw string) map[string]*nfpmPackageSpec {
	out := make(map[string]*nfpmPackageSpec)
	inNfpms := false
	section := ""
	var current *nfpmPackageSpec

	for _, line := range strings.Split(raw, "\n") {
		if !inNfpms {
			if strings.TrimSpace(line) == "nfpms:" {
				inNfpms = true
			}
			continue
		}
		if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "#") {
			break
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 2 && strings.HasPrefix(trimmed, "- id:") {
			id := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- id:")), `"'`)
			current = &nfpmPackageSpec{ID: id, Scripts: make(map[string]string)}
			out[id] = current
			section = ""
			continue
		}
		if current == nil {
			continue
		}
		if indent == 4 {
			section = parseNfpmTopField(current, trimmed)
			continue
		}
		if indent >= 6 {
			parseNfpmNestedField(current, section, trimmed)
		}
	}
	return out
}

func parseNfpmTopField(current *nfpmPackageSpec, trimmed string) string {
	switch trimmed {
	case "contents:":
		current.HasContent = true
		return "contents"
	case "scripts:":
		return "scripts"
	default:
		return ""
	}
}

func parseNfpmNestedField(current *nfpmPackageSpec, section, trimmed string) {
	switch section {
	case "contents":
		if strings.HasPrefix(trimmed, "user:") || strings.HasPrefix(trimmed, "group:") {
			current.ContentBad = append(current.ContentBad, trimmed)
		}
	case "scripts":
		key, val, ok := strings.Cut(trimmed, ":")
		if ok {
			current.Scripts[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"'`)
		}
	}
}
