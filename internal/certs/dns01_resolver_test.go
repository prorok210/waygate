package certs

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

type mockDNSAnswer struct {
	rcode        dnsmessage.RCode
	truncatedUDP bool
	txtChunks    [][]string
	cname        string
}

type mockAuthDNSServer struct {
	udpConn  net.PacketConn
	tcpLn    net.Listener
	udpAddr  string
	tcpAddr  string
	mu       sync.RWMutex
	records  map[string]mockDNSAnswer
	udpHits  atomic.Int32
	tcpHits  atomic.Int32
	sawRDSet atomic.Bool
	dropUDP  atomic.Bool
	wg       sync.WaitGroup
}

func startMockAuthDNSServer(t *testing.T) *mockAuthDNSServer {
	t.Helper()
	udpConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	s := &mockAuthDNSServer{
		udpConn: udpConn,
		tcpLn:   tcpLn,
		udpAddr: udpConn.LocalAddr().String(),
		tcpAddr: tcpLn.Addr().String(),
		records: make(map[string]mockDNSAnswer),
	}

	s.wg.Add(2)
	go s.serveUDP()
	go s.serveTCP()
	t.Cleanup(func() {
		_ = udpConn.Close()
		_ = tcpLn.Close()
		s.wg.Wait()
	})
	return s
}

func (s *mockAuthDNSServer) SetRecord(qname string, ans mockDNSAnswer) {
	s.mu.Lock()
	s.records[normalizeFQDN(qname)] = ans
	s.mu.Unlock()
}

func (s *mockAuthDNSServer) serveUDP() {
	defer s.wg.Done()
	buf := make([]byte, 4096)
	for {
		n, addr, err := s.udpConn.ReadFrom(buf)
		if err != nil {
			return
		}
		s.udpHits.Add(1)
		if s.dropUDP.Load() {
			continue
		}
		resp, ok := s.buildResponse(buf[:n], false)
		if ok {
			_, _ = s.udpConn.WriteTo(resp, addr)
		}
	}
}

func (s *mockAuthDNSServer) serveTCP() {
	defer s.wg.Done()
	for {
		conn, err := s.tcpLn.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer func() { _ = c.Close() }()
			var lenBuf [2]byte
			if _, err := io.ReadFull(c, lenBuf[:]); err != nil {
				return
			}
			qlen := int(binary.BigEndian.Uint16(lenBuf[:]))
			qbuf := make([]byte, qlen)
			if _, err := io.ReadFull(c, qbuf); err != nil {
				return
			}
			s.tcpHits.Add(1)
			resp, ok := s.buildResponse(qbuf, true)
			if !ok {
				return
			}
			out := make([]byte, 2+len(resp))
			binary.BigEndian.PutUint16(out[:2], uint16(len(resp)))
			copy(out[2:], resp)
			_, _ = c.Write(out)
		}(conn)
	}
}

func (s *mockAuthDNSServer) buildResponse(raw []byte, isTCP bool) ([]byte, bool) {
	var msg dnsmessage.Message
	if err := msg.Unpack(raw); err != nil || len(msg.Questions) == 0 {
		return nil, false
	}
	if msg.RecursionDesired {
		s.sawRDSet.Store(true)
	}
	q := msg.Questions[0]
	key := normalizeFQDN(q.Name.String())

	s.mu.RLock()
	ans, found := s.records[key]
	s.mu.RUnlock()

	resp := dnsmessage.Message{
		Header: dnsmessage.Header{
			ID:            msg.ID,
			Response:      true,
			Authoritative: true,
			RCode:         dnsmessage.RCodeNameError,
		},
		Questions: msg.Questions,
	}
	if found {
		resp.RCode = ans.rcode
		if !isTCP && ans.truncatedUDP {
			resp.Truncated = true
		} else {
			if ans.cname != "" {
				resp.Answers = append(resp.Answers, dnsmessage.Resource{
					Header: dnsmessage.ResourceHeader{
						Name:  q.Name,
						Type:  dnsmessage.TypeCNAME,
						Class: dnsmessage.ClassINET,
						TTL:   60,
					},
					Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(normalizeFQDN(ans.cname))},
				})
			}
			for _, chunks := range ans.txtChunks {
				resp.Answers = append(resp.Answers, dnsmessage.Resource{
					Header: dnsmessage.ResourceHeader{
						Name:  q.Name,
						Type:  dnsmessage.TypeTXT,
						Class: dnsmessage.ClassINET,
						TTL:   60,
					},
					Body: &dnsmessage.TXTResource{TXT: chunks},
				})
			}
		}
	}
	packed, err := resp.Pack()
	if err != nil {
		return nil, false
	}
	return packed, true
}

