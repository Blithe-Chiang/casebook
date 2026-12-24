package ocr

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"casebook/internal/testfixture"
)

func TestSystemOCRSmoke(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("system OCR is only supported on macOS and Windows")
	}
	path := filepath.Join(t.TempDir(), "screenshot.png")
	if err := testfixture.WritePNG(path); err != nil {
		t.Fatal(err)
	}
	text, err := Recognize(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToUpper(text), "CASEBOOK") {
		t.Fatalf("OCR text %q does not contain CASEBOOK", text)
	}
}
