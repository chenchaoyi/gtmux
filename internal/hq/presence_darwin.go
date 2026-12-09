//go:build darwin

package hq

import (
	"context"
	"os/exec"
	"time"
)

// readPlatformHIDIdleSec queries macOS IOHIDSystem HIDIdleTime via ioreg (CGO-free).
func readPlatformHIDIdleSec() (int64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-c", "IOHIDSystem", "-d", "4").Output()
	if err != nil {
		return 0, false
	}
	ns, ok := parseIOHIDIdleNS(string(out))
	if !ok {
		return 0, false
	}
	return ns / 1_000_000_000, true
}
