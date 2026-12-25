package sync

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestClientInboundsPreviewDryRunGuardsAndUpstreamHAProxyApply(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	haNode := &store.Node{
		Name:           "ha-edge",
		AgentAddr:      "10.250.0.41:9223",
		CoreType:       core.CoreTypeHAProxy,
		CoreConfigJSON: `{"send_proxy_v2":true,"default_listen_port":443,"sni_routing_mode":"always"}`,
		ConfigMode:     core.ConfigModeManaged,
		PublicIPv4:     "198.51.100.41",
		WGIP:           "10.250.0.41",
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, haNode))

	xrayNode := &store.Node{
		Name:                 "xray-multi",
		AgentAddr:            "10.250.0.42:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_transport":"xhttp","client_inbounds":[{"tag":"vision-2443","label":"Vision","port":2443,"transport":"vision","security_mode":"reality","reality_mode":"external","reality_sni":"vision.example.com","reality_dest":"vision.example.com:443"},{"tag":"unbound-ws","port":2053,"transport":"ws","security_mode":"tls","tls_cert_file":"/etc/ssl/ws.crt","tls_key_file":"/etc/ssl/ws.key","tls_sni":"ws.example.com"}]}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.42",
		WGIP:                 "10.250.0.42",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "primary.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayNode))

	haChain := &store.Chain{
		Name:             "ha-vision",
		Label:            "HA Vision",
		ClientInboundTag: "vision-2443",
		EgressMode:       topology.ChainModeDirect,
		Enabled:          true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xrayNode.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, haChain))

	haClient := &fakeCoreAgentClient{coreType: core.CoreTypeHAProxy, coreVersion: "3.0.0", running: true, validateValid: true}
	xrayClient := &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.0.0", running: true, validateValid: true}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: &mapAgentFactory{clients: map[int64]AgentClient{
			haNode.ID:   haClient,
			xrayNode.ID: xrayClient,
		}},
	})
	require.NoError(t, err)

	// 1. Preview synthesizes unbound primary ("") AND unbound-ws while keeping real ha-vision.
	preview, err := syncer.PreviewNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{})
	require.NoError(t, err)
	require.NotNil(t, preview.SubscriptionPreviews)
	assert.True(t, preview.SubscriptionPreviews.Synthetic)
	assert.ElementsMatch(t, []string{"", "unbound-ws"}, preview.SubscriptionPreviews.SyntheticInbounds)
	assert.Equal(t, 3, preview.SubscriptionPreviews.EndpointsCount)

	// 2. DryRunAgent sends synthetic unbound-ws inbound so xray run -test checks its PEM paths.
	valRes, err := syncer.ValidateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{DryRunAgent: true})
	require.NoError(t, err)
	assert.True(t, valRes.Valid)
	assert.True(t, valRes.AgentChecked)
	require.Len(t, xrayClient.validateCalls, 1)
	assert.Contains(t, xrayClient.validateCalls[0].Config, "client-in-unbound-ws")
	assert.Contains(t, xrayClient.validateCalls[0].Config, "/etc/ssl/ws.crt")

	// 3. Removing vision-2443 fails closed with ErrConfigConflict on UpdateNodeConfig
	// and valid:false on ValidateNodeConfig.
	removedJSON := json.RawMessage(`{"client_transport":"xhttp","client_inbounds":[]}`)
	_, err = syncer.UpdateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{CoreConfig: &removedJSON})
	require.ErrorIs(t, err, ErrConfigConflict)

	valRemoved, err := syncer.ValidateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{CoreConfig: &removedJSON})
	require.NoError(t, err)
	assert.False(t, valRemoved.Valid)
	require.NotEmpty(t, valRemoved.Errors)

	// 4. Disabling vision-2443 while enabled chain references it fails with ErrConfigConflict.
	disabledInbJSON := json.RawMessage(`{"client_transport":"xhttp","client_inbounds":[{"tag":"vision-2443","enabled":false,"port":2443,"transport":"vision","security_mode":"reality","reality_mode":"external","reality_sni":"vision.example.com","reality_dest":"vision.example.com:443"}]}`)
	_, err = syncer.UpdateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{CoreConfig: &disabledInbJSON})
	require.ErrorIs(t, err, ErrConfigConflict)

	// 5. Updating vision-2443 port to 2445 with Apply=true pushes Xray AND upstream HAProxy without deadlocking!
	updatedPortJSON := json.RawMessage(`{"client_transport":"xhttp","client_inbounds":[{"tag":"vision-2443","port":2445,"transport":"vision","security_mode":"reality","reality_mode":"external","reality_sni":"vision-v2.example.com","reality_dest":"vision-v2.example.com:443"}]}`)
	applyRes, err := syncer.UpdateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{
		CoreConfig: &updatedPortJSON,
		Apply:      true,
	})
	require.NoError(t, err)
	assert.True(t, applyRes.Applied)
	assert.Empty(t, applyRes.ApplyError)
	require.Len(t, xrayClient.applyCoreCalls, 1)
	assert.Contains(t, xrayClient.applyCoreCalls[0].Config, `"port":2445`)
	require.Len(t, haClient.applyCoreCalls, 1)
	assert.Contains(t, haClient.applyCoreCalls[0].Config, "10.250.0.42:2445")
	assert.Contains(t, haClient.applyCoreCalls[0].Config, "vision-v2.example.com")

	// 6. Switching xrayNode core fails closed even after disabling haChain because ClientInboundTag != "".
	haChain.Enabled = false
	require.NoError(t, st.UpdateChain(ctx, haChain))
	_, err = syncer.SwitchNodeCore(ctx, xrayNode.ID, core.CoreTypeHAProxy)
	require.ErrorIs(t, err, ErrConfigConflict)

	// 7. Dedicated mirror port collision against named inbound port fails with ErrConfigConflict.
	mirror := &store.SubscriptionMirror{
		NodeID:     xrayNode.ID,
		Domain:     "mirror.example.com",
		ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 3443,
		TLSMode:    store.MirrorTLSModeCustomPEM,
		Enabled:    true,
	}
	_, err = st.CreateMirror(ctx, mirror)
	require.NoError(t, err)
	collideMirrorJSON := json.RawMessage(`{"client_transport":"xhttp","client_inbounds":[{"tag":"vision-2443","port":2445,"transport":"vision"},{"tag":"clash-mirror","port":3443,"transport":"xhttp"}]}`)
	_, err = syncer.UpdateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{CoreConfig: &collideMirrorJSON})
	require.ErrorIs(t, err, ErrConfigConflict)
}

