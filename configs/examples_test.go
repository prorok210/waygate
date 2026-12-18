package configs_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/proto"
)

// agentExampleConfig mirrors cmd/waygate-agent/main.go's AgentConfig.
// TestWaygateAgentExampleConfig cross-checks every field name, type, and JSON
// tag against cmd/waygate-agent/main.go via go/ast so schema drift fails tests.
type agentExampleConfig struct {
	Mode                   string `json:"mode"`
	ControlPlaneAddr       string `json:"control_plane_addr"`
	TunnelKeepaliveSec     int    `json:"tunnel_keepalive_sec"`
	ListenAddr             string `json:"listen_addr"`
	Role                   string `json:"role"`
	CoreType               string `json:"core_type"`
	StatePath              string `json:"state_path"`
	CoresDir               string `json:"cores_dir"`
	TLSCertsDir            string `json:"tls_certs_dir"`
	CACertPath             string `json:"ca_cert_path"`
	MirrorListenHost       string `json:"mirror_listen_host"`
	MirrorCacheEnabled     bool   `json:"mirror_cache_enabled"`
	MirrorCacheStaleTTLSec int    `json:"mirror_cache_stale_ttl_sec"`
	MirrorCacheMaxEntries  int    `json:"mirror_cache_max_entries"`
	MirrorCacheMaxBytes    int    `json:"mirror_cache_max_bytes"`
	ServerCertPath         string `json:"server_cert_path"`
	ServerKeyPath          string `json:"server_key_path"`
	AllowedClientCN        string `json:"allowed_client_cn"`
	XrayConfigPath         string `json:"xray_config_path"`
	XrayLastGoodPath       string `json:"xray_last_good_path"`
	XrayGroupReadable      bool   `json:"xray_group_readable"`
	XrayBin                string `json:"xray_bin"`
	XrayService            string `json:"xray_service"`
	XrayGRPCAddr           string `json:"xray_grpc_addr"`
	HAProxyBin             string `json:"haproxy_bin"`
	HAProxyConfigPath      string `json:"haproxy_config_path"`
	HAProxyServiceName     string `json:"haproxy_service_name"`
	SingboxBin             string `json:"singbox_bin"`
	SingboxConfigPath      string `json:"singbox_config_path"`
	SingboxLastGoodPath    string `json:"singbox_last_good_path"`
	SingboxGroupReadable   bool   `json:"singbox_group_readable"`
	SingboxService         string `json:"singbox_service"`
	ProcRoot               string `json:"proc_root"`
	DiskPath               string `json:"disk_path"`
	ProbeDefaultURL        string `json:"probe_default_url"`
}

