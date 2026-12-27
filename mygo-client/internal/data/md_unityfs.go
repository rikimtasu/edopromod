package data

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

type unityFSBlock struct {
	uncompSize uint32
	compSize   uint32
	flags      uint16
}

type unityFSNode struct {
	offset uint64
	size   uint64
	flags  uint32
	name   string
}

type unityFSHeader struct {
	version    uint32
	blocks     []unityFSBlock
	nodes      []unityFSNode
	dataOffset int64
}

func lz4DecompressBlock(src []byte, uncompSize int) ([]byte, error) {
	if uncompSize < 0 || uncompSize > 64<<20 {
		return nil, fmt.Errorf("invalid lz4 uncompressed size %d", uncompSize)
	}
	out := make([]byte, 0, uncompSize)
	i, n := 0, len(src)
	for i < n && len(out) < uncompSize {
		tok := int(src[i])
		i++
		litLen := tok >> 4
		if litLen == 15 {
			for i < n {
				b := int(src[i])
				i++
				litLen += b
				if b != 255 {
					break
				}
			}
		}
		if i+litLen > n {
			return nil, fmt.Errorf("lz4 literal out of bounds")
		}
		out = append(out, src[i:i+litLen]...)
		i += litLen
		if i >= n || len(out) >= uncompSize {
			break
		}
		if i+2 > n {
			return nil, fmt.Errorf("lz4 truncated match offset")
		}
		offset := int(src[i]) | int(src[i+1])<<8
		i += 2
		if offset == 0 || offset > len(out) {
			return nil, fmt.Errorf("lz4 invalid match offset %d (out=%d)", offset, len(out))
		}
		matchLen := (tok & 0x0F) + 4
		if (tok & 0x0F) == 15 {
			for i < n {
				b := int(src[i])
				i++
				matchLen += b
				if b != 255 {
					break
				}
			}
		}
		start := len(out) - offset
		for k := 0; k < matchLen && len(out) < uncompSize; k++ {
			out = append(out, out[start+k])
		}
	}
	return out, nil
}

func readUnityCStr(buf []byte, off int) (string, int, error) {
	if off < 0 || off >= len(buf) {
		return "", 0, fmt.Errorf("cstr offset out of range")
	}
	idx := bytes.IndexByte(buf[off:], 0)
	if idx < 0 {
		return "", 0, fmt.Errorf("unterminated cstr")
	}
	return string(buf[off : off+idx]), off + idx + 1, nil
}

func parseUnityFSHeader(f *os.File, fileSize int64) (*unityFSHeader, error) {
	var hdr [512]byte
	n, err := f.ReadAt(hdr[:], 0)
	if err != nil && n < 64 {
		return nil, err
	}
	hb := hdr[:n]
	if len(hb) < 32 || !bytes.Equal(hb[:8], []byte("UnityFS\x00")) {
		return nil, fmt.Errorf("not a UnityFS bundle")
	}
	off := 8
	ver := binary.BigEndian.Uint32(hb[off:])
	off += 4
	if _, off, err = readUnityCStr(hb, off); err != nil {
		return nil, err
	}
	if _, off, err = readUnityCStr(hb, off); err != nil {
		return nil, err
	}
	if off+20 > len(hb) {
		return nil, fmt.Errorf("truncated UnityFS header")
	}
	compBI := int(binary.BigEndian.Uint32(hb[off+8:]))
	uncompBI := int(binary.BigEndian.Uint32(hb[off+12:]))
	flags := binary.BigEndian.Uint32(hb[off+16:])
	off += 20
	if ver >= 7 {
		off = (off + 15) &^ 15
	}

	atEnd := (flags & 0x80) != 0
	var biOff int64
	if atEnd {
		biOff = fileSize - int64(compBI)
	} else {
		biOff = int64(off)
	}
	if biOff < 0 || compBI <= 0 || compBI > 32<<20 || uncompBI <= 0 || uncompBI > 64<<20 {
		return nil, fmt.Errorf("invalid blocks info bounds")
	}
	biRaw := make([]byte, compBI)
	if _, err := f.ReadAt(biRaw, biOff); err != nil {
		return nil, err
	}
	var bi []byte
	switch flags & 0x3F {
	case 0:
		bi = biRaw
	case 2, 3:
		bi, err = lz4DecompressBlock(biRaw, uncompBI)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported UnityFS blocks info compression %d", flags&0x3F)
	}
	if len(bi) < 24 {
		return nil, fmt.Errorf("blocks info too small")
	}
	p := 16 // skip 16-byte uncompressed data hash
	blkCnt := int(binary.BigEndian.Uint32(bi[p:]))
	p += 4
	if blkCnt < 0 || p+blkCnt*10+4 > len(bi) {
		return nil, fmt.Errorf("invalid block count %d", blkCnt)
	}
	blocks := make([]unityFSBlock, blkCnt)
	for i := 0; i < blkCnt; i++ {
		blocks[i] = unityFSBlock{
			uncompSize: binary.BigEndian.Uint32(bi[p:]),
			compSize:   binary.BigEndian.Uint32(bi[p+4:]),
			flags:      binary.BigEndian.Uint16(bi[p+8:]),
		}
		p += 10
	}
	nodeCnt := int(binary.BigEndian.Uint32(bi[p:]))
	p += 4
	nodes := make([]unityFSNode, 0, nodeCnt)
	for i := 0; i < nodeCnt; i++ {
		if p+20 > len(bi) {
			return nil, fmt.Errorf("truncated node table")
		}
		no := binary.BigEndian.Uint64(bi[p:])
		ns := binary.BigEndian.Uint64(bi[p+8:])
		nf := binary.BigEndian.Uint32(bi[p+16:])
		p += 20
		var name string
		name, p, err = readUnityCStr(bi, p)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, unityFSNode{offset: no, size: ns, flags: nf, name: name})
	}
	var dataOff int64
	if atEnd {
		dataOff = int64(off)
	} else {
		dataOff = int64(off + compBI)
	}
	if ver >= 7 && (flags&0x200) != 0 {
		dataOff = (dataOff + 15) &^ 15
	}
	return &unityFSHeader{
		version:    ver,
		blocks:     blocks,
		nodes:      nodes,
		dataOffset: dataOff,
	}, nil
}

