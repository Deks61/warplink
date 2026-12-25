//go:build !windows

package app

type hotkeyManager struct{}

func beepWarning(_ bool) {}

func (s *WarpLinkService) startGlobalHotkeys() {}
func (s *WarpLinkService) stopGlobalHotkeys()  {}
