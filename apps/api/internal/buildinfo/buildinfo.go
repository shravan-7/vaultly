// Package buildinfo says which release is running (Slice 9.3): the image
// build sets Version with -ldflags "-X .../buildinfo.Version=0.4.0".
package buildinfo

// Version is the release, or "dev" for a build from source.
var Version = "dev"
