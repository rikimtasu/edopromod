package audio

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	mp3 "github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
)

// bgmStream decodes BGM tracks incrementally from disk in small PCM chunks (~16-32 KB)
// instead of holding 30-100 MB of uncompressed PCM in RAM per track.
type bgmStream interface {
	// ReadChunk decodes up to maxSamples interleaved stereo 44.1kHz int16 samples.
	// The returned slice may be reused on the next ReadChunk call.
	ReadChunk(maxSamples int) (samples []int16, eof bool, err error)
	// SeekFraction seeks to a normalized position in [0, 1] and returns the new frame position at TargetSampleRate.
	SeekFraction(frac float64) (int64, error)
	// TotalFrames returns total stereo frames at TargetSampleRate (or 0 if unknown).
	TotalFrames() int64
	// Close releases underlying file handles.
	Close() error
}

const (
	// Small uncompressed files (<= 2 MB) like short win/lose jingles decode directly into a tiny buffer.
	maxInlineAudioFileBytes = 2 << 20
	defaultStreamChunkSamps = 8192 // 4096 stereo frames (~93ms, 16 KB)
)

func openBGMStream(path string) (bgmStream, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp3":
		return openMP3Stream(path)
	case ".ogg":
		return openOGGStream(path)
	case ".flac":
		return openFLACStream(path)
	case ".wav":
		if info, err := os.Stat(path); err == nil && info.Size() > maxInlineAudioFileBytes {
			if st, err := openWAVStream(path); err == nil {
				return st, nil
			}
		}
		pcm, err := DecodeFile(path)
		if err != nil {
			return nil, err
		}
		return newPCMMemStream(pcm), nil
	case ".aiff", ".aif":
		pcm, err := DecodeFile(path)
		if err != nil {
			return nil, err
		}
		return newPCMMemStream(pcm), nil
	default:
		return nil, fmt.Errorf("unsupported audio format: %s", ext)
	}
}

// --- MP3 on-the-fly streaming ---

type mp3Stream struct {
	f           *os.File
	dec         *mp3.Decoder
	sr          int
	rawBytes    int64
	totalFrames int64
	readBuf     []byte
	outBuf      []int16
	carry       [4]byte
	carryLen    int
}

func openMP3Stream(path string) (*mp3Stream, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	dec, err := mp3.NewDecoder(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	sr := dec.SampleRate()
	if sr <= 0 {
		sr = TargetSampleRate
	}
	rawLen := dec.Length()
	var totalFrames int64
	if rawLen > 0 {
		totalFrames = (rawLen / 4) * int64(TargetSampleRate) / int64(sr)
	}
	return &mp3Stream{
		f:           f,
		dec:         dec,
		sr:          sr,
		rawBytes:    rawLen,
		totalFrames: totalFrames,
		readBuf:     make([]byte, defaultStreamChunkSamps*2),
	}, nil
}

func (s *mp3Stream) TotalFrames() int64 { return s.totalFrames }

func (s *mp3Stream) ReadChunk(maxSamples int) ([]int16, bool, error) {
	if maxSamples < 256 {
		maxSamples = 256
	}
	wantBytes := (maxSamples * 2) &^ 3
	if cap(s.readBuf) < wantBytes {
		s.readBuf = make([]byte, wantBytes)
	}
	buf := s.readBuf[:wantBytes]

	// Read until we have at least one aligned 4-byte stereo frame or hit EOF.
	for {
		n, err := s.dec.Read(buf)
		if n > 0 {
			total := s.carryLen + n
			aligned := (total / 4) * 4
			if aligned > 0 {
				numSamps := aligned / 2
				if cap(s.outBuf) < numSamps {
					s.outBuf = make([]int16, numSamps)
				}
				out := s.outBuf[:numSamps]
				for i := 0; i < numSamps; i++ {
					off := i * 2
					var b0, b1 byte
					if off < s.carryLen {
						b0 = s.carry[off]
					} else {
						b0 = buf[off-s.carryLen]
					}
					if off+1 < s.carryLen {
						b1 = s.carry[off+1]
					} else {
						b1 = buf[off+1-s.carryLen]
					}
					out[i] = int16(uint16(b0) | uint16(b1)<<8)
				}
				rem := total - aligned
				if rem > 0 {
					var nextCarry [4]byte
					for i := 0; i < rem; i++ {
						off := aligned + i
						if off < s.carryLen {
							nextCarry[i] = s.carry[off]
						} else {
							nextCarry[i] = buf[off-s.carryLen]
						}
					}
					s.carry = nextCarry
				}
				s.carryLen = rem
				if s.sr != TargetSampleRate {
					out = resampleStereo(out, s.sr, TargetSampleRate)
				}
				return out, err == io.EOF, nil
			}
			// Fewer than 4 bytes read; stash in carry and continue.
			for i := 0; i < n; i++ {
				s.carry[s.carryLen+i] = buf[i]
			}
			s.carryLen += n
		}
		if err == io.EOF {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
	}
}

func (s *mp3Stream) SeekFraction(frac float64) (int64, error) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	var off int64
	if s.rawBytes > 0 {
		off = int64(float64(s.rawBytes)*frac) &^ 3
		if off >= s.rawBytes && s.rawBytes >= 4 {
			off = (s.rawBytes - 4) &^ 3
		}
	}
	if _, err := s.dec.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}
	s.carryLen = 0
	return (off / 4) * int64(TargetSampleRate) / int64(s.sr), nil
}

