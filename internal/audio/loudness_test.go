package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"testing"
)

func tonePCM(frames int, amp float64) []byte {
	out := make([]byte, frames*4)
	for i := 0; i < frames; i++ {
		v := int16(amp * 32767 * math.Sin(2*math.Pi*float64(i)/48))
		binary.LittleEndian.PutUint16(out[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(out[i*4+2:], uint16(v))
	}
	return out
}

func TestLoudnessPreservesLength(t *testing.T) {
	in := tonePCM(sampleRate, 0.05)
	got, err := io.ReadAll(newLoudness(bytes.NewReader(in)))
	if err != nil || len(got) != len(in) {
		t.Fatalf("len=%d want %d err=%v", len(got), len(in), err)
	}
}

func TestLoudnessRaisesQuietAndLimitsLoud(t *testing.T) {
	quiet, err := io.ReadAll(newLoudness(bytes.NewReader(tonePCM(sampleRate, 0.02))))
	if err != nil {
		t.Fatal(err)
	}
	loud, err := io.ReadAll(newLoudness(bytes.NewReader(tonePCM(sampleRate, 0.9))))
	if err != nil {
		t.Fatal(err)
	}
	if pcmRMS(quiet[len(quiet)/2:]) <= 0.02 {
		t.Fatal("quiet signal was not raised")
	}
	if peak := pcmPeak(loud); peak > loudPeak+0.01 {
		t.Fatalf("peak %f exceeded limiter", peak)
	}
}

func pcmPeak(b []byte) float64 {
	var peak float64
	for i := 0; i+1 < len(b); i += 2 {
		s := math.Abs(float64(int16(binary.LittleEndian.Uint16(b[i:]))) / 32768)
		if s > peak {
			peak = s
		}
	}
	return peak
}
