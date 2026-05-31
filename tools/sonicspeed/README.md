# sonicspeed

A small Go CLI that changes the **tempo** and/or **pitch** of an audio file
using the [Sonic](https://github.com/waywardgeek/sonic) algorithm — the *same*
time-stretching / pitch-shifting engine that ExoPlayer, and therefore **NewPipe**,
uses for its playback speed and pitch sliders.

If you like how speeding up audio sounds in NewPipe, this gives you the identical
result on files: feed it an audio file, get a modified file back. Tempo and pitch
are fully independent — change one, the other, or both (just like NewPipe's
"unhook" toggle).

## Why it sounds like NewPipe

NewPipe delegates speed/pitch to ExoPlayer's `PlaybackParameters`, and ExoPlayer
time-stretches audio with its `SonicAudioProcessor`, a port of Bill Cox's Sonic
library. This tool vendors that very C source (`internal/sonic/sonic.c`,
`sonic.h`, Apache 2.0) and calls it through cgo, so the audible character matches.

## Build

Requires Go (with cgo) and a C compiler (gcc/clang):

```sh
cd tools/sonicspeed
CGO_ENABLED=1 go build -o sonicspeed .
```

## Usage

```
sonicspeed -i INPUT -o OUTPUT [flags]
```

| Flag         | Meaning                                                            | Default |
|--------------|-------------------------------------------------------------------|---------|
| `-i`/`-input`  | Input file                                                       | —       |
| `-o`/`-output` | Output file (extension picks the format)                        | —       |
| `-speed`     | Tempo multiplier, **pitch preserved** (NewPipe "tempo")           | `1.0`   |
| `-pitch`     | Pitch multiplier, **tempo preserved** (NewPipe "pitch")           | `1.0`   |
| `-semitones` | Shift pitch by N musical semitones (overrides `-pitch`); 12 = octave | `0`  |
| `-rate`      | Resample: changes tempo **and** pitch together (chipmunk)         | `1.0`   |
| `-volume`    | Amplitude multiplier                                              | `1.0`   |
| `-quality`   | `0` fast/default, `1` higher-quality sinc resampling              | `0`     |

Multipliers: `2.0` = twice as fast / an octave up, `0.5` = half speed / an octave down.

### Examples

```sh
# 1.5x faster, pitch unchanged (podcast speed-up)
sonicspeed -i talk.mp3 -o talk_1.5x.mp3 -speed 1.5

# slow to 0.8x, pitch unchanged
sonicspeed -i lecture.wav -o lecture_slow.wav -speed 0.8

# pitch up 2 semitones, tempo unchanged
sonicspeed -i song.wav -o song_up.wav -semitones 2

# both together — NewPipe with tempo+pitch "hooked" (chipmunk)
sonicspeed -i clip.wav -o clip_chip.wav -speed 1.25 -pitch 1.25
# equivalent shortcut:
sonicspeed -i clip.wav -o clip_chip.wav -rate 1.25
```

## Formats

- **WAV** input and output work with **no external dependencies** (PCM
  8/16/24/32-bit and 32-bit float are decoded; output is 16-bit PCM WAV).
- **Any other format** (mp3, m4a, flac, ogg, opus, …) is handled by shelling
  out to **`ffmpeg`** if it is on your `PATH`. Without ffmpeg, convert to WAV
  first.

## Tests

```sh
CGO_ENABLED=1 go test ./...
```

## License / attribution

The files under `internal/sonic/` (`sonic.c`, `sonic.h`) are © 2010 Bill Cox and
licensed under the Apache License 2.0; see the headers in those files and
https://github.com/waywardgeek/sonic. The Go code in this directory is provided
under the same terms as the surrounding project.
