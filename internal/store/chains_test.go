package store

import (
	"fmt"
	"time"
)

func int64Ptr(v int64) *int64 {
	return &v
}

func (s *StoreSuite) TestUniversalNodesExternalGatewaysChainsAndBindingsCRUD() {
	// 1. Universal Node persists public_ipv6, publish_ipv6, and wg_ip.
	uNode1 := &Node{
		Name:        "uni-1",
		AgentAddr:   "10.250.0.101:9223",
		PublicIPv4:  "192.0.2.101",
		PublicIPv6:  "2001:db8::101",
		PublishIPv6: true,
		WGIP:        "10.250.0.101",
		Enabled:     true,
	}
	uNode2 := &Node{
		Name:        "uni-2",
		AgentAddr:   "10.250.0.102:9223",
		PublicIPv4:  "192.0.2.102",
		PublicIPv6:  "2001:db8::102",
		PublishIPv6: false,
		WGIP:        "10.250.0.102",
		Enabled:     true,
	}
	uNode3 := &Node{
		Name:       "uni-3",
		AgentAddr:  "10.250.0.103:9223",
		PublicIPv4: "198.51.100.103",
		WGIP:       "10.250.0.103",
		Enabled:    true,
	}
	uNode4 := &Node{
		Name:       "uni-4",
		AgentAddr:  "10.250.0.104:9223",
		PublicIPv4: "203.0.113.104",
		WGIP:       "10.250.0.104",
		Enabled:    true,
	}
	for _, n := range []*Node{uNode1, uNode2, uNode3, uNode4} {
		s.Require().NoError(s.store.CreateNode(s.ctx, n))
	}

	gotN1, err := s.store.GetNodeByID(s.ctx, uNode1.ID)
	s.Require().NoError(err)
	s.True(gotN1.PublishIPv6)
	s.Equal("10.250.0.101", gotN1.WGIP)

	universalList, err := s.store.ListNodes(s.ctx, NodeFilter{EnabledOnly: true})
	s.Require().NoError(err)
	s.Len(universalList, 4)

	// UpdateNode updates publish_ipv6 and wg_ip.
	gotN1.PublishIPv6 = false
	gotN1.WGIP = "fd00:db8::101"
	s.Require().NoError(s.store.UpdateNode(s.ctx, gotN1))
	reloadedN1, err := s.store.GetNodeByName(s.ctx, "uni-1")
	s.Require().NoError(err)
	s.False(reloadedN1.PublishIPv6)
	s.Equal("fd00:db8::101", reloadedN1.WGIP)

	// 2. ExternalGateway CRUD, probe updates, duplicate conflict, and validation.
	gw := &ExternalGateway{
		Name:        "eu-wg",
		Protocol:    "wireguard",
		ConfigEnc:   "v1:wg-secret",
		SummaryJSON: `{"endpoint":"203.0.113.200:51820"}`,
	}
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw))
	s.Require().ErrorIs(s.store.CreateExternalGateway(s.ctx, &ExternalGateway{
		Name: "eu-wg", Protocol: "socks", ConfigEnc: "v1:dup",
	}), ErrConflict)
	s.Require().ErrorIs(s.store.CreateExternalGateway(s.ctx, &ExternalGateway{
		Name: "bad-proto", Protocol: "ftp", ConfigEnc: "v1:bad",
	}), ErrInvalidInput)

	probeAt := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateExternalGatewayProbe(s.ctx, gw.ID, true, 28, "203.0.113.200", probeAt, ""))
	gotGW, err := s.store.GetExternalGatewayByName(s.ctx, "eu-wg")
	s.Require().NoError(err)
	s.Require().NotNil(gotGW.LastProbeOK)
	s.True(*gotGW.LastProbeOK)
	s.Equal(int64(28), gotGW.LastProbeRTTMs)
	s.Equal("203.0.113.200", gotGW.LastProbeEgressIP)

	gotGW.Name = "eu-wg-renamed"
	gotGW.Protocol = "socks"
	gotGW.ConfigEnc = "v1:socks-secret"
	s.Require().NoError(s.store.UpdateExternalGateway(s.ctx, gotGW))
	gotGWByID, err := s.store.GetExternalGatewayByID(s.ctx, gw.ID)
	s.Require().NoError(err)
	s.Equal("eu-wg-renamed", gotGWByID.Name)
	s.Equal("socks", gotGWByID.Protocol)

	// 3. Chain CRUD: 1-hop, 2-hop gateway, 4-hop wg0/ipv6/ipv4, validation, queries.
	c1 := &Chain{
		Name:       "c-direct-1hop",
		Label:      "Direct 1-Hop",
		EntryPort:  0,
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c1))
	s.Equal("ipv4", c1.Hops[0].TransitFamily)
	s.Equal(ChainHopKindNode, c1.Hops[0].Kind)

	c4 := &Chain{
		Name:       "c-4hop-wg0",
		Label:      "Four Hop WG0",
		EntryPort:  8445,
		EgressMode: "gateway",
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID), TransitFamily: "ipv4"},
			{HopOrder: 1, NodeID: int64Ptr(uNode2.ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
			{HopOrder: 2, NodeID: int64Ptr(uNode3.ID), TransitFamily: "ipv6", TransitUUID: testUUID(s.T())},
			{HopOrder: 3, NodeID: int64Ptr(uNode4.ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c4))

	gotC4, err := s.store.GetChainByID(s.ctx, c4.ID)
	s.Require().NoError(err)
	s.Require().Len(gotC4.Hops, 4)
	s.Equal("wg0", gotC4.Hops[1].TransitFamily)
	s.Equal("ipv6", gotC4.Hops[2].TransitFamily)
	s.Equal("wg0", gotC4.Hops[3].TransitFamily)
	s.Require().NotNil(gotC4.GatewayID)
	s.Equal(gw.ID, *gotC4.GatewayID)

	seventeenHops := make([]ChainHop, 0, MaxChainHops+1)
	seventeenHops = append(seventeenHops,
		ChainHop{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(uNode1.ID)},
		ChainHop{HopOrder: 1, Kind: ChainHopKindNode, NodeID: int64Ptr(uNode2.ID), TransitUUID: testUUID(s.T())},
		ChainHop{HopOrder: 2, Kind: ChainHopKindNode, NodeID: int64Ptr(uNode3.ID), TransitUUID: testUUID(s.T())},
		ChainHop{HopOrder: 3, Kind: ChainHopKindNode, NodeID: int64Ptr(uNode4.ID), TransitUUID: testUUID(s.T())},
	)
	for i := 4; i <= MaxChainHops; i++ {
		seventeenHops = append(seventeenHops, ChainHop{
			HopOrder:  i,
			Kind:      ChainHopKindGateway,
			GatewayID: int64Ptr(int64(9000 + i)),
		})
	}

	// Fail-closed validation cases for CreateChain.
	invalidChains := []*Chain{
		{Name: "zero-hops", EgressMode: "direct", Hops: nil},
		{Name: "seventeen-hops", EgressMode: "direct", Hops: seventeenHops},
		{Name: "dup-node", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
			{HopOrder: 1, NodeID: int64Ptr(uNode1.ID), TransitUUID: testUUID(s.T())},
		}},
		{Name: "gap-order", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
			{HopOrder: 2, NodeID: int64Ptr(uNode2.ID), TransitUUID: testUUID(s.T())},
		}},
		{Name: "missing-transit-uuid", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
			{HopOrder: 1, NodeID: int64Ptr(uNode2.ID), TransitUUID: ""},
		}},
		{Name: "bad-transit-family", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID), TransitFamily: "quic"},
		}},
		{Name: "gw-mode-missing-id", EgressMode: "gateway", GatewayID: nil, Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
		}},
		{Name: "direct-mode-with-gw-id", EgressMode: "direct", GatewayID: &gw.ID, Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
		}},
		{Name: "bad-port", EntryPort: 70000, EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(uNode1.ID)},
		}},
	}
	for _, bad := range invalidChains {
		s.Require().ErrorIs(s.store.CreateChain(s.ctx, bad), ErrInvalidInput, "chain %s", bad.Name)
	}
	// Duplicate chain name returns ErrConflict.
	s.Require().ErrorIs(s.store.CreateChain(s.ctx, &Chain{
		Name: "c-direct-1hop", EgressMode: "direct", Hops: []ChainHop{{HopOrder: 0, NodeID: int64Ptr(uNode2.ID)}},
	}), ErrConflict)

	// Delete conflict on node and gateway referenced by active chains.
	s.Require().ErrorIs(s.store.DeleteNode(s.ctx, uNode4.ID), ErrConflict)
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gw.ID), ErrConflict)

	// UpdateChain atomically replaces hops (4-hop -> 2-hop) and updates enabled/mode.
	c4.Enabled = false
	c4.EgressMode = "blackhole"
	c4.GatewayID = nil
	c4.Hops = []ChainHop{
		{HopOrder: 0, NodeID: int64Ptr(uNode1.ID), TransitFamily: "ipv4"},
		{HopOrder: 1, NodeID: int64Ptr(uNode2.ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
	}
	s.Require().NoError(s.store.UpdateChain(s.ctx, c4))
	updatedC4, err := s.store.GetChainByID(s.ctx, c4.ID)
	s.Require().NoError(err)
	s.False(updatedC4.Enabled)
	s.Equal("blackhole", updatedC4.EgressMode)
	s.Nil(updatedC4.GatewayID)
	s.Len(updatedC4.Hops, 2)

	// After removing uNode4 and gw from c4, both can be deleted cleanly.
	s.Require().NoError(s.store.DeleteNode(s.ctx, uNode4.ID))
	s.Require().NoError(s.store.DeleteExternalGateway(s.ctx, gw.ID))
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gw.ID), ErrNotFound)

	// Re-create gateway & re-bind c4 as enabled gateway chain for ListChainsUsing* tests.
	gw2 := &ExternalGateway{Name: "gw-2", Protocol: "vless", ConfigEnc: "v1:gw2"}
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw2))
	c4.Enabled = true
	c4.EgressMode = "gateway"
	c4.GatewayID = &gw2.ID
	s.Require().NoError(s.store.UpdateChain(s.ctx, c4))

	usingN2, err := s.store.ListChainsUsingNode(s.ctx, uNode2.ID, true)
	s.Require().NoError(err)
	s.Require().Len(usingN2, 1)
	s.Equal(c4.ID, usingN2[0].ID)

	usingGW2, err := s.store.ListChainsUsingGateway(s.ctx, gw2.ID, true)
	s.Require().NoError(err)
	s.Require().Len(usingGW2, 1)
	s.Equal(c4.ID, usingGW2[0].ID)

	// Disabled filter hides c4 when enabledOnly=true.
	c4.Enabled = false
	s.Require().NoError(s.store.UpdateChain(s.ctx, c4))
	usingN2Enabled, err := s.store.ListChainsUsingNode(s.ctx, uNode2.ID, true)
	s.Require().NoError(err)
	s.Empty(usingN2Enabled)
	usingN2All, err := s.store.ListChainsUsingNode(s.ctx, uNode2.ID, false)
	s.Require().NoError(err)
	s.Len(usingN2All, 1)

	// 4. SubscriptionChains atomic replace & cascade delete.
	user := &User{Username: "chainuser", Status: "active"}
	sub := &Subscription{
		Name: "laptop", XrayEmail: "chainuser/laptop", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16), Status: "active",
	}
	s.Require().NoError(s.store.CreateUserWithSubscription(s.ctx, user, sub))

	uuid1 := testUUID(s.T())
	uuid2 := testUUID(s.T())
	s.Require().NoError(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: uuid1},
		{ChainID: c4.ID, ClientUUID: uuid2},
	}))
	bindings, err := s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Require().Len(bindings, 2)
	s.Equal(uuid1, bindings[0].ClientUUID)
	s.Equal(uuid2, bindings[1].ClientUUID)

	allBindings, err := s.store.ListAllSubscriptionChains(s.ctx)
	s.Require().NoError(err)
	s.Len(allBindings, 2)

	// Reject invalid bindings and missing subscription IDs.
	s.Require().ErrorIs(s.store.SetSubscriptionChains(s.ctx, 99999, nil), ErrNotFound)
	s.Require().ErrorIs(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: ""},
	}), ErrInvalidInput)
	s.Require().ErrorIs(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: uuid1},
		{ChainID: c1.ID, ClientUUID: uuid2},
	}), ErrInvalidInput)

	// Replace with single binding.
	s.Require().NoError(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: c4.ID, ClientUUID: uuid2},
	}))
	bindings, err = s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Require().Len(bindings, 1)
	s.Equal(c4.ID, bindings[0].ChainID)

	// Deleting c4 cascades to subscription_chains and frees uNode1/uNode2 from c4.
	s.Require().NoError(s.store.DeleteChain(s.ctx, c4.ID))
	bindings, err = s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Empty(bindings)
}

