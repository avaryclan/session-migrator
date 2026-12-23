package main

import (
	"sync"

	"session-migrator/internal/migrate"
)

// App holds the methods the window calls.
type App struct {
	paths migrate.Paths
	mu    sync.Mutex // one change at a time
}

type State struct {
	Places []migrate.Place `json:"places"`
	Runs   []migrate.Run   `json:"runs"`
	Test   bool            `json:"test"`
}

type PlanResult struct {
	Cards []migrate.Card `json:"cards"`
	Trial string         `json:"trial"`
}

func (a *App) Load() (State, error) {
	places, err := migrate.Discover(a.paths)
	if err != nil {
		return State{}, err
	}
	runs, err := migrate.Runs(a.paths)
	return State{Places: places, Runs: runs, Test: a.paths.Custom}, err
}

// Running tells the window whether Claude has to be closed first.
func (a *App) Running() (bool, error) {
	if a.paths.Custom {
		return false, nil
	}
	return migrate.ClaudeRunning()
}

func (a *App) Plan(from, to string) (PlanResult, error) {
	cards, err := migrate.Plan(a.paths, from, to)
	if err != nil {
		return PlanResult{}, err
	}
	trial, _ := migrate.Trial(cards)
	return PlanResult{Cards: cards, Trial: trial.Name}, nil
}

func (a *App) Migrate(from, to string, names []string) (migrate.Run, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return migrate.Migrate(a.paths, from, to, names)
}

func (a *App) Undo(id string) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return migrate.Undo(a.paths, id)
}
