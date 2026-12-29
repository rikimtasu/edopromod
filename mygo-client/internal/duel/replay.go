package duel

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"edopromod/mygo-client/internal/data"
	"github.com/ulikunitz/xz/lzma"
)

const (
	ReplayFlagCompressed     uint32 = 0x1
	ReplayFlagTag            uint32 = 0x2
	ReplayFlagSingleMode     uint32 = 0x8
	ReplayFlagLua64          uint32 = 0x10
	ReplayFlagNewReplay      uint32 = 0x20
	ReplayFlagHandTest       uint32 = 0x40
	ReplayFlag64BitDuelFlag  uint32 = 0x100
	ReplayFlagExtendedHeader uint32 = 0x200

	ReplayMagicYRP1 uint32 = 0x31707279 // "yrp1"
	ReplayMagicYRP2 uint32 = 0x32707279 // "yrp2"
	ReplayMagicYRPX uint32 = 0x58707279 // "yrpX"
)

// ReplayEntry summarizes a .yrpX or .yrp replay file in ./replay/.
type ReplayEntry struct {
	Name    string
	Path    string
	Format  string // "yrpX" or "yrp"
	Size    int64
	ModTime time.Time
}

// ReplayDeck holds one player's Main & Extra deck extracted from a .yrp or .yrpX replay.
type ReplayDeck struct {
	Main  []uint32
	Extra []uint32
}

// ReplayFile holds a parsed EDOPro (.yrpX, .yrp), YGOPro2 (.yrp2), or Neos/MDPro3 (.yrp3d) replay ready for playback or deck export.
type ReplayFile struct {
	Path           string
	Name           string
	IsYRP1         bool
	IsYRP2         bool // Fluorohydride YGOPro extended replay (80-byte header + [8]uint32 seed_sequence)
	IsCompatStream bool // classic YGOPro/SrvPro packets, including those stored in .yrpX or simulated from .yrp2
	Players        []string
	Decks          []ReplayDeck
	StartLP        uint32
	StartHand      uint32
	DrawCount      uint32
	DuelFlags      uint64
	Seed           [4]uint64
	SeedV2         [8]uint32
	Responses      [][]byte
	Timestamp      time.Time
	TurnCount      int
	Packets        []RawPacket
}

// The local core starts with draws. Record the same starting information
// a server sends, before any cards have left the decks.
func startPayload(bottom uint8, compat bool, rule uint8, lp uint32, deck0, extra0, deck1, extra1 uint16) []byte {
	b := []byte{bottom}
	if compat {
		b = append(b, rule)
	}
	b = binary.LittleEndian.AppendUint32(b, lp)
	b = binary.LittleEndian.AppendUint32(b, lp)
	for _, n := range []uint16{deck0, extra0, deck1, extra1} {
		b = binary.LittleEndian.AppendUint16(b, n)
	}
	return b
}

// YRPX describes the container, not the protocol used by the server.
// Classic START has a rules byte between the seat and the first LP.
func replayStart(payload []byte) (bottom int, lp [2]int, ok bool) {
	if len(payload) != 17 && len(payload) != 18 {
		return 0, lp, false
	}
	if payload[0]&0xf != 0 {
		bottom = 1
	}
	off := len(payload) - 16
	for i := range lp {
		lp[i] = int(binary.LittleEndian.Uint32(payload[off+i*4:]))
	}
	return bottom, lp, true
}

func replayCompat(packets []RawPacket) bool {
	for _, p := range packets {
		switch p.Type {
		case MsgStart:
			if _, _, ok := replayStart(p.Data); ok {
				return len(p.Data) == 18
			}
		case MsgMove:
			if len(p.Data) == 16 || len(p.Data) == 28 {
				return len(p.Data) == 16
			}
		case MsgDraw:
			// Older local recordings can begin with a draw instead of START.
			if len(p.Data) >= 2 && len(p.Data) == 2+4*int(p.Data[1]) {
				return true
			}
			if len(p.Data) >= 5 && uint64(len(p.Data)) == 5+8*uint64(binary.LittleEndian.Uint32(p.Data[1:])) {
				return false
			}
		}
	}
	return false
}

