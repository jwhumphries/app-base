// Package version holds the build version, stamped at link time.
package version

// Version is set with -ldflags "-X <module>/version.Version=...".
var Version = "dev"
