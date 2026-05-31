// Package wav implements just enough of the RIFF/WAVE container to read common
// PCM (and 32-bit float) files into interleaved int16 samples and to write
// 16-bit PCM files back out. It has no external dependencies, so WAV in / WAV
// out works without ffmpeg installed.
package wav

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// Audio holds decoded interleaved 16-bit PCM samples plus their format.
type Audio struct {
	Samples    []int16 // interleaved: frame0ch0, frame0ch1, frame1ch0, ...
	SampleRate int
	Channels   int
}

// Frames returns the number of sample frames (per-channel sample count).
func (a *Audio) Frames() int {
	if a.Channels == 0 {
		return 0
	}
	return len(a.Samples) / a.Channels
}

const (
	formatPCM        = 0x0001
	formatFloat      = 0x0003
	formatExtensible = 0xFFFE
)

// ReadFile decodes a WAV file at path.
func ReadFile(path string) (*Audio, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Read(f)
}

// Read decodes WAV data from r.
func Read(r io.Reader) (*Audio, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("wav: not a RIFF/WAVE file")
	}

	var (
		audioFormat   uint16
		channels      uint16
		sampleRate    uint32
		bitsPerSample uint16
		pcm           []byte
		haveFmt       bool
		haveData      bool
	)

	pos := 12
	for pos+8 <= len(data) {
		id := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		body := pos + 8
		if body+size > len(data) {
			size = len(data) - body // tolerate truncated/streamed sizes
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, errors.New("wav: fmt chunk too small")
			}
			c := data[body : body+size]
			audioFormat = binary.LittleEndian.Uint16(c[0:2])
			channels = binary.LittleEndian.Uint16(c[2:4])
			sampleRate = binary.LittleEndian.Uint32(c[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(c[14:16])
			if audioFormat == formatExtensible && size >= 40 {
				// The real format lives in the first 2 bytes of the SubFormat GUID.
				audioFormat = binary.LittleEndian.Uint16(c[24:26])
			}
			haveFmt = true
		case "data":
			pcm = data[body : body+size]
			haveData = true
		}
		// Chunks are word-aligned: skip a pad byte after odd-sized chunks.
		pos = body + size
		if size%2 == 1 {
			pos++
		}
	}

	if !haveFmt {
		return nil, errors.New("wav: missing fmt chunk")
	}
	if !haveData {
		return nil, errors.New("wav: missing data chunk")
	}
	if channels == 0 {
		return nil, errors.New("wav: zero channels")
	}

	samples, err := toInt16(pcm, audioFormat, int(bitsPerSample))
	if err != nil {
		return nil, err
	}
	return &Audio{
		Samples:    samples,
		SampleRate: int(sampleRate),
		Channels:   int(channels),
	}, nil
}

// toInt16 converts a raw PCM/float byte buffer into normalized int16 samples.
func toInt16(pcm []byte, format uint16, bits int) ([]int16, error) {
	switch {
	case format == formatPCM && bits == 8:
		// 8-bit WAV is unsigned, centred on 128.
		out := make([]int16, len(pcm))
		for i, b := range pcm {
			out[i] = int16(int(b)-128) << 8
		}
		return out, nil

	case format == formatPCM && bits == 16:
		n := len(pcm) / 2
		out := make([]int16, n)
		for i := 0; i < n; i++ {
			out[i] = int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		}
		return out, nil

	case format == formatPCM && bits == 24:
		n := len(pcm) / 3
		out := make([]int16, n)
		for i := 0; i < n; i++ {
			b := pcm[i*3:]
			v := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
			if v&0x800000 != 0 {
				v |= ^int32(0xFFFFFF) // sign-extend
			}
			out[i] = int16(v >> 8)
		}
		return out, nil

	case format == formatPCM && bits == 32:
		n := len(pcm) / 4
		out := make([]int16, n)
		for i := 0; i < n; i++ {
			v := int32(binary.LittleEndian.Uint32(pcm[i*4:]))
			out[i] = int16(v >> 16)
		}
		return out, nil

	case format == formatFloat && bits == 32:
		n := len(pcm) / 4
		out := make([]int16, n)
		for i := 0; i < n; i++ {
			f := math.Float32frombits(binary.LittleEndian.Uint32(pcm[i*4:]))
			out[i] = floatToInt16(float64(f))
		}
		return out, nil

	default:
		return nil, fmt.Errorf("wav: unsupported format=0x%04X bits=%d "+
			"(supported: PCM 8/16/24/32-bit, float 32-bit)", format, bits)
	}
}

func floatToInt16(f float64) int16 {
	v := math.Round(f * 32767)
	if v > 32767 {
		v = 32767
	} else if v < -32768 {
		v = -32768
	}
	return int16(v)
}

// WriteFile writes a 16-bit PCM WAV file to path.
func WriteFile(path string, a *Audio) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := Write(f, a); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Write encodes a as a 16-bit PCM WAV stream to w.
func Write(w io.Writer, a *Audio) error {
	const bitsPerSample = 16
	channels := a.Channels
	blockAlign := channels * bitsPerSample / 8
	byteRate := a.SampleRate * blockAlign
	dataSize := len(a.Samples) * 2

	var hdr [44]byte
	copy(hdr[0:4], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(36+dataSize))
	copy(hdr[8:12], "WAVE")
	copy(hdr[12:16], "fmt ")
	binary.LittleEndian.PutUint32(hdr[16:20], 16)
	binary.LittleEndian.PutUint16(hdr[20:22], formatPCM)
	binary.LittleEndian.PutUint16(hdr[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(a.SampleRate))
	binary.LittleEndian.PutUint32(hdr[28:32], uint32(byteRate))
	binary.LittleEndian.PutUint16(hdr[32:34], uint16(blockAlign))
	binary.LittleEndian.PutUint16(hdr[34:36], bitsPerSample)
	copy(hdr[36:40], "data")
	binary.LittleEndian.PutUint32(hdr[40:44], uint32(dataSize))

	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}

	buf := make([]byte, len(a.Samples)*2)
	for i, s := range a.Samples {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(s))
	}
	_, err := w.Write(buf)
	return err
}
