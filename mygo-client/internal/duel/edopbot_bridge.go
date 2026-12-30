package duel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
)

const (
	// Wire packet IDs not already declared in protocol.go
	stocHandResult uint8 = 0x05
)

// EdopbotPaths holds resolved live asset paths for launching edopbot.exe.
type EdopbotPaths struct {
	BotExe          string
	IndexerExe      string
	CDBPath         string
	ScriptsDir      string
	CoreDLLPath     string
	LflistsDir      string
	IndexDB         string
	DeckTypesPath   string
	ComboBookPath   string
	ChokePointsPath string
}

// ResolveEdopbotPaths locates edopbot.exe and live EDOPro assets under root.
func ResolveEdopbotPaths(root string, runner *deckopt.Runner) EdopbotPaths {
	p := EdopbotPaths{
		BotExe:     data.FindSidecarBinary(root, "edopbot"),
		IndexerExe: data.FindSidecarBinary(root, "indexer"),
		IndexDB:    filepath.Join(root, "config", "card_index.db"),
	}
	if runner != nil {
		_, bot, indexer := runner.Paths()
		if p.BotExe == "" {
			p.BotExe = bot
		}
		if p.IndexerExe == "" {
			p.IndexerExe = indexer
		}
	}
	findSidecarData := func(filename string) string {
		var dirs []string
		if p.BotExe != "" {
			botDir := filepath.Dir(p.BotExe)
			dirs = append(dirs, filepath.Join(botDir, "data"), botDir)
		}
		if root != "" {
			dirs = append(dirs,
				filepath.Join(root, "runtime", "sidecars", "edopbot", "data"),
				filepath.Join(root, "sidecars", "edopbot", "data"),
				filepath.Join(root, "config"),
			)
		}
		for _, dir := range dirs {
			cand := filepath.Join(dir, filename)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Size() > 0 {
				return cand
			}
		}
		return ""
	}
	p.DeckTypesPath = findSidecarData("deck_types.json")
	p.ComboBookPath = findSidecarData("combo_book.json")
	p.ChokePointsPath = findSidecarData("chokepoints.json")
	for _, cand := range []string{
		filepath.Join(root, "expansions", "cards.cdb"),
		filepath.Join(root, "cards.cdb"),
		filepath.Join(root, "repositories", "delta-bagooska", "cards.cdb"),
	} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			p.CDBPath = cand
			break
		}
	}
	for _, cand := range []string{
		filepath.Join(root, "repositories", "delta-bagooska", "script"),
		filepath.Join(root, "script"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			p.ScriptsDir = cand
			break
		}
	}
	for _, cand := range []string{
		filepath.Join(root, "repositories", "lflists"),
		filepath.Join(root, "lflists"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			p.LflistsDir = cand
			break
		}
	}
	return p
}

// SyncSidecarDataToConfig ensures EDOPBot auxiliary JSON data files (card_overrides.json,
// eval_weights.json, replay_priors.json, search_config.json, etc.) in the directory beside
// paths.IndexDB stay up-to-date with the active sidecar's data/ folder.
func SyncSidecarDataToConfig(paths EdopbotPaths) {
	if strings.TrimSpace(paths.BotExe) == "" || strings.TrimSpace(paths.IndexDB) == "" {
		return
	}
	srcDir := filepath.Join(filepath.Dir(paths.BotExe), "data")
	dstDir := filepath.Dir(paths.IndexDB)
	if srcDir == "" || dstDir == "" {
		return
	}
	if absSrc, err1 := filepath.Abs(srcDir); err1 == nil {
		if absDst, err2 := filepath.Abs(dstDir); err2 == nil && strings.EqualFold(absSrc, absDst) {
			return
		}
	}
	st, err := os.Stat(srcDir)
	if err != nil || !st.IsDir() {
		return
	}
	_ = os.MkdirAll(dstDir, 0o755)
	for _, name := range []string{
		"card_overrides.json",
		"eval_weights.json",
		"eval_gbdt.json",
		"replay_priors.json",
		"search_config.json",
		"chokepoints.json",
		"combo_book.json",
		"deck_types.json",
		"md_released.json",
	} {
		srcPath := filepath.Join(srcDir, name)
		srcInfo, err := os.Stat(srcPath)
		if err != nil || srcInfo.IsDir() || srcInfo.Size() == 0 {
			continue
		}
		srcRaw, rerr := os.ReadFile(srcPath)
		if rerr != nil || len(srcRaw) == 0 {
			continue
		}
		dstPath := filepath.Join(dstDir, name)
		if dstRaw, derr := os.ReadFile(dstPath); derr == nil && bytes.Equal(dstRaw, srcRaw) {
			continue
		}
		_ = os.WriteFile(dstPath, srcRaw, 0o644)
	}
}

// BotBridgeConfig configures an in-process loopback host + edopbot.exe sidecar.
type BotBridgeConfig struct {
	LflistsDir     string
	Root           string
	Core           CoreKind
	DB             *data.CardDB
	Runner         *deckopt.Runner
	PlayerName     string
	BotDeck        *data.Deck
	BotDeckPath    string
	BotArchetype   string
	Format         string
	StartLP        int
	StartHand      int
	GoFirstMode    string // "first", "second", "rps"
	NoShuffle      bool
	DuelFlags      uint64
	ForbiddenTypes uint32
	DuelRule       uint8
	ThinkMs        int
	TraceDir       string // optional EDOPBot -trace-dir for per-decision JSONL traces
	ReplayDir      string // optional EDOPBot -replay-dir
	Verbose        bool   // optional EDOPBot -verbose prompt decision logging
	OnLog          func(string)
}

