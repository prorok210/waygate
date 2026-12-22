package certs

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	maxAuthoritativeNSHosts   = 6
	maxAuthoritativeNSIPs     = 2
	maxDNS01CNAMEHops         = 5
	dnsEDNSUDPPayloadBytes    = 1232
	defaultAuthDNSQueryWindow = 3 * time.Second
)

// ErrAuthoritativeNSUnavailable indicates no authoritative nameservers could be discovered or reached.
var ErrAuthoritativeNSUnavailable = errors.New("certs: authoritative nameservers unavailable")

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// NSLookupFunc returns authoritative NS hostnames for a zone name.
type NSLookupFunc func(ctx context.Context, zone string) ([]string, error)

// IPLookupFunc resolves IP addresses for an authoritative nameserver hostname.
type IPLookupFunc func(ctx context.Context, host string) ([]netip.Addr, error)

// DNSDialFunc dials an authoritative DNS server (udp or tcp) at host:port.
type DNSDialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// AuthoritativeDNS01Resolver queries a domain's authoritative nameservers directly on
// port 53 (UDP with automatic TCP fallback) to verify DNS-01 TXT propagation without
// relying on potentially negative-cached NXDOMAIN answers from local stub resolvers.
type AuthoritativeDNS01Resolver struct {
	LookupNS     NSLookupFunc
	LookupIP     IPLookupFunc
	DialContext  DNSDialFunc
	Port         int
	QueryTimeout time.Duration
}

// NewAuthoritativeDNS01Resolver creates an authoritative NS resolver using standard
// network NS/IP discovery and direct wire-format DNS queries to port 53.
func NewAuthoritativeDNS01Resolver() *AuthoritativeDNS01Resolver {
	var dialer net.Dialer
	return &AuthoritativeDNS01Resolver{
		LookupNS:    defaultLookupNS,
		LookupIP:    defaultLookupIPs,
		DialContext: dialer.DialContext,
		Port:        53,
	}
}

// CheckTXTPropagation queries all discovered authoritative nameservers for fqdn (following
// CNAME delegations when present) and checks whether expectedDigest is served.
//
// Returns:
//   - propagated=true, reachable=true when every responding authoritative NS serves
//     expectedDigest (and at least one NS responded with zero missing/stale NS answers).
//   - propagated=false, reachable=true when at least one authoritative NS answered
//     NXDOMAIN or NOERROR without expectedDigest.
//   - propagated=false, reachable=false when no authoritative NS could be reached.
func (r *AuthoritativeDNS01Resolver) CheckTXTPropagation(
	ctx context.Context,
	fqdn, expectedDigest string,
) (propagated bool, reachable bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	return r.checkTXTWithCNAME(ctx, normalizeFQDN(fqdn), expectedDigest, 0, make(map[string]struct{}))
}

type nsTXTSummary struct {
	responded int
	matched   int
	missing   int
	cnameNext string
}

func (r *AuthoritativeDNS01Resolver) checkTXTWithCNAME(
	ctx context.Context,
	qname, expectedDigest string,
	depth int,
	visited map[string]struct{},
) (propagated bool, reachable bool, err error) {
	if depth > maxDNS01CNAMEHops {
		return false, true, fmt.Errorf("dns-01 CNAME chain exceeded %d hops for %s", maxDNS01CNAMEHops, qname)
	}
	if _, seen := visited[qname]; seen {
		return false, true, fmt.Errorf("dns-01 CNAME loop detected at %s", qname)
	}
	visited[qname] = struct{}{}

	nsAddrs, err := r.discoverAuthoritativeAddrs(ctx, qname)
	if err != nil {
		if ctx.Err() != nil {
			return false, false, ctx.Err()
		}
		return false, false, nil
	}

	summary, err := r.queryAuthoritativeSet(ctx, nsAddrs, qname, expectedDigest)
	if err != nil {
		return false, false, err
	}
	if summary.responded == 0 {
		return false, false, nil
	}
	if summary.missing == 0 && summary.matched == summary.responded {
		return true, true, nil
	}
	if summary.cnameNext != "" && summary.missing == 0 {
		return r.checkTXTWithCNAME(ctx, summary.cnameNext, expectedDigest, depth+1, visited)
	}
	return false, true, nil
}

