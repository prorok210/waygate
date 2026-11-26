package ipmgmt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultProbeTimeout bounds a single TCP+TLS/REALITY probe attempt.
	DefaultProbeTimeout = 5 * time.Second
	// DefaultMonitorInterval is the default periodic monitoring cadence.
	DefaultMonitorInterval = 30 * time.Second
	// DefaultFailureThreshold is the default consecutive failure count before
	// declaring an IP degraded.
	DefaultFailureThreshold = 3
	// DefaultMonitorConcurrency bounds concurrent probes in Monitor.RunOnce.
	DefaultMonitorConcurrency = 8
)

// DialContextFunc dials a network address; injectable for unit tests.
type DialContextFunc func(ctx context.Context, network, address string) (net.Conn, error)

// ProbeTarget specifies a single node IP endpoint to probe.
type ProbeTarget struct {
	NodeID   int64
	NodeName string
	IP       string
	Family   string // optional; derived from IP if empty ("ipv4" | "ipv6")
	Port     int    // defaults to DefaultProbePort (443) when 0
	SNI      string // when non-empty, executes TLS/REALITY ClientHello handshake after TCP connect
}

// CheckResult captures the outcome of one IPv4 or IPv6 health check.
// Fields map directly to the SQLite ip_checks table.
type CheckResult struct {
	NodeID    int64     `json:"node_id"`
	IP        string    `json:"ip"`
	Family    string    `json:"family"`
	Port      int       `json:"port"`
	OK        bool      `json:"ok"`
	RTTMs     int64     `json:"rtt_ms"`
	Detail    string    `json:"detail"`
	CheckedAt time.Time `json:"checked_at"`
}

// Prober probes a single IP endpoint and returns a structured CheckResult.
type Prober interface {
	Probe(ctx context.Context, target ProbeTarget) CheckResult
}

// CheckStore persists IP health check results (backed by ip_checks in waygated).
type CheckStore interface {
	RecordIPCheck(ctx context.Context, result CheckResult) error
}

// DegradationEvent describes a degradation or recovery transition for a node IP.
type DegradationEvent struct {
	NodeID              int64
	NodeName            string
	IP                  string
	Family              string
	Port                int
	ConsecutiveFailures int
	Degraded            bool
	LastResult          CheckResult
}

// DegradationHandler receives IP degradation and recovery callbacks for alert integration.
type DegradationHandler func(ctx context.Context, event DegradationEvent)

// MonitoredNode describes the public IPs and probe settings of one cluster node.
type MonitoredNode struct {
	ID         int64
	Name       string
	PublicIPv4 string
	PublicIPv6 string
	Port       int    // defaults to DefaultProbePort (443) when 0
	SNI        string // REALITY / TLS SNI (optional; empty performs TCP-only probe)
	Enabled    bool
}

// NodeListProvider supplies the current list of nodes to monitor on each tick.
type NodeListProvider func(ctx context.Context) ([]MonitoredNode, error)

// NetProberConfig configures NetProber.
type NetProberConfig struct {
	Timeout       time.Duration
	DefaultSNI    string
	MinTLSVersion uint16          // defaults to tls.VersionTLS12
	RootCAs       *x509.CertPool  // nil uses system roots; tests supply ephemeral CA
	DialContext   DialContextFunc // nil uses net.Dialer{Timeout}.DialContext
	Now           func() time.Time
}

// NetProber executes TCP connect + TLS/REALITY ClientHello handshake probes.
type NetProber struct {
	timeout       time.Duration
	defaultSNI    string
	minTLSVersion uint16
	rootCAs       *x509.CertPool
	dialContext   DialContextFunc
	now           func() time.Time
}

