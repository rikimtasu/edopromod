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

// ReplayFile holds a parsed vanilla EDOPro .yrpX replay stream ready for playback.
type ReplayFile struct {
	Path      string
	Name      string
	Players   []string
	Timestamp time.Time
	TurnCount int
	Packets   []RawPacket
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
		if ext != ".yrpx" && ext != ".yrp" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		fmtTag := "yrpX"
		if ext == ".yrp" {
			fmtTag = "yrp"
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
	if strings.EqualFold(oldPath, newPath) {
		return newPath, nil
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	return newPath, nil
}

// DeleteReplay deletes a replay file from disk.
func DeleteReplay(path string) error {
	return os.Remove(path)
}

// LoadYRPX parses a vanilla EDOPro .yrpX replay file (compressed or uncompressed).
func LoadYRPX(path string) (*ReplayFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 32 {
		return nil, fmt.Errorf("replay file too small (%d bytes)", len(raw))
	}

	id := binary.LittleEndian.Uint32(raw[0:4])
	if id != ReplayMagicYRPX {
		return nil, fmt.Errorf("unsupported replay magic 0x%08x (only .yrpX stream replays are directly playable)", id)
	}
	flag := binary.LittleEndian.Uint32(raw[8:12])
	ts := binary.LittleEndian.Uint32(raw[12:16])
	dataSize := binary.LittleEndian.Uint32(raw[16:20])
	props := raw[24:29]

	hdrLen := 32
	if flag&ReplayFlagExtendedHeader != 0 {
		if len(raw) < 72 {
			return nil, fmt.Errorf("truncated extended replay header")
		}
		hdrLen = 72
	}

	payload := raw[hdrLen:]
	if flag&ReplayFlagCompressed != 0 {
		// Reconstruct standard 13-byte LZMA alone header (5 props + 8 uint64 uncompressed size)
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
		Path:      path,
		Name:      strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Timestamp: time.Unix(int64(ts), 0),
	}

	// ParseNames (matching gframe/replay.cpp:192)
	if flag&ReplayFlagSingleMode != 0 {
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
	if flag&ReplayFlag64BitDuelFlag != 0 {
		_, _ = readU64()
	} else {
		_, _ = readU32()
	}

	// ParseStream (matching gframe/replay.cpp:268): [uint8 msg][uint32 len][bytes]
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

		// Skip embedded OLD_REPLAY_MODE (0xFE) container packet
		if msg == 0xFE {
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
	return rf, nil
}

// SaveYRPX writes a vanilla EDOPro-compatible .yrpX replay file (uncompressed stream format,
// directly readable by both EDOPro C++ and EDOProMod MyGo).
func SaveYRPX(path, p0Name, p1Name string, packets []RawPacket) error {
	if len(packets) == 0 {
		return fmt.Errorf("no duel packets to save")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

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
		switch p.Type {
		case MsgSelectBattleCmd, MsgSelectIdleCmd, MsgSelectEffectYN, MsgSelectYesNo,
			MsgSelectOption, MsgSelectCard, MsgSelectChain, MsgSelectPlace, MsgSelectDisfield,
			MsgSelectPosition, MsgSelectTribute, MsgSelectCounter, MsgSelectSum, MsgSelectUnselect,
			MsgAnnounceRace, MsgAnnounceAttrib, MsgAnnounceCard, MsgAnnounceNumber, MsgRockPaperScissors:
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
	return os.WriteFile(path, out.Bytes(), 0o644)
}
