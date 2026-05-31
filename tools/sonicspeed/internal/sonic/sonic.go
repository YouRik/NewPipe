// Package sonic provides Go bindings around Bill Cox's Sonic library
// (https://github.com/waywardgeek/sonic), the very same time-stretching /
// pitch-shifting algorithm that ExoPlayer — and therefore NewPipe — uses for
// its playback speed and pitch controls.
//
// The C sources (sonic.c / sonic.h, Apache 2.0) are vendored next to this file
// and compiled via cgo, so the audible result matches NewPipe as closely as
// possible.
package sonic

/*
#cgo CFLAGS: -O2
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include "sonic.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// Params mirror the knobs Sonic (and NewPipe's playback dialog) expose.
//
//   - Speed  changes tempo while preserving pitch (NewPipe's "tempo" slider).
//   - Pitch  changes pitch while preserving tempo (NewPipe's "pitch" slider).
//   - Rate   resamples, changing both tempo and pitch together (the classic
//     "chipmunk" effect — equivalent to hooking tempo and pitch in NewPipe).
//   - Volume scales amplitude (1.0 = unchanged).
//
// All factors are multipliers where 1.0 means "no change". 2.0 is twice as
// fast / an octave higher, 0.5 is half as fast / an octave lower.
type Params struct {
	Speed   float64
	Pitch   float64
	Rate    float64
	Volume  float64
	Quality int // 0 (default, fast, virtually transparent) or 1 (sinc resampling)
}

// DefaultParams returns a no-op transform (everything at 1.0).
func DefaultParams() Params {
	return Params{Speed: 1, Pitch: 1, Rate: 1, Volume: 1, Quality: 0}
}

// Stream is a stateful Sonic processing stream operating on interleaved
// 16-bit PCM samples.
type Stream struct {
	s        C.sonicStream
	channels int
}

// NewStream creates a Sonic stream for the given sample rate and channel count
// and applies the transform described by p.
func NewStream(sampleRate, channels int, p Params) (*Stream, error) {
	s := C.sonicCreateStream(C.int(sampleRate), C.int(channels))
	if s == nil {
		return nil, errors.New("sonic: out of memory creating stream")
	}
	C.sonicSetSpeed(s, C.float(p.Speed))
	C.sonicSetPitch(s, C.float(p.Pitch))
	C.sonicSetRate(s, C.float(p.Rate))
	C.sonicSetVolume(s, C.float(p.Volume))
	C.sonicSetQuality(s, C.int(p.Quality))
	return &Stream{s: s, channels: channels}, nil
}

// Close releases the underlying C stream. It is safe to call more than once.
func (st *Stream) Close() {
	if st.s != nil {
		C.sonicDestroyStream(st.s)
		st.s = nil
	}
}

// Write feeds interleaved int16 samples into the stream. len(samples) must be a
// multiple of the channel count.
func (st *Stream) Write(samples []int16) error {
	if len(samples) == 0 {
		return nil
	}
	frames := len(samples) / st.channels
	ok := C.sonicWriteShortToStream(st.s,
		(*C.short)(unsafe.Pointer(&samples[0])), C.int(frames))
	if ok == 0 {
		return errors.New("sonic: out of memory while writing to stream")
	}
	return nil
}

// Flush tells Sonic to emit whatever it is still holding. Call it once after
// the last Write.
func (st *Stream) Flush() error {
	if C.sonicFlushStream(st.s) == 0 {
		return errors.New("sonic: out of memory while flushing stream")
	}
	return nil
}

// Drain appends all currently available output to dst and returns the grown
// slice.
func (st *Stream) Drain(dst []int16) []int16 {
	const framesPerRead = 4096
	buf := make([]int16, framesPerRead*st.channels)
	for {
		n := int(C.sonicReadShortFromStream(st.s,
			(*C.short)(unsafe.Pointer(&buf[0])), C.int(framesPerRead)))
		if n <= 0 {
			break
		}
		dst = append(dst, buf[:n*st.channels]...)
	}
	return dst
}

// Process runs an entire buffer of interleaved int16 samples through Sonic in
// chunks and returns the transformed result. It is a convenience wrapper around
// NewStream/Write/Flush/Drain for the common "whole file in memory" case.
func Process(input []int16, sampleRate, channels int, p Params) ([]int16, error) {
	st, err := NewStream(sampleRate, channels, p)
	if err != nil {
		return nil, err
	}
	defer st.Close()

	out := make([]int16, 0, len(input))
	const chunkFrames = 1 << 14
	chunk := chunkFrames * channels
	for off := 0; off < len(input); off += chunk {
		end := off + chunk
		if end > len(input) {
			end = len(input)
		}
		if err := st.Write(input[off:end]); err != nil {
			return nil, err
		}
		out = st.Drain(out)
	}
	if err := st.Flush(); err != nil {
		return nil, err
	}
	out = st.Drain(out)
	return out, nil
}
