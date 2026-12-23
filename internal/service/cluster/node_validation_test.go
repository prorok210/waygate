package cluster

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestNodeValidationHelpers(t *testing.T) {
	t.Parallel()

	assert.True(t, IsValidOptionalPort(0))
	assert.True(t, IsValidOptionalPort(443))
	assert.True(t, IsValidOptionalPort(65535))
	assert.False(t, IsValidOptionalPort(-1))
	assert.False(t, IsValidOptionalPort(65536))

	require.NoError(t, EnsureEmptyCoreConfigForNone(""))
	require.NoError(t, EnsureEmptyCoreConfigForNone("{}"))
	require.NoError(t, EnsureEmptyCoreConfigForNone("null"))
	require.Error(t, EnsureEmptyCoreConfigForNone(`{"port":443}`))
	require.Error(t, EnsureEmptyCoreConfigForNone("not-json"))

	assert.True(t, IsValidAccountStatus(topology.UserStatusActive))
	assert.True(t, IsValidAccountStatus(topology.UserStatusDisabled))
	assert.False(t, IsValidAccountStatus(topology.UserStatusExpired))

	assert.True(t, IsValidSubscriptionStatus(topology.UserStatusActive))
	assert.True(t, IsValidSubscriptionStatus(topology.UserStatusDisabled))
	assert.True(t, IsValidSubscriptionStatus(topology.UserStatusExpired))
	assert.True(t, IsValidSubscriptionStatus(topology.UserStatusLimited))
	assert.False(t, IsValidSubscriptionStatus("unknown"))

	for _, s := range []string{"none", "day", "week", "month"} {
		assert.True(t, IsValidTrafficResetStrategy(s))
	}
	assert.False(t, IsValidTrafficResetStrategy("year"))

	name, err := ValidateSubscriptionName("   ")
	require.NoError(t, err)
	assert.Equal(t, "default", name)
	name, err = ValidateSubscriptionName("Phone Profile")
	require.NoError(t, err)
	assert.Equal(t, "Phone Profile", name)
	_, err = ValidateSubscriptionName("bad/name")
	require.Error(t, err)
	_, err = ValidateSubscriptionName("bad\x00name")
	require.Error(t, err)

	assert.True(t, HasControlChars("hello\x07world"))
	assert.False(t, HasControlChars("hello\tworld\n"))

	require.NoError(t, ValidateShortID(""))
	require.NoError(t, ValidateShortID("01abCD"))
	require.Error(t, ValidateShortID("01a"))
	require.Error(t, ValidateShortID("0123456789abcdef00"))
	require.Error(t, ValidateShortID("zz"))

	u, err := ValidateVPNUsername("alice_01-edge.1@example.com")
	require.NoError(t, err)
	assert.Equal(t, "alice_01-edge.1@example.com", u)
	for _, reserved := range []string{"egress", "egress-1", "transit", "transit-eu", "chain", "chain-1"} {
		_, err = ValidateVPNUsername(reserved)
		require.Error(t, err, reserved)
	}
	_, err = ValidateVPNUsername("bad user")
	require.Error(t, err)

	id, err := GenerateUUIDv4()
	require.NoError(t, err)
	assert.Len(t, id, 36)
	assert.Equal(t, byte('4'), id[14])
}