// BuildEdopbotArgs constructs the exact edopbot CLI flags matching gframe/edopbot_manager.cpp.
func BuildEdopbotArgs(host string, port int, pass string, cfg BotBridgeConfig, paths EdopbotPaths) []string {
	thinkMs := cfg.ThinkMs
	if thinkMs < 50 {
		thinkMs = 400
	}
	format := strings.ToLower(strings.TrimSpace(cfg.Format))
	if format == "" {
		format = "ocg"
	}
	// Retro formats (GOAT / Edison) are enforced by ocgcore DuelFlags; pass "none" for deck files
	// (so retro decks aren't rejected by modern banlists) or "tcg" for autobuild fallback.
	if format == "goat" || format == "edison" {
		if strings.TrimSpace(cfg.BotDeckPath) != "" && strings.TrimSpace(cfg.BotArchetype) == "" {
			format = "none"
		} else {
			format = "tcg"
		}
	}
	// When human chooses "second", tell edopbot to prefer going first upon winning RPS.
	botGoFirst := cfg.GoFirstMode != "first"
	isYGOPro := NormalizeCoreKind(cfg.Core) == CoreYGOPro
	protoName := "edopro"
	if isYGOPro {
		protoName = "ygopro"
	}

	args := []string{
		"-host", host,
		"-port", strconv.Itoa(port),
		"-mode", "join",
		"-protocol", protoName,
		"-name", "EDOPBot",
		"-wait=true",
		"-rematch=false",
	}
	if pass != "" {
		args = append(args, "-pass", pass)
	}
	if botGoFirst {
		args = append(args, "-go-first=true")
	} else {
		args = append(args, "-go-first=false")
	}
	args = append(args, "-think", fmt.Sprintf("%dms", thinkMs))
	if isYGOPro {
		dllPath := strings.TrimSpace(paths.CoreDLLPath)
		if dllPath == "" {
			dllPath = FindYGOProCoreDLL(cfg.Root)
		}
		args = append(args, "-core", "ygopro")
		if dllPath != "" {
			args = append(args, "-core-dll", dllPath)
		}
	}

	if strings.TrimSpace(cfg.BotArchetype) != "" {
		args = append(args, "-autobuild", strings.TrimSpace(cfg.BotArchetype), "-format", format)
	} else if strings.TrimSpace(cfg.BotDeckPath) != "" {
		args = append(args, "-deck", strings.TrimSpace(cfg.BotDeckPath), "-format", format)
	} else {
		args = append(args, "-autobuild", "Blue-Eyes", "-format", format)
	}

	cdbPath := paths.CDBPath
	if isYGOPro && cfg.Root != "" {
		profCDB := filepath.Join(cfg.Root, "profiles", "ygopro", "cards.cdb")
		if st, err := os.Stat(profCDB); err == nil && !st.IsDir() {
			cdbPath = profCDB
		}
	}
	if cdbPath != "" {
		args = append(args, "-cdb", cdbPath)
	}
	scriptsDir := paths.ScriptsDir
	if isYGOPro && cfg.Root != "" {
		profScr := filepath.Join(cfg.Root, "profiles", "ygopro", "script")
		if st, err := os.Stat(profScr); err == nil && st.IsDir() {
			scriptsDir = profScr
		}
	}
	if scriptsDir != "" {
		args = append(args, "-scripts", scriptsDir)
	}
	if cfg.LflistsDir != "" {
		paths.LflistsDir = cfg.LflistsDir
	}
	if paths.LflistsDir != "" {
		args = append(args, "-lflists", paths.LflistsDir)
	}
	if paths.IndexDB != "" {
		args = append(args, "-index", paths.IndexDB)
	}
	if paths.DeckTypesPath != "" {
		args = append(args, "-deck-types", paths.DeckTypesPath)
	}
	if paths.ComboBookPath != "" {
		args = append(args, "-combo-book", paths.ComboBookPath)
	}
	if paths.ChokePointsPath != "" {
		args = append(args, "-chokepoints", paths.ChokePointsPath)
	}
	traceDir := strings.TrimSpace(cfg.TraceDir)
	if traceDir == "" {
		traceDir = strings.TrimSpace(os.Getenv("EDOPROMOD_BOT_TRACE_DIR"))
	}
	if traceDir != "" {
		args = append(args, "-trace-dir", traceDir)
	}
	if replayDir := strings.TrimSpace(cfg.ReplayDir); replayDir != "" {
		args = append(args, "-replay-dir", replayDir)
	}
	if cfg.Verbose {
		args = append(args, "-verbose")
	}
	return args
}

// BotLatencySummary aggregates per-prompt sidecar decision latencies in milliseconds.
type BotLatencySummary struct {
	Count  int     `json:"count"`
	MeanMs float64 `json:"mean_ms"`
	P50Ms  float64 `json:"p50_ms"`
	P95Ms  float64 `json:"p95_ms"`
	MaxMs  float64 `json:"max_ms"`
}

// ComputeLatencySummary computes mean, p50, p95, and max latency (ms) over a slice of samples.
func ComputeLatencySummary(samplesMs []float64) BotLatencySummary {
	n := len(samplesMs)
	if n == 0 {
		return BotLatencySummary{}
	}
	cp := append([]float64(nil), samplesMs...)
	sort.Float64s(cp)
	var sum float64
	for _, v := range cp {
		sum += v
	}
	pct := func(p float64) float64 {
		idx := int(float64(n-1) * p)
		if idx < 0 {
			idx = 0
		}
		if idx >= n {
			idx = n - 1
		}
		return cp[idx]
	}
	return BotLatencySummary{
		Count:  n,
		MeanMs: sum / float64(n),
		P50Ms:  pct(0.50),
		P95Ms:  pct(0.95),
		MaxMs:  cp[n-1],
	}
}

// EncodeHostInfo encodes the 68-byte EDOPro HostInfo wire struct (matching gframe/network.h) with MR5 defaults.
func EncodeHostInfo(startLP uint32, noShuffle bool) []byte {
	return EncodeHostInfoWithRules(startLP, noShuffle, DUEL_MODE_MR5, 0, 5)
}

