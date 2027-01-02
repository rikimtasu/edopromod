//go:build windows

package duel

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"edopromod/mygo-client/internal/data"
)

const (
	DUEL_MODE_MR5         uint64 = 0x2E800
	DUEL_MODE_MR4         uint64 = 0x26800
	DUEL_MODE_MR3         uint64 = 0x20800
	DUEL_PSEUDO_SHUFFLE   uint64 = 0x10
	DUEL_ATTACK_FIRST_TRN uint64 = 0x20

	ygoSizeSetcode = 16
	ygoSeedCount   = 8

	ygoProcessorWaiting uint32 = 0x10000000
	ygoProcessorEnd     uint32 = 0x20000000

	// Default YGOPro Master Rule 5 duel options bitmask (MASTER_RULE5 = 5 << 16).
	ygoDefaultDuelOptions uint32 = 5 << 16
)

// ygoCardData matches Fluorohydride/ygopro-core card_data.h (64-bit Windows C ABI).
type ygoCardData struct {
	Code       uint32
	Alias      uint32
	Setcode    [ygoSizeSetcode]uint16
	Type       uint32
	Level      uint32
	Attribute  uint32
	Race       uint32
	Attack     int32
	Defense    int32
	LScale     uint32
	RScale     uint32
	LinkMarker uint32
	RuleCode   uint32
}

var _ DuelEngine = (*YGOProDuel)(nil)

// YGOProCore dynamically loads Fluorohydride's ygopro-core DLL via pure-Go syscall (zero CGO).
type YGOProCore struct {
	dll              *syscall.LazyDLL
	pSetScriptReader *syscall.LazyProc
	pSetCardReader   *syscall.LazyProc
	pSetMsgHandler   *syscall.LazyProc
	pCreateDuelV2    *syscall.LazyProc
	pCreateDuel      *syscall.LazyProc
	pStartDuel       *syscall.LazyProc
	pEndDuel         *syscall.LazyProc
	pSetPlayerInfo   *syscall.LazyProc
	pGetLogMessage   *syscall.LazyProc
	pGetMessage      *syscall.LazyProc
	pProcess         *syscall.LazyProc
	pNewCard         *syscall.LazyProc
	pQueryFieldCard  *syscall.LazyProc
	pSetResponseI    *syscall.LazyProc
	pSetResponseB    *syscall.LazyProc
	pPreloadScript   *syscall.LazyProc
	callbacksWired   bool
	callbacksMu      sync.Mutex

	// PopMessages and QueryLocationRaw hold ygoCallMu until they copy out
	// the valid bytes. Reuse one native output buffer across search duels.
	output [0x10000]byte
}

type ygoCoreContext struct {
	core           *YGOProCore
	db             *data.CardDB
	scriptDirs     []string
	virtualScripts map[string][]byte
	scriptAllocs   map[string]uintptr
	scriptAllocMu  sync.Mutex
	onLog          func(string)
}

var (
	ygoCoreMu   sync.Mutex
	ygoCoreInst *YGOProCore

	// ygoCallMu serializes calls into Fluorohydride's global-callback C API so
	// concurrent YGOProDuel instances never clobber ygoActiveCtx mid-call.
	ygoCallMu sync.Mutex

	ygoActiveMu  sync.RWMutex
	ygoActiveCtx *ygoCoreContext

	ygoCBOnce         sync.Once
	ygoCBCardReader   uintptr
	ygoCBScriptReader uintptr
	ygoCBMsgHandler   uintptr

	kernel32DLL     = syscall.NewLazyDLL("kernel32.dll")
	pGetProcessHeap = kernel32DLL.NewProc("GetProcessHeap")
	pHeapAlloc      = kernel32DLL.NewProc("HeapAlloc")
	pHeapFree       = kernel32DLL.NewProc("HeapFree")
	processHeapOnce sync.Once
	processHeap     uintptr

	scriptCacheMu   sync.RWMutex
	scriptFileCache = map[string][]byte{} // fullPath -> raw lua bytes
)

// ShuffleDeckMain returns a cloned deck whose Main deck has been Fisher-Yates shuffled
// using crypto/rand before adding cards to ygopro-core.
func ShuffleDeckMain(deck *data.Deck) *data.Deck {
	if deck == nil {
		return nil
	}
	out := deck.Clone()
	n := len(out.Main)
	for i := n - 1; i > 0; i-- {
		r, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			continue
		}
		j := int(r.Int64())
		out.Main[i], out.Main[j] = out.Main[j], out.Main[i]
	}
	return out
}

func readCachedScriptFile(fullPath string) []byte {
	scriptCacheMu.RLock()
	raw, ok := scriptFileCache[fullPath]
	scriptCacheMu.RUnlock()
	if ok {
		return raw
	}
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return nil
	}
	scriptCacheMu.Lock()
	if len(scriptFileCache) > 8192 {
		scriptFileCache = make(map[string][]byte, 1024)
	}
	scriptFileCache[fullPath] = raw
	scriptCacheMu.Unlock()
	return raw
}

