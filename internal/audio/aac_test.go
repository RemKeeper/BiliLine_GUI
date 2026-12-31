package audio

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func TestNativeAACDecode(t *testing.T) {
	data, err := os.ReadFile("testdata/aac_lc.mp4")
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := decodeBilibiliNative(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(pcm)
	if err != nil {
		t.Fatal(err)
	}
	// 8 seconds of 48 kHz stereo s16, with AAC priming tolerance.
	if len(out) < 7*sampleRate*4 || len(out) > 9*sampleRate*4 {
		t.Fatalf("unexpected native PCM length %d", len(out))
	}
}

func TestNativeAACRejectsInvalid(t *testing.T) {
	if _, err := decodeBilibiliNative(bytes.NewReader([]byte("not an mp4"))); err == nil {
		t.Fatal("expected native decoder to reject invalid data")
	}
}
