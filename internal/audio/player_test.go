package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const track = "https://music.invalid/test.mp3?secret=abc"

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func silence() *http.Response {
	// MPEG-1 Layer III, 128 kbps, 44.1 kHz, zeroed side information.
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0})
	data := bytes.Repeat(frame, 4)
	return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data))}
}

type fakeOutput struct {
	playing         bool
	started, paused chan struct{}
	finished        atomic.Bool
}

func (o *fakeOutput) Play() { o.playing = true; o.started <- struct{}{} }
func (o *fakeOutput) Pause() {
	if o.playing {
		o.playing = false
		o.paused <- struct{}{}
	}
}
func (o *fakeOutput) IsPlaying() bool { return o.playing && !o.finished.Load() }
func (o *fakeOutput) Err() error      { return nil }

func wait[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
	var zero T
	return zero
}

func TestPrefetchAndPlayback(t *testing.T) {
	p := New()
	defer p.Close()
	var requests atomic.Int32
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		return silence(), nil
	})
	o := &fakeOutput{started: make(chan struct{}, 2), paused: make(chan struct{}, 2)}
	p.open = func(ctx context.Context, pcm io.Reader) (output, error) {
		data, err := io.ReadAll(pcm)
		if err != nil || len(data) != ((4*1152*sampleRate+44099)/44100)*4 {
			return nil, errors.New("bad PCM duration")
		}
		return o, nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := p.Prepare(ctx, track); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.Play(t.Context(), track) }()
	wait(t, o.started)
	cancel()
	p.Pause(true)
	wait(t, o.paused)
	if err := p.Prepare(t.Context(), track+"2"); err != nil {
		t.Fatal(err)
	}
	p.Pause(false)
	wait(t, o.started)
	o.finished.Store(true)
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}
	wait(t, o.paused)
	o.finished.Store(false)
	playCtx, stop := context.WithCancel(t.Context())
	defer stop()
	go func() { done <- p.Play(playCtx, track+"2") }()
	wait(t, o.started)
	p.Pause(true)
	wait(t, o.paused)
	stop()
	if err := wait(t, done); err != context.Canceled {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("got %d downloads", requests.Load())
	}
}

func TestCloseCancelsDownload(t *testing.T) {
	p := New()
	started := make(chan struct{})
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		close(started)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	done := make(chan error, 1)
	go func() { done <- p.Prepare(t.Context(), track) }()
	wait(t, started)
	p.Close()
	p.Close()
	if err := wait(t, done); err != context.Canceled {
		t.Fatal(err)
	}
	if err := p.Play(t.Context(), track); err != errClosed {
		t.Fatal(err)
	}
}

func TestPrepareCancellationAndTimeout(t *testing.T) {
	p := New()
	defer p.Close()
	started := make(chan struct{}, 2)
	stopped := make(chan struct{}, 2)
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		started <- struct{}{}
		<-r.Context().Done()
		stopped <- struct{}{}
		return nil, r.Context().Err()
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- p.Prepare(ctx, track) }()
	wait(t, started)
	cancel()
	if err := wait(t, done); err != context.Canceled {
		t.Fatal(err)
	}
	wait(t, stopped)
	p.client = &http.Client{Transport: p.client.Transport, Timeout: 20 * time.Millisecond}
	if err := p.Play(t.Context(), track); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestDownloadErrorsAreRedacted(t *testing.T) {
	p := New()
	defer p.Close()
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) { return nil, errors.New(r.URL.String()) })
	for _, u := range []string{track, "http://music.invalid/?secret", ":secret"} {
		if err := p.Play(t.Context(), u); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
