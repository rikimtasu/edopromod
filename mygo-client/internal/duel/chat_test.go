package duel

import (
	"net"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestOnlineChatRoundTrip(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	changes := make(chan struct{}, 16)
	s, err := StartOnlineWithDispatch(nil, "Test", "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, 0, "", false, "Alice", &data.Deck{}, func() { changes <- struct{}{} }, nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(4 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if p, _ := readNetPacket(t, peer); p != want {
			t.Fatalf("unexpected handshake %d", p)
		}
	}
	const msg = "Good luck! 你好 🌟"
	if err := s.SendChat(msg); err != nil {
		t.Fatal(err)
	}
	proto, payload := readNetPacket(t, peer)
	if proto != CTOSChat || decodeUTF16Z(payload) != msg {
		t.Fatalf("wrong chat packet: %d %q", proto, decodeUTF16Z(payload))
	}
	for _, sender := range []string{"Alice", "Bob"} {
		packet := append([]byte{0, 0}, encodeUTF16Fixed(sender, 20)...)
		writeNetPacket(t, peer, STOCChat2, append(packet, payload...))
	}
	timeout := time.After(3 * time.Second)
	for {
		select {
		case <-changes:
			s.mu.Lock()
			chat := append([]ChatMessage(nil), s.State.Chat...)
			s.mu.Unlock()
			if len(chat) > 0 && chat[len(chat)-1].Sender == "Bob" {
				if len(chat) != 2 || chat[0].Sender != "Alice" || chat[1].Text != msg {
					t.Fatalf("expected one local message and one reply, got %+v", chat)
				}
				return
			}
		case <-timeout:
			t.Fatal("no chat response")
		}
	}
}

func TestChatDeliveryFailureAndLength(t *testing.T) {
	if err := validateChat(strings.Repeat("a", 253) + "🌟"); err != nil {
		t.Fatal(err)
	}
	if err := validateChat(strings.Repeat("a", 254) + "🌟"); err == nil {
		t.Fatal("message would split a surrogate pair")
	}
	cli := &NetClient{Name: "Alice", closed: true}
	jobs := make(chan func(), 1)
	s := &Session{Mode: "online", State: NewDuelState(nil, "Test", "Alice", "Bob", 8000), netCli: cli, chatOut: make(chan ChatMessage, 1), stopCh: make(chan struct{})}
	defer s.Close()
	go s.writeChat(cli, func(f func()) { jobs <- f })
	if err := s.SendChat("Hello"); err != nil {
		t.Fatal(err)
	}
	select {
	case job := <-jobs:
		job()
	case <-time.After(3 * time.Second):
		t.Fatal("write failure never reached UI")
	}
	if len(s.State.Chat) != 1 || !s.State.Chat[0].Failed {
		t.Fatalf("missing failed state: %+v", s.State.Chat)
	}
	s.disconnected = true
	if err := s.SendChat("Hello again"); err == nil || len(s.State.Chat) != 1 {
		t.Fatal("disconnected chat accepted a message")
	}
}
