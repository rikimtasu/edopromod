package duel

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// wsConn wraps a raw TCP/TLS net.Conn as an RFC 6455 binary WebSocket stream implementing net.Conn.
// This lets NetClient reuse the exact SrvPro/EDOPro [u16 len][u8 opcode][payload] framing over ws:// and wss://.
type wsConn struct {
	raw     net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex

	readMu  sync.Mutex
	pending []byte
}

func dialWebSocket(rawURL string, timeout time.Duration) (net.Conn, error) {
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

	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 20 * time.Second}
	var raw net.Conn
	if scheme == "wss" {
		serverName, _, _ := net.SplitHostPort(dialAddr)
		raw, err = tls.DialWithDialer(dialer, "tcp", dialAddr, &tls.Config{
			ServerName: serverName,
			MinVersion: tls.VersionTLS12,
		})
	} else {
		raw, err = dialer.Dial("tcp", dialAddr)
	}
	if err != nil {
		return nil, err
	}

	br, err := performWSClientHandshake(raw, u, timeout)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	return newWSConn(raw, br), nil
}

func newWSConn(raw net.Conn, br *bufio.Reader) *wsConn {
	if br == nil {
		br = bufio.NewReader(raw)
	}
	return &wsConn{raw: raw, br: br}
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

	br := bufio.NewReader(raw)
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

		switch opcode {
		case 0x0, 0x1, 0x2: // Continuation, Text, or Binary data frame
			return payload, nil
		case 0x8: // Close
			_ = c.writeFrame(0x8, nil)
			return nil, io.EOF
		case 0x9: // Ping -> reply Pong
			_ = c.writeFrame(0xA, payload)
		case 0xA: // Pong -> ignore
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

	if c.raw == nil {
		return errors.New("websocket connection closed")
	}

	var maskKey [4]byte
	if _, err := rand.Read(maskKey[:]); err != nil {
		return err
	}

	plen := len(payload)
	hdr := make([]byte, 0, 14)
	hdr = append(hdr, 0x80|(opcode&0x0F)) // FIN + opcode
	switch {
	case plen <= 125:
		hdr = append(hdr, 0x80|byte(plen))
	case plen <= 65535:
		hdr = append(hdr, 0x80|126)
		hdr = binary.BigEndian.AppendUint16(hdr, uint16(plen))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(plen))
	}
	hdr = append(hdr, maskKey[:]...)

	frame := make([]byte, len(hdr)+plen)
	copy(frame, hdr)
	for i := 0; i < plen; i++ {
		frame[len(hdr)+i] = payload[i] ^ maskKey[i&3]
	}

	deadline := 5 * time.Second
	if opcode == 0x8 {
		deadline = 500 * time.Millisecond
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
	_ = c.writeFrame(0x8, nil)
	return c.raw.Close()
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