func (s *StoreSuite) TestChainHopHelperMethods() {
	nodeHop := ChainHop{Kind: ChainHopKindNode, NodeID: int64Ptr(11)}
	s.True(nodeHop.IsNode())
	s.False(nodeHop.IsGateway())
	s.Equal(int64(11), nodeHop.NodeIDValue())
	s.Equal(int64(0), nodeHop.GatewayIDValue())

	legacyNodeHop := ChainHop{NodeID: int64Ptr(12)}
	s.True(legacyNodeHop.IsNode())
	s.False(legacyNodeHop.IsGateway())
	s.Equal(int64(12), legacyNodeHop.NodeIDValue())
	s.Equal(int64(0), legacyNodeHop.GatewayIDValue())

	ambiguousEmptyKind := ChainHop{NodeID: int64Ptr(12), GatewayID: int64Ptr(99)}
	s.False(ambiguousEmptyKind.IsNode())
	s.False(ambiguousEmptyKind.IsGateway())

	gwHop := ChainHop{Kind: ChainHopKindGateway, GatewayID: int64Ptr(25)}
	s.False(gwHop.IsNode())
	s.True(gwHop.IsGateway())
	s.Equal(int64(0), gwHop.NodeIDValue())
	s.Equal(int64(25), gwHop.GatewayIDValue())

	var zeroHop ChainHop
	s.False(zeroHop.IsNode())
	s.False(zeroHop.IsGateway())
	s.Equal(int64(0), zeroHop.NodeIDValue())
	s.Equal(int64(0), zeroHop.GatewayIDValue())
}

