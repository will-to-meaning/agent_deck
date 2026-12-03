//go:build unix

package main

import (
	"os"
	"syscall"
)

func restartDeck() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(executable, os.Args, os.Environ())
}
