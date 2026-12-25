// Package version holds build metadata injected by the linker (see Makefile).
package version

// Build metadata, overridden with -ldflags "-X ...".
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)