func (rf *ReplayFile) readOpening() {
	rf.IsCompatStream = rf.IsCompatStream || replayCompat(rf.Packets)
	for _, p := range rf.Packets {
		if p.Type != MsgStart {
			continue
		}
		if bottom, lp, ok := replayStart(p.Data); ok && lp[bottom] > 0 {
			rf.StartLP = uint32(lp[bottom])
		}
		break
	}
}

func (rf *ReplayFile) newState(db *data.CardDB, title, p0, p1 string) *DuelState {
	st := NewDuelState(db, title, p0, p1, int(rf.StartLP))
	st.RevealAll = true
	st.IsReplay = true
	st.ReplayMissingSetup = true
	st.CompatMode = rf.IsCompatStream
	return st
}

// ReplayDir returns the replay directory under root.
func ReplayDir(root string) string {
	return filepath.Join(root, "replay")
}

// ListReplays discovers all .yrpX and .yrp replay files sorted newest-first.
func ListReplays(root string) []ReplayEntry {
	dir := ReplayDir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []ReplayEntry
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".yrpx" && ext != ".yrp" && ext != ".yrp2" && ext != ".yrp3d" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		fmtTag := "yrpX"
		switch ext {
		case ".yrp":
			fmtTag = "yrp"
		case ".yrp2":
			fmtTag = "yrp2"
		case ".yrp3d":
			fmtTag = "yrp3d"
		}
		out = append(out, ReplayEntry{
			Name:    strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())),
			Path:    filepath.Join(dir, e.Name()),
			Format:  fmtTag,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime.After(out[j].ModTime)
	})
	return out
}

// RenameReplay renames a replay file on disk preserving its extension.
func RenameReplay(oldPath, newName string) (string, error) {
	clean := strings.TrimSpace(newName)
	for _, bad := range []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"} {
		clean = strings.ReplaceAll(clean, bad, "_")
	}
	if clean == "" {
		return "", fmt.Errorf("invalid replay name")
	}
	ext := filepath.Ext(oldPath)
	newPath := filepath.Join(filepath.Dir(oldPath), clean+ext)
	if err := data.RenameFile(oldPath, newPath); err != nil {
		return "", err
	}
	if err := data.RenameFile(oldPath+shuffleSuffix, newPath+shuffleSuffix); err != nil {
		if !os.IsNotExist(err) {
			_ = os.Rename(newPath, oldPath)
			return "", err
		}
		_ = os.Remove(newPath + shuffleSuffix)
	}
	return newPath, nil
}

// DeleteReplay deletes a replay file from disk.
func DeleteReplay(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	if err := os.Remove(path + shuffleSuffix); !os.IsNotExist(err) {
		return err
	}
	return nil
}

// LoadYRPX parses a vanilla EDOPro .yrpX replay file (compressed or uncompressed).
// LoadReplay parses either a .yrpX (stream) or legacy .yrp (YRP1 seed+decks+responses) replay file.
func LoadReplay(path string) (*ReplayFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseReplayBytes(path, raw)
}

func LoadYRPX(path string) (*ReplayFile, error) {
	return LoadReplay(path)
}

