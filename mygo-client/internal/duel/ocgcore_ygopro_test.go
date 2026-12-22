//go:build windows

package duel

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"edopromod/mygo-client/internal/data"
)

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
	if got := NormalizeCoreKind(""); got != CoreEDOPro {
		t.Fatalf("NormalizeCoreKind(\"\") = %q, want %q", got, CoreEDOPro)
	}
	for _, raw := range []CoreKind{"ygopro", "Fluorohydride", "srvpro"} {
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
	args := BuildEdopbotArgs("127.0.0.1", 7911, "secret", BotBridgeConfig{
		Root:        tmp,
		Core:        CoreYGOPro,
		BotDeckPath: "deck/test.ydk",
		Format:      "ocg",
		GoFirstMode: "first",
		ThinkMs:     400,
	}, EdopbotPaths{ScriptsDir: filepath.Join(tmp, "script")})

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
	if !hasPair("-core", "ygopro") {
		t.Fatalf("missing -core ygopro in %v", args)
	}
	if !hasPair("-core-dll", dllPath) {
		t.Fatalf("missing -core-dll %s in %v", dllPath, args)
	}
	if !hasPair("-scripts", scrDir) {
		t.Fatalf("missing -scripts %s in %v", scrDir, args)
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
	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:      "Live YGOPro Core Test",
		PlayerName: "You",
		PlayerDeck: dk,
		BotDeck:    dk.Clone(),
		Core:       CoreYGOPro,
		BotEngine:  "builtin",
		StartLP:    8000,
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	defer sess.Close()
	t.Logf("Started YGOPro duel: turn=%d hand0=%d hand1=%d", sess.State.Turn, len(sess.State.Hand[0]), len(sess.State.Hand[1]))
}
