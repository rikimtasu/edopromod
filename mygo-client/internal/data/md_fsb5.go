package data

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
)

const (
	fsbModeVorbis = 15
	fsbModePCM16  = 2
)

var fsbFreqTable = map[uint64]uint32{
	1: 8000,
	2: 11000,
	3: 11025,
	4: 16000,
	5: 22050,
	6: 24000,
	7: 32000,
	8: 44100,
	9: 48000,
}

// oggCRCTable implements Ogg's non-reflected MSB-first CRC32 (polynomial 0x04c11db7).
var oggCRCTable = func() [256]uint32 {
	var tbl [256]uint32
	for i := 0; i < 256; i++ {
		r := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		tbl[i] = r
	}
	return tbl
}()

func oggCRC32(b []byte) uint32 {
	var crc uint32
	for _, v := range b {
		crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^v]
	}
	return crc
}

type oggWriter struct {
	buf    bytes.Buffer
	serial uint32
	seqNo  uint32
}

func (w *oggWriter) writePage(headerType byte, granulePos uint64, packets ...[]byte) {
	// Split packets into 255-byte Ogg lacing segments (max 255 segments per page).
	var segs []byte
	var payload bytes.Buffer
	flush := func(ht byte, gp uint64) {
		if len(segs) == 0 {
			return
		}
		var page bytes.Buffer
		page.Grow(27 + len(segs) + payload.Len())
		page.WriteString("OggS")
		page.WriteByte(0) // stream_structure_version
		page.WriteByte(ht)
		var tmp8 [8]byte
		binary.LittleEndian.PutUint64(tmp8[:], gp)
		page.Write(tmp8[:])
		var tmp4 [4]byte
		binary.LittleEndian.PutUint32(tmp4[:], w.serial)
		page.Write(tmp4[:])
		binary.LittleEndian.PutUint32(tmp4[:], w.seqNo)
		page.Write(tmp4[:])
		w.seqNo++
		page.Write([]byte{0, 0, 0, 0}) // CRC placeholder
		page.WriteByte(byte(len(segs)))
		page.Write(segs)
		page.Write(payload.Bytes())

		raw := page.Bytes()
		crc := oggCRC32(raw)
		binary.LittleEndian.PutUint32(raw[22:26], crc)
		w.buf.Write(raw)

		segs = segs[:0]
		payload.Reset()
	}

	curHT := headerType
	for pi, pkt := range packets {
		off := 0
		for {
			rem := len(pkt) - off
			segLen := rem
			if segLen > 255 {
				segLen = 255
			}
			if len(segs) == 255 {
				// Continued across page boundary
				flush(curHT, ^uint64(0))
				curHT = 0x01 // continued packet flag
			}
			segs = append(segs, byte(segLen))
			payload.Write(pkt[off : off+segLen])
			off += segLen
			if segLen < 255 {
				break
			}
		}
		if pi == len(packets)-1 {
			flush(curHT, granulePos)
		}
	}
}

// extractVorbisModeBlockFlags parses the trailing mode table at the very end of a
// standard Vorbis setup header packet (0x05vorbis) so we know which mode indices use
// short (256) vs long (2048) windows for exact Ogg granule positions.
func extractVorbisModeBlockFlags(setup []byte) ([]bool, int) {
	// Per Vorbis I spec §4.2.4, a setup packet ends with:
	//   [mode_count (6 bits) = count-1]
	//   for each mode: [blockflag (1 bit)][windowtype=0 (16 bits)][transformtype=0 (16 bits)][mapping (8 bits)] = 41 bits
	//   [framing_flag = 1 (1 bit)]
	//   [zero padding to byte boundary]
	if len(setup) < 16 {
		return []bool{false, true}, 1
	}
	totalBits := len(setup) * 8
	getBit := func(bitPos int) uint32 {
		return uint32((setup[bitPos/8] >> uint(bitPos%8)) & 1)
	}
	readBits := func(bitPos, n int) uint32 {
		var v uint32
		for i := 0; i < n; i++ {
			v |= getBit(bitPos+i) << uint(i)
		}
		return v
	}
	// Locate the final framing '1' bit in the last byte.
	endBit := totalBits - 1
	for endBit > totalBits-9 && getBit(endBit) == 0 {
		endBit--
	}
	if getBit(endBit) != 1 {
		return []bool{false, true}, 1
	}
	// Standard FMOD Vorbis headers define 2 modes (short=256, long=2048); try >= 2 first
	// so zero-padded bits inside the last mode entry cannot falsely match modeCount=1.
	for _, modeCount := range []int{2, 3, 4, 5, 6, 7, 8, 1} {
		startBit := endBit - modeCount*41 - 6
		if startBit < 0 {
			break
		}
		if int(readBits(startBit, 6))+1 != modeCount {
			continue
		}
		ok := true
		flags := make([]bool, modeCount)
		bp := startBit + 6
		for m := 0; m < modeCount; m++ {
			bf := readBits(bp, 1) != 0
			wt := readBits(bp+1, 16)
			tt := readBits(bp+17, 16)
			bp += 41
			if wt != 0 || tt != 0 {
				ok = false
				break
			}
			flags[m] = bf
		}
		if ok {
			modeBits := bits.Len(uint(modeCount - 1))
			return flags, modeBits
		}
	}
	return []bool{false, true}, 1
}

