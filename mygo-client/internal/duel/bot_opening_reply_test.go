package duel

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestPublicReplyTimingFollowsSeat(t *testing.T) {
	for _, local := range []int{0, 1} {
		st, _ := tacticalDuel()
		st.LocalPlayer = local
		st.TurnPlayer = st.mapPlayer(0)
		activate := func(id uint32, player byte) {
			st.ApplyMessage(MsgChaining, buildV11Chaining(id, player, byte(LocHand), 0, 0, player, byte(LocHand), 0, 0, 1), false)
		}
		activate(70368879, 0)
		if st.SoloResponseHistory() != (SoloResponses{}) {
			t.Fatal("inferred an unplayed response")
		}
		activate(CardAshBlossom, 1)
		opp := st.mapPlayer(1)
		first := st.SoloResponseHistory()
		if first.last[opp] != (openingReply{card: CardAshBlossom}) || first.last[1-opp].card != 0 {
			t.Fatalf("wrong seat or timing: %+v", first)
		}
		st.ApplyMessage(MsgChainEnd, nil, false)
		activate(111, 0)
		activate(CardEffectVeiler, 1)
		if st.SoloResponseHistory().last[opp] != (openingReply{card: CardEffectVeiler, late: true}) || first.last[opp].late {
			t.Fatal("lost timing or mutated earlier snapshot")
		}
		st.ApplyMessage(MsgChainEnd, nil, false)
		st.Turn = 3
		activate(222, 0)
		activate(CardImpermanence, 1)
		if st.SoloResponseHistory().last[opp].card != CardEffectVeiler {
			t.Fatal("used midgame response for opening")
		}
	}
}

func TestOpeningReplyOnlyUsesLegalWindow(t *testing.T) {
	st, _ := tacticalDuel()
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Player: 1, Cancelable: true}
	st.ChainStack = []ChainLink{{Con: 0, Loc: LocMZone, Code: 42}}
	r := openingReply{card: CardImpermanence, late: true}
	st.botReads.turn[0].activations = 2
	if r.canRespond(st) {
		t.Fatal("no live source")
	}
	st.MZone[0][0] = &FieldCard{Code: 42, Pos: PosFaceUpAttack}
	if !r.canRespond(st) {
		t.Fatal("ignored live source")
	}
	st.botReads.turn[0].activations = 1
	if r.canRespond(st) {
		t.Fatal("ignored previous late response")
	}
	r.late = false
	st.ActivePrompt.Forced = true
	if r.canRespond(st) {
		t.Fatal("forced window")
	}
}

func TestOpeningRevealWait(t *testing.T) {
	st, _ := tacticalDuel()
	st.ActivePrompt = Prompt{}
	st.CompatMode = true
	engine := &mockDuelEngine{compat: true, statuses: []int{OCG_DUEL_STATUS_AWAITING}, batches: [][]RawPacket{{{Type: MsgHint, Data: []byte{8, 0, 53, 7, 131, 2}}}}}
	if p, ok := nextComboPrompt(t.Context(), st, engine); !ok || p != "\x00" {
		t.Fatal("mistook a display-only hint for a failed duel")
	}
	options := comboChoices(st, 0, nil)
	if len(options) != 1 || !slices.Equal(options[0].response, comboInt(0)) {
		t.Fatal("missing zero acknowledgment")
	}
}

