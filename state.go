package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const (
	MinOpacity = 0
	MaxOpacity = 92
	DefOpacity = 38

	MinFrost = 0
	MaxFrost = 100
	DefFrost = 40

	WidgetDefaultWidth  = 340
	WidgetDefaultHeight = 200
)

var defaultPalette = []string{
	"#38bdf8",
	"#34d399",
	"#fbbf24",
	"#f472b6",
	"#a78bfa",
}

// Event represents a single countdown event.
type Event struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Date    string `json:"date"`    // YYYY-MM-DD local calendar date
	Created string `json:"created"` // YYYY-MM-DD local calendar date
	Color   string `json:"color"`
}

// UnitsConfig controls which time breakdown units are displayed.
type UnitsConfig struct {
	Months bool `json:"months"`
	Weeks  bool `json:"weeks"`
	Days   bool `json:"days"`
	Hours  bool `json:"hours"`
}

// WindowPos persists the widget's top-left screen coordinates.
type WindowPos struct {
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	HasPos bool  `json:"hasPos"`
}

// AppState is persisted to %APPDATA%\DayCounterWidget\state.json.
type AppState struct {
	ActiveIndex  int         `json:"activeIndex"`
	Opacity      int         `json:"opacity"`
	GlassFrost   int         `json:"glassFrost"`
	Spotlight    bool        `json:"spotlight"`
	Locked       bool        `json:"locked"`
	AutoContrast bool        `json:"autoContrast"`
	Initialized  bool        `json:"initialized"`
	Pos          WindowPos   `json:"pos"`
	Units        UnitsConfig `json:"units"`
	Events       []Event     `json:"events"`
}

func formatDateOffset(now time.Time, days int) string {
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return base.AddDate(0, 0, days).Format("2006-01-02")
}

// DefaultState returns initial sample events and settings relative to now.
func DefaultState(now time.Time) AppState {
	return AppState{
		ActiveIndex:  0,
		Opacity:      DefOpacity,
		GlassFrost:   DefFrost,
		Spotlight:    false,
		Locked:       false,
		AutoContrast: true,
		Initialized:  false,
		Units: UnitsConfig{
			Days: true,
		},
		Events: []Event{
			{
				ID:      "e1",
				Title:   "New Year's Day",
				Date:    formatDateOffset(now, 1),
				Created: formatDateOffset(now, -14),
				Color:   defaultPalette[0],
			},
			{
				ID:      "e2",
				Title:   "Product Launch",
				Date:    formatDateOffset(now, 18),
				Created: formatDateOffset(now, -12),
				Color:   defaultPalette[1],
			},
			{
				ID:      "e3",
				Title:   "Tokyo Trip",
				Date:    formatDateOffset(now, 42),
				Created: formatDateOffset(now, -20),
				Color:   defaultPalette[4],
			},
		},
	}
}

// NormalizeState clamps opacity and frost, ensures valid units/events/activeIndex.
func NormalizeState(s *AppState, now time.Time) {
	if s.Opacity < MinOpacity {
		s.Opacity = MinOpacity
	} else if s.Opacity > MaxOpacity {
		s.Opacity = MaxOpacity
	}

	if s.GlassFrost < MinFrost {
		s.GlassFrost = MinFrost
	} else if s.GlassFrost > MaxFrost {
		s.GlassFrost = MaxFrost
	}

	if !s.Units.Months && !s.Units.Weeks && !s.Units.Days && !s.Units.Hours {
		s.Units.Days = true
	}

	if len(s.Events) == 0 {
		s.Events = DefaultState(now).Events
		s.ActiveIndex = 0
		return
	}

	for i := range s.Events {
		if s.Events[i].Color == "" {
			s.Events[i].Color = defaultPalette[i%len(defaultPalette)]
		}
		if s.Events[i].Created == "" {
			s.Events[i].Created = formatDateOffset(now, -14)
		}
	}

	if s.ActiveIndex < 0 {
		s.ActiveIndex = 0
	} else if s.ActiveIndex >= len(s.Events) {
		s.ActiveIndex = len(s.Events) - 1
	}
}

// LoadState reads AppState from path. The returned bool reports whether the
// file existed on disk and loaded cleanly.
func LoadState(path string, now time.Time) (AppState, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultState(now), false, nil
		}
		return DefaultState(now), false, err
	}

	s := DefaultState(now)
	if err := json.Unmarshal(data, &s); err != nil {
		return DefaultState(now), false, err
	}

	NormalizeState(&s, now)
	return s, true, nil
}

// SaveStateAtomic writes state to a temporary sibling file and renames it into place.
func SaveStateAtomic(path string, s AppState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// ClampWindowRect ensures a widget of size (w, h) positioned at (x, y) stays
// inside the given monitor work area rectangle.
func ClampWindowRect(x, y, w, h, workLeft, workTop, workRight, workBottom int32) (int32, int32) {
	maxX := workRight - w
	if maxX < workLeft {
		maxX = workLeft
	}
	maxY := workBottom - h
	if maxY < workTop {
		maxY = workTop
	}

	if x < workLeft {
		x = workLeft
	} else if x > maxX {
		x = maxX
	}

	if y < workTop {
		y = workTop
	} else if y > maxY {
		y = maxY
	}

	return x, y
}
