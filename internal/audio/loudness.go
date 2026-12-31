package audio

import (
	"encoding/binary"
	"io"
	"math"
)

const (
	loudLookahead = sampleRate / 10 // 100 ms
	loudWindow    = sampleRate / 5  // 200 ms
	loudTarget    = 0.12
	loudMaxGain   = 3.981 // +12 dB
	loudMinGain   = 0.251 // -12 dB
	loudPeak      = 0.891 // about -1 dBFS
	loudAttack    = 0.35
	loudRelease   = 0.08
)

// loudness applies streaming gain matching and a peak limiter to 48 kHz stereo s16le.
type loudness struct {
	src     io.Reader
	pending []byte
	out     []byte
	scratch []byte
	gain    float64
	eof     bool
	err     error
}

func newLoudness(src io.Reader) io.Reader {
	return &loudness{src: src, gain: 1, scratch: make([]byte, 4096)}
}

func (l *loudness) Read(p []byte) (int, error) {
	for len(l.out) == 0 && l.err == nil {
		l.pump()
	}
	if len(l.out) == 0 {
		if l.err != nil {
			return 0, l.err
		}
		return 0, io.EOF
	}
	n := copy(p, l.out)
	l.out = l.out[n:]
	return n, nil
}

func (l *loudness) pump() {
	need := (loudLookahead + loudWindow) * 4
	for !l.eof && len(l.pending) < need {
		n, err := l.src.Read(l.scratch)
		if n > 0 {
			l.pending = append(l.pending, l.scratch[:n]...)
		}
		if err != nil {
			l.eof = true
			if err != io.EOF {
				l.err = err
			}
			break
		}
	}
	frames := len(l.pending) / 4
	if frames == 0 {
		if l.eof && l.err == nil {
			l.err = io.EOF
		}
		return
	}
	emit := frames
	if !l.eof && frames > loudLookahead {
		emit = frames - loudLookahead
	} else if !l.eof {
		return
	}
	window := frames
	if window > loudWindow {
		window = loudWindow
	}
	rms := pcmRMS(l.pending[:window*4])
	desired := 1.0
	if rms > 1e-4 {
		desired = loudTarget / rms
	}
	if desired > loudMaxGain {
		desired = loudMaxGain
	} else if desired < loudMinGain {
		desired = loudMinGain
	}
	coeff := loudRelease
	if desired < l.gain {
		coeff = loudAttack
	}
	l.gain += (desired - l.gain) * coeff

	out := make([]byte, emit*4)
	for i := 0; i < emit; i++ {
		for ch := 0; ch < 2; ch++ {
			s := float64(int16(binary.LittleEndian.Uint16(l.pending[i*4+ch*2:]))) / 32768
			s *= l.gain
			if s > loudPeak {
				s = loudPeak
			} else if s < -loudPeak {
				s = -loudPeak
			}
			binary.LittleEndian.PutUint16(out[i*4+ch*2:], uint16(int16(s*32767)))
		}
	}
	l.out = append(l.out, out...)
	l.pending = l.pending[emit*4:]
}

func pcmRMS(b []byte) float64 {
	n := len(b) / 2
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		s := float64(int16(binary.LittleEndian.Uint16(b[i*2:]))) / 32768
		sum += s * s
	}
	return math.Sqrt(sum / float64(n))
}