// WarmOCGCore preloads Fluorohydride's ygopro-core DLL and caches constant.lua / utility.lua
// in memory so the first duel starts quickly.
func WarmOCGCore(root string) {
	if root == "" {
		return
	}
	_, _ = LoadYGOProCore(root)
	dirs := resolveYGOProScriptDirs(root)
	ctx := &ygoCoreContext{scriptDirs: dirs}
	_ = ctx.readScript("constant.lua")
	_ = ctx.readScript("utility.lua")
	_ = ctx.readScript("procedure.lua")
}

func getProcessHeap() uintptr {
	processHeapOnce.Do(func() {
		processHeap, _, _ = pGetProcessHeap.Call()
	})
	return processHeap
}

// cNativePtr converts a C/Win32 heap or DLL address (outside Go's GC heap) into an unsafe.Pointer.
func cNativePtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func cStringToGo(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	raw := unsafe.Slice((*byte)(cNativePtr(ptr)), 512)
	for i, ch := range raw {
		if ch == 0 {
			return string(raw[:i])
		}
	}
	return string(raw)
}

func compactCards(in []*FieldCard) []*FieldCard {
	out := make([]*FieldCard, 0, len(in))
	for _, c := range in {
		if c != nil {
			c.Seq = len(out)
			out = append(out, c)
		}
	}
	return out
}

