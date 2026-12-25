//go:build !windows

package cursor

import "github.com/local/warplink/internal/engine"

type OverlayManager struct{}

func NewOverlayManager() *OverlayManager { return &OverlayManager{} }

func (om *OverlayManager) UpdateGuest(_, _, _ string, _ Packet, _ []engine.DisplayInfo) {}

func (om *OverlayManager) RemoveGuest(_ string) {}

func (om *OverlayManager) Close() {}
