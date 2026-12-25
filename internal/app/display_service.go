package app

import (
	"fmt"

	"github.com/local/warplink/internal/engine"
)

func (s *WarpLinkService) ListDisplays() []engine.DisplayInfo {
	return engine.ListDisplays()
}

func (s *WarpLinkService) SetHostDisplay(outputName string) error {
	s.mu.RLock()
	proc := s.hostProc
	s.mu.RUnlock()
	if proc == nil {
		return fmt.Errorf("сначала запусти хостинг Apollo/Sunshine")
	}
	api := proc.API()
	cfg, err := api.GetConfig(s.ctx)
	if err != nil {
		return err
	}
	cfg["output_name"] = outputName
	if err := api.SaveConfig(s.ctx, cfg); err != nil {
		return err
	}
	s.log("info", "Монитор хоста переключён: "+outputName)
	return nil
}

func (s *WarpLinkService) SetVirtualDisplayMode(enabled bool, resetPersistence bool) error {
	s.mu.RLock()
	proc := s.hostProc
	s.mu.RUnlock()
	if proc == nil {
		return fmt.Errorf("сначала запусти хостинг Apollo/Sunshine")
	}
	api := proc.API()
	if resetPersistence {
		_ = api.ResetDisplayPersistence(s.ctx)
	}
	clients, err := api.ListClients(s.ctx)
	if err != nil {
		return err
	}
	updated := 0
	for _, c := range clients {
		if ok, uerr := api.SetClientVirtualDisplay(s.ctx, c, enabled); uerr == nil && ok {
			updated++
		}
	}
	s.log("info", fmt.Sprintf("Виртуальный дисплей (SudoVDA): %v (обновлено клиентов: %d)", enabled, updated))
	return nil
}

func (s *WarpLinkService) SetOverlayToggleHandler(fn func(interactive bool)) {
	s.overlay.mu.Lock()
	s.overlay.toggleFn = fn
	s.overlay.mu.Unlock()
}

func (s *WarpLinkService) SetOverlayVisibilityHandler(fn func(visible bool)) {
	s.overlay.mu.Lock()
	s.overlay.visFn = fn
	s.overlay.mu.Unlock()
}

func (s *WarpLinkService) SetOverlayVisible(visible bool) {
	s.overlay.mu.Lock()
	s.overlay.visible = visible
	fn := s.overlay.visFn
	s.overlay.mu.Unlock()
	if fn != nil {
		fn(visible)
	}
}

func (s *WarpLinkService) SetOverlayInteractive(interactive bool) {
	s.overlay.mu.Lock()
	s.overlay.interactive = interactive
	fn := s.overlay.toggleFn
	s.overlay.mu.Unlock()
	if fn != nil {
		fn(interactive)
	}
	s.emitEvent("app:overlay_interactive", interactive)
}

func (s *WarpLinkService) GetOverlayState() map[string]bool {
	s.overlay.mu.Lock()
	defer s.overlay.mu.Unlock()
	return map[string]bool{
		"visible":     s.overlay.visible,
		"interactive": s.overlay.interactive,
	}
}
