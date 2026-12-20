//go:build windows

package duel

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"edopromod/mygo-client/internal/data"
)

const (
	OCG_DUEL_CREATION_SUCCESS = 0
	OCG_DUEL_STATUS_END       = 0
	OCG_DUEL_STATUS_AWAITING  = 1
	OCG_DUEL_STATUS_CONTINUE  = 2

	DUEL_MODE_MR5 uint64 = 0x2E800
)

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
}

var (
	ocgOnce sync.Once
	ocgInst *OCGCore
	ocgErr  error

	activeCoresMu sync.RWMutex
	activeCores   = map[uintptr]*coreContext{}
	nextCoreID    uintptr = 1

	cbOnce           sync.Once
	cbCardReader     uintptr
	cbCardReaderDone uintptr
	cbScriptReader   uintptr
	cbLogHandler     uintptr
)

type coreContext struct {
	core       *OCGCore
	db         *data.CardDB
	scriptDirs []string
	setcodeBuf [][5]uint16
	mu         sync.Mutex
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
			out := (*ocgCardData)(unsafe.Pointer(outPtr))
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
			scs := c.SetcodeList()
			if len(scs) > 0 {
				var buf [5]uint16
				for i := 0; i < len(scs) && i < 4; i++ {
					buf[i] = scs[i]
				}
				ctx.mu.Lock()
				ctx.setcodeBuf = append(ctx.setcodeBuf, buf)
				ptr := &ctx.setcodeBuf[len(ctx.setcodeBuf)-1][0]
				ctx.mu.Unlock()
				out.Setcodes = ptr
			}
			return 0
		})

		cbCardReaderDone = syscall.NewCallback(func(payload uintptr, dataPtr uintptr) uintptr {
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
	var b []byte
	for i := uintptr(0); i < 512; i++ {
		ch := *(*byte)(unsafe.Pointer(ptr + i))
		if ch == 0 {
			break
		}
		b = append(b, ch)
	}
	return string(b)
}

func (c *coreContext) readScript(name string) []byte {
	subfolders := []string{"", "official", "pre-release", "unofficial", "pre-errata", "rush"}
	for _, base := range c.scriptDirs {
		for _, sub := range subfolders {
			var p string
			if sub == "" {
				p = filepath.Join(base, name)
			} else {
				p = filepath.Join(base, sub, name)
			}
			if raw, err := os.ReadFile(p); err == nil {
				return raw
			}
		}
	}
	return nil
}

// NativeDuel wraps an active ocgcore.dll OCG_Duel handle.
type NativeDuel struct {
	core   *OCGCore
	handle uintptr
	ctxID  uintptr
	ctx    *coreContext
}

func (o *OCGCore) Version() (int, int) {
	var maj, min int32
	o.pGetVersion.Call(uintptr(unsafe.Pointer(&maj)), uintptr(unsafe.Pointer(&min)))
	return int(maj), int(min)
}

func (o *OCGCore) NewDuel(root string, db *data.CardDB, startLP uint32, onLog func(string)) (*NativeDuel, error) {
	initCallbacks()

	var dirs []string
	for _, cand := range []string{
		filepath.Join(root, "repositories", "delta-bagooska", "script"),
		filepath.Join(root, "script"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			dirs = append(dirs, cand)
		}
	}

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

	var seed [4]uint64
	var rb [32]byte
	_, _ = rand.Read(rb[:])
	for i := 0; i < 4; i++ {
		seed[i] = binary.LittleEndian.Uint64(rb[i*8:])
		if seed[i] == 0 {
			seed[i] = uint64(i + 1337)
		}
	}
	if startLP == 0 {
		startLP = 8000
	}

	opts := ocgDuelOptions{
		Seed:  seed,
		Flags: DUEL_MODE_MR5,
		Team1: ocgPlayer{StartingLP: startLP, StartingDrawCount: 5, DrawCountPerTurn: 1},
		Team2: ocgPlayer{StartingLP: startLP, StartingDrawCount: 5, DrawCountPerTurn: 1},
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
	buf := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), length)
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

type RawPacket struct {
	Type uint8
	Data []byte
}
