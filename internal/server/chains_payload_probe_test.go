package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

type payloadProbeChainStub struct {
	*MockChainService
	lastOpts ChainProbeOptions
	result   *ChainProbeResult
	err      error
}

func (s *payloadProbeChainStub) ProbeChainWithOptions(_ context.Context, _ string, _ int64, opts ChainProbeOptions) (*ChainProbeResult, error) {
	s.lastOpts = opts
	return s.result, s.err
}

func TestRouteChainProbePayloadOptionsAndValidation(t *testing.T) {
	t.Parallel()
	mockChains := NewMockChainService(t)
	stub := &payloadProbeChainStub{MockChainService: mockChains}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = stub
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{
		Name:       "pl-srv-n1",
		AgentAddr:  "10.250.9.1:9223",
		PublicIPv4: "192.0.2.91",
		WGIP:       "10.250.9.1",
		RealitySNI: "pl-srv-n1.example.com",
		Enabled:    true,
	}
	n2 := &store.Node{
		Name:       "pl-srv-n2",
		AgentAddr:  "10.250.9.2:9223",
		PublicIPv4: "198.51.100.92",
		WGIP:       "10.250.9.2",
		RealitySNI: "pl-srv-n2.example.com",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))
	ch := &store.Chain{
		Name:       "srv-payload-probe",
		Label:      "Payload Probe",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "66666666-6666-4666-8666-666666666666"},
		},
	}
	require.NoError(t, env.st.CreateChain(ctx, ch))
	chainPath := "/api/v1/chains/" + strconv.FormatInt(ch.ID, 10) + "/probe"

	// Invalid payload bounds rejected with 400.
	for _, badBody := range []map[string]any{
		{"payload_bytes": 1024},
		{"payload_bytes": proto.MaxTransitPayloadBytes + 1},
		{"payload_url": "http://probe.example.com/64k"},
		{"payload_url": "//probe.example.com/64k"},
		{"payload_url": "/bad path"},
		{"payload_url": "https://probe.example.com/\x00bad"},
	} {
		rec := env.doReq(http.MethodPost, chainPath, badBody, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body=%v", badBody)
	}

	// Valid payload_probe request dispatches to ChainPayloadProber and validates against OpenAPI.
	stub.result = &ChainProbeResult{
		ChainID:      ch.ID,
		OK:           false,
		Status:       "failed",
		PayloadProbe: true,
		PayloadBytes: proto.DefaultTransitPayloadBytes,
		Error:        "payload transfer stalled after 16384/65536 bytes: context deadline exceeded",
		Hops: []ChainHopProbeResult{{
			HopOrder:      1,
			FromKind:      "node",
			ToKind:        "node",
			FromNodeID:    &n1.ID,
			FromNodeName:  &n1.Name,
			ToNodeID:      &n2.ID,
			ToNodeName:    &n2.Name,
			TransitFamily: "ipv4",
			Target:        "198.51.100.92:8444",
			OK:            false,
			Status:        "failed",
			RTTMs:         1002,
			FailureStage:  proto.TransitProbeStagePayload,
			BytesRead:     16384,
			PayloadStall:  true,
			Error:         "payload transfer stalled after 16384/65536 bytes: context deadline exceeded",
		}},
	}
	h := newContractHarness(t, loadAndValidateOpenAPISpec(t))
	rec := h.do(env, http.MethodPost, chainPath, map[string]any{
		"payload_probe": true,
		"payload_url":   "https://probe.example.com/64k",
	}, sess, http.StatusOK)
	assert.True(t, stub.lastOpts.PayloadProbe)
	assert.Equal(t, proto.DefaultTransitPayloadBytes, stub.lastOpts.PayloadBytes)
	assert.Equal(t, "https://probe.example.com/64k", stub.lastOpts.PayloadURL)

	var got ChainProbeResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.False(t, got.OK)
	assert.True(t, got.PayloadProbe)
	assert.Equal(t, proto.DefaultTransitPayloadBytes, got.PayloadBytes)
	require.Len(t, got.Hops, 1)
	assert.Equal(t, proto.TransitProbeStagePayload, got.Hops[0].FailureStage)
	assert.Equal(t, int64(16384), got.Hops[0].BytesRead)
	assert.True(t, got.Hops[0].PayloadStall)
}