func (s *StoreSuite) TestPolymorphicChainHopsValidationAndGatewayReferences() {
	nodes := make([]*Node, 4)
	for i := range nodes {
		nodes[i] = &Node{
			Name:       fmt.Sprintf("poly-node-%d", i+1),
			AgentAddr:  fmt.Sprintf("10.250.0.%d:9223", 10+i),
			PublicIPv4: fmt.Sprintf("192.0.2.%d", 10+i),
			PublicIPv6: fmt.Sprintf("2001:db8::%d", 10+i),
			WGIP:       fmt.Sprintf("10.250.0.%d", 10+i),
			Enabled:    true,
		}
		s.Require().NoError(s.store.CreateNode(s.ctx, nodes[i]))
	}

	gateways := make([]*ExternalGateway, 14)
	for i := range gateways {
		gateways[i] = &ExternalGateway{
			Name:        fmt.Sprintf("poly-gw-%d", i+1),
			Protocol:    "vless",
			ConfigEnc:   fmt.Sprintf("v1:poly-gw-%d", i+1),
			SummaryJSON: fmt.Sprintf(`{"address":"198.51.100.%d","port":443}`, 10+i),
		}
		s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gateways[i]))
	}

	// 1. Node -> Gw -> Node -> Direct
	cMixed := &Chain{
		Name:       "poly-node-gw-node-direct",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
			{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID), TransitFamily: "ipv4", TransitUUID: "ignored"},
			{HopOrder: 2, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[1].ID), TransitFamily: "ipv6", TransitUUID: testUUID(s.T())},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, cMixed))
	gotMixed, err := s.store.GetChainByName(s.ctx, cMixed.Name)
	s.Require().NoError(err)
	s.Require().Len(gotMixed.Hops, 3)
	s.True(gotMixed.Hops[0].IsNode())
	s.Equal("ipv4", gotMixed.Hops[0].TransitFamily)
	s.Empty(gotMixed.Hops[0].TransitUUID)
	s.True(gotMixed.Hops[1].IsGateway())
	s.Nil(gotMixed.Hops[1].NodeID)
	s.Equal(gateways[0].ID, gotMixed.Hops[1].GatewayIDValue())
	s.Equal("auto", gotMixed.Hops[1].TransitFamily)
	s.Empty(gotMixed.Hops[1].TransitUUID)
	s.True(gotMixed.Hops[2].IsNode())
	s.Nil(gotMixed.Hops[2].GatewayID)
	s.Equal(nodes[1].ID, gotMixed.Hops[2].NodeIDValue())
	s.Equal("ipv6", gotMixed.Hops[2].TransitFamily)

	// 2. Node -> Gw1 -> Gw2 -> Direct
	cTwoGW := &Chain{
		Name:       "poly-node-gw1-gw2",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, NodeID: int64Ptr(nodes[0].ID)},
			{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
			{HopOrder: 2, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[1].ID)},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, cTwoGW))

	// 3. Node -> Gw -> Direct (single mid-chain gateway ending direct; gateways[13] used ONLY here)
	gwOnlyHop := gateways[13]
	cGwDirect := &Chain{
		Name:       "poly-node-gw-direct",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
			{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gwOnlyHop.ID)},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, cGwDirect))

	// 4. Node -> Node (wg0) -> Gw -> Node (ipv4) -> Blackhole
	cBlackhole := &Chain{
		Name:       "poly-node-node-gw-node-blackhole",
		EgressMode: "blackhole",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
			{HopOrder: 1, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[1].ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
			{HopOrder: 2, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[3].ID)},
			{HopOrder: 3, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[2].ID), TransitFamily: "ipv4", TransitUUID: testUUID(s.T())},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, cBlackhole))

	// 5. Max 16-hop chain (4 nodes + 12 gateways) + egress gateway 13.
	maxHops := make([]ChainHop, 0, MaxChainHops)
	maxHops = append(maxHops,
		ChainHop{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
		ChainHop{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
		ChainHop{HopOrder: 2, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[1].ID), TransitFamily: "ipv4", TransitUUID: testUUID(s.T())},
		ChainHop{HopOrder: 3, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[2].ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
		ChainHop{HopOrder: 4, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[3].ID), TransitFamily: "ipv6", TransitUUID: testUUID(s.T())},
	)
	for i := 5; i < MaxChainHops; i++ {
		maxHops = append(maxHops, ChainHop{
			HopOrder:  i,
			Kind:      ChainHopKindGateway,
			GatewayID: int64Ptr(gateways[i-4].ID), // gateways[1..11]
		})
	}
	cMax := &Chain{
		Name:       "poly-16-hops",
		EgressMode: "gateway",
		GatewayID:  &gateways[12].ID,
		Enabled:    true,
		Hops:       maxHops,
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, cMax))
	gotMax, err := s.store.GetChainByID(s.ctx, cMax.ID)
	s.Require().NoError(err)
	s.Len(gotMax.Hops, MaxChainHops)

	// ListChains hydrates polymorphic hops across all chains.
	allChains, err := s.store.ListChains(s.ctx)
	s.Require().NoError(err)
	s.Len(allChains, 5)

	// Gateway reference checks via chain_hops.gateway_id ONLY (gwOnlyHop is only in cGwDirect.Hops).
	usingGWOnlyEnabled, err := s.store.ListChainsUsingGateway(s.ctx, gwOnlyHop.ID, true)
	s.Require().NoError(err)
	s.Require().Len(usingGWOnlyEnabled, 1)
	s.Equal(cGwDirect.ID, usingGWOnlyEnabled[0].ID)

	// DeleteExternalGateway returns ErrConflict while gwOnlyHop is used in chain_hops.
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gwOnlyHop.ID), ErrConflict)

	// Disable cGwDirect -> enabledOnly=true omits it, enabledOnly=false includes it.
	cGwDirect.Enabled = false
	s.Require().NoError(s.store.UpdateChain(s.ctx, cGwDirect))
	usingGWOnlyDisabled, err := s.store.ListChainsUsingGateway(s.ctx, gwOnlyHop.ID, true)
	s.Require().NoError(err)
	s.Empty(usingGWOnlyDisabled)
	usingGWOnlyAll, err := s.store.ListChainsUsingGateway(s.ctx, gwOnlyHop.ID, false)
	s.Require().NoError(err)
	s.Require().Len(usingGWOnlyAll, 1)
	s.Equal(cGwDirect.ID, usingGWOnlyAll[0].ID)

	// UpdateChain removes gwOnlyHop from cGwDirect -> DeleteExternalGateway succeeds.
	cGwDirect.Enabled = true
	cGwDirect.Hops = []ChainHop{
		{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
		{HopOrder: 1, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[1].ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
	}
	s.Require().NoError(s.store.UpdateChain(s.ctx, cGwDirect))
	s.Require().NoError(s.store.DeleteExternalGateway(s.ctx, gwOnlyHop.ID))
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gwOnlyHop.ID), ErrNotFound)

	// RestoreChainWithBindings preserves polymorphic node + gateway hops and bindings.
	user := &User{Username: "poly-user", Status: "active"}
	sub := &Subscription{
		Name: "phone", XrayEmail: "poly-user/phone", VLESSUUID: testUUID(s.T()), SubToken: testHex(s.T(), 16), Status: "active",
	}
	s.Require().NoError(s.store.CreateUserWithSubscription(s.ctx, user, sub))
	bindUUID := testUUID(s.T())
	s.Require().NoError(s.store.SetSubscriptionChains(s.ctx, sub.ID, []SubscriptionChain{
		{ChainID: cMixed.ID, ClientUUID: bindUUID},
	}))
	savedMixed, err := s.store.GetChainByID(s.ctx, cMixed.ID)
	s.Require().NoError(err)
	savedBindings, err := s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Require().NoError(s.store.DeleteChain(s.ctx, cMixed.ID))
	s.Require().NoError(s.store.RestoreChainWithBindings(s.ctx, savedMixed, savedBindings))
	restoredMixed, err := s.store.GetChainByID(s.ctx, savedMixed.ID)
	s.Require().NoError(err)
	s.Require().Len(restoredMixed.Hops, 3)
	s.True(restoredMixed.Hops[1].IsGateway())
	s.Equal(gateways[0].ID, restoredMixed.Hops[1].GatewayIDValue())
	restoredBindings, err := s.store.ListSubscriptionChains(s.ctx, sub.ID)
	s.Require().NoError(err)
	s.Require().Len(restoredBindings, 1)
	s.Equal(bindUUID, restoredBindings[0].ClientUUID)

	// Fail-closed validation edge cases.
	badChains := []*Chain{
		{
			Name: "hop0-gateway", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)}},
		},
		{
			Name: "hop0-nonempty-uuid", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID), TransitUUID: testUUID(s.T())}},
		},
		{
			Name: "unknown-kind", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: "relay", NodeID: int64Ptr(nodes[0].ID)}},
		},
		{
			Name: "node-nil-id", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: nil}},
		},
		{
			Name: "node-zero-id", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(0)}},
		},
		{
			Name: "node-with-gateway-id", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID), GatewayID: int64Ptr(gateways[0].ID)}},
		},
		{
			Name: "node-auto-family", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID), TransitFamily: "auto"}},
		},
		{
			Name: "node-hop1-whitespace-uuid", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[1].ID), TransitUUID: "   "},
			},
		},
		{
			Name: "dup-node-across-gateway", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
				{HopOrder: 2, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID), TransitUUID: testUUID(s.T())},
			},
		},
		{
			Name: "gw-nil-id", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: nil},
			},
		},
		{
			Name: "gw-zero-id", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(0)},
			},
		},
		{
			Name: "gw-with-node-id", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, NodeID: int64Ptr(nodes[1].ID), GatewayID: int64Ptr(gateways[0].ID)},
			},
		},
		{
			Name: "dup-gw-in-hops", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
				{HopOrder: 2, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
			},
		},
		{
			Name: "gw-duplicates-egress-gw", EgressMode: "gateway", GatewayID: &gateways[0].ID,
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
			},
		},
		{
			Name: "wg0-after-gateway", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gateways[0].ID)},
				{HopOrder: 2, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[1].ID), TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
			},
		},
		{
			Name: "nonexistent-node-fk", EgressMode: "direct",
			Hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(999999)}},
		},
		{
			Name: "nonexistent-gw-fk", EgressMode: "direct",
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(nodes[0].ID)},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(999999)},
			},
		},
	}
	for _, bad := range badChains {
		s.Require().ErrorIs(s.store.CreateChain(s.ctx, bad), ErrInvalidInput, "chain %s", bad.Name)
	}
}

