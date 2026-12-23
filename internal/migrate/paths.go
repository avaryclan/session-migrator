// Package migrate copies Claude Code desktop session cards between accounts
// that were used on the same computer. It never changes the source account or
// the transcripts, which both accounts share.
package migrate

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// Paths says where Claude keeps its data and where backups go.
type Paths struct {
	SessionRoots   []string
	TranscriptRoot string
	BackupRoot     string
	// Custom is set when the session root was overridden, i.e. the tool works
	// on a copy of the data and Claude may stay open.
	Custom bool
}

// DefaultPaths finds the data folders of the current user. The environment
// variables MIGRATOR_SESSIONS_ROOT, MIGRATOR_TRANSCRIPTS_ROOT and
// MIGRATOR_BACKUP_ROOT override them for tests on a copy; the first one
// requires the other two, so that a test cannot touch real data by accident.
func DefaultPaths() (Paths, error) {
	if s := os.Getenv("MIGRATOR_SESSIONS_ROOT"); s != "" {
		p := Paths{
			SessionRoots:   filepath.SplitList(s),
			TranscriptRoot: os.Getenv("MIGRATOR_TRANSCRIPTS_ROOT"),
			BackupRoot:     os.Getenv("MIGRATOR_BACKUP_ROOT"),
			Custom:         true,
		}
		if p.TranscriptRoot == "" || p.BackupRoot == "" {
			return Paths{}, errors.New("вместе с MIGRATOR_SESSIONS_ROOT нужны MIGRATOR_TRANSCRIPTS_ROOT и MIGRATOR_BACKUP_ROOT")
		}
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	cfg := os.Getenv("CLAUDE_CONFIG_DIR")
	if cfg == "" {
		cfg = filepath.Join(home, ".claude")
	}
	p := Paths{
		TranscriptRoot: filepath.Join(cfg, "projects"),
		BackupRoot:     filepath.Join(home, "SessionMigrator"),
	}
	const sessions = "claude-code-sessions"
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		candidates = append(candidates, filepath.Join(os.Getenv("APPDATA"), "Claude", sessions))
		// Installed from a package, the app has its own copy of AppData.
		packaged, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "Claude_*", "LocalCache", "Roaming", "Claude", sessions))
		candidates = append(candidates, packaged...)
		candidates = append(candidates, profiles(os.Getenv("LOCALAPPDATA"), sessions)...)
	case "darwin":
		candidates = append(candidates, filepath.Join(home, "Library", "Application Support", "Claude", sessions))
		candidates = append(candidates, profiles(filepath.Join(home, "Library", "Application Support"), sessions)...)
	default:
		return Paths{}, errors.New("поддерживаются только Windows и macOS")
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			p.SessionRoots = append(p.SessionRoots, c)
		}
	}
	return p, nil
}

// profiles finds the folders of the newer Claude installer, which keeps its
// data in Claude-Data/<profile> instead of Claude.
func profiles(base, sessions string) []string {
	if base == "" {
		return nil
	}
	found, _ := filepath.Glob(filepath.Join(base, "Claude-Data", "*", sessions))
	return found
}