func (s *mp3Stream) Close() error {
	if s.f != nil {
		err := s.f.Close()
		s.f = nil
		return err
	}
	return nil
}

// --- OGG Vorbis on-the-fly streaming ---

type oggStream struct {
	f           *os.File
	dec         *oggvorbis.Reader
	ch          int
	sr          int
	rawFrames   int64
	totalFrames int64
	fbuf        []float32
	outBuf      []int16
}

func openOGGStream(path string) (*oggStream, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	dec, err := oggvorbis.NewReader(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	ch := dec.Channels()
	sr := dec.SampleRate()
	if ch <= 0 {
		_ = f.Close()
		return nil, fmt.Errorf("empty ogg vorbis stream")
	}
	if sr <= 0 {
		sr = TargetSampleRate
	}
	rawLen := dec.Length()
	var totalFrames int64
	if rawLen > 0 {
		totalFrames = rawLen * int64(TargetSampleRate) / int64(sr)
	}
	return &oggStream{
		f:           f,
		dec:         dec,
		ch:          ch,
		sr:          sr,
		rawFrames:   rawLen,
		totalFrames: totalFrames,
		fbuf:        make([]float32, (defaultStreamChunkSamps/2)*ch),
	}, nil
}

func (s *oggStream) TotalFrames() int64 { return s.totalFrames }

func (s *oggStream) ReadChunk(maxSamples int) ([]int16, bool, error) {
	framesWant := maxSamples / 2
	if framesWant < 128 {
		framesWant = 128
	}
	needFloats := framesWant * s.ch
	if cap(s.fbuf) < needFloats {
		s.fbuf = make([]float32, needFloats)
	}
	fbuf := s.fbuf[:needFloats]
	for {
		n, err := s.dec.Read(fbuf)
		if n > 0 {
			frames := n / s.ch
			if frames > 0 {
				numSamps := frames * 2
				if cap(s.outBuf) < numSamps {
					s.outBuf = make([]int16, numSamps)
				}
				out := s.outBuf[:numSamps]
				for i := 0; i < frames; i++ {
					l := floatToInt16(fbuf[i*s.ch])
					r := l
					if s.ch >= 2 {
						r = floatToInt16(fbuf[i*s.ch+1])
					}
					out[i*2] = l
					out[i*2+1] = r
				}
				if s.sr != TargetSampleRate {
					out = resampleStereo(out, s.sr, TargetSampleRate)
				}
				return out, err == io.EOF, nil
			}
		}
		if err == io.EOF {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
	}
}

func (s *oggStream) SeekFraction(frac float64) (int64, error) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	var pos int64
	if s.rawFrames > 0 {
		pos = int64(float64(s.rawFrames) * frac)
		if pos >= s.rawFrames {
			pos = s.rawFrames - 1
		}
	}
	if err := s.dec.SetPosition(pos); err != nil {
		return 0, err
	}
	return pos * int64(TargetSampleRate) / int64(s.sr), nil
}

func (s *oggStream) Close() error {
	if s.f != nil {
		err := s.f.Close()
		s.f = nil
		return err
	}
	return nil
}

// --- FLAC on-the-fly streaming ---

type flacStream struct {
	path        string
	f           *os.File
	dec         *flac.Stream
	sr          int
	shift       int
	totalFrames int64
	pending     []int16
}

func openFLACStream(path string) (*flacStream, error) {
	st := &flacStream{path: path}
	if err := st.reopen(); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *flacStream) reopen() error {
	_ = s.Close()
	f, err := os.Open(s.path)
	if err != nil {
		return err
	}
	dec, err := flac.New(f)
	if err != nil {
		_ = f.Close()
		return err
	}
	if dec.Info == nil || dec.Info.NChannels == 0 {
		_ = dec.Close()
		_ = f.Close()
		return fmt.Errorf("invalid flac stream info")
	}
	bps := int(dec.Info.BitsPerSample)
	if bps <= 0 {
		bps = 16
	}
	sr := int(dec.Info.SampleRate)
	if sr <= 0 {
		sr = TargetSampleRate
	}
	s.f = f
	s.dec = dec
	s.sr = sr
	s.shift = bps - 16
	s.totalFrames = int64(dec.Info.NSamples) * int64(TargetSampleRate) / int64(sr)
	s.pending = s.pending[:0]
	return nil
}

func (s *flacStream) TotalFrames() int64 { return s.totalFrames }

func (s *flacStream) ReadChunk(maxSamples int) ([]int16, bool, error) {
	if maxSamples < 256 {
		maxSamples = 256
	}
	maxSamples &^= 1
	for len(s.pending) < maxSamples {
		frame, err := s.dec.ParseNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(s.pending) > 0 {
				break
			}
			return nil, true, err
		}
		nCh := len(frame.Subframes)
		if nCh == 0 {
			continue
		}
		nSamps := len(frame.Subframes[0].Samples)
		chunk := make([]int16, nSamps*2)
		for i := 0; i < nSamps; i++ {
			lRaw := frame.Subframes[0].Samples[i]
			rRaw := lRaw
			if nCh >= 2 && i < len(frame.Subframes[1].Samples) {
				rRaw = frame.Subframes[1].Samples[i]
			}
			chunk[i*2] = scaleBitDepth(lRaw, s.shift)
			chunk[i*2+1] = scaleBitDepth(rRaw, s.shift)
		}
		if s.sr != TargetSampleRate {
			chunk = resampleStereo(chunk, s.sr, TargetSampleRate)
		}
		s.pending = append(s.pending, chunk...)
	}
	if len(s.pending) == 0 {
		return nil, true, nil
	}
	n := len(s.pending)
	if n > maxSamples {
		n = maxSamples
	}
	out := make([]int16, n)
	copy(out, s.pending[:n])
	copy(s.pending, s.pending[n:])
	s.pending = s.pending[:len(s.pending)-n]
	return out, false, nil
}

