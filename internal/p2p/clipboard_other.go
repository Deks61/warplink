//go:build !windows

package p2p

import "fmt"

func ReadClipboardText() (string, error) { return "", nil }
func WriteClipboardText(_ string) error  { return fmt.Errorf("clipboard unsupported on this OS") }
func ReadClipboardPNG() ([]byte, error)  { return nil, nil }
func WriteClipboardPNG(_ []byte) error   { return fmt.Errorf("clipboard unsupported on this OS") }
