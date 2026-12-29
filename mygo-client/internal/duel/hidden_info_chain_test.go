package duel

import (
	"encoding/binary"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestDrawAnimationEndsAtLastSlotWithoutRevealingHiddenCards(t *testing.T) {
	st := NewDuelState(makeTestDB(), "", "You", "Opp", 8000)
	st.Hand[1] = []*FieldCard{{Con: 1, Loc: LocHand}}
	var got VisualEvent
	st.OnVisual = func(ev VisualEvent) { got = ev }
	draw := []byte{1}
	for _, v := range []uint32{2, 14558127, PosFaceUpAttack, 10045474, PosFaceDownAttack} {
		draw = binary.LittleEndian.AppendUint32(draw, v)
	}
	st.ApplyMessage(MsgDraw, draw, false)
	if got.Kind != VisualDraw || got.Amount != 2 || got.ToSeq != 2 || got.ToCon != 1 || got.Code != 0 {
		t.Fatalf("wrong final draw animation: %+v", got)
	}
	summon := binary.LittleEndian.AppendUint32(nil, 14558127)
	summon = append(summon, 1, byte(LocMZone))
	summon = binary.LittleEndian.AppendUint32(summon, 0)
	summon = binary.LittleEndian.AppendUint32(summon, PosFaceDownDefense)
	st.ApplyMessage(MsgSpSummoning, summon, false)
	if got.Kind != VisualSpSummon || got.Code != 0 {
		t.Fatalf("hidden special summon exposed in preview: %+v", got)
	}
}

func TestHiddenOpponentInfoSanitizationAndConfirmCards(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Privacy Test", "You", "Opp", 8000)

	// 1. Opponent draws a card face-down in local native mode: code must be masked in Hand[1], logs, and visuals.
	draw := make([]byte, 1+4+4+4)
	draw[0] = 1                                        // raw player 1 (opponent)
	binary.LittleEndian.PutUint32(draw[1:5], 1)        // count = 1
	binary.LittleEndian.PutUint32(draw[5:9], 14558127) // secret Ash Blossom
	binary.LittleEndian.PutUint32(draw[9:13], PosFaceDownAttack)
	st.ApplyMessage(MsgDraw, draw, false)
	if len(st.Hand[1]) != 1 || st.Hand[1][0].Code != 0 {
		t.Fatalf("opponent drawn hand card leaked code: %+v", st.Hand[1])
	}
	if len(st.LogEntries) > 0 && st.LogEntries[len(st.LogEntries)-1].CardCode != 0 {
		t.Fatalf("opponent draw log leaked card code: %+v", st.LogEntries[len(st.LogEntries)-1])
	}

	// 2. Opponent sets a Spell/Trap face-down: code must remain 0.
	mv := make([]byte, 4+10+10+4)
	binary.LittleEndian.PutUint32(mv[0:4], 10045474) // Infinite Impermanence
	mv[4] = 1
	mv[5] = byte(LocHand)
	binary.LittleEndian.PutUint32(mv[6:10], 0)
	binary.LittleEndian.PutUint32(mv[10:14], PosFaceDownAttack)
	mv[14] = 1
	mv[15] = byte(LocSZone)
	binary.LittleEndian.PutUint32(mv[16:20], 2)
	binary.LittleEndian.PutUint32(mv[20:24], PosFaceDownDefense)
	st.ApplyMessage(MsgMove, mv, false)
	if st.SZone[1][2] == nil || st.SZone[1][2].Code != 0 {
		t.Fatalf("opponent face-down S/T leaked code: %+v", st.SZone[1][2])
	}

	// 3. MsgSelectCard targeting opponent's face-down S/T must mask c.Code = 0.
	sel := make([]byte, 1+1+4+4+4+4+10)
	sel[0] = 0
	sel[1] = 1
	binary.LittleEndian.PutUint32(sel[2:6], 1)
	binary.LittleEndian.PutUint32(sel[6:10], 1)
	binary.LittleEndian.PutUint32(sel[10:14], 1)
	binary.LittleEndian.PutUint32(sel[14:18], 10045474)
	sel[18] = 1
	sel[19] = byte(LocSZone)
	binary.LittleEndian.PutUint32(sel[20:24], 2)
	binary.LittleEndian.PutUint32(sel[24:28], PosFaceDownDefense)
	st.ApplyMessage(MsgSelectCard, sel, false)
	if len(st.ActivePrompt.Cards) != 1 || st.ActivePrompt.Cards[0].Code != 0 {
		t.Fatalf("MsgSelectCard leaked opponent face-down S/T code: %+v", st.ActivePrompt.Cards)
	}

	// 4. Native MsgConfirmCards targeting opponent (p=1) must NOT reveal cards to local player (0)!
	confOpp := make([]byte, 1+4+4+1+1+4)
	confOpp[0] = 1 // viewer = opponent only
	binary.LittleEndian.PutUint32(confOpp[1:5], 1)
	binary.LittleEndian.PutUint32(confOpp[5:9], 14558127)
	confOpp[9] = 1
	confOpp[10] = byte(LocHand)
	binary.LittleEndian.PutUint32(confOpp[11:15], 0)
	st.ApplyMessage(MsgConfirmCards, confOpp, false)
	if len(st.RevealedCards) != 0 {
		t.Fatalf("opponent-only MsgConfirmCards leaked into RevealedCards: %v", st.RevealedCards)
	}

	// 5. Native MsgConfirmCards targeting local player (p=0) has NO skip_panel byte: must decode exact card code,
	// populate RevealedCards + ConfirmedZones, and make that confirmed card visible in MsgSelectCard!
	confYou := make([]byte, 1+4+4+1+1+4)
	confYou[0] = 0 // viewer = you
	binary.LittleEndian.PutUint32(confYou[1:5], 1)
	binary.LittleEndian.PutUint32(confYou[5:9], 10045474)
	confYou[9] = 1
	confYou[10] = byte(LocSZone)
	binary.LittleEndian.PutUint32(confYou[11:15], 2)
	st.ApplyMessage(MsgConfirmCards, confYou, false)
	if len(st.RevealedCards) != 1 || st.RevealedCards[0] != 10045474 {
		t.Fatalf("native MsgConfirmCards(p=0) got %v, want [10045474]", st.RevealedCards)
	}
	st.ApplyMessage(MsgSelectCard, sel, false)
	if len(st.ActivePrompt.Cards) != 1 || st.ActivePrompt.Cards[0].Code != 10045474 {
		t.Fatalf("confirmed opponent card should be visible during selection, got %+v", st.ActivePrompt.Cards)
	}

	// 6. MsgChainEnd must auto-clear RevealedCards and ConfirmedZones so cards hide again after the effect resolves.
	st.ApplyMessage(MsgChainEnd, nil, false)
	if len(st.RevealedCards) != 0 || len(st.ConfirmedZones) != 0 {
		t.Fatalf("MsgChainEnd did not clear RevealedCards/ConfirmedZones: rev=%v conf=%v", st.RevealedCards, st.ConfirmedZones)
	}
	st.ApplyMessage(MsgSelectCard, sel, false)
	if len(st.ActivePrompt.Cards) != 1 || st.ActivePrompt.Cards[0].Code != 0 {
		t.Fatalf("opponent set card remained visible after MsgChainEnd: %+v", st.ActivePrompt.Cards)
	}

	// 7. ComputeDeckTracker must never leak opponent hidden hand / face-down set / face-down Extra / face-down Banished.
	st.OpponentSeen = nil
	st.Hand[1] = []*FieldCard{{Code: 14558127, Con: 1, Loc: LocHand, Seq: 0, Pos: PosFaceDownAttack}}
	st.Extra[1] = []*FieldCard{{Code: 89631139, Con: 1, Loc: LocExtra, Seq: 0, Pos: PosFaceDownDefense}}
	st.Removed[1] = []*FieldCard{{Code: 46986414, Con: 1, Loc: LocRemoved, Seq: 0, Pos: PosFaceDownDefense}}
	st.Grave[1] = []*FieldCard{{Code: 10045474, Con: 1, Loc: LocGrave, Seq: 0, Pos: PosFaceUpAttack}}
	snap := ComputeDeckTracker(st, nil, db)
	if len(snap.OpponentCards) != 1 || snap.OpponentCards[0].CardID != 10045474 {
		t.Fatalf("ComputeDeckTracker leaked hidden opponent cards: %+v", snap.OpponentCards)
	}
}

func TestNativeSoloDuelHidesOpponentHandAndExtraDeck(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if !HasYGOProCore(root) {
		t.Skip("Fluorohydride test profile unavailable")
	}
	db, err := data.LoadCardDB(root)
	if err != nil || db == nil {
		t.Skipf("card DB unavailable at %s: %v", root, err)
	}
	// No opening hand traps: an activated card in the Graveyard is public
	// and should appear in the tracker even before the first Main Phase.
	deck := &data.Deck{Extra: []uint32{23995346}}
	for range 10 {
		deck.Main = append(deck.Main, 5053103, 91152256, 89631139, 46986414)
	}

	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		PlayerDeck:      deck,
		BotDeck:         deck,
		DisableAutoSave: true,
		BotEngine:       "builtin",
		GoFirstMode:     "first",
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions failed: %v", err)
	}
	defer sess.Close()

	st := sess.State
	if !st.CompatMode || sess.CoreKind != CoreYGOPro || len(st.Extra[1]) != 1 {
		t.Fatalf("expected a Fluorohydride duel with one opponent Extra Deck card, got core %q, extra %d", sess.CoreKind, len(st.Extra[1]))
	}
	if len(st.Hand[0]) == 0 {
		t.Fatalf("expected human opening hand, got 0")
	}
	for i, c := range st.Hand[0] {
		if c.Code == 0 {
			t.Fatalf("human hand[%d] should have visible code", i)
		}
	}
	if len(st.Hand[1]) == 0 {
		t.Fatalf("expected opponent opening hand, got 0")
	}
	for i, c := range st.Hand[1] {
		if c.Code != 0 {
			t.Fatalf("opponent hand[%d] leaked card code %d!", i, c.Code)
		}
	}
	for i, c := range st.Extra[1] {
		if c.Pos&PosFaceUp == 0 && c.Code != 0 {
			t.Fatalf("opponent face-down Extra[%d] leaked card code %d!", i, c.Code)
		}
	}
	snap := ComputeDeckTracker(st, deck.Main, db)
	if len(snap.OpponentCards) != 0 {
		t.Fatalf("Turn 1 Opp Seen should be empty, leaked %+v", snap.OpponentCards)
	}
}

