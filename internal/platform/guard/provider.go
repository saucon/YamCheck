package guard

import "github.com/google/wire"

// ProviderSet wires the macOS protection and clipboard.
var ProviderSet = wire.NewSet(New, NewClipboard)
