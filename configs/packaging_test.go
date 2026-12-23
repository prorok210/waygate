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

const sharedPostremoveScript = "deploy/packaging/systemd-reload.postrm"

type nfpmPackageSpec struct {
	Scripts                   map[string]string
	HasContent                bool
	ForbiddenOwnershipEntries []string
}

type expectedPackageContract struct {
	id           string
	user         string
	homeDir      string
	tmpfilesPath string
	tmpfilesSpec []string
	subDirs      []string
	killAllOnRm  bool
}

func TestGoreleaserPackagingScripts(t *testing.T) {
	rawBytes, err := os.ReadFile(filepath.Join("..", ".goreleaser.yaml"))
	require.NoError(t, err, "read .goreleaser.yaml")

	pkgs := parseGoreleaserNfpms(string(rawBytes))

	contracts := []expectedPackageContract{
		{
			id:           "waygate-agent",
			user:         "waygate-agent",
			homeDir:      "/var/lib/waygate-agent",
			tmpfilesPath: "deploy/packaging/waygate-agent.tmpfiles.conf",
			tmpfilesSpec: []string{
				"d /etc/waygate-agent 0700 waygate-agent waygate-agent -",
				"d /var/lib/waygate-agent 0700 waygate-agent waygate-agent -",
			},
			subDirs: []string{
				"/var/lib/waygate-agent/pki",
				"/var/lib/waygate-agent/cores",
				"/var/lib/waygate-agent/runtime",
				"/var/lib/waygate-agent/runtime/xray",
				"/var/lib/waygate-agent/runtime/singbox",
				"/var/lib/waygate-agent/runtime/haproxy",
				"/var/lib/waygate-agent/logs",
				"/var/lib/waygate-agent/tls-certs",
				"/var/lib/waygate-agent/mirrors",
			},
			killAllOnRm: true,
		},
		{
			id:           "waygated",
			user:         "waygate",
			homeDir:      "/var/lib/waygate",
			tmpfilesPath: "deploy/packaging/waygated.tmpfiles.conf",
			tmpfilesSpec: []string{
				"d /etc/waygate 0750 root waygate -",
				"d /var/lib/waygate 0700 waygate waygate -",
			},
			subDirs: []string{
				"/var/lib/waygate/pki",
			},
		},
	}

	require.Len(t, pkgs, len(contracts), "unexpected number of nfpm package entries")

	for _, contract := range contracts {
		t.Run(contract.id, func(t *testing.T) {
			spec, ok := pkgs[contract.id]
			require.True(t, ok, "missing nfpm package %s", contract.id)
			assert.True(t, spec.HasContent, "nfpm %s must declare contents", contract.id)
			assert.Empty(t, spec.ForbiddenOwnershipEntries, "nfpm %s contents must not set user/group in tar headers", contract.id)
			assert.Equal(t, sharedPostremoveScript, spec.Scripts["postremove"], "nfpm %s must use shared postremove script", contract.id)

			tmpfilesRaw, err := os.ReadFile(filepath.Join("..", contract.tmpfilesPath))
			require.NoErrorf(t, err, "read %s", contract.tmpfilesPath)
			for _, line := range contract.tmpfilesSpec {
				assert.Contains(t, string(tmpfilesRaw), line)
			}

			for _, key := range []string{"postinstall", "preremove", "postremove"} {
				relPath := spec.Scripts[key]
				require.NotEmpty(t, relPath, "nfpm %s missing scripts.%s", contract.id, key)
				script := readAndValidatePOSIXScript(t, filepath.Join("..", relPath))
				assertNoDestructiveOps(t, relPath, script)

				switch key {
				case "postinstall":
					assertPostinstContract(t, script, contract)
				case "preremove":
					assertPrermContract(t, script, contract.id+".service", contract.killAllOnRm)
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

func assertPostinstContract(t *testing.T, script string, contract expectedPackageContract) {
	t.Helper()
	assert.Contains(t, script, "\nset -eu\numask 077\n")

	nologinBlock := strings.Join([]string{
		`if [ -x /usr/sbin/nologin ]; then`,
		`  NOLOGIN="/usr/sbin/nologin"`,
		`elif command -v nologin >/dev/null 2>&1; then`,
		`  NOLOGIN="$(command -v nologin)"`,
		`elif [ -x /sbin/nologin ]; then`,
		`  NOLOGIN="/sbin/nologin"`,
		`else`,
		`  NOLOGIN="/usr/sbin/nologin"`,
		`fi`,
	}, "\n")
	assert.Contains(t, script, nologinBlock)

	assert.Contains(t, script, "getent group "+contract.user)
	assert.Contains(t, script, "groupadd --system "+contract.user)
	assert.Contains(t, script, "addgroup --system "+contract.user)

	assert.Contains(t, script, "getent passwd "+contract.user)
	assert.Contains(t, script, "useradd --system --gid "+contract.user+" --home-dir "+contract.homeDir+" --no-create-home --shell \"$NOLOGIN\" "+contract.user)

	// Must use systemd-tmpfiles + unprivileged runuser/su instead of root chown TOCTOU.
	assert.Contains(t, script, "systemd-tmpfiles --create")
	assert.Contains(t, script, "/usr/lib/tmpfiles.d/"+contract.id+".conf")
	assert.Contains(t, script, "runuser -u "+contract.user+" -- install -d -m 0700")
	assert.NotContains(t, script, "chown ", "postinst must never run root chown on user-controlled paths")

	for _, dirPath := range contract.subDirs {
		assert.Contains(t, script, dirPath)
	}

	assert.NotContains(t, script, "EXAMPLE_CFG")
	assert.NotContains(t, script, "example.json")
	assert.NotContains(t, script, "agent.json")
	assert.NotContains(t, script, "waygated.json")
	assert.Contains(t, script, "if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then")
	assert.Contains(t, script, "systemctl daemon-reload >/dev/null 2>&1 || true")
	assert.Contains(t, script, "systemctl try-restart "+contract.id+".service >/dev/null 2>&1 || true")
}

func assertPrermContract(t *testing.T, script, unitName string, killAllOnRm bool) {
	t.Helper()
	assert.Contains(t, script, `if [ "${1:-}" = "remove" ] || [ "${1:-}" = "0" ]; then`)
	assert.Contains(t, script, "if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then")
	assert.Contains(t, script, "systemctl stop "+unitName+" >/dev/null 2>&1 || true")
	if killAllOnRm {
		assert.Contains(t, script, "systemctl kill --kill-who=all "+unitName+" >/dev/null 2>&1 || true")
	}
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
			current = &nfpmPackageSpec{Scripts: make(map[string]string)}
			out[id] = current
			section = ""
			continue
		}
		if current == nil {
			continue
		}
		if indent == 4 {
			section = applyNfpmTopField(current, trimmed)
			continue
		}
		if indent >= 6 {
			parseNfpmNestedField(current, section, trimmed)
		}
	}
	return out
}

func applyNfpmTopField(current *nfpmPackageSpec, trimmed string) string {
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
			current.ForbiddenOwnershipEntries = append(current.ForbiddenOwnershipEntries, trimmed)
		}
	case "scripts":
		key, val, ok := strings.Cut(trimmed, ":")
		if ok {
			current.Scripts[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"'`)
		}
	}
}

func TestAgentSystemdAndCloudInitKeepConfigReadOnlyAndPKIWritable(t *testing.T) {
	t.Parallel()

	for _, relPath := range []string{
		filepath.Join("..", "deploy", "systemd", "waygate-agent.service"),
		filepath.Join("..", "deploy", "cloud-init", "waygate-agent.yaml"),
	} {
		t.Run(filepath.Base(relPath), func(t *testing.T) {
			raw, err := os.ReadFile(relPath)
			require.NoError(t, err)
			text := string(raw)
			assert.Contains(t, text, "ProtectSystem=strict")
			assert.Contains(t, text, "ReadWritePaths=/var/lib/waygate-agent")
			assert.Contains(t, text, "ReadOnlyPaths=/etc/waygate-agent")
			assert.Contains(t, text, "/var/lib/waygate-agent/pki")
			assert.NotContains(t, text, "/etc/waygate-agent/pki")
		})
	}
}
