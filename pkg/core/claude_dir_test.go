package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEncodePath(t *testing.T) {
	cases := map[string]string{
		`D:\jarvis\claude-manager`:          "D--jarvis-claude-manager",
		`D:\StarCore\config\config_tool`:    "D--StarCore-config-config-tool",
		`D:\sg2\afk-tool-cfg-generator-sg2`: "D--sg2-afk-tool-cfg-generator-sg2",
		`C:\Users\TU`:                       "C--Users-TU",
	}
	for in, want := range cases {
		if got := EncodePath(in); got != want {
			t.Errorf("EncodePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEncodeDirSegment(t *testing.T) {
	cases := map[string]string{
		"config_tool":       "config-tool",
		"ls-server":         "ls-server",
		"my project":        "my-project",
		"100-star":          "100-star",
		"firewareditconfig": "firewareditconfig",
	}
	for in, want := range cases {
		if got := encodeDirSegment(in); got != want {
			t.Errorf("encodeDirSegment(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodePathFallback(t *testing.T) {
	want := "/StarCore/config/config/tool"
	if runtime.GOOS == "windows" {
		want = `D:\StarCore\config\config\tool`
	}
	if got := DecodePath("D--StarCore-config-config-tool"); got != want {
		t.Errorf("DecodePath = %q, want %q", got, want)
	}
}

func TestSessionHistorySkipsToolResultsAndSubagents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	body := strings.Join([]string{
		`{"type":"user","uuid":"u1","message":{"role":"user","content":"fix it"}}`,
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","content":[{"type":"text","text":"Looking."},{"type":"tool_use","id":"tool-1","name":"Read"}]}}`,
		`{"type":"user","uuid":"u2","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool-1","content":"file text"}]}}`,
		`{"type":"assistant","uuid":"a2","parent_tool_use_id":"tool-1","message":{"role":"assistant","content":[{"type":"text","text":"subagent"}]}}`,
		`{"type":"assistant","uuid":"a3","message":{"role":"assistant","content":[{"type":"text","text":"Done."}]}}`,
	}, "\n")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	messages, err := NewClaudeDir(t.TempDir()).GetSessionMessagesFromFile(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 3 || messages[0].Content != "fix it" || messages[1].Content != "Looking." || messages[2].Content != "Done." {
		t.Fatalf("tool results and subagents should stay out of history: %+v", messages)
	}
}