func parseYRP3DBytes(path string, raw []byte) (*ReplayFile, error) {
	if len(raw) < 5 {
		return nil, fmt.Errorf("yrp3d replay too small (%d bytes)", len(raw))
	}
	rf := &ReplayFile{
		Path:           path,
		Name:           strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		IsCompatStream: true,
		StartLP:        8000,
		StartHand:      5,
		DrawCount:      1,
		DuelFlags:      DUEL_MODE_MR5,
	}
	pos := 0
	for pos+5 <= len(raw) {
		msg := raw[pos]
		pos++
		pktLen := int(binary.LittleEndian.Uint32(raw[pos : pos+4]))
		pos += 4
		if pktLen < 0 || pos+pktLen > len(raw) {
			break
		}
		data := append([]byte(nil), raw[pos:pos+pktLen]...)
		pos += pktLen
		if msg == MsgNewTurn {
			rf.TurnCount++
		}
		rf.Packets = append(rf.Packets, RawPacket{Type: msg, Data: data})
	}
	if len(rf.Packets) == 0 {
		return nil, fmt.Errorf("yrp3d replay contains no duel packets")
	}
	rf.readOpening()
	return rf, nil
}

func parseReplayBytes(path string, raw []byte) (*ReplayFile, error) {
	if strings.EqualFold(filepath.Ext(path), ".yrp3d") {
		return parseYRP3DBytes(path, raw)
	}
	if len(raw) < 32 {
		return nil, fmt.Errorf("replay file too small (%d bytes)", len(raw))
	}

	id := binary.LittleEndian.Uint32(raw[0:4])
	if id != ReplayMagicYRPX && id != ReplayMagicYRP1 && id != ReplayMagicYRP2 {
		return nil, fmt.Errorf("unsupported replay magic 0x%08x", id)
	}
	flag := binary.LittleEndian.Uint32(raw[8:12])
	ts := binary.LittleEndian.Uint32(raw[12:16])
	dataSize := binary.LittleEndian.Uint32(raw[16:20])
	seed32 := binary.LittleEndian.Uint32(raw[20:24])
	props := raw[24:29]

	var seed [4]uint64
	seed[0] = uint64(seed32)
	var seedV2 [8]uint32

	hdrLen := 32
	if id == ReplayMagicYRP2 {
		// Fluorohydride YGOPro ExtendedReplayHeader: 32-byte base header +
		// 32-byte seed_sequence[8] + 4-byte header_version + 12-byte reserved values = 80 bytes.
		if len(raw) < 80 {
			return nil, fmt.Errorf("truncated yrp2 replay header (%d bytes)", len(raw))
		}
		for i := 0; i < 8; i++ {
			seedV2[i] = binary.LittleEndian.Uint32(raw[32+i*4 : 36+i*4])
		}
		hdrLen = 80
	} else if flag&ReplayFlagExtendedHeader != 0 {
		if len(raw) < 72 {
			return nil, fmt.Errorf("truncated extended replay header")
		}
		for i := 0; i < 4; i++ {
			seed[i] = binary.LittleEndian.Uint64(raw[40+i*8 : 48+i*8])
		}
		hdrLen = 72
	}

	payload := raw[hdrLen:]
	if flag&ReplayFlagCompressed != 0 {
		var lzmaBuf bytes.Buffer
		lzmaBuf.Write(props)
		var szBuf [8]byte
		binary.LittleEndian.PutUint64(szBuf[:], uint64(dataSize))
		lzmaBuf.Write(szBuf[:])
		lzmaBuf.Write(payload)

		lr, err := lzma.NewReader(&lzmaBuf)
		if err != nil {
			return nil, fmt.Errorf("lzma init failed: %w", err)
		}
		decoded, err := io.ReadAll(io.LimitReader(lr, 32<<20))
		if err != nil && len(decoded) == 0 {
			return nil, fmt.Errorf("lzma decode failed: %w", err)
		}
		payload = decoded
	}

	pos := 0
	readU32 := func() (uint32, bool) {
		if pos+4 > len(payload) {
			return 0, false
		}
		v := binary.LittleEndian.Uint32(payload[pos : pos+4])
		pos += 4
		return v, true
	}
	readU64 := func() (uint64, bool) {
		if pos+8 > len(payload) {
			return 0, false
		}
		v := binary.LittleEndian.Uint64(payload[pos : pos+8])
		pos += 8
		return v, true
	}
	readName := func() (string, bool) {
		if pos+40 > len(payload) {
			return "", false
		}
		u16 := make([]uint16, 20)
		for i := 0; i < 20; i++ {
			u16[i] = binary.LittleEndian.Uint16(payload[pos+i*2:])
		}
		pos += 40
		n := 0
		for n < len(u16) && u16[n] != 0 {
			n++
		}
		return string(utf16.Decode(u16[:n])), true
	}

	rf := &ReplayFile{
		Path:           path,
		Name:           strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		IsYRP1:         id == ReplayMagicYRP1,
		IsYRP2:         id == ReplayMagicYRP2,
		IsCompatStream: id == ReplayMagicYRP2,
		Seed:           seed,
		SeedV2:         seedV2,
		StartLP:        8000,
		StartHand:      5,
		DrawCount:      1,
		DuelFlags:      DUEL_MODE_MR5,
		Timestamp:      time.Unix(int64(ts), 0),
	}

	// ParseNames (matching gframe/replay.cpp:192; YRP2 uses classic YGOPro layout)
	if id == ReplayMagicYRP2 {
		playerCnt := 2
		if flag&ReplayFlagTag != 0 {
			playerCnt = 4
		}
		for i := 0; i < playerCnt; i++ {
			if nm, ok := readName(); ok {
				rf.Players = append(rf.Players, nm)
			}
		}
	} else if flag&ReplayFlagSingleMode != 0 {
		for i := 0; i < 2; i++ {
			if nm, ok := readName(); ok {
				rf.Players = append(rf.Players, nm)
			}
		}
	} else {
		for side := 0; side < 2; side++ {
			cnt := uint32(1)
			if flag&ReplayFlagNewReplay != 0 {
				v, ok := readU32()
				if !ok {
					break
				}
				cnt = v
			} else if flag&ReplayFlagTag != 0 {
				cnt = 2
			}
			for i := uint32(0); i < cnt; i++ {
				if nm, ok := readName(); ok {
					rf.Players = append(rf.Players, nm)
				}
			}
		}
	}

	// ParseParams (matching gframe/replay.cpp:220)
	if id == ReplayMagicYRP1 || id == ReplayMagicYRP2 {
		if v, ok := readU32(); ok && v > 0 {
			rf.StartLP = v
		}
		if v, ok := readU32(); ok && v > 0 {
			rf.StartHand = v
		}
		if v, ok := readU32(); ok && v > 0 {
			rf.DrawCount = v
		}
	}
	if id != ReplayMagicYRP2 && flag&ReplayFlag64BitDuelFlag != 0 {
		if v, ok := readU64(); ok && v != 0 {
			rf.DuelFlags = v
		}
	} else {
		if v, ok := readU32(); ok && v != 0 {
			rf.DuelFlags = uint64(v)
		}
	}

	if id == ReplayMagicYRP1 || id == ReplayMagicYRP2 {
		if flag&ReplayFlagSingleMode != 0 && pos+2 <= len(payload) {
			slen := int(binary.LittleEndian.Uint16(payload[pos : pos+2]))
			pos += 2
			if slen > 0 && pos+slen <= len(payload) {
				pos += slen
			}
		}
		// ParseDecks (matching gframe/replay.cpp:237)
		if flag&ReplayFlagSingleMode == 0 || (id != ReplayMagicYRP2 && flag&ReplayFlagHandTest != 0) {
			for i := 0; i < len(rf.Players); i++ {
				var dk ReplayDeck
				if mainCnt, ok := readU32(); ok && mainCnt <= 200 {
					for j := uint32(0); j < mainCnt; j++ {
						if code, ok := readU32(); ok {
							dk.Main = append(dk.Main, code)
						}
					}
				}
				if extraCnt, ok := readU32(); ok && extraCnt <= 100 {
					for j := uint32(0); j < extraCnt; j++ {
						if code, ok := readU32(); ok {
							dk.Extra = append(dk.Extra, code)
						}
					}
				}
				rf.Decks = append(rf.Decks, dk)
			}
			if id != ReplayMagicYRP2 && flag&ReplayFlagNewReplay != 0 && flag&ReplayFlagHandTest == 0 {
				if rules, ok := readU32(); ok && rules <= 256 {
					pos += int(rules) * 4
				}
			}
		}
		// ParseResponses: [uint8 len][bytes]
		for pos < len(payload) {
			rlen := int(payload[pos])
			pos++
			if rlen == 0 || pos+rlen > len(payload) {
				break
			}
			resp := append([]byte(nil), payload[pos:pos+rlen]...)
			pos += rlen
			rf.Responses = append(rf.Responses, resp)
		}
		return rf, nil
	}

	// ParseStream (.yrpX): [uint8 msg][uint32 len][bytes]
	for pos+5 <= len(payload) {
		msg := payload[pos]
		pos++
		pktLen := int(binary.LittleEndian.Uint32(payload[pos : pos+4]))
		pos += 4
		if pktLen < 0 || pos+pktLen > len(payload) {
			break
		}
		data := append([]byte(nil), payload[pos:pos+pktLen]...)
		pos += pktLen

		// Embedded OLD_REPLAY_MODE (0xFE) or EDOPro server YRP1/YRP2 footer (0xE7) carries player decks for Export Decks!
		if msg == 0xFE || (msg == 0xE7 && len(data) >= 4 && (binary.LittleEndian.Uint32(data[:4]) == ReplayMagicYRP1 || binary.LittleEndian.Uint32(data[:4]) == ReplayMagicYRP2)) {
			if sub, err := parseReplayBytes(path, data); err == nil && len(sub.Decks) > 0 {
				rf.Decks = sub.Decks
			}
			continue
		}
		if msg == MsgAIName && len(data) >= 2 {
			nLen := int(binary.LittleEndian.Uint16(data[0:2]))
			if 2+nLen <= len(data) {
				aiName := strings.TrimRight(string(data[2:2+nLen]), "\x00")
				if len(rf.Players) >= 2 && aiName != "" {
					rf.Players[1] = aiName
				}
			}
			continue
		}
		if msg == MsgNewTurn {
			rf.TurnCount++
		}
		rf.Packets = append(rf.Packets, RawPacket{Type: msg, Data: data})
	}

	if len(rf.Packets) == 0 {
		return nil, fmt.Errorf("replay contains no duel packets")
	}
	rf.readOpening()
	return rf, nil
}

