package worker

import (
	"path/filepath"
	"strings"
	"testing"

	"casebook/internal/testfixture"
)

func TestProcessMSG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.msg")
	if err := testfixture.WriteMSG(path); err != nil {
		t.Fatal(err)
	}
	result := processMSG(path)
	if !result.OK {
		t.Fatalf("processMSG failed: %s %s", result.ErrorCode, result.ErrorDetail)
	}
	if result.Title != "Project Alpha contract review" {
		t.Fatalf("title = %q", result.Title)
	}
	if !strings.Contains(result.Sender, "alice@example.test") {
		t.Fatalf("sender = %q", result.Sender)
	}
	if !strings.Contains(result.Recipients, "bob@example.test") {
		t.Fatalf("recipients = %q", result.Recipients)
	}
	if !strings.Contains(result.Body, "CASEBOOK_MAIL_TOKEN_2026") {
		t.Fatalf("body = %q", result.Body)
	}
	if !strings.Contains(result.Attachments, "private-attachment-body.txt") {
		t.Fatalf("attachments = %q", result.Attachments)
	}
	if strings.Contains(result.Body, "ATTACHMENT_ONLY_SECRET") {
		t.Fatal("attachment content must not be indexed as body")
	}
}
