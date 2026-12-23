package mirror

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	defaultProxyV2HeaderTimeout = 5 * time.Second
	maxProxyV2HeaderPayloadLen  = 1024
	maxProxyV2ConcurrentAccept  = 64
)

var proxyV2Signature = [12]byte{
	0x0D, 0x0A, 0x0D, 0x0A,
	0x00, 0x0D, 0x0A, 0x51,
	0x55, 0x49, 0x54, 0x0A,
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

// proxyV2Listener accepts loopback TCP connections from HAProxy (`send-proxy-v2`),
// requires a valid PROXY protocol v2 header, and surfaces the preserved client
// address via RemoteAddr() before TLS handshaking.
type proxyV2Listener struct {
	rawLn     net.Listener
	readyCh   chan net.Conn
	doneCh    chan struct{}
	closedCh  chan struct{}
	sem       chan struct{}
	closeOnce sync.Once
}

func newProxyV2Listener(rawLn net.Listener) *proxyV2Listener {
	l := &proxyV2Listener{
		rawLn:    rawLn,
		readyCh:  make(chan net.Conn, maxProxyV2ConcurrentAccept),
		doneCh:   make(chan struct{}),
		closedCh: make(chan struct{}),
		sem:      make(chan struct{}, maxProxyV2ConcurrentAccept),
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
		case <-l.closedCh:
			resetAndCloseConn(raw)
			return
		}
	}
}

func (l *proxyV2Listener) handleAccept(raw net.Conn) {
	defer func() { <-l.sem }()

	wrapped, err := readAndStripProxyV2Header(raw, defaultProxyV2HeaderTimeout)
	if err != nil {
		resetAndCloseConn(raw)
		return
	}
	select {
	case l.readyCh <- wrapped:
	case <-l.closedCh:
		resetAndCloseConn(raw)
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
		close(l.closedCh)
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

func resetAndCloseConn(c net.Conn) {
	if c == nil {
		return
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetLinger(0)
	}
	_ = c.Close()
}
