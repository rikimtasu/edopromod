package duel

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestNativeMalissOpening(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	if !HasYGOProCore(root) {
		t.Skip("local Fluorohydride core unavailable")
	}
	db, err := data.LoadCardDBWithProfile(root, "en", CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}
	player, bot := &data.Deck{Extra: []uint32{malissBinder, malissCrypter, 9763474}}, &data.Deck{}
	for range 40 {
		player.Main = append(player.Main, 89631139)
		bot.Main = append(bot.Main, 89631139)
	}
	player.Main[0] = malissDormouse
	copy(player.Main[6:], []uint32{malissRabbit, malissCat, malissTB11, 94722358, 20726052, malissHare})
	s, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{PlayerDeck: player, BotDeck: bot, Core: CoreYGOPro, BotEngine: "builtin", BotThinkMs: 400, NoShuffle: true, GoFirstMode: "first", DisableAutoSave: true, BotExplain: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st := s.State
	for i := 0; i < 60 && st.Turn == 1; i++ {
		p := st.ActivePrompt
		if p.Kind == PromptIdleCmd && st.botReads.turn[0].activated[malissBinder] {
			for _, fc := range st.SZone[0] {
				if fc != nil && !fc.IsFaceUp() && s.BotTelemetry().RetryRecoveries == 0 {
					return
				}
			}
		}
		resp := computeBotResponse(st, 0)
		if p.Kind == PromptIdleCmd && i > 0 {
			resp = comboInt(7)
		}
		resp = s.botTactics.decide(st, resp, true)
		if p.Kind == PromptIdleCmd && binary.LittleEndian.Uint32(resp) == 7 {
			break
		}
		s.SendBytes(resp)
	}
	t.Fatalf("did not set a Trap with White Binder: %v", st.Log)
}

func TestMainPhaseDamageBeforeLink(t *testing.T) {
	link := ActionOption{Category: 1, Code: 90, Loc: LocExtra, Index: 3}
	st, coach := tacticalDuel(link)
	st.Turn, st.ActivePrompt.CanBP = 2, true
	st.DB.Cards[90] = &data.Card{ID: 90, Type: data.TypeMonster | data.TypeLink, LevelRaw: 2, ATK: 1900}
	st.MZone[0][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 1500}
	st.MZone[0][1] = &FieldCard{Pos: PosFaceUpAttack, ATK: 2500}
	checkTactic(t, coach, st, idleWire(link), 6)
	st.MZone[0][2] = &FieldCard{Pos: PosFaceUpDefense, DEF: 1000}
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpDefense, DEF: 1400}
	st.LP[1] = 2500
	checkTactic(t, coach, st, idleWire(link), 6)
	checkTactic(t, coach, st, 7, 6)
	st.MZone[1][0].Pos = PosFaceDownDefense
	checkTactic(t, coach, st, 7, 7)
	st.MZone[1][0] = nil
	st.Phase = PhaseMain2
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
}

func TestDefendBeforePassing(t *testing.T) {
	a := ActionOption{Category: 2, Code: 4, Index: 5, Loc: LocMZone}
	st, coach := tacticalDuel(a)
	st.Turn, st.Phase, st.LP[0] = 3, PhaseMain2, 1200
	st.MZone[0][0] = &FieldCard{Code: 4, Pos: PosFaceUpAttack, ATK: 1800, DEF: 400}
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 3000}
	got := coach.decide(st, comboInt(7), true)
	if binary.LittleEndian.Uint32(got) != idleWire(a) || st.MZone[0][0].IsDefense() || coach.changes != 1 {
		t.Fatalf("unsafe pass or trial mutated live field: %x", got)
	}
	st.botReads.turn[0] = botTurn{}
	st.MZone[1][1] = &FieldCard{Pos: PosFaceUpAttack, ATK: 2000}
	checkTactic(t, coach, st, 7, 7)
	set := ActionOption{Category: 4, Code: 12607053, Loc: LocHand, Index: 2}
	st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, set)
	checkTactic(t, coach, st, 7, idleWire(set))
}