func TestResolveNodeProbeTargetsAndActiveInboundsCheck(t *testing.T) {
	t.Parallel()
	node := store.Node{
		ID:             10,
		Name:           "xray-probe",
		CoreType:       core.CoreTypeXray,
		PublicIPv4:     "198.51.100.10",
		RealitySNI:     "primary.example.com",
		CoreConfigJSON: `{"client_inbounds":[{"tag":"vision-2443","port":2443,"transport":"vision","security_mode":"reality","reality_sni":"vision.example.com"},{"tag":"loop-none","port":8080,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com"}]}`,
		Enabled:        true,
	}
	nid := node.ID
	chains := []store.Chain{
		{ID: 1, Name: "c-primary", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nid}}},
		{ID: 2, Name: "c-vision", ClientInboundTag: "vision-2443", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nid}}},
		{ID: 3, Name: "c-none", ClientInboundTag: "loop-none", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nid}}},
	}

	targets := ResolveNodeProbeTargets(node, chains, []store.Node{node})
	require.Len(t, targets, 2, "loopback none inbound must be skipped from public IP probes")
	assert.Equal(t, NodeProbeTarget{Port: 443, SNI: "primary.example.com"}, targets[0])
	assert.Equal(t, NodeProbeTarget{Port: 2443, SNI: "vision.example.com"}, targets[1])

	// Active inbounds check matches named wire tags and exempts xray raw mode.
	assert.True(t, checkGraphNodeInboundsForCore(&node, chains[:2], []store.Node{node}, []string{"client-v4", "client-in-vision-2443--v4"}))
	assert.False(t, checkGraphNodeInboundsForCore(&node, chains[:2], []store.Node{node}, []string{"client-v4"}))

	rawNode := node
	rawNode.ConfigMode = core.ConfigModeRaw
	assert.True(t, checkGraphNodeInboundsForCore(&rawNode, chains[:2], []store.Node{rawNode}, []string{"custom-raw-in"}))
}

func TestDisableXrayPrimaryInboundPreviewAndConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	xrayNode := &store.Node{
		Name:                 "xray-zero-inb",
		AgentAddr:            "10.250.0.48:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       `{"client_transport":"xhttp"}`,
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.48",
		WGIP:                 "10.250.0.48",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "zero.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, xrayNode))

	ch := &store.Chain{
		Name:       "primary-only",
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrayNode.ID}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: &mapAgentFactory{clients: map[int64]AgentClient{xrayNode.ID: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.0.0", running: true, validateValid: true}}},
	})
	require.NoError(t, err)

	disableRaw := json.RawMessage(`{"client_transport":"xhttp","primary_inbound_enabled":false}`)
	_, err = syncer.UpdateNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{CoreConfig: &disableRaw})
	require.ErrorIs(t, err, ErrConfigConflict)

	require.NoError(t, st.DeleteChain(ctx, ch.ID))

	prev, err := syncer.PreviewNodeConfig(ctx, xrayNode.ID, NodeConfigCandidate{CoreConfig: &disableRaw})
	require.NoError(t, err)
	require.NotNil(t, prev.SubscriptionPreviews)
	assert.Equal(t, 0, prev.SubscriptionPreviews.EndpointsCount)
}
