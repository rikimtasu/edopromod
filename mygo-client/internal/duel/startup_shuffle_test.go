//go:build windows

package duel

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
)

func TestNativeDiceAndSoloReplayShuffle(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skip("native test runtime unavailable")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("dice", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "rolls.lua")
		const script = `Debug.ReloadFieldBegin(DUEL_MODE_MR5)
Debug.SetPlayerInfo(0,8000,0,0)
Debug.SetPlayerInfo(1,8000,0,0)
Debug.ReloadFieldEnd()
local e=Effect.GlobalEffect()
e:SetType(EFFECT_TYPE_FIELD+EFFECT_TYPE_CONTINUOUS)
e:SetCode(EVENT_PREDRAW)
e:SetOperation(function(e)
 e:Reset()
 for i=1,32 do Duel.TossDice(0,5,1) end
 Duel.Win(0,0)
end)
Duel.RegisterEffect(e,0)`
		if err := os.WriteFile(path, []byte(script), 0600); err != nil {
			t.Fatal(err)
		}
		s, err := StartPuzzle(root, db, "Player", data.PuzzleEntry{Path: path}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var faces [6]int
		var rolls [2]int
		for _, p := range s.Recorded {
			if p.Type != MsgTossDice {
				continue
			}
			if len(p.Data) < 2 || p.Data[0] > 1 || int(p.Data[1]) != len(p.Data)-2 {
				t.Fatalf("dice packet %x", p.Data)
			}
			for _, face := range p.Data[2:] {
				if face < 1 || face > 6 {
					t.Fatalf("die %d", face)
				}
				faces[face-1]++
				rolls[p.Data[0]]++
			}
		}
		t.Logf("faces 1–6: %v", faces)
		if rolls != [2]int{160, 32} {
			t.Fatalf("rolls %v, log %v", rolls, s.State.Log)
		}
		if len(s.State.PairedDiceResults) != 5 || len(s.State.LastDiceResults) != 1 || s.State.LastDicePlayer != 1 {
			t.Fatalf("paired roll lost: %v / %v", s.State.PairedDiceResults, s.State.LastDiceResults)
		}
		for _, count := range faces {
			if count == 0 {
				t.Fatal("missing die face")
			}
		}
	})
	t.Run("opening", func(t *testing.T) {
		deck, err := data.LoadDeck(filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk"))
		if err != nil {
			t.Skip(err)
		}
		s, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{Core: CoreEDOPro, PlayerDeck: deck, BotDeck: deck, BotEngine: "builtin", GoFirstMode: "second", DualControl: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		s.AutoSaveReplay = false
		defer s.Close()
		path := filepath.Join(t.TempDir(), "duel.yrpX")
		if err := saveYRPX(path, "A", "B", s.Recorded, s.openingShuffle); err != nil {
			t.Fatal(err)
		}
		if err := CheckOpeningShuffle(path); err != nil {
			t.Fatal(err)
		}
		for _, p := range s.Recorded {
			if p.Type == MsgDraw {
				binary.LittleEndian.PutUint32(p.Data[5:], 0)
				break
			}
		}
		if err := saveYRPX(path, "A", "B", s.Recorded, s.openingShuffle); err != nil {
			t.Fatal(err)
		}
		if CheckOpeningShuffle(path) == nil {
			t.Fatal("accepted changed opening hand")
		}
	})
}

func TestSoloAutoBuildWithInstalledBot(t *testing.T) {
	arch := os.Getenv("EDOPROMOD_TEST_AUTOBUILD")
	if arch == "" {
		t.Skip("set EDOPROMOD_TEST_AUTOBUILD to a bot archetype")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	meta, _, ok := data.LoadInstalledBotVersion(root)
	if !ok {
		t.Fatal("bot sidecars unavailable")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	deck, err := data.LoadDeck(filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := StartLocalSoloWithOptions(root, db, deckopt.NewRunner(root), SoloOptions{Title: "Auto-build test", PlayerName: "Tester", PlayerDeck: deck, BotArchetype: arch, BotEngine: "edopbot", Format: "ocg", GoFirstMode: "first", StartLP: 8000, DisableAutoSave: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.botBridge == nil || s.botBridge.BotDeck == nil || len(s.botBridge.BotDeck.Main) == 0 || reflect.DeepEqual(s.botBridge.BotDeck.Main, deck.Main) {
		t.Fatal("EDOPBot did not deliver a distinct opponent deck")
	}
	if len(s.State.Hand[0]) < 5 {
		t.Fatal("missing opening hand")
	}
	t.Logf("EDOPBot %s built %s: %d main, %d extra; player hand %d", meta.Version, arch, len(s.botBridge.BotDeck.Main), len(s.botBridge.BotDeck.Extra), len(s.State.Hand[0]))
}

func TestShuffleDeckMainRandomizesWithoutMutatingSource(t *testing.T) {
	orig := &data.Deck{Name: "Test40"}
	for i := uint32(1); i <= 40; i++ {
		orig.Main = append(orig.Main, 1000+i)
	}
	snap := append([]uint32(nil), orig.Main...)

	seen := map[string]bool{}
	for k := 0; k < 6; k++ {
		shuf := ShuffleDeckMain(orig)
		if !reflect.DeepEqual(orig.Main, snap) {
			t.Fatalf("ShuffleDeckMain mutated caller's deck")
		}
		if len(shuf.Main) != len(orig.Main) {
			t.Fatalf("expected %d cards, got %d", len(orig.Main), len(shuf.Main))
		}
		// Record top-5 opening hand signature
		key := ""
		for i := 0; i < 5; i++ {
			key += string(rune(shuf.Main[i]))
		}
		seen[key] = true
	}
	if len(seen) < 4 {
		t.Fatalf("expected randomized opening hands across 6 shuffles, got only %d distinct", len(seen))
	}
}

func TestOpeningHandRandomizationAndInstantStart(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skip("build/gframe/ocgcore64.dll not present in environment")
	}
	deckPath := filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk")
	deck, err := data.LoadDeck(deckPath)
	if err != nil || deck == nil || len(deck.Main) < 40 {
		t.Skip("starter deck not present")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatalf("LoadCardDB: %v", err)
	}

	if !HasYGOProCore(root) {
		t.Skip("Fluorohydride test profile unavailable")
	}
	if _, err := LoadYGOProCore(root); err != nil {
		t.Fatal(err)
	}

	// 1. Verify NoShuffle preserves exact top-5 deck order.
	sFixed, err := StartHandTestWithOptions(root, db, "Player", deck, 8000, 5, "MR5", true, nil)
	if err != nil {
		t.Fatalf("StartHandTestWithOptions(noShuffle=true): %v", err)
	}
	if sFixed.CoreKind != CoreYGOPro || !sFixed.State.CompatMode {
		sFixed.Close()
		t.Fatal("Test Hand did not launch on the default Fluorohydride core")
	}
	fixedHand := make([]uint32, len(sFixed.State.Hand[0]))
	for i, c := range sFixed.State.Hand[0] {
		fixedHand[i] = c.Code
	}
	sFixed.Close()
	if len(fixedHand) != 5 {
		t.Fatalf("expected 5 cards in opening hand, got %d", len(fixedHand))
	}

	// 2. Verify shuffled hand tests do NOT repeat the exact same opening hand every time.
	distinctHands := 0
	var prev []uint32
	for run := 0; run < 6; run++ {
		s, err := StartHandTestWithOptions(root, db, "Player", deck, 8000, 5, "MR5", false, nil)
		if err != nil {
			t.Fatalf("StartHandTestWithOptions run %d: %v", run, err)
		}
		hand := make([]uint32, len(s.State.Hand[0]))
		for i, c := range s.State.Hand[0] {
			hand[i] = c.Code
		}
		s.Close()
		if !reflect.DeepEqual(hand, fixedHand) {
			distinctHands++
		}
		if prev != nil && !reflect.DeepEqual(hand, prev) {
			distinctHands++
		}
		prev = hand
	}
	if distinctHands == 0 {
		t.Fatalf("opening hand was identical across all 6 shuffled runs: %v", fixedHand)
	}

	// Measure opening setup independently of EDOPBot thinking time. A random
	// hand trap can require the sidecar to act before the first idle prompt.
	t0 := time.Now()
	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:                "Speed Check",
		OpponentStartingHand: deck.Main[:5],
		DisableAutoSave:      true,
		PlayerName:           "Player",
		PlayerDeck:           deck,
		BotDeckPath:          deckPath,
		Format:               "ocg",
		StartLP:              8000,
		GoFirstMode:          "first",
		BotEngine:            "edopbot",
		BotThinkMs:           400,
		AsyncPump:            true,
	}, nil)
	elapsed := time.Since(t0)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	defer sess.Close()
	t.Logf("Instant-Start Solo Duel (with async EDOPBot): %v (hand=%d, actions=%d)",
		elapsed, len(sess.State.Hand[0]), len(sess.State.ActivePrompt.Actions))
	if elapsed > 200*time.Millisecond {
		t.Fatalf("expected instant solo duel startup < 200ms, took %v", elapsed)
	}
	if len(sess.State.Hand[0]) < 5 {
		t.Fatalf("expected opening hand dealt immediately, got %d", len(sess.State.Hand[0]))
	}
}
