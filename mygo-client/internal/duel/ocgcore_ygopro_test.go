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