// These prompts are answered by the recording, never by the viewer.
func replayPrompt(kind uint8) bool {
	switch kind {
	case MsgSelectBattleCmd, MsgSelectIdleCmd, MsgSelectEffectYN, MsgSelectYesNo,
		MsgSelectOption, MsgSelectCard, MsgSelectChain, MsgSelectPlace, MsgSelectDisfield,
		MsgSelectPosition, MsgSelectTribute, MsgSelectCounter, MsgSelectSum, MsgSelectUnselect,
		MsgAnnounceRace, MsgAnnounceAttrib, MsgAnnounceCard, MsgAnnounceNumber, MsgRockPaperScissors,
		MsgSortCard, MsgSortChain:
		return true
	}
	return false
}

// SaveYRP3D writes a Neos / MDPro3-compatible .yrp3d raw packet stream replay file
// ([u8 msgType][u32 little-endian len][payload]...).
func SaveYRP3D(path string, packets []RawPacket) error {
	return saveYRP3D(path, packets, nil)
}

func saveYRP3D(path string, packets []RawPacket, shuffle *openingShuffle) error {
	if len(packets) == 0 {
		return fmt.Errorf("no duel packets to save")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var out bytes.Buffer
	for _, p := range packets {
		if replayPrompt(p.Type) {
			continue
		}
		out.WriteByte(p.Type)
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(p.Data)))
		out.Write(p.Data)
	}
	if out.Len() == 0 {
		return fmt.Errorf("no non-prompt duel packets to save")
	}
	return writeReplay(path, out.Bytes(), shuffle)
}

