package robot

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
)

const Width, Height = 14, 10
const defaultID = "storm"
const CustomID = "custom"

//go:embed packs/*/*.json
var bundled embed.FS

type Layer struct {
	Kind         string
	Keys         [][4]float64
	Glyph, Color string
}
type Motion struct {
	Effect, Reverse string
	Duration        int
	Layers          []Layer
}

func (m Motion) Available() bool {
	return m.Duration > 0 && m.Duration <= 5000 && (m.Effect == "web-swing" || m.Reverse == "exit" || len(m.Layers) > 0)
}

type Design struct {
	Order          int
	Entrance, Exit Motion "json:\"-\""

	ID      string            `json:"id"`
	En      string            `json:"en"`
	Zh      string            `json:"zh"`
	Palette map[string]string `json:"palette"`
	Open    []string          `json:"open"`
	Closed  []string          `json:"closed"`
}

var catalog = loadCatalog()

func loadCatalog() []Design {
	root, _ := fs.Sub(bundled, "packs")
	return readPacks(root)
}
func readPacks(root fs.FS) []Design {
	var entries []Design
	dirs, _ := fs.ReadDir(root, ".")
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		read := func(name string, v any) bool {
			data, err := fs.ReadFile(root, dir.Name()+"/"+name+".json")
			return err == nil && json.Unmarshal(data, v) == nil
		}
		var d Design
		if !read("robot", &d) || !d.Valid() || d.ID != dir.Name() || d.ID == CustomID {
			continue
		}
		read("entrance", &d.Entrance)
		read("exit", &d.Exit)
		entries = append(entries, d)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
	return entries
}

func (d Design) Name() string { return (i18n.Text{En: d.En, Zh: d.Zh}).Get() }

func (d Design) Clone() Design {
	d.Palette, d.Open, d.Closed = maps.Clone(d.Palette), slices.Clone(d.Open), slices.Clone(d.Closed)
	return d
}

func (d Design) Valid() bool {
	if d.ID == "" || d.En == "" || d.Zh == "" || len(d.Open) != Height || len(d.Closed) != Height {
		return false
	}
	for _, slot := range []string{"R", "E"} {
		if _, ok := d.Palette[slot]; !ok {
			return false
		}
	}
	for slot, value := range d.Palette {
		if !strings.Contains("RAEM", slot) || len(slot) != 1 || len(value) != 7 || value[0] != '#' {
			return false
		}
		if _, err := strconv.ParseUint(value[1:], 16, 24); err != nil {
			return false
		}
	}
	for _, frame := range [][]string{d.Open, d.Closed} {
		for _, row := range frame {
			if len(row) != Width {
				return false
			}
			for _, slot := range row {
				if _, ok := d.Palette[string(slot)]; !ok && slot != '.' && slot != 'B' {
					return false
				}
			}
		}
	}
	return true
}

func Blank() Design {
	d := Design{ID: CustomID, En: "Custom robot", Zh: "自定义机器人", Palette: map[string]string{
		"R": "#ee9668", "E": "#39232d", "M": "#ffe8bc", "A": "#78acc3",
	}}
	row := strings.Repeat(".", Width)
	for range Height {
		d.Open = append(d.Open, row)
		d.Closed = append(d.Closed, row)
	}
	return d
}

type Selection struct {
	ID     string  `json:"id"`
	Custom *Design `json:"custom,omitempty"`
}

func Load() Selection {
	var selection Selection
	_ = json.Unmarshal(core.GetConfig().GetDisplay().Robot, &selection)
	if selection.Custom != nil && (selection.Custom.ID != CustomID || !selection.Custom.Valid()) {
		selection.Custom = nil
	}
	if selection.ID == "" {
		selection.ID = defaultID
	}
	selection.ID = selection.Active().ID
	return selection
}

func (s Selection) Designs() []Design {
	entries := slices.Clone(catalog)
	if s.Custom != nil {
		entries = append(entries, *s.Custom)
	}
	if len(entries) == 0 {
		return []Design{Blank()}
	}
	return entries
}

func (s Selection) Active() Design {
	if s.ID == CustomID && s.Custom != nil {
		return *s.Custom
	}
	for _, d := range catalog {
		if d.ID == s.ID {
			return d
		}
	}
	for _, d := range catalog {
		if d.ID == defaultID {
			return d
		}
	}
	if len(catalog) > 0 {
		return catalog[0]
	}
	return Blank()
}

func (s Selection) Save() error {
	if s.Custom != nil && !s.Custom.Valid() {
		return fmt.Errorf("invalid custom robot")
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return core.GetConfig().SetRobot(data)
}
