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
)

var _ DuelEngine = (*NativeDuel)(nil)

// C-ABI structs matching subprojects/ocgcore/ocgapi_types.h (64-bit Windows ABI).
type ocgCardData struct {
	Code       uint32
	Alias      uint32
	Setcodes   *uint16
	Type       uint32
	Level      uint32
	Attribute  uint32
	_pad0      uint32
	Race       uint64
	Attack     int32
	Defense    int32
	LScale     uint32
	RScale     uint32
	LinkMarker uint32
	_pad1      uint32
}

type ocgPlayer struct {
	StartingLP        uint32
	StartingDrawCount uint32
	DrawCountPerTurn  uint32
}

type ocgDuelOptions struct {
	Seed                  [4]uint64
	Flags                 uint64
	Team1                 ocgPlayer
	Team2                 ocgPlayer
	CardReader            uintptr
	Payload1              uintptr
	ScriptReader          uintptr
	Payload2              uintptr
	LogHandler            uintptr
	Payload3              uintptr
	CardReaderDone        uintptr
	Payload4              uintptr
	EnableUnsafeLibraries uint8
	_pad                  [7]byte
}

type ocgNewCardInfo struct {
	Team    uint8
	Duelist uint8
	_pad0   uint16
	Code    uint32
	Con     uint8
	_pad1   [3]byte
	Loc     uint32
	Seq     uint32
	Pos     uint32
}

// OCGCore dynamically loads ocgcore.dll via pure-Go syscall (zero CGO, subprojects/ocgcore untouched).
type ocgQueryInfo struct {
	Flags      uint32
	Con        uint8
	_pad       [3]byte
	Loc        uint32
	Seq        uint32
	OverlaySeq uint32
}

type OCGCore struct {
	dll             *syscall.LazyDLL
	pGetVersion     *syscall.LazyProc
	pCreateDuel     *syscall.LazyProc
	pDestroyDuel    *syscall.LazyProc
	pDuelNewCard    *syscall.LazyProc
	pStartDuel      *syscall.LazyProc
	pDuelProcess    *syscall.LazyProc
	pDuelGetMessage *syscall.LazyProc
	pDuelSetResp    *syscall.LazyProc
	pLoadScript     *syscall.LazyProc
	pQueryLocation  *syscall.LazyProc
}

var (
	ocgOnce sync.Once
	ocgInst *OCGCore
	ocgErr  error

	activeCoresMu sync.RWMutex
	activeCores           = map[uintptr]*coreContext{}
	nextCoreID    uintptr = 1

	cbOnce           sync.Once
	cbCardReader     uintptr
	cbCardReaderDone uintptr
	cbScriptReader   uintptr
	cbLogHandler     uintptr

	kernel32DLL     = syscall.NewLazyDLL("kernel32.dll")
	pGetProcessHeap = kernel32DLL.NewProc("GetProcessHeap")
	pHeapAlloc      = kernel32DLL.NewProc("HeapAlloc")
	pHeapFree       = kernel32DLL.NewProc("HeapFree")
	processHeapOnce sync.Once
	processHeap     uintptr

	scriptCacheMu   sync.RWMutex
	scriptDirIndex  = map[string]map[string]string{} // baseDir -> filename -> full path
	scriptFileCache = map[string][]byte{}            // fullPath -> raw lua bytes
)

var scriptSubfolders = []string{"", "official", "pre-release", "unofficial", "pre-errata", "rush"}

// ShuffleDeckMain returns a cloned deck whose Main deck has been Fisher-Yates shuffled
// using crypto/rand (matching vanilla EDOPro's host-side std::shuffle before OCG_DuelNewCard).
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

func resolveScriptDirs(root string) []string {
	var dirs []string
	for _, cand := range []string{
		filepath.Join(root, "repositories", "delta-bagooska", "script"),
		filepath.Join(root, "script"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			dirs = append(dirs, cand)
		}
	}
	return dirs
}

