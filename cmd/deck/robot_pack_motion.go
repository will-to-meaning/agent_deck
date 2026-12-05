package main

import (
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"image"
	"math"
)

// Layer coordinates are relative to the sprite so the same choreography scales
// from a carousel thumbnail to the home mascot.
func drawPackMotion(screen robot.CellWriter, clip, area, at image.Rectangle, d robot.Design, absence float64, entering, home bool, bg tcell.Color) {
	motion := d.Exit
	if entering {
		motion = d.Entrance
	}
	if motion.Effect == "web-swing" || (motion.Reverse == "exit" && d.Exit.Effect == "web-swing") {
		drawSpiderManFlight(screen, clip, area, at, d, absence, bg)
		return
	}
	if home {
		absence /= spiderFlightEnd
	}
	if absence >= 1 {
		return
	}
	t := absence
	if entering && motion.Reverse != "exit" {
		t = 1 - t
	}
	if motion.Reverse == "exit" {
		motion = d.Exit
	}
	for _, layer := range motion.Layers {
		keys := layer.Keys
		if len(keys) < 2 || t < keys[0][0] || t > keys[len(keys)-1][0] {
			continue
		}
		for i := 1; i < len(keys); i++ {
			a, b := keys[i-1], keys[i]
			if t > b[0] || b[0] <= a[0] {
				continue
			}
			u := (t - a[0]) / (b[0] - a[0])
			u = u * u * (3 - 2*u)
			sample := func(j int) float64 { return a[j] + (b[j]-a[j])*u }
			origin := at.Min.Add(image.Pt(int(math.Round(sample(1)*float64(at.Dx()))), int(math.Round(sample(2)*float64(at.Dy())))))
			extent := max(0., min(3., sample(3)))
			color := layer.Color
			if swatch, ok := d.Palette[color]; ok {
				color = swatch
			}
			style := tcell.StyleDefault.Foreground(tcell.GetColor(color))
			dot := func(x, y int, r rune) {
				if image.Pt(x, y).In(clip) {
					screen.SetContent(x, y, r, nil, style)
				}
			}
			switch layer.Kind {
			case "figure":
				// Scale about the sprite center, using terminal pixel aspect ratio.
				width := max(1, int(math.Round(float64(at.Dx())*extent)))
				height := robot.UniformRows(width)
				if width == at.Dx() {
					height = at.Dy()
				}
				center := origin.Add(image.Pt(at.Dx()/2, at.Dy()/2))
				corner := center.Sub(image.Pt(width/2, height/2))
				if width < 3 {
					if center.In(clip) {
						screen.SetContent(center.X, center.Y, '▪', nil, tcell.StyleDefault.Foreground(tcell.GetColor(d.Palette["R"])))
					}
				} else {
					robot.DrawUniform(screen, image.Rectangle{Min: corner, Max: corner.Add(image.Pt(width, height))}, clip, d, false, bg)
				}
			case "body":
				robot.DrawUniform(screen, at.Sub(at.Min).Add(origin), clip, d, false, bg)
			case "wipe":
				mask := at
				mask.Max.X = at.Min.X + int(math.Round(extent*float64(at.Dx())))
				robot.DrawUniform(screen, at, clip.Intersect(mask), d, false, bg)
			case "stamp":
				for j, r := range []rune(layer.Glyph) {
					dot(origin.X+j, origin.Y, r)
				}
			case "ring":
				for j := 0; j < 48; j++ {
					angle := float64(j) * math.Pi / 24
					dot(origin.X+int(math.Round(math.Cos(angle)*extent*float64(at.Dx()))), origin.Y+int(math.Round(math.Sin(angle)*extent*float64(at.Dy()))), '·')
				}
			case "curtain":
				for y := 0; y < int(math.Round(extent*float64(at.Dy()))); y++ {
					for x := 0; x < at.Dx(); x++ {
						r := '▒'
						if (x+y)%2 == 0 {
							r = '▓'
						}
						dot(origin.X+x, origin.Y+y, r)
					}
				}
			}
			break
		}
	}
}
