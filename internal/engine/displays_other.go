//go:build !windows

package engine

type DisplayInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Primary    bool   `json:"primary"`
	Resolution string `json:"resolution"`
}

func ListDisplays() []DisplayInfo {
	return nil
}