func (r *AuthoritativeDNS01Resolver) queryAuthoritativeSet(
	ctx context.Context,
	nsAddrs [][]netip.Addr,
	qname, expectedDigest string,
) (nsTXTSummary, error) {
	var out nsTXTSummary
	for _, addrs := range nsAddrs {
		if ctx.Err() != nil {
			return nsTXTSummary{}, ctx.Err()
		}
		res, qerr := r.queryNSHostTXT(ctx, addrs, qname)
		if qerr != nil {
			continue
		}
		out.responded++
		switch {
		case containsTXTDigest(res.txts, expectedDigest):
			out.matched++
		case res.cname != "":
			next := normalizeFQDN(res.cname)
			if out.cnameNext == "" {
				out.cnameNext = next
			} else if out.cnameNext != next {
				out.missing++
			}
		default:
			out.missing++
		}
	}
	return out, nil
}

// discoverAuthoritativeAddrs walks labels upward from qname to find authoritative NS records
// and resolves each NS host to a slice of candidate IP addresses.
func (r *AuthoritativeDNS01Resolver) discoverAuthoritativeAddrs(ctx context.Context, qname string) ([][]netip.Addr, error) {
	lookupNS := r.LookupNS
	if lookupNS == nil {
		lookupNS = defaultLookupNS
	}
	lookupIP := r.LookupIP
	if lookupIP == nil {
		lookupIP = defaultLookupIPs
	}

	nsHosts, err := discoverNSHosts(ctx, lookupNS, qname)
	if err != nil || len(nsHosts) == 0 {
		return nil, ErrAuthoritativeNSUnavailable
	}

	var perNS [][]netip.Addr
	for _, host := range nsHosts {
		if len(perNS) >= maxAuthoritativeNSHosts {
			break
		}
		ips, ierr := lookupIP(ctx, host)
		if ierr != nil || len(ips) == 0 {
			continue
		}
		clean := selectAuthoritativeIPs(ips, maxAuthoritativeNSIPs)
		if len(clean) > 0 {
			perNS = append(perNS, clean)
		}
	}
	if len(perNS) == 0 {
		return nil, ErrAuthoritativeNSUnavailable
	}
	return perNS, nil
}

func discoverNSHosts(ctx context.Context, lookupNS NSLookupFunc, qname string) ([]string, error) {
	trimmed := strings.TrimSuffix(qname, ".")
	labels := strings.Split(trimmed, ".")
	if len(labels) < 2 {
		return nil, ErrAuthoritativeNSUnavailable
	}
	for i := 0; i <= len(labels)-2; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		candidate := strings.Join(labels[i:], ".") + "."
		hosts, err := lookupNS(ctx, candidate)
		if err != nil || len(hosts) == 0 {
			continue
		}
		deduped := dedupeNSHosts(hosts)
		if len(deduped) > 0 {
			return deduped, nil
		}
	}
	return nil, ErrAuthoritativeNSUnavailable
}

