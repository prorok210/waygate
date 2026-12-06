package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	tlsContentTypeHandshake = 0x16
	tlsHandshakeClientHello = 0x01
	tlsExtServerName        = 0x0000
	tlsExtALPN              = 0x0010

	maxSNIMuxHelloBytes        = 16384 + 5
	maxSNIMuxRecords           = 4
	defaultSNIMuxHelloTimeout  = 5 * time.Second
	defaultSNIMuxDialTimeout   = 5 * time.Second
	maxProxyV2HeaderPayloadLen = 1024
	maxProxyV2ConcurrentAccept = 64
)

var proxyV2Signature = [12]byte{
	0x0D, 0x0A, 0x0D, 0x0A,
	0x00, 0x0D, 0x0A, 0x51,
	0x55, 0x49, 0x54, 0x0A,
}

type clientHelloMeta struct {
	SNI   string
	ALPNs []string
	Raw   []byte
}

func readAndParseClientHello(conn net.Conn, timeout time.Duration) (clientHelloMeta, error) {
	if timeout <= 0 {
		timeout = defaultSNIMuxHelloTimeout
	}
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return clientHelloMeta{}, err
	}
	hsBody, raw, err := readClientHelloRecordStream(conn, maxSNIMuxHelloBytes)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		return clientHelloMeta{}, err
	}
	sni, alpns, err := parseClientHelloBody(hsBody)
	if err != nil {
		return clientHelloMeta{}, err
	}
	return clientHelloMeta{
		SNI:   sni,
		ALPNs: alpns,
		Raw:   raw,
	}, nil
}

func readClientHelloRecordStream(r io.Reader, maxRaw int) ([]byte, []byte, error) {
	raw := make([]byte, 0, 512)
	hsBuf := make([]byte, 0, 512)
	wantHSBytes := -1

	for rec := 0; rec < maxSNIMuxRecords; rec++ {
		var recHdr [5]byte
		if _, err := io.ReadFull(r, recHdr[:]); err != nil {
			return nil, nil, err
		}
		if recHdr[0] != tlsContentTypeHandshake || recHdr[1] != 0x03 {
			return nil, nil, errors.New("not a TLS handshake record")
		}
		recLen := int(binary.BigEndian.Uint16(recHdr[3:5]))
		if recLen <= 0 || len(raw)+5+recLen > maxRaw {
			return nil, nil, errors.New("TLS record length out of bounds")
		}
		frag := make([]byte, recLen)
		if _, err := io.ReadFull(r, frag); err != nil {
			return nil, nil, err
		}
		raw = append(raw, recHdr[:]...)
		raw = append(raw, frag...)
		hsBuf = append(hsBuf, frag...)

		if wantHSBytes < 0 && len(hsBuf) >= 4 {
			if hsBuf[0] != tlsHandshakeClientHello {
				return nil, nil, errors.New("TLS handshake message is not ClientHello")
			}
			hsLen := int(hsBuf[1])<<16 | int(hsBuf[2])<<8 | int(hsBuf[3])
			if hsLen < 35 || hsLen > maxRaw {
				return nil, nil, errors.New("ClientHello length out of bounds")
			}
			wantHSBytes = 4 + hsLen
		}
		if wantHSBytes > 0 && len(hsBuf) >= wantHSBytes {
			return hsBuf[4:wantHSBytes], raw, nil
		}
	}
	return nil, nil, errors.New("incomplete TLS ClientHello")
}

