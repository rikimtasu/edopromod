// compare.py overlays this file into the client under test. The normal client
// build has no dependency on the EDOPBot source tree.
package duel

import (
	"encoding/binary"
	"encoding/json"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"edopbot/adapter"
	"edopromod/mygo-client/internal/data"
)

type soloDeal struct {
	Seed     uint64
	Opponent string
	Seat     int
	Hand     []uint32
	Winner   int // mapped to the client's perspective: 0 wins, 1 loses, 2 draws
	Turn     int
	Draws    int // candidate's draws during the opponent's first turn
}

type soloMatch struct {
	DuelEngine
	bots    [2]*adapter.Bot
	deal    *soloDeal
	session *Session
	bridges [2]*BotBridge
}

// Use the client's actual refresh schedule, masking and zone cache. Only
// update frames need to go through this write-only, in-process connection;
// Observe and Choose already receive the other messages and prompts.
type soloZoneSink struct {
	net.Conn
	bot *adapter.Bot
}

func (s soloZoneSink) Write(frame []byte) (int, error) {
	if len(frame) >= 4 && frame[2] == STOCGameMsg && frame[3] == MsgUpdateData {
		s.bot.Observe(MsgUpdateData, frame[4:])
	}
	return len(frame), nil
}

func (m *soloMatch) PopMessages() []RawPacket {
	packets := m.DuelEngine.PopMessages()
	for _, p := range packets {
		for seat, b := range m.bots {
			if m.session != nil && p.Type == MsgNewTurn {
				m.session.forwardToBridgeLocked(m.bridges[seat], p, false, -1)
			}
			b.Observe(p.Type, p.Data)
		}
		switch p.Type {
		case MsgNewTurn:
			m.deal.Turn++
		case MsgDraw:
			if m.deal.Turn == 2-m.deal.Seat && int(p.Data[0]) == m.deal.Seat {
				m.deal.Draws += int(p.Data[1])
			}
		}
	}
	return packets
}

func (m *soloMatch) play(t *testing.T, root string, st *DuelState) {
	defer m.Close()
	if os.Getenv("SOLO_ZONE_UPDATES") == "1" {
		m.session = &Session{State: st, CoreKind: CoreYGOPro, native: m.DuelEngine}
		for seat, bot := range m.bots {
			b := &BotBridge{BotTeam: byte(seat), conn: soloZoneSink{bot: bot}}
			m.bridges[seat] = b
			m.session.sendZoneUpdateToBotLocked(b, byte(seat), LocExtra)
		}
	}
	coach := newBotTactics(filepath.Join(root, "config", "chokepoints.json"), SoloOptions{BotThinkMs: 400, BotStyle: "Adaptive"})
	var attack botAttack
	for range 3000 {
		raw, ok := nextComboPrompt(t.Context(), st, m)
		if !ok {
			t.Fatalf("deal %d: rejected command or no prompt", m.deal.Seed)
		}
		if st.Winner >= 0 {
			m.deal.Winner = st.Winner
			return
		}
		if raw == "\x00" {
			sendComboChoice(st, m, comboChoice{response: comboInt(0)})
			continue
		}
		actor := st.ActivePrompt.Player
		if m.session != nil {
			m.session.forwardToBridgeLocked(m.bridges[actor], RawPacket{Type: raw[0], Data: []byte(raw[1:])}, true, actor)
		}
		resp, err := m.bots[actor].Choose(t.Context(), raw)
		if err != nil || len(resp) == 0 {
			t.Fatalf("deal %d: no response: %v", m.deal.Seed, err)
		}
		if actor == m.deal.Seat {
			m.SyncFromCore(st)
			resp = coach.decide(st, attack.review(st, resp, true), true)
		}
		sendComboChoice(st, m, comboChoice{response: resp})
	}
	t.Fatalf("deal %d: step limit", m.deal.Seed)
}

func TestTacticalSoloDeals(t *testing.T) {
	root := os.Getenv("SOLO_ROOT")
	db, err := data.LoadCardDBWithProfile(root, "en", CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}
	index, err := adapter.Load(filepath.Join(root, "config", "card_index_ygopro.db"))
	if err != nil {
		t.Fatal(err)
	}
	load := func(path string) *data.Deck {
		d, err := data.LoadDeck(path)
		if err != nil || len(d.Main) < 40 || len(d.Main) > 60 || len(d.Extra) > 15 {
			t.Fatalf("invalid deck %s: %v", path, err)
		}
		return d
	}
	candidate := load(os.Getenv("SOLO_DECK"))
	var opening []uint32
	if s := os.Getenv("SOLO_OPENING"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		opening = benchDeal(candidate, n, 0).Main[:5]
	}
	var opponents []*data.Deck
	for _, pattern := range []string{"deck/*.ydk", "deck/rivals/*.ydk"} {
		paths, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			opponents = append(opponents, load(path))
		}
	}
	seed, err := strconv.ParseUint(os.Getenv("SOLO_SEED"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(os.Getenv("SOLO_GAMES"))
	if err != nil || len(opponents) == 0 || n <= 0 {
		t.Fatal("no deals to play")
	}
	f, err := os.Create(os.Getenv("SOLO_OUT"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := json.NewEncoder(f)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := range n {
		opp := opponents[i%len(opponents)]
		seat := (i / len(opponents)) % 2
		if opening != nil {
			seat = 0
		}
		decks := [2]*data.Deck{}
		decks[seat], decks[1-seat] = candidate, opp
		r := soloDeal{Seed: seed + uint64(i), Opponent: opp.Name, Seat: seat}
		deals := [2]*data.Deck{benchDeal(decks[0], r.Seed, 0), benchDeal(decks[1], r.Seed, 1)}
		if opening != nil {
			deals[0] = PrepareDeckWithStartingHand(deals[0], opening, false)
		}
		r.Hand = deals[seat].Main[:5]
		init := handTestSnapshot{db: db, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startLP: 8000, startHand: 5, deal0: deals[0], deal1: deals[1]}
		rng := rand.New(rand.NewPCG(r.Seed, 2))
		for k := range 4 {
			binary.LittleEndian.PutUint64(init.seed[k*8:], rng.Uint64())
		}
		st, engine, err := init.start(root, false, false)
		if err != nil {
			t.Fatal(err)
		}
		st.LocalPlayer = seat
		m := soloMatch{DuelEngine: engine, deal: &r}
		for j, d := range decks {
			st.DeckCount[j^seat], st.ExtraCount[j^seat] = len(d.Main), len(d.Extra)
			// Give each policy only its original list, never the shuffled order.
			m.bots[j] = adapter.New(index, byte(j), d.Main, d.Extra, [2]int{len(decks[0].Main), len(decks[1].Main)})
		}
		m.play(t, root, st)
		if err := out.Encode(r); err != nil {
			t.Fatal(err)
		}
	}
}