// ReadUnityFSNode selectively decompresses ONLY the LZ4 blocks overlapping nodeName.
func ReadUnityFSNode(path, nodeName string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	hdr, err := parseUnityFSHeader(f, fi.Size())
	if err != nil {
		return nil, err
	}
	var target *unityFSNode
	for i := range hdr.nodes {
		if hdr.nodes[i].name == nodeName {
			target = &hdr.nodes[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("node %q not found in %s", nodeName, path)
	}
	if target.size > 256<<20 {
		return nil, fmt.Errorf("node %q too large (%d bytes)", nodeName, target.size)
	}
	tStart := target.offset
	tEnd := target.offset + target.size
	out := make([]byte, 0, target.size)
	var uPos uint64
	cPos := hdr.dataOffset
	for _, blk := range hdr.blocks {
		uSz := uint64(blk.uncompSize)
		cSz := int64(blk.compSize)
		if uPos+uSz > tStart && uPos < tEnd {
			comp := make([]byte, cSz)
			if _, err := f.ReadAt(comp, cPos); err != nil {
				return nil, err
			}
			var dec []byte
			switch blk.flags & 0x3F {
			case 0:
				dec = comp
			case 2, 3:
				dec, err = lz4DecompressBlock(comp, int(blk.uncompSize))
				if err != nil {
					return nil, err
				}
			default:
				return nil, fmt.Errorf("unsupported block compression %d", blk.flags&0x3F)
			}
			s0 := uint64(0)
			if tStart > uPos {
				s0 = tStart - uPos
			}
			s1 := uint64(len(dec))
			if tEnd-uPos < s1 {
				s1 = tEnd - uPos
			}
			out = append(out, dec[s0:s1]...)
		}
		uPos += uSz
		cPos += cSz
	}
	return out, nil
}

// UnpackUnityFSNodes unpacks all nodes from a single-asset Master Duel UnityFS bundle.
func UnpackUnityFSNodes(path string) (map[string][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	hdr, err := parseUnityFSHeader(f, fi.Size())
	if err != nil {
		return nil, err
	}
	var totalUncomp uint64
	for _, blk := range hdr.blocks {
		totalUncomp += uint64(blk.uncompSize)
	}
	if totalUncomp > 48<<20 {
		return nil, fmt.Errorf("bundle too large to unpack in memory (%d bytes)", totalUncomp)
	}
	blob := make([]byte, 0, totalUncomp)
	cPos := hdr.dataOffset
	for _, blk := range hdr.blocks {
		comp := make([]byte, blk.compSize)
		if _, err := f.ReadAt(comp, cPos); err != nil {
			return nil, err
		}
		cPos += int64(blk.compSize)
		switch blk.flags & 0x3F {
		case 0:
			blob = append(blob, comp...)
		case 2, 3:
			dec, err := lz4DecompressBlock(comp, int(blk.uncompSize))
			if err != nil {
				return nil, err
			}
			blob = append(blob, dec...)
		default:
			return nil, fmt.Errorf("unsupported block compression %d", blk.flags&0x3F)
		}
	}
	res := make(map[string][]byte, len(hdr.nodes))
	for _, n := range hdr.nodes {
		if n.offset+n.size <= uint64(len(blob)) {
			res[n.name] = blob[n.offset : n.offset+n.size]
		}
	}
	return res, nil
}

type unityAudioClipRef struct {
	Name   string
	Offset uint64
	Size   uint64
}

// ParseUnityAudioClipsInAssets locates all AudioClip entries inside a Unity serialized
// assets file (e.g. resources.assets) that stream from resourceFileName (e.g. "resources.resource").
func ParseUnityAudioClipsInAssets(ra []byte, resourceFileName string) []unityAudioClipRef {
	marker := make([]byte, 4+len(resourceFileName))
	binary.LittleEndian.PutUint32(marker[0:4], uint32(len(resourceFileName)))
	copy(marker[4:], resourceFileName)
	alignedMarkerLen := 4 + ((len(resourceFileName) + 3) &^ 3)

	var clips []unityAudioClipRef
	pos := 0
	for {
		idx := bytes.Index(ra[pos:], marker)
		if idx < 0 {
			break
		}
		idx += pos
		pos = idx + len(marker)
		if idx+alignedMarkerLen+16 > len(ra) {
			continue
		}
		rOff := binary.LittleEndian.Uint64(ra[idx+alignedMarkerLen:])
		rSz := binary.LittleEndian.Uint64(ra[idx+alignedMarkerLen+8:])
		if rSz == 0 || rSz > 32<<20 {
			continue
		}
		// Walk backwards to locate the length-prefixed ASCII AudioClip m_Name.
		var name string
		for back := 36; back <= 128; back += 4 {
			cand := idx - back
			if cand < 0 {
				break
			}
			nlen := int(binary.LittleEndian.Uint32(ra[cand:]))
			if nlen < 3 || nlen > 64 || cand+4+nlen > idx {
				continue
			}
			aligned := (nlen + 3) &^ 3
			gap := idx - (cand + 4 + aligned)
			if gap != 28 && gap != 32 && gap != 36 {
				continue
			}
			rawNm := ra[cand+4 : cand+4+nlen]
			valid := true
			for _, b := range rawNm {
				if b < 32 || b >= 127 {
					valid = false
					break
				}
			}
			if valid {
				name = string(rawNm)
				break
			}
		}
		if name != "" {
			clips = append(clips, unityAudioClipRef{Name: name, Offset: rOff, Size: rSz})
		}
	}
	return clips
}

// ParseUnityTexture2D extracts width, height, Unity TextureFormat, and pixel data
// from a single-Texture2D Master Duel UnityFS bundle (cab + .resS).
func ParseUnityTexture2D(cab, resS []byte) (width, height, format int, pixels []byte, ok bool) {
	if len(cab) < 64 || len(resS) == 0 {
		return 0, 0, 0, nil, false
	}
	// In Unity Texture2D (Unity 2020/2021+):
	// m_Width(i32), m_Height(i32), m_CompleteImageSize(i32/u32), m_MipsStripped(i32), m_TextureFormat(i32)
	// Scan 4-byte aligned offsets in cab for a valid (w, h, completeSize, mipsStripped<=16, format in {4,10,12,25})
	// whose top mip level fits cleanly within resS!
	resLen := len(resS)
	for off := 0; off+20 <= len(cab); off += 4 {
		w := int(binary.LittleEndian.Uint32(cab[off:]))
		h := int(binary.LittleEndian.Uint32(cab[off+4:]))
		compSz := int(binary.LittleEndian.Uint32(cab[off+8:]))
		mipsStripped := int(binary.LittleEndian.Uint32(cab[off+12:]))
		fmtID := int(binary.LittleEndian.Uint32(cab[off+16:]))
		if w < 16 || w > 4096 || h < 16 || h > 4096 {
			continue
		}
		if mipsStripped < 0 || mipsStripped > 12 {
			continue
		}
		var topMipBytes int
		switch fmtID {
		case 4: // RGBA32
			topMipBytes = w * h * 4
		case 10: // DXT1 (BC1)
			topMipBytes = ((w + 3) / 4) * ((h + 3) / 4) * 8
		case 12: // DXT5 (BC3)
			topMipBytes = ((w + 3) / 4) * ((h + 3) / 4) * 16
		case 25: // BC7 (BPTC)
			topMipBytes = ((w + 3) / 4) * ((h + 3) / 4) * 16
		default:
			continue
		}
		if compSz < topMipBytes || compSz > resLen || topMipBytes > resLen {
			continue
		}
		// Prefer exact match with resS length (allowing small mip-chain tail padding)
		if resLen-compSz <= 64 || compSz == resLen {
			return w, h, fmtID, resS[:topMipBytes], true
		}
	}
	return 0, 0, 0, nil, false
}
