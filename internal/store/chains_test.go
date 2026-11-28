package store

import (
	"time"
)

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
			{HopOrder: 0, NodeID: uNode1.ID},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c1))
	s.Equal("ipv4", c1.Hops[0].TransitFamily)

	c4 := &Chain{
		Name:       "c-4hop-wg0",
		Label:      "Four Hop WG0",
		EntryPort:  8445,
		EgressMode: "gateway",
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID, TransitFamily: "ipv4"},
			{HopOrder: 1, NodeID: uNode2.ID, TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
			{HopOrder: 2, NodeID: uNode3.ID, TransitFamily: "ipv6", TransitUUID: testUUID(s.T())},
			{HopOrder: 3, NodeID: uNode4.ID, TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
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

	// Fail-closed validation cases for CreateChain.
	invalidChains := []*Chain{
		{Name: "zero-hops", EgressMode: "direct", Hops: nil},
		{Name: "five-hops", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 1, NodeID: uNode2.ID, TransitUUID: testUUID(s.T())},
			{HopOrder: 2, NodeID: uNode3.ID, TransitUUID: testUUID(s.T())},
			{HopOrder: 3, NodeID: uNode4.ID, TransitUUID: testUUID(s.T())},
			{HopOrder: 4, NodeID: uNode1.ID, TransitUUID: testUUID(s.T())},
		}},
		{Name: "dup-node", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 1, NodeID: uNode1.ID, TransitUUID: testUUID(s.T())},
		}},
		{Name: "gap-order", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 2, NodeID: uNode2.ID, TransitUUID: testUUID(s.T())},
		}},
		{Name: "missing-transit-uuid", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
			{HopOrder: 1, NodeID: uNode2.ID, TransitUUID: ""},
		}},
		{Name: "bad-transit-family", EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID, TransitFamily: "quic"},
		}},
		{Name: "gw-mode-missing-id", EgressMode: "gateway", GatewayID: nil, Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		}},
		{Name: "direct-mode-with-gw-id", EgressMode: "direct", GatewayID: &gw.ID, Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		}},
		{Name: "bad-port", EntryPort: 70000, EgressMode: "direct", Hops: []ChainHop{
			{HopOrder: 0, NodeID: uNode1.ID},
		}},
	}
	for _, bad := range invalidChains {
		s.Require().ErrorIs(s.store.CreateChain(s.ctx, bad), ErrInvalidInput, "chain %s", bad.Name)
	}
	// Duplicate chain name returns ErrConflict.
	s.Require().ErrorIs(s.store.CreateChain(s.ctx, &Chain{
		Name: "c-direct-1hop", EgressMode: "direct", Hops: []ChainHop{{HopOrder: 0, NodeID: uNode2.ID}},
	}), ErrConflict)

	// Delete conflict on node and gateway referenced by active chains.
	s.Require().ErrorIs(s.store.DeleteNode(s.ctx, uNode4.ID), ErrConflict)
	s.Require().ErrorIs(s.store.DeleteExternalGateway(s.ctx, gw.ID), ErrConflict)

	// UpdateChain atomically replaces hops (4-hop -> 2-hop) and updates enabled/mode.
	c4.Enabled = false
	c4.EgressMode = "blackhole"
	c4.GatewayID = nil
	c4.Hops = []ChainHop{
		{HopOrder: 0, NodeID: uNode1.ID, TransitFamily: "ipv4"},
		{HopOrder: 1, NodeID: uNode2.ID, TransitFamily: "wg0", TransitUUID: testUUID(s.T())},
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
