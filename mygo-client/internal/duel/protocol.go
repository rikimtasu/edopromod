package duel

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
	"unicode/utf16"

	"edopromod/mygo-client/internal/data"
)

// Wire packet IDs matching gframe/network.h & gframe/srvpro_shim.h.
const (
	CTOSResponse     uint8 = 0x01
	CTOSUpdateDeck   uint8 = 0x02
	CTOSHandResult   uint8 = 0x03
	CTOSTPResult     uint8 = 0x04
	CTOSPlayerInfo   uint8 = 0x10
	CTOSCreateGame   uint8 = 0x11
	CTOSJoinGame     uint8 = 0x12
	CTOSLeaveGame    uint8 = 0x13
	CTOSSurrender    uint8 = 0x14
	CTOSChat         uint8 = 0x16
	CTOSHSReady      uint8 = 0x22
	CTOSHSNotReady   uint8 = 0x23
	CTOSHSStart      uint8 = 0x25

	STOCGameMsg        uint8 = 0x01
	STOCErrorMsg       uint8 = 0x02
	STOCSelectHand     uint8 = 0x03
	STOCSelectTP       uint8 = 0x04
	STOCJoinGame       uint8 = 0x12
	STOCDuelStart      uint8 = 0x15
	STOCDuelEnd        uint8 = 0x16
	STOCHSPlayerEnter  uint8 = 0x20
	STOCHSPlayerChange uint8 = 0x21
	STOCChat           uint8 = 0x19

	SrvProVersion uint16 = 0x1361
	EDOProVersion uint16 = 0x1353
)

// NetClient implements a pure-Go TCP client supporting both EDOPro and MyCard/SrvPro servers.
type NetClient struct {
	Host     string
	Port     int
	Pass     string
	IsSrvPro bool
	Name     string
	Deck     *data.Deck

	conn   net.Conn
	sendMu sync.Mutex
	closed bool

	OnGameMsg    func(msgType uint8, payload []byte, compat bool)
	OnStatus     func(status string)
	OnChat       func(sender, text string)
	OnSelectHand func()
	OnSelectTP   func()
	OnError      func(err error)
}

func (c *NetClient) Connect() error {
	addr := net.JoinHostPort(c.Host, fmt.Sprintf("%d", c.Port))
	conn, err := net.DialTimeout("tcp", addr, 6*time.Second)
	if err != nil {
		return err
	}
	c.conn = conn

	// 1. Send CTOS_PLAYER_INFO (40 bytes UTF-16LE nickname)
	if err := c.sendPacket(CTOSPlayerInfo, encodeUTF16Fixed(c.Name, 20)); err != nil {
		conn.Close()
		return err
	}

	// 2. Send CTOS_JOIN_GAME (48 bytes for SrvPro, 52 bytes with ClientVersion for EDOPro)
	var join []byte
	if c.IsSrvPro {
		join = make([]byte, 48)
		binary.LittleEndian.PutUint16(join[0:2], SrvProVersion)
		// bytes 2..3 pad, 4..7 gameid=0, 8..47 pass UTF-16[20]
		copy(join[8:48], encodeUTF16Fixed(c.Pass, 20))
	} else {
		join = make([]byte, 52)
		binary.LittleEndian.PutUint16(join[0:2], EDOProVersion)
		copy(join[8:48], encodeUTF16Fixed(c.Pass, 20))
		// EDOPro ClientVersion (41.0.2)
		join[48] = 41
		join[49] = 0
		join[50] = 2
		join[51] = 0
	}
	if err := c.sendPacket(CTOSJoinGame, join); err != nil {
		conn.Close()
		return err
	}

	go c.readLoop()
	return nil
}

func (c *NetClient) SendDeck(d *data.Deck) error {
	if d == nil {
		return nil
	}
	// Classic flat format: [main+extra count:u32][side count:u32][main...][extra...][side...]
	mainAndExtra := make([]uint32, 0, len(d.Main)+len(d.Extra))
	mainAndExtra = append(mainAndExtra, d.Main...)
	mainAndExtra = append(mainAndExtra, d.Extra...)

	buf := make([]byte, 8+4*(len(mainAndExtra)+len(d.Side)))
	binary.LittleEndian.PutUint32(buf[0:4], uint32(len(mainAndExtra)))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(d.Side)))
	off := 8
	for _, id := range mainAndExtra {
		binary.LittleEndian.PutUint32(buf[off:off+4], id)
		off += 4
	}
	for _, id := range d.Side {
		binary.LittleEndian.PutUint32(buf[off:off+4], id)
		off += 4
	}
	return c.sendPacket(CTOSUpdateDeck, buf)
}

func (c *NetClient) SendReady() error     { return c.sendPacket(CTOSHSReady, nil) }
func (c *NetClient) SendStart() error     { return c.sendPacket(CTOSHSStart, nil) }
func (c *NetClient) SendSurrender() error { return c.sendPacket(CTOSSurrender, nil) }

