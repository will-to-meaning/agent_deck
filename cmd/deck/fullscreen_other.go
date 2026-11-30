//go:build !windows

package main

import "github.com/kira-peter/agent_deck/pkg/core"

func restoreFullscreen(*core.Config) func() { return func() {} }
