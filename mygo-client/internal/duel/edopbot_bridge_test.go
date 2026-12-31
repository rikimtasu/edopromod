package duel

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestBuildEdopbotArgsAutobuildAndDeck(t *testing.T) {
	paths := EdopbotPaths{
		CDBPath:         "profiles/ygopro/cards.cdb",
		ScriptsDir:      "profiles/ygopro/script",
		LflistsDir:      "profiles/ygopro",
		IndexDB:         "config/card_index_ygopro.db",
		DeckTypesPath:   "runtime/sidecars/edopbot/data/deck_types.json",
		ComboBookPath:   "runtime/sidecars/edopbot/data/combo_book.json",
		ChokePointsPath: "runtime/sidecars/edopbot/data/chokepoints.json",
	}

	args := BuildEdopbotArgs("127.0.0.1", 7911, "secret12", BotBridgeConfig{
		Core:         CoreYGOPro,
		BotArchetype: "Sky Striker",
		Format:       "tcg",
		GoFirstMode:  "second",
		ThinkMs:      1200,
	}, paths)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-host 127.0.0.1",
		"-port 7911",
		"-mode join",
		"-protocol ygopro",
		"-core ygopro",
		"-pass secret12",
		"-go-first=true",
		"-think 1200ms",
		"-autobuild Sky Striker",
		"-format tcg",
		"-cdb profiles/ygopro/cards.cdb",
		"-scripts profiles/ygopro/script",
		"-lflists profiles/ygopro",
		"-index config/card_index_ygopro.db",
		"-deck-types runtime/sidecars/edopbot/data/deck_types.json",
		"-combo-book runtime/sidecars/edopbot/data/combo_book.json",
		"-chokepoints runtime/sidecars/edopbot/data/chokepoints.json",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in args %q", want, joined)
		}
	}

	deckArgs := BuildEdopbotArgs("127.0.0.1", 7912, "pw", BotBridgeConfig{
		BotDeckPath: "deck/BlueEyes.ydk",
		Format:      "ocg",
		GoFirstMode: "first",
		ThinkMs:     100,
	}, paths)
	joinedDeck := strings.Join(deckArgs, " ")
	if !strings.Contains(joinedDeck, "-deck deck/BlueEyes.ydk") || !strings.Contains(joinedDeck, "-go-first=false") || !strings.Contains(joinedDeck, "-think 100ms") {
		t.Fatalf("unexpected deck args: %q", joinedDeck)
	}
}

func TestEncodeHostInfoLayout(t *testing.T) {
	buf := EncodeHostInfo(16000, true)
	if len(buf) != 68 {
		t.Fatalf("expected 68-byte HostInfo, got %d", len(buf))
	}
	if buf[6] != 5 || buf[7] != 1 || buf[8] != 1 {
		t.Fatalf("unexpected rule/no_check/no_shuffle bytes: %v", buf[6:9])
	}
	if got := binary.LittleEndian.Uint32(buf[12:16]); got != 16000 {
		t.Fatalf("expected start_lp=16000 at offset 12, got %d", got)
	}
	if got := binary.LittleEndian.Uint32(buf[44:48]); got != uint32(DUEL_MODE_MR5) {
		t.Fatalf("expected duel_flag_low=MR5 at offset 44, got 0x%x", got)
	}
	if gotMin := binary.LittleEndian.Uint16(buf[54:56]); gotMin != 40 {
		t.Fatalf("expected main.min=40 at offset 54, got %d", gotMin)
	}
}

