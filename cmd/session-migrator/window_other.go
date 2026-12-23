//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// openWindow asks the system to open a Terminal window, so that the program
// is not a child of Claude and outlives it.
func openWindow(args []string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("отдельное окно поддерживается только в Windows и macOS")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "session-migrator-*.command")
	if err != nil {
		return err
	}
	line := quote(self)
	for _, a := range args {
		line += " " + quote(a)
	}
	_, err = f.WriteString("#!/bin/sh\nrm -f -- \"$0\"\n" + env() + line + "\n")
	err = errors.Join(err, f.Close(), os.Chmod(f.Name(), 0o700))
	if err != nil {
		return err
	}
	return exec.Command("open", "-a", "Terminal", f.Name()).Run()
}

// env passes on the settings the new window would not inherit.
func env() string {
	s := ""
	for _, k := range []string{"CLAUDE_CONFIG_DIR", "MIGRATOR_SESSIONS_ROOT", "MIGRATOR_TRANSCRIPTS_ROOT", "MIGRATOR_BACKUP_ROOT"} {
		if v := os.Getenv(k); v != "" {
			s += "export " + k + "=" + quote(v) + "\n"
		}
	}
	return s
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func useWindow() error { return nil }
