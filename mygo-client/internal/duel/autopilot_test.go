package duel

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestComputeBotResponseSelectCardCompatModes(t *testing.T) {
	basePrompt := Prompt{
		Kind: PromptSelectCard,
		Min:  2,
		Max:  2,
		Cards: []CardChoice{
			{Index: 0, Code: 1001},
			{Index: 1, Code: 1002},
			{Index: 2, Code: 1003},
		},
	}

	// EDOPro 32-bit response format: [type=0:u32][count=2:u32][idx0:u32][idx1:u32] = 16 bytes
	stEDO := &DuelState{CompatMode: false, ActivePrompt: basePrompt}
	respEDO := computeBotResponse(stEDO, 0)
	if len(respEDO) != 16 {
		t.Fatalf("expected 16-byte EDOPro select card response, got %d bytes", len(respEDO))
	}
	if got := binary.LittleEndian.Uint32(respEDO[4:8]); got != 2 {
		t.Fatalf("expected count=2 in EDOPro response, got %d", got)
	}

	// SrvPro / YGOPro 8-bit compat response format: [count=2:u8][idx0:u8][idx1:u8] = 3 bytes
	stSrv := &DuelState{CompatMode: true, ActivePrompt: basePrompt}
	respSrv := computeBotResponse(stSrv, 0)
	if len(respSrv) != 3 {
		t.Fatalf("expected 3-byte SrvPro compat select card response, got %d bytes", len(respSrv))
	}
	if respSrv[0] != 2 || respSrv[1] != 0 || respSrv[2] != 1 {
		t.Fatalf("unexpected SrvPro compat response bytes: %v", respSrv)
	}
}

func TestOnlineCPUChangesNextDecision(t *testing.T) {
	// With protection already on the field, extending under Maxx "C" gives
	// the opponent another draw. Standard conserves resources; Combo extends.
	extend := ActionOption{Category: 1, Loc: LocHand, Code: 23, Index: 2}
	st, tactics := tacticalDuel(extend)
	st.IsOnline = true
	st.MZone[0][0] = &FieldCard{Code: 84815190, Pos: PosFaceUpAttack}
	st.botReads.turn[1].maxxC = true
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	sess := &Session{Mode: "online", State: st, botTactics: *tactics, netCli: &NetClient{conn: client}}
	prompt := st.ActivePrompt
	for _, tc := range []struct {
		level, style string
		retries      int
		want         uint32
	}{
		{"Fast", "Adaptive", 0, idleWire(extend)},
		{"Standard", "Adaptive", 0, 7},
		{"Standard", "Combo", 0, idleWire(extend)},
		{"Strong", "Control", 0, 7},
		{"Master", "Aggressive", 0, idleWire(extend)},
		{"Tournament", "Competitive", 0, 7},
		{"Tournament", "Competitive", 1, idleWire(extend)}, // skip rejected override
	} {
		st.ActivePrompt = prompt
		sess.onlineRetries = tc.retries
		sess.SetOnlineCPU(tc.level, tc.style)
		if sess.IsAutoPilot() || st.AutoPilot {
			t.Fatal("changing settings took control away from the player")
		}
		if !sess.SetAutoPilot(true) {
			t.Fatal("could not enable CPU Auto with a pending prompt")
		}
		server.SetReadDeadline(time.Now().Add(2 * time.Second))
		kind, resp, err := readFrame(server)
		if err != nil || kind != CTOSResponse || len(resp) != 4 || binary.LittleEndian.Uint32(resp) != tc.want {
			t.Fatalf("%s/%s packet %d response %v, want %#x (error: %v)", tc.level, tc.style, kind, resp, tc.want, err)
		}
		sess.SetAutoPilot(false)
	}
}

func TestSessionAutoPilotToggle(t *testing.T) {
	// Online session supports AutoPilot toggling
	online := &Session{
		Mode:  "online",
		State: NewDuelState(nil, "Online Test", "Player", "Opponent", 8000),
	}
	if online.IsAutoPilot() {
		t.Fatal("expected AutoPilot off by default")
	}
	if !online.SetAutoPilot(true) || !online.IsAutoPilot() || !online.State.AutoPilot {
		t.Fatal("expected SetAutoPilot(true) to enable AutoPilot in online mode")
	}
	if online.SetAutoPilot(false) || online.IsAutoPilot() || online.State.AutoPilot {
		t.Fatal("expected SetAutoPilot(false) to disable AutoPilot in online mode")
	}

	// Replay session does not allow AutoPilot
	replay := &Session{
		Mode:  "replay",
		State: NewDuelState(nil, "Replay", "P1", "P2", 8000),
	}
	if replay.SetAutoPilot(true) || replay.IsAutoPilot() {
		t.Fatal("expected replay mode to reject AutoPilot")
	}
}