func TestWaygatedExampleConfig(t *testing.T) {
	cfg, err := config.LoadWithEnv("waygated.example.json", nil)
	require.NoError(t, err, "config.LoadWithEnv(waygated.example.json)")

	assert.Equal(t, "/var/lib/waygate", cfg.DataDir)
	assert.Equal(t, "/etc/waygate/database.url", cfg.Database.URLFile)
	assert.Empty(t, cfg.Database.URL())
	assert.Equal(t, 25, cfg.Database.MaxConns)
	assert.Equal(t, 2, cfg.Database.MinConns)
	assert.Equal(t, 1800, cfg.Database.MaxConnLifetimeSec)
	assert.Equal(t, 300, cfg.Database.MaxConnIdleSec)
	assert.Equal(t, 10, cfg.Database.ConnectTimeoutSec)
	assert.True(t, cfg.Database.AutoMigrate)
	assert.Equal(t, filepath.Join("/var/lib/waygate", "master.key"), cfg.MasterKeyPath)
	assert.Equal(t, filepath.Join("/var/lib/waygate", "pki"), cfg.PKIDir)
	assert.Equal(t, "127.0.0.1:8090", cfg.AdminListen)
	assert.Equal(t, "127.0.0.1:8091", cfg.SubListen)
	assert.Equal(t, "https://sub.example.com", cfg.SubBaseURL)
	assert.Empty(t, cfg.SubMirrorURLs)
	assert.Equal(t, "sub", cfg.SubPrefix)
	assert.Equal(t, "Waygate", cfg.ProfileTitle)
	assert.Equal(t, 12, cfg.ProfileUpdateHours)
	assert.Equal(t, 15, cfg.MetricsIntervalSec)
	assert.Equal(t, 14, cfg.MetricsRetentionDays)
	assert.Equal(t, 60, cfg.IPCheckIntervalSec)
	assert.Equal(t, 15, cfg.AgentTimeoutSec)
	assert.Equal(t, "https://api.ipify.org", cfg.ProbeURL)
	assert.Equal(t, 24, cfg.SessionTTLHours)
	assert.Equal(t, "auto", cfg.SecureCookies)
	assert.False(t, cfg.TrustProxyClient, "TrustProxyClient safe default must be false")
	assert.Equal(t, config.DefaultTrustedProxies(), cfg.TrustedProxies, "TrustedProxies safe default must be loopback CIDRs")
	assert.False(t, cfg.Telegram.Enabled)
	assert.Equal(t, "/etc/waygate/telegram.token", cfg.Telegram.BotTokenFile)
	assert.Empty(t, cfg.Telegram.AllowedChatIDs)
	assert.Equal(t, "https://api.telegram.org", cfg.Telegram.APIBaseURL)
	assert.False(t, cfg.SecurityWebhook.Enabled)
	assert.Equal(t, "/etc/waygate/security-webhook.secret", cfg.SecurityWebhook.SecretFile)
	assert.Equal(t, 30, cfg.SecurityWebhook.RateLimitPerMin)
	assert.Empty(t, cfg.SecurityWebhook.Secret())

	// Ensure listeners stay strictly loopback by default (never public binds).
	for name, addr := range map[string]string{
		"admin_listen": cfg.AdminListen,
		"sub_listen":   cfg.SubListen,
	} {
		host, _, splitErr := net.SplitHostPort(addr)
		require.NoError(t, splitErr, "SplitHostPort(%s=%q)", name, addr)
		ip, parseErr := netip.ParseAddr(host)
		require.NoError(t, parseErr, "%s host %q must be a valid IP", name, host)
		assert.True(t, ip.IsLoopback(), "%s host %q must be loopback in example config", name, host)
	}
}

