package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	chunkSize = 32 << 10
	maxBytes  = 64 << 20
)

var (
	errURL      = errors.New("audio: expected an HTTPS URL")
	errDownload = errors.New("audio: download failed")
	errSize     = errors.New("audio: stream exceeds 64 MiB")
)

func newClient() *http.Client {
	return &http.Client{
		Timeout: 90 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || req.URL.User != nil || len(via) >= 5 {
				return errURL
			}
			if isBilibili(req.Context()) {
				setBilibiliHeaders(req)
			}
			return nil
		},
	}
}

// A download has its own lifetime so ownership can move from Prepare to Play.
// The queue holds compressed bytes, not PCM. It can fit the entire capped
// response so an extended pause never stalls an open network connection.
type stream struct {
	url      string
	ctx      context.Context
	cancel   context.CancelFunc
	stop     func() bool
	ready    chan struct{}
	startErr error // published by closing ready
	chunks   chan []byte
	readErr  error // published by closing chunks
	pending  []byte
}

func startStream(client *http.Client, url string, bilibili bool) *stream {
	ctx, cancel := context.WithCancel(context.Background())
	if bilibili {
		ctx = WithBilibili(ctx)
	}
	s := &stream{url: url, ctx: ctx, cancel: cancel, ready: make(chan struct{}), chunks: make(chan []byte, maxBytes/chunkSize)}
	go func() {
		s.readErr = s.download(client)
		select {
		case <-s.ready:
		default:
			s.startErr = s.readErr
			close(s.ready)
		}
		close(s.chunks)
	}()
	return s
}

func (s *stream) release() {
	s.stop()
	s.cancel()
}

func (s *stream) download(client *http.Client) error {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, s.url, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
		return errURL
	}
	if isBilibili(s.ctx) {
		setBilibiliHeaders(req)
	}
	// Never propagate net/http errors: they can contain signed URLs.
	resp, err := client.Do(req)
	if err != nil {
		return downloadError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("audio: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return errSize
	}
	buf := make([]byte, chunkSize)
	for used, total := 0, 0; ; {
		n, err := resp.Body.Read(buf[used:])
		used += n
		total += n
		if total > maxBytes {
			return errSize
		}
		if err != nil && err != io.EOF {
			return downloadError(err)
		}
		if err == io.EOF && (total == 0 || (resp.ContentLength >= 0 && int64(total) != resp.ContentLength)) {
			return errDownload
		}
		if used == chunkSize || (err == io.EOF && used > 0) {
			s.chunks <- buf[:used]
			if total == used {
				close(s.ready)
			}
			buf = make([]byte, chunkSize)
			used = 0
		}
		if err == io.EOF {
			return io.EOF
		}
	}
}

func downloadError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return errDownload
}

func (s *stream) Read(b []byte) (int, error) { return s.read(s.ctx, b) }

func (s *stream) read(ctx context.Context, b []byte) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(s.pending) == 0 {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case chunk, ok := <-s.chunks:
			if !ok {
				return 0, s.readErr
			}
			s.pending = chunk
		}
	}
	n := copy(b, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}
