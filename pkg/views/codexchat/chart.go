package codexchat

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type tokenHistory struct {
	samples []core.CodexTokenSample
}

func (h *tokenHistory) record(sample core.CodexTokenSample) {
	sample.Input = max(sample.Input, 0)
	sample.Output = max(sample.Output, 0)
	if len(h.samples) > 0 {
		last := h.samples[len(h.samples)-1]
		if sample.At.Before(last.At) {
			sample.At = last.At
		}
		sample.Input = max(last.Input, sample.Input)
		sample.Output = max(last.Output, sample.Output)
		if sample.Input == last.Input && sample.Output == last.Output {
			return
		}
	}
	h.samples = append(h.samples, sample)
}

type tokenBucket struct {
	input, output int64
	total         int64
}

func (h tokenHistory) buckets(columns int, now time.Time) ([]tokenBucket, time.Time, time.Duration) {
	if len(h.samples) == 0 {
		return nil, now, 0
	}
	first := h.samples[0].At
	end := now
	if last := h.samples[len(h.samples)-1].At; last.After(end) {
		end = last
	}
	step := time.Second
	for end.Truncate(step).Sub(first.Truncate(step))/step >= time.Duration(columns) {
		step *= 2
	}
	start := first.Truncate(step)
	count := int(end.Truncate(step).Sub(start)/step) + 1
	result := make([]tokenBucket, count)
	var prev core.CodexTokenSample
	for _, sample := range h.samples {
		bucket := &result[int(sample.At.Sub(start)/step)]
		bucket.input += sample.Input - prev.Input
		bucket.output += sample.Output - prev.Output
		prev = sample
	}
	var total int64
	for i := range result {
		total += result[i].input + result[i].output
		result[i].total = total
	}
	return result, start, step
}

const (
	chartScaleWidth = 7
	chartLeft       = chartScaleWidth + 2
	chartRightInset = chartScaleWidth + 2
)

var (
	totalColor  = tcell.ColorLightYellow
	inputColor  = tcell.ColorDeepSkyBlue
	outputColor = tcell.ColorLightSalmon
	chartDim    = baseStyle.Foreground(inkColor(ink.Muted))
)

func tokenChartFits(rows, width int) bool { return rows >= 2 && width-chartLeft-chartRightInset >= 16 }

func (c *chat) hasTokenUsage() bool {
	if len(c.chart.samples) == 0 {
		return false
	}
	last := c.chart.samples[len(c.chart.samples)-1]
	return last.Input+last.Output > 0
}