// FindYGOProCoreDLL searches for a Fluorohydride ygopro-core DLL under profiles/ygopro.
func FindYGOProCoreDLL(root string) string {
	candidates := []string{
		filepath.Join(root, "profiles", "ygopro", "ocgcore_ygopro64.dll"),
		filepath.Join(root, "profiles", "ygopro", "ocgcore64.dll"),
		filepath.Join(root, "profiles", "ygopro", "ocgcore.dll"),
		filepath.Join(root, "ocgcore_ygopro64.dll"),
		filepath.Join(root, "ocgcore_ygopro.dll"),
		filepath.Join(root, "ygopro-core.dll"),
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "profiles", "ygopro", "ocgcore_ygopro64.dll"),
			filepath.Join(exeDir, "profiles", "ygopro", "ocgcore64.dll"),
			filepath.Join(exeDir, "ocgcore_ygopro64.dll"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func HasYGOProCore(root string) bool {
	return FindYGOProCoreDLL(root) != "" && len(resolveYGOProScriptDirs(root)) > 0
}

// LoadYGOProCore dynamically loads Fluorohydride's ygopro-core DLL from root.
func LoadYGOProCore(root string) (*YGOProCore, error) {
	ygoCoreMu.Lock()
	defer ygoCoreMu.Unlock()
	dllPath := FindYGOProCoreDLL(root)
	if dllPath == "" {
		return nil, fmt.Errorf("Fluorohydride ygopro-core DLL not found under %s (expected ocgcore_ygopro64.dll or profiles/ygopro/ocgcore64.dll)", root)
	}
	if ygoCoreInst != nil {
		return ygoCoreInst, nil
	}
	core, err := loadYGOProCoreFromPath(dllPath)
	if err != nil {
		return nil, err
	}
	ygoCoreInst = core
	return core, nil
}

func loadYGOProCoreFromPath(dllPath string) (*YGOProCore, error) {
	if dirPtr, pErr := syscall.UTF16PtrFromString(filepath.Dir(dllPath)); pErr == nil {
		k32 := syscall.NewLazyDLL("kernel32.dll")
		_, _, _ = k32.NewProc("SetDllDirectoryW").Call(uintptr(unsafe.Pointer(dirPtr)))
	}
	dll := syscall.NewLazyDLL(dllPath)
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("failed loading %s: %w", dllPath, err)
	}
	return &YGOProCore{
		dll:              dll,
		pSetScriptReader: dll.NewProc("set_script_reader"),
		pSetCardReader:   dll.NewProc("set_card_reader"),
		pSetMsgHandler:   dll.NewProc("set_message_handler"),
		pCreateDuelV2:    dll.NewProc("create_duel_v2"),
		pCreateDuel:      dll.NewProc("create_duel"),
		pStartDuel:       dll.NewProc("start_duel"),
		pEndDuel:         dll.NewProc("end_duel"),
		pSetPlayerInfo:   dll.NewProc("set_player_info"),
		pGetLogMessage:   dll.NewProc("get_log_message"),
		pGetMessage:      dll.NewProc("get_message"),
		pProcess:         dll.NewProc("process"),
		pNewCard:         dll.NewProc("new_card"),
		pQueryFieldCard:  dll.NewProc("query_field_card"),
		pSetResponseI:    dll.NewProc("set_responsei"),
		pSetResponseB:    dll.NewProc("set_responseb"),
		pPreloadScript:   dll.NewProc("preload_script"),
	}, nil
}

func resolveYGOProScriptDirs(root string) []string {
	var dirs []string
	for _, cand := range []string{
		filepath.Join(root, "profiles", "ygopro", "script"),
		filepath.Join(root, "ygopro-scripts"),
		filepath.Join(root, "script-ygopro"),
	} {
		if st, err := os.Stat(filepath.Join(cand, "constant.lua")); err == nil && !st.IsDir() {
			dirs = append(dirs, cand)
		}
	}
	return dirs
}

func populateYGOCardData(out *ygoCardData, c *data.Card) {
	if out == nil {
		return
	}
	*out = ygoCardData{}
	if c == nil {
		return
	}
	out.Code = c.ID
	out.Alias = c.Alias
	out.Type = c.Type
	out.Level = c.Level()
	out.Attribute = c.Attribute
	out.Race = uint32(c.Race)
	out.Attack = c.ATK
	out.Defense = c.DEF
	out.LScale = c.LScale()
	out.RScale = c.RScale()
	if c.IsLink() {
		out.LinkMarker = uint32(c.DEF)
		out.Defense = 0
	}
	for i, sc := range c.SetcodeList() {
		if i >= ygoSizeSetcode {
			break
		}
		out.Setcode[i] = sc
	}
}

func (c *ygoCoreContext) allocScriptHeap(key string, raw []byte) uintptr {
	if c == nil || len(raw) == 0 {
		return 0
	}
	c.scriptAllocMu.Lock()
	defer c.scriptAllocMu.Unlock()
	if c.scriptAllocs == nil {
		c.scriptAllocs = make(map[string]uintptr, 32)
	}
	// Cache immutable script buffers per name+len so recursive Duel.LoadScript/dofile
	// never overwrites or frees an outer script buffer while Lua is still reading it.
	cacheKey := fmt.Sprintf("%s#%d", key, len(raw))
	if ptr, ok := c.scriptAllocs[cacheKey]; ok && ptr != 0 {
		return ptr
	}
	ptr, _, _ := pHeapAlloc.Call(getProcessHeap(), 0, uintptr(len(raw)))
	if ptr == 0 {
		return 0
	}
	dst := unsafe.Slice((*byte)(cNativePtr(ptr)), len(raw))
	copy(dst, raw)
	c.scriptAllocs[cacheKey] = ptr
	return ptr
}

func (c *ygoCoreContext) freeScriptAllocs() {
	if c == nil {
		return
	}
	c.scriptAllocMu.Lock()
	allocs := c.scriptAllocs
	c.scriptAllocs = nil
	c.scriptAllocMu.Unlock()
	heap := getProcessHeap()
	for _, ptr := range allocs {
		if ptr != 0 {
			pHeapFree.Call(heap, 0, ptr)
		}
	}
}

func (c *ygoCoreContext) readScript(name string) []byte {
	if name == "" {
		return nil
	}
	baseName := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	ygoActiveMu.RLock()
	if c.virtualScripts != nil {
		if raw, ok := c.virtualScripts[name]; ok {
			ygoActiveMu.RUnlock()
			return raw
		}
		if raw, ok := c.virtualScripts[baseName]; ok {
			ygoActiveMu.RUnlock()
			return raw
		}
	}
	ygoActiveMu.RUnlock()
	cleanName := strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
	cleanName = strings.TrimPrefix(cleanName, "script/")
	for _, dir := range c.scriptDirs {
		for _, rel := range []string{cleanName, baseName} {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if raw := readCachedScriptFile(p); len(raw) > 0 {
				return raw
			}
		}
	}
	return nil
}

func initYGOProCallbacks() {
	ygoCBOnce.Do(func() {
		ygoCBCardReader = syscall.NewCallback(func(code uintptr, outPtr uintptr) uintptr {
			ygoActiveMu.RLock()
			ctx := ygoActiveCtx
			ygoActiveMu.RUnlock()
			if outPtr == 0 {
				return 0
			}
			out := (*ygoCardData)(cNativePtr(outPtr))
			if ctx == nil || ctx.db == nil {
				*out = ygoCardData{}
				return 0
			}
			populateYGOCardData(out, ctx.db.Cards[uint32(code)])
			return 0
		})

		ygoCBScriptReader = syscall.NewCallback(func(namePtr uintptr, lenPtr uintptr) uintptr {
			if lenPtr != 0 {
				*(*int32)(cNativePtr(lenPtr)) = 0
			}
			ygoActiveMu.RLock()
			ctx := ygoActiveCtx
			ygoActiveMu.RUnlock()
			if ctx == nil || namePtr == 0 {
				return 0
			}
			name := cStringToGo(namePtr)
			raw := ctx.readScript(name)
			if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
				raw = raw[3:]
			}
			if len(raw) == 0 {
				return 0
			}
			bufPtr := ctx.allocScriptHeap(name, raw)
			if bufPtr == 0 {
				return 0
			}
			if lenPtr != 0 {
				*(*int32)(cNativePtr(lenPtr)) = int32(len(raw))
			}
			return bufPtr
		})

		ygoCBMsgHandler = syscall.NewCallback(func(pduel uintptr, msgType uintptr) uintptr {
			ygoActiveMu.RLock()
			ctx := ygoActiveCtx
			ygoActiveMu.RUnlock()
			if ctx == nil || ctx.onLog == nil || ctx.core == nil || pduel == 0 {
				return 0
			}
			var logBuf [256]byte
			ctx.core.pGetLogMessage.Call(pduel, uintptr(unsafe.Pointer(&logBuf[0])))
			msg := strings.TrimSpace(cStringToGo(uintptr(unsafe.Pointer(&logBuf[0]))))
			if msg != "" {
				ctx.onLog(msg)
			}
			return 0
		})
	})
}

