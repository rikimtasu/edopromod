package audio

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	mp3 "github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
)

const TargetSampleRate = 44100

// SupportedExtensions lists all pure-Go audio formats decoded natively without CGO.
var supportedExts = []string{".wav", ".mp3", ".ogg", ".flac", ".aiff", ".aif"}

// SupportedExtensions returns a copy of all supported audio file extensions.
func SupportedExtensions() []string {
	out := make([]string, len(supportedExts))
	copy(out, supportedExts)
	return out
}

// IsSupportedAudioExt reports whether ext (e.g. ".ogg") is natively supported.
func IsSupportedAudioExt(ext string) bool {
	ext = strings.ToLower(ext)
	for _, s := range supportedExts {
		if ext == s {
			return true
		}
	}
	return false
}

// FormatTag returns an uppercase short format tag for display in the Jukebox ("MP3", "OGG", "FLAC", "WAV", "AIFF").
func FormatTag(path string) string {
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(path)), ".")
	if ext == "AIF" {
		return "AIFF"
	}
	if ext == "" {
		return "AUDIO"
	}
	return ext
}

// DecodeFile decodes .wav, .mp3, .ogg (Ogg Vorbis), .flac, or .aiff/.aif audio into
// interleaved stereo 44100 Hz int16 PCM.
func DecodeFile(path string) ([]int16, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".wav":
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return decodeWAV(raw)
	case ".mp3":
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return decodeMP3(bufio.NewReaderSize(f, 64*1024))
	case ".ogg":
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return decodeOGG(bufio.NewReaderSize(f, 64*1024))
	case ".flac":
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return decodeFLAC(bufio.NewReaderSize(f, 64*1024))
	case ".aiff", ".aif":
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return decodeAIFF(raw)
	default:
		return nil, fmt.Errorf("unsupported audio format: %s", ext)
	}
}

// StreamDecodeFile decodes an audio file progressively in ~185ms–370ms stereo 44100 Hz int16 PCM chunks
// so BGM playback begins almost immediately instead of waiting for full-file decoding.
// Returning false from onChunk aborts decoding early (e.g. when the user switches tracks).
func StreamDecodeFile(path string, onChunk func(chunk []int16) bool) error {
	if onChunk == nil {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp3":
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return streamDecodeMP3(bufio.NewReaderSize(f, 64*1024), onChunk)
	case ".ogg":
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return streamDecodeOGG(bufio.NewReaderSize(f, 64*1024), onChunk)
	case ".flac":
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return streamDecodeFLAC(bufio.NewReaderSize(f, 64*1024), onChunk)
	default:
		pcm, err := DecodeFile(path)
		if err != nil {
			return err
		}
		if len(pcm) > 0 {
			onChunk(pcm)
		}
		return nil
	}
}

func streamDecodeMP3(r io.Reader, onChunk func([]int16) bool) error {
	dec, err := mp3.NewDecoder(r)
	if err != nil {
		return err
	}
	sr := dec.SampleRate()
	// Start with a compact ~185ms initial chunk so audio begins within ~15ms, then stream ~370ms chunks.
	buf := make([]byte, 32768)
	var carry [4]byte
	carryLen := 0
	first := true
	for {
		n, rErr := dec.Read(buf)
		if n > 0 {
			total := carryLen + n
			aligned := (total / 4) * 4
			if aligned > 0 {
				samples := make([]int16, aligned/2)
				for i := 0; i < aligned/2; i++ {
					var b0, b1 byte
					off := i * 2
					if off < carryLen {
						b0 = carry[off]
					} else {
						b0 = buf[off-carryLen]
					}
					if off+1 < carryLen {
						b1 = carry[off+1]
					} else {
						b1 = buf[off+1-carryLen]
					}
					samples[i] = int16(uint16(b0) | uint16(b1)<<8)
				}
				if sr != TargetSampleRate && sr > 0 {
					samples = resampleStereo(samples, sr, TargetSampleRate)
				}
				if !onChunk(samples) {
					return nil
				}
			}
			rem := total - aligned
			if rem > 0 {
				for i := 0; i < rem; i++ {
					off := aligned + i
					if off < carryLen {
						carry[i] = carry[off]
					} else {
						carry[i] = buf[off-carryLen]
					}
				}
			}
			carryLen = rem
			if first {
				first = false
				buf = make([]byte, 65536)
			}
		}
		if rErr == io.EOF {
			return nil
		}
		if rErr != nil {
			return rErr
		}
	}
}

