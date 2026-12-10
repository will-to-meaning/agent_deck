package codexchat

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type approvalRecord struct {
	ID, Anchor, Explanation, Detail, Status string
	At                                      time.Time
}

func (a *approvalRecord) statusText() string {
	switch a.Status {
	case "allowed":
		return local("Allowed", "已允许")
	case "auto":
		return local("Auto-allowed", "自动允许")
	case "declined":
		return local("Declined", "已拒绝")
	case "pending":
		return local("Pending", "待审批")
	default:
		return local("Ended without a recorded decision", "已结束，未记录决定")
	}
}
func (c *chat) approvalExpanded(id string) bool {
	if open, ok := c.approvalOpen[id]; ok {
		return open
	}
	return c.showTools
}

func (c *chat) startApproval(explanation, detail string) *approvalRecord {
	a := &approvalRecord{ID: "deck/approval/" + newClaudeID(), At: time.Now(), Explanation: explanation, Detail: detail}
	if n := len(c.items); n > 0 {
		prev := c.items[n-1]
		a.Anchor = prev.ID
		if prev.MessageID != "" {
			a.Anchor = prev.MessageID
		}
	}
	if c.itemIndex == nil {
		c.itemIndex = make(map[string]int)
	}
	c.saveItem(item{ID: a.ID, Type: "deckApproval", at: a.At, approval: a})
	c.setApprovalStatus(a, "pending")
	return a
}
func (c *chat) approvalFile() string {
	path := c.usageFile()
	if path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Dir(path)), "approvals", filepath.Base(path))
}
func (c *chat) closeApprovalRecords() {
	for _, p := range c.prompts {
		c.setApprovalStatus(p.record, "closed")
	}
}
func (c *chat) setApprovalStatus(a *approvalRecord, status string) {
	if a == nil || a.Status == status {
		return
	}
	a.Status = status
	path := c.approvalFile()
	if path == "" {
		return
	}
	err := os.MkdirAll(filepath.Dir(path), 0700)
	if err == nil {
		var f *os.File
		f, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err == nil {
			err = errors.Join(json.NewEncoder(f).Encode(a), f.Close())
		}
	}
	if err != nil {
		c.notice = err.Error()
	}
}

func (c *chat) restoreApprovalRecords() {
	path := c.approvalFile()
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		c.notice = err.Error()
		return
	}
	defer f.Close()
	var order []string
	records := map[string]*approvalRecord{}
	dec := json.NewDecoder(f)
	for {
		var a approvalRecord
		err = dec.Decode(&a)
		if err != nil {
			if err != io.EOF {
				c.notice = err.Error()
			}
			break
		}
		if a.ID == "" {
			continue
		}
		if records[a.ID] == nil {
			order = append(order, a.ID)
		}
		records[a.ID] = &a
	}
	if len(order) == 0 {
		return
	}
	for _, id := range order {
		if _, ok := c.itemIndex[id]; ok {
			continue
		}
		a := records[id]
		if a.Status == "pending" {
			a.Status = "closed"
		}
		pos := len(c.items)
		for i, e := range c.items {
			if a.Anchor != "" && (e.ID == a.Anchor || e.MessageID == a.Anchor) {
				pos = i + 1
				break
			}
			if pos == len(c.items) && !e.at.IsZero() && e.at.After(a.At) {
				pos = i
			}
		}
		for pos < len(c.items) && c.items[pos].approval != nil && !c.items[pos].at.After(a.At) {
			pos++
		}
		c.items = slices.Insert(c.items, pos, item{ID: id, Type: "deckApproval", at: a.At, approval: a})
	}
	c.itemIndex = make(map[string]int, len(c.items))
	for i, e := range c.items {
		c.itemIndex[e.ID] = i
	}
}
