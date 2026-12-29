package duel

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	randv2 "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	wsGUID                = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	defaultWSPingInterval = 15 * time.Second
	defaultWSPongTimeout  = 10 * time.Second
)

// configureTCPConn enforces low-latency TCP_NODELAY and aggressive TCP keepalives
// on raw TCP or TLS-wrapped TCP connections.
func configureTCPConn(conn net.Conn) {
	if conn == nil {
		return
	}
	if tc, ok := conn.(*tls.Conn); ok {
		conn = tc.NetConn()
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
		_ = tcp.SetKeepAlive(true)
		_ = tcp.SetKeepAlivePeriod(15 * time.Second)
	}
}

// wsConn wraps a raw TCP/TLS net.Conn as an RFC 6455 binary WebSocket stream implementing net.Conn.
// This lets NetClient reuse the exact SrvPro/EDOPro [u16 len][u8 opcode][payload] framing over ws:// and wss://.
type wsConn struct {
	raw     net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex
	maskRNG *randv2.ChaCha8 // fast CSPRNG-seeded per-conn mask generator (avoids per-packet crypto/rand syscall)

	readMu  sync.Mutex
	pending []byte

	closeOnce    sync.Once
	closed       atomic.Bool
	stopPing     chan struct{}
	pongCh       chan struct{}
	startTime    time.Time // monotonic anchor for immune-to-NTP RTT & heartbeat timeouts
	lastActivity atomic.Int64
	rttNs        atomic.Int64
	onRTTMu      sync.RWMutex
	onRTT        func(time.Duration)
}

func dialWebSocket(rawURL string, timeout time.Duration) (net.Conn, error) {
	return dialWebSocketContext(context.Background(), rawURL, timeout)
}

func dialWebSocketContext(ctx context.Context, rawURL string, timeout time.Duration) (net.Conn, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid websocket url %q: %w", rawURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "ws" && scheme != "wss" {
		return nil, fmt.Errorf("unsupported websocket scheme %q", u.Scheme)
	}
	host := u.Host
	if host == "" {
		return nil, fmt.Errorf("websocket url %q missing host", rawURL)
	}
	dialAddr := host
	if _, _, splitErr := net.SplitHostPort(host); splitErr != nil {
		if scheme == "wss" {
			dialAddr = net.JoinHostPort(host, "443")
		} else {
			dialAddr = net.JoinHostPort(host, "80")
		}
	}

	dialCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		dialCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 15 * time.Second}
	var raw net.Conn
	if scheme == "wss" {
		serverName, _, _ := net.SplitHostPort(dialAddr)
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config: &tls.Config{
				ServerName: serverName,
				MinVersion: tls.VersionTLS12,
			},
		}
		raw, err = tlsDialer.DialContext(dialCtx, "tcp", dialAddr)
	} else {
		raw, err = dialer.DialContext(dialCtx, "tcp", dialAddr)
	}
	if err != nil {
		return nil, err
	}
	configureTCPConn(raw)

	br, err := performWSClientHandshake(raw, u, timeout)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	ws := newWSConn(raw, br)
	ws.startHeartbeat(defaultWSPingInterval, defaultWSPongTimeout)
	return ws, nil
}

func newWSConn(raw net.Conn, br *bufio.Reader) *wsConn {
	if br == nil {
		br = bufio.NewReaderSize(raw, 16*1024)
	}
	var seed [32]byte
	_, _ = rand.Read(seed[:])
	now := time.Now()
	ws := &wsConn{
		raw:       raw,
		br:        br,
		maskRNG:   randv2.NewChaCha8(seed),
		stopPing:  make(chan struct{}),
		pongCh:    make(chan struct{}, 1),
		startTime: now,
	}
	ws.lastActivity.Store(1)
	return ws
}

func (c *wsConn) monoNow() int64 {
	d := time.Since(c.startTime).Nanoseconds()
	if d <= 0 {
		return 1
	}
	return d
}

func (c *wsConn) SetOnRTT(fn func(time.Duration)) {
	if c == nil {
		return
	}
	c.onRTTMu.Lock()
	c.onRTT = fn
	c.onRTTMu.Unlock()
}

func (c *wsConn) RTT() time.Duration {
	if c == nil {
		return 0
	}
	return time.Duration(c.rttNs.Load())
}

