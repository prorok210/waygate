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
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/proto"
)

// agentExampleConfig mirrors cmd/waygate-agent/main.go's AgentConfig.
// TestWaygateAgentExampleConfig cross-checks every field name, type, and JSON
// tag against cmd/waygate-agent/main.go via go/ast so schema drift fails tests.
type agentExampleConfig struct {
	ListenAddr        string `json:"listen_addr"`
	Role              string `json:"role"`
	CACertPath        string `json:"ca_cert_path"`
	ServerCertPath    string `json:"server_cert_path"`
	ServerKeyPath     string `json:"server_key_path"`
	AllowedClientCN   string `json:"allowed_client_cn"`
	XrayConfigPath    string `json:"xray_config_path"`
	XrayLastGoodPath  string `json:"xray_last_good_path"`
	XrayGroupReadable bool   `json:"xray_group_readable"`
	XrayBin           string `json:"xray_bin"`
	XrayService       string `json:"xray_service"`
	XrayGRPCAddr      string `json:"xray_grpc_addr"`
	ProcRoot          string `json:"proc_root"`
	DiskPath          string `json:"disk_path"`
	ProbeDefaultURL   string `json:"probe_default_url"`
}

func TestWaygatedExampleConfig(t *testing.T) {
	cfg, err := config.LoadWithEnv("waygated.example.json", nil)
	if err != nil {
		t.Fatalf("config.LoadWithEnv(waygated.example.json) failed: %v", err)
	}

	if cfg.DataDir != "/var/lib/waygate" {
		t.Errorf("DataDir = %q, want /var/lib/waygate", cfg.DataDir)
	}
	if cfg.DBPath != filepath.Join("/var/lib/waygate", "waygate.db") {
		t.Errorf("DBPath = %q, want derived /var/lib/waygate/waygate.db", cfg.DBPath)
	}
	if cfg.MasterKeyPath != filepath.Join("/var/lib/waygate", "master.key") {
		t.Errorf("MasterKeyPath = %q, want derived /var/lib/waygate/master.key", cfg.MasterKeyPath)
	}
	if cfg.PKIDir != filepath.Join("/var/lib/waygate", "pki") {
		t.Errorf("PKIDir = %q, want derived /var/lib/waygate/pki", cfg.PKIDir)
	}
	if cfg.AdminListen != "127.0.0.1:8090" {
		t.Errorf("AdminListen = %q, want 127.0.0.1:8090", cfg.AdminListen)
	}
	if cfg.SubListen != "127.0.0.1:8091" {
		t.Errorf("SubListen = %q, want 127.0.0.1:8091", cfg.SubListen)
	}
	if cfg.SubBaseURL != "https://sub.example.com" {
		t.Errorf("SubBaseURL = %q, want https://sub.example.com", cfg.SubBaseURL)
	}
	if cfg.SubPrefix != "sub" {
		t.Errorf("SubPrefix = %q, want sub", cfg.SubPrefix)
	}
	if cfg.ProfileTitle != "Waygate" {
		t.Errorf("ProfileTitle = %q, want Waygate", cfg.ProfileTitle)
	}
	if cfg.ProfileUpdateHours != 12 {
		t.Errorf("ProfileUpdateHours = %d, want 12", cfg.ProfileUpdateHours)
	}
	if cfg.MetricsIntervalSec != 15 {
		t.Errorf("MetricsIntervalSec = %d, want 15", cfg.MetricsIntervalSec)
	}
	if cfg.MetricsRetentionDays != 14 {
		t.Errorf("MetricsRetentionDays = %d, want 14", cfg.MetricsRetentionDays)
	}
	if cfg.IPCheckIntervalSec != 60 {
		t.Errorf("IPCheckIntervalSec = %d, want 60", cfg.IPCheckIntervalSec)
	}
	if cfg.AgentTimeoutSec != 15 {
		t.Errorf("AgentTimeoutSec = %d, want 15", cfg.AgentTimeoutSec)
	}
	if cfg.ProbeURL != "https://api.ipify.org" {
		t.Errorf("ProbeURL = %q, want https://api.ipify.org", cfg.ProbeURL)
	}
	if cfg.SessionTTLHours != 24 {
		t.Errorf("SessionTTLHours = %d, want 24", cfg.SessionTTLHours)
	}
	if cfg.SecureCookies != "auto" {
		t.Errorf("SecureCookies = %q, want auto", cfg.SecureCookies)
	}
	if cfg.TrustProxyClient {
		t.Errorf("TrustProxyClient = true, want false (safe default)")
	}
	if cfg.DefaultRelayLabel != "Relay" {
		t.Errorf("DefaultRelayLabel = %q, want Relay", cfg.DefaultRelayLabel)
	}
	if cfg.DefaultExitLabel != "Exit" {
		t.Errorf("DefaultExitLabel = %q, want Exit", cfg.DefaultExitLabel)
	}
	if cfg.Telegram.Enabled {
		t.Errorf("Telegram.Enabled = true, want false")
	}
	if cfg.Telegram.BotTokenFile != "/etc/waygate/telegram.token" {
		t.Errorf("Telegram.BotTokenFile = %q, want /etc/waygate/telegram.token", cfg.Telegram.BotTokenFile)
	}
	if len(cfg.Telegram.AllowedChatIDs) != 0 {
		t.Errorf("Telegram.AllowedChatIDs = %v, want empty", cfg.Telegram.AllowedChatIDs)
	}
	if cfg.Telegram.APIBaseURL != "https://api.telegram.org" {
		t.Errorf("Telegram.APIBaseURL = %q, want https://api.telegram.org", cfg.Telegram.APIBaseURL)
	}

	// Ensure listeners stay strictly loopback by default (never public binds).
	for name, addr := range map[string]string{
		"admin_listen": cfg.AdminListen,
		"sub_listen":   cfg.SubListen,
	} {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("SplitHostPort(%s=%q): %v", name, addr, err)
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.IsLoopback() {
			t.Errorf("%s host %q must be loopback in example config", name, host)
		}
	}
}