func (y *YGOProCore) ensureCallbacks() {
	y.callbacksMu.Lock()
	defer y.callbacksMu.Unlock()
	if y.callbacksWired {
		return
	}
	initYGOProCallbacks()
	y.pSetCardReader.Call(ygoCBCardReader)
	y.pSetScriptReader.Call(ygoCBScriptReader)
	y.pSetMsgHandler.Call(ygoCBMsgHandler)
	y.callbacksWired = true
}

// YGOProDuel wraps an active Fluorohydride ygopro-core duel handle and implements DuelEngine.
type YGOProDuel struct {
	mu      sync.Mutex
	core    *YGOProCore
	handle  uintptr
	options uint32
	ctx     *ygoCoreContext
}

// NewDuel creates a Fluorohydride ygopro-core duel with default Master Rule 5 options.
func (y *YGOProCore) NewDuel(root string, db *data.CardDB, startLP uint32, onLog func(string)) (*YGOProDuel, error) {
	return y.NewDuelWithOptions(root, db, ygoDefaultDuelOptions, startLP, 5, 1, onLog)
}

// NewDuelWithOptions creates a Fluorohydride ygopro-core duel with custom options and player parameters.
func (y *YGOProCore) NewDuelWithOptions(root string, db *data.CardDB, options uint32, startLP, startHand, drawCount uint32, onLog func(string)) (*YGOProDuel, error) {
	var seeds [ygoSeedCount]uint32
	var rb [ygoSeedCount * 4]byte
	_, _ = rand.Read(rb[:])
	for i := 0; i < ygoSeedCount; i++ {
		seeds[i] = binary.LittleEndian.Uint32(rb[i*4:])
		if seeds[i] == 0 {
			seeds[i] = uint32(i + 1337)
		}
	}
	return y.NewDuelWithSeeds(root, db, seeds, options, startLP, startHand, drawCount, onLog)
}

// NewDuelWithSeeds creates a Fluorohydride ygopro-core duel using an explicit 8-word MT19937 seed sequence
// (required for deterministic YRP2 replay playback).
func (y *YGOProCore) NewDuelWithSeeds(root string, db *data.CardDB, seeds [ygoSeedCount]uint32, options uint32, startLP, startHand, drawCount uint32, onLog func(string)) (*YGOProDuel, error) {
	dirs := resolveYGOProScriptDirs(root)
	if len(dirs) == 0 {
		return nil, fmt.Errorf("missing Fluorohydride scripts under profiles/ygopro/script")
	}
	y.ensureCallbacks()

	if startLP == 0 {
		startLP = 8000
	}
	if options == 0 {
		options = ygoDefaultDuelOptions
	}

	ctx := &ygoCoreContext{
		core:           y,
		db:             db,
		scriptDirs:     dirs,
		virtualScripts: map[string][]byte{},
		onLog:          onLog,
	}

	ygoCallMu.Lock()
	ygoActiveMu.Lock()
	prevCtx := ygoActiveCtx
	ygoActiveCtx = ctx
	ygoActiveMu.Unlock()

	var handle uintptr
	if err := y.pCreateDuelV2.Find(); err == nil {
		handle, _, _ = y.pCreateDuelV2.Call(uintptr(unsafe.Pointer(&seeds[0])))
	} else {
		handle, _, _ = y.pCreateDuel.Call(uintptr(seeds[0]))
	}
	if handle == 0 {
		ygoActiveMu.Lock()
		ygoActiveCtx = prevCtx
		ygoActiveMu.Unlock()
		ygoCallMu.Unlock()
		ctx.freeScriptAllocs()
		return nil, fmt.Errorf("Fluorohydride create_duel failed")
	}

	y.pSetPlayerInfo.Call(handle, 0, uintptr(startLP), uintptr(startHand), uintptr(drawCount))
	y.pSetPlayerInfo.Call(handle, 1, uintptr(startLP), uintptr(startHand), uintptr(drawCount))
	ygoCallMu.Unlock()

	return &YGOProDuel{
		core:    y,
		handle:  handle,
		options: options,
		ctx:     ctx,
	}, nil
}

