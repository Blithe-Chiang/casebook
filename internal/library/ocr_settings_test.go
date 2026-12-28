package library

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"casebook/internal/config"
	"casebook/internal/ocr"
	"casebook/internal/testfixture"
)

func TestOCRChoicesOnlyIncludeSystemAndAuto(t *testing.T) {
	choices := ocrChoices([]OCREngineStatus{
		{ID: ocr.EngineWindowsOCR, Name: "Windows 自带 OCR", Available: true},
		{ID: ocr.EngineWeChatOCR, Name: "微信 OCR", Available: false},
	})
	if len(choices) != 2 {
		t.Fatalf("choices = %+v", choices)
	}
	for _, choice := range choices {
		if choice.Mode == config.OCRModeSystem {
			continue
		}
		if choice.Mode != config.OCRModeAuto || !choice.Available {
			t.Fatalf("unexpected OCR choice: %+v", choice)
		}
		if !strings.Contains(choice.Description, "Windows 自带 OCR") {
			t.Fatalf("auto choice description = %q", choice.Description)
		}
	}
}

func TestOCRChoicesDescribeAvailableWeChatFallback(t *testing.T) {
	choices := ocrChoices([]OCREngineStatus{
		{ID: ocr.EngineWindowsOCR, Name: "Windows 自带 OCR", Available: true},
		{ID: ocr.EngineWeChatOCR, Name: "微信 OCR", Version: "自定义微信 OCR · wco_data", Available: true},
	})
	for _, choice := range choices {
		if choice.Mode != config.OCRModeAuto {
			continue
		}
		if !strings.Contains(choice.Description, "自定义微信 OCR · wco_data") ||
			!strings.Contains(choice.Description, "回退 Windows 自带 OCR") {
			t.Fatalf("auto choice description = %q", choice.Description)
		}
		return
	}
	t.Fatal("auto choice missing")
}

func TestReidentifyImageUsesCurrentEngineAndKeepsUserData(t *testing.T) {
	root := t.TempDir()
	screenshot := filepath.Join(root, "screenshots", "contract.png")
	if err := testfixture.WritePNG(screenshot); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	waitFor(t, 30*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 1 && stats.Ready == 1
	})
	result, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil || result.Total != 1 {
		t.Fatalf("initial OCR search = %+v, err = %v", result, err)
	}
	itemID := result.Items[0].ID
	item, err := lib.GetItem(itemID)
	if err != nil {
		t.Fatal(err)
	}
	system := ocr.SystemEngine()
	if item.OCREngine != system.ID || item.OCRSignature == "" {
		t.Fatalf("initial OCR metadata = %+v", item)
	}
	if err := lib.AddTags([]string{itemID}, []string{"保留标签"}); err != nil {
		t.Fatal(err)
	}
	nodeID, err := lib.CreateNode(0, "保留目录")
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.AddToNode([]string{itemID}, nodeID); err != nil {
		t.Fatal(err)
	}

	if _, err := lib.catalog.Exec(`
		UPDATE items SET ocr_engine = ?, ocr_engine_version = ?, ocr_signature = ?
		WHERE id = ?`, ocr.EngineWeChatOCR, "fixture", "fixture", itemID); err != nil {
		t.Fatal(err)
	}
	info, err := lib.OCRInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.ReidentifyCount != 1 || len(info.DifferentEngines) != 1 || info.DifferentEngines[0] != "微信 OCR" {
		t.Fatalf("OCR info before reidentify = %+v", info)
	}
	lib.SetPaused(true)
	impact, err := lib.ReidentifyImages()
	if err != nil {
		t.Fatal(err)
	}
	if impact.Count != 1 || impact.ToEngine != system.Name {
		t.Fatalf("reidentify impact = %+v", impact)
	}
	queued, err := lib.GetItem(itemID)
	if err != nil {
		t.Fatal(err)
	}
	if queued.Status != StatusReady || queued.RefreshStatus != StatusQueued {
		t.Fatalf("queued refresh state = status %q refresh %q", queued.Status, queued.RefreshStatus)
	}
	duringSearch, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil || duringSearch.Total != 1 {
		t.Fatalf("search while queued = %+v, err = %v", duringSearch, err)
	}
	statsDuring, err := lib.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if statsDuring.Ready != 1 || statsDuring.Queued != 1 {
		t.Fatalf("stats while queued = %+v", statsDuring)
	}
	lib.SetPaused(false)

	waitFor(t, 30*time.Second, func() bool {
		updated, err := lib.GetItem(itemID)
		return err == nil && updated.Status == StatusReady && updated.OCREngine == system.ID
	})
	updated, err := lib.GetItem(itemID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Tags) != 1 || updated.Tags[0] != "保留标签" {
		t.Fatalf("tags after reidentify = %v", updated.Tags)
	}
	if len(updated.Locations) != 1 || updated.Locations[0].NodeID != nodeID {
		t.Fatalf("locations after reidentify = %+v", updated.Locations)
	}
	if !strings.Contains(strings.ToUpper(updated.OCRText), "CASEBOOK") {
		t.Fatalf("OCR text after reidentify = %q", updated.OCRText)
	}
	reloaded, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil || reloaded.Total != 1 {
		t.Fatalf("search after reidentify = %+v, err = %v", reloaded, err)
	}

	if _, err := lib.catalog.Exec(`
		UPDATE items SET ocr_engine = ?, ocr_engine_version = ?, ocr_signature = ?
		WHERE id = ?`, ocr.EngineWeChatOCR, "fixture", "fixture", itemID); err != nil {
		t.Fatal(err)
	}
	if err := lib.ReidentifyImage(itemID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 30*time.Second, func() bool {
		updated, err := lib.GetItem(itemID)
		return err == nil && updated.Status == StatusReady && updated.OCREngine == system.ID
	})
}

