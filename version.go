// Package agentdeck exposes the release version shared by AgentDeck binaries.
package agentdeck

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var releaseVersion string

// Version returns the release number in x.y.z format.
func Version() string { return strings.TrimSpace(releaseVersion) }
