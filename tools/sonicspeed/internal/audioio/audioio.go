// Package audioio loads and saves audio files for the CLI. WAV files are
// handled natively (no dependencies). Any other format (mp3, m4a, flac, ogg,
// opus, ...) is transparently transcoded through ffmpeg when it is available on
// the PATH.
package audioio

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"sonicspeed/internal/wav"
)

// FFmpegAvailable reports whether an ffmpeg binary was found on the PATH.
func FFmpegAvailable() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

func isWav(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".wav")
}

// Load decodes an audio file into interleaved int16 samples.
func Load(path string) (*wav.Audio, error) {
	if isWav(path) {
		return wav.ReadFile(path)
	}
	if !FFmpegAvailable() {
		return nil, fmt.Errorf("input %q is not a .wav file and ffmpeg was not "+
			"found on PATH; install ffmpeg or convert the file to WAV first", path)
	}
	tmp, err := os.CreateTemp("", "sonicspeed-in-*.wav")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	// Decode to 16-bit PCM WAV, preserving the source rate and channel layout.
	cmd := exec.Command("ffmpeg", "-y", "-i", path,
		"-c:a", "pcm_s16le", "-f", "wav", tmpPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg failed to decode %q: %v\n%s", path, err, out)
	}
	return wav.ReadFile(tmpPath)
}

// Save encodes audio to path. WAV is written directly; other extensions are
// produced via ffmpeg.
func Save(path string, a *wav.Audio) error {
	if isWav(path) {
		return wav.WriteFile(path, a)
	}
	if !FFmpegAvailable() {
		return fmt.Errorf("output %q is not a .wav file and ffmpeg was not found "+
			"on PATH; choose a .wav output or install ffmpeg", path)
	}
	tmp, err := os.CreateTemp("", "sonicspeed-out-*.wav")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	if err := wav.WriteFile(tmpPath, a); err != nil {
		return err
	}
	cmd := exec.Command("ffmpeg", "-y", "-i", tmpPath, path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg failed to encode %q: %v\n%s", path, err, out)
	}
	return nil
}
