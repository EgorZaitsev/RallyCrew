// Package webui embeds the offline browser interface for a room.
package webui

import "embed"

//go:embed static
var Files embed.FS

// SignPackDir returns the embedded directory for a local display preference.
// Empty preferences from older installations use the original RallyCrew set.
func SignPackDir(pack string) string {
	switch pack {
	case "wrc", "dirt", "rbr":
		return "static/signs/" + pack
	default:
		return "static/signs"
	}
}