func parseClientHelloBody(body []byte) (string, []string, error) {
	// legacy_version (2) + random (32) + session_id_len (1)
	if len(body) < 35 {
		return "", nil, errors.New("truncated ClientHello body")
	}
	pos := 34
	sidLen := int(body[pos])
	pos++
	if pos+sidLen+2 > len(body) {
		return "", nil, errors.New("invalid ClientHello session_id length")
	}
	pos += sidLen

	cipherLen := int(binary.BigEndian.Uint16(body[pos : pos+2]))
	pos += 2
	if cipherLen < 2 || pos+cipherLen+1 > len(body) {
		return "", nil, errors.New("invalid ClientHello cipher_suites length")
	}
	pos += cipherLen

	compLen := int(body[pos])
	pos++
	if pos+compLen > len(body) {
		return "", nil, errors.New("invalid ClientHello compression_methods length")
	}
	pos += compLen

	if pos == len(body) {
		return "", nil, nil
	}
	if pos+2 > len(body) {
		return "", nil, errors.New("truncated ClientHello extensions length")
	}
	extTotalLen := int(binary.BigEndian.Uint16(body[pos : pos+2]))
	pos += 2
	if pos+extTotalLen > len(body) {
		return "", nil, errors.New("invalid ClientHello extensions length")
	}
	return parseClientHelloExtensions(body[pos : pos+extTotalLen])
}

func parseClientHelloExtensions(exts []byte) (string, []string, error) {
	var (
		sni   string
		alpns []string
	)
	for pos := 0; pos < len(exts); {
		if pos+4 > len(exts) {
			return "", nil, errors.New("truncated TLS extension header")
		}
		extType := binary.BigEndian.Uint16(exts[pos : pos+2])
		extLen := int(binary.BigEndian.Uint16(exts[pos+2 : pos+4]))
		pos += 4
		if pos+extLen > len(exts) {
			return "", nil, errors.New("truncated TLS extension body")
		}
		extData := exts[pos : pos+extLen]
		pos += extLen

		switch extType {
		case tlsExtServerName:
			if parsed := parseSNIExtension(extData); parsed != "" {
				sni = parsed
			}
		case tlsExtALPN:
			if parsed := parseALPNExtension(extData); len(parsed) > 0 {
				alpns = append(alpns, parsed...)
			}
		}
	}
	return sni, alpns, nil
}

func parseSNIExtension(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	listLen := int(binary.BigEndian.Uint16(data[0:2]))
	if 2+listLen > len(data) {
		return ""
	}
	for pos := 2; pos < 2+listLen; {
		if pos+3 > 2+listLen {
			return ""
		}
		nameType := data[pos]
		nameLen := int(binary.BigEndian.Uint16(data[pos+1 : pos+3]))
		pos += 3
		if pos+nameLen > 2+listLen {
			return ""
		}
		rawName := string(data[pos : pos+nameLen])
		pos += nameLen
		if nameType == 0x00 {
			norm := normalizeMirrorDomain(rawName)
			if isValidMirrorDomain(norm) {
				return norm
			}
			return ""
		}
	}
	return ""
}

func parseALPNExtension(data []byte) []string {
	if len(data) < 2 {
		return nil
	}
	listLen := int(binary.BigEndian.Uint16(data[0:2]))
	if 2+listLen > len(data) {
		return nil
	}
	var out []string
	for pos := 2; pos < 2+listLen; {
		protoLen := int(data[pos])
		pos++
		if protoLen == 0 || pos+protoLen > 2+listLen {
			return out
		}
		out = append(out, string(data[pos:pos+protoLen]))
		pos += protoLen
	}
	return out
}

func encodeProxyProtocolV2(srcAddr, dstAddr net.Addr) []byte {
	srcIP, srcPort, srcOK := extractIPPort(srcAddr)
	dstIP, dstPort, dstOK := extractIPPort(dstAddr)
	if !srcOK || !dstOK {
		buf := make([]byte, 16)
		copy(buf[:12], proxyV2Signature[:])
		buf[12] = 0x20 // LOCAL
		buf[13] = 0x00 // AF_UNSPEC
		return buf
	}

	if srcIP.Is4() && dstIP.IsUnspecified() {
		dstIP = netip.IPv4Unspecified()
	}
	if srcIP.Is4() && dstIP.Is4() {
		buf := make([]byte, 16+12)
		copy(buf[:12], proxyV2Signature[:])
		buf[12] = 0x21 // PROXY
		buf[13] = 0x11 // AF_INET | STREAM
		binary.BigEndian.PutUint16(buf[14:16], 12)
		s4 := srcIP.As4()
		d4 := dstIP.As4()
		copy(buf[16:20], s4[:])
		copy(buf[20:24], d4[:])
		binary.BigEndian.PutUint16(buf[24:26], srcPort)
		binary.BigEndian.PutUint16(buf[26:28], dstPort)
		return buf
	}

	buf := make([]byte, 16+36)
	copy(buf[:12], proxyV2Signature[:])
	buf[12] = 0x21 // PROXY
	buf[13] = 0x21 // AF_INET6 | STREAM
	binary.BigEndian.PutUint16(buf[14:16], 36)
	s16 := srcIP.As16()
	d16 := dstIP.As16()
	copy(buf[16:32], s16[:])
	copy(buf[32:48], d16[:])
	binary.BigEndian.PutUint16(buf[48:50], srcPort)
	binary.BigEndian.PutUint16(buf[50:52], dstPort)
	return buf
}

