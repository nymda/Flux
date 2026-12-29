// Package examples supplies the shipped circuits when Flux runs standalone.
package examples

import "embed"

//go:embed *.flx
var Files embed.FS