func TestAutoPilotChainTargetPriority(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			7084129:  {ID: 7084129, Name: "Magician's Rod", Type: data.TypeMonster | data.TypeEffect, ATK: 1600, DescEN: "When this card is Normal Summoned: You can add 1 Spell/Trap from your Deck to your hand."},
			53038956: {ID: 53038956, Name: "Dark Magician of Destruction", Type: data.TypeMonster | data.TypeEffect | data.TypeFusion, ATK: 2800, DescEN: "If this card is Special Summoned: You can add 1 card that mentions Dark Magician from your Deck to your hand."},
			38033121: {ID: 38033121, Name: "Dark Magician Girl", Type: data.TypeMonster | data.TypeEffect, ATK: 2000, DescEN: "Gains 300 ATK for every Dark Magician in either GY."},
		},
	}
	st := NewDuelState(db, "ChainTarget", "Playmaker", "Opponent", 8000)
	st.CompatMode = true
	st.MZone[1][0] = &FieldCard{Code: 53038956, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 2800}
	st.MZone[1][1] = &FieldCard{Code: 7084129, Con: 1, Loc: LocMZone, Seq: 1, Pos: PosFaceUpAttack, ATK: 1600}
	// CL1 is Magician's Rod (1600 ATK) while Dark Magician of Destruction (2800 ATK Fusion) is idle on field.
	st.ChainStack = []ChainLink{
		{LinkNo: 1, Code: 7084129, Con: 1, Loc: LocMZone, Seq: 1, Name: "Magician's Rod"},
	}
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		SelectHint: 573, // Classic HINTMSG_DISABLE (Imperm / Veiler)
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: 53038956, Con: 1, Loc: LocMZone, Seq: 0},
			{Index: 1, Code: 7084129, Con: 1, Loc: LocMZone, Seq: 1},
		},
	}
	resp := computeBotResponse(st, 0)
	if len(resp) != 2 || resp[0] != 1 || resp[1] != 1 {
		t.Fatalf("expected Imperm/Veiler to target CL1 Magician's Rod (idx 1), got %v", resp)
	}

	// Even with Neutral hint (551/0) and an unknown card code on CL1, active ChainStack monster must win over idle monster.
	st.MZone[1][0] = &FieldCard{Code: 38033121, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 2000}
	st.MZone[1][2] = &FieldCard{Code: 99999999, Con: 1, Loc: LocMZone, Seq: 2, Pos: PosFaceUpAttack, ATK: 2800}
	st.ChainStack = []ChainLink{
		{LinkNo: 1, Code: 99999999, Con: 1, Loc: LocMZone, Seq: 2, Name: "Unknown Boss"},
	}
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		SelectHint: 0,
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: 38033121, Con: 1, Loc: LocMZone, Seq: 0},
			{Index: 1, Code: 99999999, Con: 1, Loc: LocMZone, Seq: 2},
		},
	}
	resp2 := computeBotResponse(st, 0)
	if len(resp2) != 2 || resp2[0] != 1 || resp2[1] != 1 {
		t.Fatalf("expected Veiler to target active CL1 monster (idx 1), got %v", resp2)
	}
}

func TestAutoPilotBanishTriggerSynergy(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			68337209: {ID: 68337209, Name: "Maliss in Underground", Type: data.TypeSpell | data.TypeField, DescEN: "When this card is activated: You can banish 1 Maliss card from your hand, Deck, or GY."},
			69272449: {ID: 69272449, Name: "Maliss <P> White Rabbit", Type: data.TypeMonster | data.TypeEffect, ATK: 1200, DescEN: "If this card is Normal or Special Summoned: You can Set 1 Maliss Trap from your Deck. If this card is banished: You can pay 300 LP; Special Summon it."},
		},
	}
	st := NewDuelState(db, "BanishSynergy", "Playmaker", "Opponent", 8000)
	st.CompatMode = true
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		SelectHint: 503, // HINTMSG_REMOVE
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: 68337209, Con: 0, Loc: LocDeck, Seq: 0},
			{Index: 1, Code: 69272449, Con: 0, Loc: LocDeck, Seq: 1},
		},
	}
	resp := computeBotResponse(st, 0)
	if len(resp) != 2 || resp[0] != 1 || resp[1] != 1 {
		t.Fatalf("expected Maliss in Underground to banish White Rabbit (idx 1) instead of Underground (idx 0), got %v", resp)
	}
}

