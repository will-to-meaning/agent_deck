package main

import (
	"os"
	"os/exec"
)

func restartDeck() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	// Keep the invoking shell waiting while the relaunched process owns
	// the same console.
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