func TestSoloFormatDuelRulesGOATAndEdison(t *testing.T) {
	goatFlags, goatForb, goatRule := SoloFormatDuelRules("goat")
	wantGoatFlags, wantGoatForb := data.HostMasterRuleFlags("GOAT")
	if goatFlags != wantGoatFlags || goatForb != wantGoatForb || goatRule != 1 {
		t.Fatalf("GOAT rules = (0x%x, 0x%x, %d), want (0x%x, 0x%x, 1)", goatFlags, goatForb, goatRule, wantGoatFlags, wantGoatForb)
	}
	edisonFlags, edisonForb, edisonRule := SoloFormatDuelRules("edison")
	wantEdisonFlags, wantEdisonForb := data.HostMasterRuleFlags("Edison")
	if edisonFlags != wantEdisonFlags || edisonForb != wantEdisonForb || edisonRule != 1 {
		t.Fatalf("Edison rules = (0x%x, 0x%x, %d), want (0x%x, 0x%x, 1)", edisonFlags, edisonForb, edisonRule, wantEdisonFlags, wantEdisonForb)
	}
	if ygoOpts := ygoDuelOptionsFromFlags(goatFlags); ygoOpts != 1<<16 {
		t.Fatalf("GOAT YGOPro options = 0x%x, want MR1 (0x%x)", ygoOpts, uint32(1<<16))
	}
	if ygoOpts := ygoDuelOptionsFromFlags(edisonFlags); ygoOpts != 1<<16 {
		t.Fatalf("Edison YGOPro options = 0x%x, want MR1 (0x%x)", ygoOpts, uint32(1<<16))
	}
	buf := EncodeHostInfoWithRules(8000, false, goatFlags, goatForb, goatRule)
	if buf[6] != 1 {
		t.Fatalf("expected duel_rule=1 in HostInfo, got %d", buf[6])
	}
	gotHigh := uint64(binary.LittleEndian.Uint32(buf[20:24]))
	gotLow := uint64(binary.LittleEndian.Uint32(buf[44:48]))
	if (gotHigh<<32)|gotLow != goatFlags {
		t.Fatalf("encoded HostInfo duel flags = 0x%x, want 0x%x", (gotHigh<<32)|gotLow, goatFlags)
	}
	args := BuildEdopbotArgs("127.0.0.1", 7911, "pw", BotBridgeConfig{
		BotDeckPath: "deck/GoatControl.ydk",
		Format:      "goat",
	}, EdopbotPaths{})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-format none") {
		t.Fatalf("expected -format none for retro deck file, got %q", joined)
	}
}