func TestWaygateAgentExampleConfig(t *testing.T) {
	// 1. Cross-check AgentConfig schema in cmd/waygate-agent/main.go via go/ast
	// so any field rename, addition, removal, or type change immediately catches drift.
	astFields := parseStructFieldsFromSource(t, filepath.Join("..", "cmd", "waygate-agent", "main.go"), "AgentConfig")
	mirrorFields := reflectStructFields(t, reflect.TypeOf(agentExampleConfig{}))
	require.Equal(t, astFields, mirrorFields, "agentExampleConfig drifted from cmd/waygate-agent/main.go AgentConfig")

	// 2. Decode waygate-agent.example.json strictly (DisallowUnknownFields).
	raw, err := os.ReadFile("waygate-agent.example.json")
	require.NoError(t, err, "read waygate-agent.example.json")

	var cfg agentExampleConfig
	require.NoError(t, proto.DecodeStrict(bytes.NewReader(raw), &cfg, 256<<10), "proto.DecodeStrict(waygate-agent.example.json)")

	// 3. Verify every AgentConfig JSON key is explicitly documented in the example.
	var rawMap map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &rawMap), "json.Unmarshal raw map")
	for _, f := range astFields {
		assert.Contains(t, rawMap, f.JSONTag, "waygate-agent.example.json missing AgentConfig field %q", f.JSONTag)
	}
	assert.Len(t, rawMap, len(astFields), "waygate-agent.example.json key count must match AgentConfig")

	// 4. Validate addresses, URL, runner tokens, and role fail-closed.
	require.NoError(t, agent.ValidateListenAddr(cfg.ListenAddr), "agent.ValidateListenAddr(%q)", cfg.ListenAddr)
	listenHost, _, err := net.SplitHostPort(cfg.ListenAddr)
	require.NoError(t, err, "SplitHostPort(listen_addr=%q)", cfg.ListenAddr)
	listenIP, err := netip.ParseAddr(listenHost)
	require.NoError(t, err, "parse listen_addr host %q", listenHost)
	assert.True(t, listenIP.IsPrivate(), "listen_addr host %q must be RFC 1918/ULA private overlay IP", listenHost)

	require.NoError(t, agent.ValidateLoopbackAddr(cfg.XrayGRPCAddr), "agent.ValidateLoopbackAddr(%q)", cfg.XrayGRPCAddr)
	_, err = agent.ValidateProbeURL(cfg.ProbeDefaultURL, false)
	require.NoError(t, err, "agent.ValidateProbeURL(%q)", cfg.ProbeDefaultURL)
	_, err = agent.NewExecXrayRunner(agent.ExecXrayRunnerConfig{
		XrayBin:     cfg.XrayBin,
		ServiceName: cfg.XrayService,
	})
	require.NoError(t, err, "agent.NewExecXrayRunner")
	_, err = agent.NewExecHAProxyRunner(agent.ExecHAProxyRunnerConfig{
		HAProxyBin:  cfg.HAProxyBin,
		ServiceName: cfg.HAProxyServiceName,
	})
	require.NoError(t, err, "agent.NewExecHAProxyRunner")

	assert.Equal(t, "node", cfg.Role, "Role must be node")
	assert.Equal(t, agent.CoreTypeXray, cfg.CoreType, "CoreType must default to xray in example config")
	assert.True(t, cfg.XrayGroupReadable, "XrayGroupReadable must be true to match waygate-agent.service Group=xray separation")
	assert.True(t, cfg.MirrorCacheEnabled, "MirrorCacheEnabled must default to true in example config")
	assert.Equal(t, 86400, cfg.MirrorCacheStaleTTLSec, "MirrorCacheStaleTTLSec must default to 24h")
	assert.Equal(t, agent.DefaultMirrorCacheMaxEntries, cfg.MirrorCacheMaxEntries)
	assert.Equal(t, int(agent.DefaultMirrorCacheMaxBytes), cfg.MirrorCacheMaxBytes)
	for name, val := range map[string]string{
		"state_path":           cfg.StatePath,
		"cores_dir":            cfg.CoresDir,
		"ca_cert_path":         cfg.CACertPath,
		"server_cert_path":     cfg.ServerCertPath,
		"server_key_path":      cfg.ServerKeyPath,
		"allowed_client_cn":    cfg.AllowedClientCN,
		"xray_config_path":     cfg.XrayConfigPath,
		"xray_last_good_path":  cfg.XrayLastGoodPath,
		"haproxy_bin":          cfg.HAProxyBin,
		"haproxy_config_path":  cfg.HAProxyConfigPath,
		"haproxy_service_name": cfg.HAProxyServiceName,
		"proc_root":            cfg.ProcRoot,
		"disk_path":            cfg.DiskPath,
	} {
		assert.NotEmpty(t, strings.TrimSpace(val), "%s must be non-empty in waygate-agent.example.json", name)
	}
}

