package duel

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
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
	CTOSTimeConfirm  uint8 = 0x15
	CTOSChat         uint8 = 0x16
	CTOSHSToDuelist  uint8 = 0x20
	CTOSHSToObserver uint8 = 0x21
	CTOSHSReady      uint8 = 0x22
	CTOSHSNotReady   uint8 = 0x23
	CTOSHSKick       uint8 = 0x24
	CTOSHSStart      uint8 = 0x25

	STOCGameMsg        uint8 = 0x01
	STOCErrorMsg       uint8 = 0x02
	STOCSelectHand     uint8 = 0x03
	STOCSelectTP       uint8 = 0x04
	STOCHandResult     uint8 = 0x05
	STOCTPResult       uint8 = 0x06
	STOCChangeSide     uint8 = 0x07
	STOCWaitingSide    uint8 = 0x08
	STOCJoinGame       uint8 = 0x12
	STOCTypeChange     uint8 = 0x13
	STOCDuelStart      uint8 = 0x15
	STOCDuelEnd        uint8 = 0x16
	STOCReplay         uint8 = 0x17
	STOCTimeLimit      uint8 = 0x18
	STOCChat           uint8 = 0x19
	STOCHSPlayerEnter  uint8 = 0x20
	STOCHSPlayerChange uint8 = 0x21
	STOCHSWatchChange  uint8 = 0x22
	STOCChat2          uint8 = 0xf3

	PlayerChangeObserve  uint8 = 0x08
	PlayerChangeReady    uint8 = 0x09
	PlayerChangeNotReady uint8 = 0x0a
	PlayerChangeLeave    uint8 = 0x0b

	// EDOPro v41.0.2 core client version (client 41.0, core 11.0 -> 0x000b0029) & PRO_VERSION 0x1354
	EDOProProVersion    uint16 = 0x1354
	EDOProClientVersion uint32 = 41 | (0 << 8) | (11 << 16) | (0 << 24)
	SrvProClientVersion uint16 = 0x1360
)

// LobbyState mirrors vanilla EDOPro's Host/Join Waiting Room & Side Decking state.
type LobbyState struct {
	InLobby     bool
	IsHost      bool
	SelfSlot    int // 0..3 for duelist, 7 for spectator
	IsTag       bool
	Players     [4]string
	Ready       [4]bool
	Observers   int
	SideDecking bool
	WaitingSide bool
	StatusText  string
}

// NetClient implements the YGOPro / EDOPro / SrvPro TCP duel protocol in pure Go.
type NetClient struct {
	Host     string
	Port     int
	GameID   uint32 // EDOPro roomid when joining an existing room on an EDOPro server
	Pass     string
	IsSrvPro bool
	Name     string
	Deck     *data.Deck
	DB       *data.CardDB

	conn   net.Conn
	sendMu sync.Mutex
	closed bool

	OnStatus     func(status string)
	OnChat       func(sender, text string)
	OnSelectHand func()
	OnSelectTP   func()
	OnGameMsg    func(msgType uint8, payload []byte, compat bool)
	OnError      func(err error)
	OnLobby      func(fn func(*LobbyState))
	OnTimeLimit  func(player uint8, leftSec int)
	OnPlayerJoin func()
}

func (c *NetClient) Connect() error {
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	conn, err := net.DialTimeout("tcp", addr, 8*time.Second)
	if err != nil {
		return err
	}
	c.conn = conn

	// 1. Send CTOS_PLAYER_INFO (40 bytes UTF-16LE nickname)
	nameBuf := encodeUTF16Fixed(c.Name, 20)
	if err := c.sendPacket(CTOSPlayerInfo, nameBuf); err != nil {
		_ = conn.Close()
		return err
	}

	// 2. Send CTOS_JOIN_GAME (48 bytes for SrvPro, 52 bytes with gameid + ClientVersion for EDOPro)
	passBuf := encodeUTF16Fixed(c.Pass, 20)
	var join []byte
	if c.IsSrvPro {
		join = make([]byte, 48)
		binary.LittleEndian.PutUint16(join[0:2], SrvProClientVersion)
		copy(join[8:48], passBuf)
	} else {
		join = make([]byte, 52)
		binary.LittleEndian.PutUint16(join[0:2], EDOProProVersion)
		binary.LittleEndian.PutUint32(join[4:8], c.GameID)
		copy(join[8:48], passBuf)
		binary.LittleEndian.PutUint32(join[48:52], EDOProClientVersion)
	}
	if err := c.sendPacket(CTOSJoinGame, join); err != nil {
		_ = conn.Close()
		return err
	}

	go c.readLoop()
	return nil
}

