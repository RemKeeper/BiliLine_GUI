//go:build !windows

package audio

import (
	"context"
	"errors"
	"io"
	"os/exec"
)

const ffmpeg = "ffmpeg"

func hideConsole(*exec.Cmd) {}

func openOutput(context.Context, io.Reader) (output, error) {
	return nil, errors.New("audio: playback requires Windows")
}
