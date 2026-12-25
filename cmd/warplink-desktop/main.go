package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/local/warplink"
	"github.com/local/warplink/internal/app"
	"github.com/local/warplink/internal/audio"
	"github.com/local/warplink/internal/auth"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"time"
)

func main() {
	app.CleanupOldExecutable()

	baseDir, err := auth.DefaultDir()
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}
	_ = audio.RestoreIfNeeded(filepath.Join(baseDir, "host"))
	cfg, err := auth.LoadOrCreate("")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	svc := app.NewWarpLinkService(cfg, baseDir)

	frontendFS, err := warplink.FrontendFS()
	if err != nil {
		log.Fatalf("embed frontend: %v", err)
	}

	icon := buildAppIconPNG()

	wailsApp := application.New(application.Options{
		Name:        "WarpLink",
		Description: "Low-latency P2P remote desktop & co-op streaming",
		Icon:        icon,
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendFS),
		},
		OnShutdown: func() {
			svc.Shutdown()
		},
	})

	svc.SetEmitter(func(name string, data any) {
		wailsApp.Event.Emit(name, data)
	})

	mainWin := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "WarpLink",
		Width:            1040,
		Height:           680,
		MinWidth:         880,
		MinHeight:        580,
		Frameless:        true,
		BackgroundColour: application.NewRGB(7, 8, 10),
		URL:              "/",
		Windows: application.WindowsWindow{
			Theme: application.Dark,
		},
	})

	// Click-through in-game HUD overlay window (toggled via Ctrl+Shift+O / Shift+Tab).
	const overlayTitle = "WarpLink HUD Overlay"
	overlayWin := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            overlayTitle,
		Width:            360,
		Height:           440,
		X:                24,
		Y:                24,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		URL:              "/#/overlay",
		Windows: application.WindowsWindow{
			Theme: application.Dark,
		},
	})

	svc.SetOverlayVisibilityHandler(func(visible bool) {
		if visible {
			overlayWin.Show()
			go func() {
				time.Sleep(150 * time.Millisecond)
				app.ApplyOverlayClickThrough(overlayTitle, false)
			}()
		} else {
			overlayWin.Hide()
		}
	})
	svc.SetOverlayToggleHandler(func(interactive bool) {
		app.ApplyOverlayClickThrough(overlayTitle, interactive)
		if interactive {
			overlayWin.Focus()
		}
	})

	// Close-to-tray when hosting is active so friends/personal PCs stay reachable.
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if svc.IsHostingActive() {
			mainWin.Hide()
			e.Cancel()
		}
	})

	// System Tray integration
	tray := wailsApp.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("WarpLink")

	trayMenu := wailsApp.NewMenu()
	trayMenu.Add("Открыть WarpLink").OnClick(func(_ *application.Context) {
		mainWin.Show()
		mainWin.Focus()
	})
	trayMenu.Add("Включить / выключить хостинг").OnClick(func(_ *application.Context) {
		go func() {
			if svc.IsHostingActive() {
				svc.StopHosting()
			} else {
				_ = svc.StartHosting()
			}
		}()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Выход").OnClick(func(_ *application.Context) {
		svc.StopHosting()
		wailsApp.Quit()
	})
	tray.SetMenu(trayMenu)
	tray.OnClick(func() {
		mainWin.Show()
		mainWin.Focus()
	})

	svc.Start()

	if err := wailsApp.Run(); err != nil {
		log.Printf("wails run error: %v", err)
		os.Exit(1)
	}
}

// buildAppIconPNG generates a crisp 32x32 purple rounded badge PNG for window/tray icon.
func buildAppIconPNG() []byte {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{R: 0x58, G: 0x65, B: 0xF2, A: 0xFF}
	fg := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := 0
			dy := 0
			if x < 6 {
				dx = 6 - x
			} else if x > size-7 {
				dx = x - (size - 7)
			}
			if y < 6 {
				dy = 6 - y
			} else if y > size-7 {
				dy = y - (size - 7)
			}
			if dx*dx+dy*dy <= 36 {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	// Simple stylized bolt shape inside badge.
	for y := 6; y < 26; y++ {
		var x1, x2 int
		if y < 17 {
			x1 = 18 - (y-6)/2
			x2 = x1 + 4
		} else {
			x1 = 11 + (y-17)/2
			x2 = x1 + 4
		}
		for x := x1; x <= x2; x++ {
			if x >= 0 && x < size {
				img.SetRGBA(x, y, fg)
			}
		}
	}
	for x := 10; x <= 21; x++ {
		img.SetRGBA(x, 15, fg)
		img.SetRGBA(x, 16, fg)
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
