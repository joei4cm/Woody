//go:build !linux

package baseline

// Watch reports false where inotify is not available. The caller polls.
func Watch(repo string, fp *Footprint, stop <-chan struct{}, started ...func()) bool {
	return false
}
