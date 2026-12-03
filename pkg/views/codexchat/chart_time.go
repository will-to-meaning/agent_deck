package codexchat

import (
	"time"

	visual "github.com/will-to-meaning/terminal_visuals"
)

type tokenTimeMarker struct {
	column int
	at     time.Time
}

const timeAxisDayFormat = "01/02"

func timeAxisDayColor(day int) visual.RGB {
	colors := [...]visual.RGB{flowCyan, flowViolet}
	return visual.Mix(ink.Muted, colors[day%len(colors)], .65)
}

func localDayStart(at time.Time) time.Time {
	at = at.Local()
	year, month, day := at.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, at.Location())
}

func (c *chat) drawTokenTimeAxis(y, width int, buckets []tokenBucket, start, end time.Time, step time.Duration) {
	day := localDayStart(start)
	color := 0
	var boundaries []tokenTimeMarker
	// Each bucket occupies the same fraction of the plot. Do not paint a
	// future day just because the last bucket extends past the current time.
	cellDuration := step * time.Duration(len(buckets)) / time.Duration(width)
	for col := range width {
		at := start.Add(min(cellDuration*time.Duration(col), end.Sub(start)))
		if col == width-1 {
			at = end
		}
		nextDay := localDayStart(at)
		glyph := '━'
		if !day.Equal(nextDay) {
			day = nextDay
			color ^= 1
			glyph = '┯'
			boundaries = append(boundaries, tokenTimeMarker{col, day})
		}
		c.screen.SetContent(chartLeft+col, y, glyph, nil, baseStyle.Foreground(inkColor(timeAxisDayColor(color))))
	}
	c.drawTokenTimeLabels(y+1, width, buckets, boundaries, start, end, step)
}

func tokenAxisClockFormat(width int, start, end time.Time, step time.Duration) string {
	if step < time.Minute {
		if width >= 17 {
			return "15:04:05"
		}
		if start.Local().Format("15:04") == end.Local().Format("15:04") {
			return "04:05"
		}
	}
	return "15:04"
}

func (c *chat) drawTokenTimeLabels(y, width int, buckets []tokenBucket, days []tokenTimeMarker, start, end time.Time, step time.Duration) {
	clock := tokenAxisClockFormat(width, start, end, step)
	occupied := make([]bool, width)
	seen := make(map[int64]bool)
	place := func(x int, at time.Time, label string) {
		n := len(label)
		if seen[at.Unix()] || x < 0 || x+n > width {
			return
		}
		for i := max(0, x-1); i < min(width, x+n+1); i++ {
			if occupied[i] {
				return
			}
		}
		for i := x; i < x+n; i++ {
			occupied[i] = true
		}
		seen[at.Unix()] = true
		c.draw(chartLeft+x, y, n, label, chartDim)
	}
	startLabel := start.Local().Format(clock)
	place(0, start, startLabel)
	for i, marker := range days {
		label := marker.at.Format(timeAxisDayFormat)
		x := min(marker.column-len(label)/2, width-len(label))
		if i == 0 {
			x = max(len(startLabel)+1, x)
		}
		place(x, marker.at, label)
	}
	endLabel := end.Local().Format(clock)
	if endLabel != startLabel || len(days) > 0 {
		place(width-len(endLabel), end, endLabel)
	}
	for i, bucket := range buckets {
		if bucket.input == 0 && bucket.output == 0 {
			continue
		}
		left, right := i*width/len(buckets), (i+1)*width/len(buckets)
		at := start.Add(time.Duration(i) * step)
		label := at.Local().Format(clock)
		place((left+right-len(label))/2, at, label)
	}
}