// drawTokenChart overlays session totals on per-bucket bars using two scales.
func (c *chat) drawTokenChart(y, rows, width int, expanded, showDots bool) int {
	rightAxis := width - chartRightInset
	plotWidth := rightAxis - chartLeft
	expanded = expanded && tokenChartFits(rows, width)
	heading := local("▾ TOKENS [F3]", "▾ Token 用量 [F3]")
	if !expanded {
		heading = local("▸ TOKENS [F3]", "▸ Token 用量 [F3]")
	}
	if !c.hasTokenUsage() {
		c.draw(2, y, width-4, heading, chartDim.Bold(true))
		x := 4 + textwidth.StringWidth(heading)
		c.draw(x, y, width-x-2, local("Waiting for usage…", "等待用量…"), chartDim)
		return y + 1
	}
	last := c.chart.samples[len(c.chart.samples)-1]
	total := last.Input + last.Output
	if !expanded {
		c.drawTokenTotals(y, width, heading, last)
		if showDots {
			c.drawTokenDots(y+1, width, last)
			return y + 2
		}
		return y + 1
	}
	c.drawTokenTotals(y+1, width, "", last)
	end := time.Now()
	if last.At.After(end) {
		end = last.At
	}
	data, start, step := c.chart.buckets(max(plotWidth/2, 2), end)
	c.draw(2, y, width-4, heading+fmt.Sprintf(local("  ·  %s / bar", "  ·  每柱 %s"), step), chartDim.Bold(true))
	plotY := y + 3
	if showDots {
		c.drawTokenDots(y+2, width, last)
		plotY++
	}
	axisY := plotY + rows
	var peak int64
	for _, bucket := range data {
		peak = max(peak, bucket.input+bucket.output)
	}
	totalStyle := baseStyle.Foreground(totalColor)
	barScaleStyle := baseStyle.Foreground(inputColor)
	for _, label := range []struct {
		y          int
		total, bar string
	}{
		{plotY - 1, local("Total", "累计"), local("Bar", "单柱")},
		{plotY, compactTokens(total), compactTokens(peak)},
		{axisY, "0", "0"},
	} {
		columns := min(chartScaleWidth, textwidth.StringWidth(label.total))
		c.draw(chartLeft-1-columns, label.y, columns, label.total, totalStyle)
		c.draw(rightAxis+1, label.y, chartScaleWidth, label.bar, barScaleStyle)
	}
	for row := 0; row < rows; row++ {
		c.screen.SetContent(chartLeft-1, plotY+row, '│', nil, totalStyle)
		c.screen.SetContent(rightAxis, plotY+row, '│', nil, barScaleStyle)
		if row == 0 || (rows >= 4 && row == rows/2) {
			c.draw(chartLeft, plotY+row, plotWidth, strings.Repeat("┄", plotWidth), borderStyle)
		}
	}
	c.screen.SetContent(chartLeft-1, axisY, '┕', nil, totalStyle)
	c.screen.SetContent(rightAxis, axisY, '┙', nil, barScaleStyle)
	plot := make([][]rune, rows)
	for row := range plot {
		plot[row] = make([]rune, plotWidth)
	}
	var previousX, previousY int
	for i, bucket := range data {
		left := i * plotWidth / len(data)
		right := (i + 1) * plotWidth / len(data)
		center := (left + right - 1) / 2
		lineX := 2 * center
		level := rows*4 - 1 - int(math.Round(float64(bucket.total)/float64(total)*float64(rows*4-1)))
		if i == 0 {
			previousY = rows*4 - 1
		}
		brailleLine(plot, previousX, previousY, lineX, level)
		previousX, previousY = lineX, level
		if peak > 0 && bucket.input+bucket.output > 0 {
			barWidth := min(max(right-left-1, 1), 5)
			c.drawTokenBar(chartLeft+center-(barWidth-1)/2, axisY-1, barWidth, rows, bucket, peak)
		}
	}
	brailleLine(plot, previousX, previousY, plotWidth*2-1, previousY)
	for row, cells := range plot {
		for col, dots := range cells {
			if dots == 0 {
				continue
			}
			x, y := chartLeft+col, plotY+row
			glyph, _, style, _ := c.screen.GetContent(x, y)
			if glyph == '▄' {
				// A half block can already use both colors. An underline keeps
				// the line visible without replacing either half of the bar.
				c.screen.SetContent(x, y, glyph, nil, style.Underline(true, totalColor))
				continue
			}
			lineStyle := totalStyle.Bold(true)
			if glyph == '█' {
				// Keep the bar visible as the background wherever the line crosses it.
				fg, _, _ := style.Decompose()
				lineStyle = lineStyle.Background(fg)
			}
			c.screen.SetContent(x, y, '⠀'+dots, nil, lineStyle)
		}
	}
	c.drawTokenTimeAxis(axisY, plotWidth, data, start, end, step)
	c.draw(1, axisY+1, chartLeft-2, local("Time", "时间"), chartDim)
	return axisY + 2
}

func compactTokens(n int64) string {
	if n < 1_000 {
		return strconv.FormatInt(n, 10)
	}
	value := float64(n) / 1_000
	const units = "KMBT"
	unit := 0
	for value >= 999.995 && unit < len(units)-1 {
		value /= 1_000
		unit++
	}
	digits := strconv.FormatFloat(value, 'f', 2, 64)
	return strings.TrimRight(strings.TrimRight(digits, "0"), ".") + units[unit:unit+1]
}

func (c *chat) drawTokenBar(x, base, width, rows int, b tokenBucket, peak int64) {
	total := b.input + b.output
	units := max(1, int(math.Round(float64(total)/float64(peak)*float64(2*rows))))
	input := units
	if b.input == 0 {
		input = 0
	} else if b.output > 0 {
		units = max(units, 2)
		input = min(max(int(math.Round(float64(b.input)/float64(total)*float64(units))), 1), units-1)
	}
	for half := 0; half < units; half += 2 {
		bottom := outputColor
		if half < input {
			bottom = inputColor
		}
		glyph := '▄'
		style := baseStyle.Foreground(bottom)
		if half+1 < units {
			switch {
			case half+1 == input:
				style = style.Background(outputColor)
			default:
				glyph = '█'
			}
		}
		for col := 0; col < width; col++ {
			c.screen.SetContent(x+col, base-half/2, glyph, nil, style)
		}
	}
}

// brailleLine draws with two horizontal and four vertical dots per cell.
func brailleLine(plot [][]rune, x0, y0, x1, y1 int) {
	dots := [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}
	dx, dy := x1-x0, int(math.Abs(float64(y1-y0)))
	sy := 1
	if y1 < y0 {
		sy = -1
	}
	delta := dx - dy
	for {
		plot[y0/4][x0/2] |= dots[y0%4][x0%2]
		if x0 == x1 && y0 == y1 {
			return
		}
		step := 2 * delta
		if step > -dy {
			delta -= dy
			x0++
		}
		if step < dx {
			delta += dx
			y0 += sy
		}
	}
}

func (c *chat) draw(x, y, available int, text string, style tcell.Style) {
	if available > 0 {
		textwidth.Draw(c.screen, x, y, textwidth.Truncate(text, available), style)
	}
}
