package ocr

import (
	"strings"
	"testing"
)

func TestParseWeChatJSON(t *testing.T) {
	text, err := parseWeChatJSON([]byte(`{
		"errcode": 0,
		"ocr_response": [
			{"text": "第一行"},
			{"text": "  "},
			{"text": "CASEBOOK OCR"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if text != "第一行\nCASEBOOK OCR" {
		t.Fatalf("parsed text = %q", text)
	}
}

func TestParseWeChatJSONRejectsError(t *testing.T) {
	_, err := parseWeChatJSON([]byte(`{"errcode": 17, "ocr_response": []}`))
	if err == nil || !strings.Contains(err.Error(), "17") {
		t.Fatalf("error = %v, want error code", err)
	}
}

func TestWeChatSignatureTracksDetectedVersion(t *testing.T) {
	first := wechatSignature(wechatInstall{
		Family:         wechatFamilyWeixin4,
		RuntimeVersion: "4.0.2.13",
		PluginVersion:  "8011",
	})
	same := wechatSignature(wechatInstall{
		Family:         wechatFamilyWeixin4,
		RuntimeVersion: "4.0.2.13",
		PluginVersion:  "8011",
	})
	updated := wechatSignature(wechatInstall{
		Family:         wechatFamilyWeixin4,
		RuntimeVersion: "4.0.2.13",
		PluginVersion:  "8012",
	})
	if first != same {
		t.Fatal("identical OCR installations produced different signatures")
	}
	if first == updated {
		t.Fatal("updated OCR plugin version did not change the signature")
	}
}