// startHeartbeat periodically sends RFC 6455 Ping frames carrying an 8-byte
// monotonic timestamp so we measure live RTT and detect silent NAT/Wi-Fi drops promptly.
func (c *wsConn) startHeartbeat(interval, pongTimeout time.Duration) {
	if c == nil || c.raw == nil || interval <= 0 || pongTimeout <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopPing:
				return
			case <-ticker.C:
				if c.closed.Load() {
					return
				}
				// Drain stale pong notification before sending a fresh Ping.
				select {
				case <-c.pongCh:
				default:
				}
				sentAt := c.monoNow()
				var payload [8]byte
				binary.BigEndian.PutUint64(payload[:], uint64(sentAt))
				if err := c.writeFrame(0x9, payload[:]); err != nil {
					_ = c.Close()
					return
				}
				timer := time.NewTimer(pongTimeout)
				select {
				case <-c.stopPing:
					timer.Stop()
					return
				case <-c.pongCh:
					timer.Stop()
				case <-timer.C:
					if c.closed.Load() {
						return
					}
					if c.lastActivity.Load() < sentAt {
						_ = c.Close()
						return
					}
				}
			}
		}
	}()
}

func computeWSAccept(key string) string {
	h := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

func performWSClientHandshake(raw net.Conn, u *url.URL, timeout time.Duration) (*bufio.Reader, error) {
	if timeout > 0 {
		_ = raw.SetDeadline(time.Now().Add(timeout))
		defer func() { _ = raw.SetDeadline(time.Time{}) }()
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(nonce[:])

	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	reqStr := fmt.Sprintf(
		"GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		path, u.Host, key,
	)
	if _, err := io.WriteString(raw, reqStr); err != nil {
		return nil, fmt.Errorf("websocket handshake write failed: %w", err)
	}

	// Use 16 KiB read buffer so combo bursts avoid tiny kernel recv syscalls.
	br := bufio.NewReaderSize(raw, 16*1024)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		return nil, fmt.Errorf("websocket handshake response failed: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return nil, fmt.Errorf("websocket upgrade rejected: HTTP %d", resp.StatusCode)
	}
	wantAccept := computeWSAccept(key)
	if got := strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")); got != wantAccept {
		return nil, fmt.Errorf("websocket invalid Sec-WebSocket-Accept (got %q)", got)
	}
	return br, nil
}

func (c *wsConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()

	for len(c.pending) == 0 {
		frame, err := c.readNextDataFrame()
		if err != nil {
			return 0, err
		}
		if len(frame) > 0 {
			c.pending = frame
		}
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	if len(c.pending) == 0 {
		c.pending = nil // Release backing slice once drained.
	}
	return n, nil
}

func (c *wsConn) readNextDataFrame() ([]byte, error) {
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
			return nil, err
		}
		opcode := hdr[0] & 0x0F
		masked := (hdr[1] & 0x80) != 0
		plen := uint64(hdr[1] & 0x7F)
		switch plen {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return nil, err
			}
			plen = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return nil, err
			}
			plen = binary.BigEndian.Uint64(ext[:])
		}
		if plen > 4<<20 {
			return nil, fmt.Errorf("websocket frame too large (%d bytes)", plen)
		}

		var maskKey [4]byte
		if masked {
			if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, int(plen))
		if plen > 0 {
			if _, err := io.ReadFull(c.br, payload); err != nil {
				return nil, err
			}
			if masked {
				for i := range payload {
					payload[i] ^= maskKey[i&3]
				}
			}
		}

		nowMono := c.monoNow()
		c.lastActivity.Store(nowMono)

		switch opcode {
		case 0x0, 0x2: // Continuation or Binary data frame
			return payload, nil
		case 0x1: // Unexpected text frame — fail cleanly rather than corrupting binary framing
			return nil, fmt.Errorf("websocket received unexpected text frame: %s", strings.TrimSpace(string(payload)))
		case 0x8: // Close
			go func() { _ = c.writeFrame(0x8, nil) }()
			return nil, io.EOF
		case 0x9: // Ping -> reply Pong off reader path so stalled writes never freeze reads
			cp := append([]byte(nil), payload...)
			go func() { _ = c.writeFrame(0xA, cp) }()
		case 0xA: // Pong -> measure monotonic RTT and wake heartbeat watcher immediately
			select {
			case c.pongCh <- struct{}{}:
			default:
			}
			if len(payload) == 8 {
				sentAt := int64(binary.BigEndian.Uint64(payload))
				if rtt := time.Duration(nowMono - sentAt); rtt >= 0 && rtt < 30*time.Second {
					if rtt == 0 {
						rtt = time.Millisecond
					}
					c.rttNs.Store(int64(rtt))
					c.onRTTMu.RLock()
					cb := c.onRTT
					c.onRTTMu.RUnlock()
					if cb != nil {
						cb(rtt)
					}
				}
			}
		default:
			return nil, fmt.Errorf("websocket unknown opcode 0x%x", opcode)
		}
	}
}

