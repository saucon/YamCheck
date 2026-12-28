package main

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/saucon/YamCheck/internal/platform/guard"
)

// run has no config or APP_MODE step: the app reads no files, flags or environment.
func run() error {
	if err := guard.Harden(); err != nil {
		return fmt.Errorf("harden process: %w", err)
	}
	guard.EnableKeyRepeat()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stop()
	return InitializeApp().Run(ctx)
}
