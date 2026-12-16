package infraatlas

import "embed"

// StaticFS embeds the frontend static assets into the compiled binary.
//
//go:embed static
var StaticFS embed.FS
