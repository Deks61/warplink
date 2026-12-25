//go:build !windows

package audio

import "context"

func MuteProcessAudio(_ context.Context, _ uint32) error {
	return nil
}