func extractIPPort(addr net.Addr) (netip.Addr, uint16, bool) {
	if addr == nil {
		return netip.Addr{}, 0, false
	}
	switch v := addr.(type) {
	case *net.TCPAddr:
		if v == nil {
			return netip.Addr{}, 0, false
		}
		ip, ok := netip.AddrFromSlice(v.IP)
		if !ok {
			return netip.Addr{}, 0, false
		}
		return ip.Unmap(), clampUint16(v.Port), true
	default:
		ap, err := netip.ParseAddrPort(strings.TrimSpace(addr.String()))
		if err != nil {
			return netip.Addr{}, 0, false
		}
		return ap.Addr().Unmap(), ap.Port(), true
	}
}

func clampUint16(p int) uint16 {
	if p < 0 {
		return 0
	}
	if p > 65535 {
		return 65535
	}
	return uint16(p)
}

type proxyV2Conn struct {
	net.Conn
	br         *bufio.Reader
	remoteAddr net.Addr
}

func (c *proxyV2Conn) Read(p []byte) (int, error) {
	return c.br.Read(p)
}

func (c *proxyV2Conn) RemoteAddr() net.Addr {
	if c.remoteAddr != nil {
		return c.remoteAddr
	}
	return c.Conn.RemoteAddr()
}

// proxyV2Listener accepts loopback TCP connections, requires a valid PROXY protocol v2
// header, and surfaces the preserved client address via RemoteAddr() before TLS handshaking.
type proxyV2Listener struct {
	rawLn     net.Listener
	readyCh   chan net.Conn
	doneCh    chan struct{}
	sem       chan struct{}
	closeOnce sync.Once
}

func newProxyV2Listener(rawLn net.Listener) *proxyV2Listener {
	l := &proxyV2Listener{
		rawLn:   rawLn,
		readyCh: make(chan net.Conn, maxProxyV2ConcurrentAccept),
		doneCh:  make(chan struct{}),
		sem:     make(chan struct{}, maxProxyV2ConcurrentAccept),
	}
	go l.acceptLoop()
	return l
}

func (l *proxyV2Listener) acceptLoop() {
	defer close(l.doneCh)
	for {
		raw, err := l.rawLn.Accept()
		if err != nil {
			return
		}
		if !isLoopbackNetAddr(raw.RemoteAddr()) {
			resetAndCloseConn(raw)
			continue
		}
		select {
		case l.sem <- struct{}{}:
			go l.handleAccept(raw)
		case <-l.doneCh:
			resetAndCloseConn(raw)
			return
		}
	}
}

func (l *proxyV2Listener) handleAccept(raw net.Conn) {
	defer func() { <-l.sem }()

	wrapped, err := readAndStripProxyV2Header(raw, defaultSNIMuxHelloTimeout)
	if err != nil {
		resetAndCloseConn(raw)
		return
	}
	select {
	case l.readyCh <- wrapped:
	case <-l.doneCh:
		resetAndCloseConn(raw)
	}
}

func (l *proxyV2Listener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.readyCh:
		return conn, nil
	case <-l.doneCh:
		select {
		case conn := <-l.readyCh:
			return conn, nil
		default:
			return nil, net.ErrClosed
		}
	}
}