// SaveYRPX writes a vanilla EDOPro-compatible .yrpX replay file (uncompressed stream format,
// directly readable by both EDOPro C++ and EDOProMod MyGo).
func SaveYRPX(path, p0Name, p1Name string, packets []RawPacket) error {
	return saveYRPX(path, p0Name, p1Name, packets, nil)
}

func saveYRPX(path, p0Name, p1Name string, packets []RawPacket, shuffle *openingShuffle) error {
	if len(packets) == 0 {
		return fmt.Errorf("no duel packets to save")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeReplay(path, encodeYRPX(p0Name, p1Name, packets), shuffle)
}

func encodeYRPX(p0Name, p1Name string, packets []RawPacket) []byte {
	var body bytes.Buffer
	writeName := func(s string) {
		u16 := utf16.Encode([]rune(s))
		if len(u16) > 19 {
			u16 = u16[:19]
		}
		var buf [40]byte
		for i, c := range u16 {
			binary.LittleEndian.PutUint16(buf[i*2:], c)
		}
		body.Write(buf[:])
	}
	// Team 0 (1 player) + Team 1 (1 player)
	_ = binary.Write(&body, binary.LittleEndian, uint32(1))
	writeName(p0Name)
	_ = binary.Write(&body, binary.LittleEndian, uint32(1))
	writeName(p1Name)
	// 64-bit duel flags
	_ = binary.Write(&body, binary.LittleEndian, DUEL_MODE_MR5)

	// Stream packets (omit interactive waiting/select prompts so replay flows smoothly)
	for _, p := range packets {
		if replayPrompt(p.Type) {
			continue
		}
		body.WriteByte(p.Type)
		_ = binary.Write(&body, binary.LittleEndian, uint32(len(p.Data)))
		body.Write(p.Data)
	}

	// Build 72-byte ExtendedReplayHeader (uncompressed so zero risk of props mismatch & instant load)
	var hdr [72]byte
	flags := ReplayFlagLua64 | ReplayFlagNewReplay | ReplayFlag64BitDuelFlag | ReplayFlagExtendedHeader
	binary.LittleEndian.PutUint32(hdr[0:4], ReplayMagicYRPX)
	binary.LittleEndian.PutUint32(hdr[4:8], 0x1353)
	binary.LittleEndian.PutUint32(hdr[8:12], flags)
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(time.Now().Unix()))
	binary.LittleEndian.PutUint32(hdr[16:20], uint32(body.Len()))
	binary.LittleEndian.PutUint64(hdr[32:40], 1) // header_version = 1

	var out bytes.Buffer
	out.Write(hdr[:])
	out.Write(body.Bytes())
	return out.Bytes()
}