func TestSystemdUnitTemplates(t *testing.T) {
	waygatedCfg, err := config.LoadWithEnv("waygated.example.json", nil)
	require.NoError(t, err, "load waygated.example.json")

	agentRaw, err := os.ReadFile("waygate-agent.example.json")
	require.NoError(t, err, "read waygate-agent.example.json")
	var agentCfg agentExampleConfig
	require.NoError(t, proto.DecodeStrict(bytes.NewReader(agentRaw), &agentCfg, 256<<10), "decode waygate-agent.example.json")

	commonHardening := map[string]string{
		"Type":                    "simple",
		"ExecReload":              "/bin/kill -HUP $MAINPID",
		"Restart":                 "on-failure",
		"RestartSec":              "5s",
		"TimeoutStopSec":          "20s",
		"LimitNOFILE":             "65536",
		"UMask":                   "0077",
		"NoNewPrivileges":         "yes",
		"ProtectSystem":           "strict",
		"ProtectHome":             "yes",
		"PrivateTmp":              "yes",
		"PrivateDevices":          "yes",
		"ProtectKernelTunables":   "yes",
		"ProtectKernelModules":    "yes",
		"ProtectControlGroups":    "yes",
		"RestrictNamespaces":      "yes",
		"RestrictRealtime":        "yes",
		"RestrictSUIDSGID":        "yes",
		"LockPersonality":         "yes",
		"MemoryDenyWriteExecute":  "yes",
		"SystemCallArchitectures": "native",
	}

	tests := []struct {
		name             string
		unitPath         string
		wantAfter        string
		wantUser         string
		wantGroup        string
		wantExecStart    string
		wantMemoryMax    string
		wantCapabilities string
		wantRWPaths      []string
		wantROPaths      []string
		mustContainDirs  []string // paths from example config that must fall under ReadWritePaths
		mustContainRO    []string // paths from example config that must fall under ReadOnlyPaths
	}{
		{
			name:             "waygated.service",
			unitPath:         filepath.Join("..", "deploy", "systemd", "waygated.service"),
			wantAfter:        "network-online.target postgresql.service",
			wantUser:         "waygate",
			wantGroup:        "waygate",
			wantExecStart:    "/usr/local/bin/waygated serve --config /etc/waygate/waygated.json",
			wantMemoryMax:    "256M",
			wantCapabilities: "",
			wantRWPaths:      []string{"/var/lib/waygate"},
			wantROPaths:      []string{"/etc/waygate"},
			mustContainDirs: []string{
				waygatedCfg.DataDir,
			},
			mustContainRO: []string{
				"/etc/waygate/waygated.json",
				waygatedCfg.Database.URLFile,
				waygatedCfg.Telegram.BotTokenFile,
				waygatedCfg.SecurityWebhook.SecretFile,
			},
		},
		{
			name:             "waygate-agent.service",
			unitPath:         filepath.Join("..", "deploy", "systemd", "waygate-agent.service"),
			wantAfter:        "network-online.target",
			wantUser:         "waygate-agent",
			wantGroup:        "xray",
			wantExecStart:    "/usr/local/bin/waygate-agent serve --config /etc/waygate-agent/agent.json",
			wantMemoryMax:    "256M",
			wantCapabilities: "",
			wantRWPaths:      []string{"/etc/xray", "/var/lib/waygate-agent"},
			wantROPaths:      []string{"/etc/waygate-agent"},
			mustContainDirs: []string{
				path.Dir(agentCfg.XrayConfigPath),
				path.Dir(agentCfg.XrayLastGoodPath),
				path.Dir(agentCfg.StatePath),
				agentCfg.CoresDir,
			},
			mustContainRO: []string{
				"/etc/waygate-agent/agent.json",
				agentCfg.CACertPath,
				agentCfg.ServerCertPath,
				agentCfg.ServerKeyPath,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unit := parseSystemdUnit(t, tc.unitPath)

			for _, sec := range []string{"Unit", "Service", "Install"} {
				require.Contains(t, unit, sec, "missing [%s] section", sec)
			}

			assert.NotEmpty(t, strings.TrimSpace(unit["Unit"]["Description"]), "[Unit] Description must be non-empty")
			assert.NotEmpty(t, strings.TrimSpace(unit["Unit"]["Documentation"]), "[Unit] Documentation must be non-empty")
			assert.Equal(t, tc.wantAfter, unit["Unit"]["After"], "[Unit] After")
			assert.Equal(t, "network-online.target", unit["Unit"]["Wants"], "[Unit] Wants")
			assert.Equal(t, "multi-user.target", unit["Install"]["WantedBy"], "[Install] WantedBy")

			svc := unit["Service"]
			for k, want := range commonHardening {
				if assert.Contains(t, svc, k, "[Service] missing mandatory directive %s", k) {
					assert.Equal(t, want, svc[k], "[Service] %s", k)
				}
			}
			for _, capKey := range []string{"CapabilityBoundingSet", "AmbientCapabilities"} {
				if assert.Contains(t, svc, capKey, "[Service] missing mandatory directive %s", capKey) {
					assert.Equal(t, tc.wantCapabilities, svc[capKey], "[Service] %s", capKey)
				}
			}

			gotUser := svc["User"]
			assert.Equal(t, tc.wantUser, gotUser, "[Service] User")
			assert.NotEqual(t, "root", gotUser, "[Service] User must not be root")
			assert.NotEqual(t, "0", gotUser, "[Service] User must not be 0")
			assert.Equal(t, tc.wantGroup, svc["Group"], "[Service] Group")
			assert.Equal(t, tc.wantExecStart, svc["ExecStart"], "[Service] ExecStart")
			assert.Equal(t, tc.wantMemoryMax, svc["MemoryMax"], "[Service] MemoryMax")

			rwPaths := strings.Fields(svc["ReadWritePaths"])
			assert.Equal(t, tc.wantRWPaths, rwPaths, "[Service] ReadWritePaths")
			roPaths := strings.Fields(svc["ReadOnlyPaths"])
			assert.Equal(t, tc.wantROPaths, roPaths, "[Service] ReadOnlyPaths")

			for _, p := range tc.mustContainDirs {
				assert.True(t, pathCoveredByAny(p, rwPaths), "example config writable path %q is not covered by ReadWritePaths=%v", p, rwPaths)
			}
			for _, p := range tc.mustContainRO {
				assert.True(t, pathCoveredByAny(p, roPaths), "example config read-only path %q is not covered by ReadOnlyPaths=%v", p, roPaths)
			}
		})
	}
}