// NewDuelWithLegacySeed creates a Fluorohydride ygopro-core duel using a 32-bit legacy seed
// (for classic YGOPro .yrp YRP1 replay playback).
func (y *YGOProCore) NewDuelWithLegacySeed(root string, db *data.CardDB, seed uint32, options uint32, startLP, startHand, drawCount uint32, onLog func(string)) (*YGOProDuel, error) {
	dirs := resolveYGOProScriptDirs(root)
	if len(dirs) == 0 {
		return nil, fmt.Errorf("missing Fluorohydride scripts under profiles/ygopro/script")
	}
	y.ensureCallbacks()

	if startLP == 0 {
		startLP = 8000
	}
	if options == 0 {
		options = ygoDefaultDuelOptions
	}

	ctx := &ygoCoreContext{
		core:           y,
		db:             db,
		scriptDirs:     dirs,
		virtualScripts: map[string][]byte{},
		onLog:          onLog,
	}

	ygoCallMu.Lock()
	ygoActiveMu.Lock()
	prevCtx := ygoActiveCtx
	ygoActiveCtx = ctx
	ygoActiveMu.Unlock()

	handle, _, _ := y.pCreateDuel.Call(uintptr(seed))
	if handle == 0 {
		ygoActiveMu.Lock()
		ygoActiveCtx = prevCtx
		ygoActiveMu.Unlock()
		ygoCallMu.Unlock()
		ctx.freeScriptAllocs()
		return nil, fmt.Errorf("Fluorohydride create_duel failed")
	}

	y.pSetPlayerInfo.Call(handle, 0, uintptr(startLP), uintptr(startHand), uintptr(drawCount))
	y.pSetPlayerInfo.Call(handle, 1, uintptr(startLP), uintptr(startHand), uintptr(drawCount))
	ygoCallMu.Unlock()

	return &YGOProDuel{
		core:    y,
		handle:  handle,
		options: options,
		ctx:     ctx,
	}, nil
}

// NewPuzzleDuel runs a YGOPro .lua puzzle script natively on Fluorohydride's ygopro-core DLL.
func (y *YGOProCore) NewPuzzleDuel(root string, db *data.CardDB, scriptPath string, onLog func(string)) (*YGOProDuel, error) {
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("read puzzle script: %w", err)
	}
	yd, err := y.NewDuelWithOptions(root, db, ygoDefaultDuelOptions, 8000, 0, 1, onLog)
	if err != nil {
		return nil, err
	}
	if !yd.LoadScriptBytes(raw, filepath.Base(scriptPath)) {
		yd.Close()
		return nil, fmt.Errorf("failed executing puzzle script %s", filepath.Base(scriptPath))
	}
	return yd, nil
}

// CompatMode reports true because Fluorohydride ygopro-core emits classic YGOPro/SrvPro wire format.
func (yd *YGOProDuel) CompatMode() bool { return true }

func (yd *YGOProDuel) bindActiveLocked() {
	ygoActiveMu.Lock()
	ygoActiveCtx = yd.ctx
	ygoActiveMu.Unlock()
}

func (yd *YGOProDuel) AddDeck(team uint8, deck *data.Deck) {
	if yd == nil || deck == nil {
		return
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return
	}
	ygoCallMu.Lock()
	defer ygoCallMu.Unlock()
	yd.bindActiveLocked()
	for i := len(deck.Main) - 1; i >= 0; i-- {
		yd.core.pNewCard.Call(
			yd.handle,
			uintptr(deck.Main[i]),
			uintptr(team),
			uintptr(team),
			uintptr(LocDeck),
			0,
			uintptr(PosFaceDownDefense),
		)
	}
	for i := len(deck.Extra) - 1; i >= 0; i-- {
		yd.core.pNewCard.Call(
			yd.handle,
			uintptr(deck.Extra[i]),
			uintptr(team),
			uintptr(team),
			uintptr(LocExtra),
			0,
			uintptr(PosFaceDownDefense),
		)
	}
}

func (yd *YGOProDuel) Start() {
	if yd == nil {
		return
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return
	}
	ygoCallMu.Lock()
	defer ygoCallMu.Unlock()
	yd.bindActiveLocked()
	yd.core.pStartDuel.Call(yd.handle, uintptr(yd.options))
}