func (c *NetClient) SendDeck(d *data.Deck) error {
	if d == nil {
		return nil
	}
	if c.IsSrvPro && c.DB != nil {
		const cardTypeSkill uint32 = 0x8000000
		for _, id := range d.Main {
			if card := c.DB.Cards[id]; card != nil && card.Type&cardTypeSkill != 0 {
				msg := fmt.Sprintf("Skill card %q is not supported on SrvPro servers — remove it before readying up.", card.Name)
				if c.OnStatus != nil {
					c.OnStatus(msg)
				}
				return fmt.Errorf("%s", msg)
			}
		}
	}
	c.Deck = d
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

func (c *NetClient) SendReady() error         { return c.sendPacket(CTOSHSReady, nil) }
func (c *NetClient) SendNotReady() error      { return c.sendPacket(CTOSHSNotReady, nil) }
func (c *NetClient) SendStart() error         { return c.sendPacket(CTOSHSStart, nil) }
func (c *NetClient) SendToDuelist() error     { return c.sendPacket(CTOSHSToDuelist, nil) }
func (c *NetClient) SendToObserver() error    { return c.sendPacket(CTOSHSToObserver, nil) }
func (c *NetClient) SendKick(slot uint8) error { return c.sendPacket(CTOSHSKick, []byte{slot}) }
func (c *NetClient) SendTimeConfirm() error   { return c.sendPacket(CTOSTimeConfirm, nil) }
func (c *NetClient) SendLeaveGame() error     { return c.sendPacket(CTOSLeaveGame, nil) }
func (c *NetClient) SendSurrender() error     { return c.sendPacket(CTOSSurrender, nil) }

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

func (c *NetClient) updateLobby(fn func(*LobbyState)) {
	if c.OnLobby != nil {
		c.OnLobby(fn)
	}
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
			isTag := len(payload) >= 7 && payload[6] == 2
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = true
				ls.IsTag = isTag
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.StatusText = "In Waiting Room — Ready up when prepared"
			})
			if c.OnStatus != nil {
				c.OnStatus("Joined room — waiting in lobby")
			}
			_ = c.SendDeck(c.Deck)

		case STOCTypeChange:
			if len(payload) >= 1 {
				t := payload[0]
				slot := int(t & 0x0f)
				isHost := (t>>4)&0x0f != 0
				c.updateLobby(func(ls *LobbyState) {
					ls.SelfSlot = slot
					ls.IsHost = isHost
				})
			}

		case STOCHSPlayerEnter:
			if len(payload) >= 41 {
				name := decodeUTF16Z(payload[0:40])
				pos := int(payload[40])
				if pos >= 0 && pos < 4 {
					c.updateLobby(func(ls *LobbyState) {
						ls.Players[pos] = name
						ls.Ready[pos] = false
					})
				}
				if c.OnPlayerJoin != nil {
					c.OnPlayerJoin()
				}
			}

		case STOCHSPlayerChange:
			if len(payload) >= 1 {
				st := payload[0]
				pos := int((st >> 4) & 0x0f)
				state := st & 0x0f
				if pos >= 0 && pos < 4 {
					c.updateLobby(func(ls *LobbyState) {
						switch state {
						case PlayerChangeReady:
							ls.Ready[pos] = true
						case PlayerChangeNotReady:
							ls.Ready[pos] = false
						case PlayerChangeLeave:
							ls.Players[pos] = ""
							ls.Ready[pos] = false
						case PlayerChangeObserve:
							ls.Players[pos] = ""
							ls.Ready[pos] = false
							ls.Observers++
						default:
							if int(state) < 4 {
								dst := int(state)
								ls.Players[dst] = ls.Players[pos]
								ls.Ready[dst] = false
								ls.Players[pos] = ""
								ls.Ready[pos] = false
							}
						}
					})
				}
			}

		case STOCHSWatchChange:
			if len(payload) >= 2 {
				cnt := int(binary.LittleEndian.Uint16(payload[0:2]))
				c.updateLobby(func(ls *LobbyState) {
					ls.Observers = cnt
				})
			}

		case STOCChangeSide:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = true
				ls.WaitingSide = false
				ls.StatusText = "Side Decking for Next Game"
			})
			if c.OnStatus != nil {
				c.OnStatus("Side Decking for next match game...")
			}

		case STOCWaitingSide:
			c.updateLobby(func(ls *LobbyState) {
				ls.SideDecking = false
				ls.WaitingSide = true
				ls.StatusText = "Waiting for opponent to finish Side Decking..."
			})
			if c.OnStatus != nil {
				c.OnStatus("Waiting for opponent to finish Side Decking...")
			}

		case STOCSelectHand:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
			})
			if c.OnSelectHand != nil {
				c.OnSelectHand()
			} else {
				_ = c.SendHandResult(1)
			}
			if c.OnStatus != nil {
				c.OnStatus("Rock-Paper-Scissors...")
			}

		case STOCSelectTP:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
			})
			if c.OnSelectTP != nil {
				c.OnSelectTP()
			} else {
				_ = c.SendTPResult(true)
			}
			if c.OnStatus != nil {
				c.OnStatus("Choose turn order...")
			}

		case STOCTimeLimit:
			if len(payload) >= 3 {
				player := payload[0]
				left := int(binary.LittleEndian.Uint16(payload[1:3]))
				if c.OnTimeLimit != nil {
					c.OnTimeLimit(player, left)
				}
				_ = c.SendTimeConfirm()
			}

		case STOCChat, STOCChat2:
			if len(payload) >= 4 {
				player := binary.LittleEndian.Uint16(payload[0:2])
				txt := decodeUTF16Z(payload[2:])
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
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.StatusText = "Duel Started!"
			})
			if c.OnStatus != nil {
				c.OnStatus("Duel Started!")
			}

		case STOCGameMsg:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
			})
			if len(payload) > 0 && c.OnGameMsg != nil {
				c.OnGameMsg(payload[0], payload[1:], c.IsSrvPro)
			}

		case STOCErrorMsg:
			if c.OnStatus != nil {
				c.OnStatus(c.formatErrorMsg(payload))
			}

		case STOCDuelEnd:
			if c.OnStatus != nil {
				c.OnStatus("Duel finished.")
			}
		}
	}
}

