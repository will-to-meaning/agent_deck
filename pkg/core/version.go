package core

import "github.com/kira-peter/agent_deck"

// VersionLabel formats the shared release number for the interface.
func VersionLabel() string { return "v" + agentdeck.Version() }