func translateYGOProProcessStatus(raw uint32) int {
	if raw&ygoProcessorEnd != 0 {
		return OCG_DUEL_STATUS_END
	}
	if raw&ygoProcessorWaiting != 0 {
		return OCG_DUEL_STATUS_AWAITING
	}
	return OCG_DUEL_STATUS_CONTINUE
}

func (yd *YGOProDuel) Process() int {
	if yd == nil {
		return OCG_DUEL_STATUS_END
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return OCG_DUEL_STATUS_END
	}
	ygoCallMu.Lock()
	defer ygoCallMu.Unlock()
	yd.bindActiveLocked()
	r, _, _ := yd.core.pProcess.Call(yd.handle)
	return translateYGOProProcessStatus(uint32(r))
}

// splitYGOProMessages splits a concatenated Fluorohydride get_message() buffer into
// individual RawPackets, mirroring SingleDuel::Analyze in ygopro-room/gframe/single_duel.cpp.
func splitYGOProMessages(buf []byte) []RawPacket {
	var pkts []RawPacket
	pos := 0
	n := len(buf)
	for pos < n {
		msgType := buf[pos]
		p := pos + 1
		end := -1
		switch msgType {
		case MsgRetry, MsgSummoned, MsgSpSummoned, 65 /* MSG_FLIPSUMMONED */, MsgChainEnd,
			MsgAttackDisabled, 113 /* MSG_DAMAGE_STEP_START */, 114 /* MSG_DAMAGE_STEP_END */,
			37 /* MSG_REVERSE_DECK */:
			end = p
		case MsgShuffleDeck, 34 /* MSG_REFRESH_DECK */, MsgSwapGraveDeck, MsgNewTurn,
			MsgChained, MsgChainSolving, MsgChainSolved, MsgChainNegated, MsgChainDisabled,
			MsgRockPaperScissors, MsgHandRes:
			end = p + 1
		case MsgWin, MsgNewPhase:
			end = p + 2
		case MsgFieldDisabled, MsgUnequip, 170 /* MSG_MATCH_KILL */:
			end = p + 4
		case MsgSelectYesNo, MsgDamage, MsgRecover, MsgLPUpdate, MsgPayLPCost:
			end = p + 5
		case MsgHint, MsgSelectPlace, MsgSelectDisfield, MsgSelectPosition,
			38 /* MSG_DECK_TOP */, MsgAnnounceRace, MsgAnnounceAttrib, 165 /* MSG_PLAYER_HINT */:
			end = p + 6
		case MsgAddCounter, MsgRemoveCounter:
			end = p + 7
		case MsgSet, MsgSummoning, MsgSpSummoning, MsgFlipSummoning,
			MsgEquip, MsgCardTarget, MsgCancelTarget, MsgAttack, MsgMissedEffect:
			end = p + 8
		case MsgPosChange, 160 /* MSG_CARD_HINT */:
			end = p + 9
		case MsgSelectEffectYN:
			end = p + 13
		case MsgMove, MsgSwap, MsgChaining:
			end = p + 16
		case MsgBattle:
			end = p + 26
		case MsgSelectBattleCmd:
			if p+2 <= n {
				q := p + 1
				c1 := int(buf[q])
				q += 1 + c1*11
				if q < n {
					c2 := int(buf[q])
					q += 1 + c2*8 + 2
					end = q
				}
			}
		case MsgSelectIdleCmd:
			if p+1 <= n {
				q := p + 1
				ok := true
				for i := 0; i < 5; i++ {
					if q >= n {
						ok = false
						break
					}
					cnt := int(buf[q])
					q += 1 + cnt*7
				}
				if ok && q < n {
					cnt := int(buf[q])
					q += 1 + cnt*11 + 3
					end = q
				}
			}
		case MsgSelectOption, MsgAnnounceCard, MsgAnnounceNumber:
			if p+2 <= n {
				cnt := int(buf[p+1])
				end = p + 2 + cnt*4
			}
		case MsgSelectCard, MsgSelectTribute:
			if p+5 <= n {
				cnt := int(buf[p+4])
				end = p + 5 + cnt*8
			}
		case MsgSelectUnselect:
			if p+6 <= n {
				q := p + 5
				c1 := int(buf[q])
				q += 1 + c1*8
				if q < n {
					c2 := int(buf[q])
					q += 1 + c2*8
					end = q
				}
			}
		case MsgSelectChain:
			if p+2 <= n {
				cnt := int(buf[p+1])
				end = p + 2 + 9 + cnt*14
			}
		case MsgSelectCounter:
			if p+6 <= n {
				cnt := int(buf[p+5])
				end = p + 6 + cnt*9
			}
		case MsgSelectSum:
			// Classic mode, player, uint32 target, min and max precede the two
			// counted lists of 11-byte materials.
			if p+9 <= n {
				q := p + 8
				c1 := int(buf[q])
				q += 1 + c1*11
				if q < n {
					c2 := int(buf[q])
					q += 1 + c2*11
					end = q
				}
			}
		case MsgSortCard, MsgSortChain, MsgConfirmDeckTop, MsgConfirmExtraTop:
			if p+2 <= n {
				cnt := int(buf[p+1])
				end = p + 2 + cnt*7
			}
		case MsgConfirmCards:
			if p+3 <= n {
				cnt := int(buf[p+2])
				end = p + 3 + cnt*7
			}
		case MsgShuffleHand, MsgShuffleExtra, MsgDraw, MsgCardSelected, MsgRandomSelected:
			if p+2 <= n {
				cnt := int(buf[p+1])
				end = p + 2 + cnt*4
			}
		case MsgBecomeTarget:
			if p+1 <= n {
				cnt := int(buf[p])
				end = p + 1 + cnt*4
			}
		case MsgShuffleSetCard:
			if p+2 <= n {
				cnt := int(buf[p+1])
				end = p + 2 + cnt*8
			}
		case MsgTossCoin, MsgTossDice:
			if p+2 <= n {
				cnt := int(buf[p+1])
				end = p + 2 + cnt
			}
		}
		if end < p || end > n {
			// Unknown or truncated trailing message: deliver remaining bytes as one packet.
			end = n
		}
		payload := make([]byte, end-p)
		copy(payload, buf[p:end])
		pkts = append(pkts, RawPacket{Type: msgType, Data: payload})
		pos = end
	}
	return pkts
}

