package migrate

import (
	"errors"
	"testing"
	"time"
)

func fakeRunning(t *testing.T, answers ...bool) *int {
	t.Helper()
	calls := 0
	old := claudeRunning
	claudeRunning = func() (bool, error) {
		a := answers[min(calls, len(answers)-1)]
		calls++
		return a, nil
	}
	t.Cleanup(func() { claudeRunning = old })
	return &calls
}

func TestWaitClosed(t *testing.T) {
	calls := fakeRunning(t, true, false, true, false, false)
	if err := WaitClosed(Paths{}, time.Millisecond, time.Minute); err != nil || *calls != 5 {
		t.Fatalf("calls %d, err %v", *calls, err)
	}
	fakeRunning(t, true)
	if err := WaitClosed(Paths{}, time.Millisecond, 20*time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Fatalf("want timeout, got %v", err)
	}
}

func TestNothingChangesWhileClaudeRuns(t *testing.T) {
	p, a, b := setup(t)
	p.Custom = false
	before := snapshot(t, p.SessionRoots[0])

	fakeRunning(t, true)
	if _, err := Migrate(p, a, b, []string{card(1)}); !errors.Is(err, ErrClaudeRunning) {
		t.Fatalf("got %v", err)
	}
	// Claude opened while the backup was being made.
	fakeRunning(t, false, true)
	if _, err := Migrate(p, a, b, []string{card(1)}); !errors.Is(err, ErrClaudeRunning) {
		t.Fatalf("got %v", err)
	}
	if !same(before, snapshot(t, p.SessionRoots[0])) {
		t.Fatal("sessions changed")
	}
	if runs, _ := Runs(p); len(runs) != 0 {
		t.Fatal("a stopped migration is listed")
	}
}
