package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveOCRPreservesRecentLibraries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Casebook", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{
		"recent_libraries": ["/first", "/second"],
		"last_library": "/first"
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &Store{path: path}
	if err := store.SaveOCR(OCRModeAuto); err != nil {
		t.Fatal(err)
	}
	data := store.Load()
	if data.OCR.Mode != OCRModeAuto {
		t.Fatalf("OCR mode = %q, want %q", data.OCR.Mode, OCRModeAuto)
	}
	if len(data.RecentLibraries) != 2 || data.LastLibrary != "/first" {
		t.Fatalf("library history changed: %+v", data)
	}
	if err := store.SaveOCR("invalid"); err == nil {
		t.Fatal("invalid OCR mode was accepted")
	}
}