// EncodeHostInfoWithRules encodes the 68-byte EDOPro HostInfo wire struct with custom Master Rule flags.
func EncodeHostInfoWithRules(startLP uint32, noShuffle bool, duelFlags uint64, forbiddenTypes uint32, duelRule uint8) []byte {
	if startLP == 0 {
		startLP = 8000
	}
	if duelFlags == 0 {
		duelFlags = DUEL_MODE_MR5
	}
	if duelRule == 0 {
		duelRule = 5
	}
	buf := make([]byte, 68)
	binary.LittleEndian.PutUint32(buf[0:4], 0) // lflist
	buf[4] = 5                                 // rule: OCG/TCG
	buf[5] = 0                                 // mode: single
	buf[6] = duelRule                          // duel_rule: MR1..MR5
	buf[7] = 1                                 // no_check_deck_content
	if noShuffle {
		buf[8] = 1
	}
	// bytes 9..11: struct alignment padding
	binary.LittleEndian.PutUint32(buf[12:16], startLP)
	buf[16] = 5                                                      // start_hand
	buf[17] = 1                                                      // draw_count
	binary.LittleEndian.PutUint16(buf[18:20], 0)                     // time_limit (unlimited in solo)
	binary.LittleEndian.PutUint32(buf[20:24], uint32(duelFlags>>32)) // duel_flag_high
	binary.LittleEndian.PutUint32(buf[24:28], 0)                     // handshake
	// ClientVersion: client 41.0, core 11.0
	buf[28] = 41
	buf[29] = 0
	buf[30] = 11
	buf[31] = 0
	binary.LittleEndian.PutUint32(buf[32:36], 1)                 // team1
	binary.LittleEndian.PutUint32(buf[36:40], 1)                 // team2
	binary.LittleEndian.PutUint32(buf[40:44], 1)                 // best_of
	binary.LittleEndian.PutUint32(buf[44:48], uint32(duelFlags)) // duel_flag_low
	binary.LittleEndian.PutUint32(buf[48:52], forbiddenTypes)    // forbiddentypes
	binary.LittleEndian.PutUint16(buf[52:54], 0)                 // extra_rules
	// DeckSizes: main 40..60, extra 0..15, side 0..15
	binary.LittleEndian.PutUint16(buf[54:56], 40)
	binary.LittleEndian.PutUint16(buf[56:58], 60)
	binary.LittleEndian.PutUint16(buf[58:60], 0)
	binary.LittleEndian.PutUint16(buf[60:62], 15)
	binary.LittleEndian.PutUint16(buf[62:64], 0)
	binary.LittleEndian.PutUint16(buf[64:66], 15)
	return buf
}

// EncodeClassicHostInfoWithRules encodes the 32-byte classic YGOPro HostInfo wire struct with custom Master Rule flags.
func EncodeClassicHostInfoWithRules(startLP uint32, noShuffle bool, duelFlags uint64, forbiddenTypes uint32, duelRule uint8) []byte {
	if startLP == 0 {
		startLP = 8000
	}
	if duelFlags == 0 {
		duelFlags = DUEL_MODE_MR5
	}
	if duelRule == 0 {
		duelRule = 5
	}
	buf := make([]byte, 32)
	binary.LittleEndian.PutUint32(buf[0:4], 0) // lflist
	buf[4] = 5                                 // rule: OCG/TCG
	buf[5] = 0                                 // mode: single
	buf[6] = duelRule                          // duel_rule: MR1..MR5
	buf[7] = 1                                 // no_check_deck_content
	if noShuffle {
		buf[8] = 1
	}
	binary.LittleEndian.PutUint32(buf[12:16], startLP)
	buf[16] = 5 // start_hand
	buf[17] = 1 // draw_count
	binary.LittleEndian.PutUint16(buf[18:20], 0)
	binary.LittleEndian.PutUint32(buf[20:24], uint32(duelFlags))
	binary.LittleEndian.PutUint32(buf[24:28], forbiddenTypes)
	return buf
}

// DecodeUpdateDeck parses CTOS_UPDATE_DECK payload into a Deck, separating Main and Extra cards via db.
func DecodeUpdateDeck(payload []byte, db *data.CardDB) *data.Deck {
	if len(payload) < 8 {
		return nil
	}
	mainExtraCount := int(binary.LittleEndian.Uint32(payload[0:4]))
	sideCount := int(binary.LittleEndian.Uint32(payload[4:8]))
	total := mainExtraCount + sideCount
	if mainExtraCount < 0 || sideCount < 0 || total > (len(payload)-8)/4 {
		return nil
	}
	d := &data.Deck{Name: "EDOPBot"}
	off := 8
	for i := 0; i < mainExtraCount; i++ {
		code := binary.LittleEndian.Uint32(payload[off : off+4])
		off += 4
		if code == 0 {
			continue
		}
		if db != nil {
			if c := db.Cards[code]; c != nil && c.IsExtra() {
				d.Extra = append(d.Extra, code)
				continue
			}
		}
		d.Main = append(d.Main, code)
	}
	for i := 0; i < sideCount; i++ {
		code := binary.LittleEndian.Uint32(payload[off : off+4])
		off += 4
		if code != 0 {
			d.Side = append(d.Side, code)
		}
	}
	return d
}

// BotBridge hosts a loopback-only EDOPro server for a managed edopbot.exe process.
type BotBridge struct {
	mu        sync.Mutex
	writeMu   sync.Mutex
	listener  net.Listener
	conn      net.Conn
	br        *bufio.Reader
	cmd       *exec.Cmd
	job       *sidecarJob
	closed    bool
	doneCh    chan struct{}
	respCh    chan []byte
	onLog     func(string)
	responses atomic.Uint64
	zoneCache map[uint16][]byte
	compat    bool
	duelRule  uint8

	BotName    string
	BotDeck    *data.Deck
	PlayerTeam uint8
	BotTeam    uint8
}

