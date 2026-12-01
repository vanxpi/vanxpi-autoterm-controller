package app

// Debug is a simple global flag that indicates whether debug/logging
// behavior should be enabled across packages. It is intended to be set
// from `main` at startup.
var Debug bool

// IsDebug returns whether debug mode is enabled.
func IsDebug() bool { return Debug }

// SetDebug sets the global debug flag.
func SetDebug(d bool) { Debug = d }
