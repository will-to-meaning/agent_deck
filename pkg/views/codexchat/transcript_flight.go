package codexchat

import (
	"math"
	"math/rand/v2"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	transcriptCopyDuration = 540 * time.Millisecond
	transcriptMenuDuration = time.Second
)

type transcriptParticle struct {
	lines           []string
	origin, target  transcriptPoint
	scatter         transcriptPoint
	color           visual.RGB
	swatch          visual.RGB
	delay, duration time.Duration
	overshoot       bool
	spiral          float64
	border          bool
}

type transcriptFlight struct {
	started    time.Time
	duration   time.Duration
	parts      []transcriptParticle
	assembling bool
	menuBounds paneBounds
}

type transcriptGlyph struct {
	value rune
	point transcriptPoint
}

func (f *transcriptFlight) add(part transcriptParticle) {
	f.parts = append(f.parts, part)
	f.duration = max(f.duration, part.delay+part.duration)
}

func (v *workspaceView) startTranscriptMenuAssembly() {
	menu := v.selection.menu()
	if menu.bounds.width == 0 || v.workspace == nil || v.workspace.motionOff || v.screen == nil {
		return
	}
	width, height := v.screen.Size()
	if width <= 0 || height <= 0 {
		return
	}
	f := transcriptFlight{started: time.Now(), assembling: true, menuBounds: menu.bounds}
	addPart := func(lines []string, x, y int, color visual.RGB, delay, arrival time.Duration, border bool) {
		f.add(transcriptParticle{
			lines: lines, color: color, target: transcriptPoint{x, y},
			delay: delay, duration: arrival - delay, border: border,
		})
	}
	b, rows := menu.bounds, menu.borderRows()
	rail := make([]string, b.height-2)
	for _, item := range menu.items {
		rail[item.y-b.y-1] = "│"
	}
	last := len(rows) - 1
	addPart([]string{rows[0]}, b.x, b.y, readyBlue, 0, 530*time.Millisecond, true)
	addPart(rail, b.x, b.y+1, readyBlue, 95*time.Millisecond, 665*time.Millisecond, true)
	addPart(rail, b.x+b.width-1, b.y+1, readyBlue, 130*time.Millisecond, 730*time.Millisecond, true)
	addPart([]string{rows[last]}, b.x, b.y+last, readyBlue, 200*time.Millisecond, 800*time.Millisecond, true)
	for i, row := range rows[1:last] {
		if rail[i] == "" {
			arrival := time.Duration(820+8*i) * time.Millisecond
			addPart([]string{row}, b.x, b.y+1+i, readyBlue, 260*time.Millisecond, arrival, true)
		}
	}
	for i, item := range menu.items {
		color := ink.Text
		if !item.enabled {
			color = ink.Muted
		}
		delay := time.Duration(310+60*i) * time.Millisecond
		arrival := transcriptMenuDuration - time.Duration(len(menu.items)-1-i)*40*time.Millisecond
		addPart([]string{item.label}, item.x, item.y, color, delay, arrival, false)
	}
	f.assemble(width, height)
	v.transcriptFlight = f
}

func (f *transcriptFlight) assemble(width, height int) {
	origin := transcriptOffscreenCorner(width, height, f.menuBounds.width)
	count := len(f.parts)
	lanes := rand.Perm(count)
	overshoots := 2 + rand.IntN(2)
	paired := 2 + rand.IntN(count-4)
	pairGap := time.Duration(rand.IntN(2)) * 14 * time.Millisecond
	for i := range f.parts {
		part := &f.parts[i]
		lane := lanes[i]
		bend := 6*lane/(count-1) - 3
		part.origin = origin
		part.scatter = transcriptPoint{bend*7 + rand.IntN(7) - 3, -bend*3 + rand.IntN(5) - 2}
		part.overshoot = lane < overshoots
		part.spiral = 2 * math.Pi * float64(lane+1) / float64(count)
		if i == paired {
			previous := f.parts[i-1]
			part.delay = previous.delay + pairGap
			part.duration = previous.duration
		}
	}
}

func transcriptOffscreenCorner(width, height, partWidth int) transcriptPoint {
	x := []int{-partWidth - 2, width + 2}
	y := []int{-5, height + 2}
	return transcriptPoint{x[rand.IntN(len(x))], y[rand.IntN(len(y))]}
}

func (v *workspaceView) transcriptCopyGlyphs() []transcriptGlyph {
	s := v.selection
	var glyphs []transcriptGlyph
	const maxGlyphs = 96
	add := func(x, y int, glyph rune) {
		if len(glyphs) < maxGlyphs && !unicode.IsSpace(glyph) {
			glyphs = append(glyphs, transcriptGlyph{glyph, transcriptPoint{x, y}})
		}
	}
	if s.dragged {
		v.visitTranscriptSelection(add)
		return glyphs
	}
	if s.message == nil {
		return nil
	}
	for _, row := range v.selectionRows {
		if row.pane != s.pane || row.border || row.message == nil || row.message.key != s.message.key {
			continue
		}
		x := row.x
		for _, glyph := range row.text {
			add(x, row.y, glyph)
			x += max(1, textwidth.StringWidth(string(glyph)))
		}
	}
	return glyphs
}