// AutoSaveReplayPrefix marks rolling auto-saved replays eligible for retention pruning.
// User-renamed replays and starred replays are never pruned.
const AutoSaveReplayPrefix = "auto_"

// AutoSaveDuelReplay saves both _LastReplay.yrpX and a rolling timestamped auto_* replay,
// then prunes unstarred auto_* files past maxAutoKeep (when maxAutoKeep > 0).
// If existingAutoPath is non-empty, that rolling file is updated in place (e.g. when a server
// replay payload arrives right after MsgWin).
func AutoSaveDuelReplay(
	root, p0, p1 string,
	pkts []RawPacket,
	serverReplay []byte,
	shuffle *openingShuffle,
	mode string,
	maxAutoKeep int,
	existingAutoPath string,
) (string, error) {
	return AutoSaveDuelReplayWithFormat(root, p0, p1, pkts, serverReplay, shuffle, mode, maxAutoKeep, existingAutoPath, "yrpX")
}

// AutoSaveDuelReplayWithFormat saves both _LastReplay.<ext> and a rolling timestamped auto_* replay
// in the requested format ("yrpX" or "yrp3d"), then prunes unstarred auto_* files past maxAutoKeep.
func AutoSaveDuelReplayWithFormat(
	root, p0, p1 string,
	pkts []RawPacket,
	serverReplay []byte,
	shuffle *openingShuffle,
	mode string,
	maxAutoKeep int,
	existingAutoPath string,
	format string,
) (string, error) {
	if root == "" {
		return "", fmt.Errorf("missing root directory")
	}
	if len(pkts) == 0 && len(serverReplay) == 0 {
		return "", fmt.Errorf("no duel events recorded")
	}
	dir := ReplayDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	normFmt := data.NormalizeReplaySaveFormat(format)
	ext := ".yrpX"
	if normFmt == "yrp3d" && len(pkts) > 0 {
		ext = ".yrp3d"
	}

	writeTo := func(dest string) error {
		if ext == ".yrp3d" {
			return saveYRP3D(dest, pkts, shuffle)
		}
		if len(serverReplay) > 0 {
			return writeReplay(dest, serverReplay, nil)
		}
		return saveYRPX(dest, p0, p1, pkts, shuffle)
	}

	// Always keep _LastReplay.<ext> fresh for instant "Watch Replay".
	lastPath := filepath.Join(dir, "_LastReplay"+ext)
	_ = writeTo(lastPath)

	dest := existingAutoPath
	if dest == "" {
		tag := "solo"
		if strings.EqualFold(mode, "online") {
			tag = "online"
		}
		s0 := data.SanitizeDeckName(p0)
		if s0 == "" {
			s0 = "Player"
		}
		s1 := data.SanitizeDeckName(p1)
		if s1 == "" {
			s1 = "Opponent"
		}
		base := fmt.Sprintf("%s%s_%s_%.18s_vs_%.18s", AutoSaveReplayPrefix, time.Now().Format("20060102_150405"), tag, s0, s1)
		dest = filepath.Join(dir, base+ext)
		for idx := 2; ; idx++ {
			if _, err := os.Stat(dest); os.IsNotExist(err) {
				break
			} else if err != nil {
				return lastPath, err
			}
			dest = filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, idx, ext))
		}
	}

	if err := writeTo(dest); err != nil {
		return lastPath, err
	}
	if maxAutoKeep > 0 {
		PruneAutoSavedReplays(root, maxAutoKeep)
	}
	return dest, nil
}

