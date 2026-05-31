// Command sonicspeed changes the tempo and/or pitch of an audio file using the
// Sonic algorithm — the same time-stretching/pitch-shifting engine ExoPlayer
// (and therefore NewPipe) uses for playback speed and pitch controls.
//
// Tempo and pitch are fully independent, just like NewPipe's "unhook" mode:
//
//	# 1.5x faster, pitch unchanged (podcast-style speed up)
//	sonicspeed -i talk.mp3 -o talk_fast.mp3 -speed 1.5
//
//	# pitch up 2 semitones, tempo unchanged
//	sonicspeed -i song.wav -o song_up.wav -semitones 2
//
//	# change both together (NewPipe "hooked" / chipmunk effect)
//	sonicspeed -i clip.wav -o clip.wav -speed 1.25 -pitch 1.25
//
//	# resample shortcut for "both together"
//	sonicspeed -i clip.wav -o clip_chip.wav -rate 1.25
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"time"

	"sonicspeed/internal/audioio"
	"sonicspeed/internal/sonic"
	"sonicspeed/internal/wav"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sonicspeed: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	var (
		input     = flag.String("i", "", "input audio file (WAV native; others via ffmpeg)")
		output    = flag.String("o", "", "output audio file (extension picks the format)")
		speed     = flag.Float64("speed", 1.0, "tempo multiplier, pitch preserved (NewPipe \"tempo\")")
		pitch     = flag.Float64("pitch", 1.0, "pitch multiplier, tempo preserved (NewPipe \"pitch\")")
		semitones = flag.Float64("semitones", 0, "shift pitch by N semitones (overrides -pitch); 12 = one octave")
		rate      = flag.Float64("rate", 1.0, "resample factor: changes tempo AND pitch together (chipmunk)")
		volume    = flag.Float64("volume", 1.0, "amplitude multiplier")
		quality   = flag.Int("quality", 0, "0 = fast/default, 1 = higher-quality sinc resampling")
	)
	flag.StringVar(input, "input", "", "alias for -i")
	flag.StringVar(output, "output", "", "alias for -o")
	flag.Usage = usage
	flag.Parse()

	if *input == "" || *output == "" {
		flag.Usage()
		return fmt.Errorf("both -i (input) and -o (output) are required")
	}

	// Semitones are a convenience over the pitch multiplier: factor = 2^(n/12).
	if semitonesSet() {
		*pitch = math.Pow(2, *semitones/12.0)
	}

	if err := validateFactor("speed", *speed); err != nil {
		return err
	}
	if err := validateFactor("pitch", *pitch); err != nil {
		return err
	}
	if err := validateFactor("rate", *rate); err != nil {
		return err
	}

	in, err := audioio.Load(*input)
	if err != nil {
		return err
	}
	if in.Frames() == 0 {
		return fmt.Errorf("input %q contains no audio samples", *input)
	}

	params := sonic.Params{
		Speed:   *speed,
		Pitch:   *pitch,
		Rate:    *rate,
		Volume:  *volume,
		Quality: *quality,
	}

	srcDur := frameDuration(in.Frames(), in.SampleRate)
	fmt.Printf("in : %s  %d Hz  %dch  %s\n",
		*input, in.SampleRate, in.Channels, srcDur.Round(time.Millisecond))
	fmt.Printf("    speed=%.3g  pitch=%.3g  rate=%.3g  volume=%.3g  quality=%d\n",
		params.Speed, params.Pitch, params.Rate, params.Volume, params.Quality)

	processed, err := sonic.Process(in.Samples, in.SampleRate, in.Channels, params)
	if err != nil {
		return err
	}

	out := &wav.Audio{
		Samples:    processed,
		SampleRate: in.SampleRate,
		Channels:   in.Channels,
	}
	if err := audioio.Save(*output, out); err != nil {
		return err
	}

	dstDur := frameDuration(out.Frames(), out.SampleRate)
	fmt.Printf("out: %s  %s\n", *output, dstDur.Round(time.Millisecond))
	return nil
}

// semitonesSet reports whether -semitones was explicitly passed.
func semitonesSet() bool {
	set := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "semitones" {
			set = true
		}
	})
	return set
}

func validateFactor(name string, v float64) error {
	// Sonic clamps to [0.05, 20]; reject obvious mistakes early with a clear message.
	if v < 0.05 || v > 20 {
		return fmt.Errorf("%s must be between 0.05 and 20 (got %g)", name, v)
	}
	return nil
}

func frameDuration(frames, sampleRate int) time.Duration {
	if sampleRate == 0 {
		return 0
	}
	return time.Duration(float64(frames) / float64(sampleRate) * float64(time.Second))
}

func usage() {
	fmt.Fprint(os.Stderr, `sonicspeed — change audio tempo and/or pitch with the Sonic algorithm
(the same engine NewPipe/ExoPlayer use).

Usage:
  sonicspeed -i INPUT -o OUTPUT [flags]

Tempo and pitch are independent (like NewPipe's "unhook"):
  -speed     tempo only  (pitch preserved)
  -pitch     pitch only  (tempo preserved)
  -semitones pitch in musical semitones (overrides -pitch)
  -rate      both together (chipmunk; like NewPipe with tempo+pitch hooked)
  -volume    amplitude    (1.0 = unchanged)
  -quality   0 fast (default) | 1 higher-quality resampling

Examples:
  sonicspeed -i talk.mp3 -o talk_1.5x.mp3 -speed 1.5
  sonicspeed -i song.wav -o song_up.wav   -semitones 2
  sonicspeed -i clip.wav -o chip.wav       -speed 1.25 -pitch 1.25

WAV input/output needs no dependencies; other formats require ffmpeg on PATH.

Flags:
`)
	flag.PrintDefaults()
}
