//go:build !windows

package engine

import "context"

func FindMainWindowByPID(_ int) uintptr { return 0 }

func PlaceMoonlightWindow(_ context.Context, _ int, _ int, _ int, _ []DisplayInfo) (uintptr, bool) {
	return 0, false
}
