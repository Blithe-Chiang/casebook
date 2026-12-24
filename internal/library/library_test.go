package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"casebook/internal/testfixture"
	"casebook/internal/worker"
)

func TestMain(m *testing.M) {
	if len(os.Args) >= 3 && os.Args[1] == worker.CommandName {
		os.Exit(worker.Run(os.Args[2]))
	}
	os.Exit(m.Run())
}

func TestLibraryLifecycle(t *testing.T) {
	root := t.TempDir()
	firstMSG := filepath.Join(root, "messages", "first.msg")
	secondMSG := filepath.Join(root, "messages", "duplicate.msg")
	screenshot := filepath.Join(root, "screenshots", "contract.png")
	if err := testfixture.WriteMSG(firstMSG); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(firstMSG)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(secondMSG), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondMSG, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := testfixture.WritePNG(screenshot); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ignored.txt"), []byte("ignore me"), 0o600); err != nil {
		t.Fatal(err)
	}
	beforeFirst := fileHash(t, firstMSG)
	beforeSecond := fileHash(t, secondMSG)
	beforeImage := fileHash(t, screenshot)

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			lib.Close()
		}
	}()

	waitFor(t, 30*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 3 && stats.Ready == 3
	})
	if fileHash(t, firstMSG) != beforeFirst || fileHash(t, secondMSG) != beforeSecond || fileHash(t, screenshot) != beforeImage {
		t.Fatal("initialization or processing modified an original file")
	}

	mailResult, err := lib.Search(SearchFilter{Query: "CASEBOOK_MAIL_TOKEN_2026"})
	if err != nil {
		t.Fatal(err)
	}
	if mailResult.Total != 2 {
		t.Fatalf("mail search total = %d, want 2", mailResult.Total)
	}
	ocrResult, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil {
		t.Fatal(err)
	}
	if ocrResult.Total != 1 || ocrResult.Items[0].Kind != KindImage {
		t.Fatalf("OCR search = %+v", ocrResult)
	}
	attachmentResult, err := lib.Search(SearchFilter{Query: "ATTACHMENT_ONLY_SECRET"})
	if err != nil {
		t.Fatal(err)
	}
	if attachmentResult.Total != 0 {
		t.Fatal("attachment internal body was indexed")
	}

	first := mailResult.Items[0]
	second := mailResult.Items[1]
	if err := lib.AddTags([]string{first.ID, second.ID}, []string{"项目:甲", "项目:甲"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.RemoveTag([]string{second.ID}, "项目:甲"); err != nil {
		t.Fatal(err)
	}
	checkFirst, _ := lib.GetItem(first.ID)
	checkSecond, _ := lib.GetItem(second.ID)
	if len(checkFirst.Tags) != 1 || len(checkSecond.Tags) != 0 {
		t.Fatalf("independent tags = %v / %v", checkFirst.Tags, checkSecond.Tags)
	}
	if err := lib.RenameTag("项目:甲", "项目:归档"); err != nil {
		t.Fatal(err)
	}
	if err := lib.MergeTags("项目:归档", "客户:乙"); err != nil {
		t.Fatal(err)
	}
	checkFirst, _ = lib.GetItem(first.ID)
	if len(checkFirst.Tags) != 1 || checkFirst.Tags[0] != "客户:乙" {
		t.Fatalf("merged tags = %v", checkFirst.Tags)
	}

	rootOne, err := lib.CreateNode(0, "项目")
	if err != nil {
		t.Fatal(err)
	}
	childOne, err := lib.CreateNode(rootOne, "甲项目")
	if err != nil {
		t.Fatal(err)
	}
	rootTwo, err := lib.CreateNode(0, "年度归档")
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.AddToNode([]string{first.ID}, childOne); err != nil {
		t.Fatal(err)
	}
	if err := lib.AddToNode([]string{first.ID}, childOne); err != nil {
		t.Fatal(err)
	}
	if err := lib.AddToNode([]string{first.ID}, rootTwo); err != nil {
		t.Fatal(err)
	}
	treeResult, err := lib.Search(SearchFilter{NodeID: rootOne})
	if err != nil {
		t.Fatal(err)
	}
	if treeResult.Total != 1 {
		t.Fatalf("subtree result total = %d", treeResult.Total)
	}
	if err := lib.DeleteNode(childOne); err != nil {
		t.Fatal(err)
	}
	checkFirst, _ = lib.GetItem(first.ID)
	if len(checkFirst.Tags) != 1 || len(checkFirst.Locations) != 1 {
		t.Fatalf("classification survived node deletion incorrectly: %+v", checkFirst)
	}

	incremental := filepath.Join(root, "messages", "incremental.msg")
	if err := testfixture.WriteMSG(incremental); err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 30*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 4 && stats.Ready == 4
	})

	firstPath := filepath.Join(root, filepath.FromSlash(first.RelPath))
	if err := os.Remove(firstPath); err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	missing := true
	missingResult, err := lib.Search(SearchFilter{Missing: &missing})
	if err != nil {
		t.Fatal(err)
	}
	if missingResult.Total != 1 || len(missingResult.Items[0].Tags) != 1 {
		t.Fatalf("missing item lost classification: %+v", missingResult)
	}

	corrupt := filepath.Join(root, "messages", "corrupt.msg")
	if err := os.WriteFile(corrupt, []byte("this is not an outlook message"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 30*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Failed == 1
	})

	lib.Close()
	closed = true
	reopened, err := Open(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	waitFor(t, 5*time.Second, func() bool {
		stats, _ := reopened.Stats()
		return stats.Total == 5 && stats.Failed == 1
	})
	reloaded, err := reopened.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Total != 1 {
		t.Fatalf("OCR index after reopen = %d", reloaded.Total)
	}
}

