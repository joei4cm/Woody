//go:build !linux

package main

// Desktop platforms use the native single-instance lock.
func claimHome(string) (func(), error) { return func() {}, nil }
