package warplink

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend/dist
var rawFrontendFS embed.FS

// FrontendFS returns the embedded Vite production bundle rooted at frontend/dist.
func FrontendFS() (fs.FS, error) {
	return fs.Sub(rawFrontendFS, "frontend/dist")
}