func (s *StoreSuite) TestChainHopsPostgresConstraintsAndPartialIndexes() {
	n1 := &Node{Name: "sql-n1", AgentAddr: "10.250.0.51:9223", PublicIPv4: "192.0.2.51", Enabled: true}
	n2 := &Node{Name: "sql-n2", AgentAddr: "10.250.0.52:9223", PublicIPv4: "192.0.2.52", Enabled: true}
	s.Require().NoError(s.store.CreateNode(s.ctx, n1))
	s.Require().NoError(s.store.CreateNode(s.ctx, n2))

	gw1 := &ExternalGateway{Name: "sql-gw1", Protocol: "socks", ConfigEnc: "v1:sql-gw1"}
	gw2 := &ExternalGateway{Name: "sql-gw2", Protocol: "socks", ConfigEnc: "v1:sql-gw2"}
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw1))
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw2))

	c := &Chain{
		Name:       "sql-check-chain",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: int64Ptr(n1.ID)},
			{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: int64Ptr(gw1.ID)},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c))

	// Multiple NULL node_id (gateway hops) and multiple NULL gateway_id (node hops) succeed under partial unique indexes.
	_, err := s.store.pool.Exec(s.ctx,
		`INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 2, 'gateway', NULL, $2, 'auto', '')`,
		c.ID, gw2.ID)
	s.Require().NoError(err)
	_, err = s.store.pool.Exec(s.ctx,
		`INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 3, 'node', $2, NULL, 'ipv4', 'uuid-3')`,
		c.ID, n2.ID)
	s.Require().NoError(err)

	// Duplicate non-NULL node_id and gateway_id in same chain violate partial unique indexes (ErrConflict).
	_, err = s.store.pool.Exec(s.ctx,
		`INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 4, 'node', $2, NULL, 'ipv4', 'uuid-4')`,
		c.ID, n1.ID)
	s.Require().ErrorIs(mapDBError("sql dup node", err), ErrConflict)

	_, err = s.store.pool.Exec(s.ctx,
		`INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 5, 'gateway', NULL, $2, 'auto', '')`,
		c.ID, gw1.ID)
	s.Require().ErrorIs(mapDBError("sql dup gw", err), ErrConflict)

	// CHECK constraints enforced directly in PostgreSQL.
	checkViolations := []struct {
		name string
		sql  string
		args []any
	}{
		{
			name: "hop0-gateway",
			sql:  `INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 0, 'gateway', NULL, $2, 'auto', '')`,
			args: []any{c.ID, gw2.ID},
		},
		{
			name: "hop-order-16",
			sql:  `INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 16, 'gateway', NULL, $2, 'auto', '')`,
			args: []any{c.ID, gw2.ID},
		},
		{
			name: "xor-both-set",
			sql:  `INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 6, 'node', $2, $3, 'ipv4', 'u')`,
			args: []any{c.ID, n1.ID, gw1.ID},
		},
		{
			name: "xor-node-null",
			sql:  `INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 6, 'node', NULL, NULL, 'ipv4', 'u')`,
			args: []any{c.ID},
		},
		{
			name: "node-auto-family",
			sql:  `INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 6, 'node', $2, NULL, 'auto', 'u')`,
			args: []any{c.ID, n1.ID},
		},
		{
			name: "gw-ipv4-family",
			sql:  `INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid) VALUES($1, 6, 'gateway', NULL, $2, 'ipv4', '')`,
			args: []any{c.ID, gw1.ID},
		},
	}
	for _, tc := range checkViolations {
		_, execErr := s.store.pool.Exec(s.ctx, tc.sql, tc.args...)
		s.Require().ErrorIs(mapDBError(tc.name, execErr), ErrInvalidInput, "constraint %s", tc.name)
	}

	// ON DELETE RESTRICT enforced directly at PostgreSQL level for both node_id and gateway_id.
	_, err = s.store.pool.Exec(s.ctx, `DELETE FROM nodes WHERE id = $1`, n1.ID)
	s.Require().ErrorIs(mapDBError("restrict node", err), ErrInvalidInput)
	_, err = s.store.pool.Exec(s.ctx, `DELETE FROM external_gateways WHERE id = $1`, gw1.ID)
	s.Require().ErrorIs(mapDBError("restrict gw", err), ErrInvalidInput)
}

