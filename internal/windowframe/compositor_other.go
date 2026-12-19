//go:build !linux || android || (!amd64 && !arm64)

package windowframe

func compositedLinux() bool { return false }