func TestValidateAgentAddrAndConnectionMode(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		in   string
		want string
	}{
		{"198.51.100.10:9223", "198.51.100.10:9223"},
		{"[2001:db8::1]:9223", "[2001:db8::1]:9223"},
		{"Node-1.Example.COM:9223", "node-1.example.com:9223"},
		{"127.0.0.1:443", "127.0.0.1:443"},
	}
	for _, tc := range validCases {
		got, err := ValidateAgentAddr(tc.in)
		require.NoError(t, err, tc.in)
		assert.Equal(t, tc.want, got)
	}

	invalid := []string{
		"",
		" 198.51.100.10:9223",
		"https://node.example.com:9223",
		"node.example.com:9223/path",
		"node.example.com:0",
		"node.example.com:0443",
		"node.example.com:70000",
		"node.example.com:abc",
		"[198.51.100.10]:9223",
		"[::ffff:198.51.100.10]:9223",
		"0.0.0.0:9223",
		"169.254.1.1:9223",
		"224.0.0.1:9223",
		"0x7f.0.0.1:9223",
		"127.0o0.0.1:9223",
		"127.0b0.0.1:9223",
		"198.51.100.256:9223",
		"node.1234:9223",
		".node.example.com:9223",
		"node..example.com:9223",
		"-node.example.com:9223",
		"node\u212a.example.com:9223",
		"bad\x01host:9223",
		"[fe80::1%eth0]:9223",
	}
	for _, raw := range invalid {
		_, err := ValidateAgentAddr(raw)
		require.Error(t, err, raw)
	}

	directNode := &store.Node{AgentAddr: "Edge.Example.COM:9223"}
	require.NoError(t, ValidateNodeConnectionModeAndAddr(directNode))
	assert.Equal(t, store.NodeConnectionModeDirect, directNode.ConnectionMode)
	assert.Equal(t, "edge.example.com:9223", directNode.AgentAddr)

	badMode := &store.Node{ConnectionMode: "mesh"}
	require.Error(t, ValidateNodeConnectionModeAndAddr(badMode))

	revNoAgent := &store.Node{ConnectionMode: store.NodeConnectionModeReverse}
	require.Error(t, ValidateNodeConnectionModeAndAddr(revNoAgent))

	revOK := &store.Node{ConnectionMode: store.NodeConnectionModeReverse, AgentID: "agent-01"}
	require.NoError(t, ValidateNodeConnectionModeAndAddr(revOK))
}