func streamDecodeOGG(r io.Reader, onChunk func([]int16) bool) error {
	dec, err := oggvorbis.NewReader(r)
	if err != nil {
		return err
	}
	ch := dec.Channels()
	sr := dec.SampleRate()
	if ch <= 0 {
		return fmt.Errorf("empty ogg vorbis stream")
	}
	fbuf := make([]float32, 8192*ch)
	first := true
	for {
		n, rErr := dec.Read(fbuf)
		if n > 0 {
			frames := n / ch
			if frames > 0 {
				out := make([]int16, frames*2)
				for f := 0; f < frames; f++ {
					l := floatToInt16(fbuf[f*ch])
					rVal := l
					if ch >= 2 {
						rVal = floatToInt16(fbuf[f*ch+1])
					}
					out[f*2] = l
					out[f*2+1] = rVal
				}
				if sr != TargetSampleRate && sr > 0 {
					out = resampleStereo(out, sr, TargetSampleRate)
				}
				if !onChunk(out) {
					return nil
				}
			}
			if first {
				first = false
				fbuf = make([]float32, 16384*ch)
			}
		}
		if rErr == io.EOF {
			return nil
		}
		if rErr != nil {
			return rErr
		}
	}
}

func streamDecodeFLAC(r io.Reader, onChunk func([]int16) bool) error {
	stream, err := flac.New(r)
	if err != nil {
		return err
	}
	defer stream.Close()

	info := stream.Info
	if info == nil || info.NChannels == 0 {
		return fmt.Errorf("invalid flac stream info")
	}
	bps := int(info.BitsPerSample)
	if bps <= 0 {
		bps = 16
	}
	shift := bps - 16
	sr := int(info.SampleRate)
	chunk := make([]int16, 0, 16384)
	flush := func() bool {
		if len(chunk) == 0 {
			return true
		}
		emit := chunk
		if sr != TargetSampleRate && sr > 0 {
			emit = resampleStereo(chunk, sr, TargetSampleRate)
		}
		chunk = make([]int16, 0, 32768)
		return onChunk(emit)
	}

	for {
		frame, fErr := stream.ParseNext()
		if fErr == io.EOF {
			flush()
			return nil
		}
		if fErr != nil {
			flush()
			return nil
		}
		nCh := len(frame.Subframes)
		if nCh == 0 {
			continue
		}
		nSamples := len(frame.Subframes[0].Samples)
		for i := 0; i < nSamples; i++ {
			lRaw := frame.Subframes[0].Samples[i]
			rRaw := lRaw
			if nCh >= 2 && i < len(frame.Subframes[1].Samples) {
				rRaw = frame.Subframes[1].Samples[i]
			}
			chunk = append(chunk, scaleBitDepth(lRaw, shift), scaleBitDepth(rRaw, shift))
		}
		if len(chunk) >= 16384 {
			if !flush() {
				return nil
			}
		}
	}
}

func decodeMP3(r io.Reader) ([]int16, error) {
	dec, err := mp3.NewDecoder(r)
	if err != nil {
		return nil, err
	}
	pcmBytes, err := io.ReadAll(dec)
	if err != nil {
		return nil, err
	}
	if len(pcmBytes) < 4 {
		return nil, fmt.Errorf("empty mp3 stream")
	}
	sampleCount := len(pcmBytes) / 2
	samples := make([]int16, sampleCount)
	for i := 0; i < sampleCount; i++ {
		samples[i] = int16(binary.LittleEndian.Uint16(pcmBytes[i*2:]))
	}
	if dec.SampleRate() != TargetSampleRate && dec.SampleRate() > 0 {
		return resampleStereo(samples, dec.SampleRate(), TargetSampleRate), nil
	}
	return samples, nil
}

func decodeOGG(r io.Reader) ([]int16, error) {
	floats, format, err := oggvorbis.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if format == nil || format.Channels <= 0 || len(floats) == 0 {
		return nil, fmt.Errorf("empty ogg vorbis stream")
	}
	ch := format.Channels
	frames := len(floats) / ch
	out := make([]int16, frames*2)
	for f := 0; f < frames; f++ {
		l := floatToInt16(floats[f*ch])
		rVal := l
		if ch >= 2 {
			rVal = floatToInt16(floats[f*ch+1])
		}
		out[f*2] = l
		out[f*2+1] = rVal
	}
	if format.SampleRate != TargetSampleRate && format.SampleRate > 0 {
		return resampleStereo(out, format.SampleRate, TargetSampleRate), nil
	}
	return out, nil
}

