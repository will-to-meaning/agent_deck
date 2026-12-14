package codexchat

import (
	"math"
	"time"

	visual "github.com/will-to-meaning/terminal_visuals"
)

// A frame samples the same clockwise path for the tab and its pane title.
type statusLight struct {
	base              visual.RGB
	mark              rune
	phase, age, pulse float64
	pulseColor        visual.RGB
	retry             bool
}

func (c *chat) light(status sessionStatus, now time.Time, offset time.Duration) statusLight {
	l := statusLight{base: visual.RGB(status.color.Hex())}
	if now.IsZero() {
		return l
	}
	l.mark = status.mark
	l.phase = float64(now.UnixMilli()) / 1000
	l.phase = l.phase*(1+.04*offset.Seconds()) + offset.Seconds()*5
	l.retry = c.retrying
	l.age = now.Sub(c.completedAt).Seconds()
	if l.mark == '×' {
		l.age = now.Sub(c.failedAt).Seconds()
	}
	if l.mark == '●' {
		if c.liveUsage != nil {
			l.age = now.Sub(c.liveUsage.Started).Seconds()
		}
		if c.codexResponding {
			l.pulseColor = 0x76fffc
			l.pulse = math.Mod(l.phase*1.14, 1)
		}
		if age := now.Sub(c.toolAt).Seconds(); age >= 0 && age < .95 {
			l.pulseColor = 0xffb936
			l.pulse = age / .95
		}
	}
	return l
}

func glowPeak(distance float64) float64 {
	x := max(0, 1-math.Abs(distance))
	return x * x * (3 - 2*x)
}

func (l statusLight) color(u float64) visual.RGB {
	switch l.mark {
	case '!', '●':
		if l.mark == '!' || l.retry {
			t := math.Mod(l.phase, 2.4)
			brightness := .47 + .5*glowPeak((t-.35)/.32) + .34*glowPeak((t-.92)/.26)
			if l.mark == '●' {
				brightness = .65 + .32*math.Sin(l.phase*3)
			}
			return visual.Mix(ink.Background, 0xffaa42, brightness)
		}
		angle := 2 * math.Pi * u
		color := visual.Mix(0x417dff, flowViolet, .5+.5*math.Sin(angle-l.phase*1.35))
		color = visual.Mix(color, flowCyan, .45+.45*math.Sin(2*angle-l.phase*1.9))
		color = visual.Mix(ink.Background, color, .76+.19*math.Sin(3*angle-l.phase*1.4))
		if l.pulseColor != 0 {
			d := math.Abs(u - l.pulse)
			color = visual.Mix(color, l.pulseColor, glowPeak(min(d, 1-d)/.11))
		} else if l.age >= 0 && l.age < .8 {
			color = visual.Mix(color, flowCyan, glowPeak((min(u, 1-u)-.5*l.age/.8)/.14))
		}
		return color
	case '✓':
		if l.age >= 0 && l.age < visual.MergeDuration.Seconds() {
			progress := min(1, l.age/visual.MergeArrival.Seconds())
			d := min(u, 1-u) - .5*(1-progress)
			return visual.Mix(l.base, ink.Highlight, glowPeak(d/.13)*(1-l.age/visual.MergeDuration.Seconds()))
		}
	case '×':
		return visual.Mix(l.base, 0xffbaba, glowPeak((l.age-.12)/.12)+glowPeak((l.age-.43)/.13))
	}
	return l.base
}

func (l statusLight) edges(x, width int) (visual.RGB, visual.RGB) {
	u := (float64(x) - float64(width-1)/2) / float64(2*width+2)
	top := u
	if top < 0 {
		top++
	}
	return l.color(top), l.color(.5 - u)
}
