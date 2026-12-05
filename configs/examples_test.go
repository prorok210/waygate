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
	"path"
	"path/filepath"
	"reflect"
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
	Mode               string `json:"mode"`
	ControlPlaneAddr   string `json:"control_plane_addr"`
	TunnelKeepaliveSec int    `json:"tunnel_keepalive_sec"`
	ListenAddr         string `json:"listen_addr"`
	Role               string `json:"role"`
	CoreType           string `json:"core_type"`
	StatePath          string `json:"state_path"`
	CoresDir           string `json:"cores_dir"`
	CACertPath         string `json:"ca_cert_path"`
	ServerCertPath     string `json:"server_cert_path"`
	ServerKeyPath      string `json:"server_key_path"`
	AllowedClientCN    string `json:"allowed_client_cn"`
	XrayConfigPath     string `json:"xray_config_path"`
	XrayLastGoodPath   string `json:"xray_last_good_path"`
	XrayGroupReadable  bool   `json:"xray_group_readable"`
	XrayBin            string `json:"xray_bin"`
	XrayService        string `json:"xray_service"`
	XrayGRPCAddr       string `json:"xray_grpc_addr"`
	HAProxyBin         string `json:"haproxy_bin"`
	HAProxyConfigPath  string `json:"haproxy_config_path"`
	HAProxyServiceName string `json:"haproxy_service_name"`
	ProcRoot           string `json:"proc_root"`
	DiskPath           string `json:"disk_path"`
	ProbeDefaultURL    string `json:"probe_default_url"`
}

func TestWaygatedExampleConfig(t *testing.T) {
	cfg, err := config.LoadWithEnv("waygated.example.json", nil)
	require.NoError(t, err, "config.LoadWithEnv(waygated.example.json)")

	assert.Equal(t, "/var/lib/waygate", cfg.DataDir)
	assert.Equal(t, filepath.Join("/var/lib/waygate", "waygate.db"), cfg.DBPath)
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
		"CapabilityBoundingSet":   "",
		"AmbientCapabilities":     "",
	}

	tests := []struct {
		name            string
		unitPath        string
		wantUser        string
		wantGroup       string
		wantExecStart   string
		wantMemoryMax   string
		wantRWPaths     []string
		wantROPaths     []string
		mustContainDirs []string // paths from example config that must fall under ReadWritePaths
		mustContainRO   []string // paths from example config that must fall under ReadOnlyPaths
	}{
		{
			name:          "waygated.service",
			unitPath:      filepath.Join("..", "deploy", "systemd", "waygated.service"),
			wantUser:      "waygate",
			wantGroup:     "waygate",
			wantExecStart: "/usr/local/bin/waygated serve --config /etc/waygate/waygated.json",
			wantMemoryMax: "256M",
			wantRWPaths:   []string{"/var/lib/waygate"},
			wantROPaths:   []string{"/etc/waygate"},
			mustContainDirs: []string{
				waygatedCfg.DataDir,
			},
			mustContainRO: []string{
				"/etc/waygate/waygated.json",
				waygatedCfg.Telegram.BotTokenFile,
				waygatedCfg.SecurityWebhook.SecretFile,
			},
		},
		{
			name:          "waygate-agent.service",
			unitPath:      filepath.Join("..", "deploy", "systemd", "waygate-agent.service"),
			wantUser:      "waygate-agent",
			wantGroup:     "xray",
			wantExecStart: "/usr/local/bin/waygate-agent serve --config /etc/waygate-agent/agent.json",
			wantMemoryMax: "256M",
			wantRWPaths:   []string{"/etc/xray", "/var/lib/waygate-agent"},
			wantROPaths:   []string{"/etc/waygate-agent"},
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
			assert.Equal(t, "network-online.target", unit["Unit"]["After"], "[Unit] After")
			assert.Equal(t, "network-online.target", unit["Unit"]["Wants"], "[Unit] Wants")
			assert.Equal(t, "multi-user.target", unit["Install"]["WantedBy"], "[Install] WantedBy")

			svc := unit["Service"]
			for k, want := range commonHardening {
				if assert.Contains(t, svc, k, "[Service] missing mandatory directive %s", k) {
					assert.Equal(t, want, svc[k], "[Service] %s", k)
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

	sections := make(map[string]map[string]string)
	currentSection := ""
	lines := strings.Split(string(raw), "\n")
	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sec := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			require.NotEmpty(t, sec, "%s:%d: empty section header", unitPath, lineNum)
			require.NotContains(t, sections, sec, "%s:%d: duplicate section [%s]", unitPath, lineNum, sec)
			sections[sec] = make(map[string]string)
			currentSection = sec
			continue
		}
		require.NotEmpty(t, currentSection, "%s:%d: directive %q outside of section", unitPath, lineNum, trimmed)
		k, v, ok := strings.Cut(trimmed, "=")
		require.True(t, ok && strings.TrimSpace(k) != "", "%s:%d: malformed directive %q", unitPath, lineNum, trimmed)
		key := strings.TrimSpace(k)
		require.NotContains(t, sections[currentSection], key, "%s:%d: duplicate directive %q in [%s]", unitPath, lineNum, key, currentSection)
		sections[currentSection][key] = strings.TrimSpace(v)
	}
	return sections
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