func TestMigrateCatalogBackfillsExistingImageEngine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`
		CREATE TABLE items (
			id TEXT PRIMARY KEY,
			rel_path TEXT NOT NULL UNIQUE,
			kind TEXT NOT NULL,
			status TEXT NOT NULL,
			error_code TEXT NOT NULL DEFAULT '',
			error_detail TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			processed_hash TEXT NOT NULL DEFAULT '',
			size INTEGER NOT NULL DEFAULT 0,
			mtime_ns INTEGER NOT NULL DEFAULT 0,
			missing INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);
		CREATE TABLE tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			normalized TEXT NOT NULL UNIQUE,
			created_at INTEGER NOT NULL
		);
		CREATE TABLE item_tags (
			item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
			tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
			PRIMARY KEY (item_id, tag_id)
		);
		CREATE TABLE virtual_nodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			parent_id INTEGER NOT NULL DEFAULT 0,
			tree_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		);
		CREATE TABLE item_nodes (
			item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
			node_id INTEGER NOT NULL REFERENCES virtual_nodes(id) ON DELETE CASCADE,
			PRIMARY KEY (item_id, node_id)
		);
		INSERT INTO items (id, rel_path, kind, status, content_hash, processed_hash, created_at, updated_at)
		VALUES ('image', 'shot.png', 'image', 'ready', 'hash-image', 'hash-image', 1, 1),
		       ('mail', 'mail.msg', 'msg', 'ready', 'hash-mail', 'hash-mail', 1, 1);
	`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openDatabase(path, catalogSchema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrateCatalog(db); err != nil {
		t.Fatal(err)
	}
	system := ocr.SystemEngine()
	var imageEngine, imageSignature, mailEngine string
	if err := db.QueryRow(`SELECT ocr_engine, ocr_signature FROM items WHERE id = 'image'`).
		Scan(&imageEngine, &imageSignature); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT ocr_engine FROM items WHERE id = 'mail'`).Scan(&mailEngine); err != nil {
		t.Fatal(err)
	}
	if imageEngine != system.ID || imageSignature != system.Signature {
		t.Fatalf("image migration = engine %q signature %q", imageEngine, imageSignature)
	}
	if mailEngine != "" {
		t.Fatalf("mail OCR engine = %q, want empty", mailEngine)
	}
}

func TestFailedReidentifyKeepsReadyItemAndPreviousOCRText(t *testing.T) {
	root := t.TempDir()
	screenshot := filepath.Join(root, "screenshot.png")
	if err := testfixture.WritePNG(screenshot); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	waitFor(t, 30*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 1 && stats.Ready == 1
	})
	result, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil || result.Total != 1 {
		t.Fatalf("initial OCR search = %+v, err = %v", result, err)
	}
	item, err := lib.GetItem(result.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.catalog.Exec(`UPDATE items SET refresh_status = ? WHERE id = ?`, StatusProcessing, item.ID); err != nil {
		t.Fatal(err)
	}
	lib.markFailed(workItem{
		id:          item.ID,
		kind:        item.Kind,
		contentHash: item.ContentHash,
	}, true, "ocr-failed", "fixture failure")

	updated, err := lib.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusReady || updated.RefreshStatus != StatusFailed {
		t.Fatalf("item state = status %q refresh %q", updated.Status, updated.RefreshStatus)
	}
	if updated.OCRText == "" || updated.RefreshDetail != "fixture failure" {
		t.Fatalf("old OCR or refresh error missing: %+v", updated)
	}
	search, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil || search.Total != 1 {
		t.Fatalf("search after failed reidentify = %+v, err = %v", search, err)
	}
	stats, err := lib.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.RefreshFailed != 1 || stats.Queued != 0 {
		t.Fatalf("stats after failed reidentify = %+v", stats)
	}
}
