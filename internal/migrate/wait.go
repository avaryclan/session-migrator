package migrate

import (
	"errors"
	"time"
)

// ErrTimeout means Claude stayed open for the whole waiting time.
var ErrTimeout = errors.New("Claude так и не закрыли, ничего не изменено")

// WaitClosed returns once Claude has been closed for two checks in a row, so
// that a restart in progress is not taken for an exit.
func WaitClosed(p Paths, step, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for quiet := 0; ; time.Sleep(step) {
		err := checkClosed(p)
		switch {
		case err == nil:
			if quiet++; quiet == 2 {
				return nil
			}
		case errors.Is(err, ErrClaudeRunning):
			quiet = 0
		default:
			return err
		}
		if time.Now().After(deadline) {
			return ErrTimeout
		}
	}
}
