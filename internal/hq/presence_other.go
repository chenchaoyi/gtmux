//go:build !darwin

package hq

// readPlatformHIDIdleSec returns unavailable on non-macOS hosts so presence falls
// back cleanly to tmux client activity.
func readPlatformHIDIdleSec() (int64, bool) {
	return 0, false
}
