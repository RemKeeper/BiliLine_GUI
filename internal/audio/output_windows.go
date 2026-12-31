package audio

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/ebitengine/oto/v3"
)

const ffmpeg = "ffmpeg.exe"

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// Oto supports only one context for the lifetime of the process.
var (
	dev        *oto.Context
	ready      chan struct{}
	initErr    error
	initDevice = sync.OnceFunc(func() {
		dev, ready, initErr = oto.NewContext(&oto.NewContextOptions{SampleRate: sampleRate, ChannelCount: 2, Format: oto.FormatSignedInt16LE})
	})
)

type windowsOutput struct {
	*oto.Player
	device *oto.Context
}

func (w windowsOutput) Err() error {
	if err := w.device.Err(); err != nil {
		return err
	}
	return w.Player.Err()
}

func openOutput(ctx context.Context, pcm io.Reader) (output, error) {
	initDevice()
	if initErr != nil {
		return nil, initErr
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(10 * time.Second):
		return nil, errors.New("audio: device startup timed out")
	case <-ready:
	}
	if err := dev.Err(); err != nil {
		return nil, err
	}
	player := dev.NewPlayer(pcm)
	// Play fills this synchronously on Windows, including on resume.
	player.SetBufferSize(sampleRate * 4 / 10)
	return windowsOutput{player, dev}, nil
}