func decodeFLAC(r io.Reader) ([]int16, error) {
	stream, err := flac.New(r)
	if err != nil {
		return nil, err
	}
	defer stream.Close()

	info := stream.Info
	if info == nil || info.NChannels == 0 {
		return nil, fmt.Errorf("invalid flac stream info")
	}
	bps := int(info.BitsPerSample)
	if bps <= 0 {
		bps = 16
	}
	shift := bps - 16
	var out []int16

	for {
		frame, err := stream.ParseNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(out) > 0 {
				break
			}
			return nil, err
		}
		nCh := len(frame.Subframes)
		if nCh == 0 {
			continue
		}
		nSamples := len(frame.Subframes[0].Samples)
		for i := 0; i < nSamples; i++ {
			lRaw := frame.Subframes[0].Samples[i]
			rRaw := lRaw
			if nCh >= 2 && i < len(frame.Subframes[1].Samples) {
				rRaw = frame.Subframes[1].Samples[i]
			}
			out = append(out, scaleBitDepth(lRaw, shift), scaleBitDepth(rRaw, shift))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty flac audio")
	}
	sr := int(info.SampleRate)
	if sr != TargetSampleRate && sr > 0 {
		return resampleStereo(out, sr, TargetSampleRate), nil
	}
	return out, nil
}

