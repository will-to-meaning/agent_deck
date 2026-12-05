//go:build !windows

package main

import "github.com/kira-peter/agent_deck/pkg/core"

func stageArrowDown(_ int) (down, known bool) { return false, false }

func restoreFullscreen(*core.Config) func() { return func() {} }