func TestAuthoritativeDNS01Resolver_MultiNSPropagationAndSplitBrain(t *testing.T) {
	ns1 := startMockAuthDNSServer(t)
	ns2 := startMockAuthDNSServer(t)

	ip1 := netip.MustParseAddr("192.0.2.10")
	ip2 := netip.MustParseAddr("192.0.2.11")
	addrMap := map[string]*mockAuthDNSServer{
		ip1.String(): ns1,
		ip2.String(): ns2,
	}

	resolver := &AuthoritativeDNS01Resolver{
		Port: 53,
		LookupNS: func(_ context.Context, zone string) ([]string, error) {
			if zone == "example.com." {
				return []string{"ns1.example.com.", "ns2.example.com."}, nil
			}
			return nil, errors.New("no NS at subzone")
		},
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			switch host {
			case "ns1.example.com":
				return []netip.Addr{ip1}, nil
			case "ns2.example.com":
				return []netip.Addr{ip2}, nil
			default:
				return nil, errors.New("unknown ns host")
			}
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			srv := addrMap[host]
			if srv == nil {
				return nil, errors.New("unexpected dns host")
			}
			var d net.Dialer
			if strings.HasPrefix(network, "tcp") {
				return d.DialContext(ctx, "tcp", srv.tcpAddr)
			}
			return d.DialContext(ctx, "udp", srv.udpAddr)
		},
	}

	qname := "_acme-challenge.sub.example.com"
	digest := "waygate-auth-dns01-digest-token"

	// 1. Both NS return NXDOMAIN -> reachable=true, propagated=false.
	prop, reach, err := resolver.CheckTXTPropagation(context.Background(), qname, digest)
	require.NoError(t, err)
	assert.True(t, reach)
	assert.False(t, prop)
	assert.False(t, ns1.sawRDSet.Load(), "authoritative DNS queries must send RD=0")

	// 2. Split-brain: NS1 has multi-chunk TXT digest, NS2 still returns NXDOMAIN -> must stay propagated=false.
	ns1.SetRecord(qname, mockDNSAnswer{
		rcode:     dnsmessage.RCodeSuccess,
		txtChunks: [][]string{{"waygate-auth-", "dns01-digest-token"}},
	})
	prop, reach, err = resolver.CheckTXTPropagation(context.Background(), qname, digest)
	require.NoError(t, err)
	assert.True(t, reach)
	assert.False(t, prop, "must wait until ALL authoritative nameservers serve the digest")

	// 3. NS2 receives the TXT record (with UDP truncation forcing TCP fallback) -> propagated=true!
	ns2.SetRecord(qname, mockDNSAnswer{
		rcode:        dnsmessage.RCodeSuccess,
		truncatedUDP: true,
		txtChunks:    [][]string{{"unrelated-txt"}, {digest}},
	})
	prop, reach, err = resolver.CheckTXTPropagation(context.Background(), qname, digest)
	require.NoError(t, err)
	assert.True(t, reach)
	assert.True(t, prop)
	assert.GreaterOrEqual(t, ns2.tcpHits.Load(), int32(1), "truncated UDP response must fall back to TCP")
}

