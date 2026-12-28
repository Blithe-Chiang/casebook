package gui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"casebook/internal/library"
)

func TestSearchMatchRangesMergeTermsCaseInsensitively(t *testing.T) {
	text := "Needle contract and needle"
	ranges := searchMatchRanges(text, "needle contract")
	if len(ranges) != 3 {
		t.Fatalf("ranges = %+v, want three word highlights", ranges)
	}
	if got := text[ranges[0][0]:ranges[0][1]]; got != "Needle" {
		t.Fatalf("first highlight = %q", got)
	}
	if got := text[ranges[1][0]:ranges[1][1]]; got != "contract" {
		t.Fatalf("second highlight = %q", got)
	}
	if got := text[ranges[2][0]:ranges[2][1]]; got != "needle" {
		t.Fatalf("third highlight = %q", got)
	}
	if got := searchMatchRanges(text, "  "); len(got) != 0 {
		t.Fatalf("blank query highlighted %+v", got)
	}
}

func TestBulkSelectionPersistsOutsideVisibleResults(t *testing.T) {
	first := library.Item{ID: "first", Title: "First"}
	second := library.Item{ID: "second", Title: "Second"}
	third := library.Item{ID: "third", Title: "Third"}
	app := &App{results: []library.Item{first}}
	app.selectBulkItem(first)

	app.results = []library.Item{second, third}
	if got := app.selectionOutsideVisible(); got != 1 {
		t.Fatalf("outside visible selections = %d, want 1", got)
	}
	selected := app.selectedBulkItems()
	if len(selected) != 1 || selected[0].ID != first.ID {
		t.Fatalf("cached selection = %+v", selected)
	}
	if app.allVisibleSelected() {
		t.Fatal("current results reported fully selected")
	}

	app.toggleAllVisibleSelection()
	if app.bulkSelection.Len() != 3 || !app.allVisibleSelected() {
		t.Fatalf("select all state = %d selected, allVisible=%t",
			app.bulkSelection.Len(), app.allVisibleSelected())
	}
	app.toggleAllVisibleSelection()
	if app.bulkSelection.Len() != 1 || !app.bulkSelection.Has(first.ID) {
		t.Fatalf("cancel all current results removed off-filter selection: %v", app.selectedIDs())
	}
	app.clearBulkSelection()
	if app.bulkSelection.Len() != 0 || len(app.bulkItems) != 0 {
		t.Fatalf("selection did not clear: %d selections, %d cached", app.bulkSelection.Len(), len(app.bulkItems))
	}
}

func TestNodePlacementUsesCachedOffFilterSelection(t *testing.T) {
	app := &App{}
	app.selectBulkItem(library.Item{
		ID: "outside", Locations: []library.VirtualLocation{{NodeID: 11, Path: "项目 / 甲"}},
	})
	selected, total := app.nodePlacement(11)
	if selected != 1 || total != 1 {
		t.Fatalf("cached node placement = %d/%d, want 1/1", selected, total)
	}
}

func TestMergeTagTargetsExcludeSourceAndCountRelations(t *testing.T) {
	tags := []library.Tag{
		{Name: "项目:甲", Count: 4},
		{Name: "客户:乙", Count: 2},
	}
	targets := mergeTagTargets(tags, "项目:甲")
	if len(targets) != 1 || targets[0].Name != "客户:乙" {
		t.Fatalf("merge targets = %+v", targets)
	}
	if !hasMergeTagTarget(targets, "客户:乙") || hasMergeTagTarget(targets, "新标签") {
		t.Fatal("existing target lookup mismatch")
	}
	if got := tagAssociationCount(tags, "项目:甲"); got != 4 {
		t.Fatalf("source association count = %d", got)
	}
}

func TestPreviewFailureState(t *testing.T) {
	app := &App{selectedID: "image", previewState: previewLoading}
	app.setPreviewFailure("other", "ignored")
	if app.previewState != previewLoading {
		t.Fatal("failure updated a preview for another item")
	}
	app.setPreviewFailure("image", "图片超过 24 MB，暂不生成缩略预览")
	if app.previewState != previewFailed || !strings.Contains(app.previewError, "24 MB") {
		t.Fatalf("preview failure = %v / %q", app.previewState, app.previewError)
	}
}

func TestScanHealthPresentation(t *testing.T) {
	now := time.Date(2026, 12, 28, 14, 30, 0, 0, time.Local)
	p := colors(false)
	label, _, _ := scanHealthPresentation(library.ScanHealth{}, true, p, now)
	if label != "正在扫描" {
		t.Fatalf("scanning label = %q", label)
	}
	label, _, tip := scanHealthPresentation(library.ScanHealth{LastError: "permission denied"}, false, p, now)
	if label != "扫描异常" || !strings.Contains(tip, "permission denied") {
		t.Fatalf("failed scan presentation = %q / %q", label, tip)
	}
	label, _, _ = scanHealthPresentation(library.ScanHealth{WatcherError: errors.New("overflow").Error()}, false, p, now)
	if label != "监听异常" {
		t.Fatalf("watcher failure label = %q", label)
	}
	label, _, _ = scanHealthPresentation(library.ScanHealth{}, false, p, now)
	if label != "尚未完成扫描" {
		t.Fatalf("unscanned label = %q", label)
	}
	success := time.Date(2026, 12, 28, 14, 20, 0, 0, time.Local)
	label, _, _ = scanHealthPresentation(library.ScanHealth{LastSuccess: success}, false, p, now)
	if label != "上次扫描 14:20" {
		t.Fatalf("successful scan label = %q", label)
	}
}
