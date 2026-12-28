package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"casebook/internal/testfixture"
)

func TestSearchCandidateSorting(t *testing.T) {
	older := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	newer := older.Add(24 * time.Hour)
	base := func() []searchCandidate {
		return []searchCandidate{
			{
				id: "image", relPath: "screens/contract.png", kind: KindImage,
				status: StatusReady, modTime: newer,
			},
			{
				id: "mail", relPath: "mail/project.msg", kind: KindMSG,
				status: StatusReady, title: "Project Alpha", sender: "Alice",
				mailDate: older,
			},
			{
				id: "failed", relPath: "mail/failed.msg", kind: KindMSG,
				status: StatusFailed, title: "alpha follow-up", sender: "Bob",
				mailDate: newer,
			},
		}
	}

	candidates := base()
	sortSearchCandidates(candidates, SortColumnTitle, false)
	if candidates[0].id != "failed" || candidates[1].id != "image" || candidates[2].id != "mail" {
		t.Fatalf("title ascending = %s, %s, %s", candidates[0].id, candidates[1].id, candidates[2].id)
	}

	candidates = base()
	sortSearchCandidates(candidates, SortColumnTitle, true)
	if candidates[0].id != "mail" || candidates[1].id != "image" || candidates[2].id != "failed" {
		t.Fatalf("title descending = %s, %s, %s", candidates[0].id, candidates[1].id, candidates[2].id)
	}

	candidates = base()
	sortSearchCandidates(candidates, SortColumnType, false)
	if candidates[0].id != "mail" || candidates[1].id != "failed" || candidates[2].id != "image" {
		t.Fatalf("type ascending = %s, %s, %s", candidates[0].id, candidates[1].id, candidates[2].id)
	}

	candidates = base()
	sortSearchCandidates(candidates, SortColumnDate, false)
	if candidates[0].id != "mail" || candidates[1].id != "image" || candidates[2].id != "failed" {
		t.Fatalf("date ascending = %s, %s, %s", candidates[0].id, candidates[1].id, candidates[2].id)
	}

	candidates = base()
	sortSearchCandidates(candidates, SortColumnDate, true)
	if candidates[0].id != "image" || candidates[1].id != "failed" || candidates[2].id != "mail" {
		t.Fatalf("date descending = %s, %s, %s", candidates[0].id, candidates[1].id, candidates[2].id)
	}
}

func TestSearchCandidateStatusAndMissingDateOrdering(t *testing.T) {
	candidates := []searchCandidate{
		{id: "ready", status: StatusReady, modTime: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)},
		{id: "queued", status: StatusQueued, modTime: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)},
		{id: "failed", status: StatusFailed, modTime: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)},
		{id: "undated", status: StatusReady},
	}

	sortSearchCandidates(candidates, SortColumnStatus, false)
	if candidates[0].id != "failed" || candidates[1].id != "queued" || candidates[2].id != "ready" {
		t.Fatalf("status ascending = %s, %s, %s, %s",
			candidates[0].id, candidates[1].id, candidates[2].id, candidates[3].id)
	}

	sortSearchCandidates(candidates, SortColumnDate, false)
	if candidates[len(candidates)-1].id != "undated" {
		t.Fatalf("undated item was not last ascending: %+v", candidates)
	}
	sortSearchCandidates(candidates, SortColumnDate, true)
	if candidates[len(candidates)-1].id != "undated" {
		t.Fatalf("undated item was not last descending: %+v", candidates)
	}
}

func TestSearchRanksFieldRelevanceUnlessUserSorts(t *testing.T) {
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

	if err := testfixture.WriteMSGWith(
		filepath.Join(root, "a-body.msg"),
		"Alpha unrelated project meeting",
		"This body contains needle and contract details.",
	); err != nil {
		t.Fatal(err)
	}
	if err := testfixture.WriteMSGWith(
		filepath.Join(root, "z-title.msg"),
		"Needle contract",
		"Plain body without query terms.",
	); err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 20*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 2 && stats.Ready == 2
	})

	result, err := lib.Search(SearchFilter{Query: "needle contract"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Items) != 2 {
		t.Fatalf("relevance result = %+v", result)
	}
	if result.Items[0].Title != "Needle contract" {
		t.Fatalf("top relevance title = %q, want title-field match first", result.Items[0].Title)
	}
	if !strings.Contains(strings.ToLower(result.Items[0].Snippet), "needle") {
		t.Fatalf("title match snippet = %q", result.Items[0].Snippet)
	}
	bodySnippet := strings.ToLower(result.Items[1].Snippet)
	if !strings.Contains(bodySnippet, "needle") && !strings.Contains(bodySnippet, "contract") {
		t.Fatalf("multi-term body snippet = %q", result.Items[1].Snippet)
	}

	explicit, err := lib.Search(SearchFilter{
		Query: "needle contract", SortColumn: SortColumnTitle, SortDescending: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if explicit.Items[0].Title != "Alpha unrelated project meeting" {
		t.Fatalf("explicit title sort was overridden by relevance: %q", explicit.Items[0].Title)
	}
}