func getScriptDirIndex(base string) map[string]string {
	scriptCacheMu.RLock()
	idx, ok := scriptDirIndex[base]
	scriptCacheMu.RUnlock()
	if ok {
		return idx
	}
	built := make(map[string]string, 2048)
	// Populate in priority order: earlier subfolders win.
	for _, sub := range scriptSubfolders {
		dir := base
		if sub != "" {
			dir = filepath.Join(base, sub)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if _, exists := built[name]; !exists {
				built[name] = filepath.Join(dir, name)
			}
		}
	}
	scriptCacheMu.Lock()
	if existing, exists := scriptDirIndex[base]; exists {
		scriptCacheMu.Unlock()
		return existing
	}
	scriptDirIndex[base] = built
	scriptCacheMu.Unlock()
	return built
}

func readCachedScriptFile(fullPath string) []byte {
	scriptCacheMu.RLock()
	raw, ok := scriptFileCache[fullPath]
	scriptCacheMu.RUnlock()
	if ok {
		return raw
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil
	}
	scriptCacheMu.Lock()
	if len(scriptFileCache) > 8192 {
		scriptFileCache = make(map[string][]byte, 1024)
	}
	scriptFileCache[fullPath] = data
	scriptCacheMu.Unlock()
	return data
}

// WarmOCGCore preloads ocgcore64.dll, indexes Lua script directories, and caches
// constant.lua / utility.lua in memory so the first duel starts in ~10-20ms.
func WarmOCGCore(root string) {
	if root == "" {
		return
	}
	_, _ = LoadOCGCore(root)
	dirs := resolveScriptDirs(root)
	ctx := &coreContext{scriptDirs: dirs}
	for _, base := range dirs {
		_ = getScriptDirIndex(base)
	}
	_ = ctx.readScript("constant.lua")
	_ = ctx.readScript("utility.lua")
}

func getProcessHeap() uintptr {
	processHeapOnce.Do(func() {
		processHeap, _, _ = pGetProcessHeap.Call()
	})
	return processHeap
}

// cNativePtr converts a C/Win32 heap or ocgcore.dll address (outside Go's GC heap) into an unsafe.Pointer.
func cNativePtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func cAllocSetcodes(scs []uint16) *uint16 {
	if len(scs) == 0 {
		return nil
	}
	n := len(scs)
	if n > 16 {
		n = 16
	}
	// Allocate null-terminated uint16 array on Windows process heap so C owns a stable non-Go pointer.
	const heapZeroMemory = 0x00000008
	ptr, _, _ := pHeapAlloc.Call(getProcessHeap(), heapZeroMemory, uintptr((n+1)*2))
	if ptr == 0 {
		return nil
	}
	p := (*uint16)(cNativePtr(ptr))
	slice := unsafe.Slice(p, n+1)
	copy(slice[:n], scs[:n])
	slice[n] = 0
	return p
}

func cFreeSetcodes(ptr *uint16) {
	if ptr == nil {
		return
	}
	pHeapFree.Call(getProcessHeap(), 0, uintptr(unsafe.Pointer(ptr)))
}

type coreContext struct {
	core       *OCGCore
	db         *data.CardDB
	scriptDirs []string
	onLog      func(string)
}