// PruneAutoSavedReplays deletes the oldest unstarred auto_* replay files beyond maxKeep.
// Renamed replays (without the auto_ prefix), _LastReplay.yrpX, and starred replays are protected.
func PruneAutoSavedReplays(root string, maxKeep int) int {
	if root == "" || maxKeep <= 0 {
		return 0
	}
	dir := ReplayDir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	meta := data.LoadReplayMeta(root)
	type candidate struct {
		path string
		name string
		mod  time.Time
	}
	var autos []candidate
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, AutoSaveReplayPrefix) {
			continue
		}
		if !strings.HasSuffix(lower, ".yrpx") && !strings.HasSuffix(lower, ".yrp") && !strings.HasSuffix(lower, ".yrp2") && !strings.HasSuffix(lower, ".yrp3d") {
			continue
		}
		full := filepath.Join(dir, name)
		if meta != nil && meta.Get(full).Starred {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		autos = append(autos, candidate{path: full, name: name, mod: info.ModTime()})
	}
	if len(autos) <= maxKeep {
		return 0
	}
	sort.Slice(autos, func(i, j int) bool {
		if !autos[i].mod.Equal(autos[j].mod) {
			return autos[i].mod.After(autos[j].mod)
		}
		return autos[i].name > autos[j].name
	})
	removed := 0
	metaChanged := false
	for _, c := range autos[maxKeep:] {
		if err := DeleteReplay(c.path); err == nil {
			removed++
			if meta != nil {
				meta.Delete(c.path)
				metaChanged = true
			}
		}
	}
	if metaChanged && meta != nil {
		_ = data.SaveReplayMeta(root, meta)
	}
	return removed
}
