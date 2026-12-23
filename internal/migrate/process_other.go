//go:build !windows

package migrate

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// ClaudeRunning reports whether the desktop app or the CLI is open.
func ClaudeRunning() (bool, error) {
	out, err := exec.Command("ps", "-axo", "comm=").Output()
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.EqualFold(filepath.Base(strings.TrimSpace(line)), "claude") {
			return true, nil
		}
	}
	return false, nil
}