// FSB5ToOgg converts a Master Duel FMOD FSB5 Vorbis (mode 15) AudioClip resource
// directly into a lossless, standard Ogg Vorbis (.ogg) stream in pure Go.
func FSB5ToOgg(fsb []byte) ([]byte, error) {
	if len(fsb) < 64 || !bytes.Equal(fsb[0:4], []byte("FSB5")) {
		return nil, fmt.Errorf("not an FSB5 stream")
	}
	ver := binary.LittleEndian.Uint32(fsb[4:8])
	numSamples := binary.LittleEndian.Uint32(fsb[8:12])
	shSize := int(binary.LittleEndian.Uint32(fsb[12:16]))
	nameSize := int(binary.LittleEndian.Uint32(fsb[16:20]))
	dataSize := int(binary.LittleEndian.Uint32(fsb[20:24]))
	mode := binary.LittleEndian.Uint32(fsb[24:28])
	if numSamples == 0 {
		return nil, fmt.Errorf("FSB5 contains 0 samples")
	}
	if mode != fsbModeVorbis {
		return nil, fmt.Errorf("unsupported FSB5 mode %d (expected Vorbis 15)", mode)
	}
	hdrSize := 60
	if ver == 0 {
		hdrSize = 64
	}
	if hdrSize+shSize+nameSize > len(fsb) {
		return nil, fmt.Errorf("truncated FSB5 header")
	}
	sh := fsb[hdrSize : hdrSize+shSize]
	if len(sh) < 8 {
		return nil, fmt.Errorf("truncated FSB5 sample header")
	}

	flags := binary.LittleEndian.Uint64(sh[0:8])
	nextChunk := (flags & 1) != 0
	freqIdx := (flags >> 1) & 0xF
	channels := uint8(((flags >> 5) & 1) + 1)
	dataOffset := int(((flags >> 7) & 0x7FFFFFF) * 16)
	totalSamples := flags >> 34
	sampleRate := fsbFreqTable[freqIdx]
	if sampleRate == 0 {
		sampleRate = 48000
	}

	var setupCRC uint32
	off := 8
	for nextChunk && off+4 <= len(sh) {
		ch := binary.LittleEndian.Uint32(sh[off:])
		off += 4
		nextChunk = (ch & 1) != 0
		csz := int((ch >> 1) & 0xFFFFFF)
		ctype := (ch >> 25) & 0x7F
		if off+csz > len(sh) {
			break
		}
		cdata := sh[off : off+csz]
		off += csz
		switch ctype {
		case 1: // channels
			if len(cdata) >= 1 {
				channels = cdata[0]
			}
		case 2: // frequency
			if len(cdata) >= 4 {
				sampleRate = binary.LittleEndian.Uint32(cdata[0:4])
			}
		case 11: // Vorbis codec data: [u32 setupCRC][u32 seekTableSize]...
			if len(cdata) >= 4 {
				setupCRC = binary.LittleEndian.Uint32(cdata[0:4])
			}
		}
	}

	setupPkt, ok := lookupFSBVorbisSetupHeader(setupCRC)
	if !ok {
		return nil, fmt.Errorf("unknown FSB5 Vorbis setup CRC 0x%08x", setupCRC)
	}
	modeBlockFlags, modeBits := extractVorbisModeBlockFlags(setupPkt)

	// 1. Build Vorbis Identification header (30 bytes)
	// FMOD Vorbis always uses blocksize_0 = 256 (exp 8) and blocksize_1 = 2048 (exp 11) -> byte 0xB8.
	idPkt := make([]byte, 30)
	idPkt[0] = 0x01
	copy(idPkt[1:7], "vorbis")
	binary.LittleEndian.PutUint32(idPkt[7:11], 0) // vorbis_version
	idPkt[11] = channels
	binary.LittleEndian.PutUint32(idPkt[12:16], sampleRate)
	binary.LittleEndian.PutUint32(idPkt[16:20], 0) // bitrate_max
	binary.LittleEndian.PutUint32(idPkt[20:24], 0) // bitrate_nominal
	binary.LittleEndian.PutUint32(idPkt[24:28], 0) // bitrate_min
	idPkt[28] = (11 << 4) | 8                      // blocksize_1=2048, blocksize_0=256
	idPkt[29] = 1                                  // framing_flag

	// 2. Build Vorbis Comment header
	const vendor = "edopromod-fsb5"
	var cmt bytes.Buffer
	cmt.WriteByte(0x03)
	cmt.WriteString("vorbis")
	var u4 [4]byte
	binary.LittleEndian.PutUint32(u4[:], uint32(len(vendor)))
	cmt.Write(u4[:])
	cmt.WriteString(vendor)
	binary.LittleEndian.PutUint32(u4[:], 0) // user_comment_list_length
	cmt.Write(u4[:])
	cmt.WriteByte(1) // framing_flag

	ow := &oggWriter{serial: setupCRC ^ 0x4D445545}
	ow.writePage(0x02, 0, idPkt) // BOS page: identification header alone
	ow.writePage(0x00, 0, cmt.Bytes(), setupPkt)

	// 3. Read [u16 packetSize][vorbisPacket] sequence from FSB5 audio data region
	dataStart := hdrSize + shSize + nameSize + dataOffset
	dataEnd := hdrSize + shSize + nameSize + dataSize
	if dataEnd > len(fsb) {
		dataEnd = len(fsb)
	}
	if dataStart >= dataEnd {
		return nil, fmt.Errorf("empty FSB5 audio payload")
	}

	audio := fsb[dataStart:dataEnd]
	var packets [][]byte
	pos := 0
	for pos+2 <= len(audio) {
		pktLen := int(binary.LittleEndian.Uint16(audio[pos:]))
		pos += 2
		if pktLen == 0 || pktLen == 0xFFFF || pos+pktLen > len(audio) {
			break
		}
		packets = append(packets, audio[pos:pos+pktLen])
		pos += pktLen
	}
	if len(packets) == 0 {
		return nil, fmt.Errorf("no Vorbis audio packets in FSB5")
	}

	// Emit audio packets in ~16-packet Ogg pages with accurate Vorbis granule positions.
	var granule uint64
	prevBS := 0
	const pktsPerPage = 16
	for i := 0; i < len(packets); i += pktsPerPage {
		end := i + pktsPerPage
		if end > len(packets) {
			end = len(packets)
		}
		batch := packets[i:end]
		for _, pkt := range batch {
			bs := 2048
			if len(pkt) > 0 && modeBits > 0 && len(modeBlockFlags) > 0 {
				modeIdx := int((pkt[0] >> 1) & byte((1<<modeBits)-1))
				if modeIdx < len(modeBlockFlags) && !modeBlockFlags[modeIdx] {
					bs = 256
				}
			}
			if prevBS > 0 {
				granule += uint64((prevBS + bs) / 4)
			}
			prevBS = bs
		}
		ht := byte(0x00)
		gp := granule
		if end == len(packets) {
			ht = 0x04 // EOS flag on final page
			if totalSamples > 0 && totalSamples < gp {
				gp = totalSamples
			}
		}
		ow.writePage(ht, gp, batch...)
	}
	return ow.buf.Bytes(), nil
}