func (c *NetClient) SendHandResult(hand uint8) error {
	return c.sendPacket(CTOSHandResult, []byte{hand})
}

func (c *NetClient) SendTPResult(goFirst bool) error {
	v := uint8(0)
	if goFirst {
		v = 1
	}
	return c.sendPacket(CTOSTPResult, []byte{v})
}

func (c *NetClient) SendChat(msg string) error {
	if msg == "" {
		return nil
	}
	u16 := utf16.Encode([]rune(msg))
	if len(u16) > 255 {
		u16 = u16[:255]
	}
	buf := make([]byte, (len(u16)+1)*2)
	for i, ch := range u16 {
		binary.LittleEndian.PutUint16(buf[i*2:], ch)
	}
	return c.sendPacket(CTOSChat, buf)
}

func (c *NetClient) SendResponse(resp []byte) error {
	return c.sendPacket(CTOSResponse, resp)
}

func (c *NetClient) Close() {
	c.sendMu.Lock()
	c.closed = true
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.sendMu.Unlock()
}

func (c *NetClient) sendPacket(proto uint8, payload []byte) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed || c.conn == nil {
		return fmt.Errorf("connection closed")
	}
	pktLen := uint16(1 + len(payload))
	frame := make([]byte, 2+int(pktLen))
	binary.LittleEndian.PutUint16(frame[0:2], pktLen)
	frame[2] = proto
	copy(frame[3:], payload)
	_, err := c.conn.Write(frame)
	return err
}

func (c *NetClient) readLoop() {
	var hdr [2]byte
	for {
		if _, err := io.ReadFull(c.conn, hdr[:]); err != nil {
			if !c.closed && c.OnError != nil {
				c.OnError(err)
			}
			return
		}
		sz := int(binary.LittleEndian.Uint16(hdr[:]))
		if sz <= 0 || sz > 65535 {
			continue
		}
		body := make([]byte, sz)
		if _, err := io.ReadFull(c.conn, body); err != nil {
			if !c.closed && c.OnError != nil {
				c.OnError(err)
			}
			return
		}
		proto := body[0]
		payload := body[1:]

		switch proto {
		case STOCJoinGame:
			if c.OnStatus != nil {
				c.OnStatus("Joined lobby — sending deck & readying up...")
			}
			_ = c.SendDeck(c.Deck)
			_ = c.SendReady()

		case STOCHSPlayerEnter:
			if c.OnStatus != nil {
				c.OnStatus("Opponent in room — waiting for duel start...")
			}
			_ = c.SendStart()

		case STOCSelectHand:
			if c.OnSelectHand != nil {
				c.OnSelectHand()
			} else {
				_ = c.SendHandResult(1)
			}
			if c.OnStatus != nil {
				c.OnStatus("Rock-Paper-Scissors...")
			}

		case STOCSelectTP:
			if c.OnSelectTP != nil {
				c.OnSelectTP()
			} else {
				_ = c.SendTPResult(true)
			}
			if c.OnStatus != nil {
				c.OnStatus("Choose turn order...")
			}

		case STOCChat:
			if len(payload) >= 4 {
				player := binary.LittleEndian.Uint16(payload[0:2])
				rawMsg := payload[2:]
				u16 := make([]uint16, len(rawMsg)/2)
				for i := range u16 {
					u16[i] = binary.LittleEndian.Uint16(rawMsg[i*2:])
				}
				n := 0
				for n < len(u16) && u16[n] != 0 {
					n++
				}
				txt := string(utf16.Decode(u16[:n]))
				if txt != "" {
					sender := fmt.Sprintf("P%d", player)
					if player >= 0x10 {
						sender = "System"
					}
					if c.OnChat != nil {
						c.OnChat(sender, txt)
					} else if c.OnStatus != nil {
						c.OnStatus("[chat] " + txt)
					}
				}
			}

		case STOCDuelStart:
			if c.OnStatus != nil {
				c.OnStatus("Duel Started!")
			}

		case STOCGameMsg:
			if len(payload) > 0 && c.OnGameMsg != nil {
				c.OnGameMsg(payload[0], payload[1:], c.IsSrvPro)
			}

		case STOCErrorMsg:
			if c.OnStatus != nil {
				code := uint8(0)
				if len(payload) > 0 {
					code = payload[0]
				}
				c.OnStatus(fmt.Sprintf("Server rejected request (error code %d)", code))
			}

		case STOCDuelEnd:
			if c.OnStatus != nil {
				c.OnStatus("Duel finished.")
			}
		}
	}
}

func encodeUTF16Fixed(s string, codeUnits int) []byte {
	enc := utf16.Encode([]rune(s))
	if len(enc) >= codeUnits {
		enc = enc[:codeUnits-1]
	}
	out := make([]byte, codeUnits*2)
	for i, u := range enc {
		binary.LittleEndian.PutUint16(out[i*2:], u)
	}
	return out
}