func TestAuthoritativeDNS01Resolver_CNAMEDelegationAndEndToEndIssue(t *testing.T) {
	primaryNS := startMockAuthDNSServer(t)
	delegateNS := startMockAuthDNSServer(t)

	ipPrimary := netip.MustParseAddr("198.51.100.10")
	ipDelegate := netip.MustParseAddr("198.51.100.20")

	primaryNS.SetRecord("_acme-challenge.cname.example.com", mockDNSAnswer{
		rcode: dnsmessage.RCodeSuccess,
		cname: "token-box.delegate.example.com.",
	})

	resolver := &AuthoritativeDNS01Resolver{
		Port: 53,
		LookupNS: func(_ context.Context, zone string) ([]string, error) {
			switch zone {
			case "delegate.example.com.":
				return []string{"ns.delegate.example.com."}, nil
			case "example.com.":
				return []string{"ns.example.com."}, nil
			default:
				return nil, errors.New("no NS")
			}
		},
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			switch host {
			case "ns.example.com":
				return []netip.Addr{ipPrimary}, nil
			case "ns.delegate.example.com":
				return []netip.Addr{ipDelegate}, nil
			default:
				return nil, errors.New("unknown host")
			}
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			target := primaryNS
			if host == ipDelegate.String() {
				target = delegateNS
			}
			var d net.Dialer
			if strings.HasPrefix(network, "tcp") {
				return d.DialContext(ctx, "tcp", target.tcpAddr)
			}
			return d.DialContext(ctx, "udp", target.udpAddr)
		},
	}

	st, box := openTestBoxAndStore(t)
	srv := newMockACMEServer(t)
	txtProv := newMemTXTProvider()

	// Publish TXT onto delegated authoritative NS asynchronously to simulate real propagation lag.
	go func() {
		for range 50 {
			txtProv.mu.Lock()
			val := txtProv.records["_acme-challenge.cname.example.com"]
			txtProv.mu.Unlock()
			if val != "" {
				time.Sleep(15 * time.Millisecond)
				delegateNS.SetRecord("token-box.delegate.example.com", mockDNSAnswer{
					rcode:     dnsmessage.RCodeSuccess,
					txtChunks: [][]string{{val}},
				})
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	mgr, err := NewManager(Config{
		Store:                  st,
		Box:                    box,
		DirectoryURL:           srv.srv.URL + "/directory",
		HTTPClient:             srv.srv.Client(),
		DNSChecker:             resolver,
		DNSPropagationTimeout:  2 * time.Second,
		DNSPropagationInterval: 10 * time.Millisecond,
		DNSPropagationWait:     5 * time.Millisecond,
	})
	require.NoError(t, err)

	issued, err := mgr.Issue(context.Background(), IssueRequest{
		Domain:      "cname.example.com",
		Provider:    ProviderLetsEncrypt,
		Email:       "ops@example.com",
		Mode:        ModeDNS01,
		DNSProvider: txtProv,
	})
	require.NoError(t, err)
	assert.Contains(t, issued.CertPEM, "BEGIN CERTIFICATE")
	issued.ZeroKey()
	assert.GreaterOrEqual(t, delegateNS.udpHits.Load(), int32(1))
}

func TestAuthoritativeDNS01Resolver_MultiNSCNAMEAndSplitBrainDisagreement(t *testing.T) {
	ns1 := startMockAuthDNSServer(t)
	ns2 := startMockAuthDNSServer(t)
	delegateNS := startMockAuthDNSServer(t)

	ip1 := netip.MustParseAddr("192.0.2.31")
	ip2 := netip.MustParseAddr("192.0.2.32")
	ipDel := netip.MustParseAddr("198.51.100.33")
	servers := map[string]*mockAuthDNSServer{
		ip1.String():   ns1,
		ip2.String():   ns2,
		ipDel.String(): delegateNS,
	}

	qname := "_acme-challenge.multi-cname.example.com"
	target := "acme-box.delegate.example.com."
	digest := "multi-ns-cname-digest-ok"

	ns1.SetRecord(qname, mockDNSAnswer{rcode: dnsmessage.RCodeSuccess, cname: target})
	ns2.SetRecord(qname, mockDNSAnswer{rcode: dnsmessage.RCodeSuccess, cname: target})
	delegateNS.SetRecord(target, mockDNSAnswer{
		rcode:     dnsmessage.RCodeSuccess,
		txtChunks: [][]string{{digest}},
	})

	resolver := &AuthoritativeDNS01Resolver{
		Port: 53,
		LookupNS: func(_ context.Context, zone string) ([]string, error) {
			switch zone {
			case "delegate.example.com.":
				return []string{"ns.delegate.example.com."}, nil
			case "example.com.":
				return []string{"ns1.example.com.", "ns2.example.com."}, nil
			default:
				return nil, errors.New("no NS")
			}
		},
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			switch host {
			case "ns1.example.com":
				return []netip.Addr{ip1}, nil
			case "ns2.example.com":
				return []netip.Addr{ip2}, nil
			case "ns.delegate.example.com":
				return []netip.Addr{ipDel}, nil
			default:
				return nil, errors.New("unknown host")
			}
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			srv := servers[host]
			if srv == nil {
				return nil, errors.New("unexpected host")
			}
			var d net.Dialer
			if strings.HasPrefix(network, "tcp") {
				return d.DialContext(ctx, "tcp", srv.tcpAddr)
			}
			return d.DialContext(ctx, "udp", srv.udpAddr)
		},
	}

	// 1. Both primary NS agree on the same CNAME delegation -> follows CNAME and succeeds.
	prop, reach, err := resolver.CheckTXTPropagation(context.Background(), qname, digest)
	require.NoError(t, err)
	assert.True(t, reach)
	assert.True(t, prop, "matching CNAME across >=2 authoritative NS must propagate cleanly")

	// 2. Split-brain: NS2 points to a different CNAME target -> must NOT report propagated.
	ns2.SetRecord(qname, mockDNSAnswer{rcode: dnsmessage.RCodeSuccess, cname: "other-box.delegate.example.com."})
	prop, reach, err = resolver.CheckTXTPropagation(context.Background(), qname, digest)
	require.NoError(t, err)
	assert.True(t, reach)
	assert.False(t, prop, "split-brain disagreeing CNAMEs across authoritative NS must not report propagated")
}

func TestAuthoritativeDNS01Resolver_SilentUDPDropFallsBackToTCP(t *testing.T) {
	ns := startMockAuthDNSServer(t)
	ns.dropUDP.Store(true)

	qname := "_acme-challenge.udp-drop.example.com"
	digest := "tcp-fallback-after-udp-drop"
	ns.SetRecord(qname, mockDNSAnswer{
		rcode:     dnsmessage.RCodeSuccess,
		txtChunks: [][]string{{digest}},
	})

	ipNS := netip.MustParseAddr("203.0.113.53")
	resolver := &AuthoritativeDNS01Resolver{
		Port:         53,
		QueryTimeout: 200 * time.Millisecond,
		LookupNS: func(_ context.Context, zone string) ([]string, error) {
			if zone == "example.com." {
				return []string{"ns1.example.com."}, nil
			}
			return nil, errors.New("no NS")
		},
		LookupIP: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{ipNS}, nil
		},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			if strings.HasPrefix(network, "tcp") {
				return d.DialContext(ctx, "tcp", ns.tcpAddr)
			}
			return d.DialContext(ctx, "udp", ns.udpAddr)
		},
	}

	prop, reach, err := resolver.CheckTXTPropagation(context.Background(), qname, digest)
	require.NoError(t, err)
	assert.True(t, reach)
	assert.True(t, prop, "silent UDP drop must leave remaining timeout budget for TCP fallback")
	assert.GreaterOrEqual(t, ns.udpHits.Load(), int32(1))
	assert.GreaterOrEqual(t, ns.tcpHits.Load(), int32(1))
}