func decodeUTF16Z(raw []byte) string {
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	n := 0
	for n < len(u16) && u16[n] != 0 {
		n++
	}
	return string(utf16.Decode(u16[:n]))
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

// formatErrorMsg decodes YGOPro/EDOPro STOC_ERROR_MSG payloads (deck errors, card IDs, version mismatches).
func (c *NetClient) formatErrorMsg(payload []byte) string {
	if len(payload) == 0 {
		return "Server rejected request"
	}
	errType := payload[0]
	var param uint32
	if len(payload) >= 8 {
		// STOC_ErrorMsg struct has 3 bytes padding after uint8 msg before uint32 code
		param = binary.LittleEndian.Uint32(payload[4:8])
	} else if len(payload) >= 5 {
		param = binary.LittleEndian.Uint32(payload[1:5])
	}
	switch errType {
	case 1: // ERRMSG_JOINERROR
		switch param {
		case 0:
			return "Join failed: invalid room or password"
		case 1:
			return "Join failed: room is full"
		default:
			return fmt.Sprintf("Join failed (code %d)", param)
		}
	case 2: // ERRMSG_DECKERROR
		reason := param >> 28
		cardID := param & 0x0fffffff
		cardLabel := fmt.Sprintf("Card #%d", cardID)
		if cardID != 0 && c.DB != nil {
			if card := c.DB.Cards[cardID]; card != nil && card.Name != "" {
				cardLabel = card.Name
			}
		}
		switch reason {
		case 1:
			return fmt.Sprintf("Deck rejected: %s violates the room banlist", cardLabel)
		case 2:
			return fmt.Sprintf("Deck rejected: %s is OCG-only", cardLabel)
		case 3:
			return fmt.Sprintf("Deck rejected: %s is TCG-only", cardLabel)
		case 4:
			return fmt.Sprintf("Deck rejected: unknown card %s", cardLabel)
		case 5:
			return fmt.Sprintf("Deck rejected: too many copies of %s", cardLabel)
		case 6:
			return "Deck rejected: invalid Main Deck card count"
		case 7:
			return "Deck rejected: invalid Extra Deck card count"
		case 8:
			return "Deck rejected: invalid Side Deck card count"
		case 9:
			return fmt.Sprintf("Deck rejected: %s is a forbidden card type", cardLabel)
		default:
			if cardID != 0 {
				return fmt.Sprintf("Deck rejected: invalid card %s (reason %d)", cardLabel, reason)
			}
			return fmt.Sprintf("Deck rejected (code 0x%x)", param)
		}
	case 3: // ERRMSG_SIDEERROR
		return "Side Deck rejected: Main/Extra/Side counts must match the original deck"
	case 4: // ERRMSG_VERERROR
		return fmt.Sprintf("Client version mismatch (server expects 0x%x)", param)
	default:
		return fmt.Sprintf("Server rejected request (error %d, code 0x%x)", errType, param)
	}
}
