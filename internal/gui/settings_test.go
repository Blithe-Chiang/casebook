package gui

import (
	"testing"

	"casebook/internal/ocr"
)

func TestCustomWeChatLocationUsesModelParent(t *testing.T) {
	status := ocr.WeChatStatus{
		OCRPath:    `C:\Apps\wco_data\WeChatOCR.exe`,
		ModelDir:   `C:\Apps\wco_data\Model`,
		RuntimeDir: `C:\Program Files (x86)\Tencent\WeChat\[3.9.11.25]`,
	}
	if got := customWeChatLocation(status); got != `C:\Apps\wco_data` {
		t.Fatalf("location = %q", got)
	}
	if !sameDisplayPath(status.ModelDir, `C:\Apps\wco_data\Model`) {
		t.Fatalf("model path should match")
	}
	if !sameDisplayPath(`C:\APPS\WCO_DATA\`, `C:\Apps\wco_data`) {
		t.Fatalf("path comparison should ignore case and trailing separator")
	}
}
