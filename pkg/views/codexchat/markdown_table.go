package codexchat

import (
	"regexp"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

var tableRule = regexp.MustCompile("^:?-{3,}:?$")

type tableCell struct {
	text   string
	offset int
}

func tableCells(line string, offset int) []tableCell {
	line = strings.TrimRight(line, " \t\r")
	start := len(line) - len(strings.TrimLeft(line, " \t"))
	if start == len(line) {
		return nil
	}
	if line[start] == '|' {
		start++
	}
	var cells []tableCell
	appendCell := func(end int) {
		raw := line[start:end]
		cells = append(cells, tableCell{strings.TrimSpace(raw), offset + start + len(raw) - len(strings.TrimLeft(raw, " \t"))})
	}
	separated := false
	for i := start; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) {
			i++
			continue
		}
		if line[i] != '|' {
			continue
		}
		separated = true
		appendCell(i)
		start = i + 1
	}
	if !separated {
		return nil
	}
	if start < len(line) {
		appendCell(len(line))
	}
	return cells
}

func markdownRows(text string, base, width int, style tcell.Style) []transcriptRow {
	if !strings.Contains(text, "|") {
		return markdownTextRows(text, base, width, style)
	}
	lines := strings.Split(text, "\n")
	offsets := make([]int, len(lines)+1)
	offsets[0] = base
	for i, line := range lines {
		offsets[i+1] = offsets[i] + len(line) + 1
	}
	var result []transcriptRow
	plainStart := 0
	flush := func(end int) {
		if end > plainStart {
			result = append(result, markdownTextRows(strings.Join(lines[plainStart:end], "\n"), offsets[plainStart], width, style)...)
		}
	}
	fence := ""
	for i := 0; i+1 < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		marker := fenceMarker(trimmed)
		if fence != "" {
			if marker == trimmed && strings.HasPrefix(marker, fence) {
				fence = ""
			}
			continue
		}
		if marker != "" {
			fence = marker
			continue
		}
		header := tableCells(lines[i], offsets[i])
		if len(header) == 0 {
			continue
		}
		rules := tableCells(lines[i+1], offsets[i+1])
		if len(rules) != len(header) {
			continue
		}
		valid := true
		for _, rule := range rules {
			if !tableRule.MatchString(rule.text) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		flush(i)
		data := [][]tableCell{header}
		end := i + 2
		for ; end < len(lines); end++ {
			cells := tableCells(lines[end], offsets[end])
			if len(cells) == 0 || len(cells) > len(header) {
				break
			}
			data = append(data, cells)
		}
		result = append(result, renderMarkdownTable(data, rules, width, style)...)
		plainStart = end
		i = end - 1
	}
	flush(len(lines))
	return result
}

func renderMarkdownTable(data [][]tableCell, rules []tableCell, width int, style tcell.Style) []transcriptRow {
	n := len(rules)
	sizes := make([]int, n)
	wanted := make([]int, n)
	budget := width - 3*(n-1)
	for _, record := range data {
		for i, cell := range record {
			wanted[i] = max(wanted[i], textwidth.StringWidth(cell.text))
			for _, r := range cell.text {
				sizes[i] = max(sizes[i], textwidth.StringWidth(string(r)))
			}
		}
	}
	for i := range sizes {
		sizes[i] = max(1, sizes[i])
		budget -= sizes[i]
	}
	var out []transcriptRow
	if budget < 0 {
		// The pane cannot fit even one glyph per column. Keep every value with its heading.
		for _, record := range data[1:] {
			for j, cell := range record {
				out = append(out, markdownTextRows(data[0][j].text, data[0][j].offset, width, style.Bold(true))...)
				out = append(out, markdownTextRows(cell.text, cell.offset, width, style)...)
			}
		}
		if len(data) == 1 {
			for _, cell := range data[0] {
				out = append(out, markdownTextRows(cell.text, cell.offset, width, style.Bold(true))...)
			}
		}
		return out
	}
	for budget > 0 {
		best := -1
		for j, size := range sizes {
			if size < wanted[j] && (best < 0 || size < sizes[best]) {
				best = j
			}
		}
		if best < 0 {
			break
		}
		sizes[best]++
		budget--
	}
	for i, record := range data {
		cols := make([][]transcriptRow, n)
		height := 1
		for j, cell := range record {
			st := style
			if i == 0 {
				st = st.Bold(true)
			}
			cols[j] = markdownTextRows(cell.text, cell.offset, sizes[j], st)
			height = max(height, len(cols[j]))
		}
		for k := 0; k < height; k++ {
			row := transcriptRow{style: style}
			var body strings.Builder
			add := func(s string) {
				if s != "" {
					body.WriteString(s)
					row.markdown = append(row.markdown, markdownRun{s, record[0].offset, style})
				}
			}
			for j, col := range cols {
				if j > 0 {
					add(" │ ")
				}
				var cell transcriptRow
				if k < len(col) {
					cell = col[k]
				}
				space := max(0, sizes[j]-textwidth.StringWidth(cell.text))
				left := 0
				if strings.HasSuffix(rules[j].text, ":") {
					left = space
					if strings.HasPrefix(rules[j].text, ":") {
						left /= 2
					}
				}
				add(strings.Repeat(" ", left))
				body.WriteString(cell.text)
				row.markdown = append(row.markdown, cell.markdown...)
				add(strings.Repeat(" ", space-left))
			}
			row.text = body.String()
			out = append(out, row)
		}
		if i == 0 {
			bars := make([]string, n)
			for j, size := range sizes {
				bars[j] = strings.Repeat("─", size)
			}
			out = append(out, transcriptRow{text: strings.Join(bars, "─┼─"), style: style})
		}
	}
	return out
}
