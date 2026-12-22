// Package version holds the build version. The release script sets Number and
// Built through -ldflags.
package version

// Set at build time:
//
//	-X github.com/advt3/tacktic/internal/version.Number=0.1.0
//	-X github.com/advt3/tacktic/internal/version.Built=20261222T0704Z
var (
	Number = "0.0.0-dev"
	Built  = "unknown"
)

// String returns semver with the UTC build timestamp as build metadata,
// for example 0.1.0+20261222T0704Z.
func String() string { return Number + "+" + Built }
