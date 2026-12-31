package duel

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestHandtrapPresetsAndForceInjection(t *testing.T) {
	presets := DefaultHandtrapPresets()
	if len(presets) < 5 {
		t.Fatalf("expected curated handtrap presets, got %d", len(presets))
	}

	// Deck without Ash Blossom or Imperm
	deck := &data.Deck{
		Name: "PureTest",
		Main: make([]uint32, 40),
	}
	for i := range deck.Main {
		deck.Main[i] = 89631139
	}

	// Without injection, missing staples are not added.
	noInj := PrepareDeckWithStartingHandForce(deck, []uint32{CardAshBlossom, CardImpermanence}, false, false)
	if len(noInj.Main) != 40 || noInj.Main[0] == CardAshBlossom {
		t.Fatalf("expected no injection when injectMissing=false, got top=%d len=%d", noInj.Main[0], len(noInj.Main))
	}

	// With injection, missing staples are placed at top while preserving deck size.
	withInj := PrepareDeckWithStartingHandForce(deck, []uint32{CardAshBlossom, CardImpermanence}, false, true)
	if len(withInj.Main) != 40 {
		t.Fatalf("expected deck length 40 after injection, got %d", len(withInj.Main))
	}
	if withInj.Main[0] != CardAshBlossom || withInj.Main[1] != CardImpermanence {
		t.Fatalf("expected top cards [%d, %d], got [%d, %d]", CardAshBlossom, CardImpermanence, withInj.Main[0], withInj.Main[1])
	}
}

func TestFieldCardStatusFlagsAndMasking(t *testing.T) {
	fc := &FieldCard{
		Code:   89631139,
		Con:    1,
		Loc:    LocGrave,
		Status: StatusDisabled | StatusReviveLimit | StatusPublic,
	}
	fc.ApplyStatusFlags(nil)
	if !fc.Disabled || !fc.Public || !fc.NotProperlySummoned {
		t.Fatalf("expected Disabled/Public/NotProperlySummoned true, got %+v", fc)
	}

	// Properly summoned card in GY should not be flagged !SUM.
	fcProper := &FieldCard{
		Code:   89631139,
		Con:    0,
		Loc:    LocGrave,
		Status: StatusReviveLimit | StatusProcComplete,
	}
	fcProper.ApplyStatusFlags(nil)
	if fcProper.NotProperlySummoned {
		t.Fatalf("expected properly summoned card to have NotProperlySummoned=false")
	}

	// Hidden opponent hand card must clear status flags when masked.
	st := NewDuelState(nil, "MaskTest", "P1", "P2", 8000)
	hidden := &FieldCard{
		Code:     CardAshBlossom,
		Con:      1,
		Loc:      LocHand,
		Pos:      PosFaceDown,
		Status:   StatusDisabled,
		Disabled: true,
		Public:   true,
	}
	st.MaskHiddenOpponentCard(hidden)
	if hidden.Code != 0 || hidden.Disabled || hidden.Public || hidden.Status != 0 {
		t.Fatalf("expected masked opponent hand card to clear status flags, got %+v", hidden)
	}
}

