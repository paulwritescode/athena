// Package sampledata embeds the sample workspace definitions in
// sample/<name>/ so installed binaries apply them without the repository
// beside them. It carries bytes only; internal/sample loads and applies
// them through the kernel's save paths.
package sampledata

import (
	"embed"
	"io/fs"
)

// Files holds every sample directory below this package.
//
//go:embed all:event-management
var Files embed.FS

// Sub returns the named sample's directory as a filesystem rooted at the
// sample itself, so callers read pack.json below it.
func Sub(name string) (fs.FS, error) {
	return fs.Sub(Files, name)
}