// StartBotBridge binds 127.0.0.1:0, launches edopbot.exe, and completes the EDOPro lobby/RPS handshake.
func StartBotBridge(ctx context.Context, cfg BotBridgeConfig) (*BotBridge, error) {
	paths := ResolveEdopbotPaths(cfg.Root, cfg.Runner)
	if NormalizeCoreKind(cfg.Core) == CoreYGOPro {
		if dirs := resolveYGOProScriptDirs(cfg.Root); len(dirs) > 0 {
			paths.ScriptsDir = dirs[0]
		} else {
			return nil, fmt.Errorf("missing Fluorohydride card scripts under profiles/ygopro/script")
		}
		dllPath := FindYGOProCoreDLL(cfg.Root)
		if dllPath == "" {
			return nil, fmt.Errorf("missing Fluorohydride ygopro-core DLL under profiles/ygopro")
		}
		paths.CoreDLLPath = dllPath
		profile := filepath.Join(cfg.Root, "profiles", "ygopro")
		cdb := filepath.Join(profile, "cards.cdb")
		if st, err := os.Stat(cdb); err == nil && !st.IsDir() {
			paths.CDBPath = cdb
		}
		paths.IndexDB = filepath.Join(cfg.Root, "config", "card_index_ygopro.db")
	}
	if paths.BotExe == "" {
		return nil, fmt.Errorf("edopbot.exe not found under ./runtime/sidecars/edopbot/ or ./sidecars/edopbot/")
	}

	// Keep bot evaluation/override/search configs beside card_index*.db synced with the active sidecar data/.
	SyncSidecarDataToConfig(paths)

	// Ensure card_index*.db exists and stays fresh whenever cards.cdb, scripts, or indexer.exe update.
	// Use an independent 90s timeout so a cold index build is never aborted by the shorter 20–25s handshake deadline.
	if paths.IndexDB != "" && paths.IndexerExe != "" && paths.CDBPath != "" && paths.ScriptsDir != "" {
		if data.NeedsCardIndexRebuildWithIndexer(paths.IndexDB, paths.CDBPath, paths.ScriptsDir, paths.IndexerExe) {
			if cfg.OnLog != nil {
				cfg.OnLog("[edopbot] Building " + filepath.Base(paths.IndexDB) + "...")
			}
			_ = os.MkdirAll(filepath.Dir(paths.IndexDB), 0o755)
			tmpOut := paths.IndexDB + ".tmp"
			_ = os.Remove(tmpOut)
			idxCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			idxCmd := exec.CommandContext(idxCtx, paths.IndexerExe,
				"-cdb", paths.CDBPath,
				"-scripts", paths.ScriptsDir,
				"-out", tmpOut,
			)
			idxCmd.Dir = cfg.Root
			configureHiddenCmd(idxCmd)
			err := idxCmd.Run()
			cancel()
			if err == nil {
				if st, stErr := os.Stat(tmpOut); stErr == nil && st.Size() >= 4096 {
					_ = os.Remove(paths.IndexDB)
					_ = os.Rename(tmpOut, paths.IndexDB)
				} else {
					_ = os.Remove(tmpOut)
				}
			} else {
				_ = os.Remove(tmpOut)
			}
		}
	}

	// Discover and cache Turn-1 combos automatically whenever EDOPBot switches to an unseen deck.
	activeDeck := cfg.BotDeck
	if activeDeck == nil && strings.TrimSpace(cfg.BotDeckPath) != "" && strings.TrimSpace(cfg.BotArchetype) == "" {
		if loaded, lErr := data.LoadDeck(strings.TrimSpace(cfg.BotDeckPath)); lErr == nil {
			activeDeck = loaded
		}
	}
	if activeDeck != nil && cfg.DuelRule != 6 {
		paths.ComboBookPath = EnsureDeckComboBook(ctx, cfg.Root, cfg.Core, cfg.DB, activeDeck, paths.ComboBookPath, cfg.OnLog)
	} else if strings.TrimSpace(cfg.Root) != "" && cfg.DuelRule != 6 {
		candActive := filepath.Join(filepath.Clean(cfg.Root), "config", "active_combo_book.json")
		if st, stErr := os.Stat(candActive); stErr == nil && !st.IsDir() && st.Size() > 0 {
			paths.ComboBookPath = candActive
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("loopback listen failed: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	pass := generateRandomPass(12)

	if td := strings.TrimSpace(cfg.TraceDir); td != "" {
		_ = os.MkdirAll(td, 0o755)
	} else if envTD := strings.TrimSpace(os.Getenv("EDOPROMOD_BOT_TRACE_DIR")); envTD != "" {
		_ = os.MkdirAll(envTD, 0o755)
	}
	if rd := strings.TrimSpace(cfg.ReplayDir); rd != "" {
		_ = os.MkdirAll(rd, 0o755)
	}

	args := BuildEdopbotArgs("127.0.0.1", port, pass, cfg, paths)
	cmd := exec.Command(paths.BotExe, args...)
	cmd.Dir = cfg.Root
	configureHiddenCmd(cmd)

	pipeR, pipeW := io.Pipe()
	cmd.Stdout = pipeW
	cmd.Stderr = pipeW

	if err := cmd.Start(); err != nil {
		_ = pipeR.Close()
		_ = pipeW.Close()
		_ = ln.Close()
		return nil, fmt.Errorf("failed starting edopbot: %w", err)
	}
	job := attachProcessToKillJob(cmd.Process.Pid)

	b := &BotBridge{
		listener:  ln,
		cmd:       cmd,
		job:       job,
		doneCh:    make(chan struct{}),
		respCh:    make(chan []byte, 8),
		onLog:     cfg.OnLog,
		zoneCache: make(map[uint16][]byte, 12),
		compat:    NormalizeCoreKind(cfg.Core) == CoreYGOPro,
		duelRule:  cfg.DuelRule,
		BotName:   "EDOPBot",
	}

	go func() {
		sc := bufio.NewScanner(pipeR)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line != "" && cfg.OnLog != nil {
				cfg.OnLog("[edopbot] " + line)
			}
		}
	}()
	acceptCtx, cancelAccept := context.WithCancel(ctx)
	var waitErr error
	var waitMu sync.Mutex
	go func() {
		err := cmd.Wait()
		waitMu.Lock()
		waitErr = err
		waitMu.Unlock()
		cancelAccept()
		_ = pipeW.Close()
		_ = pipeR.Close()
	}()

	// Accept loopback connection from edopbot with deadline (cancels immediately if process exits early).
	conn, err := acceptWithContext(acceptCtx, ln)
	cancelAccept()
	if err != nil {
		b.Close()
		waitMu.Lock()
		wErr := waitErr
		waitMu.Unlock()
		if wErr != nil {
			return nil, fmt.Errorf("edopbot exited before connecting: %w", wErr)
		}
		return nil, fmt.Errorf("edopbot did not connect: %w", err)
	}
	configureTCPConn(conn)
	b.conn = conn
	b.br = bufio.NewReaderSize(conn, 16*1024)

	if err := b.performHandshake(ctx, cfg, pass); err != nil {
		b.Close()
		return nil, err
	}
	// When edopbot.exe dynamically auto-built a new archetype deck during handshake,
	// learn and cache its Turn-1 combos in the background for rematches and future duels.
	if activeDeck == nil && b.BotDeck != nil && cfg.DuelRule != 6 {
		PrewarmDeckCombosAsync(cfg.Root, cfg.Core, cfg.DB, b.BotDeck)
	}

	go b.readLoop(b.br)
	return b, nil
}

// NewBotBridgeFromConn attaches a BotBridge to an existing net.Conn and runs the handshake (used by tests).
func NewBotBridgeFromConn(ctx context.Context, conn net.Conn, cfg BotBridgeConfig, expectedPass string) (*BotBridge, error) {
	configureTCPConn(conn)
	br := bufio.NewReaderSize(conn, 16*1024)
	b := &BotBridge{
		conn:      conn,
		br:        br,
		doneCh:    make(chan struct{}),
		respCh:    make(chan []byte, 8),
		onLog:     cfg.OnLog,
		zoneCache: make(map[uint16][]byte, 12),
		compat:    NormalizeCoreKind(cfg.Core) == CoreYGOPro,
		duelRule:  cfg.DuelRule,
		BotName:   "EDOPBot",
	}
	if err := b.performHandshake(ctx, cfg, expectedPass); err != nil {
		b.Close()
		return nil, err
	}
	go b.readLoop(br)
	return b, nil
}

func acceptWithContext(ctx context.Context, ln net.Listener) (net.Conn, error) {
	if tcpLn, ok := ln.(*net.TCPListener); ok {
		if dl, has := ctx.Deadline(); has {
			_ = tcpLn.SetDeadline(dl)
		} else {
			_ = tcpLn.SetDeadline(time.Now().Add(20 * time.Second))
		}
		defer tcpLn.SetDeadline(time.Time{})
	}
	ch := make(chan struct {
		c   net.Conn
		err error
	}, 1)
	go func() {
		c, err := ln.Accept()
		ch <- struct {
			c   net.Conn
			err error
		}{c, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		return res.c, res.err
	}
}

func (b *BotBridge) performHandshake(ctx context.Context, cfg BotBridgeConfig, expectedPass string) error {
	if dl, has := ctx.Deadline(); has {
		_ = b.conn.SetDeadline(dl)
	} else {
		_ = b.conn.SetDeadline(time.Now().Add(25 * time.Second))
	}
	defer b.conn.SetDeadline(time.Time{})

	reader := b.reader()
	joined := false
	ready := false
	for !ready {
		proto, payload, err := readFrame(reader)
		if err != nil {
			return fmt.Errorf("edopbot handshake read failed: %w", err)
		}
		switch proto {
		case CTOSPlayerInfo:
			if name := decodeUTF16Z(payload); name != "" {
				b.BotName = name
			}
		case CTOSJoinGame:
			if expectedPass != "" && len(payload) >= 48 {
				gotPass := decodeUTF16Z(payload[8:48])
				if gotPass != expectedPass {
					return fmt.Errorf("edopbot password mismatch")
				}
			}
			startLP := uint32(cfg.StartLP)
			if startLP == 0 {
				startLP = 8000
			}
			startHand := cfg.StartHand
			if startHand <= 0 {
				startHand = 5
			}
			if startHand > 15 {
				startHand = 15
			}
			hostPayload := EncodeHostInfoWithRules(startLP, cfg.NoShuffle, cfg.DuelFlags, cfg.ForbiddenTypes, cfg.DuelRule)
			if NormalizeCoreKind(cfg.Core) == CoreYGOPro {
				hostPayload = EncodeClassicHostInfoWithRules(startLP, cfg.NoShuffle, cfg.DuelFlags, cfg.ForbiddenTypes, cfg.DuelRule)
			}
			hostPayload[16] = uint8(startHand)
			if err := b.sendFrame(STOCJoinGame, hostPayload); err != nil {
				return err
			}
			// Bot joins as duelist slot 1 (non-host)
			if err := b.sendFrame(STOCTypeChange, []byte{0x01}); err != nil {
				return err
			}
			// Announce human (slot 0) and bot (slot 1)
			pName := cfg.PlayerName
			if pName == "" {
				pName = "Duelist"
			}
			if err := b.sendPlayerEnter(pName, 0); err != nil {
				return err
			}
			if err := b.sendPlayerEnter(b.BotName, 1); err != nil {
				return err
			}
			// Mark human slot 0 ready
			if err := b.sendFrame(STOCHSPlayerChange, []byte{(0 << 4) | PlayerChangeReady}); err != nil {
				return err
			}
			joined = true
		case CTOSUpdateDeck:
			if d := DecodeUpdateDeck(payload, cfg.DB); d != nil {
				b.BotDeck = d
			}
		case CTOSHSReady:
			if !joined {
				continue
			}
			_ = b.sendFrame(STOCHSPlayerChange, []byte{(1 << 4) | PlayerChangeReady})
			ready = true
		}
	}

	// Start duel & run standard RPS / TP negotiation so edopbot's state machine advances cleanly.
	if err := b.sendFrame(STOCDuelStart, nil); err != nil {
		return err
	}
	if err := b.sendFrame(STOCSelectHand, nil); err != nil {
		return err
	}

	botHand := uint8(1)
	for {
		proto, payload, err := readFrame(reader)
		if err != nil {
			return fmt.Errorf("edopbot RPS read failed: %w", err)
		}
		if proto == CTOSHandResult && len(payload) >= 1 {
			botHand = payload[0]
			if botHand < 1 || botHand > 3 {
				botHand = 1
			}
			break
		}
	}

	// RPS rules in EDOPro: 1=Scissors, 2=Rock, 3=Paper (2 beats 1, 3 beats 2, 1 beats 3).
	beat := func(h uint8) uint8 { return (h % 3) + 1 }
	lose := func(h uint8) uint8 { return ((h + 1) % 3) + 1 }

	botWinsRPS := false
	switch cfg.GoFirstMode {
	case "second":
		botWinsRPS = true
	case "rps":
		var rb [1]byte
		_, _ = rand.Read(rb[:])
		botWinsRPS = (rb[0] & 1) == 1
	default: // "first"
		botWinsRPS = false
	}

	var humanHand uint8
	if botWinsRPS {
		humanHand = lose(botHand)
	} else {
		humanHand = beat(botHand)
	}
	// STOC_HAND_RESULT from bot's perspective: [botHand, humanHand]
	if err := b.sendFrame(stocHandResult, []byte{botHand, humanHand}); err != nil {
		return err
	}

	if botWinsRPS {
		if err := b.sendFrame(STOCSelectTP, nil); err != nil {
			return err
		}
		botChoseFirst := true
		for {
			proto, payload, err := readFrame(reader)
			if err != nil {
				return fmt.Errorf("edopbot TP read failed: %w", err)
			}
			if proto == CTOSTPResult && len(payload) >= 1 {
				botChoseFirst = payload[0] == 1
				break
			}
		}
		if botChoseFirst {
			b.BotTeam = 0
			b.PlayerTeam = 1
		} else {
			b.BotTeam = 1
			b.PlayerTeam = 0
		}
	} else {
		b.PlayerTeam = 0
		b.BotTeam = 1
	}

	return nil
}

func (b *BotBridge) sendPlayerEnter(name string, pos uint8) error {
	buf := make([]byte, 41)
	copy(buf[0:40], encodeUTF16Fixed(name, 20))
	buf[40] = pos
	return b.sendFrame(STOCHSPlayerEnter, buf)
}

func (b *BotBridge) reader() io.Reader {
	if b.br != nil {
		return b.br
	}
	return b.conn
}

func (b *BotBridge) readLoop(r io.Reader) {
	defer close(b.doneCh)
	for {
		proto, payload, err := readFrame(r)
		if err != nil {
			return
		}
		switch proto {
		case CTOSResponse:
			b.responses.Add(1)
			cp := append([]byte(nil), payload...)
			select {
			case b.respCh <- cp:
			default:
				// Drain stale response and push latest
				select {
				case <-b.respCh:
				default:
				}
				b.respCh <- cp
			}
		case CTOSSurrender, CTOSLeaveGame:
			return
		}
	}
}

// SendStartMsg sends MSG_START to edopbot with its assigned team perspective and core protocol format.
func (b *BotBridge) SendStartMsg(startLP uint32, deck0, extra0, deck1, extra1 uint16) error {
	b.mu.Lock()
	if b.zoneCache != nil {
		clear(b.zoneCache)
	}
	compat := b.compat
	duelRule := b.duelRule
	b.mu.Unlock()
	return b.SendGameMsg(MsgStart, startPayload(b.BotTeam, compat, duelRule, startLP, deck0, extra0, deck1, extra1))
}

// SendGameMsg wraps a duel message [msgType][payload...] in STOC_GAME_MSG.
func (b *BotBridge) SendGameMsg(msgType uint8, payload []byte) error {
	body := make([]byte, 1+len(payload))
	body[0] = msgType
	copy(body[1:], payload)
	return b.sendFrame(STOCGameMsg, body)
}

// SendUpdateData sends MSG_UPDATE_DATA with raw OCG_DuelQueryLocation bytes,
// skipping redundant loopback writes when the exact zone payload is unchanged.
func (b *BotBridge) SendUpdateData(player, loc uint8, rawQuery []byte) error {
	if len(rawQuery) == 0 {
		return nil
	}
	key := (uint16(player) << 8) | uint16(loc)
	b.mu.Lock()
	if b.zoneCache == nil {
		b.zoneCache = make(map[uint16][]byte, 12)
	}
	if prev, ok := b.zoneCache[key]; ok && bytes.Equal(prev, rawQuery) {
		b.mu.Unlock()
		return nil
	}
	b.zoneCache[key] = append(b.zoneCache[key][:0], rawQuery...)
	b.mu.Unlock()

	body := make([]byte, 3+len(rawQuery))
	body[0] = MsgUpdateData
	body[1] = player
	body[2] = loc
	copy(body[3:], rawQuery)
	return b.sendFrame(STOCGameMsg, body)
}

// ResponseCount returns how many CTOS_RESPONSE packets edopbot has sent on this bridge.
func (b *BotBridge) ResponseCount() uint64 { return b.responses.Load() }

// DrainResponses discards any buffered CTOS_RESPONSE packets so a stale reply cannot desync a later prompt.
func (b *BotBridge) DrainResponses() {
	if b == nil {
		return
	}
	for {
		select {
		case <-b.respCh:
		default:
			return
		}
	}
}

// WaitResponse waits for edopbot's next CTOS_RESPONSE packet up to timeout.
func (b *BotBridge) WaitResponse(timeout time.Duration) ([]byte, error) {
	return b.WaitResponseWithStop(timeout, nil)
}

// WaitResponseWithStop waits for edopbot's next CTOS_RESPONSE packet up to timeout,
// returning immediately if stopCh is closed (e.g. when the user exits Solo mid-think).
func (b *BotBridge) WaitResponseWithStop(timeout time.Duration, stopCh <-chan struct{}) ([]byte, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case resp := <-b.respCh:
		return resp, nil
	case <-b.doneCh:
		return nil, fmt.Errorf("edopbot disconnected")
	case <-stopCh:
		return nil, fmt.Errorf("session stopped")
	case <-timer.C:
		return nil, fmt.Errorf("edopbot response timed out after %v", timeout)
	}
}

// IsClosed reports whether the bridge or edopbot connection has closed.
func (b *BotBridge) IsClosed() bool {
	if b == nil {
		return true
	}
	select {
	case <-b.doneCh:
		return true
	default:
	}
	b.mu.Lock()
	c := b.closed
	b.mu.Unlock()
	return c
}

// Close shuts down the loopback socket and kills edopbot.exe cleanly via its Job Object.
func (b *BotBridge) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	conn := b.conn
	ln := b.listener
	job := b.job
	cmd := b.cmd
	b.listener = nil
	b.job = nil
	b.mu.Unlock()

	if conn != nil {
		// Bound the shutdown write and avoid racing active sendFrame writers.
		if b.writeMu.TryLock() {
			_ = conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
			_ = writeFrame(conn, STOCDuelEnd, nil)
			b.writeMu.Unlock()
		}
		_ = conn.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
	if job != nil {
		job.Close()
	} else if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (b *BotBridge) sendFrame(proto uint8, payload []byte) error {
	b.mu.Lock()
	closed := b.closed
	conn := b.conn
	b.mu.Unlock()
	if closed || conn == nil {
		return fmt.Errorf("bot bridge closed")
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return writeFrame(conn, proto, payload)
}

func writeFrame(w io.Writer, proto uint8, payload []byte) error {
	if len(payload) > int(^uint16(0))-1 {
		return fmt.Errorf("packet payload too large: %d bytes", len(payload))
	}
	pktLen := uint16(1 + len(payload))
	frame := make([]byte, 2+int(pktLen))
	binary.LittleEndian.PutUint16(frame[0:2], pktLen)
	frame[2] = proto
	copy(frame[3:], payload)
	_, err := w.Write(frame)
	return err
}

func readFrame(r io.Reader) (uint8, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	sz := int(binary.LittleEndian.Uint16(hdr[:]))
	if sz <= 0 {
		return 0, nil, fmt.Errorf("empty packet frame")
	}
	body := make([]byte, sz)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return body[0], body[1:], nil
}

func generateRandomPass(n int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n)
	for i := range out {
		out[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(out)
}

// maskDrawForOpponentCore masks hidden opponent draw card codes for either EDOPro or classic YGOPro.
func maskDrawForOpponentCore(payload []byte, core CoreKind) []byte {
	if NormalizeCoreKind(core) == CoreYGOPro {
		if len(payload) < 2 {
			return payload
		}
		out := append([]byte(nil), payload...)
		count := int(out[1])
		for i := 0; i < count && 2+(i+1)*4 <= len(out); i++ {
			binary.LittleEndian.PutUint32(out[2+i*4:], 0)
		}
		return out
	}
	if len(payload) < 5 {
		return payload
	}
	// Native EDOPro MSG_DRAW encodes each drawn card as 8 bytes (uint32 code + uint32 pos).
	out := append([]byte(nil), payload...)
	count := int(binary.LittleEndian.Uint32(out[1:5]))
	for i := 0; i < count && 5+(i+1)*8 <= len(out); i++ {
		binary.LittleEndian.PutUint32(out[5+i*8:], 0)
	}
	return out
}

// maskShuffleHandForOpponentCore masks card codes in opponent MSG_SHUFFLE_HAND packets.
func maskShuffleHandForOpponentCore(payload []byte, core CoreKind) []byte {
	if NormalizeCoreKind(core) == CoreYGOPro {
		if len(payload) < 2 {
			return payload
		}
		out := append([]byte(nil), payload...)
		count := int(out[1])
		for i := 0; i < count && 2+(i+1)*4 <= len(out); i++ {
			binary.LittleEndian.PutUint32(out[2+i*4:], 0)
		}
		return out
	}
	if len(payload) < 5 {
		return payload
	}
	// Native EDOPro MSG_SHUFFLE_HAND encodes each card as 4 bytes (uint32 code).
	out := append([]byte(nil), payload...)
	count := int(binary.LittleEndian.Uint32(out[1:5]))
	for i := 0; i < count && 5+(i+1)*4 <= len(out); i++ {
		binary.LittleEndian.PutUint32(out[5+i*4:], 0)
	}
	return out
}

// maskSetForOpponent clears the hidden card code in MSG_SET when the setter is not botTeam.
func maskSetForOpponent(payload []byte, botTeam uint8) []byte {
	if len(payload) < 5 || payload[4] == botTeam {
		return payload
	}
	out := append([]byte(nil), payload...)
	binary.LittleEndian.PutUint32(out[0:4], 0)
	return out
}

func isPublicMoveLoc(con, loc uint8, pos uint32, botTeam uint8) bool {
	if con == botTeam {
		return true
	}
	baseLoc := uint32(loc) &^ LocOverlay
	switch baseLoc {
	case LocGrave:
		return true
	case LocMZone, LocSZone, LocRemoved, LocExtra:
		return pos&(PosFaceUpAttack|PosFaceUpDefense) != 0
	default:
		return false
	}
}

// maskMoveForOpponentCore zeroes the card code in MSG_MOVE when both source and destination
// are hidden from botTeam (e.g. opponent drawing, setting from hand, or banishing face-down from deck).
func maskMoveForOpponentCore(payload []byte, botTeam uint8, core CoreKind) []byte {
	compat := NormalizeCoreKind(core) == CoreYGOPro
	minLen := 4 + 10 + 10
	if compat {
		minLen = 4 + 4 + 4
	}
	if len(payload) < minLen {
		return payload
	}
	var prevCon, prevLoc, currCon, currLoc uint8
	var prevPos, currPos uint32
	if compat {
		prevCon, prevLoc, prevPos = payload[4], payload[5], uint32(payload[7])
		currCon, currLoc, currPos = payload[8], payload[9], uint32(payload[11])
	} else {
		prevCon, prevLoc = payload[4], payload[5]
		prevPos = binary.LittleEndian.Uint32(payload[10:14])
		currCon, currLoc = payload[14], payload[15]
		currPos = binary.LittleEndian.Uint32(payload[20:24])
	}
	if isPublicMoveLoc(prevCon, prevLoc, prevPos, botTeam) || isPublicMoveLoc(currCon, currLoc, currPos, botTeam) {
		return payload
	}
	out := append([]byte(nil), payload...)
	binary.LittleEndian.PutUint32(out[0:4], 0)
	return out
}

// maskUpdateDataForOpponent strips private card fields from opponent face-down cards in
// raw MSG_UPDATE_DATA payloads for both classic YGOPro (bitfield) and EDOPro (TLV) cores.
func maskUpdateDataForOpponent(raw []byte, loc uint32, core CoreKind) []byte {
	if len(raw) == 0 || loc == LocGrave {
		return raw
	}
	if NormalizeCoreKind(core) == CoreYGOPro {
		return maskCompatUpdateDataForOpponent(raw)
	}
	return maskNativeUpdateDataForOpponent(raw)
}

func maskCompatUpdateDataForOpponent(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	pos := 0
	for pos+4 <= len(raw) {
		blockLen := int(binary.LittleEndian.Uint32(raw[pos : pos+4]))
		if blockLen <= 4 {
			out = append(out, raw[pos:pos+4]...)
			pos += 4
			continue
		}
		if pos+blockLen > len(raw) {
			out = append(out, raw[pos:]...)
			break
		}
		block := raw[pos : pos+blockLen]
		pos += blockLen
		if len(block) < 8 {
			out = append(out, block...)
			continue
		}
		flags := binary.LittleEndian.Uint32(block[4:8])
		off := 8
		if flags&0x1 != 0 {
			off += 4
		}
		var packedPos uint32
		hasPos := false
		if flags&0x2 != 0 && off+4 <= len(block) {
			packedPos = binary.LittleEndian.Uint32(block[off : off+4])
			hasPos = true
		}
		cardPos := (packedPos >> 24) & 0xff
		if hasPos && cardPos&(PosFaceDownAttack|PosFaceDownDefense) != 0 {
			var masked [12]byte
			binary.LittleEndian.PutUint32(masked[0:4], 12)
			binary.LittleEndian.PutUint32(masked[4:8], 0x2)
			binary.LittleEndian.PutUint32(masked[8:12], packedPos)
			out = append(out, masked[:]...)
		} else {
			out = append(out, block...)
		}
	}
	return out
}

func maskNativeUpdateDataForOpponent(raw []byte) []byte {
	const (
		qPosition uint32 = 0x2
		qEnd      uint32 = 0x80000000
	)
	hasPrefix := len(raw) >= 4 && int(binary.LittleEndian.Uint32(raw[0:4])) == len(raw)-4
	body := raw
	if hasPrefix {
		body = raw[4:]
	}
	var outBody []byte
	pos := 0
	for pos < len(body) {
		cardStart := pos
		if pos+2 > len(body) {
			outBody = append(outBody, body[pos:]...)
			break
		}
		chunkLen := int(binary.LittleEndian.Uint16(body[pos : pos+2]))
		pos += 2
		if chunkLen == 0 {
			outBody = append(outBody, body[cardStart:pos]...)
			continue
		}
		var posChunk []byte
		var cardPos uint32
		hasPos := false
		malformed := false
		for {
			if chunkLen < 4 || pos+chunkLen > len(body) {
				malformed = true
				pos = len(body)
				break
			}
			tag := binary.LittleEndian.Uint32(body[pos : pos+4])
			dataBuf := body[pos+4 : pos+chunkLen]
			if tag == qPosition && len(dataBuf) >= 4 {
				cardPos = binary.LittleEndian.Uint32(dataBuf[0:4])
				posChunk = body[pos-2 : pos+chunkLen]
				hasPos = true
			}
			pos += chunkLen
			if tag == qEnd {
				break
			}
			if pos+2 > len(body) {
				malformed = true
				pos = len(body)
				break
			}
			chunkLen = int(binary.LittleEndian.Uint16(body[pos : pos+2]))
			pos += 2
		}
		if !malformed && hasPos && cardPos&(PosFaceDownAttack|PosFaceDownDefense) != 0 {
			outBody = append(outBody, posChunk...)
			var endChunk [6]byte
			binary.LittleEndian.PutUint16(endChunk[0:2], 4)
			binary.LittleEndian.PutUint32(endChunk[2:6], qEnd)
			outBody = append(outBody, endChunk[:]...)
		} else {
			outBody = append(outBody, body[cardStart:pos]...)
		}
	}
	if !hasPrefix {
		return outBody
	}
	out := make([]byte, 4+len(outBody))
	binary.LittleEndian.PutUint32(out[0:4], uint32(len(outBody)))
	copy(out[4:], outBody)
	return out
}
