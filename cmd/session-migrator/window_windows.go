package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// openWindow starts this program again in its own console that outlives Claude.
func openWindow(args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags:    windows.CREATE_NEW_CONSOLE | windows.CREATE_BREAKAWAY_FROM_JOB,
		NoInheritHandles: true,
	}
	err = cmd.Start()
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("система не дала открыть окно отдельно от Claude; закройте Claude и сделайте перенос приложением SessionMigrator: %w", err)
	}
	if err != nil {
		return err
	}
	return cmd.Process.Release()
}

// useWindow connects the standard streams to the new console.
func useWindow() error {
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	os.Stdin, os.Stdout, os.Stderr = in, out, out
	return nil
}
