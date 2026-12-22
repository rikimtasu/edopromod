package duel

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestResolveWebSocketTarget(t *testing.T) {
	if got := resolveWebSocketTarget("", "localhost", 7210); got != "" {
		t.Fatalf("plain host should not resolve as WS, got %q", got)
	}
	wssScheme := "wss" + "://"
	if got := resolveWebSocketTarget("", wssScheme+"localhost", 7211); got != wssScheme+"localhost:7211" {
		t.Fatalf("wss host+port = %q, want %q", got, wssScheme+"localhost:7211")
	}
	if got := resolveWebSocketTarget(wssScheme+"localhost:7211", "ignored", 9999); got != wssScheme+"localhost:7211" {
		t.Fatalf("explicit wsURL = %q", got)
	}
}

func TestWebSocketHandshakeAndBinaryFraming(t *testing.T) {
	clientRaw, serverRaw := net.Pipe()
	defer clientRaw.Close()
	defer serverRaw.Close()

	srvErrCh := make(chan error, 1)
	gotFromClient := make(chan []byte, 1)

	// Minimal RFC 6455 mock server over net.Pipe() (no loopback sockets required).
	go func() {
		br := bufio.NewReader(serverRaw)
		req, err := http.ReadRequest(br)
		if err != nil {
			srvErrCh <- err
			return
		}
		accept := computeWSAccept(req.Header.Get("Sec-WebSocket-Key"))
		resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\n\r\n"
		if _, err := io.WriteString(serverRaw, resp); err != nil {
			srvErrCh <- err
			return
		}

		// Read one masked client binary frame.
		var hdr [2]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			srvErrCh <- err
			return
		}
		plen := int(hdr[1] & 0x7F)
		var mask [4]byte
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			srvErrCh <- err
			return
		}
		payload := make([]byte, plen)
		if _, err := io.ReadFull(br, payload); err != nil {
			srvErrCh <- err
			return
		}
		for i := range payload {
			payload[i] ^= mask[i&3]
		}
		gotFromClient <- payload

		// Send a Ping frame (client must auto-reply Pong), read the Pong, then send a binary SrvPro packet.
		ping := []byte{0x89, 0x04, 'p', 'i', 'n', 'g'}
		if _, err := serverRaw.Write(ping); err != nil {
			srvErrCh <- err
			return
		}
		// Verify client sent Pong back (masked 4-byte payload).
		var pongHdr [2]byte
		if _, err := io.ReadFull(br, pongHdr[:]); err != nil {
			srvErrCh <- err
			return
		}
		if pongHdr[0]&0x0F != 0xA {
			srvErrCh <- io.ErrUnexpectedEOF
			return
		}
		pongLen := int(pongHdr[1] & 0x7F)
		pongRest := make([]byte, 4+pongLen)
		if _, err := io.ReadFull(br, pongRest); err != nil {
			srvErrCh <- err
			return
		}
		// Send unmasked server binary frame carrying [u16 len=3][STOCGameMsg][MsgNewTurn][0x01].
		pkt := []byte{0x03, 0x00, STOCGameMsg, MsgNewTurn, 0x01}
		frame := append([]byte{0x82, byte(len(pkt))}, pkt...)
		if _, err := serverRaw.Write(frame); err != nil {
			srvErrCh <- err
			return
		}
		srvErrCh <- nil
	}()

	u := &url.URL{Scheme: "ws", Host: "localhost:7211", Path: "/"}
	br, err := performWSClientHandshake(clientRaw, u, 2*time.Second)
	if err != nil {
		t.Fatalf("performWSClientHandshake: %v", err)
	}
	wsc := newWSConn(clientRaw, br)

	// Write a framed SrvPro packet from client -> server.
	wantOut := []byte{0x03, 0x00, CTOSPlayerInfo, 'A', 0x00}
	if _, err := wsc.Write(wantOut); err != nil {
		t.Fatalf("wsConn.Write: %v", err)
	}
	if got := <-gotFromClient; !bytes.Equal(got, wantOut) {
		t.Fatalf("server received %x, want %x", got, wantOut)
	}

	// Read the server's binary SrvPro packet (transparently skipping Ping and replying Pong).
	var lenBuf [2]byte
	if _, err := io.ReadFull(wsc, lenBuf[:]); err != nil {
		t.Fatalf("read len over wsConn: %v", err)
	}
	n := binary.LittleEndian.Uint16(lenBuf[:])
	body := make([]byte, n)
	if _, err := io.ReadFull(wsc, body); err != nil {
		t.Fatalf("read body over wsConn: %v", err)
	}
	if body[0] != STOCGameMsg || body[1] != MsgNewTurn || body[2] != 0x01 {
		t.Fatalf("unexpected server packet over wsConn: %x", body)
	}
	if err := <-srvErrCh; err != nil {
		t.Fatalf("mock WS server error: %v", err)
	}
}
