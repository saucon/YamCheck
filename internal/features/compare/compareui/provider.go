package compareui

import "github.com/google/wire"

// ProviderSet wires the window content.
var ProviderSet = wire.NewSet(NewUI)