func (yd *YGOProDuel) PopMessages() []RawPacket {
	if yd == nil {
		return nil
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return nil
	}
	ygoCallMu.Lock()
	defer ygoCallMu.Unlock()
	yd.bindActiveLocked()
	buf := &yd.core.output
	r, _, _ := yd.core.pGetMessage.Call(yd.handle, uintptr(unsafe.Pointer(&buf[0])))
	n := int(int32(r))
	if n <= 0 || n > len(buf) {
		return nil
	}
	return splitYGOProMessages(buf[:n])
}

func (yd *YGOProDuel) SetResponse(resp []byte) {
	if yd == nil {
		return
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return
	}
	// Fluorohydride duel::set_responseb copies SIZE_RETURN_VALUE (256) bytes.
	var buf [256]byte
	copy(buf[:], resp)
	yd.core.pSetResponseB.Call(yd.handle, uintptr(unsafe.Pointer(&buf[0])))
}

func (yd *YGOProDuel) SetResponseInt(v int32) {
	if yd == nil {
		return
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return
	}
	yd.core.pSetResponseI.Call(yd.handle, uintptr(v))
}

func (yd *YGOProDuel) LoadScriptBytes(raw []byte, name string) bool {
	if yd == nil || len(raw) == 0 || name == "" {
		return false
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return false
	}
	ygoCallMu.Lock()
	defer ygoCallMu.Unlock()
	ygoActiveMu.Lock()
	if yd.ctx.virtualScripts == nil {
		yd.ctx.virtualScripts = map[string][]byte{}
	}
	cp := append([]byte(nil), raw...)
	yd.ctx.virtualScripts[name] = cp
	ygoActiveCtx = yd.ctx
	ygoActiveMu.Unlock()

	nb := append([]byte(name), 0)
	r, _, _ := yd.core.pPreloadScript.Call(yd.handle, uintptr(unsafe.Pointer(&nb[0])))
	return r != 0
}

func (yd *YGOProDuel) QueryLocationRaw(rawTeam uint8, loc uint32, flags uint32) []byte {
	if yd == nil || yd.core == nil || yd.core.pQueryFieldCard == nil {
		return nil
	}
	yd.mu.Lock()
	defer yd.mu.Unlock()
	if yd.handle == 0 {
		return nil
	}
	if flags == 0 {
		flags = DefaultBotQueryFlags
	}
	ygoCallMu.Lock()
	defer ygoCallMu.Unlock()
	yd.bindActiveLocked()
	buf := &yd.core.output
	r, _, _ := yd.core.pQueryFieldCard.Call(
		yd.handle,
		uintptr(rawTeam),
		uintptr(uint8(loc)),
		uintptr(flags),
		uintptr(unsafe.Pointer(&buf[0])),
		0, // use_cache = 0
	)
	n := int(int32(r))
	if n <= 0 || n > len(buf) {
		return nil
	}
	out := make([]byte, n)
	copy(out, buf[:n])
	return out
}

