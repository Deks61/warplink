//go:build !windows

package engine

import "strings"

type DisplayInfo struct {
	ID         string `json:"id"`
	Index      int    `json:"index"`
	Name       string `json:"name"`
	GPU        string `json:"gpu,omitempty"`
	Primary    bool   `json:"primary"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	PosX       int    `json:"pos_x"`
	PosY       int    `json:"pos_y"`
	RefreshHz  int    `json:"refresh_hz"`
	Resolution string `json:"resolution"`
}

func ListDisplays() []DisplayInfo {
	return nil
}

func FindDisplayByID(id string) (DisplayInfo, bool) {
	for _, d := range ListDisplays() {
		if strings.EqualFold(d.ID, id) {
			return d, true
		}
	}
	return DisplayInfo{}, false
}

func VirtualDesktopBounds() (x, y, w, h int) {
	return 0, 0, 0, 0
}
