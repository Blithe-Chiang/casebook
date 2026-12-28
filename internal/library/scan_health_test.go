package library

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestScanHealthRecordsBackgroundScan(t *testing.T) {
	root := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	waitFor(t, 10*time.Second, func() bool {
		return !lib.ScanHealth().LastSuccess.IsZero()
	})
	before := lib.ScanHealth()
	if before.LastError != "" {
		t.Fatalf("initial scan health error = %q", before.LastError)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	after := lib.ScanHealth()
	if after.LastAttempt.Before(before.LastSuccess) || after.LastSuccess.Before(after.LastAttempt) {
		t.Fatalf("scan timestamps are not ordered: before=%+v after=%+v", before, after)
	}
	if after.LastError != "" {
		t.Fatalf("successful scan retained error %q", after.LastError)
	}
}

func TestScanHealthClearsPreviousErrorAfterSuccess(t *testing.T) {
	var lib Library
	first := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	lib.recordScan(first, errors.New("目录暂时无法访问"))
	health := lib.ScanHealth()
	if health.LastAttempt != first || !health.LastSuccess.IsZero() ||
		health.LastError != "目录暂时无法访问" {
		t.Fatalf("failed scan health = %+v", health)
	}

	second := first.Add(time.Minute)
	lib.recordScan(second, nil)
	health = lib.ScanHealth()
	if health.LastAttempt != second || health.LastSuccess != second || health.LastError != "" {
		t.Fatalf("recovered scan health = %+v", health)
	}
}