type structFieldSpec struct {
	Name    string
	Type    string
	JSONTag string
}

func parseStructFieldsFromSource(t *testing.T, srcPath, structName string) []structFieldSpec {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, srcPath, nil, 0)
	require.NoError(t, err, "parse %s", srcPath)

	var out []structFieldSpec
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != structName {
			return true
		}
		st, ok := ts.Type.(*ast.StructType)
		require.True(t, ok, "%s.%s is not a struct", srcPath, structName)
		found = true
		for _, field := range st.Fields.List {
			require.NotEmpty(t, field.Names, "%s.%s has embedded field", srcPath, structName)
			typeIdent, ok := field.Type.(*ast.Ident)
			require.True(t, ok, "%s.%s field %v has unsupported AST type %T", srcPath, structName, field.Names, field.Type)
			var jsonName string
			if field.Tag != nil {
				unquoted, unquoteErr := strconv.Unquote(field.Tag.Value)
				require.NoError(t, unquoteErr, "unquote struct tag %s", field.Tag.Value)
				tag := reflect.StructTag(unquoted).Get("json")
				jsonName = strings.Split(tag, ",")[0]
			}
			for _, ident := range field.Names {
				out = append(out, structFieldSpec{
					Name:    ident.Name,
					Type:    typeIdent.Name,
					JSONTag: jsonName,
				})
			}
		}
		return false
	})

	require.True(t, found, "struct %s not found in %s", structName, srcPath)
	return out
}

func reflectStructFields(t *testing.T, typ reflect.Type) []structFieldSpec {
	t.Helper()
	out := make([]structFieldSpec, 0, typ.NumField())
	for i := range typ.NumField() {
		f := typ.Field(i)
		tag := strings.Split(f.Tag.Get("json"), ",")[0]
		out = append(out, structFieldSpec{
			Name:    f.Name,
			Type:    f.Type.Name(),
			JSONTag: tag,
		})
	}
	return out
}

