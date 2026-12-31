package audio

import "testing"

func TestDeviceIsLazy(t *testing.T) {
	p := New()
	p.Pause(false)
	p.Close()
	if dev != nil || ready != nil || initErr != nil {
		t.Fatal("device initialized without playback")
	}
}
