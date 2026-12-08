//go:build e2e

package main

// The automation socket is only in this build, and only listens when
// MYGO_AUTOMATION names it. The release build does not import it.
import _ "github.com/egoist/mygo/plugins/automation"