func (l *proxyV2Listener) Close() error {
	var err error
	l.closeOnce.Do(func() {
		err = l.rawLn.Close()
	})
	return err
}

func (l *proxyV2Listener) Addr() net.Addr {
	return l.rawLn.Addr()
}

func readAndStripProxyV2Header(conn net.Conn, timeout time.Duration) (net.Conn, error) {
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	var hdr [16]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return nil, err
	}
	if !bytes.Equal(hdr[:12], proxyV2Signature[:]) {
		return nil, errors.New("invalid PROXY protocol v2 signature")
	}
	if (hdr[12] & 0xF0) != 0x20 {
		return nil, fmt.Errorf("unsupported PROXY protocol version 0x%x", hdr[12])
	}
	cmd := hdr[12] & 0x0F
	if cmd > 0x01 {
		return nil, fmt.Errorf("unsupported PROXY protocol command 0x%x", cmd)
	}
	payloadLen := int(binary.BigEndian.Uint16(hdr[14:16]))
	if payloadLen > maxProxyV2HeaderPayloadLen {
		return nil, fmt.Errorf("PROXY protocol header too large: %d", payloadLen)
	}
	payload := make([]byte, payloadLen)
	if payloadLen > 0 {
		if _, err := io.ReadFull(br, payload); err != nil {
			return nil, err
		}
	}
	_ = conn.SetReadDeadline(time.Time{})

	remoteAddr := conn.RemoteAddr()
	if cmd == 0x01 {
		parsed, err := parseProxyV2ClientAddr(hdr[13], payload)
		if err != nil {
			return nil, err
		}
		if parsed != nil {
			remoteAddr = parsed
		}
	}
	return &proxyV2Conn{
		Conn:       conn,
		br:         br,
		remoteAddr: remoteAddr,
	}, nil
}

func parseProxyV2ClientAddr(famProto byte, payload []byte) (net.Addr, error) {
	switch famProto {
	case 0x11: // TCPv4
		if len(payload) < 12 {
			return nil, errors.New("truncated PROXY v2 IPv4 address block")
		}
		srcIP := net.IP(append([]byte(nil), payload[0:4]...))
		srcPort := int(binary.BigEndian.Uint16(payload[8:10]))
		return &net.TCPAddr{IP: srcIP, Port: srcPort}, nil
	case 0x21: // TCPv6
		if len(payload) < 36 {
			return nil, errors.New("truncated PROXY v2 IPv6 address block")
		}
		srcIP := net.IP(append([]byte(nil), payload[0:16]...))
		srcPort := int(binary.BigEndian.Uint16(payload[32:34]))
		return &net.TCPAddr{IP: srcIP, Port: srcPort}, nil
	case 0x00: // AF_UNSPEC
		return nil, nil
	default:
		return nil, fmt.Errorf("unsupported PROXY v2 address family 0x%x", famProto)
	}
}

func isLoopbackNetAddr(addr net.Addr) bool {
	ip, _, ok := extractIPPort(addr)
	if !ok {
		return false
	}
	return ip.IsLoopback()
}

type sniMuxRoutingTable struct {
	mirrorDomains    map[string]struct{}
	challengeDomains map[string]struct{}
	mirrorTargetAddr string
	xrayEnabled      bool
	xrayTargetAddr   string
	xrayServerNames  map[string]struct{}
}

type sniMuxServer struct {
	rawLn            net.Listener
	table            atomic.Pointer[sniMuxRoutingTable]
	handshakeTimeout time.Duration
	dialTimeout      time.Duration
	dialFn           func(ctx context.Context, network, addr string) (net.Conn, error)
	errLog           *log.Logger
	closeOnce        sync.Once
	closed           atomic.Bool
}

