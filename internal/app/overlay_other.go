//go:build !windows

package app

func ApplyOverlayClickThrough(_ string, _ bool) bool {
	return false
}
