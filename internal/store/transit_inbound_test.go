package store

func (s *StoreSuite) TestChainHopTransitInboundTagPersistenceRestoreAndConstraints() {
	n1 := &Node{
		Name:           "tr-inb-entry",
		AgentAddr:      "10.250.0.45:9223",
		PublicIPv4:     "198.51.100.45",
		WGIP:           "10.250.0.45",
		CoreConfigJSON: `{"client_transport":"xhttp"}`,
		Enabled:        true,
	}
	n2 := &Node{
		Name:           "tr-inb-exit",
		AgentAddr:      "10.250.0.46:9223",
		PublicIPv4:     "198.51.100.46",
		WGIP:           "10.250.0.46",
		CoreConfigJSON: `{"transit_transport":"xhttp","transit_port":8444}`,
		Enabled:        true,
	}
	gw := &ExternalGateway{Name: "tr-inb-gw", Protocol: "socks", ConfigEnc: "v1:tr-inb-gw"}
	s.Require().NoError(s.store.CreateNode(s.ctx, n1))
	s.Require().NoError(s.store.CreateNode(s.ctx, n2))
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw))

	// Invalid, reserved exact words, prefixes, and wire-tag suffixes fail at the store layer.
	badTags := []string{
		"foo--bar", "-leading", "trailing-", "Upper",
		"default", "primary", "api", "client", "transit", "direct", "block", "blackhole",
		"v4", "v6", "wg", "wg-tcp",
		"client-a", "transit2", "api-1", "egress-1", "chain-1",
		"alt-v4", "alt-v6", "alt-wg", "alt-wg-tcp",
	}
	for _, badTag := range badTags {
		bad := &Chain{
			Name:       "bad-tr-" + badTag,
			EgressMode: "direct",
			Enabled:    true,
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2.ID, TransitFamily: "ipv4", TransitInboundTag: badTag, TransitUUID: "11111111-1111-4111-8111-111111111111"},
			},
		}
		err := s.store.CreateChain(s.ctx, bad)
		s.Require().ErrorIs(err, ErrInvalidInput, "transit inbound tag %q must fail", badTag)
	}

	// Hop 0, wg0 hops, and gateway hops reject non-empty transit_inbound_tag.
	scopeViolations := []struct {
		name string
		hops []ChainHop
	}{
		{
			name: "hop0",
			hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4", TransitInboundTag: "sb_vision"},
			},
		},
		{
			name: "wg0",
			hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2.ID, TransitFamily: "wg0", TransitInboundTag: "sb_vision", TransitUUID: "11111111-1111-4111-8111-111111111112"},
			},
		},
		{
			name: "gateway",
			hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: "auto", TransitInboundTag: "sb_vision"},
			},
		},
	}
	for _, tc := range scopeViolations {
		err := s.store.CreateChain(s.ctx, &Chain{
			Name:       "bad-scope-" + tc.name,
			EgressMode: "direct",
			Enabled:    true,
			Hops:       tc.hops,
		})
		s.Require().ErrorIs(err, ErrInvalidInput, "scope %s must reject transit_inbound_tag", tc.name)
	}

	// Create, read, list, update, delete, and restore round-trip transit_inbound_tag.
	c := &Chain{
		Name:       "tr-inb-valid",
		Label:      "Named Transit",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2.ID, TransitFamily: "ipv4", TransitInboundTag: "sb_vision", TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c))

	got, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Require().Len(got.Hops, 2)
	s.Empty(got.Hops[0].TransitInboundTag)
	s.Equal("sb_vision", got.Hops[1].TransitInboundTag)

	listed, err := s.store.ListChains(s.ctx)
	s.Require().NoError(err)
	var found *Chain
	for i := range listed {
		if listed[i].ID == c.ID {
			found = &listed[i]
			break
		}
	}
	s.Require().NotNil(found)
	s.Require().Len(found.Hops, 2)
	s.Equal("sb_vision", found.Hops[1].TransitInboundTag)

	// PostgreSQL CHECK constraint rejects reserved words, prefixes, and suffixes even via raw SQL UPDATE.
	for _, badSQLTag := range []string{"foo--bar", "v4", "wg-tcp", "transit2", "client-a", "alt-v4", "alt-v6", "alt-wg", "alt-wg-tcp"} {
		_, execErr := s.store.pool.Exec(s.ctx, `UPDATE chain_hops SET transit_inbound_tag = $1 WHERE id = $2`, badSQLTag, got.Hops[1].ID)
		s.Require().Error(execErr, "SQL CHECK should reject %q", badSQLTag)
	}

	// UpdateChain switches tag and RestoreChainWithBindings preserves it verbatim.
	got.Hops[1].TransitInboundTag = "sb-grpc"
	s.Require().NoError(s.store.UpdateChain(s.ctx, got))
	updated, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("sb-grpc", updated.Hops[1].TransitInboundTag)

	s.Require().NoError(s.store.DeleteChain(s.ctx, c.ID))
	s.Require().NoError(s.store.RestoreChainWithBindings(s.ctx, updated, nil))
	restored, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("sb-grpc", restored.Hops[1].TransitInboundTag)

	// Clearing back to "" selects primary/default transit inbound again.
	restored.Hops[1].TransitInboundTag = ""
	s.Require().NoError(s.store.UpdateChain(s.ctx, restored))
	cleared, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Empty(cleared.Hops[1].TransitInboundTag)
}
