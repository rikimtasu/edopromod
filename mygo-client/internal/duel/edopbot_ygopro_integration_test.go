package duel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

type edopBotYGOProScenario struct {
	name     string
	opts     func(deckPath string, deck *data.Deck) SoloOptions
	timeout  time.Duration
	maxSteps int
}

func writeTempRetroDeck(t *testing.T) (string, *data.Deck) {
	t.Helper()
	// Simple 40-card GOAT/Edison-era beatdown list (level 4 or lower + classic staples).
	main := []uint32{
		97590747, 97590747, 97590747, // La Jinn
		69140098, 69140098, 69140098, // Gemini Elf
		88240808, 88240808, 88240808, // Kycoo
		71413901, 71413901, 71413901, // Breaker
		31553716, 31553716, 31553716, // Spear Dragon
		88472456, 88472456, 88472456, // Zombyra
		55144522, 55144522, 55144522, // Pot of Greed
		79571449, 79571449, 79571449, // Graceful Charity
		5318639, 5318639, 5318639, // MST
		19613556, 19613556, 19613556, // Heavy Storm
		14087893, 14087893, 14087893, // Book of Moon
		71044499, 71044499, 71044499, // Nobleman of Crossout
		44095762, 53582587, 97077563, 83555666, // Mirror Force, Torrential Tribute, Call, Ring
	}
	if len(main) != 40 {
		t.Fatalf("retro deck has %d main cards", len(main))
	}
	var sb strings.Builder
	sb.WriteString("#created by test\n#main\n")
	for _, code := range main {
		fmt.Fprintf(&sb, "%d\n", code)
	}
	sb.WriteString("!side\n")
	path := filepath.Join(t.TempDir(), "retro-goat.ydk")
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	deck, err := data.LoadDeck(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(deck.Main) != 40 {
		t.Fatalf("loaded retro deck has %d main cards", len(deck.Main))
	}
	return path, deck
}

func TestEDOPBotFluorohydrideIntegration(t *testing.T) {
	if os.Getenv("EDOPROMOD_TEST_EDOPBOT_YGOPRO") != "1" {
		t.Skip("set EDOPROMOD_TEST_EDOPBOT_YGOPRO=1")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	deckPath := filepath.Join(data.DeckDir(root), "Blue Eye.ydk")
	deck, err := data.LoadDeck(deckPath)
	if err != nil {
		t.Fatal(err)
	}
	retroPath, retroDeck := writeTempRetroDeck(t)
	if !HasYGOProCore(root) {
		t.Fatal("missing Fluorohydride core")
	}
	if _, err := LoadYGOProCore(root); err != nil {
		t.Fatal(err)
	}

	base := func(deckPath string, deck *data.Deck) SoloOptions {
		return SoloOptions{
			Title:           "EDOPBot on Fluorohydride",
			PlayerName:      "Tester",
			PlayerDeck:      deck.Clone(),
			BotDeck:         deck.Clone(),
			BotDeckPath:     deckPath,
			Core:            CoreYGOPro,
			BotEngine:       "edopbot",
			Format:          "ocg",
			GoFirstMode:     "first",
			StartLP:         8000,
			BotThinkMs:      100,
			DisableAutoSave: true,
		}
	}
	scenarios := []edopBotYGOProScenario{
		{name: "ocg_deck_first", opts: func(p string, d *data.Deck) SoloOptions {
			return base(p, d)
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "ocg_deck_second", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.GoFirstMode = "second"
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "async_first", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.AsyncPump = true
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "rps_first", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.GoFirstMode = "rps"
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "autobuild_blue_eyes", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.BotDeck = nil
			o.BotDeckPath = ""
			o.BotArchetype = "Blue-Eyes"
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "tower_floor1", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.BotDeck = nil
			o.BotDeckPath = ""
			o.BotArchetype = "Blue-Eyes"
			o.CasualAI = true
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "tower_maliss", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.BotDeck = nil
			o.BotDeckPath = ""
			o.BotArchetype = "Maliss"
			o.BotThinkMs = 200
			return o
		}, timeout: 120 * time.Second, maxSteps: 600},
		{name: "cpu_vs_cpu", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(p, d)
			o.CPUvsCPU = true
			o.AsyncPump = true
			return o
		}, timeout: 45 * time.Second, maxSteps: 0},
		{name: "goat_retro", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(retroPath, retroDeck)
			o.Format = "goat"
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
		{name: "edison_retro", opts: func(p string, d *data.Deck) SoloOptions {
			o := base(retroPath, retroDeck)
			o.Format = "edison"
			return o
		}, timeout: 100 * time.Second, maxSteps: 600},
	}

	filter := os.Getenv("EDOPROMOD_TEST_EDOPBOT_SCENARIO")
	for _, sc := range scenarios {
		if filter != "" && filter != sc.name {
			continue
		}
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			t.Logf("running Fluorohydride integration scenario %s", sc.name)
			opts := sc.opts(deckPath, deck)
			s, err := StartLocalSoloWithOptions(root, db, nil, opts, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()

			steps := 0
			deadline := time.Now().Add(sc.timeout)
			for {
				s.mu.Lock()
				winner := s.State.Winner
				prompt := s.State.ActivePrompt
				local := s.State.LocalPlayer
				pumping := s.pumping
				s.mu.Unlock()
				if winner >= 0 {
					break
				}
				if time.Now().After(deadline) {
					break
				}
				if opts.CPUvsCPU || prompt.Kind == PromptNone || pumping || prompt.Player != local {
					time.Sleep(5 * time.Millisecond)
					continue
				}
				if steps >= sc.maxSteps {
					break
				}
				steps++
				s.mu.Lock()
				resp := computeBotResponse(s.State, 0)
				s.mu.Unlock()
				s.SendBytes(resp)
				time.Sleep(2 * time.Millisecond)
			}

			s.mu.Lock()
			winner := s.State.Winner
			turn := s.State.Turn
			lp := s.State.LP
			compat := s.State.CompatMode
			core := s.CoreKind
			retries := 0
			for _, pkt := range s.Recorded {
				if pkt.Type == MsgRetry {
					retries++
				}
			}
			botBridge := s.botBridge
			pBridge := s.playerBotBridge
			botAlive := botBridge != nil && !botBridge.IsClosed()
			pAlive := pBridge != nil && !pBridge.IsClosed()
			var botResp, pResp uint64
			if botBridge != nil {
				botResp = botBridge.ResponseCount()
			}
			if pBridge != nil {
				pResp = pBridge.ResponseCount()
			}
			var botDeckMain, botDeckExtra, pDeckMain int
			if botBridge != nil && botBridge.BotDeck != nil {
				botDeckMain, botDeckExtra = len(botBridge.BotDeck.Main), len(botBridge.BotDeck.Extra)
			}
			if pBridge != nil && pBridge.BotDeck != nil {
				pDeckMain = len(pBridge.BotDeck.Main)
			}
			pending := s.botPending
			s.mu.Unlock()

			t.Logf("steps=%d turn=%d winner=%d lp=%v retries=%d core=%s compat=%v botAlive=%v botResp=%d botDeck=%d/%d pAlive=%v pResp=%d pDeck=%d pending=%v",
				steps, turn, winner, lp, retries, core, compat, botAlive, botResp, botDeckMain, botDeckExtra, pAlive, pResp, pDeckMain, pending)

			if s.CoreKind != CoreYGOPro || !compat {
				t.Fatalf("duel did not run on Fluorohydride compat core: core=%s compat=%v", core, compat)
			}
			if !botAlive {
				t.Fatalf("edopbot P2 bridge not alive at end (pending=%v)", pending)
			}
			if botResp == 0 {
				t.Fatalf("edopbot P2 sidecar sent no responses")
			}
			if botDeckMain < 40 {
				t.Fatalf("edopbot P2 missing delivered deck: %d main / %d extra", botDeckMain, botDeckExtra)
			}
			if opts.CPUvsCPU && (!pAlive || pDeckMain < 40 || pResp == 0) {
				t.Fatalf("edopbot P1 bridge not alive/deck missing: alive=%v deck=%d resp=%d", pAlive, pDeckMain, pResp)
			}
			if retries > 0 {
				t.Fatalf("ocgcore emitted MsgRetry %d times", retries)
			}
			if turn < 2 && winner < 0 {
				t.Fatalf("duel stalled early: turn=%d winner=%d steps=%d", turn, winner, steps)
			}
			if winner < 0 {
				t.Fatalf("duel did not finish within %v (steps=%d turn=%d)", sc.timeout, steps, turn)
			}
		})
	}
}
