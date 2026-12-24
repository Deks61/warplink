//go:build !windows

package engine

func detectDriver(_ string) bool {
	return false
}