func newSNIMuxServer(
	rawLn net.Listener,
	initial *sniMuxRoutingTable,
	errLog *log.Logger,
	onStopped func(error),
) *sniMuxServer {
	if errLog == nil {
		errLog = log.New(io.Discard, "", 0)
	}
	dialer := &net.Dialer{Timeout: defaultSNIMuxDialTimeout}
	s := &sniMuxServer{
		rawLn:            rawLn,
		handshakeTimeout: defaultSNIMuxHelloTimeout,
		dialTimeout:      defaultSNIMuxDialTimeout,
		dialFn:           dialer.DialContext,
		errLog:           errLog,
	}
	s.UpdateRoutes(initial)
	go s.serve(onStopped)
	return s
}

func (s *sniMuxServer) UpdateRoutes(table *sniMuxRoutingTable) {
	if table == nil {
		table = &sniMuxRoutingTable{}
	}
	s.table.Store(table)
}

func (s *sniMuxServer) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		_ = s.rawLn.Close()
	})
}

func (s *sniMuxServer) BoundAddr() string {
	if s == nil || s.rawLn == nil {
		return ""
	}
	return s.rawLn.Addr().String()
}

func (s *sniMuxServer) serve(onStopped func(error)) {
	for {
		conn, err := s.rawLn.Accept()
		if err != nil {
			if !s.closed.Load() && !errors.Is(err, net.ErrClosed) && onStopped != nil {
				onStopped(err)
			}
			return
		}
		go s.handleConn(conn)
	}
}

func (s *sniMuxServer) handleConn(clientConn net.Conn) {
	meta, err := readAndParseClientHello(clientConn, s.handshakeTimeout)
	if err != nil {
		resetAndCloseConn(clientConn)
		return
	}
	target := routeSNIMuxTarget(s.table.Load(), meta)
	if target == "" {
		resetAndCloseConn(clientConn)
		return
	}

	dialCtx, cancel := context.WithTimeout(context.Background(), s.dialTimeout)
	backendConn, err := s.dialFn(dialCtx, "tcp", target)
	cancel()
	if err != nil {
		s.errLog.Printf("sni_mux dial backend %s failed: %s", target, SanitizeError(err))
		resetAndCloseConn(clientConn)
		return
	}

	proxyHdr := encodeProxyProtocolV2(clientConn.RemoteAddr(), clientConn.LocalAddr())
	if err := writePrelude(backendConn, s.dialTimeout, proxyHdr, meta.Raw); err != nil {
		resetAndCloseConn(backendConn)
		resetAndCloseConn(clientConn)
		return
	}
	spliceConns(clientConn, backendConn)
}

func routeSNIMuxTarget(tbl *sniMuxRoutingTable, meta clientHelloMeta) string {
	if tbl == nil || meta.SNI == "" {
		return ""
	}
	hasACMEALPN := slices.Contains(meta.ALPNs, proto.ACMEALPNProto)
	if _, ok := tbl.mirrorDomains[meta.SNI]; ok {
		return tbl.mirrorTargetAddr
	}
	if hasACMEALPN {
		if _, ok := tbl.challengeDomains[meta.SNI]; ok {
			return tbl.mirrorTargetAddr
		}
		// Never forward acme-tls/1 challenges for unconfigured domains to Xray backend.
		return ""
	}
	if tbl.xrayEnabled && tbl.xrayTargetAddr != "" {
		if _, ok := tbl.xrayServerNames[meta.SNI]; ok {
			return tbl.xrayTargetAddr
		}
	}
	return ""
}

func writePrelude(conn net.Conn, timeout time.Duration, chunks ...[]byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	for _, c := range chunks {
		if len(c) == 0 {
			continue
		}
		if _, err := conn.Write(c); err != nil {
			return err
		}
	}
	return conn.SetWriteDeadline(time.Time{})
}

func spliceConns(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)

	copySide := func(dst, src net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src)
		closeConnWrite(dst)
	}
	go copySide(b, a)
	go copySide(a, b)
	wg.Wait()

	_ = a.Close()
	_ = b.Close()
}

func closeConnWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

func resetAndCloseConn(c net.Conn) {
	if c == nil {
		return
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetLinger(0)
	}
	_ = c.Close()
}
