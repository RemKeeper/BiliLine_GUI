// Package audio plays authorized HTTPS MP3 and Bilibili AAC streams on Windows.
package audio

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

var errClosed = errors.New("audio: player closed")

type output interface {
	Play()
	Pause()
	IsPlaying() bool
	Err() error
}

// Player has one serial playback worker and one replaceable prefetch slot.
type Player struct {
	mu             sync.Mutex
	closed, paused bool
	current, next  *stream
	wake           chan struct{}
	client         *http.Client
	open           func(context.Context, io.Reader) (output, error)
	played         time.Duration
	playingSince   time.Time
	clockPaused    bool
}

// New does not initialize an audio device until the first playback.
func New() *Player {
	return &Player{wake: make(chan struct{}, 1), client: newClient(), open: openOutput}
}

// Prepare buffers a prefix without opening the device. Keep ctx alive until
// Play claims the stream. Cancellation after the claim cannot stop playback.
func (p *Player) Prepare(ctx context.Context, url string) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return errClosed
	}
	if err := ctx.Err(); err != nil {
		p.mu.Unlock()
		return err
	}
	if p.next != nil {
		p.next.release()
	}
	s := startStream(p.client, url, isBilibili(ctx))
	p.next = s
	s.stop = context.AfterFunc(ctx, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.next == s {
			p.next = nil
			s.cancel()
		}
	})
	p.mu.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-s.ready:
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		if s.startErr != nil {
			p.mu.Lock()
			if p.next == s {
				p.next = nil
				s.release()
			}
			p.mu.Unlock()
		}
		return s.startErr
	}
}

// Play blocks until the track ends or is canceled. Calls must be serial.
func (p *Player) Play(ctx context.Context, url string) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return errClosed
	}
	if err := ctx.Err(); err != nil {
		p.mu.Unlock()
		return err
	}
	bilibili := isBilibili(ctx)
	s := p.next
	if s != nil && s.url == url && isBilibili(s.ctx) == bilibili {
		p.next = nil
		if !s.stop() {
			// Prepare's cancellation callback has already been scheduled.
			s.cancel()
			s = startStream(p.client, url, bilibili)
		}
	} else {
		s = startStream(p.client, url, bilibili)
	}
	p.current = s
	s.stop = context.AfterFunc(ctx, s.cancel)
	p.played = 0
	p.playingSince = time.Time{}
	p.clockPaused = true
	p.mu.Unlock()
	defer func() {
		p.freezeClock()
		p.mu.Lock()
		p.current = nil
		s.release()
		p.mu.Unlock()
	}()
	err := p.play(s)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (p *Player) play(s *stream) error {
	select {
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-s.ready:
		if s.startErr != nil {
			return s.startErr
		}
	}
	var pcm io.Reader
	if isBilibili(s.ctx) {
		r, stop, err := decodeBilibili(s)
		if err != nil {
			return err
		}
		defer stop()
		pcm = r
	} else {
		r, err := decode(s)
		if err != nil {
			return err
		}
		pcm = r
	}
	pcm = newLoudness(pcm)
	out, err := p.open(s.ctx, pcm)
	if err != nil {
		return err
	}
	// Oto 3.4 Close is a no-op; Pause stops queued audio immediately.
	defer out.Pause()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	playing := false
	for {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		p.mu.Lock()
		paused := p.paused
		p.mu.Unlock()
		if playing && !out.IsPlaying() {
			return out.Err()
		}
		if paused && playing {
			out.Pause()
			playing = false
			p.freezeClock()
		} else if !paused && !playing {
			out.Play()
			playing = true
			p.startClock()
		}
		if err := out.Err(); err != nil {
			return err
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-p.wake:
		case <-tick.C:
		}
	}
}

func (p *Player) startClock() {
	p.mu.Lock()
	if p.clockPaused {
		p.playingSince = time.Now()
		p.clockPaused = false
	}
	p.mu.Unlock()
}

func (p *Player) freezeClock() {
	p.mu.Lock()
	if !p.clockPaused && !p.playingSince.IsZero() {
		p.played += time.Since(p.playingSince)
		p.playingSince = time.Time{}
	}
	p.clockPaused = true
	p.mu.Unlock()
}

// Position is the elapsed playback time of the current track, excluding pauses.
func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	d := p.played
	if !p.clockPaused && !p.playingSince.IsZero() {
		d += time.Since(p.playingSince)
	}
	return d
}

// Pause applies even during startup and remains in effect until changed.
func (p *Player) Pause(paused bool) {
	p.mu.Lock()
	p.paused = paused
	p.mu.Unlock()
	if paused {
		p.freezeClock()
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Close cancels playback and any unclaimed download. It is idempotent.
func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	if p.current != nil {
		p.current.cancel()
	}
	if p.next != nil {
		p.next.release()
		p.next = nil
	}
}
