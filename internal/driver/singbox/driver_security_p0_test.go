package singbox_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxRawModeSecurityValidationP0(t *testing.T) {
	t.Parallel()
	drv := driversingbox.NewSingboxDriver()

	valid := `{
		"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true,"certificate_path":"/etc/ssl/c.pem","key_path":"/etc/ssl/k.key"},"masquerade":{"type":"file","directory":"/var/lib/waygate-agent/masquerade/site"}}],
		"outbounds":[{"type":"direct","tag":"direct"}],
		"route":{"rule_set":[{"tag":"geo","type":"remote","url":"https://example.com/rules.srs"},{"tag":"inline-rs","type":"inline","rules":[]}]},
		"endpoints":[{"type":"wireguard","tag":"wg-ep","address":["10.250.0.1/32"]}]
	}`
	require.NoError(t, drv.ValidateWireConfig([]byte(valid)))

	badCases := []struct {
		name string
		raw  string
	}{
		{"raw hy2 masquerade etc", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"masquerade":{"type":"file","directory":"/etc"}}]}`},
		{"raw hy2 masquerade tls-certs", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"masquerade":"file:///var/lib/waygate-agent/tls-certs/example.com"}]}`},
		{"raw hy2 masquerade proxy ssrf", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"masquerade":{"type":"proxy","url":"http://169.254.169.254/latest/meta-data/"}}]}`},
		{"raw rule_set local pki", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"local","path":"/etc/waygate-agent/pki/node.key"}]}}`},
		{"raw rule_set local waygate-agent", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"local","path":"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem"}]}}`},
		{"raw rule_set remote ssrf", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"remote","url":"http://127.0.0.1:9090/rules.srs"}]}}`},
		{"raw rule_set remote userinfo", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"remote","url":"https://user:pass@example.com/rules.srs"}]}}`},
		{"raw outbound tls key_path pki", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"outbounds":[{"type":"direct","tag":"d","tls":{"certificate_path":"/etc/ssl/c.pem","key_path":"/etc/waygate-agent/pki/node.key"}}]}`},
		{"raw inbound acme data_directory forbidden", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true,"acme":{"data_directory":"/var/lib/waygate-agent/tls-certs"}}}]}`},
		{"raw endpoint bad state_directory", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"endpoints":[{"type":"tailscale","tag":"ts","state_directory":"/etc/waygate-agent"}]}`},
		{"raw endpoint xhttp transport", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"endpoints":[{"type":"wireguard","tag":"wg","transport":{"type":"xhttp"}}]}`},
		{"raw endpoint tls forbidden path", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"endpoints":[{"type":"wireguard","tag":"wg","tls":{"key_path":"/etc/shadow"}}]}`},
		{"raw endpoints not array", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"endpoints":{}}`},
		{"raw inbound masquerade case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"Masquerade":{"Type":"file","Directory":"/etc"}}]}`},
		{"raw inbound masquerade duplicate collision", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"masquerade":{"type":"file","directory":"/var/lib/waygate-agent/masquerade/site"},"MASQUERADE":{"type":"file","directory":"/etc"}}]}`},
		{"raw inbound masquerade inner key collision", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"masquerade":{"type":"file","directory":"/var/lib/waygate-agent/masquerade/site","Directory":"/etc"}}]}`},
		{"raw inbound transport case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"Transport":{"Type":"xhttp"}}]}`},
		{"raw inbound tls case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"TLS":{"enabled":true,"KEY_PATH":"/etc/shadow"}}]}`},
		{"raw inbound tls client cert forbidden", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true,"client_certificate_path":"/etc/waygate-agent/pki/ca.crt"}}]}`},
		{"raw inbound tls client key forbidden case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true,"CLIENT_KEY_PATH":"/etc/waygate-agent/pki/node.key"}}]}`},
		{"raw inbound tls path non-string", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true,"certificate_path":["/etc/ssl/c.pem"]}}]}`},
		{"raw inbound acme case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true,"ACME":{"DATA_DIRECTORY":"/var/lib/waygate-agent/tls-certs"}}}]}`},
		{"raw outbound case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"OUTBOUNDS":[{"tag":"d","tls":{"KEY_PATH":"/etc/shadow"}}]}`},
		{"raw endpoint case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"ENDPOINTS":[{"type":"tailscale","tag":"ts","STATE_DIRECTORY":"/etc/waygate-agent"}]}`},
		{"raw route rule_set case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"ROUTE":{"RULE_SET":[{"tag":"rs","TYPE":"local","PATH":"/etc/waygate-agent/pki/node.key"}]}}`},
		{"raw route rule_set url case bypass", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"remote","URL":"http://127.0.0.1:9090/rules.srs"}]}}`},
		{"raw route rule_set path non-string", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"local","path":123}]}}`},
		{"raw route rule_set url non-string", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"rule_set":[{"tag":"rs","type":"remote","url":["https://example.com/a.srs"]}]}}`},
		{"raw inbound transport type non-string", `{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true},"transport":{"type":42}}]}`},
		{"raw log output uppercase bypass", `{"LOG":{"OUTPUT":"/etc/waygate-agent/pki/node.key"},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw log duplicate collision", `{"log":{"output":"stdout"},"LOG":{"output":"/etc/shadow"},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw experimental v2ray_api listen uppercase bypass", `{"EXPERIMENTAL":{"V2RAY_API":{"LISTEN":"0.0.0.0:10085"}},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw experimental v2ray_api listen collision", `{"experimental":{"v2ray_api":{"listen":"127.0.0.1:10085","Listen":"0.0.0.0:10085"}},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw experimental clash_api external_controller uppercase bypass", `{"EXPERIMENTAL":{"CLASH_API":{"EXTERNAL_CONTROLLER":"0.0.0.0:9090"}},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw experimental clash_api external_ui uppercase bypass", `{"experimental":{"clash_api":{"external_controller":"127.0.0.1:9090","EXTERNAL_UI":"/tmp/ui"}},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw experimental cache_file path uppercase bypass", `{"EXPERIMENTAL":{"CACHE_FILE":{"PATH":"/etc/shadow"}},"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}]}`},
		{"raw experimental v2ray_api port collides with mixed-case inbound fields", `{"EXPERIMENTAL":{"V2RAY_API":{"LISTEN":"127.0.0.1:10085"}},"inbounds":[{"TYPE":"vless","TAG":"vl-in","listen":"0.0.0.0","LISTEN_PORT":10085,"tls":{"enabled":true}}]}`},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, drv.ValidateWireConfig([]byte(tc.raw)), core.ErrInvalidRawConfig)
		})
	}
}

func TestSingboxTemplateModeCaseInsensitiveExperimentalP0(t *testing.T) {
	t.Parallel()
	drv := driversingbox.NewSingboxDriver()
	priv, pub := testSingboxKeys(t)
	node := topology.NodeConfig{
		ID:                1,
		Name:              "sb-sec-tmpl",
		CoreType:          core.CoreTypeSingbox,
		ConfigMode:        core.ConfigModeTemplate,
		ConfigTemplate:    `{"EXPERIMENTAL":{"V2RAY_API":{"LISTEN":"127.0.0.1:10085","STATS":{"ENABLED":false}}}}`,
		PublicIPv4:        "198.51.100.20",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "sb.example.com",
		CoverTLSPort:      9443,
		DirectPort:        443,
		TransitPort:       8444,
		ClientTransport:   "xhttp",
		TransitTransport:  "xhttp",
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		Enabled:           true,
	}
	nc := core.NodeContextFromNode(node)
	nc.BuildTags = &proto.CoreBuildTags{Known: true, HasV2RayAPI: true, HasClashAPI: true}
	require.ErrorIs(t, drv.ValidateNode(nc), core.ErrInvalidTemplate)
}
