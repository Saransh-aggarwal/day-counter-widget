package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultState(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	s := DefaultState(now)

	if len(s.Events) != 3 {
		t.Fatalf("expected 3 default events, got %d", len(s.Events))
	}
	if s.Events[0].Date != "2027-01-01" {
		t.Errorf("expected first event date 2027-01-01, got %s", s.Events[0].Date)
	}
	if s.Opacity != DefOpacity {
		t.Errorf("expected opacity %d, got %d", DefOpacity, s.Opacity)
	}
	if !s.Units.Days || s.Units.Hours || s.Units.Weeks || s.Units.Months {
		t.Errorf("expected only days enabled by default, got %+v", s.Units)
	}
	if s.Initialized {
		t.Errorf("expected Initialized=false for fresh default state")
	}
}

func TestNormalizeState(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)

	s := AppState{
		ActiveIndex: 99,
		Opacity:     -10,
		GlassFrost:  -5,
		Units:       UnitsConfig{},
		Events:      nil,
	}
	NormalizeState(&s, now)

	if s.Opacity != MinOpacity {
		t.Errorf("expected opacity clamped to %d, got %d", MinOpacity, s.Opacity)
	}
	if s.GlassFrost != MinFrost {
		t.Errorf("expected glassFrost clamped to %d, got %d", MinFrost, s.GlassFrost)
	}
	if !s.Units.Days {
		t.Errorf("expected days fallback enabled when all units false")
	}
	if len(s.Events) != 3 {
		t.Errorf("expected default events populated when empty, got %d", len(s.Events))
	}
	if s.ActiveIndex != 0 {
		t.Errorf("expected activeIndex reset to 0, got %d", s.ActiveIndex)
	}

	s.Opacity = 150
	s.GlassFrost = 180
	s.ActiveIndex = 50
	NormalizeState(&s, now)
	if s.Opacity != MaxOpacity {
		t.Errorf("expected opacity clamped to %d, got %d", MaxOpacity, s.Opacity)
	}
	if s.GlassFrost != MaxFrost {
		t.Errorf("expected glassFrost clamped to %d, got %d", MaxFrost, s.GlassFrost)
	}
	if s.ActiveIndex != len(s.Events)-1 {
		t.Errorf("expected activeIndex clamped to %d, got %d", len(s.Events)-1, s.ActiveIndex)
	}

	s.ActiveIndex = -5
	s.Opacity = 0
	s.GlassFrost = 0
	NormalizeState(&s, now)
	if s.Opacity != 0 {
		t.Errorf("expected explicit zero opacity preserved, got %d", s.Opacity)
	}
	if s.GlassFrost != 0 {
		t.Errorf("expected explicit zero glassFrost preserved, got %d", s.GlassFrost)
	}
	if s.ActiveIndex != 0 {
		t.Errorf("expected negative activeIndex clamped to 0, got %d", s.ActiveIndex)
	}
}

func TestSaveAndLoadStateAtomic(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "state.json")

	// Missing file returns default, exists=false, err=nil
	loaded, existed, err := LoadState(path, now)
	if err != nil {
		t.Fatalf("unexpected error loading missing file: %v", err)
	}
	if existed {
		t.Fatalf("expected existed=false for missing file")
	}
	if len(loaded.Events) != 3 {
		t.Fatalf("expected 3 default events, got %d", len(loaded.Events))
	}

	// Modify and save atomically
	loaded.ActiveIndex = 1
	loaded.Opacity = 64
	loaded.Spotlight = true
	loaded.Locked = true
	loaded.Initialized = true
	loaded.Pos = WindowPos{X: 1200, Y: 40, HasPos: true}
	loaded.Units = UnitsConfig{Weeks: true, Days: true, Hours: true}
	loaded.Events = append(loaded.Events, Event{
		ID:      "e4",
		Title:   "Conference",
		Date:    "2027-06-15",
		Created: "2026-12-31",
		Color:   "#fbbf24",
	})

	if err := SaveStateAtomic(path, loaded); err != nil {
		t.Fatalf("SaveStateAtomic failed: %v", err)
	}

	got, existed, err := LoadState(path, now)
	if err != nil {
		t.Fatalf("LoadState failed: %v", err)
	}
	if !existed {
		t.Fatalf("expected existed=true after save")
	}
	if got.ActiveIndex != 1 || got.Opacity != 64 || !got.Spotlight || !got.Locked || !got.Initialized {
		t.Errorf("round-trip flags mismatch: %+v", got)
	}
	if !got.Pos.HasPos || got.Pos.X != 1200 || got.Pos.Y != 40 {
		t.Errorf("round-trip pos mismatch: %+v", got.Pos)
	}
	if !got.Units.Weeks || !got.Units.Days || !got.Units.Hours || got.Units.Months {
		t.Errorf("round-trip units mismatch: %+v", got.Units)
	}
	if len(got.Events) != 4 || got.Events[3].Title != "Conference" {
		t.Errorf("round-trip events mismatch: %+v", got.Events)
	}
}

func TestClampWindowRect(t *testing.T) {
	tests := []struct {
		name                             string
		x, y, w, h                       int32
		left, top, right, bottom         int32
		wantX, wantY                     int32
	}{
		{"inside", 100, 100, 340, 200, 0, 0, 1920, 1040, 100, 100},
		{"off left-top", -50, -30, 340, 200, 0, 0, 1920, 1040, 0, 0},
		{"off right-bottom", 1800, 950, 340, 200, 0, 0, 1920, 1040, 1580, 840},
		{"secondary monitor negative coords", -1950, 50, 340, 200, -1920, 0, 0, 1040, -1920, 50},
		{"oversized window clamps to top-left", 200, 200, 2000, 1200, 0, 0, 1920, 1040, 0, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gx, gy := ClampWindowRect(tc.x, tc.y, tc.w, tc.h, tc.left, tc.top, tc.right, tc.bottom)
			if gx != tc.wantX || gy != tc.wantY {
				t.Errorf("ClampWindowRect = (%d, %d), want (%d, %d)", gx, gy, tc.wantX, tc.wantY)
			}
		})
	}
}
