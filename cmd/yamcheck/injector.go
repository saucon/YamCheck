//go:build wireinject

package main

import (
	"github.com/google/wire"

	"github.com/saucon/YamCheck/internal/features/compare/compareui"
	"github.com/saucon/YamCheck/internal/platform/guard"
	"github.com/saucon/YamCheck/internal/platform/logger"
)

// InitializeApp wires the desktop app. It has a single mode, so there is one injector.
func InitializeApp() *App {
	wire.Build(
		logger.ProviderSet,
		guard.ProviderSet,
		compareui.ProviderSet,
		wire.Bind(new(compareui.Clipboard), new(*guard.Clipboard)),
		wire.Bind(new(compareui.Protection), new(*guard.Guard)),
		NewApp,
	)
	return nil
}
