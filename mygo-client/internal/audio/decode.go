package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	mp3 "github.com/hajimehoshi/go-mp3"
)

const TargetSampleRate = 44100

// DecodeFile decodes a .wav or .mp3 audio file into interleaved stereo 44100 Hz int16 PCM.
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
		return decodeMP3(f)
	default:
		return nil, fmt.Errorf("unsupported audio format: %s", ext)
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
	// go-mp3 always outputs 16-bit LE stereo PCM at dec.SampleRate()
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

func decodeWAV(raw []byte) ([]int16, error) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("invalid WAV header")
	}
	var audioFormat, channels, bitsPerSample uint16
	var sampleRate uint32
	var dataChunk []byte

	pos := 12
	for pos+8 <= len(raw) {
		id := string(raw[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if size < 0 || pos+size > len(raw) {
			// Handle truncated last chunk gracefully if it's data
			if id == "data" && pos < len(raw) {
				dataChunk = raw[pos:]
			}
			break
		}
		chunk := raw[pos : pos+size]
		switch id {
		case "fmt ":
			if len(chunk) >= 16 {
				audioFormat = binary.LittleEndian.Uint16(chunk[0:2])
				channels = binary.LittleEndian.Uint16(chunk[2:4])
				sampleRate = binary.LittleEndian.Uint32(chunk[4:8])
				bitsPerSample = binary.LittleEndian.Uint16(chunk[14:16])
			}
		case "data":
			dataChunk = chunk
		}
		pos += size
		if size%2 == 1 {
			pos++
		}
	}

	if len(dataChunk) == 0 || channels == 0 || sampleRate == 0 {
		return nil, fmt.Errorf("incomplete WAV chunks")
	}

	bytesPerSample := int(bitsPerSample) / 8
	if bytesPerSample <= 0 {
		return nil, fmt.Errorf("invalid bits per sample: %d", bitsPerSample)
	}
	frameSize := bytesPerSample * int(channels)
	frameCount := len(dataChunk) / frameSize
	stereo := make([]int16, frameCount*2)

	readSample := func(off int) int16 {
		switch {
		case audioFormat == 1 && bitsPerSample == 8:
			return int16((int(dataChunk[off]) - 128) << 8)
		case audioFormat == 1 && bitsPerSample == 16:
			return int16(binary.LittleEndian.Uint16(dataChunk[off:]))
		case audioFormat == 1 && bitsPerSample == 24:
			v := int32(dataChunk[off]) | int32(dataChunk[off+1])<<8 | int32(int8(dataChunk[off+2]))<<16
			return int16(v >> 8)
		case audioFormat == 3 && bitsPerSample == 32:
			f := math.Float32frombits(binary.LittleEndian.Uint32(dataChunk[off:]))
			if f > 1 {
				f = 1
			} else if f < -1 {
				f = -1
			}
			return int16(f * 32767)
		default:
			return 0
		}
	}

	for i := 0; i < frameCount; i++ {
		base := i * frameSize
		l := readSample(base)
		r := l
		if channels >= 2 {
			r = readSample(base + bytesPerSample)
		}
		stereo[i*2] = l
		stereo[i*2+1] = r
	}

	if int(sampleRate) != TargetSampleRate {
		return resampleStereo(stereo, int(sampleRate), TargetSampleRate), nil
	}
	return stereo, nil
}

// resampleStereo performs clean linear interpolation resampling on interleaved stereo int16 PCM.
func resampleStereo(in []int16, fromRate, toRate int) []int16 {
	inFrames := len(in) / 2
	if inFrames == 0 || fromRate <= 0 || toRate <= 0 {
		return nil
	}
	if fromRate == toRate {
		return in
	}
	outFrames := int(int64(inFrames) * int64(toRate) / int64(fromRate))
	if outFrames <= 0 {
		return nil
	}
	out := make([]int16, outFrames*2)
	ratio := float64(fromRate) / float64(toRate)
	for i := 0; i < outFrames; i++ {
		srcPos := float64(i) * ratio
		idx := int(srcPos)
		frac := srcPos - float64(idx)
		next := idx + 1
		if next >= inFrames {
			next = inFrames - 1
		}
		if idx >= inFrames {
			idx = inFrames - 1
		}
		l := float64(in[idx*2])*(1-frac) + float64(in[next*2])*frac
		r := float64(in[idx*2+1])*(1-frac) + float64(in[next*2+1])*frac
		out[i*2] = clamp16(int32(l))
		out[i*2+1] = clamp16(int32(r))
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

// Ensure bytes package stays used for potential future buffer decoding.
var _ = bytes.NewReader
