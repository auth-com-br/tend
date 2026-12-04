//go:build !unix

package addons

// flock is not available here; where there is no flock the store runs
// unlocked, as the window's updater and the CLI are not both expected to run
// an install at the same moment on such a system.
func flock(string) (func(), error) { return func() {}, nil }
