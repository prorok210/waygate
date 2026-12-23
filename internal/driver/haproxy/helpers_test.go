package haproxy_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func testHAProxyNode(name, ipv6, wgip, coreJSON string) topology.NodeConfig {
	return topology.NodeConfig{
		ID:             1,
		Name:           name,
		PublicIPv4:     "192.0.2.10",
		PublicIPv6:     ipv6,
		WGIP:           wgip,
		CoreType:       core.CoreTypeHAProxy,
		CoreConfigJSON: coreJSON,
		Enabled:        true,
	}
}

func testXrayNode(t *testing.T, id int64, name, ipv4, ipv6, wgip string) topology.NodeConfig {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	priv, pub := kp.PrivateKey, kp.PublicKey
	return topology.NodeConfig{
		ID:                id,
		Name:              name,
		PublicIPv4:        ipv4,
		PublicIPv6:        ipv6,
		WGIP:              wgip,
		RealityMode:       topology.RealityModeExternal,
		RealitySNI:        name + ".example.com",
		RealityDest:       "www.example.com:443",
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    "a1b2c3d4",
		CoreType:          core.CoreTypeXray,
		Enabled:           true,
	}
}
