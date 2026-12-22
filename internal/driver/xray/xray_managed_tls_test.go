package xray_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/topology"
)

func TestXrayDriverManagedACMETLSValidationAndDescriptors(t *testing.T) {
	reg := core.DefaultRegistry()
	drv, err := reg.Resolve(core.CoreTypeXray)
	require.NoError(t, err)

	// NormalizeCoreConfig accepts managed_acme without custom file paths.
	norm, err := drv.NormalizeCoreConfig(`{
		"security_mode": "tls",
		"tls_cert_source": "managed_acme",
		"tls_acme_challenge": "tls_alpn01",
		"tls_sni": "Origin.Example.COM",
		"client_inbounds": [
			{
				"tag": "cdn-ws",
				"port": 9443,
				"transport": "ws",
				"security_mode": "tls",
				"tls_cert_source": "managed_acme",
				"tls_sni": "CDN.Example.COM"
			}
		]
	}`)
	require.NoError(t, err)
	assert.Contains(t, norm, `"tls_cert_source":"managed_acme"`)
	assert.Contains(t, norm, `"tls_acme_challenge":"tls_alpn01"`)
	assert.Contains(t, norm, `"tls_sni":"origin.example.com"`)

	nc := core.NodeContextFromNode(topology.NodeConfig{
		ID:             1,
		Name:           "edge-1",
		PublicIPv4:     "192.0.2.10",
		PublicDomain:   "node.example.com",
		DirectPort:     8443,
		TransitPort:    8444,
		CoreType:       core.CoreTypeXray,
		CoreConfigJSON: norm,
		Enabled:        true,
	})
	require.NoError(t, drv.ValidateNode(nc))

	specs, err := core.ResolveNodeManagedTLSSpecs(reg, nc)
	require.NoError(t, err)
	require.Len(t, specs, 2)
	assert.Equal(t, core.ManagedTLSCertSpec{Domain: "origin.example.com", ChallengeType: topology.TLSACMEChallengeTLSALPN01}, specs[0])
	assert.Equal(t, core.ManagedTLSCertSpec{Domain: "cdn.example.com", ChallengeType: topology.TLSACMEChallengeTLSALPN01}, specs[1])

	descs, err := core.ResolveNodeClientInbounds(reg, nc)
	require.NoError(t, err)
	require.Len(t, descs, 2)
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[0].TLSCertSource)
	assert.Equal(t, topology.TLSACMEChallengeTLSALPN01, descs[0].TLSACMEChallenge)
	assert.Equal(t, topology.TLSCertSourceManagedACME, descs[1].TLSCertSource)

	// ValidateNode rejects managed_acme without any domain (empty tls_sni + empty public_domain).
	ncNoDomain := core.NodeContextFromNode(topology.NodeConfig{
		ID:             2,
		Name:           "edge-no-domain",
		PublicIPv4:     "192.0.2.11",
		DirectPort:     8443,
		TransitPort:    8444,
		CoreType:       core.CoreTypeXray,
		CoreConfigJSON: `{"security_mode":"tls","tls_cert_source":"managed_acme"}`,
		Enabled:        true,
	})
	require.Error(t, drv.ValidateNode(ncNoDomain))
}