func TestMoveAndContentChangeKeepIdentity(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "old.msg")
	if err := testfixture.WriteMSGWith(original, "Move identity", "TOKEN_BEFORE_MOVE"); err != nil {
		t.Fatal(err)
	}
	executable, _ := os.Executable()
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 20*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 1 && stats.Ready == 1
	})
	result, _ := lib.Search(SearchFilter{Query: "TOKEN_BEFORE_MOVE"})
	if result.Total != 1 {
		t.Fatalf("initial search total = %d", result.Total)
	}
	itemID := result.Items[0].ID
	if err := lib.AddTags([]string{itemID}, []string{"保留标签"}); err != nil {
		t.Fatal(err)
	}
	lib.Close()

	moved := filepath.Join(root, "moved.msg")
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	lib, err = Open(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		item, err := lib.GetItem(itemID)
		return err == nil && !item.Missing && item.Status == StatusReady && item.RelPath == "moved.msg"
	})
	movedItem, _ := lib.GetItem(itemID)
	if len(movedItem.Tags) != 1 || movedItem.Tags[0] != "保留标签" {
		t.Fatalf("tags after move = %v", movedItem.Tags)
	}
	lib.Close()

	if err := testfixture.WriteMSGWith(moved, "Changed current content", "TOKEN_AFTER_CHANGE"); err != nil {
		t.Fatal(err)
	}
	lib, err = Open(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	waitFor(t, 20*time.Second, func() bool {
		item, err := lib.GetItem(itemID)
		if err != nil || item.Status != StatusReady {
			return false
		}
		result, _ := lib.Search(SearchFilter{Query: "TOKEN_AFTER_CHANGE"})
		return result.Total == 1
	})
	changedItem, _ := lib.GetItem(itemID)
	if len(changedItem.Tags) != 1 || changedItem.Tags[0] != "保留标签" {
		t.Fatalf("tags after content change = %v", changedItem.Tags)
	}
	oldResult, _ := lib.Search(SearchFilter{Query: "TOKEN_BEFORE_MOVE"})
	if oldResult.Total != 0 {
		t.Fatal("old content remained searchable")
	}
}

func TestLockAndUnknownFormat(t *testing.T) {
	root := t.TempDir()
	executable, _ := os.Executable()
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, executable, "test"); err == nil {
		t.Fatal("second writable instance was allowed")
	}
	lib.Close()
	reopened, err := Open(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	reopened.Close()

	manifestPath := filepath.Join(root, ".casebook", "library.json")
	var manifest Manifest
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonUnmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.FormatVersion = FormatVersion + 10
	data, _ = jsonMarshal(manifest)
	if err := os.WriteFile(manifestPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, executable, "test"); err == nil {
		t.Fatal("newer library format was opened")
	}
	after, _ := os.ReadFile(manifestPath)
	if !jsonEqual(after, data) {
		t.Fatal("newer library manifest was modified")
	}
}

func TestDerivedIndexCanBeRebuilt(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "rebuild.msg")
	if err := testfixture.WriteMSGWith(path, "Rebuild index", "REBUILD_TOKEN_2026"); err != nil {
		t.Fatal(err)
	}
	executable, _ := os.Executable()
	lib, err := Init(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 20*time.Second, func() bool {
		result, _ := lib.Search(SearchFilter{Query: "REBUILD_TOKEN_2026"})
		return result.Total == 1
	})
	first, _ := lib.Search(SearchFilter{Query: "REBUILD_TOKEN_2026"})
	itemID := first.Items[0].ID
	if err := lib.AddTags([]string{itemID}, []string{"不能丢失"}); err != nil {
		t.Fatal(err)
	}
	lib.Close()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(filepath.Join(root, ".casebook", "derived", "search.db"+suffix))
	}
	lib, err = Open(root, executable, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	waitFor(t, 20*time.Second, func() bool {
		result, _ := lib.Search(SearchFilter{Query: "REBUILD_TOKEN_2026"})
		return result.Total == 1
	})
	item, _ := lib.GetItem(itemID)
	if len(item.Tags) != 1 || item.Tags[0] != "不能丢失" {
		t.Fatalf("tags after derived rebuild = %v", item.Tags)
	}
}

func jsonUnmarshal(data []byte, value any) error {
	return json.Unmarshal(data, value)
}

func jsonMarshal(value any) ([]byte, error) {
	return json.MarshalIndent(value, "", "  ")
}

func jsonEqual(left, right []byte) bool {
	return bytes.Equal(left, right)
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}
