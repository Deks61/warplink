//go:build !windows

package engine

import "fmt"

func PrimaryGPUAndMode() (string, string) {
	return "", ""
}

func CaptureScreenPreviewJPEG(_, _ int) ([]byte, error) {
	return nil, fmt.Errorf("screen preview unsupported on this OS")
}

func CaptureDisplayPreviewJPEG(_ DisplayInfo, _, _ int) ([]byte, error) {
	return nil, fmt.Errorf("display preview unsupported on this OS")
}