func TestValidateNodeEndpointsCoreModeTransportsAndRealityKey(t *testing.T) {
	t.Parallel()

	n := &store.Node{
		PublicIPv4:   "198.51.100.10",
		PublicIPv6:   "2001:db8::10",
		PublicDomain: "Edge.Example.COM",
		WGIP:         "10.250.0.1",
	}
	require.NoError(t, ValidateNodePublicIPs(n))
	assert.Equal(t, "edge.example.com", n.PublicDomain)

	require.Error(t, ValidateNodePublicIPs(&store.Node{PublicIPv4: "2001:db8::1"}))
	require.Error(t, ValidateNodePublicIPs(&store.Node{PublicIPv6: "198.51.100.1"}))
	require.Error(t, ValidateNodePublicIPs(&store.Node{PublicDomain: "http://bad"}))
	require.Error(t, ValidateNodePublicIPs(&store.Node{WGIP: "not-an-ip"}))

	xt := &store.Node{ClientTransport: "", TransitTransport: ""}
	require.NoError(t, ValidateNodeXrayTransports(xt))
	assert.Equal(t, topology.ClientTransportXHTTP, xt.ClientTransport)
	assert.Equal(t, topology.TransitTransportXHTTP, xt.TransitTransport)
	require.Error(t, ValidateNodeXrayTransports(&store.Node{ClientTransport: "invalid"}))
	require.Error(t, ValidateNodeXrayTransports(&store.Node{ClientTransport: "xhttp", TransitTransport: "invalid"}))

	reg := driver.DefaultRegistry()
	noneNode := &store.Node{CoreType: core.CoreTypeNone, ConfigMode: core.ConfigModeManaged, CoreConfigJSON: ""}
	drv, err := ValidateNodeCoreAndMode(reg, noneNode)
	require.NoError(t, err)
	assert.Nil(t, drv)
	assert.Equal(t, "{}", noneNode.CoreConfigJSON)

	_, err = ValidateNodeCoreAndMode(reg, &store.Node{CoreType: core.CoreTypeNone, ConfigMode: core.ConfigModeRaw})
	require.Error(t, err)
	_, err = ValidateNodeCoreAndMode(reg, &store.Node{CoreType: core.CoreTypeNone, CoreConfigJSON: `{"a":1}`})
	require.Error(t, err)
	_, err = ValidateNodeCoreAndMode(reg, &store.Node{CoreType: "unknown-core"})
	require.Error(t, err)
	_, err = ValidateNodeCoreAndMode(reg, &store.Node{CoreType: core.CoreTypeXray, ConfigMode: "invalid"})
	require.Error(t, err)

	xrayNode := &store.Node{CoreType: core.CoreTypeXray, ConfigMode: core.ConfigModeManaged, CoreConfigJSON: "{}"}
	drv, err = ValidateNodeCoreAndMode(reg, xrayNode)
	require.NoError(t, err)
	require.NotNil(t, drv)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	rn := &store.Node{}
	gotPriv, err := ValidateAndApplyRealityPrivateKey(kp.PrivateKey, false, rn)
	require.NoError(t, err)
	assert.Equal(t, kp.PrivateKey, gotPriv)
	assert.Equal(t, kp.PublicKey, rn.RealityPublicKey)

	gotEmpty, err := ValidateAndApplyRealityPrivateKey("   ", false, rn)
	require.NoError(t, err)
	assert.Empty(t, gotEmpty)

	_, err = ValidateAndApplyRealityPrivateKey("invalid-key", false, rn)
	require.Error(t, err)

	wrongPub := &store.Node{RealityPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
	_, err = ValidateAndApplyRealityPrivateKey(kp.PrivateKey, true, wrongPub)
	require.Error(t, err)
}

func TestNodeDiffAndLegacySync(t *testing.T) {
	t.Parallel()

	assert.Equal(t, topology.ClientTransportXHTTP, NormalizeNodeTransportForDiff(" "))
	assert.Equal(t, topology.RealityModeSelfSteal, NormalizeRealityModeForDiff(""))
	assert.Equal(t, core.CoreTypeXray, NormalizeCoreTypeForDiff(""))
	assert.Equal(t, core.ConfigModeManaged, NormalizeConfigModeForDiff(""))
	assert.Equal(t, "198.51.100.1", CanonicalMonitorIP("::ffff:198.51.100.1"))
	assert.Empty(t, CanonicalMonitorIP("fe80::1%eth0"))
	assert.Empty(t, CanonicalMonitorIP(""))

	assert.True(t, JSONStringsEqual("", "  {} "))
	assert.True(t, JSONStringsEqual(`{"a":1,"b":2}`, `{"b": 2, "a": 1}`))
	assert.False(t, JSONStringsEqual(`{"a":1}`, `{"a":2}`))
	assert.False(t, JSONStringsEqual(`{`, `{}`))

	base := store.Node{
		CoreType:         core.CoreTypeXray,
		ConfigMode:       core.ConfigModeManaged,
		CoreConfigJSON:   `{"xhttp_path":"/a"}`,
		PublicIPv4:       "198.51.100.10",
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
		RealityMode:      "self_steal",
		RealitySNI:       "sni.example.com",
		Enabled:          true,
	}
	changed, transit := NodeStructuralConfigChanged(base, base)
	assert.False(t, changed)
	assert.False(t, transit)

	localOnly := base
	localOnly.CoreConfigJSON = `{"xhttp_path":"/b"}`
	changed, transit = NodeStructuralConfigChanged(base, localOnly)
	assert.True(t, changed)
	assert.False(t, transit)

	transitChange := base
	transitChange.TransitPort = 9444
	changed, transit = NodeStructuralConfigChanged(base, transitChange)
	assert.True(t, changed)
	assert.True(t, transit)

	coreSwitch := base
	coreSwitch.CoreType = core.CoreTypeSingbox
	changed, transit = NodeStructuralConfigChanged(base, coreSwitch)
	assert.True(t, changed)
	assert.True(t, transit)

	// Non-xray core_config changes are treated as transit-facing.
	haBase := store.Node{CoreType: core.CoreTypeHAProxy, CoreConfigJSON: `{"maxconn":100}`}
	haNext := store.Node{CoreType: core.CoreTypeHAProxy, CoreConfigJSON: `{"maxconn":200}`}
	changed, transit = NodeStructuralConfigChanged(haBase, haNext)
	assert.True(t, changed)
	assert.True(t, transit)

	// SyncNodeCoreAndLegacy: nil, none, xray (explicit core_config + legacy mask), singbox, unsupported.
	require.NoError(t, SyncNodeCoreAndLegacy(nil, nil, false, LegacyNodeFieldMask{}))

	noneNode := &store.Node{CoreType: core.CoreTypeNone, CoreConfigJSON: ""}
	require.NoError(t, SyncNodeCoreAndLegacy(nil, noneNode, true, LegacyNodeFieldMask{}))
	assert.Equal(t, "{}", noneNode.CoreConfigJSON)
	require.Error(t, SyncNodeCoreAndLegacy(nil, &store.Node{CoreType: "unsupported"}, false, LegacyNodeFieldMask{}))

	xr := &store.Node{
		CoreType:         core.CoreTypeXray,
		CoreConfigJSON:   `{"client_transport":"vision","transit_transport":"vision","direct_port":8445,"transit_port":8446,"reality_mode":"external","reality_sni":"a.example.com","reality_dest":"b.example.com:443","exit_sni_mux":true,"short_ids":["abcd"]}`,
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
	}
	require.NoError(t, SyncNodeCoreAndLegacy(nil, xr, true, LegacyNodeFieldMask{}))
	assert.Equal(t, topology.ClientTransportVision, xr.ClientTransport)
	assert.Equal(t, topology.TransitTransportVision, xr.TransitTransport)
	assert.Equal(t, 8445, xr.DirectPort)
	assert.Equal(t, 8446, xr.TransitPort)
	assert.True(t, xr.ExitSNIMux)
	assert.Equal(t, "abcd", xr.RealityShortID)

	xrMask := &store.Node{
		CoreType:         core.CoreTypeXray,
		CoreConfigJSON:   `{}`,
		ClientTransport:  "vision",
		TransitTransport: "xhttp",
		RealityMode:      "self_steal",
		RealitySNI:       "mask.example.com",
		CoverTLSPort:     9443,
		DirectPort:       8448,
		TransitPort:      8449,
		ExitSNIMux:       true,
		RealityShortID:   "",
	}
	require.NoError(t, SyncNodeCoreAndLegacy(nil, xrMask, false, LegacyNodeFieldMask{
		ClientTransport:  true,
		TransitTransport: true,
		RealityMode:      true,
		RealitySNI:       true,
		CoverTLSPort:     true,
		ExitSNIMux:       true,
		DirectPort:       true,
		TransitPort:      true,
		RealityShortID:   true,
	}))
	assert.Contains(t, xrMask.CoreConfigJSON, "mask.example.com")

	badMask := &store.Node{CoreType: core.CoreTypeXray, CoreConfigJSON: `{}`, ClientTransport: "bogus"}
	require.Error(t, SyncNodeCoreAndLegacy(nil, badMask, false, LegacyNodeFieldMask{ClientTransport: true}))

	sb := &store.Node{
		CoreType:       core.CoreTypeSingbox,
		CoreConfigJSON: `{}`,
		RealityMode:    topology.RealityModeSelfSteal,
		RealitySNI:     "sb.example.com",
		RealityDest:    "stale.example.com:443",
		CoverTLSPort:   9443,
	}
	require.NoError(t, SyncNodeCoreAndLegacy(nil, sb, true, LegacyNodeFieldMask{
		RealityMode:  true,
		RealitySNI:   true,
		CoverTLSPort: true,
	}))
	assert.Empty(t, sb.RealityDest)
	assert.Equal(t, "sb.example.com", sb.RealitySNI)

	sbExt := &store.Node{
		CoreType:       core.CoreTypeSingbox,
		CoreConfigJSON: `{}`,
		RealityMode:    topology.RealityModeExternal,
		RealityDest:    "ext.example.com:443",
		CoverTLSPort:   9443,
	}
	require.NoError(t, SyncNodeCoreAndLegacy(nil, sbExt, false, LegacyNodeFieldMask{
		RealityMode: true,
		RealityDest: true,
	}))
	assert.Zero(t, sbExt.CoverTLSPort)
}
