package gui

import (
	"testing"

	"casebook/internal/library"
)

func TestBatchModeLifecycle(t *testing.T) {
	app := &App{view: int(viewQueue)}
	app.enterBatchMode()
	if app.batchMode {
		t.Fatal("batch mode entered outside the library view")
	}

	app.view = int(viewSearch)
	app.bulkSelection.Add("stale")
	app.enterBatchMode()
	if !app.batchMode {
		t.Fatal("batch mode did not start")
	}
	if app.bulkSelection.Len() != 0 {
		t.Fatalf("entering batch mode kept %d selections", app.bulkSelection.Len())
	}

	app.bulkSelection.Add("selected")
	app.exitBatchMode()
	if app.batchMode {
		t.Fatal("batch mode did not stop")
	}
	if app.bulkSelection.Len() != 0 {
		t.Fatalf("leaving batch mode kept %d selections", app.bulkSelection.Len())
	}
}

func TestOpenSelectedFromListOnlyInLibraryMode(t *testing.T) {
	app := &App{
		results:     []library.Item{{ID: "missing", Missing: true}},
		resultIndex: 0,
		batchMode:   true,
	}
	app.openSelectedFromList()
	if app.toastTitle != "" {
		t.Fatalf("batch mode opened an item: %q", app.toastTitle)
	}

	app.batchMode = false
	app.openSelectedFromList()
	if app.toastTitle != "原文件已缺失，无法打开" {
		t.Fatalf("missing item feedback = %q", app.toastTitle)
	}

	app.toastTitle = ""
	app.resultIndex = -1
	app.openSelectedFromList()
	if app.toastTitle != "" {
		t.Fatalf("invalid row opened an item: %q", app.toastTitle)
	}
}