// NewNetProber constructs a NetProber with safe defaults.
func NewNetProber(cfg NetProberConfig) (*NetProber, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultProbeTimeout
	}
	minVer := cfg.MinTLSVersion
	if minVer == 0 {
		minVer = tls.VersionTLS12
	}
	if minVer < tls.VersionTLS12 {
		return nil, fmt.Errorf("%w: MinTLSVersion must be >= TLS 1.2", ErrInvalidConfig)
	}
	defaultSNI := strings.TrimSpace(cfg.DefaultSNI)
	if defaultSNI != "" {
		norm, err := ValidateFQDN(defaultSNI)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid DefaultSNI: %w", ErrInvalidConfig, err)
		}
		defaultSNI = norm
	}
	dialFn := cfg.DialContext
	if dialFn == nil {
		d := &net.Dialer{Timeout: timeout}
		dialFn = d.DialContext
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &NetProber{
		timeout:       timeout,
		defaultSNI:    defaultSNI,
		minTLSVersion: minVer,
		rootCAs:       cfg.RootCAs,
		dialContext:   dialFn,
		now:           nowFn,
	}, nil
}

// Probe performs a fail-closed TCP connect probe and, when SNI is configured,
// a TLS/REALITY ClientHello handshake probe against target.
func (p *NetProber) Probe(ctx context.Context, target ProbeTarget) CheckResult {
	port := target.Port
	if port == 0 {
		port = DefaultProbePort
	}
	res := CheckResult{
		NodeID:    target.NodeID,
		IP:        strings.TrimSpace(target.IP),
		Family:    target.Family,
		Port:      port,
		OK:        false,
		CheckedAt: p.now().UTC(),
	}

	addr, family, sni, ok := p.validateProbeTarget(target, port, &res)
	if !ok {
		return res
	}

	probeCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	network := "tcp4"
	if family == FamilyIPv6 {
		network = "tcp6"
	}

	start := time.Now()
	conn, err := p.dialContext(probeCtx, network, joinIPPort(addr.String(), port))
	if err != nil {
		res.RTTMs = time.Since(start).Milliseconds()
		res.Detail = fmt.Sprintf("tcp connect failed: %s", sanitizeString(err.Error()))
		return res
	}
	defer func() { _ = conn.Close() }()

	if deadline, hasDeadline := probeCtx.Deadline(); hasDeadline {
		_ = conn.SetDeadline(deadline)
	}
	if sni == "" {
		res.RTTMs = time.Since(start).Milliseconds()
		res.OK = true
		res.Detail = "tcp ok"
		return res
	}

	p.probeTLSHandshake(probeCtx, conn, sni, start, &res)
	return res
}

func (p *NetProber) validateProbeTarget(target ProbeTarget, port int, res *CheckResult) (netip.Addr, string, string, bool) {
	if err := ValidatePort(port); err != nil {
		res.Detail = err.Error()
		return netip.Addr{}, "", "", false
	}

	addr, family, err := ValidatePublicIP(target.IP)
	if err != nil {
		res.Detail = err.Error()
		return netip.Addr{}, "", "", false
	}
	if target.Family != "" && target.Family != family {
		res.Detail = fmt.Sprintf("ip family mismatch: expected %s, got %s", target.Family, family)
		return netip.Addr{}, "", "", false
	}
	res.IP = addr.String()
	res.Family = family

	sni := strings.TrimSpace(target.SNI)
	if sni == "" {
		sni = p.defaultSNI
	}
	if sni != "" {
		norm, err := ValidateFQDN(sni)
		if err != nil {
			res.Detail = fmt.Sprintf("invalid SNI: %v", err)
			return netip.Addr{}, "", "", false
		}
		sni = norm
	}
	return addr, family, sni, true
}

func (p *NetProber) probeTLSHandshake(ctx context.Context, conn net.Conn, sni string, start time.Time, res *CheckResult) {
	tlsCfg := &tls.Config{
		ServerName: sni,
		MinVersion: p.minTLSVersion,
		RootCAs:    p.rootCAs,
	}
	tlsConn := tls.Client(conn, tlsCfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		res.RTTMs = time.Since(start).Milliseconds()
		res.Detail = fmt.Sprintf("tls handshake failed (sni=%s): %s", sni, sanitizeString(err.Error()))
		return
	}
	state := tlsConn.ConnectionState()
	res.RTTMs = time.Since(start).Milliseconds()
	res.OK = true
	res.Detail = fmt.Sprintf("tls %s ok (sni=%s)", tlsVersionName(state.Version), sni)
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS13:
		return "1.3"
	case tls.VersionTLS12:
		return "1.2"
	default:
		return fmt.Sprintf("0x%04x", v)
	}
}

