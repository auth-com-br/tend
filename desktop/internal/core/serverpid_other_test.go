//go:build !linux

package core

// serverPIDs are a test's servers; outside Linux the tests do not look,
// and wait only for the server they started.
func serverPIDs(run string) []int { return nil }

func processGone(pid int) bool { return true }