func TestStopActualLethalAttack(t *testing.T) {
	st, coach := tacticalDuel()
	st.TurnPlayer, st.Phase, st.LP[0] = 1, PhaseBattle, 2000
	st.MZone[1][1] = &FieldCard{Pos: PosFaceUpAttack, ATK: 2500}
	st.MZone[0][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 1000}
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Cancelable: true, Cards: []CardChoice{{Code: 123}, {Code: 12607053, Loc: LocSZone, Index: 1}}}
	const pass = ^uint32(0)
	st.ApplyMessage(MsgAttack, []byte{1, 4, 1, 1, 0, 4, 0, 1}, true)
	checkTactic(t, coach, st, pass, pass)
	st.LP[0] = 1500
	checkTactic(t, coach, st, pass, 1)
	st.LP[0] = 2500
	st.ApplyMessage(MsgAttack, []byte{1, 4, 1, 1, 0, 0, 0, 0}, true)
	checkTactic(t, coach, st, pass, 1)
	st.ApplyMessage(MsgAttackDisabled, nil, true)
	checkTactic(t, coach, st, pass, pass)
}

func TestMalissRecheckLinkPayoffs(t *testing.T) {
	binder := ActionOption{Category: 1, Code: malissBinder, Index: 2, Loc: LocExtra}
	crypter := ActionOption{Category: 1, Code: malissCrypter, Index: 3, Loc: LocExtra}
	st, coach := tacticalDuel(binder, crypter)
	st.DB.Cards[malissTB11] = &data.Card{ID: malissTB11, Setcode: 0x1bf}
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 1500}
	st.Removed[0] = []*FieldCard{{Code: malissTB11, Pos: PosFaceDownDefense}}
	checkTactic(t, coach, st, 7, idleWire(binder))
	st.botReads.turn[0] = botTurn{}
	st.Removed[0][0].Pos = PosFaceUpAttack
	checkTactic(t, coach, st, 7, idleWire(crypter))
	st.botReads.turn[0] = botTurn{}
	st.botReads.turn[1].maxxC = true
	checkTactic(t, coach, st, 7, 7)
	st.ActivePrompt = Prompt{Kind: PromptSelectEffectYN, EffectCode: malissBinder, EffectLoc: LocRemoved}
	st.LP[0] = 900
	checkTactic(t, coach, st, 1, 0)
	st.ActivePrompt.EffectLoc = LocMZone
	checkTactic(t, coach, st, 1, 1)
}

func TestMalissBanishTargets(t *testing.T) {
	for _, compat := range []bool{false, true} {
		st, coach := tacticalDuel()
		st.CompatMode = compat
		st.ChainStack = []ChainLink{{Code: malissDormouse, Solving: true}}
		st.ActivePrompt = Prompt{Kind: PromptSelectCard, Min: 1, Max: 1, SelectHint: 503, Cards: []CardChoice{{Code: malissCat, Loc: LocDeck}, {actorCode: malissRabbit, Index: 1, Loc: LocDeck}}}
		cat, rabbit := encodeCardSelection([]int{0}, compat), encodeCardSelection([]int{1}, compat)
		if got := coach.decide(st, cat, true); !bytes.Equal(got, rabbit) {
			t.Fatalf("missed Rabbit: %x", got)
		}
		st.botReads.turn[0].banishedEffect = map[uint32]bool{malissRabbit: true}
		if got := coach.decide(st, rabbit, true); !bytes.Equal(got, cat) {
			t.Fatalf("reused a spent effect: %x", got)
		}
		if got := coach.decide(st, comboInt(-1), true); !bytes.Equal(got, comboInt(-1)) {
			t.Fatalf("rewrote cancel: %x", got)
		}
	}
}
