package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"gioui.org/app"
	"gioui.org/op"

	"github.com/saucon/YamCheck/internal/features/compare/compareui"
	"github.com/saucon/YamCheck/internal/platform/guard"
)

// App connects the native window, its protection and the UI.
type App struct {
	log   *slog.Logger
	guard *guard.Guard
	clip  *guard.Clipboard
	ui    *compareui.UI
}

// NewApp returns the application.
func NewApp(log *slog.Logger, g *guard.Guard, clip *guard.Clipboard, ui *compareui.UI) *App {
	return &App{log: log, guard: g, clip: clip, ui: ui}
}

// Run shows the window until it is closed. It must be called on the main goroutine
// and ends the process itself, because AppKit never gives the main thread back.
func (a *App) Run(ctx context.Context) error {
	a.log.Info("app started", "version", a.guard.AppVersion(), "network_blocked", a.guard.NetworkBlocked())
	go func() {
		<-ctx.Done()
		a.exit(nil)
	}()
	go func() { a.exit(a.loop()) }()
	app.Main()
	return nil
}

func (a *App) exit(err error) {
	a.clip.ClearOwned()
	if err != nil {
		a.log.Error("app failed", "error", err)
		os.Exit(1)
	}
	a.log.Info("app closed", "blocked_events", a.guard.Blocked())
	os.Exit(0)
}

func (a *App) loop() error {
	w := new(app.Window)
	w.Option(app.Title("YamCheck"), app.Size(1280, 800), app.MinSize(1160, 300))
	a.clip.OnChange(w.Invalidate)
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.AppKitViewEvent:
			if !e.Valid() {
				continue
			}
			var err error
			w.Run(func() {
				err = a.guard.Attach(e.View, guard.Hooks{
					AllowClose: a.ui.AllowClose,
					OnChange:   w.Invalidate,
				})
			})
			if err != nil {
				return fmt.Errorf("protect window: %w", err) // never show secrets unprotected
			}
		case app.ConfigEvent:
			a.ui.SetFocused(e.Config.Focused)
			w.Run(func() { a.guard.SetFocused(e.Config.Focused) })
			w.Invalidate()
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.ui.Layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}
