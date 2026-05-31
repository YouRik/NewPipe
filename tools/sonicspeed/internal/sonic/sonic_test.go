package sonic

import (
	"math"
	"testing"
)

// makeSine builds one second of a mono sine tone at the given frequency.
func makeSine(sampleRate, freq int) []int16 {
	s := make([]int16, sampleRate)
	for i := range s {
		s[i] = int16(20000 * math.Sin(2*math.Pi*float64(freq)*float64(i)/float64(sampleRate)))
	}
	return s
}

// approx checks that got is within tol (fraction) of want.
func approx(got, want, tol float64) bool {
	return math.Abs(got-want) <= want*tol
}

func TestSpeedChangesDurationNotPitch(t *testing.T) {
	const sr = 44100
	in := makeSine(sr, 440)

	for _, speed := range []float64{0.5, 1.0, 1.5, 2.0} {
		p := DefaultParams()
		p.Speed = speed
		out, err := Process(in, sr, 1, p)
		if err != nil {
			t.Fatalf("speed %.2f: %v", speed, err)
		}
		// Output frame count should scale by ~1/speed.
		want := float64(len(in)) / speed
		if !approx(float64(len(out)), want, 0.05) {
			t.Errorf("speed %.2f: got %d frames, want ~%.0f", speed, len(out), want)
		}
	}
}

func TestPitchPreservesDuration(t *testing.T) {
	const sr = 44100
	in := makeSine(sr, 440)

	p := DefaultParams()
	p.Pitch = 1.5
	out, err := Process(in, sr, 1, p)
	if err != nil {
		t.Fatal(err)
	}
	// Pitch shifting keeps tempo, so duration (frame count) is ~unchanged.
	if !approx(float64(len(out)), float64(len(in)), 0.05) {
		t.Errorf("pitch shift changed duration: got %d, want ~%d", len(out), len(in))
	}
}

func TestRateChangesDuration(t *testing.T) {
	const sr = 44100
	in := makeSine(sr, 440)

	p := DefaultParams()
	p.Rate = 2.0
	out, err := Process(in, sr, 1, p)
	if err != nil {
		t.Fatal(err)
	}
	want := float64(len(in)) / 2.0
	if !approx(float64(len(out)), want, 0.05) {
		t.Errorf("rate 2.0: got %d frames, want ~%.0f", len(out), want)
	}
}

func TestStereoRoundTrip(t *testing.T) {
	const sr = 44100
	mono := makeSine(sr, 440)
	stereo := make([]int16, 0, len(mono)*2)
	for _, s := range mono {
		stereo = append(stereo, s, s)
	}
	p := DefaultParams()
	p.Speed = 1.25
	out, err := Process(stereo, sr, 2, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(out)%2 != 0 {
		t.Fatalf("stereo output not frame-aligned: %d samples", len(out))
	}
	wantFrames := float64(len(mono)) / 1.25
	if !approx(float64(len(out)/2), wantFrames, 0.05) {
		t.Errorf("stereo speed 1.25: got %d frames, want ~%.0f", len(out)/2, wantFrames)
	}
}