func (v *workspaceView) newTranscriptCopyFlight(target transcriptPoint) transcriptFlight {
	if v.workspace.motionOff {
		return transcriptFlight{}
	}
	f := transcriptFlight{started: time.Now()}
	for i, glyph := range v.selection.glyphs {
		f.add(transcriptParticle{
			lines: []string{string(glyph.value)}, origin: glyph.point, target: target, color: ink.Highlight,
			scatter: transcriptPoint{((i*7+3)%15 - 7) * 4, ((i*5+2)%13 - 6) * 2},
			delay:   time.Duration(i%5) * 15 * time.Millisecond, duration: transcriptCopyDuration,
		})
	}
	return f
}

func (f transcriptFlight) active(now time.Time) bool {
	return len(f.parts) > 0 && now.Sub(f.started) < f.duration
}

func (p transcriptParticle) position(phase float64) transcriptPoint {
	// Quintic easing starts and ends at rest along a continuous curved path.
	progress := phase * phase * phase * (phase*(6*phase-15) + 10)
	remaining := 1 - progress
	axis := func(origin, target, scatter int, overshootLimit float64) float64 {
		start, end := float64(origin), float64(target)
		distance, bend := end-start, float64(scatter)
		control1 := start + .22*distance + 1.4*bend
		control2 := end - .18*distance + bend
		if p.overshoot {
			control2 = end + max(-overshootLimit, min(overshootLimit, 1.25*distance))
		}
		return remaining*remaining*remaining*start +
			3*remaining*remaining*progress*control1 +
			3*remaining*progress*progress*control2 + progress*progress*progress*end
	}
	x := axis(p.origin.x, p.target.x, p.scatter.x, 58)
	y := axis(p.origin.y, p.target.y, p.scatter.y, 26)
	if p.spiral != 0 {
		// The rotating offset tapers to zero at both ends of the path.
		envelope := math.Sin(math.Pi * progress)
		radius := envelope * envelope * (1 - .4*progress)
		angle := p.spiral + 2*math.Pi*progress
		x += 24 * radius * math.Cos(angle)
		y += 11 * radius * math.Sin(angle)
	}
	return transcriptPoint{int(math.Round(x)), int(math.Round(y))}
}

func (v *workspaceView) renderTranscriptFlight(now time.Time) {
	f := v.transcriptFlight
	if v.workspace.motionOff || !f.active(now) || f.assembling && v.selection.menu().bounds != f.menuBounds {
		v.transcriptFlight = transcriptFlight{}
		return
	}
	f.draw(v.screen, now)
}

func (f transcriptFlight) draw(screen tcell.Screen, now time.Time) {
	width, height := screen.Size()
	elapsed := now.Sub(f.started)
	if f.assembling && f.parts[0].arrived(elapsed) {
		clearTranscriptMenuBackground(screen, f.menuBounds)
	}
	for _, part := range f.parts {
		if elapsed < part.delay || part.border && part.arrived(elapsed) {
			continue
		}
		phase := min(1, float64(elapsed-part.delay)/float64(part.duration))
		pos := part.position(phase)
		opacity := min(1, (1-phase)*4)
		if f.assembling {
			opacity = min(1, phase*2.5)
		}
		if opacity <= 0 {
			continue
		}
		color := visual.Mix(ink.Background, part.color, opacity)
		style := baseStyle.Foreground(inkColor(color)).Bold(true)
		if part.swatch != 0 {
			part.swatch = visual.Mix(ink.Background, part.swatch, opacity)
		}
		part.draw(screen, pos, width, height, style, false)
	}
	if f.assembling {
		// Settled borders stay above every moving fragment.
		for _, part := range f.parts {
			if part.border && part.arrived(elapsed) {
				style := baseStyle.Foreground(inkColor(part.color))
				part.draw(screen, part.target, width, height, style, true)
			}
		}
	}
}

func (p transcriptParticle) arrived(elapsed time.Duration) bool {
	return elapsed >= p.delay+p.duration
}

func (p transcriptParticle) draw(screen tcell.Screen, pos transcriptPoint, width, height int, style tcell.Style, settledBorder bool) {
	for i, line := range p.lines {
		y := pos.y + i
		if line == "" || y < 0 || y >= height {
			continue
		}
		if settledBorder {
			clearTranscriptWideOverlap(screen, pos.x, y)
		}
		drawTranscriptFragment(screen, pos.x, y, width, line, style)
		if p.swatch != 0 {
			drawTranscriptFragment(screen, pos.x+2, y, width, "■", style.Foreground(inkColor(p.swatch)))
		}
	}
}

func drawTranscriptFragment(screen tcell.Screen, x, y, width int, line string, style tcell.Style) {
	for _, r := range line {
		cells := textwidth.StringWidth(string(r))
		if x >= 0 && x+cells <= width && cells > 0 {
			screen.SetContent(x, y, r, nil, style)
		}
		x += cells
	}
}