func (c *wsConn) Write(p []byte) (int, error) {
	if err := c.writeFrame(0x2, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeFrameLocked(opcode, payload, false)
}

func (c *wsConn) writeFrameLocked(opcode byte, payload []byte, allowClosing bool) error {
	if c.raw == nil || (!allowClosing && c.closed.Load()) {
		return errors.New("websocket connection closed")
	}

	var maskKey [4]byte
	if c.maskRNG != nil {
		binary.LittleEndian.PutUint32(maskKey[:], uint32(c.maskRNG.Uint64()))
	} else {
		_, _ = rand.Read(maskKey[:])
	}

	plen := len(payload)
	hdrLen := 2 + 4
	if plen > 65535 {
		hdrLen += 8
	} else if plen > 125 {
		hdrLen += 2
	}

	frame := make([]byte, hdrLen+plen)
	frame[0] = 0x80 | (opcode & 0x0F) // FIN + opcode
	off := 2
	switch {
	case plen <= 125:
		frame[1] = 0x80 | byte(plen)
	case plen <= 65535:
		frame[1] = 0x80 | 126
		binary.BigEndian.PutUint16(frame[2:4], uint16(plen))
		off = 4
	default:
		frame[1] = 0x80 | 127
		binary.BigEndian.PutUint64(frame[2:10], uint64(plen))
		off = 10
	}
	copy(frame[off:off+4], maskKey[:])
	off += 4
	for i := 0; i < plen; i++ {
		frame[off+i] = payload[i] ^ maskKey[i&3]
	}

	deadline := 5 * time.Second
	if opcode == 0x8 {
		deadline = 150 * time.Millisecond
	}
	_ = c.raw.SetWriteDeadline(time.Now().Add(deadline))
	_, err := c.raw.Write(frame)
	_ = c.raw.SetWriteDeadline(time.Time{})
	return err
}

func (c *wsConn) Close() error {
	if c == nil || c.raw == nil {
		return nil
	}
	var err error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		if c.stopPing != nil {
			close(c.stopPing)
		}
		// Best-effort RFC 6455 close frame only if no writer is currently stalled on writeMu.
		if c.writeMu.TryLock() {
			_ = c.writeFrameLocked(0x8, nil, true)
			c.writeMu.Unlock()
		}
		err = c.raw.Close()
	})
	return err
}

func (c *wsConn) LocalAddr() net.Addr                { return c.raw.LocalAddr() }
func (c *wsConn) RemoteAddr() net.Addr               { return c.raw.RemoteAddr() }
func (c *wsConn) SetDeadline(t time.Time) error      { return c.raw.SetDeadline(t) }
func (c *wsConn) SetReadDeadline(t time.Time) error  { return c.raw.SetReadDeadline(t) }
func (c *wsConn) SetWriteDeadline(t time.Time) error { return c.raw.SetWriteDeadline(t) }

// resolveWebSocketTarget returns the normalized ws:// or wss:// URL when either
// wsURL or host requests WebSocket transport, or "" for raw TCP.
func resolveWebSocketTarget(wsURL, host string, port int) string {
	raw := strings.TrimSpace(wsURL)
	if raw == "" {
		h := strings.TrimSpace(host)
		lower := strings.ToLower(h)
		if strings.HasPrefix(lower, "ws://") || strings.HasPrefix(lower, "wss://") {
			raw = h
		}
	}
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if port > 0 {
		if _, _, splitErr := net.SplitHostPort(u.Host); splitErr != nil {
			u.Host = net.JoinHostPort(u.Host, fmt.Sprintf("%d", port))
		}
	}
	return u.String()
}