func (s *flacStream) SeekFraction(frac float64) (int64, error) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	if err := s.reopen(); err != nil {
		return 0, err
	}
	targetFrame := int64(float64(s.totalFrames) * frac)
	var skipped int64
	for skipped < targetFrame {
		chunk, eof, err := s.ReadChunk(defaultStreamChunkSamps)
		if len(chunk) > 0 {
			skipped += int64(len(chunk) / 2)
		}
		if eof || err != nil {
			break
		}
	}
	return skipped, nil
}

func (s *flacStream) Close() error {
	if s.dec != nil {
		_ = s.dec.Close()
		s.dec = nil
	}
	if s.f != nil {
		err := s.f.Close()
		s.f = nil
		return err
	}
	return nil
}

// --- Large PCM16 WAV on-the-fly streaming ---

type wavStream struct {
	f           *os.File
	dataOffset  int64
	dataSize    int64
	pos         int64
	channels    int
	sr          int
	totalFrames int64
	readBuf     []byte
	outBuf      []int16
}

func openWAVStream(path string) (*wavStream, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	hdr := make([]byte, 12)
	if _, err := io.ReadFull(f, hdr); err != nil {
		_ = f.Close()
		return nil, err
	}
	if string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		_ = f.Close()
		return nil, fmt.Errorf("not a WAV file")
	}
	var audioFmt, channels, bitsPerSample uint16
	var sampleRate uint32
	var dataOffset, dataSize int64
	chunkHdr := make([]byte, 8)
	for {
		if _, err := io.ReadFull(f, chunkHdr); err != nil {
			break
		}
		id := string(chunkHdr[0:4])
		sz := int64(binary.LittleEndian.Uint32(chunkHdr[4:8]))
		curPos, _ := f.Seek(0, io.SeekCurrent)
		if id == "fmt " && sz >= 16 {
			fmtBuf := make([]byte, 16)
			if _, err := io.ReadFull(f, fmtBuf); err != nil {
				_ = f.Close()
				return nil, err
			}
			audioFmt = binary.LittleEndian.Uint16(fmtBuf[0:2])
			channels = binary.LittleEndian.Uint16(fmtBuf[2:4])
			sampleRate = binary.LittleEndian.Uint32(fmtBuf[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(fmtBuf[14:16])
			if sz > 16 {
				_, _ = f.Seek(sz-16, io.SeekCurrent)
			}
		} else if id == "data" {
			dataOffset = curPos
			dataSize = sz
			break
		} else {
			_, _ = f.Seek(sz, io.SeekCurrent)
		}
		if sz%2 == 1 {
			_, _ = f.Seek(1, io.SeekCurrent)
		}
	}
	if audioFmt != 1 || bitsPerSample != 16 || channels == 0 || sampleRate == 0 || dataSize <= 0 {
		_ = f.Close()
		return nil, fmt.Errorf("wav stream requires PCM16")
	}
	if _, err := f.Seek(dataOffset, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, err
	}
	bytesPerFrame := int64(channels) * 2
	rawFrames := dataSize / bytesPerFrame
	totalFrames := rawFrames * int64(TargetSampleRate) / int64(sampleRate)
	return &wavStream{
		f:           f,
		dataOffset:  dataOffset,
		dataSize:    dataSize,
		channels:    int(channels),
		sr:          int(sampleRate),
		totalFrames: totalFrames,
		readBuf:     make([]byte, (defaultStreamChunkSamps/2)*int(bytesPerFrame)),
	}, nil
}

func (s *wavStream) TotalFrames() int64 { return s.totalFrames }

func (s *wavStream) ReadChunk(maxSamples int) ([]int16, bool, error) {
	if s.pos >= s.dataSize {
		return nil, true, nil
	}
	bytesPerFrame := s.channels * 2
	framesWant := maxSamples / 2
	if framesWant < 128 {
		framesWant = 128
	}
	wantBytes := int64(framesWant * bytesPerFrame)
	if rem := s.dataSize - s.pos; wantBytes > rem {
		wantBytes = (rem / int64(bytesPerFrame)) * int64(bytesPerFrame)
	}
	if wantBytes <= 0 {
		return nil, true, nil
	}
	if int64(cap(s.readBuf)) < wantBytes {
		s.readBuf = make([]byte, wantBytes)
	}
	buf := s.readBuf[:wantBytes]
	n, err := io.ReadFull(s.f, buf)
	n = (n / bytesPerFrame) * bytesPerFrame
	if n == 0 {
		return nil, true, err
	}
	s.pos += int64(n)
	frames := n / bytesPerFrame
	numSamps := frames * 2
	if cap(s.outBuf) < numSamps {
		s.outBuf = make([]int16, numSamps)
	}
	out := s.outBuf[:numSamps]
	for i := 0; i < frames; i++ {
		off := i * bytesPerFrame
		l := int16(binary.LittleEndian.Uint16(buf[off:]))
		r := l
		if s.channels >= 2 {
			r = int16(binary.LittleEndian.Uint16(buf[off+2:]))
		}
		out[i*2] = l
		out[i*2+1] = r
	}
	if s.sr != TargetSampleRate {
		out = resampleStereo(out, s.sr, TargetSampleRate)
	}
	return out, s.pos >= s.dataSize, nil
}

func (s *wavStream) SeekFraction(frac float64) (int64, error) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	bytesPerFrame := int64(s.channels * 2)
	off := (int64(float64(s.dataSize)*frac) / bytesPerFrame) * bytesPerFrame
	if off >= s.dataSize && s.dataSize >= bytesPerFrame {
		off = s.dataSize - bytesPerFrame
	}
	if _, err := s.f.Seek(s.dataOffset+off, io.SeekStart); err != nil {
		return 0, err
	}
	s.pos = off
	return (off / bytesPerFrame) * int64(TargetSampleRate) / int64(s.sr), nil
}

