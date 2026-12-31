package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fragmentedAAC(t *testing.T) []byte {
	t.Helper()
	if data, err := os.ReadFile("testdata/aac_lc.mp4"); err == nil && len(data) > 2*chunkSize && bytes.Count(data, []byte("moof")) >= 2 {
		return data
	}
	if !BilibiliAvailable() {
		t.Skip("FFmpeg not on PATH")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error", "-f", "lavfi",
		"-i", "sine=frequency=440:sample_rate=44100:duration=8", "-c:a", "aac", "-b:a", "128k",
		"-movflags", "dash+empty_moov", "-frag_duration", "500000", "-f", "mp4", "pipe:1")
	hideConsole(cmd)
	data, err := cmd.Output()
	if err != nil || len(data) <= 2*chunkSize || bytes.Count(data, []byte("moof")) < 2 {
		t.Fatalf("generating fragmented AAC (%d bytes): %v", len(data), err)
	}
	return data
}

func TestBilibiliStreaming(t *testing.T) {
	data := fragmentedAAC(t)
	p := New()
	defer p.Close()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	var requests atomic.Int32
	p.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: r}, nil
	})
	first := make(chan struct{})
	o := &fakeOutput{started: make(chan struct{}, 2), paused: make(chan struct{}, 2)}
	p.open = func(ctx context.Context, pcm io.Reader) (output, error) {
		buf := make([]byte, 4096)
		if _, err := io.ReadFull(pcm, buf); err != nil {
			return nil, err
		}
		close(first)
		n, err := io.Copy(io.Discard, pcm)
		if err != nil {
			return nil, err
		}
		if total := n + int64(len(buf)); total < 8*sampleRate*4 || total > 8*sampleRate*4+sampleRate {
			return nil, errors.New("unexpected PCM duration")
		}
		return o, nil
	}
	ctx, cancel := context.WithCancel(WithBilibili(t.Context()))
	defer cancel()
	go func() { _, _ = w.Write(data[:2*chunkSize]) }()
	if err := p.Prepare(ctx, track); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.Play(WithBilibili(t.Context()), track) }()
	select {
	case <-first:
	case err := <-done:
		t.Fatalf("early exit: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("no PCM before download finished")
	}
	cancel()
	if requests.Load() != 1 {
		t.Fatal("prefetch was not reused")
	}
	if _, err := w.Write(data[2*chunkSize:]); err != nil {
		t.Fatal(err)
	}
	w.Close()
	wait(t, o.started)
	p.Pause(true)
	wait(t, o.paused)
	p.Pause(false)
	wait(t, o.started)
	o.finished.Store(true)
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestBilibiliCancelPaused(t *testing.T) {
	data := fragmentedAAC(t)
	p := New()
	defer p.Close()
	p.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	o := &fakeOutput{started: make(chan struct{}, 1), paused: make(chan struct{}, 1)}
	p.open = func(ctx context.Context, pcm io.Reader) (output, error) {
		_, err := io.ReadFull(pcm, make([]byte, 4096))
		return o, err
	}
	ctx, cancel := context.WithCancel(WithBilibili(t.Context()))
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- p.Play(ctx, track) }()
	wait(t, o.started)
	p.Pause(true)
	wait(t, o.paused)
	cancel()
	if err := wait(t, done); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestBilibiliCancelStalledInput(t *testing.T) {
	data := fragmentedAAC(t)
	p := New()
	defer p.Close()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	p.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		context.AfterFunc(req.Context(), func() { w.Close() })
		return &http.Response{StatusCode: 200, ContentLength: -1, Body: r}, nil
	})
	opened := make(chan struct{})
	p.open = func(ctx context.Context, pcm io.Reader) (output, error) {
		close(opened)
		_, err := io.Copy(io.Discard, pcm)
		return nil, err
	}
	ctx, cancel := context.WithCancel(WithBilibili(t.Context()))
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- p.Play(ctx, track) }()
	go func() { _, _ = w.Write(data[:chunkSize]) }()
	wait(t, opened)
	cancel()
	if err := wait(t, done); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestBilibiliHeaders(t *testing.T) {
	p := New()
	defer p.Close()
	var requests atomic.Int32
	p.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		n := requests.Add(1)
		if n <= 2 {
			if req.Referer() != "https://www.bilibili.com/" || !strings.HasPrefix(req.UserAgent(), "Mozilla/") || req.Header.Get("Cookie") != "" {
				t.Error("wrong Bilibili headers")
			}
			if n == 1 {
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://cdn.invalid/audio"}, "Set-Cookie": {"test=value"}}, Body: http.NoBody}, nil
			}
		} else if req.Referer() != "" || req.UserAgent() != "" {
			t.Error("Bilibili headers on MP3 request")
		}
		return silence(), nil
	})
	if err := p.Prepare(WithBilibili(t.Context()), track); err != nil {
		t.Fatal(err)
	}
	p.open = func(context.Context, io.Reader) (output, error) { return nil, errClosed }
	if err := p.Play(t.Context(), track); err != errClosed || requests.Load() != 3 {
		t.Fatalf("mixed prefetch modes: requests=%d, err=%v", requests.Load(), err)
	}
}

func TestBilibiliFFmpegFallback(t *testing.T) {
	if !BilibiliAvailable() {
		t.Skip("FFmpeg not on PATH")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := t.TempDir() + string(os.PathSeparator) + "progressive.mp4"
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error", "-y", "-f", "lavfi",
		"-i", "sine=frequency=440:sample_rate=44100:duration=2", "-ac", "2", "-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart", path)
	hideConsole(cmd)
	if err := cmd.Run(); err != nil {
		t.Fatalf("generating progressive AAC: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		t.Fatalf("reading progressive AAC: %v", err)
	}
	if _, err := decodeBilibiliNative(bytes.NewReader(data)); err == nil {
		t.Fatal("progressive MP4 should miss the native streaming decoder")
	}
	p := New()
	defer p.Close()
	p.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	var decoded int
	p.open = func(ctx context.Context, pcm io.Reader) (output, error) {
		n, err := io.Copy(io.Discard, pcm)
		decoded = int(n)
		if err != nil {
			return nil, err
		}
		o := &fakeOutput{started: make(chan struct{}, 1), paused: make(chan struct{}, 1)}
		o.finished.Store(true)
		return o, nil
	}
	if err := p.Play(WithBilibili(t.Context()), track); err != nil {
		t.Fatal(err)
	}
	if decoded < sampleRate*4 {
		t.Fatalf("fallback PCM too short: %d", decoded)
	}
}