type ipFailureKey struct {
	nodeID int64
	ip     string
}

type ipFailureState struct {
	consecutiveFailures int
	degraded            bool
}

// MonitorConfig configures the periodic IP health Monitor.
type MonitorConfig struct {
	Prober           Prober
	Store            CheckStore
	OnDegradation    DegradationHandler
	Interval         time.Duration
	FailureThreshold int
	Concurrency      int
}

// Monitor runs IPv4/IPv6 health probes, persists results, tracks consecutive
// failures per (node_id, ip), and invokes DegradationHandler on state changes.
type Monitor struct {
	prober           Prober
	store            CheckStore
	onDegradation    DegradationHandler
	interval         time.Duration
	failureThreshold int
	concurrency      int

	mu       sync.Mutex
	failures map[ipFailureKey]*ipFailureState
}

// NewMonitor constructs a Monitor with fail-closed validation.
func NewMonitor(cfg MonitorConfig) (*Monitor, error) {
	if cfg.Prober == nil {
		return nil, fmt.Errorf("%w: Prober is required", ErrInvalidConfig)
	}
	interval := cfg.Interval
	if interval <= 0 {
		interval = DefaultMonitorInterval
	}
	threshold := cfg.FailureThreshold
	if threshold <= 0 {
		threshold = DefaultFailureThreshold
	}
	concurrency := cfg.Concurrency
	if concurrency <= 0 {
		concurrency = DefaultMonitorConcurrency
	}
	return &Monitor{
		prober:           cfg.Prober,
		store:            cfg.Store,
		onDegradation:    cfg.OnDegradation,
		interval:         interval,
		failureThreshold: threshold,
		concurrency:      concurrency,
		failures:         make(map[ipFailureKey]*ipFailureState),
	}, nil
}

// ConsecutiveFailures returns the current consecutive failure count for (nodeID, ip).
func (m *Monitor) ConsecutiveFailures(nodeID int64, ip string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.failures[ipFailureKey{nodeID: nodeID, ip: strings.TrimSpace(ip)}]
	if !ok {
		return 0
	}
	return st.consecutiveFailures
}

// IsDegraded reports whether (nodeID, ip) is currently in a degraded state.
func (m *Monitor) IsDegraded(nodeID int64, ip string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.failures[ipFailureKey{nodeID: nodeID, ip: strings.TrimSpace(ip)}]
	return ok && st.degraded
}

// ResetTarget clears tracked failure state for a retired (nodeID, ip) pair.
func (m *Monitor) ResetTarget(nodeID int64, ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.failures, ipFailureKey{nodeID: nodeID, ip: strings.TrimSpace(ip)})
}

// CheckNode probes all configured public IPv4/IPv6 addresses of a single node.
func (m *Monitor) CheckNode(ctx context.Context, node MonitoredNode) ([]CheckResult, error) {
	return m.RunOnce(ctx, []MonitoredNode{node})
}

// RunOnce probes all enabled nodes concurrently (bounded by Concurrency),
// records results via CheckStore, updates consecutive failure counters, and
// invokes DegradationHandler on degradation/recovery transitions.
func (m *Monitor) RunOnce(ctx context.Context, nodes []MonitoredNode) ([]CheckResult, error) {
	targets := buildProbeTargets(nodes)
	if len(targets) == 0 {
		return nil, nil
	}

	results, completed := m.probeTargetsConcurrently(ctx, targets)
	recorded, storeErrs := m.recordProbeResults(ctx, targets, results, completed)

	if len(storeErrs) > 0 {
		return recorded, errors.Join(storeErrs...)
	}
	if err := ctx.Err(); err != nil && len(recorded) < len(targets) {
		return recorded, err
	}
	return recorded, nil
}