func TestWaygateAgentExampleConfig(t *testing.T) {
	// 1. Cross-check AgentConfig schema in cmd/waygate-agent/main.go via go/ast
	// so any field rename, addition, removal, or type change immediately catches drift.
	astFields := parseStructFieldsFromSource(t, filepath.Join("..", "cmd", "waygate-agent", "main.go"), "AgentConfig")
	mirrorFields := reflectStructFields(t, reflect.TypeOf(agentExampleConfig{}))
	if !reflect.DeepEqual(astFields, mirrorFields) {
		t.Fatalf("agentExampleConfig drifted from cmd/waygate-agent/main.go AgentConfig:\n  main.go: %+v\n  mirror:  %+v", astFields, mirrorFields)
	}

	// 2. Decode waygate-agent.example.json strictly (DisallowUnknownFields).
	raw, err := os.ReadFile("waygate-agent.example.json")
	if err != nil {
		t.Fatalf("read waygate-agent.example.json: %v", err)
	}

	var cfg agentExampleConfig
	if err := proto.DecodeStrict(bytes.NewReader(raw), &cfg, 256<<10); err != nil {
		t.Fatalf("proto.DecodeStrict(waygate-agent.example.json) failed: %v", err)
	}

	// 3. Verify every AgentConfig JSON key is explicitly documented in the example.
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		t.Fatalf("json.Unmarshal raw map: %v", err)
	}
	for _, f := range astFields {
		if _, ok := rawMap[f.JSONTag]; !ok {
			t.Errorf("waygate-agent.example.json is missing AgentConfig field %q", f.JSONTag)
		}
	}
	if len(rawMap) != len(astFields) {
		t.Errorf("waygate-agent.example.json has %d keys, AgentConfig defines %d fields", len(rawMap), len(astFields))
	}

	// 4. Validate addresses, URL, runner tokens, and role fail-closed.
	if err := agent.ValidateListenAddr(cfg.ListenAddr); err != nil {
		t.Errorf("agent.ValidateListenAddr(%q) failed: %v", cfg.ListenAddr, err)
	}
	listenHost, _, err := net.SplitHostPort(cfg.ListenAddr)
	if err != nil {
		t.Fatalf("SplitHostPort(listen_addr=%q): %v", cfg.ListenAddr, err)
	}
	listenIP, err := netip.ParseAddr(listenHost)
	if err != nil || !listenIP.IsPrivate() {
		t.Errorf("listen_addr host %q must be RFC 1918/ULA private overlay IP", listenHost)
	}

	if err := agent.ValidateLoopbackAddr(cfg.XrayGRPCAddr); err != nil {
		t.Errorf("agent.ValidateLoopbackAddr(%q) failed: %v", cfg.XrayGRPCAddr, err)
	}
	if _, err := agent.ValidateProbeURL(cfg.ProbeDefaultURL, false); err != nil {
		t.Errorf("agent.ValidateProbeURL(%q) failed: %v", cfg.ProbeDefaultURL, err)
	}
	if _, err := agent.NewExecXrayRunner(agent.ExecXrayRunnerConfig{
		XrayBin:     cfg.XrayBin,
		ServiceName: cfg.XrayService,
	}); err != nil {
		t.Errorf("agent.NewExecXrayRunner failed: %v", err)
	}

	if cfg.Role != "exit" && cfg.Role != "relay" {
		t.Errorf("Role = %q, want exit or relay", cfg.Role)
	}
	if !cfg.XrayGroupReadable {
		t.Errorf("XrayGroupReadable = false, want true to match waygate-agent.service Group=xray separation")
	}
	for name, val := range map[string]string{
		"ca_cert_path":        cfg.CACertPath,
		"server_cert_path":    cfg.ServerCertPath,
		"server_key_path":     cfg.ServerKeyPath,
		"allowed_client_cn":   cfg.AllowedClientCN,
		"xray_config_path":    cfg.XrayConfigPath,
		"xray_last_good_path": cfg.XrayLastGoodPath,
		"proc_root":           cfg.ProcRoot,
		"disk_path":           cfg.DiskPath,
	} {
		if strings.TrimSpace(val) == "" {
			t.Errorf("%s must be non-empty in waygate-agent.example.json", name)
		}
	}
}