func FindOCGCoreDLL(root string) string {
	candidates := []string{
		filepath.Join(root, "ocgcore64.dll"),
		filepath.Join(root, "..", "ocgcore64.dll"),
		filepath.Join(root, "..", "ocgcore-x64", "libocgcore.dll"),
		filepath.Join(root, "libocgcore.dll"),
		filepath.Join(root, "ocgcore.dll"),
		filepath.Join(root, "repositories", "delta-bagooska", "bin", "ocgcore.dll"),
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append([]string{
			filepath.Join(exeDir, "ocgcore64.dll"),
			filepath.Join(exeDir, "libocgcore.dll"),
		}, candidates...)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func LoadOCGCore(root string) (*OCGCore, error) {
	ocgOnce.Do(func() {
		dllPath := FindOCGCoreDLL(root)
		if dllPath == "" {
			ocgErr = fmt.Errorf("ocgcore.dll not found under %s", root)
			return
		}
		if dirPtr, pErr := syscall.UTF16PtrFromString(filepath.Dir(dllPath)); pErr == nil {
			k32 := syscall.NewLazyDLL("kernel32.dll")
			_, _, _ = k32.NewProc("SetDllDirectoryW").Call(uintptr(unsafe.Pointer(dirPtr)))
		}
		dll := syscall.NewLazyDLL(dllPath)
		if err := dll.Load(); err != nil {
			ocgErr = fmt.Errorf("failed loading %s: %w", dllPath, err)
			return
		}
		ocgInst = &OCGCore{
			dll:             dll,
			pGetVersion:     dll.NewProc("OCG_GetVersion"),
			pCreateDuel:     dll.NewProc("OCG_CreateDuel"),
			pDestroyDuel:    dll.NewProc("OCG_DestroyDuel"),
			pDuelNewCard:    dll.NewProc("OCG_DuelNewCard"),
			pStartDuel:      dll.NewProc("OCG_StartDuel"),
			pDuelProcess:    dll.NewProc("OCG_DuelProcess"),
			pDuelGetMessage: dll.NewProc("OCG_DuelGetMessage"),
			pDuelSetResp:    dll.NewProc("OCG_DuelSetResponse"),
			pLoadScript:     dll.NewProc("OCG_LoadScript"),
			pQueryLocation:  dll.NewProc("OCG_DuelQueryLocation"),
		}
	})
	return ocgInst, ocgErr
}

func initCallbacks() {
	cbOnce.Do(func() {
		cbCardReader = syscall.NewCallback(func(payload uintptr, code uint32, outPtr uintptr) uintptr {
			activeCoresMu.RLock()
			ctx := activeCores[payload]
			activeCoresMu.RUnlock()
			if ctx == nil || ctx.db == nil || outPtr == 0 {
				return 0
			}
			out := (*ocgCardData)(cNativePtr(outPtr))
			*out = ocgCardData{}
			c := ctx.db.Cards[code]
			if c == nil {
				return 0
			}
			out.Code = c.ID
			out.Alias = c.Alias
			out.Type = c.Type
			out.Level = c.Level()
			out.Attribute = c.Attribute
			out.Race = uint64(c.Race)
			out.Attack = c.ATK
			out.Defense = c.DEF
			out.LScale = c.LScale()
			out.RScale = c.RScale()
			if c.IsLink() {
				out.LinkMarker = uint32(c.DEF)
				out.Defense = 0
			}
			if scs := c.SetcodeList(); len(scs) > 0 {
				out.Setcodes = cAllocSetcodes(scs)
			}
			return 0
		})

		cbCardReaderDone = syscall.NewCallback(func(payload uintptr, dataPtr uintptr) uintptr {
			if dataPtr != 0 {
				out := (*ocgCardData)(cNativePtr(dataPtr))
				if out.Setcodes != nil {
					cFreeSetcodes(out.Setcodes)
					out.Setcodes = nil
				}
			}
			return 0
		})

		cbScriptReader = syscall.NewCallback(func(payload uintptr, duelHandle uintptr, namePtr uintptr) uintptr {
			activeCoresMu.RLock()
			ctx := activeCores[payload]
			activeCoresMu.RUnlock()
			if ctx == nil || namePtr == 0 {
				return 0
			}
			name := cStringToGo(namePtr)
			raw := ctx.readScript(name)
			if len(raw) == 0 {
				return 0
			}
			nameBytes := append([]byte(name), 0)
			r, _, _ := ctx.core.pLoadScript.Call(
				duelHandle,
				uintptr(unsafe.Pointer(&raw[0])),
				uintptr(len(raw)),
				uintptr(unsafe.Pointer(&nameBytes[0])),
			)
			return r
		})

		cbLogHandler = syscall.NewCallback(func(payload uintptr, msgPtr uintptr, logType int32) uintptr {
			activeCoresMu.RLock()
			ctx := activeCores[payload]
			activeCoresMu.RUnlock()
			if ctx != nil && ctx.onLog != nil && msgPtr != 0 {
				ctx.onLog(cStringToGo(msgPtr))
			}
			return 0
		})
	})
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

func (c *coreContext) readScript(name string) []byte {
	if name == "" {
		return nil
	}
	hasSep := strings.ContainsAny(name, `/\`)
	for _, base := range c.scriptDirs {
		if !hasSep {
			if idx := getScriptDirIndex(base); idx != nil {
				if p, ok := idx[name]; ok {
					if raw := readCachedScriptFile(p); len(raw) > 0 {
						return raw
					}
				}
				continue
			}
		}
		for _, sub := range scriptSubfolders {
			var p string
			if sub == "" {
				p = filepath.Join(base, name)
			} else {
				p = filepath.Join(base, sub, name)
			}
			if raw := readCachedScriptFile(p); len(raw) > 0 {
				return raw
			}
		}
	}
	return nil
}

// NativeDuel wraps an active EDOPro ocgcore64.dll OCG_Duel handle.
type NativeDuel struct {
	core   *OCGCore
	handle uintptr
	ctxID  uintptr
	ctx    *coreContext
}

// CompatMode reports false because NativeDuel speaks native EDOPro ocgcore v11 wire format.
func (nd *NativeDuel) CompatMode() bool { return false }

func (o *OCGCore) Version() (int, int) {
	var maj, min int32
	o.pGetVersion.Call(uintptr(unsafe.Pointer(&maj)), uintptr(unsafe.Pointer(&min)))
	return int(maj), int(min)
}

func (o *OCGCore) NewDuel(root string, db *data.CardDB, startLP uint32, onLog func(string)) (*NativeDuel, error) {
	return o.NewDuelWithOptions(root, db, DUEL_MODE_MR5, startLP, 5, 1, onLog)
}

func (o *OCGCore) NewDuelWithOptions(root string, db *data.CardDB, flags uint64, startLP, startHand, drawCount uint32, onLog func(string)) (*NativeDuel, error) {
	var seed [4]uint64
	var rb [32]byte
	_, _ = rand.Read(rb[:])
	for i := 0; i < 4; i++ {
		seed[i] = binary.LittleEndian.Uint64(rb[i*8:])
		if seed[i] == 0 {
			seed[i] = uint64(i + 1337)
		}
	}
	return o.NewDuelWithSeed(root, db, seed, flags, startLP, startHand, drawCount, onLog)
}

func (o *OCGCore) NewDuelWithSeed(root string, db *data.CardDB, seed [4]uint64, flags uint64, startLP, startHand, drawCount uint32, onLog func(string)) (*NativeDuel, error) {
	initCallbacks()

	dirs := resolveScriptDirs(root)

	ctx := &coreContext{
		core:       o,
		db:         db,
		scriptDirs: dirs,
		onLog:      onLog,
	}
	activeCoresMu.Lock()
	id := nextCoreID
	nextCoreID++
	activeCores[id] = ctx
	activeCoresMu.Unlock()

	if seed[0] == 0 && seed[1] == 0 && seed[2] == 0 && seed[3] == 0 {
		seed = [4]uint64{1337, 2674, 4011, 5348}
	}
	if startLP == 0 {
		startLP = 8000
	}
	if flags == 0 {
		flags = DUEL_MODE_MR5
	}

	opts := ocgDuelOptions{
		Seed:           seed,
		Flags:          flags,
		Team1:          ocgPlayer{StartingLP: startLP, StartingDrawCount: startHand, DrawCountPerTurn: drawCount},
		Team2:          ocgPlayer{StartingLP: startLP, StartingDrawCount: startHand, DrawCountPerTurn: drawCount},
		CardReader:     cbCardReader,
		Payload1:       id,
		ScriptReader:   cbScriptReader,
		Payload2:       id,
		LogHandler:     cbLogHandler,
		Payload3:       id,
		CardReaderDone: cbCardReaderDone,
		Payload4:       id,
	}

	var handle uintptr
	status, _, _ := o.pCreateDuel.Call(
		uintptr(unsafe.Pointer(&handle)),
		uintptr(unsafe.Pointer(&opts)),
	)
	if status != OCG_DUEL_CREATION_SUCCESS || handle == 0 {
		activeCoresMu.Lock()
		delete(activeCores, id)
		activeCoresMu.Unlock()
		return nil, fmt.Errorf("OCG_CreateDuel failed with status %d", status)
	}

	nd := &NativeDuel{core: o, handle: handle, ctxID: id, ctx: ctx}
	// Preload constant.lua & utility.lua just like official EDOPro!
	nd.loadNamedScript("constant.lua")
	nd.loadNamedScript("utility.lua")
	return nd, nil
}

// LoadScriptBytes runs raw Lua code inside the active ocgcore duel (for Puzzles and Hand Test).
func (nd *NativeDuel) LoadScriptBytes(raw []byte, name string) bool {
	if nd == nil || nd.handle == 0 || len(raw) == 0 {
		return false
	}
	nb := append([]byte(name), 0)
	r, _, _ := nd.core.pLoadScript.Call(
		nd.handle,
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(len(raw)),
		uintptr(unsafe.Pointer(&nb[0])),
	)
	return r != 0
}

// NewPuzzleDuel runs a vanilla EDOPro .lua puzzle script natively on ocgcore64.dll.
func (o *OCGCore) NewPuzzleDuel(root string, db *data.CardDB, scriptPath string, onLog func(string)) (*NativeDuel, error) {
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("read puzzle script: %w", err)
	}
	nd, err := o.NewDuelWithOptions(root, db, DUEL_MODE_MR5, 8000, 0, 1, onLog)
	if err != nil {
		return nil, err
	}
	if !nd.LoadScriptBytes(raw, filepath.Base(scriptPath)) {
		nd.Close()
		return nil, fmt.Errorf("failed executing puzzle script %s", filepath.Base(scriptPath))
	}
	return nd, nil
}

func (nd *NativeDuel) loadNamedScript(name string) {
	raw := nd.ctx.readScript(name)
	if len(raw) == 0 {
		return
	}
	nb := append([]byte(name), 0)
	nd.core.pLoadScript.Call(
		nd.handle,
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(len(raw)),
		uintptr(unsafe.Pointer(&nb[0])),
	)
}

func (nd *NativeDuel) AddDeck(team uint8, deck *data.Deck) {
	if deck == nil {
		return
	}
	// Add main deck in reverse order (top of deck is last added)
	for i := len(deck.Main) - 1; i >= 0; i-- {
		info := ocgNewCardInfo{
			Team:    team,
			Duelist: 0,
			Code:    deck.Main[i],
			Con:     team,
			Loc:     LocDeck,
			Seq:     0,
			Pos:     PosFaceDownDefense,
		}
		nd.core.pDuelNewCard.Call(nd.handle, uintptr(unsafe.Pointer(&info)))
	}
	for i := len(deck.Extra) - 1; i >= 0; i-- {
		info := ocgNewCardInfo{
			Team:    team,
			Duelist: 0,
			Code:    deck.Extra[i],
			Con:     team,
			Loc:     LocExtra,
			Seq:     0,
			Pos:     PosFaceDownDefense,
		}
		nd.core.pDuelNewCard.Call(nd.handle, uintptr(unsafe.Pointer(&info)))
	}
}

func (nd *NativeDuel) Start() {
	nd.core.pStartDuel.Call(nd.handle)
}

func (nd *NativeDuel) Process() int {
	r, _, _ := nd.core.pDuelProcess.Call(nd.handle)
	return int(r)
}

// PopMessages returns all pending framed [msgType, payload] packets from ocgcore.
func (nd *NativeDuel) PopMessages() []RawPacket {
	var length uint32
	ptr, _, _ := nd.core.pDuelGetMessage.Call(nd.handle, uintptr(unsafe.Pointer(&length)))
	if ptr == 0 || length == 0 {
		return nil
	}
	buf := unsafe.Slice((*byte)(cNativePtr(ptr)), length)
	var out []RawPacket
	off := 0
	for off+4 <= len(buf) {
		sz := int(binary.LittleEndian.Uint32(buf[off : off+4]))
		off += 4
		if sz <= 0 || off+sz > len(buf) {
			break
		}
		msgType := buf[off]
		payload := make([]byte, sz-1)
		copy(payload, buf[off+1:off+sz])
		out = append(out, RawPacket{Type: msgType, Data: payload})
		off += sz
	}
	return out
}

func (nd *NativeDuel) SetResponse(resp []byte) {
	if len(resp) == 0 {
		var zero uint32
		nd.core.pDuelSetResp.Call(nd.handle, uintptr(unsafe.Pointer(&zero)), 4)
		return
	}
	nd.core.pDuelSetResp.Call(nd.handle, uintptr(unsafe.Pointer(&resp[0])), uintptr(len(resp)))
}

func (nd *NativeDuel) SetResponseInt(v int32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	nd.SetResponse(b[:])
}

func (nd *NativeDuel) Close() {
	if nd.handle != 0 {
		nd.core.pDestroyDuel.Call(nd.handle)
		nd.handle = 0
	}
	activeCoresMu.Lock()
	delete(activeCores, nd.ctxID)
	activeCoresMu.Unlock()
}

// SyncFromCore queries live card codes, positions, ATK/DEF, levels, overlays, and counters from ocgcore64.dll.
func (nd *NativeDuel) SyncFromCore(st *DuelState) {
	if nd == nil || nd.handle == 0 || st == nil || nd.core.pQueryLocation == nil {
		return
	}
	const (
		qCode       uint32 = 0x1
		qPosition   uint32 = 0x2
		qLevel      uint32 = 0x10
		qRank       uint32 = 0x20
		qAttack     uint32 = 0x100
		qDefense    uint32 = 0x200
		qOverlay    uint32 = 0x10000
		qCounters   uint32 = 0x20000
		qIsDisabled uint32 = 0x100000
		qStatus     uint32 = 0x200000
		qIsPublic   uint32 = 0x400000
		qEnd        uint32 = 0x80000000
		qFlags             = qCode | qPosition | qLevel | qRank | qAttack | qDefense | qOverlay | qCounters | qIsDisabled | qStatus | qIsPublic
	)

	queryLoc := func(rawTeam uint8, loc uint32) []*FieldCard {
		qi := ocgQueryInfo{Flags: qFlags, Con: rawTeam, Loc: loc}
		var length uint32
		ptr, _, _ := nd.core.pQueryLocation.Call(
			nd.handle,
			uintptr(unsafe.Pointer(&length)),
			uintptr(unsafe.Pointer(&qi)),
		)
		if ptr == 0 || length < 6 {
			return nil
		}
		buf := unsafe.Slice((*byte)(cNativePtr(ptr)), length)
		// OCG_DuelQueryLocation prepends a 4-byte uint32 total buffer size before the TLV entries
		pos := 4
		mapped := st.mapPlayer(rawTeam)
		var res []*FieldCard
		seq := 0
		for pos+2 <= len(buf) {
			chunkLen := int(binary.LittleEndian.Uint16(buf[pos : pos+2]))
			pos += 2
			if chunkLen == 0 {
				res = append(res, nil)
				seq++
				continue
			}
			fc := &FieldCard{Con: mapped, Loc: loc, Seq: seq, Pos: 0, ATK: -2, DEF: -2}
			// Read TLV chunks until QUERY_END
			for {
				if chunkLen < 4 || pos+chunkLen > len(buf) {
					pos = len(buf)
					break
				}
				tag := binary.LittleEndian.Uint32(buf[pos : pos+4])
				dataBuf := buf[pos+4 : pos+chunkLen]
				pos += chunkLen
				if tag == qEnd {
					break
				}
				switch tag {
				case qCode:
					if len(dataBuf) >= 4 {
						fc.Code = binary.LittleEndian.Uint32(dataBuf[0:4])
					}
				case qPosition:
					if len(dataBuf) >= 4 {
						fc.Pos = binary.LittleEndian.Uint32(dataBuf[0:4])
					}
				case qLevel:
					if len(dataBuf) >= 4 {
						if lv := binary.LittleEndian.Uint32(dataBuf[0:4]); lv > 0 {
							fc.Level = lv
						}
					}
				case qRank:
					if len(dataBuf) >= 4 {
						if rk := binary.LittleEndian.Uint32(dataBuf[0:4]); rk > 0 {
							fc.Level = rk
						}
					}
				case qAttack:
					if len(dataBuf) >= 4 {
						fc.ATK = int32(binary.LittleEndian.Uint32(dataBuf[0:4]))
					}
				case qDefense:
					if len(dataBuf) >= 4 {
						fc.DEF = int32(binary.LittleEndian.Uint32(dataBuf[0:4]))
					}
				case qOverlay:
					if len(dataBuf) >= 4 {
						oc := int(binary.LittleEndian.Uint32(dataBuf[0:4]))
						for oi := 0; oi < oc && 4+(oi+1)*4 <= len(dataBuf); oi++ {
							fc.Overlays = append(fc.Overlays, binary.LittleEndian.Uint32(dataBuf[4+oi*4:]))
						}
					}
				case qCounters:
					if len(dataBuf) >= 4 {
						cc := int(binary.LittleEndian.Uint32(dataBuf[0:4]))
						total := 0
						for ci := 0; ci < cc && 4+(ci+1)*4 <= len(dataBuf); ci++ {
							v := binary.LittleEndian.Uint32(dataBuf[4+ci*4:])
							total += int(v >> 16)
						}
						fc.Counters = total
					}
				case qIsDisabled:
					if len(dataBuf) >= 4 {
						fc.Disabled = binary.LittleEndian.Uint32(dataBuf[0:4]) != 0
					}
				case qStatus:
					if len(dataBuf) >= 4 {
						fc.Status = binary.LittleEndian.Uint32(dataBuf[0:4])
					}
				case qIsPublic:
					if len(dataBuf) >= 4 {
						fc.Public = binary.LittleEndian.Uint32(dataBuf[0:4]) != 0
					}
				}
				if pos+2 > len(buf) {
					break
				}
				chunkLen = int(binary.LittleEndian.Uint16(buf[pos : pos+2]))
				pos += 2
			}
			fc.ApplyStatusFlags(st.DB)
			if !st.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) {
				st.MaskHiddenOpponentCard(fc)
			} else if fc.Code != 0 && (fc.ATK == -2 || fc.DEF == -2) {
				st.fillStats(fc)
			}
			res = append(res, fc)
			seq++
		}
		return res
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

// QueryLocationRaw returns a Go-owned copy of OCG_DuelQueryLocation's wire-ready
// [uint32 written_size][chunk_len:u16][TLV...] payload for MSG_UPDATE_DATA.
func (nd *NativeDuel) QueryLocationRaw(rawTeam uint8, loc uint32, flags uint32) []byte {
	if nd == nil || nd.handle == 0 || nd.core == nil || nd.core.pQueryLocation == nil {
		return nil
	}
	if flags == 0 {
		flags = DefaultBotQueryFlags
	}
	qi := ocgQueryInfo{Flags: flags, Con: rawTeam, Loc: loc}
	var length uint32
	ptr, _, _ := nd.core.pQueryLocation.Call(
		nd.handle,
		uintptr(unsafe.Pointer(&length)),
		uintptr(unsafe.Pointer(&qi)),
	)
	if ptr == 0 || length < 4 {
		return nil
	}
	src := unsafe.Slice((*byte)(cNativePtr(ptr)), length)
	out := make([]byte, len(src))
	copy(out, src)
	return out
}
