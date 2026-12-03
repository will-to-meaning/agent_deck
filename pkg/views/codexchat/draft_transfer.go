package codexchat

import (
	"math/rand/v2"
	"slices"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

type draftTransfer struct {
	text     string
	draft    []rune
	cursor   int
	seed     uint64
	itemID   string
	landed   time.Time
	duration time.Duration
}

func newDraftTransfer(text string, draft []rune, cursor int) *draftTransfer {
	const shortLength, longLength = 20, 120
	glyphs := 0
	for _, r := range draft {
		if !unicode.IsSpace(r) {
			glyphs++
			if glyphs == longLength {
				break
			}
		}
	}
	duration := 500 * time.Millisecond
	duration += duration * time.Duration(max(0, glyphs-shortLength)) / (longLength - shortLength)
	return &draftTransfer{text: text, draft: draft, cursor: cursor, seed: rand.Uint64(), duration: duration}
}

func (t *draftTransfer) active(now time.Time) bool {
	return t != nil && !t.landed.IsZero() && now.Sub(t.landed) < t.duration
}

func (t *draftTransfer) match(entry item, now time.Time) {
	if t.itemID == "" && entry.ID != "" && entry.Type == "userMessage" && userItemMatches(entry, t.text) {
		t.itemID, t.landed = entry.ID, now
	}
}

func userItemMatches(entry item, text string) bool {
	for _, input := range entry.Content {
		if input.Type == "text" {
			question, _ := splitReferenceContext(input.Text)
			if question == text {
				return true
			}
		}
	}
	return false
}

const localUserItemPrefix = "deck/pending-user/"

func (c *chat) stageUserMessage(t *draftTransfer, requestID string, references []messageReference) {
	id := localUserItemPrefix + requestID
	entry := newUserMessage(id, "", claudeInput(t.text, references))
	entry.at, entry.pendingUserText = time.Now(), t.text
	if c.itemIndex == nil {
		c.itemIndex = make(map[string]int)
	}
	c.itemIndex[id] = len(c.items)
	c.items = append(c.items, entry)
	t.itemID, t.landed = id, entry.at
}

func (c *chat) mergePendingUserMessage(entry item) {
	for i, pending := range c.items {
		if pending.pendingUserText == "" || !userItemMatches(entry, pending.pendingUserText) {
			continue
		}
		delete(c.itemIndex, pending.ID)
		c.itemIndex[entry.ID] = i
		if t := c.draftTransfer; t != nil && t.itemID == pending.ID {
			t.itemID = entry.ID
		}
		return
	}
}

func (c *chat) discardPendingUserMessage(requestID string) {
	id := localUserItemPrefix + requestID
	index, ok := c.itemIndex[id]
	if !ok {
		return
	}
	delete(c.itemIndex, id)
	c.items = slices.Delete(c.items, index, index+1)
	for i := index; i < len(c.items); i++ {
		c.itemIndex[c.items[i].ID] = i
	}
	if t := c.draftTransfer; t != nil && t.itemID == id {
		c.draftTransfer = nil
	}
}

func (t *draftTransfer) progress(offset int, now time.Time) float64 {
	if t.landed.IsZero() {
		return 0
	}
	// The original byte offset gives the same randomized timing on both sides,
	// independent of how the composer and transcript wrap the message.
	hash := uint64(offset) + t.seed + 0x9e3779b97f4a7c15
	hash = (hash ^ hash>>30) * 0xbf58476d1ce4e5b9
	hash = (hash ^ hash>>27) * 0x94d049bb133111eb
	hash ^= hash >> 31
	stagger := float64(hash&1023) / 1023 * .42
	elapsed := float64(now.Sub(t.landed)) / float64(t.duration)
	return visual.EaseInOutCubic(min(1., max(0., (elapsed-stagger)/.58)))
}

func (c *chat) renderingDraft() ([]rune, int, *draftTransfer, time.Time) {
	pane, _ := c.screen.(*paneScreen)
	t := c.draftTransfer
	if pane != nil && pane.chatAppearance["send"] != "off" && !pane.transcriptFrameAt.IsZero() &&
		len(c.draft) == 0 && c.scroll == 0 && t.active(pane.transcriptFrameAt) {
		return t.draft, t.cursor, t, pane.transcriptFrameAt
	}
	return c.draft, c.cursor, nil, time.Time{}
}

func fadeTextStyle(style tcell.Style, opacity float64) tcell.Style {
	fg, bg, _ := style.Decompose()
	return style.Foreground(inkColor(visual.Mix(visual.RGB(bg.Hex()), visual.RGB(fg.Hex()), opacity)))
}

func (c *chat) drawDraftTransfer(x, y, width int, text string, start int, style tcell.Style, transfer *draftTransfer, now time.Time, leaving bool) {
	limit := x + width
	for offset, r := range text {
		index := start + offset
		if leaving && r == '\t' {
			x += 4
			continue
		}
		if unicode.IsControl(r) {
			r = ' '
		}
		cells := max(1, textwidth.StringWidth(string(r)))
		if x+cells > limit {
			break
		}
		color := style
		if index >= 0 {
			opacity := transfer.progress(index, now)
			if leaving {
				opacity = 1 - opacity
			}
			color = fadeTextStyle(style, opacity)
		}
		c.screen.SetContent(x, y, r, nil, color)
		x += cells
	}
}
