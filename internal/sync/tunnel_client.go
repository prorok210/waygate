package sync

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

// ErrReverseTunnelUnavailable indicates a reverse-mode node was dialed while no
// reverse-tunnel dialer is configured on waygated.
var ErrReverseTunnelUnavailable = errors.New("sync: reverse tunnel listener is not enabled")

// TunnelDialer opens multiplexed streams to reverse-mode nodes (satisfied by *tunnel.Registry).
type TunnelDialer interface {
	DialContext(ctx context.Context, nodeID int64) (net.Conn, error)
}

// HybridClientFactory routes direct-mode nodes through an AgentClientFactory (mTLS to agent_addr)
// and reverse-mode nodes through a TunnelDialer (yamux session in TunnelRegistry), enabling
// mixed clusters with zero regression for legacy direct nodes.
type HybridClientFactory struct {
	direct  AgentClientFactory
	tunnels TunnelDialer
	timeout time.Duration

	mu            sync.Mutex
	tunnelClients map[int64]*managedAgentClient
}

var _ AgentClientFactory = (*HybridClientFactory)(nil)

// NewHybridClientFactory combines a direct mTLS AgentClientFactory with an optional TunnelDialer.
func NewHybridClientFactory(direct AgentClientFactory, tunnels TunnelDialer, timeout time.Duration) *HybridClientFactory {
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	return &HybridClientFactory{
		direct:        direct,
		tunnels:       tunnels,
		timeout:       timeout,
		tunnelClients: make(map[int64]*managedAgentClient),
	}
}

// ClientForNode returns an AgentClient for either a direct-mode or reverse-mode node.
func (f *HybridClientFactory) ClientForNode(node store.Node) (AgentClient, error) {
	if f == nil {
		return nil, fmt.Errorf("%w: hybrid agent client factory is nil", ErrInvalidConfig)
	}
	if strings.EqualFold(strings.TrimSpace(node.ConnectionMode), store.NodeConnectionModeReverse) {
		return f.reverseClientForNode(node)
	}
	if f.direct == nil {
		return nil, fmt.Errorf("%w: direct mTLS client factory is not configured", ErrInvalidConfig)
	}
	return f.direct.ClientForNode(node)
}

func (f *HybridClientFactory) reverseClientForNode(node store.Node) (AgentClient, error) {
	if f.tunnels == nil {
		return nil, fmt.Errorf("sync: node %q: %w", node.Name, ErrReverseTunnelUnavailable)
	}
	if node.ID <= 0 {
		return nil, fmt.Errorf("%w: reverse node id must be positive", ErrInvalidConfig)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if existing, ok := f.tunnelClients[node.ID]; ok {
		return existing, nil
	}
	nodeID := node.ID
	tunnels := f.tunnels
	client, err := newManagedTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return tunnels.DialContext(ctx, nodeID)
	}, f.timeout)
	if err != nil {
		return nil, fmt.Errorf("sync: create reverse tunnel client for node %q: %w", node.Name, err)
	}
	f.tunnelClients[nodeID] = client
	return client, nil
}

// EvictNode cancels active per-node RPC contexts and closes idle keep-alive connections
// for a reverse-tunnel node (invoked on tunnel disconnect/reconnect so HTTP/1.1 never
// attempts to reuse a closed yamux stream).
func (f *HybridClientFactory) EvictNode(nodeID int64) {
	if f == nil || nodeID <= 0 {
		return
	}
	f.mu.Lock()
	c := f.tunnelClients[nodeID]
	delete(f.tunnelClients, nodeID)
	f.mu.Unlock()
	if c != nil {
		c.revokeAndClose(fmt.Errorf("%w: tunnel node evicted", errClientReset))
	}
}

// Evict delegates direct agent_addr eviction to the underlying direct factory.
func (f *HybridClientFactory) Evict(addr string) {
	if f == nil || f.direct == nil {
		return
	}
	if evictor, ok := f.direct.(interface{ Evict(string) }); ok {
		evictor.Evict(addr)
	}
}

// ResetDirect closes all idle connections and evicts every cached direct-mode mTLS client.
func (f *HybridClientFactory) ResetDirect() {
	if f == nil || f.direct == nil {
		return
	}
	if resetter, ok := f.direct.(interface{ Reset() }); ok {
		resetter.Reset()
	}
}

// Close cancels active RPC contexts and releases idle connections across both direct
// and reverse-tunnel agent clients.
func (f *HybridClientFactory) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	clients := make([]*managedAgentClient, 0, len(f.tunnelClients))
	for id, c := range f.tunnelClients {
		clients = append(clients, c)
		delete(f.tunnelClients, id)
	}
	f.mu.Unlock()
	for _, c := range clients {
		c.revokeAndClose(errClientReset)
	}
	if closer, ok := f.direct.(interface{ Close() }); ok {
		closer.Close()
	}
}

// MinExpiryDays delegates mTLS client certificate expiry inspection to the direct factory.
func (f *HybridClientFactory) MinExpiryDays(now time.Time) *float64 {
	if f == nil || f.direct == nil {
		return nil
	}
	if provider, ok := f.direct.(interface{ MinExpiryDays(time.Time) *float64 }); ok {
		return provider.MinExpiryDays(now)
	}
	return nil
}

func nodeEndpointKey(node store.Node) string {
	if strings.EqualFold(strings.TrimSpace(node.ConnectionMode), store.NodeConnectionModeReverse) {
		return "reverse:" + strings.TrimSpace(node.AgentID)
	}
	return strings.TrimSpace(node.AgentAddr)
}
