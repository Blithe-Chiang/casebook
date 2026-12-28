package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"casebook/internal/library"
)

func TestResolveHeaderSortCyclesThroughDefault(t *testing.T) {
	column, descending := resolveHeaderSort("", false, ui.SortOrder{Column: library.SortColumnDate})
	if column != library.SortColumnDate || descending {
		t.Fatalf("first click = %q descending=%v", column, descending)
	}

	column, descending = resolveHeaderSort(column, descending,
		ui.SortOrder{Column: library.SortColumnDate, Descending: true})
	if column != library.SortColumnDate || !descending {
		t.Fatalf("second click = %q descending=%v", column, descending)
	}

	column, descending = resolveHeaderSort(column, descending,
		ui.SortOrder{Column: library.SortColumnDate})
	if column != "" || descending {
		t.Fatalf("third click = %q descending=%v, want default", column, descending)
	}

	column, descending = resolveHeaderSort(library.SortColumnDate, true,
		ui.SortOrder{Column: library.SortColumnTitle})
	if column != library.SortColumnTitle || descending {
		t.Fatalf("new column = %q descending=%v, want ascending", column, descending)
	}
}

func TestDatePresetRanges(t *testing.T) {
	now := time.Date(2026, 12, 28, 15, 30, 0, 0, time.Local)
	today, tomorrow := dateStartOfDay(now), dateStartOfDay(now).AddDate(0, 0, 1)
	cases := []struct {
		preset   string
		from, to time.Time
	}{
		{datePresetToday, today, tomorrow},
		{datePresetLast7Days, today.AddDate(0, 0, -6), tomorrow},
		{datePresetLast30Days, today.AddDate(0, 0, -29), tomorrow},
		{
			datePresetThisYear,
			time.Date(2026, time.January, 1, 0, 0, 0, 0, time.Local),
			time.Date(2027, time.January, 1, 0, 0, 0, 0, time.Local),
		},
	}
	for _, testCase := range cases {
		from, to, ok := datePresetRange(testCase.preset, now)
		if !ok || !from.Equal(testCase.from) || !to.Equal(testCase.to) {
			t.Fatalf("%s = %v - %v, want %v - %v", testCase.preset, from, to, testCase.from, testCase.to)
		}
	}
}

func TestDateRangeLabel(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	to := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)
	if got := dateRangeLabel(from, to); got != "2026-12-01 至 2026-12-31" {
		t.Fatalf("range label = %q", got)
	}
	if got := dateRangeLabel(from, time.Time{}); got != "2026-12-01 起" {
		t.Fatalf("from-only label = %q", got)
	}
	if got := dateRangeLabel(time.Time{}, to); got != "截至 2026-12-31" {
		t.Fatalf("to-only label = %q", got)
	}
}

func TestDateDraftMatchesApplied(t *testing.T) {
	app := &App{
		dateFrom:      time.Date(2026, 12, 22, 0, 0, 0, 0, time.Local),
		dateTo:        time.Date(2026, 12, 29, 0, 0, 0, 0, time.Local),
		dateDraftFrom: time.Date(2026, 12, 22, 0, 0, 0, 0, time.Local),
		dateDraftTo:   time.Date(2026, 12, 28, 0, 0, 0, 0, time.Local),
	}
	if !app.dateDraftMatchesApplied() {
		t.Fatal("draft should match the applied range")
	}

	app.dateDraftFrom = app.dateDraftFrom.AddDate(0, 0, 1)
	if app.dateDraftMatchesApplied() {
		t.Fatal("modified draft should not match the applied range")
	}
}
