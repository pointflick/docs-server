// Package webfiles embeds the web visualiser assets into the binary.
package webfiles

import "embed"

// FS contains the contents of the web directory rooted at FS "web".
//
//go:embed web
var FS embed.FS