func TestAuthoritativeDNS01Resolver_SkipsPrivateAndSpecialNSIPs(t *testing.T) {
	candidates := []netip.Addr{
		netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("::1"),
		netip.MustParseAddr("10.0.0.53"),
		netip.MustParseAddr("172.16.0.53"),
		netip.MustParseAddr("192.168.1.53"),
		netip.MustParseAddr("169.254.169.254"),
		netip.MustParseAddr("fe80::1"),
		netip.MustParseAddr("100.64.0.1"),
		netip.MustParseAddr("fd00:db8::53"),
		netip.MustParseAddr("224.0.0.1"),
		netip.MustParseAddr("0.0.0.0"),
		netip.MustParseAddr("::"),
		netip.MustParseAddr("192.0.2.53"),
		netip.MustParseAddr("2001:db8::53"),
	}
	selected := selectAuthoritativeIPs(candidates, 4)
	assert.Equal(t, []netip.Addr{
		netip.MustParseAddr("192.0.2.53"),
		netip.MustParseAddr("2001:db8::53"),
	}, selected)

	var dialCalls atomic.Int32
	resolver := &AuthoritativeDNS01Resolver{
		Port: 53,
		LookupNS: func(_ context.Context, zone string) ([]string, error) {
			if zone == "example.com." {
				return []string{"ns-private.example.com."}, nil
			}
			return nil, errors.New("no NS")
		},
		LookupIP: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{
				netip.MustParseAddr("127.0.0.1"),
				netip.MustParseAddr("10.250.0.10"),
				netip.MustParseAddr("169.254.169.254"),
				netip.MustParseAddr("100.64.1.1"),
			}, nil
		},
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			dialCalls.Add(1)
			return nil, errors.New("must never dial private or special NS IP")
		},
	}

	prop, reach, err := resolver.CheckTXTPropagation(context.Background(), "_acme-challenge.ssrf.example.com", "digest")
	require.NoError(t, err)
	assert.False(t, prop)
	assert.False(t, reach)
	assert.Equal(t, int32(0), dialCalls.Load(), "private/special NS IPs must never be dialed")
}