func TestSyncSidecarDataToConfigUpdatesStaleJSON(t *testing.T) {
	root := t.TempDir()
	sidecarData := filepath.Join(root, "sidecars", "edopbot", "data")
	cfgDir := filepath.Join(root, "config")
	if err := os.MkdirAll(sidecarData, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	dstFile := filepath.Join(cfgDir, "card_overrides.json")
	if err := os.WriteFile(dstFile, []byte(`{"version":1,"cards":{"1":{"name":"old"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-24 * time.Hour)
	_ = os.Chtimes(dstFile, oldTime, oldTime)

	srcFile := filepath.Join(sidecarData, "card_overrides.json")
	want := `{"version":1,"cards":{"1":{"name":"new-v115"}}}`
	if err := os.WriteFile(srcFile, []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}

	SyncSidecarDataToConfig(EdopbotPaths{
		BotExe:  filepath.Join(root, "sidecars", "edopbot", "edopbot.exe"),
		IndexDB: filepath.Join(cfgDir, "card_index_ygopro.db"),
	})

	got, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatalf("read synced config file: %v", err)
	}
	if string(got) != want {
		t.Fatalf("synced card_overrides.json = %q, want %q", string(got), want)
	}
}

func TestDecodeUpdateDeckSplitsExtra(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			89631139: {ID: 89631139, Name: "Blue-Eyes White Dragon", Type: data.TypeMonster},
			23995346: {ID: 23995346, Name: "Blue-Eyes Ultimate Dragon", Type: data.TypeMonster | data.TypeFusion},
			14558127: {ID: 14558127, Name: "Ash Blossom", Type: data.TypeMonster},
		},
	}
	payload := make([]byte, 8+4*3)
	binary.LittleEndian.PutUint32(payload[0:4], 2) // 1 main + 1 extra
	binary.LittleEndian.PutUint32(payload[4:8], 1) // 1 side
	binary.LittleEndian.PutUint32(payload[8:12], 89631139)
	binary.LittleEndian.PutUint32(payload[12:16], 23995346)
	binary.LittleEndian.PutUint32(payload[16:20], 14558127)

	d := DecodeUpdateDeck(payload, db)
	if d == nil {
		t.Fatal("DecodeUpdateDeck returned nil")
	}
	if len(d.Main) != 1 || d.Main[0] != 89631139 {
		t.Fatalf("unexpected Main deck: %v", d.Main)
	}
	if len(d.Extra) != 1 || d.Extra[0] != 23995346 {
		t.Fatalf("unexpected Extra deck: %v", d.Extra)
	}
	if len(d.Side) != 1 || d.Side[0] != 14558127 {
		t.Fatalf("unexpected Side deck: %v", d.Side)
	}
}

func TestBotBridgeHandshakeAndResponseRoundTrip(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	pass := "TestPass99"
	clientErrCh := make(chan error, 1)

	// Simulate an edopbot client performing join -> deck -> ready -> RPS -> TP -> CTOS_RESPONSE.
	go func() {
		defer func() { clientErrCh <- nil }()
		if err := writeFrame(clientConn, CTOSPlayerInfo, encodeUTF16Fixed("EDOPBot-Sim", 20)); err != nil {
			clientErrCh <- err
			return
		}
		join := make([]byte, 48)
		binary.LittleEndian.PutUint16(join[0:2], SrvProClientVersion)
		copy(join[8:48], encodeUTF16Fixed(pass, 20))
		if err := writeFrame(clientConn, CTOSJoinGame, join); err != nil {
			clientErrCh <- err
			return
		}
		// Expect STOC_JOIN_GAME + lobby setup frames
		for {
			proto, _, err := readFrame(clientConn)
			if err != nil {
				clientErrCh <- err
				return
			}
			if proto == STOCHSPlayerChange {
				break
			}
		}
		// Send deck + ready
		deckBuf := make([]byte, 8+4)
		binary.LittleEndian.PutUint32(deckBuf[0:4], 1)
		binary.LittleEndian.PutUint32(deckBuf[4:8], 0)
		binary.LittleEndian.PutUint32(deckBuf[8:12], 89631139)
		if err := writeFrame(clientConn, CTOSUpdateDeck, deckBuf); err != nil {
			clientErrCh <- err
			return
		}
		if err := writeFrame(clientConn, CTOSHSReady, nil); err != nil {
			clientErrCh <- err
			return
		}
		// Read until STOC_SELECT_HAND
		for {
			proto, _, err := readFrame(clientConn)
			if err != nil {
				clientErrCh <- err
				return
			}
			if proto == STOCSelectHand {
				break
			}
		}
		if err := writeFrame(clientConn, CTOSHandResult, []byte{2}); err != nil {
			clientErrCh <- err
			return
		}
		// Expect STOC_HAND_RESULT then STOC_SELECT_TP (since GoFirstMode == "second" lets bot win RPS)
		for {
			proto, _, err := readFrame(clientConn)
			if err != nil {
				clientErrCh <- err
				return
			}
			if proto == STOCSelectTP {
				break
			}
		}
		if err := writeFrame(clientConn, CTOSTPResult, []byte{1}); err != nil { // bot chooses go first
			clientErrCh <- err
			return
		}
		// Wait for a game message, then reply with CTOS_RESPONSE = 7 (End Phase)
		for {
			proto, payload, err := readFrame(clientConn)
			if err != nil {
				clientErrCh <- err
				return
			}
			if proto == STOCGameMsg && len(payload) > 0 && payload[0] == MsgSelectIdleCmd {
				var resp [4]byte
				binary.LittleEndian.PutUint32(resp[:], 7)
				if err := writeFrame(clientConn, CTOSResponse, resp[:]); err != nil {
					clientErrCh <- err
				}
				return
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	bridge, err := NewBotBridgeFromConn(ctx, serverConn, BotBridgeConfig{
		Core:        CoreYGOPro,
		PlayerName:  "Hero",
		StartLP:     8000,
		GoFirstMode: "second",
	}, pass)
	if err != nil {
		t.Fatalf("NewBotBridgeFromConn failed: %v", err)
	}
	defer bridge.Close()

	if bridge.BotName != "EDOPBot-Sim" {
		t.Fatalf("expected BotName EDOPBot-Sim, got %q", bridge.BotName)
	}
	if bridge.BotTeam != 0 || bridge.PlayerTeam != 1 {
		t.Fatalf("expected botTeam=0 playerTeam=1 when bot wins RPS and picks first, got bot=%d player=%d", bridge.BotTeam, bridge.PlayerTeam)
	}
	if bridge.BotDeck == nil || len(bridge.BotDeck.Main) != 1 || bridge.BotDeck.Main[0] != 89631139 {
		t.Fatalf("unexpected BotDeck: %+v", bridge.BotDeck)
	}

	if err := bridge.SendStartMsg(8000, 40, 15, 40, 15); err != nil {
		t.Fatalf("SendStartMsg failed: %v", err)
	}
	if err := bridge.SendGameMsg(MsgSelectIdleCmd, []byte{0}); err != nil {
		t.Fatalf("SendGameMsg failed: %v", err)
	}
	resp, err := bridge.WaitResponse(3 * time.Second)
	if err != nil {
		t.Fatalf("WaitResponse failed: %v", err)
	}
	if len(resp) != 4 || binary.LittleEndian.Uint32(resp) != 7 {
		t.Fatalf("expected response 7, got %v", resp)
	}
	if err := <-clientErrCh; err != nil {
		t.Fatalf("mock client error: %v", err)
	}
}
