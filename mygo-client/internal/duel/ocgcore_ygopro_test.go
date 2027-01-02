//go:build windows

package duel

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"edopromod/mygo-client/internal/data"
)

func TestNativeYGOProReadResultsSurviveNextCall(t *testing.T) {
	root, db := nativeOpeningDB(t)
	d := &data.Deck{}
	for range 40 {
		d.Main = append(d.Main, 89631139)
	}
	init := handTestSnapshot{db: db, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startHand: 5, startLP: 8000, deal0: d, deal1: d}
	_, engine, err := init.start(root, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	for range 32 {
		engine.Process()
		for _, packet := range engine.PopMessages() {
			if packet.Type != MsgDraw {
				continue
			}
			draw := bytes.Clone(packet.Data)
			hand := engine.QueryLocationRaw(0, LocHand, 0)
			saved := bytes.Clone(hand)
			deck := engine.QueryLocationRaw(0, LocDeck, 0)
			if len(draw) == 0 || len(hand) == 0 || len(deck) <= len(hand) {
				t.Fatal("missing opening draw or field data")
			}
			if !bytes.Equal(draw, packet.Data) || !bytes.Equal(saved, hand) {
				t.Fatal("field query overwrote an earlier native result")
			}
			return
		}
	}
	t.Fatal("no draw message")
}

func TestSplitYGOProSelectSumKeepsAllMaterials(t *testing.T) {
	// Mode, player, target, min, max, one mandatory and two optional materials.
	body := []byte{0, 1, 8, 0, 0, 0, 1, 3, 1}
	material := []byte{1, 0, 0, 0, 1, byte(LocMZone), 0, 4, 0, 0, 0}
	body = append(body, material...)
	body = append(body, 2)
	body = append(body, material...)
	body = append(body, material...)
	buf := append([]byte{MsgSelectSum}, body...)
	pkts := splitYGOProMessages(append(buf, MsgNewTurn, 0))
	if len(pkts) != 2 || pkts[0].Type != MsgSelectSum || len(pkts[0].Data) != len(body) || pkts[1].Type != MsgNewTurn {
		t.Fatalf("expected %d-byte selection followed by new turn, got %+v", len(body), pkts)
	}
}

func TestYGOCardDataABILayout(t *testing.T) {
	// Fluorohydride/ygopro-core card_data.h:
	// code(4) + alias(4) + setcode[16](32) + 10*u32/i32(40) = 80 bytes.
	if got := unsafe.Sizeof(ygoCardData{}); got != 80 {
		t.Fatalf("sizeof(ygoCardData) = %d, want 80", got)
	}
}

func TestTranslateYGOProProcessStatus(t *testing.T) {
	if got := translateYGOProProcessStatus(ygoProcessorEnd | 12); got != OCG_DUEL_STATUS_END {
		t.Fatalf("PROCESSOR_END status = %d, want %d", got, OCG_DUEL_STATUS_END)
	}
	if got := translateYGOProProcessStatus(ygoProcessorWaiting | 42); got != OCG_DUEL_STATUS_AWAITING {
		t.Fatalf("PROCESSOR_WAITING status = %d, want %d", got, OCG_DUEL_STATUS_AWAITING)
	}
	if got := translateYGOProProcessStatus(18); got != OCG_DUEL_STATUS_CONTINUE {
		t.Fatalf("continue status = %d, want %d", got, OCG_DUEL_STATUS_CONTINUE)
	}
}

func TestPopulateYGOCardData(t *testing.T) {
	linkCard := &data.Card{
		ID:        1861629,
		Alias:     0,
		Setcode:   0x0101 | (0x00ab << 16),
		Type:      data.TypeMonster | data.TypeLink,
		LevelRaw:  3,
		Attribute: 0x20,
		Race:      0x1000000,
		ATK:       2300,
		DEF:       0x00a2, // Link markers
	}
	var out ygoCardData
	populateYGOCardData(&out, linkCard)
	if out.Code != 1861629 || out.Attack != 2300 {
		t.Fatalf("unexpected basic fields: %+v", out)
	}
	if out.Defense != 0 || out.LinkMarker != 0x00a2 {
		t.Fatalf("Link card Defense/LinkMarker = %d/%#x, want 0/0x00a2", out.Defense, out.LinkMarker)
	}
	if out.Setcode[0] != 0x0101 || out.Setcode[1] != 0x00ab || out.Setcode[2] != 0 {
		t.Fatalf("unexpected setcodes: %v", out.Setcode[:4])
	}
}

func TestFindYGOProCoreDLLAvoidsEDOProDLL(t *testing.T) {
	tmp := t.TempDir()
	// Placing only EDOPro's root ocgcore64.dll must NOT match FindYGOProCoreDLL.
	if err := os.WriteFile(filepath.Join(tmp, "ocgcore64.dll"), []byte("edopro"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := FindYGOProCoreDLL(tmp); got != "" {
		t.Fatalf("FindYGOProCoreDLL matched EDOPro DLL %q, want empty", got)
	}

	ygoDir := filepath.Join(tmp, "profiles", "ygopro")
	if err := os.MkdirAll(ygoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(ygoDir, "ocgcore_ygopro64.dll")
	if err := os.WriteFile(want, []byte("ygopro"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindYGOProCoreDLL(tmp)
	if got != want {
		t.Fatalf("FindYGOProCoreDLL = %q, want %q", got, want)
	}
}

func TestNormalizeCoreKindAndFlagMapping(t *testing.T) {
	for _, raw := range []CoreKind{"", "ygopro", "Fluorohydride", "srvpro", "edopro"} {
		if got := NormalizeCoreKind(raw); got != CoreYGOPro {
			t.Fatalf("NormalizeCoreKind(%q) = %q, want %q", raw, got, CoreYGOPro)
		}
	}
	if got := ygoDuelOptionsFromFlags(DUEL_MODE_MR4 | DUEL_PSEUDO_SHUFFLE); got != (4<<16)|uint32(DUEL_PSEUDO_SHUFFLE) {
		t.Fatalf("MR4+NoShuffle options = %#x, want %#x", got, (4<<16)|uint32(DUEL_PSEUDO_SHUFFLE))
	}
	if got := ygoDuelOptionsFromFlags(DUEL_MODE_MR3 | DUEL_ATTACK_FIRST_TRN); got != (3<<16)|uint32(DUEL_ATTACK_FIRST_TRN) {
		t.Fatalf("MR3+AttackFirst options = %#x, want %#x", got, (3<<16)|uint32(DUEL_ATTACK_FIRST_TRN))
	}
	if got := ygoDuelOptionsFromFlags(DUEL_MODE_MR5); got != 5<<16 {
		t.Fatalf("MR5 options = %#x, want %#x", got, 5<<16)
	}
}

func TestStartLocalSoloWithYGOProCoreRoutesToYGOProLoader(t *testing.T) {
	tmp := t.TempDir()
	// Even if EDOPro's DLL is present, CoreYGOPro must request Fluorohydride's DLL and not silently fall back.
	if err := os.WriteFile(filepath.Join(tmp, "ocgcore64.dll"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := StartLocalSoloWithOptions(tmp, makeTestDB(), nil, SoloOptions{
		Title:      "YGOPro Core Test",
		PlayerName: "You",
		PlayerDeck: &data.Deck{Main: []uint32{14558127}},
		Core:       CoreYGOPro,
	}, nil)
	if err == nil {
		t.Fatal("expected error when Fluorohydride ygopro-core DLL is missing")
	}
}

func TestBuildEdopbotArgsYGOProCore(t *testing.T) {
	tmp := t.TempDir()
	ygoDir := filepath.Join(tmp, "profiles", "ygopro")
	scrDir := filepath.Join(ygoDir, "script")
	if err := os.MkdirAll(scrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dllPath := filepath.Join(ygoDir, "ocgcore_ygopro64.dll")
	if err := os.WriteFile(dllPath, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	cdbPath := filepath.Join(ygoDir, "cards.cdb")
	if err := os.WriteFile(cdbPath, []byte("stub-cdb"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := BuildEdopbotArgs("127.0.0.1", 7911, "secret", BotBridgeConfig{
		Root:        tmp,
		Core:        CoreYGOPro,
		BotDeckPath: "deck/test.ydk",
		Format:      "ocg",
		GoFirstMode: "first",
		ThinkMs:     400,
	}, EdopbotPaths{
		CDBPath:    filepath.Join(tmp, "expansions", "cards.cdb"),
		ScriptsDir: filepath.Join(tmp, "script"),
	})

	hasPair := func(k, v string) bool {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == k && args[i+1] == v {
				return true
			}
		}
		return false
	}
	if !hasPair("-protocol", "ygopro") {
		t.Fatalf("missing -protocol ygopro in %v", args)
	}
	if !hasPair("-cdb", cdbPath) {
		t.Fatalf("missing -cdb %s in %v", cdbPath, args)
	}
	if !hasPair("-scripts", scrDir) {
		t.Fatalf("missing -scripts %s in %v", scrDir, args)
	}
	if !hasPair("-core", "ygopro") {
		t.Fatalf("missing -core ygopro in %v", args)
	}
	if !hasPair("-core-dll", dllPath) {
		t.Fatalf("missing -core-dll %s in %v", dllPath, args)
	}
}

func TestStartBotBridgeYGOProRequiresCoreDLL(t *testing.T) {
	root := t.TempDir()
	scrDir := filepath.Join(root, "profiles", "ygopro", "script")
	if err := os.MkdirAll(scrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scrDir, "constant.lua"), []byte("-- stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := StartBotBridge(ctx, BotBridgeConfig{Root: root, Core: CoreYGOPro})
	if err == nil || !strings.Contains(err.Error(), "ygopro-core DLL") {
		t.Fatalf("StartBotBridge without Fluorohydride DLL error = %v, want ygopro-core DLL error", err)
	}
}

func TestEncodeClassicHostInfoRules(t *testing.T) {
	flags, forbidden, rule := SoloFormatDuelRules("goat")
	buf := EncodeClassicHostInfoWithRules(8000, true, flags, forbidden, rule)
	if len(buf) != 32 {
		t.Fatalf("expected 32-byte classic HostInfo, got %d", len(buf))
	}
	if buf[6] != 1 || buf[8] != 1 {
		t.Fatalf("unexpected rule/no_shuffle bytes: %v", buf[4:9])
	}
	if got := binary.LittleEndian.Uint32(buf[12:16]); got != 8000 {
		t.Fatalf("StartLP = %d, want 8000", got)
	}
	if got := binary.LittleEndian.Uint32(buf[20:24]); got != uint32(flags) {
		t.Fatalf("DuelFlag = %#x, want %#x", got, uint32(flags))
	}
	if got := binary.LittleEndian.Uint32(buf[24:28]); got != forbidden {
		t.Fatalf("ForbiddenTypes = %#x, want %#x", got, forbidden)
	}
}

func TestMaskDrawForOpponentYGOPro(t *testing.T) {
	// Classic YGOPro MSG_DRAW: [player=0][count=2][code0=0x11223344][code1=0x55667788]
	raw := []byte{0, 2, 0x44, 0x33, 0x22, 0x11, 0x88, 0x77, 0x66, 0x55}
	masked := maskDrawForOpponentCore(raw, CoreYGOPro)
	if len(masked) != len(raw) || masked[0] != 0 || masked[1] != 2 {
		t.Fatalf("unexpected header: %v", masked)
	}
	for i := 2; i < len(masked); i++ {
		if masked[i] != 0 {
			t.Fatalf("expected masked byte at %d to be 0, got %#x", i, masked[i])
		}
	}
}

func TestLiveYGOProCoreSoloDuel(t *testing.T) {
	if os.Getenv("EDOPROMOD_LIVE_YGOPRO_TEST") != "1" {
		t.Skip("set EDOPROMOD_LIVE_YGOPRO_TEST=1 to run live Fluorohydride DLL duel test")
	}
	root := `D:\Video_Game\Stand Alone Games\EDOProMod`
	if FindYGOProCoreDLL(root) == "" {
		t.Skip("ocgcore_ygopro64.dll not present in live install")
	}
	db, err := data.LoadCardDB(root)
	if err != nil || db == nil {
		t.Fatalf("LoadCardDB: %v", err)
	}
	dk, err := data.LoadDeck(filepath.Join(root, "deck", "Maliss OCG.ydk"))
	if err != nil {
		t.Fatalf("LoadDeck: %v", err)
	}
	botEngine := os.Getenv("EDOPROMOD_LIVE_BOT_ENGINE")
	if botEngine == "" {
		botEngine = "builtin"
	}
	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:       "Live YGOPro Core Test",
		PlayerName:  "You",
		PlayerDeck:  dk,
		BotDeck:     dk.Clone(),
		BotDeckPath: filepath.Join(root, "deck", "Maliss OCG.ydk"),
		Core:        CoreYGOPro,
		BotEngine:   botEngine,
		Format:      "ocg",
		StartLP:     8000,
		NoShuffle:   true,
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	defer sess.Close()
	t.Logf("Started YGOPro duel (%s): turn=%d hand0=%d hand1=%d prompt=%v actions=%d",
		botEngine, sess.State.Turn, len(sess.State.Hand[0]), len(sess.State.Hand[1]),
		sess.State.ActivePrompt.Kind, len(sess.State.ActivePrompt.Actions))

	// Activate effects / step through prompts up to 20 actions!
	for step := 0; step < 20 && sess.State.Winner == -1; step++ {
		p := sess.State.ActivePrompt
		t.Logf("step %d: prompt=%v phase=%d actions=%d cards=%d",
			step, p.Kind, sess.State.Phase, len(p.Actions), len(p.Cards))
		switch p.Kind {
		case PromptIdleCmd:
			var picked *ActionOption
			for i := range p.Actions {
				if p.Actions[i].Category == 5 { // Activate
					picked = &p.Actions[i]
					break
				}
			}
			if picked == nil {
				for i := range p.Actions {
					if p.Actions[i].Category == 0 || p.Actions[i].Category == 1 { // Summon / SpSummon
						picked = &p.Actions[i]
						break
					}
				}
			}
			if picked != nil {
				t.Logf("  -> action cat=%d idx=%d code=%d (%s)", picked.Category, picked.Index, picked.Code, picked.Label)
				sess.SendInt(int32((picked.Index << 16) | picked.Category))
			} else {
				sess.SendInt(7) // end phase
			}
		case PromptSelectCard, PromptSelectTribute:
			minSel := p.Min
			if minSel < 1 {
				minSel = 1
			}
			idxs := make([]int, 0, minSel)
			for i := 0; i < minSel && i < len(p.Cards); i++ {
				idxs = append(idxs, i)
			}
			sess.SendCardSelection(idxs, false)
		case PromptSelectEffectYN, PromptSelectYesNo:
			sess.SendInt(1)
		case PromptSelectChain:
			if len(p.Cards) > 0 {
				sess.SendInt(0)
			} else {
				sess.SendInt(-1)
			}
		case PromptSelectPlace:
			sess.SendPlaceSelection(0, LocMZone, 0)
		case PromptSelectOption:
			sess.SendInt(0)
		case PromptSelectPosition:
			if p.PosMask != 0 {
				for _, pos := range []int32{1, 4, 2, 8} {
					if p.PosMask&uint8(pos) != 0 {
						sess.SendInt(pos)
						break
					}
				}
			} else {
				sess.SendInt(1)
			}
		case PromptSelectUnselect:
			if len(p.Cards) > 0 {
				sess.SendUnselectCard(0, false)
			} else {
				sess.SendUnselectCard(-1, true)
			}
		default:
			t.Logf("  -> unhandled prompt %v, stopping", p.Kind)
			return
		}
	}
	for _, l := range sess.State.Log {
		t.Logf("LOG: %s", l)
	}
}

func TestLiveYGOProActivateEffect(t *testing.T) {
	if os.Getenv("EDOPROMOD_LIVE_YGOPRO_TEST") != "1" {
		t.Skip("set EDOPROMOD_LIVE_YGOPRO_TEST=1")
	}
	root := `D:\Video_Game\Stand Alone Games\EDOProMod`
	db, err := data.LoadCardDB(root)
	if err != nil || db == nil {
		t.Fatalf("LoadCardDB: %v", err)
	}
	dk, err := data.LoadDeck(filepath.Join(root, "deck", "Maliss OCG.ydk"))
	if err != nil {
		t.Fatalf("LoadDeck: %v", err)
	}
	// Put immediately activatable Spells & monsters at top of Main deck (index 0..4 drawn first with NoShuffle: true)
	// 55144522 = Pot of Greed, 73628505 = Terraforming, 45508030 = Maliss in Underground, 66102515, 45538320
	top := []uint32{55144522, 73628505, 45508030, 66102515, 45538320}
	dk.Main = append(top, dk.Main...)

	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:      "Live YGOPro Activate Test",
		PlayerName: "You",
		PlayerDeck: dk,
		BotDeck:    dk.Clone(),
		Core:       CoreYGOPro,
		BotEngine:  "builtin",
		StartLP:    8000,
		NoShuffle:  true,
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	defer sess.Close()
	t.Logf("Turn=%d Hand0=%d Actions=%d", sess.State.Turn, len(sess.State.Hand[0]), len(sess.State.ActivePrompt.Actions))
	for _, a := range sess.State.ActivePrompt.Actions {
		t.Logf("  Action: cat=%d idx=%d code=%d (%s)", a.Category, a.Index, a.Code, a.Label)
	}
	for step := 0; step < 15 && sess.State.Winner == -1; step++ {
		p := sess.State.ActivePrompt
		t.Logf("step %d: prompt=%v title=%q actions=%d cards=%d min=%d max=%d",
			step, p.Kind, p.Title, len(p.Actions), len(p.Cards), p.Min, p.Max)
		for _, a := range p.Actions {
			t.Logf("  avail: cat=%d idx=%d code=%d (%s)", a.Category, a.Index, a.Code, a.Label)
		}
		switch p.Kind {
		case PromptIdleCmd:
			var picked *ActionOption
			for i := range p.Actions {
				if p.Actions[i].Category == 5 {
					picked = &p.Actions[i]
					break
				}
			}
			if picked == nil {
				for i := range p.Actions {
					if p.Actions[i].Category == 0 {
						picked = &p.Actions[i]
						break
					}
				}
			}
			if picked == nil {
				return
			}
			t.Logf("  -> sending cat=%d idx=%d code=%d", picked.Category, picked.Index, picked.Code)
			sess.SendInt(int32((picked.Index << 16) | picked.Category))
		case PromptSelectCard, PromptSelectTribute:
			minSel := p.Min
			if minSel < 1 {
				minSel = 1
			}
			idxs := make([]int, 0, minSel)
			for i := 0; i < minSel && i < len(p.Cards); i++ {
				idxs = append(idxs, i)
			}
			sess.SendCardSelection(idxs, false)
		case PromptSelectEffectYN, PromptSelectYesNo:
			sess.SendInt(1)
		case PromptSelectChain:
			if len(p.Cards) > 0 {
				sess.SendInt(0)
			} else {
				sess.SendInt(-1)
			}
		case PromptSelectPlace:
			pickedPlace := false
			for bit := 0; bit < 32; bit++ {
				if p.PlaceMask&(1<<uint(bit)) == 0 {
					continue
				}
				con := 0
				b := bit
				if b >= 16 {
					con = 1
					b -= 16
				}
				if b < 7 {
					sess.SendPlaceSelection(con, LocMZone, b)
					pickedPlace = true
					break
				}
				if b >= 8 && b < 16 {
					sess.SendPlaceSelection(con, LocSZone, b-8)
					pickedPlace = true
					break
				}
			}
			if !pickedPlace {
				sess.SendPlaceSelection(0, LocSZone, 0)
			}
		case PromptSelectOption:
			sess.SendInt(0)
		case PromptSelectPosition:
			sess.SendInt(1)
		default:
			t.Logf("  -> stopping on prompt %v", p.Kind)
			return
		}
	}
	for _, l := range sess.State.Log {
		t.Logf("LOG: %s", l)
	}
}
