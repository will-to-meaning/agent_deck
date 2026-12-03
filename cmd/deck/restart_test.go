package main

import (
	"os"
	"testing"

	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
)

func TestWorkspaceRestartSelectsInitialViewOnce(t *testing.T) {
	for mode, want := range map[string]string{
		"": "", "restore": codexchat.RestoreViewID, "empty": codexchat.ViewID,
	} {
		t.Setenv(restartWorkspaceEnv, mode)
		if got := restartWorkspaceStartupView(); got != want {
			t.Fatalf("startup view for %q = %q, want %q", mode, got, want)
		}
		if _, ok := os.LookupEnv(restartWorkspaceEnv); ok || restartWorkspaceStartupView() != "" {
			t.Fatal("the restart signal must be consumed for this launch only")
		}
	}
}