func (s *StoreSuite) TestChainClientInboundTagPersistenceRestoreAndConstraints() {
	n := &Node{
		Name:           "inb-store-node",
		AgentAddr:      "10.250.0.41:9223",
		PublicIPv4:     "198.51.100.41",
		WGIP:           "10.250.0.41",
		CoreConfigJSON: `{"client_transport":"xhttp"}`,
		Enabled:        true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, n))

	// Invalid tags rejected fail-closed at store layer.
	for _, badTag := range []string{"foo--bar", "-leading", "trailing-", "Upper", "default", "primary", "client", "client-x", "transit", "transit2", "api", "api-1", "egress-1", "chain-1"} {
		bad := &Chain{
			Name:             "bad-" + badTag,
			ClientInboundTag: badTag,
			EgressMode:       "direct",
			Enabled:          true,
			Hops:             []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n.ID}},
		}
		err := s.store.CreateChain(s.ctx, bad)
		s.Require().ErrorIs(err, ErrInvalidInput, "tag %q must fail", badTag)
	}

	c := &Chain{
		Name:             "vision-inb-chain",
		Label:            "Vision Inbound",
		EntryPort:        0,
		ClientInboundTag: "vision_2443",
		EgressMode:       "direct",
		Enabled:          true,
		Hops:             []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n.ID}},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c))

	got, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("vision_2443", got.ClientInboundTag)

	// PostgreSQL CHECK constraint rejects reserved or '--' tags even on raw SQL UPDATE.
	for _, badSQLTag := range []string{"foo--v4", "transit2", "client-a", "default"} {
		_, execErr := s.store.pool.Exec(s.ctx, `UPDATE chains SET client_inbound_tag = $1 WHERE id = $2`, badSQLTag, c.ID)
		s.Require().Error(execErr, "SQL CHECK should reject %q", badSQLTag)
	}

	// UpdateChain persists updated tag and clear to "".
	got.ClientInboundTag = "cdn-ws"
	s.Require().NoError(s.store.UpdateChain(s.ctx, got))
	got2, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("cdn-ws", got2.ClientInboundTag)

	// Delete + RestoreChainWithBindings preserves ClientInboundTag verbatim.
	s.Require().NoError(s.store.DeleteChain(s.ctx, c.ID))
	s.Require().NoError(s.store.RestoreChainWithBindings(s.ctx, got2, nil))
	restored, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("cdn-ws", restored.ClientInboundTag)
}

