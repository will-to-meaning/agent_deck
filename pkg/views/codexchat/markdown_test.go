package codexchat

import (
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"strings"
	"testing"
)

func TestMarkdownBubbleRuns(t *testing.T) {
	text := "# Title\n- **中文**\n```go\n**x**\n```"
	rows := markdownRows(text, 0, 4, tcell.StyleDefault)
	var joined strings.Builder
	bold := false
	for _, row := range rows {
		joined.WriteString(row.text)
		for _, run := range row.markdown {
			if strings.Contains(run.text, "中") {
				_, _, attr := run.style.Decompose()
				bold = attr&tcell.AttrBold != 0
				if !strings.HasPrefix(text[run.offset:], run.text) {
					t.Fatal("lost source offset")
				}
			}
		}
	}
	if joined.String() != "Title• 中文**x**" || !bold {
		t.Fatalf("unexpected Markdown %q bold=%v", joined.String(), bold)
	}
	if got := markdownCodeRanges("a `[x](a)`\n```\n[y](b)"); len(got) != 2 {
		t.Fatalf("literal ranges %v", got)
	}
}

func TestMarkdownTableColumnsStayAligned(t *testing.T) {
	const source = "| 名称 | Count |\n| :--- | ---: |\n| **中文测试** | 12 |\n| abc | 4 |"
	for _, width := range []int{12, 32} {
		rows := markdownRows(source, 0, width, tcell.StyleDefault)
		boundary := -1
		for _, row := range rows {
			if textwidth.StringWidth(row.text) > width {
				t.Fatalf("overflow at %d: %q", width, row.text)
			}
			i := strings.IndexAny(row.text, "│┼")
			if i < 0 {
				t.Fatalf("missing boundary: %q", row.text)
			}
			col := textwidth.StringWidth(row.text[:i])
			if boundary >= 0 && col != boundary {
				t.Fatalf("misaligned: %q", row.text)
			}
			boundary = col
		}
		if !strings.HasSuffix(rows[len(rows)-1].text, "4") {
			t.Fatal("numeric column should be right aligned")
		}
	}
	fenced := markdownRows("```\n"+source+"\n```", 0, 60, tcell.StyleDefault)
	if !strings.Contains(fenced[1].text, "---:") {
		t.Fatal("Markdown inside code should remain literal")
	}
}