func (s *wavStream) Close() error {
	if s.f != nil {
		err := s.f.Close()
		s.f = nil
		return err
	}
	return nil
}

// --- In-memory stream wrapper for tiny audio files (<= 2 MB) ---

type pcmMemStream struct {
	pcm []int16
	pos int
}

func newPCMMemStream(pcm []int16) *pcmMemStream {
	return &pcmMemStream{pcm: pcm}
}

func (s *pcmMemStream) TotalFrames() int64 { return int64(len(s.pcm) / 2) }

func (s *pcmMemStream) ReadChunk(maxSamples int) ([]int16, bool, error) {
	if s.pos+1 >= len(s.pcm) {
		return nil, true, nil
	}
	if maxSamples < 256 {
		maxSamples = 256
	}
	maxSamples &^= 1
	end := s.pos + maxSamples
	if end > len(s.pcm) {
		end = len(s.pcm) &^ 1
	}
	out := s.pcm[s.pos:end]
	s.pos = end
	return out, s.pos+1 >= len(s.pcm), nil
}

func (s *pcmMemStream) SeekFraction(frac float64) (int64, error) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	pos := int(float64(len(s.pcm))*frac) &^ 1
	if pos >= len(s.pcm) && len(s.pcm) >= 2 {
		pos = len(s.pcm) - 2
	}
	s.pos = pos
	return int64(pos / 2), nil
}

func (s *pcmMemStream) Close() error {
	s.pcm = nil
	return nil
}
