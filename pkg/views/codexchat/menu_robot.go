package codexchat

import (
	"image"
	"time"

	"github.com/kira-peter/agent_deck/pkg/ui/robot"
)

func unionRobotMenuBounds(a, b paneBounds) paneBounds {
	r := image.Rect(a.x, a.y, a.x+a.width, a.y+a.height).Union(image.Rect(b.x, b.y, b.x+b.width, b.y+b.height))
	return paneBounds{x: r.Min.X, y: r.Min.Y, width: r.Dx(), height: r.Dy()}
}

func (v *workspaceView) drawMenuRobot(menu paneBounds, now time.Time) {
	if v.menuRobot.ID == "" {
		return
	}
	w, h := v.screen.Size()
	area := image.Rect(0, workspaceTop, w, h-1)
	bounds := image.Rect(menu.x, menu.y, menu.x+menu.width, menu.y+menu.height)
	placement := robot.Beside(area, bounds)
	if placement.Empty() {
		return
	}
	blink := v.menuBlink.Advance(now, !v.workspace.motionOff)
	robot.Draw(v.screen, placement, v.menuRobot, blink, inkColor(ink.Background))
}