func dedupeNSHosts(hosts []string) []string {
	seen := make(map[string]struct{}, len(hosts))
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		norm := NormalizeDomain(h)
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

func isPublicAuthoritativeIP(u netip.Addr) bool {
	if !u.IsValid() || u.Zone() != "" {
		return false
	}
	if !u.IsGlobalUnicast() || u.IsUnspecified() || u.IsLoopback() || u.IsPrivate() ||
		u.IsLinkLocalUnicast() || u.IsLinkLocalMulticast() || u.IsMulticast() || u.IsInterfaceLocalMulticast() {
		return false
	}
	return !cgnatPrefix.Contains(u)
}

func selectAuthoritativeIPs(ips []netip.Addr, limit int) []netip.Addr {
	var v4, v6 []netip.Addr
	for _, ip := range ips {
		u := ip.Unmap()
		if !isPublicAuthoritativeIP(u) {
			continue
		}
		if u.Is4() {
			v4 = append(v4, u)
		} else {
			v6 = append(v6, u)
		}
	}
	ordered := make([]netip.Addr, 0, len(v4)+len(v6))
	ordered = append(ordered, v4...)
	ordered = append(ordered, v6...)
	if len(ordered) > limit {
		return ordered[:limit]
	}
	return ordered
}

type dnsTXTResult struct {
	txts  []string
	cname string
}

func (r *AuthoritativeDNS01Resolver) queryNSHostTXT(
	ctx context.Context,
	addrs []netip.Addr,
	qname string,
) (dnsTXTResult, error) {
	port := r.Port
	if port <= 0 {
		port = 53
	}
	var lastErr error
	for _, ip := range addrs {
		addr := net.JoinHostPort(ip.String(), fmt.Sprintf("%d", port))
		res, err := r.queryServerTXT(ctx, addr, qname)
		if err == nil {
			return res, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = ErrAuthoritativeNSUnavailable
	}
	return dnsTXTResult{}, lastErr
}

func (r *AuthoritativeDNS01Resolver) queryServerTXT(ctx context.Context, addr, qname string) (dnsTXTResult, error) {
	id, packet, err := buildTXTQueryPacket(qname)
	if err != nil {
		return dnsTXTResult{}, err
	}
	window := r.QueryTimeout
	if window <= 0 {
		window = defaultAuthDNSQueryWindow
	}
	udpWindow := max(window/2, 10*time.Millisecond)
	udpCtx, udpCancel := context.WithTimeout(ctx, udpWindow)
	rawResp, truncated, udpErr := r.exchangeUDP(udpCtx, addr, packet)
	udpCancel()
	if udpErr == nil && !truncated {
		res, perr := parseTXTResponse(rawResp, id, qname)
		if perr == nil {
			return res, nil
		}
		udpErr = perr
	}
	if ctx.Err() != nil {
		return dnsTXTResult{}, ctx.Err()
	}

	tcpWindow := max(window-udpWindow, udpWindow)
	tcpCtx, tcpCancel := context.WithTimeout(ctx, tcpWindow)
	rawTCP, tcpErr := r.exchangeTCP(tcpCtx, addr, packet)
	tcpCancel()
	if tcpErr != nil {
		if udpErr != nil {
			return dnsTXTResult{}, udpErr
		}
		return dnsTXTResult{}, tcpErr
	}
	return parseTXTResponse(rawTCP, id, qname)
}

func (r *AuthoritativeDNS01Resolver) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	if r.DialContext != nil {
		return r.DialContext(ctx, network, addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

func (r *AuthoritativeDNS01Resolver) exchangeUDP(ctx context.Context, addr string, packet []byte) ([]byte, bool, error) {
	conn, err := r.dial(ctx, "udp", addr)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = conn.Close() }()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := conn.Write(packet); err != nil {
		return nil, false, err
	}

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, false, err
	}
	resp := buf[:n]
	var p dnsmessage.Parser
	hdr, err := p.Start(resp)
	if err != nil {
		return nil, false, err
	}
	return resp, hdr.Truncated, nil
}

func (r *AuthoritativeDNS01Resolver) exchangeTCP(ctx context.Context, addr string, packet []byte) ([]byte, error) {
	conn, err := r.dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	pktLen := len(packet)
	if pktLen > 0xffff {
		return nil, errors.New("dns query packet exceeds TCP framing limit")
	}
	framed := make([]byte, 2+pktLen)
	framed[0] = byte((pktLen >> 8) & 0xff)
	framed[1] = byte(pktLen & 0xff)
	copy(framed[2:], packet)
	if _, err := conn.Write(framed); err != nil {
		return nil, err
	}

	var lenBuf [2]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return nil, err
	}
	respLen := int(binary.BigEndian.Uint16(lenBuf[:]))
	if respLen <= 0 || respLen > 65535 {
		return nil, errors.New("invalid DNS TCP response length")
	}
	resp := make([]byte, respLen)
	if _, err := io.ReadFull(conn, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func buildTXTQueryPacket(qname string) (uint16, []byte, error) {
	name, err := dnsmessage.NewName(normalizeFQDN(qname))
	if err != nil {
		return 0, nil, fmt.Errorf("invalid DNS query name %q: %w", qname, err)
	}
	var idBuf [2]byte
	if _, err := rand.Read(idBuf[:]); err != nil {
		return 0, nil, fmt.Errorf("generate DNS query id: %w", err)
	}
	id := binary.BigEndian.Uint16(idBuf[:])

	msg := dnsmessage.Message{
		Header: dnsmessage.Header{
			ID:               id,
			RecursionDesired: false,
		},
		Questions: []dnsmessage.Question{
			{
				Name:  name,
				Type:  dnsmessage.TypeTXT,
				Class: dnsmessage.ClassINET,
			},
		},
		Additionals: []dnsmessage.Resource{
			{
				Header: dnsmessage.ResourceHeader{
					Name:  dnsmessage.MustNewName("."),
					Type:  dnsmessage.TypeOPT,
					Class: dnsmessage.Class(dnsEDNSUDPPayloadBytes),
				},
				Body: &dnsmessage.OPTResource{},
			},
		},
	}
	packed, err := msg.Pack()
	if err != nil {
		return 0, nil, fmt.Errorf("pack DNS query: %w", err)
	}
	return id, packed, nil
}

func parseTXTResponse(raw []byte, expectedID uint16, qname string) (dnsTXTResult, error) {
	var p dnsmessage.Parser
	hdr, err := p.Start(raw)
	if err != nil {
		return dnsTXTResult{}, err
	}
	if !hdr.Response || hdr.ID != expectedID {
		return dnsTXTResult{}, errors.New("unexpected DNS response header or ID mismatch")
	}
	if err := p.SkipAllQuestions(); err != nil {
		return dnsTXTResult{}, err
	}
	switch hdr.RCode {
	case dnsmessage.RCodeNameError:
		return dnsTXTResult{}, nil
	case dnsmessage.RCodeSuccess:
	default:
		return dnsTXTResult{}, fmt.Errorf("authoritative DNS returned RCode %s", hdr.RCode)
	}
	return parseTXTAnswers(&p, normalizeFQDN(qname))
}

func parseTXTAnswers(p *dnsmessage.Parser, wantName string) (dnsTXTResult, error) {
	var res dnsTXTResult
	for {
		rh, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return res, nil
		}
		if err != nil {
			return dnsTXTResult{}, err
		}
		ansName := normalizeFQDN(rh.Name.String())
		switch rh.Type {
		case dnsmessage.TypeTXT:
			body, err := p.TXTResource()
			if err != nil {
				return dnsTXTResult{}, err
			}
			// Concatenate all character-strings within the TXT RR per RFC 1035 §3.3.14.
			res.txts = append(res.txts, strings.Join(body.TXT, ""))
		case dnsmessage.TypeCNAME:
			body, err := p.CNAMEResource()
			if err != nil {
				return dnsTXTResult{}, err
			}
			if ansName == wantName && res.cname == "" {
				res.cname = normalizeFQDN(body.CNAME.String())
			}
		default:
			if err := p.SkipAnswer(); err != nil {
				return dnsTXTResult{}, err
			}
		}
	}
}

func normalizeFQDN(raw string) string {
	norm := NormalizeDomain(raw)
	if norm == "" {
		return "."
	}
	return norm + "."
}

func defaultLookupNS(ctx context.Context, zone string) ([]string, error) {
	records, err := net.DefaultResolver.LookupNS(ctx, zone)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(records))
	for _, rec := range records {
		if rec != nil && strings.TrimSpace(rec.Host) != "" {
			out = append(out, rec.Host)
		}
	}
	return out, nil
}

func defaultLookupIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}
