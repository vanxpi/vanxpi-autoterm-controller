// Package version exposes the build version, injected via
// -ldflags "-X github.com/vanxpi/vanxpi-autoterm-controller/internal/version.Version=..."
package version

// Version is the controller build version; "dev" when built without ldflags.
var Version = "dev"