func TestNativeOCGCoreChainedEffectActivation(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	db, err := data.LoadCardDB(root)
	if err != nil || db == nil {
		t.Skipf("card DB unavailable at %s: %v", root, err)
	}
	// Construct a deterministic mini-scenario:
	// Player 0 has Ash Blossom (14558127) in hand; Opponent activates Pot of Desires / Reinforcement of the Army (32807846) on Turn 1.
	// Using a 40-card deck of Mystical Space Typhoon (5318639) + Upstart Goblin (70368879) + Ash Blossom (14558127):
	// Player 0 goes first, activates Upstart Goblin (CL1), and chains Mystical Space Typhoon / Ash Blossom (CL2)!
	if db.Cards[70368879] == nil || db.Cards[14558127] == nil {
		t.Skip("Upstart Goblin or Ash Blossom missing from card DB")
	}
	mainP0 := make([]uint32, 40)
	mainP0[0] = 70368879 // Upstart Goblin (Normal Spell: draw 1)
	mainP0[1] = 14558127 // Ash Blossom & Joyous Spring (chains to Upstart Goblin!)
	for i := 2; i < 40; i++ {
		mainP0[i] = 89631139 // Blue-Eyes White Dragon filler
	}
	deckP0 := &data.Deck{Name: "ChainTest", Main: mainP0}
	deckP1 := &data.Deck{Name: "DummyOpp", Main: append([]uint32(nil), mainP0[2:]...)}
	for len(deckP1.Main) < 40 {
		deckP1.Main = append(deckP1.Main, 89631139)
	}

	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		PlayerDeck:      deckP0,
		BotDeck:         deckP1,
		BotEngine:       "builtin",
		GoFirstMode:     "first",
		NoShuffle:       true,
		DisableAutoSave: true,
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions failed: %v", err)
	}
	defer sess.Close()
	// Default ChainModeAuto must STILL prompt when chaining to an active Chain Link (speCount > 0)!
	sess.SetChainMode(ChainModeAuto)

	st := sess.State
	if st.ActivePrompt.Kind != PromptIdleCmd {
		t.Fatalf("expected PromptIdleCmd on Turn 1, got %v", st.ActivePrompt.Kind)
	}
	// Activate Upstart Goblin (Category 5 = Activate)
	actIdx := -1
	for _, a := range st.ActivePrompt.Actions {
		if a.Category == 5 && a.Code == 70368879 {
			actIdx = a.Index
			break
		}
	}
	if actIdx < 0 {
		t.Fatalf("expected Upstart Goblin activate action, got %+v", st.ActivePrompt.Actions)
	}
	sess.SendInt(int32((actIdx << 16) | 5))
	if st.ActivePrompt.Kind == PromptSelectPlace {
		sess.SendPlaceSelection(0, LocSZone, 0)
	}

	// Now ocgcore MUST prompt Player 0 with PromptSelectChain to chain Ash Blossom to Upstart Goblin!
	if st.ActivePrompt.Kind != PromptSelectChain {
		t.Fatalf("expected PromptSelectChain for Ash Blossom, got %v (chain=%+v)", st.ActivePrompt.Kind, st.ChainStack)
	}
	ashIdx := -1
	for _, c := range st.ActivePrompt.Cards {
		if c.Code == 14558127 {
			ashIdx = c.Index
			break
		}
	}
	if ashIdx < 0 {
		t.Fatalf("expected Ash Blossom in PromptSelectChain cards, got %+v", st.ActivePrompt.Cards)
	}

	// Activate CL2 Ash Blossom!
	sess.SendInt(int32(ashIdx))

	// Verify Ash Blossom actually resolved as CL2 (sent to GY and negated Upstart Goblin!).
	foundAshInGY := false
	for _, gc := range st.Grave[0] {
		if gc.Code == 14558127 {
			foundAshInGY = true
			break
		}
	}
	if !foundAshInGY {
		t.Fatalf("expected Ash Blossom to be chained & sent to GY, GY=%+v, prompt=%v", st.Grave[0], st.ActivePrompt.Kind)
	}
	// Upstart Goblin was negated by Ash Blossom, so Opponent LP stays 8000 (not 9000)!
	if st.LP[1] != 8000 {
		t.Fatalf("expected Upstart Goblin negated by CL2 Ash Blossom (Opp LP=8000), got Opp LP=%d", st.LP[1])
	}
}
