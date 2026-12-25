//go:build !windows

package engine

import "fmt"

func PrimaryGPUAndMode() (string, string) {
	return "", ""
}

func CaptureScreenPreviewJPEG(_, _ int) ([]byte, error) {
	return nil, fmt.Errorf("screen preview unsupported on this OS")
}
