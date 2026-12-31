package audio

import "io"

// replayReader records bytes until native decoding commits, so a failed probe
// can rewind and hand the same stream to FFmpeg.
type replayReader struct {
	src io.Reader
	buf []byte
	off int
	rec bool
}

func newReplayReader(src io.Reader) *replayReader {
	return &replayReader{src: src, rec: true}
}

func (r *replayReader) Read(p []byte) (int, error) {
	if r.off < len(r.buf) {
		n := copy(p, r.buf[r.off:])
		r.off += n
		return n, nil
	}
	n, err := r.src.Read(p)
	if n > 0 && r.rec {
		r.buf = append(r.buf, p[:n]...)
	}
	return n, err
}

func (r *replayReader) Rewind() {
	r.rec = false
	r.off = 0
}

func (r *replayReader) Commit() {
	r.rec = false
	r.buf = nil
	r.off = 0
}
