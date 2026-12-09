package codexchat

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type markdownRun struct {
	text   string
	offset int
	style  tcell.Style
}

var markdownInline = regexp.MustCompile("(`+)([^`\\n]+)(`+)|\\*\\*([^*\\n]+)\\*\\*|__([^_\\n]+)__|\\*([^*\\n]+)\\*|~~([^~\\n]+)~~")

// Retain source byte positions so colored runs follow the same reveal and transfer timing as plain text.
func markdownTextRows(text string, base, width int, style tcell.Style) []transcriptRow {
	var rows []transcriptRow
	var fence string
	offset := base
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		start := offset
		offset += len(raw) + 1
		trimmed := strings.TrimLeft(line, " ")
		marker := fenceMarker(trimmed)
		if fence != "" && strings.HasPrefix(marker, fence) && strings.TrimSpace(trimmed[len(marker):]) == "" {
			fence = ""
			continue
		}
		if fence == "" && marker != "" {
			fence = marker
			continue
		}
		block := style
		if fence != "" {
			block = block.Foreground(inkColor(ink.Secondary))
		} else {
			indent := len(line) - len(trimmed)
			hashes := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
			switch {
			case indent <= 3 && hashes > 0 && hashes <= 6 && strings.HasPrefix(trimmed[hashes:], " "):
				start += indent + hashes + 1
				line = trimmed[hashes+1:]
				block = block.Bold(true).Foreground(inkColor(ink.Accent))
			case strings.HasPrefix(trimmed, "> "):
				block = block.Italic(true)
			}
		}
		row := transcriptRow{style: block, textOffset: start}
		used := 0
		var displayed strings.Builder
		flush := func() {
			row.text = displayed.String()
			rows = append(rows, row)
			row = transcriptRow{style: block, continuation: true}
			displayed = strings.Builder{}
			used = 0
		}
		emit := func(value string, pos int, inkStyle tcell.Style) {
			for len(value) > 0 {
				r, size := utf8.DecodeRuneInString(value)
				glyph := cleanLine(string(r))
				cells := max(1, textwidth.StringWidth(glyph))
				if used > 0 && used+cells > width {
					flush()
				}
				if used == 0 {
					row.textOffset = pos
				}
				n := len(row.markdown)
				if n > 0 && row.markdown[n-1].style == inkStyle && row.markdown[n-1].offset+len(row.markdown[n-1].text) == pos {
					row.markdown[n-1].text += glyph
				} else {
					row.markdown = append(row.markdown, markdownRun{glyph, pos, inkStyle})
				}
				displayed.WriteString(glyph)
				value = value[size:]
				pos += size
				used += cells
			}
		}
		cursor := 0
		if fence == "" {
			if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "+ ") || strings.HasPrefix(trimmed, "* ") {
				i := len(line) - len(trimmed)
				emit(line[:i], start, block)
				emit("•", start+i, block)
				cursor = i + 1
			}
			origin := cursor
			for _, m := range markdownInline.FindAllStringSubmatchIndex(line[origin:], -1) {
				styled := block
				var group int
				switch {
				case m[2] >= 0:
					if m[3]-m[2] != m[7]-m[6] {
						continue
					}
					group = 4
					styled = styled.Foreground(inkColor(ink.Secondary))
				case m[8] >= 0:
					group = 8
					styled = styled.Bold(true)
				case m[10] >= 0:
					group = 10
					styled = styled.Bold(true)
				case m[12] >= 0:
					group = 12
					styled = styled.Italic(true)
				default:
					group = 14
					styled = styled.StrikeThrough(true)
				}
				emit(line[cursor:origin+m[0]], start+cursor, block)
				emit(line[origin+m[group]:origin+m[group+1]], start+origin+m[group], styled)
				cursor = origin + m[1]
			}
		}
		emit(line[cursor:], start+cursor, block)
		flush()
	}
	return rows
}

func fenceMarker(line string) string {
	if len(line) < 3 || line[0] != '`' && line[0] != '~' {
		return ""
	}
	end := 1
	for end < len(line) && line[end] == line[0] {
		end++
	}
	if end < 3 {
		return ""
	}
	return line[:end]
}

// Ignore preview markup inside literal code, including an unfinished streamed fence.
func markdownCodeRanges(text string) [][2]int {
	var ranges [][2]int
	offset, opened := 0, 0
	var fence string
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		marker := fenceMarker(trimmed)
		if fence != "" {
			if strings.HasPrefix(marker, fence) && trimmed == marker {
				ranges = append(ranges, [2]int{opened, offset + len(line)})
				fence = ""
			}
		} else if marker != "" {
			opened = offset
			fence = marker
		} else if strings.Contains(line, "`") {
			for _, m := range markdownInline.FindAllStringSubmatchIndex(line, -1) {
				if m[2] >= 0 && m[3]-m[2] == m[7]-m[6] {
					ranges = append(ranges, [2]int{offset + m[0], offset + m[1]})
				}
			}
		}
		offset += len(line) + 1
	}
	if fence != "" {
		ranges = append(ranges, [2]int{opened, len(text)})
	}
	return ranges
}