func TestReplayTurnMarkersAndComboGuideExport(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			89631139: {ID: 89631139, Name: "Blue-Eyes White Dragon", ATK: 3000, DEF: 2500},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", ATK: 0, DEF: 1800},
		},
	}

	makeSummonPkt := func(code uint32, con uint8) RawPacket {
		b := make([]byte, 8)
		b[0] = byte(code)
		b[1] = byte(code >> 8)
		b[2] = byte(code >> 16)
		b[3] = byte(code >> 24)
		b[4] = con
		b[5] = byte(LocMZone)
		b[6] = 0
		b[7] = byte(PosFaceUpAttack)
		return RawPacket{Type: MsgSummoning, Data: b}
	}

	pkts := []RawPacket{
		{Type: MsgNewTurn, Data: []byte{0}},
		{Type: MsgNewPhase, Data: []byte{byte(PhaseMain1), 0}},
		makeSummonPkt(89631139, 0),
		{Type: MsgNewTurn, Data: []byte{1}},
		{Type: MsgNewPhase, Data: []byte{byte(PhaseMain1), 0}},
		makeSummonPkt(14558127, 1),
	}

	sess := &Session{
		State:      NewDuelState(db, "ComboTest", "Alice", "Bob", 8000),
		ReplayFile: &ReplayFile{Name: "ComboTest", Packets: pkts},
	}
	markers := sess.ReplayTurnMarkers()
	if len(markers) != 2 || markers[0].Turn != 1 || markers[1].Turn != 2 {
		t.Fatalf("unexpected turn markers: %+v", markers)
	}
	sess.ReplayJumpToTurn(2)
	if sess.State.Turn != 2 {
		t.Fatalf("ReplayJumpToTurn(2) left Turn=%d, want 2", sess.State.Turn)
	}

	tmp := t.TempDir()
	pngPath, mdPath, err := ExportComboGuideFiles(tmp, db, pkts, "Blue-Eyes Combo", nil)
	if err != nil {
		t.Fatalf("ExportComboGuideFiles: %v", err)
	}
	mdRaw, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read md: %v", err)
	}
	if !strings.Contains(string(mdRaw), "Blue-Eyes White Dragon") {
		t.Fatalf("markdown guide missing card name: %s", string(mdRaw))
	}
	f, err := os.Open(pngPath)
	if err != nil {
		t.Fatalf("open png: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if img.Bounds().Dx() < 400 || img.Bounds().Dy() < 200 {
		t.Fatalf("unexpected combo sheet dimensions: %v", img.Bounds())
	}
}

func TestPuzzleLuaExportAndLiveTakeOverFromReplay(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	if !HasYGOProCore(root) {
		t.Skip("Fluorohydride ygopro-core DLL or scripts not present in build/gframe")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatalf("LoadCardDB: %v", err)
	}

	snap := NewDuelState(db, "Snapshot Duel", "Hero", "Rival", 8000)
	snap.Turn = 2
	snap.LP[0] = 4200
	snap.LP[1] = 3000
	snap.MZone[0][0] = &FieldCard{Code: 89631139, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack}
	snap.Hand[0] = []*FieldCard{{Code: 14558127, Con: 0, Loc: LocHand, Seq: 0, Pos: PosFaceUp}}
	snap.Hand[1] = []*FieldCard{{Code: 10045474, Con: 1, Loc: LocHand, Seq: 0, Pos: PosFaceDown}}

	luaSrc := GeneratePuzzleLua(snap, PuzzleExportOptions{
		Title:                "BEWD OTK Test",
		Description:          "Attack for game.",
		AllowFirstTurnAttack: true,
		SimpleAI:             true,
		DuelRule:             5,
	})
	if !strings.Contains(luaSrc, "Debug.AddCard(89631139,0,0,LOCATION_MZONE,0,POS_FACEUP_ATTACK,true)") {
		t.Fatalf("generated lua missing expected MZone card:\n%s", luaSrc)
	}

	tmpRoot := t.TempDir()
	savedPath, err := SavePuzzleLua(tmpRoot, "BEWD OTK Test", luaSrc)
	if err != nil {
		t.Fatalf("SavePuzzleLua: %v", err)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("saved puzzle file missing: %v", err)
	}

	// Verify live ocgcore64.dll boots the snapshot via StartTakeOverFromReplay!
	sess, err := StartTakeOverFromReplay(root, db, "Hero", snap, nil)
	if err != nil {
		t.Fatalf("StartTakeOverFromReplay: %v", err)
	}
	cfg := data.LoadSystemConfig(root)
	if sess.AutoSaveReplay != cfg.AutoSaveReplay || sess.AutoSaveReplayLimit != cfg.AutoSaveReplayLimit || sess.ReplaySaveFormat != cfg.ReplaySaveFormat {
		t.Error("Play From Here did not honor the profile's replay settings")
	}
	// Closing a test session must not replace the player's last replay.
	sess.AutoSaveReplay = false
	defer sess.Close()
	if !sess.PeekOpponentHand() || !sess.TakeOverOpponent() {
		t.Fatalf("expected TakeOverFromReplay session to enable Peek & TakeOver")
	}
	if sess.State.MZone[0][0] == nil || sess.State.MZone[0][0].Code != 89631139 {
		t.Fatalf("expected Blue-Eyes White Dragon in MZone[0][0], got %+v", sess.State.MZone[0][0])
	}
}
