package audio

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"strconv"
)

type bilibiliKey struct{}

// WithBilibili marks an authorized Bilibili DASH audio URL for Prepare or Play.
func WithBilibili(ctx context.Context) context.Context {
	return context.WithValue(ctx, bilibiliKey{}, true)
}

func isBilibili(ctx context.Context) bool { return ctx.Value(bilibiliKey{}) == true }

func setBilibiliHeaders(req *http.Request) {
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
}

// BilibiliAvailable reports whether the FFmpeg fallback decoder can be found on PATH.
func BilibiliAvailable() bool {
	_, err := exec.LookPath(ffmpeg)
	return err == nil
}

var errAAC = errors.New("audio: failed to decode Bilibili AAC")

func decodeBilibili(s *stream) (io.Reader, func(), error) {
	replay := newReplayReader(s)
	if pcm, err := decodeBilibiliNative(replay); err == nil {
		replay.Commit()
		return pcm, func() { s.cancel() }, nil
	}
	replay.Rewind()
	if !BilibiliAvailable() {
		return nil, nil, errAAC
	}
	return decodeBilibiliFFmpeg(s, replay)
}

func decodeBilibiliFFmpeg(s *stream, src io.Reader) (io.Reader, func(), error) {
	cmd := exec.CommandContext(s.ctx, ffmpeg, "-nostdin", "-loglevel", "error", "-xerror",
		"-protocol_whitelist", "pipe", "-f", "mov", "-codec_whitelist", "aac", "-vn", "-sn", "-dn",
		"-i", "pipe:0", "-map", "0:a:0", "-ac", "2", "-ar", strconv.Itoa(sampleRate),
		"-f", "s16le", "pipe:1")
	hideConsole(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, errAAC
	}
	pcm, writer := io.Pipe()
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		stdin.Close()
		pcm.Close()
		writer.Close()
		return nil, nil, errors.New("audio: cannot start FFmpeg; install ffmpeg on PATH")
	}

	// Don't let Wait depend on a stalled download when FFmpeg rejects input.
	// Stop just the input pump on exit; the device may still have buffered PCM.
	inputCtx, cancelInput := context.WithCancel(s.ctx)
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(stdin, readerFunc(func(b []byte) (int, error) {
			if err := inputCtx.Err(); err != nil {
				return 0, err
			}
			return src.Read(b)
		}))
		stdin.Close()
		copied <- err
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := cmd.Wait()
		cancelInput()
		if inputErr := <-copied; inputErr != nil || err != nil {
			err = errAAC
		}
		if s.ctx.Err() != nil {
			err = s.ctx.Err()
		}
		writer.CloseWithError(err)
	}()
	return pcm, func() {
		s.cancel()
		pcm.Close() // unblock the stdout copy even when the device is paused
		<-done
	}, nil
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(b []byte) (int, error) { return f(b) }
