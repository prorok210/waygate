package singbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxCoreConfigRealityValidationAndNormalization(t *testing.T) {
	t.Run("valid self_steal and normalization", func(t *testing.T) {
		cfg, err := driversingbox.ParseSingboxCoreConfig(`{
			"reality_mode": " SELF_STEAL ",
			"reality_sni": " cdn.example.com ",
			"cover_tls_port": 9443,
			"client_inbounds": [
				{
					"tag": "hy2-9443",
					"protocol": "hysteria2",
					"port": 9443,
					"tls_cert_file": "/etc/sing-box/c.pem",
					"tls_key_file": "/etc/sing-box/k.pem"
				},
				{
					"tag": "anytls-off",
					"enabled": false,
					"protocol": "anytls",
					"port": 9443,
					"tls_cert_file": "/etc/sing-box/c.pem",
					"tls_key_file": "/etc/sing-box/k.pem"
				}
			],
			"transit_inbounds": [
				{
					"tag": "tr-off",
					"enabled": false,
					"port": 9443,
					"transport": "vision"
				}
			]
		}`)
		require.NoError(t, err)
		assert.Equal(t, topology.RealityModeSelfSteal, cfg.RealityMode)
		assert.Equal(t, "cdn.example.com", cfg.RealitySNI)
		assert.Equal(t, 9443, cfg.CoverTLSPort)
	})

	t.Run("valid external mode skips cover port collisions", func(t *testing.T) {
		cfg, err := driversingbox.ParseSingboxCoreConfig(`{
			"reality_mode": "EXTERNAL",
			"reality_sni": "cdn.example.com",
			"reality_dest": " cdn.example.com:443 ",
			"cover_tls_port": 8444,
			"transit_port": 8444
		}`)
		require.NoError(t, err)
		assert.Equal(t, topology.RealityModeExternal, cfg.RealityMode)
		assert.Equal(t, "cdn.example.com", cfg.RealitySNI)
		assert.Equal(t, "cdn.example.com:443", cfg.RealityDest)
		assert.Equal(t, 8444, cfg.CoverTLSPort)
	})

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "invalid reality_mode", raw: `{"reality_mode":"bogus"}`, want: "reality_mode"},
		{name: "ip reality_sni", raw: `{"reality_sni":"198.51.100.10"}`, want: "reality_sni"},
		{name: "scheme reality_sni", raw: `{"reality_sni":"https://cdn.example.com"}`, want: "reality_sni"},
		{name: "dest missing port", raw: `{"reality_mode":"external","reality_dest":"cdn.example.com"}`, want: "reality dest"},
		{name: "dest private ip", raw: `{"reality_mode":"external","reality_dest":"127.0.0.1:443"}`, want: "reality dest"},
		{name: "cover port out of range", raw: `{"cover_tls_port":70000}`, want: "cover_tls_port"},
		{name: "cover port v2ray_api collision", raw: `{"cover_tls_port":10085}`, want: "v2ray_api"},
		{name: "cover port clash_api collision", raw: `{"cover_tls_port":9090}`, want: "clash_api"},
		{name: "cover port default transit collision", raw: `{"cover_tls_port":8444}`, want: "transit_port"},
		{name: "cover port custom transit collision", raw: `{"transit_port":9555,"cover_tls_port":9555}`, want: "transit_port"},
		{
			name: "cover port enabled tcp client inbound collision",
			raw: `{
				"cover_tls_port": 9443,
				"client_inbounds": [{"tag":"any-9443","protocol":"anytls","port":9443,"tls_cert_file":"/etc/sing-box/c.pem","tls_key_file":"/etc/sing-box/k.pem"}]
			}`,
			want: "client_inbound",
		},
		{
			name: "cover port default 443 collision when client_inbounds empty",
			raw:  `{"cover_tls_port":443}`,
			want: "default client inbound",
		},
		{
			name: "cover port enabled transit inbound collision",
			raw: `{
				"cover_tls_port": 8445,
				"transit_inbounds": [{"tag":"tr-8445","port":8445,"transport":"vision"}]
			}`,
			want: "transit_inbound",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := driversingbox.ParseSingboxCoreConfig(tc.raw)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}
