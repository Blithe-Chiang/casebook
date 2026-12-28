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

func TestSaveOCRSettingsPersistsAndClearsWeChatPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Casebook", "settings.json")
	store := &Store{path: path}
	wechatShortcut := `C:\Users\demo\Desktop\微信.lnk`
	if err := store.SaveOCRSettings(OCRModeAuto, wechatShortcut); err != nil {
		t.Fatal(err)
	}
	data := store.Load()
	if data.OCR.Mode != OCRModeAuto || data.OCR.WeChatPath != wechatShortcut {
		t.Fatalf("OCR settings = %+v", data.OCR)
	}
	if err := store.SaveOCR(OCRModeAuto); err != nil {
		t.Fatal(err)
	}
	if got := store.Load().OCR.WeChatPath; got != wechatShortcut {
		t.Fatalf("SaveOCR cleared WeChat path: %q", got)
	}
	if err := store.SaveOCRSettings(OCRModeAuto, ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Load().OCR.WeChatPath; got != "" {
		t.Fatalf("WeChat path = %q, want empty", got)
	}
}

func TestNormalizeOCRModeRejectsRemovedWeChatMode(t *testing.T) {
	if _, err := NormalizeOCRMode("wechat"); err == nil {
		t.Fatal("removed wechat mode was accepted")
	}
}