func TestSystemdUnitTemplates(t *testing.T) {
	waygatedCfg, err := config.LoadWithEnv("waygated.example.json", nil)
	if err != nil {
		t.Fatalf("load waygated.example.json: %v", err)
	}

	agentRaw, err := os.ReadFile("waygate-agent.example.json")
	if err != nil {
		t.Fatalf("read waygate-agent.example.json: %v", err)
	}
	var agentCfg agentExampleConfig
	if err := proto.DecodeStrict(bytes.NewReader(agentRaw), &agentCfg, 256<<10); err != nil {
		t.Fatalf("decode waygate-agent.example.json: %v", err)
	}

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
			},
		},
		{
			name:          "waygate-agent.service",
			unitPath:      filepath.Join("..", "deploy", "systemd", "waygate-agent.service"),
			wantUser:      "waygate-agent",
			wantGroup:     "xray",
			wantExecStart: "/usr/local/bin/waygate-agent serve --config /etc/waygate-agent/agent.json",
			wantMemoryMax: "128M",
			wantRWPaths:   []string{"/etc/xray", "/var/lib/waygate-agent"},
			wantROPaths:   []string{"/etc/waygate-agent"},
			mustContainDirs: []string{
				path.Dir(agentCfg.XrayConfigPath),
				path.Dir(agentCfg.XrayLastGoodPath),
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
				if _, ok := unit[sec]; !ok {
					t.Fatalf("missing [%s] section", sec)
				}
			}

			if strings.TrimSpace(unit["Unit"]["Description"]) == "" {
				t.Errorf("[Unit] Description must be non-empty")
			}
			if strings.TrimSpace(unit["Unit"]["Documentation"]) == "" {
				t.Errorf("[Unit] Documentation must be non-empty")
			}
			if got := unit["Unit"]["After"]; got != "network-online.target" {
				t.Errorf("[Unit] After = %q, want network-online.target", got)
			}
			if got := unit["Unit"]["Wants"]; got != "network-online.target" {
				t.Errorf("[Unit] Wants = %q, want network-online.target", got)
			}
			if got := unit["Install"]["WantedBy"]; got != "multi-user.target" {
				t.Errorf("[Install] WantedBy = %q, want multi-user.target", got)
			}

			svc := unit["Service"]
			for k, want := range commonHardening {
				got, ok := svc[k]
				if !ok {
					t.Errorf("[Service] missing mandatory directive %s", k)
					continue
				}
				if got != want {
					t.Errorf("[Service] %s = %q, want %q", k, got, want)
				}
			}

			if got := svc["User"]; got != tc.wantUser || got == "root" || got == "0" {
				t.Errorf("[Service] User = %q, want %q (non-root)", got, tc.wantUser)
			}
			if got := svc["Group"]; got != tc.wantGroup {
				t.Errorf("[Service] Group = %q, want %q", got, tc.wantGroup)
			}
			if got := svc["ExecStart"]; got != tc.wantExecStart {
				t.Errorf("[Service] ExecStart = %q, want %q", got, tc.wantExecStart)
			}
			if got := svc["MemoryMax"]; got != tc.wantMemoryMax {
				t.Errorf("[Service] MemoryMax = %q, want %q", got, tc.wantMemoryMax)
			}

			rwPaths := strings.Fields(svc["ReadWritePaths"])
			if !slices.Equal(rwPaths, tc.wantRWPaths) {
				t.Errorf("[Service] ReadWritePaths = %v, want %v", rwPaths, tc.wantRWPaths)
			}
			roPaths := strings.Fields(svc["ReadOnlyPaths"])
			if !slices.Equal(roPaths, tc.wantROPaths) {
				t.Errorf("[Service] ReadOnlyPaths = %v, want %v", roPaths, tc.wantROPaths)
			}

			for _, p := range tc.mustContainDirs {
				if !pathCoveredByAny(p, rwPaths) {
					t.Errorf("example config writable path %q is not covered by ReadWritePaths=%v", p, rwPaths)
				}
			}
			for _, p := range tc.mustContainRO {
				if !pathCoveredByAny(p, roPaths) {
					t.Errorf("example config read-only path %q is not covered by ReadOnlyPaths=%v", p, roPaths)
				}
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
	if err != nil {
		t.Fatalf("parse %s: %v", srcPath, err)
	}

	var out []structFieldSpec
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != structName {
			return true
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok {
			t.Fatalf("%s.%s is not a struct", srcPath, structName)
		}
		found = true
		for _, field := range st.Fields.List {
			if len(field.Names) == 0 {
				t.Fatalf("%s.%s has embedded field", srcPath, structName)
			}
			typeIdent, ok := field.Type.(*ast.Ident)
			if !ok {
				t.Fatalf("%s.%s field %v has unsupported AST type %T", srcPath, structName, field.Names, field.Type)
			}
			var jsonName string
			if field.Tag != nil {
				unquoted, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					t.Fatalf("unquote struct tag %s: %v", field.Tag.Value, err)
				}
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

	if !found {
		t.Fatalf("struct %s not found in %s", structName, srcPath)
	}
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
	if err != nil {
		t.Fatalf("read %s: %v", unitPath, err)
	}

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
			if sec == "" {
				t.Fatalf("%s:%d: empty section header", unitPath, lineNum)
			}
			if _, exists := sections[sec]; exists {
				t.Fatalf("%s:%d: duplicate section [%s]", unitPath, lineNum, sec)
			}
			sections[sec] = make(map[string]string)
			currentSection = sec
			continue
		}
		if currentSection == "" {
			t.Fatalf("%s:%d: directive %q outside of section", unitPath, lineNum, trimmed)
		}
		k, v, ok := strings.Cut(trimmed, "=")
		if !ok || strings.TrimSpace(k) == "" {
			t.Fatalf("%s:%d: malformed directive %q", unitPath, lineNum, trimmed)
		}
		key := strings.TrimSpace(k)
		if _, dup := sections[currentSection][key]; dup {
			t.Fatalf("%s:%d: duplicate directive %q in [%s]", unitPath, lineNum, key, currentSection)
		}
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
