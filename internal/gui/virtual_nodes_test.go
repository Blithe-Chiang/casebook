package gui

import (
	"testing"
	"time"

	"casebook/internal/library"
)

func TestNodePlacementUsesDirectLocations(t *testing.T) {
	app := &App{
		results: []library.Item{
			{ID: "first", Locations: []library.VirtualLocation{{NodeID: 11, Path: "截图 / 对话截图"}}},
			{ID: "second", Locations: []library.VirtualLocation{{NodeID: 20, Path: "合同"}}},
		},
	}
	app.bulkSelection.Add("first")
	app.bulkSelection.Add("second")

	selected, total := app.nodePlacement(11)
	if selected != 1 || total != 2 {
		t.Fatalf("child placement = %d/%d, want 1/2", selected, total)
	}
	selected, total = app.nodePlacement(10)
	if selected != 0 || total != 2 {
		t.Fatalf("parent placement = %d/%d, want 0/2 because the item is only in its child", selected, total)
	}
}

func TestNodeSubtreeLookup(t *testing.T) {
	app := &App{nodes: []library.VirtualNode{
		{ID: 10, ParentID: 0},
		{ID: 11, ParentID: 10},
		{ID: 20, ParentID: 0},
	}}

	if !app.nodeInSubtree(11, 10) {
		t.Fatal("child should be in parent subtree")
	}
	if app.nodeInSubtree(20, 10) {
		t.Fatal("unrelated node should not be in parent subtree")
	}
	if !hasVirtualNode(app.nodes, 11) || hasVirtualNode(app.nodes, 99) {
		t.Fatal("node lookup mismatch")
	}
}

func TestLocationNodeSearchKeepsAncestors(t *testing.T) {
	nodes := []library.VirtualNode{
		{ID: 10, ParentID: 0, Name: "客户资料"},
		{ID: 11, ParentID: 10, Name: "年度合同"},
		{ID: 20, ParentID: 0, Name: "截图"},
	}
	filtered := filterLocationNodes(nodes, "年度 合同")
	if len(filtered) != 2 || filtered[0].ID != 10 || filtered[1].ID != 11 {
		t.Fatalf("filtered nodes = %+v, want matching node and its ancestor", filtered)
	}
	if got := filterLocationNodes(nodes, ""); len(got) != len(nodes) {
		t.Fatalf("empty search returned %d nodes, want %d", len(got), len(nodes))
	}
	if got := filterLocationNodes(nodes, "不存在"); len(got) != 0 {
		t.Fatalf("unmatched search returned %+v", got)
	}
}

func TestSearchEmptyStatesFollowContext(t *testing.T) {
	missing := true
	cases := []struct {
		app   *App
		title string
	}{
		{app: &App{unorganized: true}, title: "所有可用资料都已整理"},
		{app: &App{nodeFilter: 11}, title: "这个虚拟目录还没有资料"},
		{app: &App{missing: &missing}, title: "没有缺失文件"},
		{app: &App{status: library.StatusFailed}, title: "没有处理失败的资料"},
		{app: &App{tagFilter: "项目:甲"}, title: "这个标签下没有资料"},
		{app: &App{kind: library.KindImage}, title: "这个类型下没有资料"},
		{app: &App{query: "合同"}, title: "没有找到匹配的资料"},
		{app: &App{}, title: "资料库中还没有资料"},
	}
	for _, testCase := range cases {
		state := testCase.app.emptySearchState()
		if state.icon == nil || state.title != testCase.title || state.description == "" {
			t.Fatalf("empty state = %+v, want title %q", state, testCase.title)
		}
	}
}

func TestQueuePauseCopyAndStatus(t *testing.T) {
	title, description := queueEmptyCopy(true)
	if title != "自动处理已暂停" || description == "" {
		t.Fatalf("paused empty copy = %q / %q", title, description)
	}
	if got := backgroundStatus(library.Stats{Queued: 2}, false); got != "后台处理 0 · 等待 2" {
		t.Fatalf("active status = %q", got)
	}
	if got := backgroundStatus(library.Stats{Queued: 2}, true); got != "自动处理已暂停" {
		t.Fatalf("paused status = %q", got)
	}
	if got := backgroundStatus(library.Stats{}, false); got != "后台空闲" {
		t.Fatalf("idle status = %q", got)
	}
}

func TestFilterKeyAndSelectionHelpers(t *testing.T) {
	app := &App{query: "first"}
	firstKey := app.filterStateKey()
	app.query = "second"
	if firstKey == app.filterStateKey() {
		t.Fatal("filter key did not change with the query")
	}
	beforeDate := app.filterStateKey()
	app.dateFrom = time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	if beforeDate == app.filterStateKey() {
		t.Fatal("filter key did not change with the date range")
	}
	items := []library.Item{{ID: "one"}, {ID: "two"}}
	if !resultContains(items, "two") || resultContains(items, "three") {
		t.Fatal("result membership mismatch")
	}
}

func TestBulkTagHelpers(t *testing.T) {
	names := cleanBulkTagNames([]string{" 项目:甲 ", "项目:甲", "状态:待复核"})
	if len(names) != 2 || names[0] != "项目:甲" || names[1] != "状态:待复核" {
		t.Fatalf("cleaned names = %+v", names)
	}
	item := library.Item{Tags: []string{"项目:甲"}}
	if !itemHasTag(item, " 项目:甲 ") || itemHasTag(item, "状态:待复核") {
		t.Fatal("tag membership mismatch")
	}
}
