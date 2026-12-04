// Package webui embeds the offline browser interface for a room.
package webui

import "embed"

//go:embed static
var Files embed.FS