func parseSystemdUnit(t *testing.T, unitPath string) map[string]map[string]string {
	t.Helper()

	raw, err := os.ReadFile(unitPath)
	require.NoError(t, err, "read %s", unitPath)
	return parseSystemdUnitContent(t, unitPath, string(raw))
}

func parseSystemdUnitContent(t *testing.T, sourceName, content string) map[string]map[string]string {
	t.Helper()

	sections := make(map[string]map[string]string)
	currentSection := ""
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sec := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			require.NotEmpty(t, sec, "%s:%d: empty section header", sourceName, lineNum)
			require.NotContains(t, sections, sec, "%s:%d: duplicate section [%s]", sourceName, lineNum, sec)
			sections[sec] = make(map[string]string)
			currentSection = sec
			continue
		}
		require.NotEmpty(t, currentSection, "%s:%d: directive %q outside of section", sourceName, lineNum, trimmed)
		k, v, ok := strings.Cut(trimmed, "=")
		require.True(t, ok && strings.TrimSpace(k) != "", "%s:%d: malformed directive %q", sourceName, lineNum, trimmed)
		key := strings.TrimSpace(k)
		require.NotContains(t, sections[currentSection], key, "%s:%d: duplicate directive %q in [%s]", sourceName, lineNum, key, currentSection)
		sections[currentSection][key] = strings.TrimSpace(v)
	}
	return sections
}

type cloudInitWriteFile struct {
	Path        string
	Owner       string
	Permissions string
	Content     string
}