func (m *Monitor) probeTargetsConcurrently(ctx context.Context, targets []ProbeTarget) ([]CheckResult, []bool) {
	results := make([]CheckResult, len(targets))
	completed := make([]bool, len(targets))
	sem := make(chan struct{}, m.concurrency)
	var wg sync.WaitGroup

	for i, target := range targets {
		wg.Add(1)
		go func(idx int, tgt ProbeTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			if ctx.Err() != nil {
				return
			}
			res := m.prober.Probe(ctx, tgt)
			if ctx.Err() != nil {
				return
			}
			results[idx] = res
			completed[idx] = true
		}(i, target)
	}
	wg.Wait()
	return results, completed
}

func (m *Monitor) recordProbeResults(ctx context.Context, targets []ProbeTarget, results []CheckResult, completed []bool) ([]CheckResult, []error) {
	var (
		recorded  []CheckResult
		storeErrs []error
	)
	for i, done := range completed {
		if !done {
			continue
		}
		res := results[i]
		recorded = append(recorded, res)
		if m.store != nil {
			if err := m.store.RecordIPCheck(ctx, res); err != nil {
				storeErrs = append(storeErrs, fmt.Errorf("record ip check node=%d ip=%s: %w", res.NodeID, res.IP, err))
			}
		}
		if event, shouldNotify := m.updateFailureState(targets[i], res); shouldNotify && m.onDegradation != nil {
			m.onDegradation(ctx, event)
		}
	}
	return recorded, storeErrs
}

// Run executes RunOnce periodically until ctx is canceled.
func (m *Monitor) Run(ctx context.Context, listNodes NodeListProvider) error {
	if listNodes == nil {
		return fmt.Errorf("%w: NodeListProvider is required", ErrInvalidConfig)
	}
	runCycle := func() {
		nodes, err := listNodes(ctx)
		if err != nil {
			return
		}
		_, _ = m.RunOnce(ctx, nodes)
	}

	runCycle()

	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			runCycle()
		}
	}
}

func (m *Monitor) updateFailureState(target ProbeTarget, res CheckResult) (DegradationEvent, bool) {
	key := ipFailureKey{nodeID: target.NodeID, ip: res.IP}
	if key.ip == "" {
		key.ip = strings.TrimSpace(target.IP)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	st, ok := m.failures[key]
	if !ok {
		st = &ipFailureState{}
		m.failures[key] = st
	}

	if res.OK {
		wasDegraded := st.degraded
		st.consecutiveFailures = 0
		st.degraded = false
		if wasDegraded {
			return DegradationEvent{
				NodeID:              target.NodeID,
				NodeName:            target.NodeName,
				IP:                  key.ip,
				Family:              res.Family,
				Port:                res.Port,
				ConsecutiveFailures: 0,
				Degraded:            false,
				LastResult:          res,
			}, true
		}
		return DegradationEvent{}, false
	}

	st.consecutiveFailures++
	if !st.degraded && st.consecutiveFailures >= m.failureThreshold {
		st.degraded = true
		return DegradationEvent{
			NodeID:              target.NodeID,
			NodeName:            target.NodeName,
			IP:                  key.ip,
			Family:              res.Family,
			Port:                res.Port,
			ConsecutiveFailures: st.consecutiveFailures,
			Degraded:            true,
			LastResult:          res,
		}, true
	}
	return DegradationEvent{}, false
}

func buildProbeTargets(nodes []MonitoredNode) []ProbeTarget {
	var targets []ProbeTarget
	for _, n := range nodes {
		if !n.Enabled {
			continue
		}
		port := n.Port
		if port == 0 {
			port = DefaultProbePort
		}
		if ip := strings.TrimSpace(n.PublicIPv4); ip != "" {
			targets = append(targets, ProbeTarget{
				NodeID:   n.ID,
				NodeName: n.Name,
				IP:       ip,
				Family:   FamilyIPv4,
				Port:     port,
				SNI:      n.SNI,
			})
		}
		if ip := strings.TrimSpace(n.PublicIPv6); ip != "" {
			targets = append(targets, ProbeTarget{
				NodeID:   n.ID,
				NodeName: n.Name,
				IP:       ip,
				Family:   FamilyIPv6,
				Port:     port,
				SNI:      n.SNI,
			})
		}
	}
	return targets
}
