package app

import "sync"

type overlayState struct {
	mu          sync.Mutex
	interactive bool
	visible     bool
	toggleFn    func(interactive bool)
}

func (s *WarpLinkService) toggleOverlayInteractive() {
	s.overlay.mu.Lock()
	s.overlay.interactive = !s.overlay.interactive
	next := s.overlay.interactive
	fn := s.overlay.toggleFn
	s.overlay.mu.Unlock()
	if fn != nil {
		fn(next)
	}
	s.emitEvent("app:overlay_interactive", next)
}