func TestCloudInitTemplate(t *testing.T) {
	tmplPath := filepath.Join("..", "deploy", "cloud-init", "waygate-agent.yaml")
	rawBytes, err := os.ReadFile(tmplPath)
	require.NoError(t, err, "read %s", tmplPath)
	raw := string(rawBytes)

	lines := strings.Split(raw, "\n")
	require.NotEmpty(t, lines)
	assert.Equal(t, "#cloud-config", lines[0], "cloud-init template must start with #cloud-config")

	// 1. No secrets, no real domains/IPs — placeholders and example.com/github.com only.
	assert.Contains(t, raw, "tls://tunnel.example.com:9443")
	assert.Contains(t, raw, "REPLACE_WITH_JOIN_TOKEN")
	assert.Contains(t, raw, "REPLACE_WITH_64_HEX_CA_SHA256")
	assert.NotContains(t, raw, "wgj_", "cloud-init template must not embed real-looking join tokens")

	urlRe := regexp.MustCompile(`(?:https?|tls|wss)://[A-Za-z0-9._:/-]+`)
	for _, u := range urlRe.FindAllString(raw, -1) {
		assert.Truef(
			t,
			strings.HasPrefix(u, "https://github.com/prorok210/waygate") || strings.Contains(u, "example.com"),
			"unexpected URL %q in cloud-init template",
			u,
		)
	}
	ipv4Re := regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	for _, ipStr := range ipv4Re.FindAllString(raw, -1) {
		addr, parseErr := netip.ParseAddr(ipStr)
		if parseErr != nil {
			continue
		}
		allowed := addr.IsLoopback() || addr.IsPrivate() ||
			netip.MustParsePrefix("192.0.2.0/24").Contains(addr) ||
			netip.MustParsePrefix("198.51.100.0/24").Contains(addr) ||
			netip.MustParsePrefix("203.0.113.0/24").Contains(addr)
		assert.Truef(t, allowed, "disallowed non-RFC5737/non-private IPv4 %q in cloud-init template", ipStr)
	}

	// 2. Verify write_files entries and zero drift with deploy/systemd/waygate-agent.service.
	files := parseCloudInitWriteFiles(t, raw)
	require.Contains(t, files, "/etc/systemd/system/waygate-agent.service")
	require.Contains(t, files, "/etc/systemd/system/xray.service")
	require.Contains(t, files, "/etc/polkit-1/rules.d/50-waygate-agent.rules")

	for p, f := range files {
		assert.Equalf(t, "root:root", f.Owner, "write_files[%s] owner", p)
		assert.Equalf(t, "0644", f.Permissions, "write_files[%s] permissions", p)
	}

	canonicalUnit := parseSystemdUnit(t, filepath.Join("..", "deploy", "systemd", "waygate-agent.service"))
	embeddedUnit := parseSystemdUnitContent(t, "cloud-init:waygate-agent.service", files["/etc/systemd/system/waygate-agent.service"].Content)
	assert.Equal(t, canonicalUnit, embeddedUnit, "cloud-init waygate-agent.service drifted from deploy/systemd/waygate-agent.service")

	xrayUnit := parseSystemdUnitContent(t, "cloud-init:xray.service", files["/etc/systemd/system/xray.service"].Content)
	assert.Equal(t, "xray", xrayUnit["Service"]["User"])
	assert.Equal(t, "xray", xrayUnit["Service"]["Group"])
	assert.Equal(t, "/var/lib/waygate-agent/cores/xray/current run -c /etc/xray/config.json", xrayUnit["Service"]["ExecStart"])
	assert.Equal(t, "yes", xrayUnit["Service"]["NoNewPrivileges"])
	assert.Equal(t, "strict", xrayUnit["Service"]["ProtectSystem"])
	assert.Equal(t, "CAP_NET_BIND_SERVICE", xrayUnit["Service"]["CapabilityBoundingSet"])
	assert.Equal(t, "CAP_NET_BIND_SERVICE", xrayUnit["Service"]["AmbientCapabilities"])

	polkit := files["/etc/polkit-1/rules.d/50-waygate-agent.rules"].Content
	assert.Contains(t, polkit, `action.id == "org.freedesktop.systemd1.manage-units"`)
	assert.Contains(t, polkit, `subject.user == "waygate-agent"`)
	assert.Contains(t, polkit, `"xray.service"`)
	assert.Contains(t, polkit, `"haproxy.service"`)
	assert.Contains(t, polkit, `"sing-box.service"`)
	for _, verb := range []string{`"start"`, `"stop"`, `"restart"`, `"reload"`} {
		assert.Contains(t, polkit, verb)
	}

	// 3. Verify packages, runcmd hardening, directory permissions, SHA256SUMS check, bash syntax, and non-root join.
	assert.Contains(t, raw, "  - ca-certificates\n")
	assert.Contains(t, raw, "  - curl\n")
	assert.Contains(t, raw, "  - sudo\n")

	runcmd := extractCloudInitRunCmdScript(t, raw)
	assert.Contains(t, runcmd, "groupadd --system xray")
	assert.Contains(t, runcmd, "groupadd --system waygate-agent")
	assert.Contains(t, runcmd, "useradd --system --gid xray")
	assert.Contains(t, runcmd, "useradd --system --gid waygate-agent")
	assert.Contains(t, runcmd, "install -d -m 0700 -o waygate-agent -g waygate-agent /etc/waygate-agent")
	assert.Contains(t, runcmd, "install -d -m 0750 -o waygate-agent -g xray /var/lib/waygate-agent /etc/xray")
	assert.Contains(t, runcmd, "amd64")
	assert.Contains(t, runcmd, "arm64")
	assert.Contains(t, runcmd, "WORKDIR=\"$(mktemp -d)\"")
	assert.NotContains(t, runcmd, "TMPDIR=", "cloud-init runcmd must not clobber POSIX TMPDIR")
	assert.Contains(t, runcmd, "SHA256SUMS")
	assert.Contains(t, runcmd, "sha256sum -c")
	assert.Contains(t, runcmd, "sudo -u waygate-agent env WAYGATE_JOIN_TOKEN=")
	assert.Contains(t, runcmd, "/usr/local/bin/waygate-agent join")
	assert.Contains(t, runcmd, "--config-dir /etc/waygate-agent")
	assert.Contains(t, runcmd, "--data-dir /var/lib/waygate-agent")
	assert.NotContains(t, runcmd, "--token ", "cloud-init must pass join token via WAYGATE_JOIN_TOKEN env, never --token CLI arg")
	assert.NotContains(t, runcmd, "--token=", "cloud-init must pass join token via WAYGATE_JOIN_TOKEN env, never --token CLI arg")
	assert.Contains(t, runcmd, "systemctl enable --now waygate-agent")

	if bashPath, lookErr := exec.LookPath("bash"); lookErr == nil {
		cmd := exec.CommandContext(t.Context(), bashPath, "-n")
		cmd.Stdin = strings.NewReader(runcmd)
		out, bashErr := cmd.CombinedOutput()
		require.NoErrorf(t, bashErr, "cloud-init runcmd bash -n failed: %s", string(out))
	}
}

