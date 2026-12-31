package duel

import (
	"bytes"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBlockerRechecksLiveOffers(t *testing.T) {
	connect := ActionOption{Category: 5, Code: aiConnect, Loc: LocHand, Index: 2}
	sub := ActionOption{Category: 5, Code: mathmechSubtraction, Loc: LocHand, Index: 7}
	link := ActionOption{Category: 1, Code: transcodeTalker, Loc: LocExtra, Index: 4}
	st, coach := tacticalDuel(connect, sub)
	st.LocalPlayer, st.ActivePrompt.Player = 1, 1
	st.Turn, st.TurnSummons[0], st.ActivePrompt.CanBP = 2, 2, true
	coach.style = "Combo"
	for i, id := range []uint32{pikariIgnister, doshinIgnister, mathmechSubtraction} {
		st.DB.Cards[id] = &data.Card{ID: id, Type: data.TypeMonster | data.TypeEffect, Race: cyberseRace}
		if i < 2 {
			st.MZone[0][i] = &FieldCard{Code: id, Pos: PosFaceUpAttack, ATK: 100}
		}
	}
	st.DB.Cards[transcodeTalker] = &data.Card{ID: transcodeTalker, Type: data.TypeMonster | data.TypeLink | data.TypeEffect, LevelRaw: 3, ATK: 2300}
	st.Extra[0] = []*FieldCard{{Code: transcodeTalker}}
	st.DB.Cards[35844557] = &data.Card{ID: 35844557, Type: data.TypeMonster, ATK: 1500}
	sword := &FieldCard{Code: 35844557, Pos: PosFaceUpAttack, ATK: 2500}
	st.MZone[1][3] = sword
	keep := func() { t.Helper(); checkTactic(t, coach, st, idleWire(connect), idleWire(connect)) }
	coach.style = "Adaptive"
	keep()
	coach.style = "Combo"
	coach.level = 100
	keep()
	coach.level = 400
	st.ActivePrompt.CanBP = false
	keep()
	st.ActivePrompt.CanBP = true
	st.botReads.turn[1].maxxC = true
	keep()
	st.botReads.turn[1].maxxC = false
	st.TurnSummons[0] = 3
	keep()
	st.TurnSummons[0] = 2
	st.Extra[0][0].Code = 0
	keep()
	st.Extra[0][0].Code = transcodeTalker
	sword.Pos = PosFaceDownDefense
	keep()
	sword.Pos = PosFaceUpAttack
	sword.ATK = 3300
	keep()
	sword.ATK = 2500
	st.MZone[1][0] = &FieldCard{Pos: PosFaceDownDefense}
	keep()
	st.MZone[1][0] = nil
	st.Hand[1] = []*FieldCard{{Code: CardNibiru}} // Not publicly revealed.
	checkTactic(t, coach, st, idleWire(connect), idleWire(sub))
	keep() // Do not retry a cancelled effect.
	st.botReads.turn[0].activate(mathmechSubtraction)
	st.MZone[0][2] = &FieldCard{Code: mathmechSubtraction, Pos: PosFaceUpAttack, ATK: 1000}
	st.TurnSummons[0] = 3
	st.ActivePrompt.Actions = []ActionOption{connect, link}
	keep() // The ATK reduction has not resolved.
	sword.ATK = 1500
	st.ActivePrompt.Actions = []ActionOption{connect}
	keep()
	st.ActivePrompt.Actions = []ActionOption{connect, link}
	checkTactic(t, coach, st, idleWire(connect), idleWire(link))
	keep()
	if coach.blockerSetups[0] != 1 || coach.breakthroughs[0] != 1 || sword.ATK != 1500 {
		t.Fatal("wrong redirect counts or mutated live field")
	}
}

func TestBlockerAttackRequiresOffer(t *testing.T) {
	st, coach := tacticalDuel()
	coach.style = "Combo"
	st.Turn = 2
	st.MZone[0][1] = &FieldCard{Code: mathmechSubtraction, ATK: 1000, Pos: PosFaceUpAttack}
	st.botReads.turn[0].activate(mathmechSubtraction)
	if projectedBattle(st, 0).Found {
		t.Fatal("counted Subtraction as an attacker")
	}
	st.MZone[0][1] = &FieldCard{Code: transcodeTalker, ATK: 2300, Pos: PosFaceUpAttack}
	st.DB.Cards[42] = &data.Card{ID: 42, Type: data.TypeMonster}
	st.MZone[1][0] = &FieldCard{Code: 42, Pos: PosFaceUpAttack, ATK: 1500}
	st.ActivePrompt = Prompt{Kind: PromptBattleCmd, CanM2: true}
	check := func(want int) {
		t.Helper()
		if got := coach.decide(st, comboInt(2), true); !bytes.Equal(got, comboInt(want)) {
			t.Fatalf("got %x, want %x", got, want)
		}
	}
	check(2)
	st.ActivePrompt.Actions = []ActionOption{{Category: 8, Loc: LocMZone, Code: transcodeTalker, Seq: 1, Index: 3}}
	check(3<<16 | 1)
	st.MZone[1][0].ATK = 2500
	check(2)
}

func TestNativeBlocker(t *testing.T) {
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
	player, bot := &data.Deck{Extra: []uint32{transcodeTalker, 24842059, 52698008}}, &data.Deck{}
	for range 40 {
		player.Main = append(player.Main, 89631139)
		bot.Main = append(bot.Main, 91731841) // Gem-Knight Garnet, 1900 ATK
	}
	copy(player.Main, []uint32{16020923, 78751195, mathmechSubtraction, 79015062})
	player.Main[10] = 41306080
	s, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{PlayerDeck: player, BotDeck: bot, Core: CoreYGOPro, BotEngine: "builtin", BotStyle: "Combo", BotThinkMs: 400, NoShuffle: true, GoFirstMode: "second", DisableAutoSave: true, BotExplain: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st := s.State
	// Propose the premature search and Link plays seen in the live trace.
	// Let the native core supply all material, zone, and target choices.
	for i := 0; i < 60 && st.Turn == 2; i++ {
		if st.LP[1] == 6600 && s.botTactics.breakthroughs[0] == 1 && s.BotTelemetry().RetryRecoveries == 0 {
			return
		}
		p := st.ActivePrompt
		resp := computeBotResponse(st, 0)
		switch p.Kind {
		case PromptBattleCmd:
			if p.CanM2 {
				resp = comboInt(2)
			}
		case PromptIdleCmd:
			resp = comboInt(7)
			for _, a := range p.Actions {
				if a.Category == 5 && a.Code == 79015062 || a.Category == 1 && a.Code == 52698008 {
					resp = comboInt(int(idleWire(a)))
				}
			}
		case PromptSelectCard:
			if p.SelectHint == 514 {
				for _, ch := range p.Cards {
					if ch.Con == 0 {
						resp = encodeCardSelection([]int{ch.Index}, st.CompatMode)
						break
					}
				}
			}
		}
		resp = s.botTactics.decide(st, resp, true)
		if p.Kind == PromptIdleCmd && bytes.Equal(resp, comboInt(7)) {
			break
		}
		s.SendBytes(resp)
	}
	t.Fatalf("expected Subtraction into Transcode for 1400 damage; LP=%v setups=%v links=%v log=%v", st.LP, s.botTactics.blockerSetups, s.botTactics.breakthroughs, st.Log)
}
