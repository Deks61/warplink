package main

import (
	_ "embed"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/local/warplink"
	"github.com/local/warplink/internal/app"
	"github.com/local/warplink/internal/audio"
	"github.com/local/warplink/internal/auth"
	"github.com/local/warplink/internal/engine"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icon_64.png
var appIconPNG []byte

func main() {
	if !acquireSingleInstance() {
		return
	}
	defer releaseSingleInstance()

	app.CleanupOldExecutable()

	baseDir, err := auth.DefaultDir()
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}
	hostDir := filepath.Join(baseDir, "host")
	engine.KillOrphanWarpLinkApollo(hostDir)
	_ = audio.RestoreIfNeeded(hostDir)
	cfg, err := auth.LoadOrCreate("")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	svc := app.NewWarpLinkService(cfg, baseDir)

	frontendFS, err := warplink.FrontendFS()
	if err != nil {
		log.Fatalf("embed frontend: %v", err)
	}

	icon := appIconPNG
	var tray *application.SystemTray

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
			if tray != nil {
				tray.Destroy()
			}
			sweepGhostTrayIcons()
		},
	})

	svc.SetEmitter(func(name string, data any) {
		wailsApp.Event.Emit(name, data)
	})

	mainWin := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "WarpLink",
		Width:            1180,
		Height:           740,
		MinWidth:         880,
		MinHeight:        600,
		Frameless:        true,
		BackgroundColour: application.NewRGB(14, 16, 20),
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

	// By default, closing the window quits cleanly and tears down Apollo, Moonlight, and tray icons.
	// Minimizing to tray is opt-in via Settings -> minimize_to_tray.
	mainWin.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if svc.MinimizeToTray() && svc.IsHostingActive() {
			mainWin.Hide()
			e.Cancel()
			return
		}
		overlayWin.Close()
		wailsApp.Quit()
	})

	// System Tray integration
	tray = wailsApp.SystemTray.New()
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
		overlayWin.Close()
		wailsApp.Quit()
	})
	tray.SetMenu(trayMenu)
	tray.OnClick(func() {
		mainWin.Show()
		mainWin.Focus()
	})

	// Graceful shutdown on OS signals (SIGINT / SIGTERM).
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		wailsApp.Quit()
	}()

	svc.Start()

	if err := wailsApp.Run(); err != nil {
		log.Printf("wails run error: %v", err)
		os.Exit(1)
	}
}
