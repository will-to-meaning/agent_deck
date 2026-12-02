package agentdeck

import (
	"regexp"
	"testing"
)

func TestReleaseVersionFormat(t *testing.T) {
	if version := Version(); !regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`).MatchString(version) {
		t.Fatalf("VERSION must contain a release number in x.y.z format, got %q", version)
	}
}