func parseCloudInitWriteFiles(t *testing.T, raw string) map[string]cloudInitWriteFile {
	t.Helper()
	out := make(map[string]cloudInitWriteFile)
	lines := strings.Split(raw, "\n")

	inWriteFiles := false
	var current *cloudInitWriteFile
	inContent := false
	contentIndent := 0
	var contentLines []string

	flush := func() {
		if current != nil {
			current.Content = strings.Join(contentLines, "\n")
			out[current.Path] = *current
			current = nil
			inContent = false
			contentLines = nil
		}
	}

	for _, line := range lines {
		if !inWriteFiles {
			if strings.TrimSpace(line) == "write_files:" {
				inWriteFiles = true
			}
			continue
		}
		if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "#") {
			flush()
			break
		}
		if inContent {
			if line == "" {
				contentLines = append(contentLines, "")
				continue
			}
			indent := len(line) - len(strings.TrimLeft(line, " "))
			if indent >= contentIndent {
				contentLines = append(contentLines, line[contentIndent:])
				continue
			}
			inContent = false
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if after, ok := strings.CutPrefix(trimmed, "- path:"); ok {
			flush()
			current = &cloudInitWriteFile{Path: strings.Trim(strings.TrimSpace(after), `"'`)}
			continue
		}
		if current == nil {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "owner:"):
			current.Owner = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "owner:")), `"'`)
		case strings.HasPrefix(trimmed, "permissions:"):
			current.Permissions = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "permissions:")), `"'`)
		case trimmed == "content: |":
			inContent = true
			contentIndent = len(line) - len(strings.TrimLeft(line, " ")) + 2
			contentLines = nil
		}
	}
	flush()
	return out
}

func extractCloudInitRunCmdScript(t *testing.T, raw string) string {
	t.Helper()
	lines := strings.Split(raw, "\n")
	inRunCmd := false
	inScript := false
	scriptIndent := 0
	var scriptLines []string

	for _, line := range lines {
		if !inRunCmd {
			if strings.TrimSpace(line) == "runcmd:" {
				inRunCmd = true
			}
			continue
		}
		if !inScript {
			if strings.TrimSpace(line) == "- |" {
				inScript = true
				scriptIndent = len(line) - len(strings.TrimLeft(line, " ")) + 2
			}
			continue
		}
		if line == "" {
			scriptLines = append(scriptLines, "")
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent < scriptIndent {
			break
		}
		scriptLines = append(scriptLines, line[scriptIndent:])
	}
	require.NotEmpty(t, scriptLines, "runcmd script block not found in cloud-init template")
	return strings.Join(scriptLines, "\n")
}

func pathCoveredByAny(target string, roots []string) bool {
	cleanTarget := path.Clean(target)
	for _, r := range roots {
		cleanRoot := path.Clean(r)
		if cleanTarget == cleanRoot || strings.HasPrefix(cleanTarget, cleanRoot+"/") {
			return true
		}
	}
	return false
}