func TestOpeningRecoveryPriorMatchesDeckAndWindow(t *testing.T) {
	root := t.TempDir()
	t.Setenv("EDOPROMOD_COMBO_CACHE_DIR", root)
	d := &data.Deck{Main: []uint32{1, 2}}
	sig := DeckComboSignature(d)
	line := recoveryLine{Prefix: []string{"start"}, Responses: []publicResponse{{After: 1, Code: CardAshBlossom}}, Actions: []string{"recover"}}
	comboLearnerMu.Lock()
	cache := loadLearnedComboCacheLocked(root)
	cache.Decks[sig] = LearnedDeckCombos{Recoveries: []recoveryLine{line}}
	comboLearnerMu.Unlock()
	t.Cleanup(func() { comboLearnerMu.Lock(); delete(comboCachesByDir, root); comboLearnerMu.Unlock() })
	if len(cachedOpeningRecoveries(root, &data.Deck{Main: []uint32{1, 3}})) != 0 {
		t.Fatal("used a different deck's recovery")
	}
	trial := openingTrial{reply: openingReply{card: CardAshBlossom}, recoveries: cachedOpeningRecoveries(root, d)}
	prefix := []comboChoice{{idleKey: "start"}}
	if !slices.Equal(trial.prior(prefix), line.Actions) {
		t.Fatal("missed matching continuation")
	}
	trial.reply.card = CardEffectVeiler
	if trial.prior(prefix) != nil {
		t.Fatal("used a continuation for the wrong response")
	}
}

func nativeOpeningDB(t *testing.T) (string, *data.CardDB) {
	t.Helper()
	root := os.Getenv("EDOPROMOD_OPENING_ROOT")
	if root == "" {
		root, _ = filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	}
	if !HasYGOProCore(root) {
		t.Skip("requires local core")
	}
	db, err := data.LoadCardDBWithProfile(root, "en", CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}
	return root, db
}

func TestNativeMulcharmyOpening(t *testing.T) {
	root, db := nativeOpeningDB(t)
	// Ryzeal Hybrid, deal 8003113: no way to establish a Ryzeal Xyz.
	d, dummy := &data.Deck{}, &data.Deck{Extra: []uint32{ryzealDetonator}}
	for range 40 {
		d.Main = append(d.Main, 89631139)
		dummy.Main = append(dummy.Main, 89631139)
	}
	copy(d.Main, []uint32{ryzealPlasmaHole, cardMulcharmyPurulia, cardMulcharmyMeowls, CardAshBlossom, CardMulcharmyFuwa})
	init := handTestSnapshot{db: db, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startLP: 8000, startHand: 5, deal0: d, deal1: dummy}
	if keys, _ := compareOpenings(root, init, openingReply{}, time.Now().Add(time.Second)); len(keys) != 0 {
		t.Fatalf("planned an unsupported Trap as an interruption: %v", keys)
	}
	for _, review := range []bool{false, true} {
		st, engine, err := init.start(root, false, false)
		if err != nil {
			t.Fatal(err)
		}
		defer engine.Close()
		coach := botTactics{style: "Combo", level: 400}
		var offered, reached, tried bool
		for range 64 {
			if _, ok := nextComboPrompt(t.Context(), st, engine); !ok {
				t.Fatal("interrupted opening")
			}
			p := st.ActivePrompt
			if st.Turn == 2 && p.Player == 1 && p.Kind == PromptIdleCmd {
				reached = true
				break
			}
			resp := computePassDummyResponse(st)
			if st.Turn == 2 && p.Player == 0 && p.Kind == PromptSelectChain && !offered {
				for _, c := range p.Cards {
					if c.effectiveCode() == cardMulcharmyMeowls {
						offered = true
						resp = coach.decide(st, comboInt(c.Index), true)
					}
				}
			}
			if !tried && p.Kind == PromptIdleCmd && p.Player == 0 {
				engine.SyncFromCore(st)
				for _, a := range p.Actions {
					if a.Code == ryzealPlasmaHole && a.Category == 4 {
						tried = true
						resp = comboInt(int(idleWire(a)))
					}
				}
				if review {
					if !bytes.Equal(coach.decide(st, comboInt(7), true), comboInt(7)) {
						t.Fatal("forced a set on a pass")
					}
					resp = coach.decide(st, resp, true)
				}
			}
			sendComboChoice(st, engine, comboChoice{response: resp})
		}
		activated := st.botReads.turn[0].activated[CardMulcharmyFuwa]
		if !tried || !reached || offered != review || activated != review {
			t.Fatalf("review=%v: set offered=%v reached opponent main phase=%v Mulcharmy offered=%v Fuwalos activated=%v", review, tried, reached, offered, activated)
		}
	}
}

