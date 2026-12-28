package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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
	assertUnorganized := func(want int) {
		t.Helper()
		stats, err := lib.Stats()
		if err != nil {
			t.Fatal(err)
		}
		if stats.Unorganized != want {
			t.Fatalf("unorganized stats = %d, want %d", stats.Unorganized, want)
		}
		result, err := lib.Search(SearchFilter{Unorganized: true})
		if err != nil {
			t.Fatal(err)
		}
		if result.Total != want {
			t.Fatalf("unorganized search total = %d, want %d", result.Total, want)
		}
	}
	assertUnorganized(3)

	mailResult, err := lib.Search(SearchFilter{Query: "CASEBOOK_MAIL_TOKEN_2026"})
	if err != nil {
		t.Fatal(err)
	}
	if mailResult.Total != 2 {
		t.Fatalf("mail search total = %d, want 2", mailResult.Total)
	}
	for _, item := range mailResult.Items {
		if item.Body != "" || item.OCRText != "" || item.Attachments != "" {
			t.Fatalf("search result loaded document body: %+v", item)
		}
		if !strings.Contains(item.Snippet, "CASEBOOK_MAIL_TOKEN_2026") {
			t.Fatalf("search snippet = %q, want matching text", item.Snippet)
		}
	}
	firstFull, err := lib.GetItem(mailResult.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(firstFull.Body, "CASEBOOK_MAIL_TOKEN_2026") ||
		!strings.Contains(firstFull.Attachments, "private-attachment-body.txt") {
		t.Fatalf("detail item did not load full document: %+v", firstFull)
	}
	secondPage, err := lib.Search(SearchFilter{Query: "CASEBOOK_MAIL_TOKEN_2026", Limit: 1, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if secondPage.Total != 2 || len(secondPage.Items) != 1 ||
		secondPage.Items[0].ID == mailResult.Items[0].ID {
		t.Fatalf("offset search = %+v", secondPage)
	}
	ocrResult, err := lib.Search(SearchFilter{Query: "CASEBOOK OCR"})
	if err != nil {
		t.Fatal(err)
	}
	if ocrResult.Total != 1 || ocrResult.Items[0].Kind != KindImage {
		t.Fatalf("OCR search = %+v", ocrResult)
	}
	if ocrResult.Items[0].Body != "" || ocrResult.Items[0].OCRText != "" ||
		!strings.Contains(ocrResult.Items[0].Snippet, "CASEBOOK OCR") {
		t.Fatalf("OCR summary = %+v", ocrResult.Items[0])
	}
	mailDay := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	dateResult, err := lib.Search(SearchFilter{
		Query:    "CASEBOOK_MAIL_TOKEN_2026",
		DateFrom: mailDay,
		DateTo:   mailDay.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if dateResult.Total != 2 {
		t.Fatalf("mail date range total = %d, want 2", dateResult.Total)
	}
	outsideDate, err := lib.Search(SearchFilter{
		Query:    "CASEBOOK_MAIL_TOKEN_2026",
		DateFrom: mailDay.Add(24 * time.Hour),
		DateTo:   mailDay.Add(48 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if outsideDate.Total != 0 {
		t.Fatalf("outside date range total = %d, want 0", outsideDate.Total)
	}
	titleAscending, err := lib.Search(SearchFilter{
		Query: "CASEBOOK", SortColumn: SortColumnTitle, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if titleAscending.Total != 3 || len(titleAscending.Items) != 1 ||
		titleAscending.Items[0].Kind != KindImage {
		t.Fatalf("title ascending page = %+v", titleAscending)
	}
	titleDescending, err := lib.Search(SearchFilter{
		Query: "CASEBOOK", SortColumn: SortColumnTitle, SortDescending: true, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if titleDescending.Total != 3 || len(titleDescending.Items) != 1 ||
		titleDescending.Items[0].Kind != KindMSG {
		t.Fatalf("title descending page = %+v", titleDescending)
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
	assertUnorganized(2)
	if err := lib.RenameTag("项目:甲", "项目:归档"); err != nil {
		t.Fatal(err)
	}
	if err := lib.AddTags([]string{first.ID}, []string{"客户:乙"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.MergeTags("项目:归档", "客户:乙"); err != nil {
		t.Fatal(err)
	}
	checkFirst, _ = lib.GetItem(first.ID)
	if len(checkFirst.Tags) != 1 || checkFirst.Tags[0] != "客户:乙" {
		t.Fatalf("merged tags = %v", checkFirst.Tags)
	}
	if err := lib.MergeTags("客户:乙", "不存在的目标"); err == nil {
		t.Fatal("merge created a target tag instead of requiring an existing one")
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
	if err := lib.AddToNode([]string{second.ID}, rootOne); err != nil {
		t.Fatal(err)
	}
	assertUnorganized(1)
	if err := lib.AddToNode([]string{second.ID}, childOne); err != nil {
		t.Fatal(err)
	}
	nodes, err := lib.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	nodesByID := map[int64]VirtualNode{}
	for _, node := range nodes {
		nodesByID[node.ID] = node
	}
	if got := nodesByID[rootOne]; got.DirectCount != 1 || got.SubtreeCount != 2 {
		t.Fatalf("root node counts = %+v, want direct 1 and subtree 2", got)
	}
	if got := nodesByID[childOne]; got.DirectCount != 2 || got.SubtreeCount != 2 {
		t.Fatalf("child node counts = %+v, want direct 2 and subtree 2", got)
	}
	if got := nodesByID[rootTwo]; got.DirectCount != 1 || got.SubtreeCount != 1 {
		t.Fatalf("second tree counts = %+v, want direct 1 and subtree 1", got)
	}
	checkFirst, _ = lib.GetItem(first.ID)
	if len(checkFirst.Locations) != 2 ||
		checkFirst.Locations[0].NodeID == 0 || checkFirst.Locations[0].Path == "" {
		t.Fatalf("typed locations = %+v", checkFirst.Locations)
	}
	impact, err := lib.NodeDeletionImpact(childOne)
	if err != nil {
		t.Fatal(err)
	}
	if impact.NodeCount != 1 || impact.LinkCount != 2 || impact.ItemCount != 2 || impact.RetainedItemCount != 2 {
		t.Fatalf("child deletion impact = %+v", impact)
	}
	treeResult, err := lib.Search(SearchFilter{NodeID: rootOne})
	if err != nil {
		t.Fatal(err)
	}
	if treeResult.Total != 2 {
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

func TestVirtualNodeSiblingNamesStayUnique(t *testing.T) {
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

	projects, err := lib.CreateNode(0, "项目")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateNode(0, " 项目 "); err == nil {
		t.Fatal("duplicate root name was accepted after normalization")
	}
	archive, err := lib.CreateNode(0, "年度归档")
	if err != nil {
		t.Fatal(err)
	}
	child, err := lib.CreateNode(projects, "甲项目")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateNode(projects, "甲项目"); err == nil {
		t.Fatal("duplicate child name was accepted under the same parent")
	}
	otherChild, err := lib.CreateNode(archive, "甲项目")
	if err != nil {
		t.Fatalf("same name under a different parent was rejected: %v", err)
	}
	if _, err := lib.CreateNode(projects, "Contracts"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateNode(projects, " contracts "); err == nil {
		t.Fatal("case-insensitive duplicate sibling was accepted")
	}
	if err := lib.RenameNode(otherChild, "甲项目"); err != nil {
		t.Fatalf("renaming a node to its current name failed: %v", err)
	}
	if err := lib.RenameNode(otherChild, "甲项目"); err != nil {
		t.Fatalf("unchanged node name should be allowed: %v", err)
	}
	if _, err := lib.CreateNode(archive, "乙项目"); err != nil {
		t.Fatal(err)
	}
	if err := lib.RenameNode(otherChild, " 乙项目 "); err == nil {
		t.Fatal("rename to an existing sibling name was accepted")
	}
	if err := lib.RenameNode(child, "甲项目"); err != nil {
		t.Fatalf("renaming to the same unchanged name failed: %v", err)
	}
	if err := lib.RenameNode(archive, "项目"); err == nil {
		t.Fatal("rename to an existing root sibling name was accepted")
	}
}

func TestLibraryChangeCallback(t *testing.T) {
	root := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var changes atomic.Int64
	lib, err := initWithChange(root, executable, "test", func() {
		changes.Add(1)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	lib.SetPaused(true)
	if changes.Load() == 0 {
		t.Fatal("pausing the library did not notify listeners")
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