func TestAutoPilotOwnTurnHandtrapAndImpermGuard(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			42141493: {ID: 42141493, Name: "Mulcharmy Fuwalos", Type: data.TypeMonster | data.TypeEffect, ATK: 100, DescEN: "During the Main Phase (Quick Effect): You can discard this card; draw 1 card each time your opponent Special Summons."},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", Type: data.TypeTrap, DescEN: "Target 1 face-up monster your opponent controls; negate its effects."},
			9484285:  {ID: 9484285, Name: "Vanilla Beater", Type: data.TypeMonster | data.TypeEffect, ATK: 1400, DescEN: "Once per turn: You can gain 500 LP."},
		},
	}
	st := NewDuelState(db, "OwnTurnGuard", "Playmaker", "Opponent", 8000)
	st.MZone[1][0] = &FieldCard{Code: 9484285, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 1400}

	// Only Mulcharmy Fuwalos activate and Imperm activate (plus Set Imperm) on own MP1 with empty board:
	// must NOT fire Fuwalos or Imperm; should Set Imperm (category 4, index 0) instead!
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 5, Index: 0, Code: 42141493, Loc: LocHand}, // Activate Fuwalos
			{Category: 5, Index: 1, Code: 10045474, Loc: LocHand}, // Activate Imperm
			{Category: 4, Index: 0, Code: 10045474, Loc: LocHand}, // Set Imperm
		},
	}
	resp := computeBotResponse(st, 0)
	got := binary.LittleEndian.Uint32(resp)
	want := uint32((0 << 16) | 4) // Set Imperm
	if got != want {
		t.Fatalf("expected bot to Set Imperm (0x%x) instead of firing Fuwalos/Imperm on empty own turn, got 0x%x", want, got)
	}
}

func TestAutoPilotNormalSummonStarterAndTyphonSequencing(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			96676583: {ID: 96676583, Name: "Maliss <P> Chessy Cat", Type: data.TypeMonster | data.TypeEffect, ATK: 1500, DescEN: "During your Main Phase: You can banish 1 Maliss card from your hand, then you can draw 2 cards."},
			69272449: {ID: 69272449, Name: "Maliss <P> White Rabbit", Type: data.TypeMonster | data.TypeEffect, ATK: 1200, DescEN: "If this card is Normal or Special Summoned: You can Set 1 Maliss Trap from your Deck."},
			93039339: {ID: 93039339, Name: "Super Starslayer TY-PHON - Sky Crisis", Type: data.TypeMonster | data.TypeEffect | data.TypeXyz, ATK: 2900, DescEN: "If you Xyz Summon this card this way, you cannot Normal or Special Summon monsters for the rest of this turn."},
		},
	}
	st := NewDuelState(db, "Sequencing", "Playmaker", "Opponent", 8000)
	st.MZone[1][0] = &FieldCard{Code: 96676583, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 2900}

	// 1. Holding White Rabbit (1200 ATK on-summon setter) and Chessy Cat (1500 ATK): must Normal Summon White Rabbit first.
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 0, Index: 0, Code: 96676583, Loc: LocHand}, // Normal Summon Chessy Cat
			{Category: 0, Index: 1, Code: 69272449, Loc: LocHand}, // Normal Summon White Rabbit
		},
	}
	resp := computeBotResponse(st, 0)
	if got, want := binary.LittleEndian.Uint32(resp), uint32((1<<16)|0); got != want {
		t.Fatalf("expected Normal Summon White Rabbit (0x%x), got 0x%x", want, got)
	}

	// 2. With Chessy Cat on field (activatable draw 2) and TY-PHON available in Extra Deck:
	// must activate Chessy Cat BEFORE locking summons with TY-PHON.
	st.MZone[0][0] = &FieldCard{Code: 96676583, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 1500}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 1, Index: 0, Code: 93039339, Loc: LocExtra}, // SpSummon TY-PHON
			{Category: 5, Index: 0, Code: 96676583, Loc: LocMZone}, // Activate Chessy Cat
		},
	}
	resp2 := computeBotResponse(st, 0)
	if got, want := binary.LittleEndian.Uint32(resp2), uint32((0<<16)|5); got != want {
		t.Fatalf("expected Activate Chessy Cat (0x%x) before summon-locking TY-PHON, got 0x%x", want, got)
	}

	// 3. When no other combo/activate plays remain against an opponent monster, TY-PHON IS chosen as last resort.
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 1, Index: 0, Code: 93039339, Loc: LocExtra},
		},
	}
	resp3 := computeBotResponse(st, 0)
	if got, want := binary.LittleEndian.Uint32(resp3), uint32((0<<16)|1); got != want {
		t.Fatalf("expected TY-PHON last-resort SpSummon (0x%x), got 0x%x", want, got)
	}
}
