package audio

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"sync"

	"github.com/hajimehoshi/go-mp3"
)

const sampleRate = 48000

var errMP3 = errors.New("audio: invalid or unsupported MP3")

func decode(src io.Reader) (r io.Reader, err error) {
	defer func() {
		if recover() != nil {
			r, err = nil, errMP3
		}
	}()
	d, err := mp3.NewDecoder(src)
	if err != nil || d.SampleRate() <= 0 || d.SampleRate() > sampleRate {
		return nil, errMP3
	}
	var pcm io.Reader = d
	if d.SampleRate() != sampleRate {
		pcm = &resampler{src: bufio.NewReader(d), rate: d.SampleRate()}
	}
	return &safePCM{src: pcm}, nil
}

// Oto may read during resume as well as on its mixer goroutine. Serialize
// decoder access and isolate malformed frames from the device goroutine.
type safePCM struct {
	mu  sync.Mutex
	src io.Reader
}

func (p *safePCM) Read(b []byte) (n int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	defer func() {
		if recover() != nil {
			n, err = 0, errMP3
		}
	}()
	return p.src.Read(b)
}

// Linear interpolation of signed stereo frames. Integer phase avoids drift
// across decoder blocks, including for the common 44.1 -> 48 kHz ratio.
type resampler struct {
	src           io.Reader
	rate, phase   int
	prev, next    [4]byte
	started, last bool
}

func (r *resampler) Read(b []byte) (int, error) {
	if len(b) < 4 {
		return 0, io.ErrShortBuffer
	}
	for n := 0; ; n += 4 {
		if n+4 > len(b) {
			return n, nil
		}
		if !r.started {
			if _, err := io.ReadFull(r.src, r.next[:]); err != nil {
				return n, err
			}
			r.started = true
			r.phase = sampleRate
		}
		if r.phase >= sampleRate {
			if r.last {
				return n, io.EOF
			}
			r.phase -= sampleRate
			r.prev = r.next
			if _, err := io.ReadFull(r.src, r.next[:]); err != nil {
				if err != io.EOF {
					return n, err
				}
				r.last = true
			}
		}
		for _, ch := range []int{0, 2} {
			a := int(int16(binary.LittleEndian.Uint16(r.prev[ch:])))
			z := int(int16(binary.LittleEndian.Uint16(r.next[ch:])))
			v := (a*(sampleRate-r.phase) + z*r.phase) / sampleRate
			binary.LittleEndian.PutUint16(b[n+ch:], uint16(v))
		}
		r.phase += r.rate
	}
}