func (s *StoreSuite) TestChainLastProbePersistence() {
	n := &Node{
		Name:       "probe-persist-node",
		AgentAddr:  "10.250.0.41:9223",
		PublicIPv4: "198.51.100.41",
		Enabled:    true,
	}
	s.Require().NoError(s.store.CreateNode(s.ctx, n))
	c := &Chain{
		Name:       "probe-persist-chain",
		Label:      "Probe Persist",
		EntryPort:  0,
		EgressMode: "direct",
		Enabled:    true,
		Hops:       []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n.ID}},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c))

	// Initially never probed.
	got, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Nil(got.LastProbeOK)
	s.Empty(got.LastProbeStatus)
	s.Equal(int64(0), got.LastProbeRTTMs)
	s.Empty(got.LastProbeError)
	s.Nil(got.LastProbeAt)

	// Record healthy probe result.
	probedAt := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	s.Require().NoError(s.store.UpdateChainProbe(s.ctx, c.ID, true, "ok", 42, "", probedAt))
	gotOK, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Require().NotNil(gotOK.LastProbeOK)
	s.True(*gotOK.LastProbeOK)
	s.Equal("ok", gotOK.LastProbeStatus)
	s.Equal(int64(42), gotOK.LastProbeRTTMs)
	s.Empty(gotOK.LastProbeError)
	s.Require().NotNil(gotOK.LastProbeAt)
	s.True(probedAt.Equal(*gotOK.LastProbeAt))

	// Record failed probe result and verify ListChains + RestoreChainWithBindings preserve it.
	failedAt := probedAt.Add(2 * time.Minute)
	s.Require().NoError(s.store.UpdateChainProbe(s.ctx, c.ID, false, "failed", 0, "hop 1: connection refused", failedAt))

	listed, err := s.store.ListChains(s.ctx)
	s.Require().NoError(err)
	var listedMatch *Chain
	for i := range listed {
		if listed[i].ID == c.ID {
			listedMatch = &listed[i]
			break
		}
	}
	s.Require().NotNil(listedMatch)
	s.Require().NotNil(listedMatch.LastProbeOK)
	s.False(*listedMatch.LastProbeOK)
	s.Equal("failed", listedMatch.LastProbeStatus)
	s.Equal("hop 1: connection refused", listedMatch.LastProbeError)
	s.Require().NotNil(listedMatch.LastProbeAt)
	s.True(failedAt.Equal(*listedMatch.LastProbeAt))

	// Invalid status, contradictory (ok, status) pairs, and unknown chain ID are rejected.
	s.Require().ErrorIs(s.store.UpdateChainProbe(s.ctx, c.ID, true, "invalid", 10, "", failedAt), ErrInvalidInput)
	s.Require().ErrorIs(s.store.UpdateChainProbe(s.ctx, c.ID, false, "ok", 10, "", failedAt), ErrInvalidInput)
	s.Require().ErrorIs(s.store.UpdateChainProbe(s.ctx, c.ID, false, "degraded", 10, "", failedAt), ErrInvalidInput)
	s.Require().ErrorIs(s.store.UpdateChainProbe(s.ctx, c.ID, true, "failed", 0, "err", failedAt), ErrInvalidInput)
	s.Require().ErrorIs(s.store.UpdateChainProbe(s.ctx, 999999, true, "ok", 10, "", failedAt), ErrNotFound)

	// Delete + RestoreChainWithBindings preserves persisted probe summary.
	s.Require().NoError(s.store.DeleteChain(s.ctx, c.ID))
	s.Require().NoError(s.store.RestoreChainWithBindings(s.ctx, listedMatch, nil))
	restored, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Require().NotNil(restored.LastProbeOK)
	s.False(*restored.LastProbeOK)
	s.Equal("failed", restored.LastProbeStatus)
	s.Equal("hop 1: connection refused", restored.LastProbeError)
	s.Require().NotNil(restored.LastProbeAt)
	s.True(failedAt.Equal(*restored.LastProbeAt))
}
