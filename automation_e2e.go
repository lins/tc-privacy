//go:build e2e

package main

// The automation plugin is linked only in e2e test builds. Release builds
// never include it, and it only listens when MYGO_AUTOMATION is set.
import _ "github.com/egoist/mygo/plugins/automation"