func (yd *YGOProDuel) SyncFromCore(st *DuelState) {
	if yd == nil || st == nil {
		return
	}
	yd.mu.Lock()
	active := yd.handle != 0
	yd.mu.Unlock()
	if !active {
		return
	}
	const qFlags uint32 = 0x1 | 0x2 | 0x10 | 0x20 | 0x100 | 0x200 | 0x10000 | 0x20000 | 0x100000 | 0x200000 | 0x400000

	queryLoc := func(rawTeam uint8, loc uint32) []*FieldCard {
		raw := yd.QueryLocationRaw(rawTeam, loc, qFlags)
		if len(raw) == 0 {
			return nil
		}
		mapped := st.mapPlayer(rawTeam)
		cards := st.parseCompatQueryList(mapped, loc, raw)
		for _, fc := range cards {
			if fc == nil {
				continue
			}
			fc.ApplyStatusFlags(st.DB)
			if !st.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) {
				st.MaskHiddenOpponentCard(fc)
			} else if fc.Code != 0 && (fc.ATK == -2 || fc.DEF == -2) {
				st.fillStats(fc)
			}
		}
		return cards
	}

	for rawTeam := uint8(0); rawTeam < 2; rawTeam++ {
		p := st.mapPlayer(rawTeam)
		mCards := queryLoc(rawTeam, LocMZone)
		for i := range st.MZone[p] {
			st.MZone[p][i] = nil
		}
		for i, fc := range mCards {
			if i < len(st.MZone[p]) && fc != nil && (fc.Code != 0 || fc.Pos != 0) {
				st.MZone[p][i] = fc
			}
		}
		sCards := queryLoc(rawTeam, LocSZone)
		for i := range st.SZone[p] {
			st.SZone[p][i] = nil
		}
		for i, fc := range sCards {
			if i < len(st.SZone[p]) && fc != nil && (fc.Code != 0 || fc.Pos != 0) {
				st.SZone[p][i] = fc
			}
		}
		st.Hand[p] = compactCards(queryLoc(rawTeam, LocHand))
		st.Grave[p] = compactCards(queryLoc(rawTeam, LocGrave))
		st.Removed[p] = compactCards(queryLoc(rawTeam, LocRemoved))
		st.Extra[p] = compactCards(queryLoc(rawTeam, LocExtra))
		st.ExtraCount[p] = len(st.Extra[p])
		st.DeckCount[p] = len(compactCards(queryLoc(rawTeam, LocDeck)))
	}
}

func (yd *YGOProDuel) Close() {
	if yd == nil {
		return
	}
	yd.mu.Lock()
	if yd.handle != 0 {
		ygoCallMu.Lock()
		yd.bindActiveLocked()
		yd.core.pEndDuel.Call(yd.handle)
		ygoCallMu.Unlock()
		yd.handle = 0
	}
	yd.mu.Unlock()
	ygoActiveMu.Lock()
	if ygoActiveCtx == yd.ctx {
		ygoActiveCtx = nil
	}
	ygoActiveMu.Unlock()
	if yd.ctx != nil {
		yd.ctx.freeScriptAllocs()
	}
}

// ygoDuelOptionsFromFlags translates duel rule flags into Fluorohydride ygopro-core uint32 options.
func ygoDuelOptionsFromFlags(flags uint64) uint32 {
	var opts uint32
	noShuffle := flags &^ DUEL_PSEUDO_SHUFFLE
	goatFlags, _ := data.HostMasterRuleFlags("GOAT")
	edisonFlags, _ := data.HostMasterRuleFlags("Edison")
	mr1Flags, _ := data.HostMasterRuleFlags("MR1")
	mr2Flags, _ := data.HostMasterRuleFlags("MR2")
	isRetroPreset := false
	switch noShuffle {
	case mr1Flags, edisonFlags, goatFlags:
		opts = 1 << 16
		isRetroPreset = true
	case mr2Flags:
		opts = 2 << 16
		isRetroPreset = true
	default:
		switch flags &^ (DUEL_PSEUDO_SHUFFLE | DUEL_ATTACK_FIRST_TRN) {
		case DUEL_MODE_MR4:
			opts = 4 << 16
		case DUEL_MODE_MR3:
			opts = 3 << 16
		default:
			opts = ygoDefaultDuelOptions
		}
	}
	if flags&DUEL_PSEUDO_SHUFFLE != 0 {
		opts |= uint32(DUEL_PSEUDO_SHUFFLE)
	}
	if !isRetroPreset && flags&DUEL_ATTACK_FIRST_TRN != 0 {
		opts |= uint32(DUEL_ATTACK_FIRST_TRN)
	}
	return opts
}

// NewLocalDuelEngine creates a local DuelEngine backed by Fluorohydride's ygopro-core DLL.
func NewLocalDuelEngine(
	kind CoreKind,
	root string,
	db *data.CardDB,
	flags uint64,
	startLP, startHand, drawCount uint32,
	onLog func(string),
) (DuelEngine, error) {
	core, err := LoadYGOProCore(root)
	if err != nil {
		return nil, err
	}
	return core.NewDuelWithOptions(root, db, ygoDuelOptionsFromFlags(flags), startLP, startHand, drawCount, onLog)
}