func decodeAIFF(raw []byte) ([]int16, error) {
	if len(raw) < 12 || !bytes.Equal(raw[0:4], []byte("FORM")) || !bytes.Equal(raw[8:12], []byte("AIFF")) {
		return nil, fmt.Errorf("invalid AIFF header")
	}
	var channels, sampleSize, sampleRate int
	var ssnd []byte

	pos := 12
	for pos+8 <= len(raw) {
		id := string(raw[pos : pos+4])
		size := int(binary.BigEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if size < 0 || pos+size > len(raw) {
			break
		}
		chunk := raw[pos : pos+size]
		switch id {
		case "COMM":
			if len(chunk) >= 18 {
				channels = int(binary.BigEndian.Uint16(chunk[0:2]))
				sampleSize = int(binary.BigEndian.Uint16(chunk[6:8]))
				sampleRate = parseExtended80(chunk[8:18])
			}
		case "SSND":
			if len(chunk) >= 8 {
				offset := int(binary.BigEndian.Uint32(chunk[0:4]))
				if 8+offset <= len(chunk) {
					ssnd = chunk[8+offset:]
				}
			}
		}
		pos += size
		if size%2 == 1 {
			pos++
		}
	}
	if channels <= 0 || len(ssnd) == 0 || sampleRate <= 0 {
		return nil, fmt.Errorf("incomplete AIFF stream")
	}
	bytesPerSample := (sampleSize + 7) / 8
	if bytesPerSample < 1 || bytesPerSample > 3 {
		return nil, fmt.Errorf("unsupported AIFF bit depth: %d", sampleSize)
	}
	frameBytes := channels * bytesPerSample
	frames := len(ssnd) / frameBytes
	out := make([]int16, frames*2)
	readBE := func(off int) int16 {
		switch bytesPerSample {
		case 1:
			return int16(int8(ssnd[off])) << 8
		case 2:
			return int16(binary.BigEndian.Uint16(ssnd[off:]))
		case 3:
			v := (int32(int8(ssnd[off])) << 16) | (int32(ssnd[off+1]) << 8) | int32(ssnd[off+2])
			return int16(v >> 8)
		}
		return 0
	}
	for f := 0; f < frames; f++ {
		base := f * frameBytes
		l := readBE(base)
		rVal := l
		if channels >= 2 {
			rVal = readBE(base + bytesPerSample)
		}
		out[f*2] = l
		out[f*2+1] = rVal
	}
	if sampleRate != TargetSampleRate {
		return resampleStereo(out, sampleRate, TargetSampleRate), nil
	}
	return out, nil
}

func parseExtended80(b []byte) int {
	if len(b) < 10 {
		return TargetSampleRate
	}
	exp := int(binary.BigEndian.Uint16(b[0:2])&0x7fff) - 16383
	hi := binary.BigEndian.Uint32(b[2:6])
	if exp < 0 || exp > 30 {
		return TargetSampleRate
	}
	val := int(hi >> uint(31-exp))
	if val <= 0 {
		return TargetSampleRate
	}
	return val
}

func decodeWAV(raw []byte) ([]int16, error) {
	if len(raw) < 44 || !bytes.Equal(raw[0:4], []byte("RIFF")) || !bytes.Equal(raw[8:12], []byte("WAVE")) {
		return nil, fmt.Errorf("invalid WAV header")
	}

	var audioFmt uint16
	var channels uint16
	var sampleRate uint32
	var bitsPerSample uint16
	var dataChunk []byte

	pos := 12
	for pos+8 <= len(raw) {
		chunkID := string(raw[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if chunkSize < 0 || pos+chunkSize > len(raw) {
			if chunkID == "data" && pos < len(raw) {
				dataChunk = raw[pos:]
			}
			break
		}
		switch chunkID {
		case "fmt ":
			if chunkSize >= 16 {
				audioFmt = binary.LittleEndian.Uint16(raw[pos : pos+2])
				channels = binary.LittleEndian.Uint16(raw[pos+2 : pos+4])
				sampleRate = binary.LittleEndian.Uint32(raw[pos+4 : pos+8])
				bitsPerSample = binary.LittleEndian.Uint16(raw[pos+14 : pos+16])
			}
		case "data":
			dataChunk = raw[pos : pos+chunkSize]
		}
		pos += chunkSize
		if chunkSize%2 == 1 {
			pos++
		}
	}

	if len(dataChunk) == 0 || channels == 0 || sampleRate == 0 {
		return nil, fmt.Errorf("incomplete WAV data")
	}

	bytesPerSample := int(bitsPerSample) / 8
	if bytesPerSample <= 0 {
		return nil, fmt.Errorf("invalid bitsPerSample: %d", bitsPerSample)
	}
	frameBytes := int(channels) * bytesPerSample
	frames := len(dataChunk) / frameBytes
	if frames == 0 {
		return nil, fmt.Errorf("empty WAV frames")
	}

	readSample := func(off int) int16 {
		switch {
		case audioFmt == 1 && bitsPerSample == 8:
			return int16(int(dataChunk[off])-128) << 8
		case audioFmt == 1 && bitsPerSample == 16:
			return int16(binary.LittleEndian.Uint16(dataChunk[off:]))
		case audioFmt == 1 && bitsPerSample == 24:
			v := int32(dataChunk[off]) | (int32(dataChunk[off+1]) << 8) | (int32(int8(dataChunk[off+2])) << 16)
			return int16(v >> 8)
		case audioFmt == 1 && bitsPerSample == 32:
			v := int32(binary.LittleEndian.Uint32(dataChunk[off:]))
			return int16(v >> 16)
		case audioFmt == 3 && bitsPerSample == 32:
			f := math.Float32frombits(binary.LittleEndian.Uint32(dataChunk[off:]))
			return floatToInt16(f)
		default:
			return 0
		}
	}

	stereo := make([]int16, frames*2)
	for f := 0; f < frames; f++ {
		base := f * frameBytes
		l := readSample(base)
		r := l
		if channels >= 2 {
			r = readSample(base + bytesPerSample)
		}
		stereo[f*2] = l
		stereo[f*2+1] = r
	}

	if int(sampleRate) != TargetSampleRate {
		return resampleStereo(stereo, int(sampleRate), TargetSampleRate), nil
	}
	return stereo, nil
}

func floatToInt16(f float32) int16 {
	if f > 1 {
		f = 1
	} else if f < -1 {
		f = -1
	}
	return int16(f * 32767)
}

func scaleBitDepth(v int32, shift int) int16 {
	if shift > 0 {
		return clamp16(v >> uint(shift))
	}
	if shift < 0 {
		return clamp16(v << uint(-shift))
	}
	return clamp16(v)
}

// resampleStereo performs linear interpolation resampling on interleaved stereo int16 PCM.
func resampleStereo(in []int16, fromRate, toRate int) []int16 {
	inFrames := len(in) / 2
	if inFrames < 2 || fromRate <= 0 || toRate <= 0 {
		return in
	}
	ratio := float64(fromRate) / float64(toRate)
	outFrames := int(math.Ceil(float64(inFrames) / ratio))
	if outFrames < 1 {
		outFrames = 1
	}
	out := make([]int16, outFrames*2)
	for i := 0; i < outFrames; i++ {
		srcPos := float64(i) * ratio
		idx := int(srcPos)
		frac := srcPos - float64(idx)
		if idx >= inFrames-1 {
			out[i*2] = in[(inFrames-1)*2]
			out[i*2+1] = in[(inFrames-1)*2+1]
			continue
		}
		l0, r0 := float64(in[idx*2]), float64(in[idx*2+1])
		l1, r1 := float64(in[(idx+1)*2]), float64(in[(idx+1)*2+1])
		out[i*2] = clamp16(int32(l0 + (l1-l0)*frac))
		out[i*2+1] = clamp16(int32(r0 + (r1-r0)*frac))
	}
	return out
}

func clamp16(v int32) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}