func TestNativeOpeningReply(t *testing.T) {
	root, db := nativeOpeningDB(t)
	t.Setenv("EDOPROMOD_COMBO_CACHE_DIR", t.TempDir())
	d, dummy := &data.Deck{Extra: []uint32{24842059}}, &data.Deck{}
	for range 40 {
		d.Main = append(d.Main, 89631139)
		dummy.Main = append(dummy.Main, 89631139)
	}
	// Either spell can draw before Donyoribo makes Linguriboh. Upstart
	// going first leaves Pot of Greed's two draws available through Ash.
	copy(d.Main, []uint32{55144522, 70368879})
	for i := 5; i < len(d.Main); i++ {
		d.Main[i] = 14146794
	}
	init := handTestSnapshot{db: db, coreKind: CoreYGOPro, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startHand: 5, startLP: 8000, deal0: d, deal1: dummy}
	for _, late := range []bool{false, true} {
		keys, check := compareOpenings(root, init, openingReply{card: CardAshBlossom, late: late}, time.Now().Add(2*time.Second))
		t.Logf("late=%v route=%v check=%+v", late, keys, check)
		if len(keys) == 0 || check.Completed != 2 || check.Fired < 1 || check.Runs > 10 || check.Late != late {
			t.Fatal("missing paired interruption")
		}
		want := uint32(70368879)
		if late {
			want = 55144522
		}
		if keys[0] != canonicalIdleActionKey(ActionOption{Category: 5, Loc: LocHand, Code: want}) || check.Changed == late {
			t.Fatal("opening did not adapt to the timing of Ash")
		}
	}
	if dummy.Main[0] != 89631139 || d.Main[0] != 55144522 {
		t.Fatal("modified the original deal")
	}
	if keys, check := compareOpenings(root, init, openingReply{}, time.Now().Add(-time.Second)); len(keys) > 0 || check.Runs != 0 {
		t.Fatal("expired search ran")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	trial := openingTrial{reply: openingReply{card: CardAshBlossom}}
	if _, ok := trial.replay(ctx, root, init, ComboLine{}); ok {
		t.Fatal("accepted cancelled trial")
	}
	// The engine sends its initial draw and turn events before this call returns.
	// They must clear per-turn activations without clearing the prior game's timing.
	var prior SoloResponses
	prior.last[1] = openingReply{card: CardEffectVeiler, late: true}
	game, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		PlayerDeck: d, BotDeck: dummy, Core: CoreYGOPro, BotEngine: "builtin",
		NoShuffle: true, GoFirstMode: "first", DisableAutoSave: true, PreviousResponses: prior,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer game.Close()
	if game.State.Turn != 1 || game.State.SoloResponseHistory() != prior {
		t.Fatal("lost the previous game's response during Solo startup")
	}
}

func TestNativeRyzealOpening(t *testing.T) {
	root, db := nativeOpeningDB(t)
	d, dummy := &data.Deck{Extra: []uint32{alembertian, ryzealDetonator}}, &data.Deck{}
	for range 40 {
		d.Main = append(d.Main, 89631139)
		dummy.Main = append(dummy.Main, 89631139)
	}
	d.Main[0], d.Main[10], d.Main[11] = iceRyzeal, extRyzeal, swordRyzeal
	init := handTestSnapshot{db: db, coreKind: CoreYGOPro, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startHand: 5, startLP: 8000, deal0: d, deal1: dummy}
	st, engine, err := init.start(root, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	var normal, sword bool
	for range 64 {
		if _, ok := nextComboPrompt(t.Context(), st, engine); !ok {
			t.Fatal("interrupted native line")
		}
		p := st.ActivePrompt
		if p.Kind == PromptIdleCmd {
			engine.SyncFromCore(st)
			for _, fc := range st.MZone[0] {
				if fc != nil && fc.Code == ryzealDetonator {
					if !normal || !sword || !slices.Contains(fc.Overlays, iceRyzeal) || !slices.Contains(fc.Overlays, swordRyzeal) || !comboDisruption(st, fc) || !slices.Contains(knownOpeningHand(st, 0), extRyzeal) {
						t.Fatalf("incorrect board: %+v", fc)
					}
					t.Logf("Ice normal summon -> Sword from Deck -> Detonator with %d materials, Ext in hand", len(fc.Overlays))
					return
				}
			}
		}
		opts := rankedComboChoices(st, 0, nil, true)
		if len(opts) == 0 {
			t.Fatalf("ran out of offers: %v", st.Log)
		}
		choice := opts[0]
		if choice.step.Kind == "summon" && choice.step.CardCode == iceRyzeal {
			normal = true
		}
		if choice.step.Kind == "select" && choice.step.CardCode == swordRyzeal {
			sword = true
		}
		sendComboChoice(st, engine, choice)
	}
	t.Fatal("failed to produce a loaded Detonator")
}

// The timing distribution is machine-dependent. Check invariants in addition
// to reporting coverage so the bench remains useful on slower PCs.
func TestOpeningReplyCoverage(t *testing.T) {
	root := os.Getenv("EDOPROMOD_OPENING_ROOT")
	if root == "" {
		t.Skip("set EDOPROMOD_OPENING_ROOT to a full extracted runtime")
	}
	db, err := data.LoadCardDBWithProfile(root, "en", CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}
	var deals, routes, attempts, pairs, interrupted, changes, totalRuns int
	for _, glob := range []string{"deck/*.ydk", "deck/rivals/*.ydk"} {
		paths, err := filepath.Glob(filepath.Join(root, glob))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			d, err := data.LoadDeck(path)
			if err != nil {
				t.Fatal(err)
			}
			var planned, paired, fired, changed, attempted, runs int
			for i := range 12 {
				st := NewDuelState(db, "", "A", "B", 8000)
				st.Turn, st.Phase = 1, PhaseMain1
				st.Hand[0] = make([]*FieldCard, 5)
				st.ActivePrompt = Prompt{Kind: PromptIdleCmd, Player: 0}
				s := Session{Mode: "solo", State: st, dealtPlayer: benchDeal(d, uint64(8003110+i), 0), dealtStartHand: 5, botTactics: botTactics{style: "Combo", level: 400}}
				init := s.boardOpeningLocked()
				if init == nil {
					t.Fatal("missing opening")
				}
				if deals == 0 {
					WarmOCGCore(root)
				}
				deals++
				keys, check := compareOpenings(root, *init, openingReply{}, time.Now().Add(80*time.Millisecond))
				if check.Runs > 10 || check.Fired > check.Completed || check.Completed > 2 || (check.Changed && (len(keys) == 0 || check.Completed != 2)) {
					t.Fatalf("%s deal %d: %+v", d.Name, i, check)
				}
				runs += check.Runs
				if len(keys) > 0 {
					planned++
				}
				if check.Trap != 0 {
					attempted++
				}
				if check.Completed == 2 {
					paired++
					if check.Fired > 0 {
						fired++
					}
				}
				if check.Changed {
					changed++
				}
			}
			t.Logf("%s: 12 deals runs=%d routes=%d attempts=%d pairs=%d interrupted_pairs=%d changes=%d", d.Name, runs, planned, attempted, paired, fired, changed)
			totalRuns += runs
			routes += planned
			attempts += attempted
			pairs += paired
			interrupted += fired
			changes += changed
		}
	}
	if deals == 0 {
		t.Fatal("no test decks found")
	}
	t.Logf("Total: %d deals runs=%d routes=%d attempts=%d pairs=%d interrupted_pairs=%d changes=%d", deals, totalRuns, routes, attempts, pairs, interrupted, changes)
}
