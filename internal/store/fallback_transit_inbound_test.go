package store

func (s *StoreSuite) TestChainHopFallbackTransitInboundTagPersistenceAndConstraints() {
	n1 := &Node{
		Name:           "fb-inb-entry",
		AgentAddr:      "10.250.1.45:9223",
		PublicIPv4:     "198.51.100.45",
		WGIP:           "10.250.1.45",
		CoreConfigJSON: `{"client_transport":"xhttp"}`,
		Enabled:        true,
	}
	n2 := &Node{
		Name:           "fb-inb-exit",
		AgentAddr:      "10.250.1.46:9223",
		PublicIPv4:     "198.51.100.46",
		WGIP:           "10.250.1.46",
		CoreConfigJSON: `{"transit_transport":"xhttp","transit_port":8444}`,
		Enabled:        true,
	}
	gw := &ExternalGateway{Name: "fb-inb-gw", Protocol: "socks", ConfigEnc: "v1:fb-inb-gw"}
	s.Require().NoError(s.store.CreateNode(s.ctx, n1))
	s.Require().NoError(s.store.CreateNode(s.ctx, n2))
	s.Require().NoError(s.store.CreateExternalGateway(s.ctx, gw))

	// Invalid, reserved, and duplicate primary==fallback fail at the store layer.
	for _, badTag := range []string{"foo--bar", "-leading", "default", "primary", "v4", "transit2", "alt-v4", "alt-wg-tcp"} {
		err := s.store.CreateChain(s.ctx, &Chain{
			Name:       "bad-fb-" + badTag,
			EgressMode: "direct",
			Enabled:    true,
			Hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2.ID, TransitFamily: "ipv4", FallbackTransitInboundTag: badTag, TransitUUID: "11111111-1111-4111-8111-111111111111"},
			},
		})
		s.Require().ErrorIs(err, ErrInvalidInput, "fallback tag %q must fail", badTag)
	}

	err := s.store.CreateChain(s.ctx, &Chain{
		Name:       "bad-fb-same",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
			{
				HopOrder:                  1,
				Kind:                      ChainHopKindNode,
				NodeID:                    &n2.ID,
				TransitFamily:             "ipv4",
				TransitInboundTag:         "ws_cdn",
				FallbackTransitInboundTag: "ws_cdn",
				TransitUUID:               "11111111-1111-4111-8111-111111111112",
			},
		},
	})
	s.Require().ErrorIs(err, ErrInvalidInput)

	// Scope violations: hop 0, wg0, gateway.
	scopes := []struct {
		name string
		hops []ChainHop
	}{
		{
			name: "hop0",
			hops: []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4", FallbackTransitInboundTag: "ws_cdn"}},
		},
		{
			name: "wg0",
			hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: &n2.ID, TransitFamily: "wg0", FallbackTransitInboundTag: "ws_cdn", TransitUUID: "11111111-1111-4111-8111-111111111113"},
			},
		},
		{
			name: "gateway",
			hops: []ChainHop{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
				{HopOrder: 1, Kind: ChainHopKindGateway, GatewayID: &gw.ID, TransitFamily: "auto", FallbackTransitInboundTag: "ws_cdn"},
			},
		},
	}
	for _, tc := range scopes {
		err = s.store.CreateChain(s.ctx, &Chain{Name: "bad-fb-scope-" + tc.name, EgressMode: "direct", Enabled: true, Hops: tc.hops})
		s.Require().ErrorIs(err, ErrInvalidInput, "scope %s must reject fallback_transit_inbound_tag", tc.name)
	}

	// Valid create (primary auto "" + backup ws_cdn), read, list, update, raw SQL CHECK, delete & restore.
	c := &Chain{
		Name:       "fb-inb-valid",
		Label:      "Backup Transit",
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &n1.ID, TransitFamily: "ipv4"},
			{
				HopOrder:                  1,
				Kind:                      ChainHopKindNode,
				NodeID:                    &n2.ID,
				TransitFamily:             "ipv4",
				FallbackTransitInboundTag: "ws_cdn",
				TransitUUID:               "22222222-2222-4222-8222-222222222222",
			},
		},
	}
	s.Require().NoError(s.store.CreateChain(s.ctx, c))

	got, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Empty(got.Hops[0].FallbackTransitInboundTag)
	s.Equal("ws_cdn", got.Hops[1].FallbackTransitInboundTag)

	// Raw SQL CHECK rejects invalid tag and primary == fallback.
	_, execErr := s.store.pool.Exec(s.ctx, `UPDATE chain_hops SET fallback_transit_inbound_tag = 'alt-v4' WHERE id = $1`, got.Hops[1].ID)
	s.Require().Error(execErr)
	_, execErr = s.store.pool.Exec(s.ctx, `UPDATE chain_hops SET transit_inbound_tag = 'ws_cdn' WHERE id = $1`, got.Hops[1].ID)
	s.Require().Error(execErr)

	got.Hops[1].TransitInboundTag = "sb-grpc"
	got.Hops[1].FallbackTransitInboundTag = "ws-cdn"
	s.Require().NoError(s.store.UpdateChain(s.ctx, got))

	updated, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("sb-grpc", updated.Hops[1].TransitInboundTag)
	s.Equal("ws-cdn", updated.Hops[1].FallbackTransitInboundTag)

	s.Require().NoError(s.store.DeleteChain(s.ctx, c.ID))
	s.Require().NoError(s.store.RestoreChainWithBindings(s.ctx, updated, nil))
	restored, err := s.store.GetChainByID(s.ctx, c.ID)
	s.Require().NoError(err)
	s.Equal("ws-cdn", restored.Hops[1].FallbackTransitInboundTag)
}
