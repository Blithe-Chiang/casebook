package gui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"casebook/internal/library"
)

func (a *App) searchView(c *ui.Context, p palette) {
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c, p)
		verticalRule(c, p)
		a.searchCenter(c, p)
		if a.batchMode {
			verticalRule(c, p)
			a.bulkPanel(c, p)
		} else if a.detailOpen {
			verticalRule(c, p)
			a.detailPanel(c, p)
		}
	})
}

func (a *App) sidebar(c *ui.Context, p palette) {
	ui.Column(c).Width(navigationWidth).Shrink(0).AlignSelf(ui.Stretch).Background(p.sidebar).Children(func() {
		ui.Column(c).Padding(12, 10, 8, 10).Gap(1).Children(func() {
			ui.Row(c).Height(34).AlignItems(ui.Center).PaddingX(4).Children(func() {
				ui.Text(c, "资料库").FontSize(13).FontWeight(650).TextColor(p.text)
			})
			allActive := a.status == "" && a.missing == nil && a.kind == "" && a.tagFilter == "" &&
				a.nodeFilter == 0 && !a.unorganized && !a.dateFilterActive()
			navRow(c, p, lucide.Inbox(), "全部资料", a.stats.Total, allActive, func() {
				a.clearSidebarFilters()
				a.resetDateFilterState()
				a.status = ""
				a.missing = nil
				a.kind = ""
				a.tagFilter = ""
				a.nodeFilter = 0
				a.unorganized = false
				a.reload()
			})
			navRow(c, p, lucide.Clock3(), "待整理", a.stats.Unorganized, a.unorganized, func() {
				a.clearSidebarFilters()
				a.resetDateFilterState()
				a.status = ""
				a.missing = nil
				a.kind = ""
				a.tagFilter = ""
				a.nodeFilter = 0
				a.unorganized = true
				a.reload()
			})
			navRow(c, p, lucide.CircleAlert(), "处理失败", a.stats.Failed, a.status == library.StatusFailed, func() {
				a.clearSidebarFilters()
				a.resetDateFilterState()
				a.status = library.StatusFailed
				a.missing = nil
				a.kind = ""
				a.tagFilter = ""
				a.nodeFilter = 0
				a.unorganized = false
				a.reload()
			})
			missing := true
			navRow(c, p, lucide.FileX(), "缺失文件", a.stats.Missing, a.missing != nil && *a.missing, func() {
				a.clearSidebarFilters()
				a.resetDateFilterState()
				a.status = ""
				a.missing = &missing
				a.kind = ""
				a.tagFilter = ""
				a.nodeFilter = 0
				a.unorganized = false
				a.reload()
			})
		})
		horizontalRule(c, p)
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).AlignSelf(ui.Stretch).Padding(10, 8, 10, 10).Gap(1).Children(func() {
				sidebarSection(c, p, "标签", func() {
					manage := quietButton(c, "管理", p)
					if manage.Clicked() {
						a.tagsModal = true
						a.managedTag = ""
					}
				})
				if len(a.tags) == 0 {
					sidebarHint(c, "还没有标签", p)
				}
				for _, tag := range a.tags {
					value := tag
					active := a.tagFilter == value.Name
					row := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).Height(30).
						Padding(0, 9).Background(conditionalColor(active, p.selected, ui.Hex("#00000000"))).
						Cursor(ui.CursorPointer).Children(func() {
						ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(7).Children(func() {
							ui.Text(c, "#").FontSize(12).FontWeight(650).
								TextColor(conditionalColor(active, p.accent, p.faint))
							ui.Text(c, value.Name).FontSize(12).FontWeight(boolInt(active, 600, 450)).
								TextColor(conditionalColor(active, p.accent, p.text)).SingleLine().Grow(1).Basis(0)
							ui.Text(c, fmt.Sprintf("%d", value.Count)).FontSize(11).TextColor(p.faint).
								Width(34).TextAlign(ui.End)
						})
					})
					if row.Clicked() {
						if active {
							a.tagFilter = ""
						} else {
							a.tagFilter = value.Name
							a.unorganized = false
						}
						a.resultIndex = -1
						a.reload()
					}
				}

				ui.Box(c).Height(1).Background(p.divider).Margin(10, 0)
				sidebarSection(c, p, "虚拟目录", func() {
					add := ui.ButtonBase(c).Label("新建根目录").Height(26).Width(26).Radius(3).
						Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Tooltip("新建根目录")
					add.Children(func() {
						ui.Icon(c, lucide.Plus()).FontSize(15).TextColor(p.muted)
					})
					if add.Clicked() {
						a.openCreateNode(0)
					}
				})
				visible := a.visibleNodes()
				if len(visible) == 0 {
					sidebarHint(c, "还没有虚拟目录", p)
				}
				hasChildren := virtualChildren(a.nodes)
				for _, node := range visible {
					value := node
					a.virtualNodeRow(c, p, value, hasChildren[value.ID])
				}
			})
		})
	})
}

func (a *App) clearSidebarFilters() {
	a.resultIndex = -1
}

func navRow(c *ui.Context, p palette, icon *ui.SVG, label string, count int, active bool, action func()) {
	row := ui.ButtonBase(c).Label(label).AlignSelf(ui.Stretch).Height(32).Padding(0, 10).
		Background(conditionalColor(active, p.selected, ui.Hex("#00000000"))).Cursor(ui.CursorPointer).Children(func() {
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(9).Children(func() {
			ui.Icon(c, icon).FontSize(16).TextColor(conditionalColor(active, p.accent, p.muted))
			ui.Text(c, label).FontSize(12).FontWeight(boolInt(active, 600, 450)).
				TextColor(conditionalColor(active, p.accent, p.text)).Grow(1).Basis(0)
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(11).TextColor(p.faint).
				Width(40).TextAlign(ui.End)
		})
	})
	if row.Clicked() {
		action()
	}
}

func sidebarSection(c *ui.Context, p palette, label string, trailing func()) {
	ui.Row(c).Height(32).AlignItems(ui.Center).PaddingX(5).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(650).TextColor(p.muted).Grow(1).Basis(0)
		if trailing != nil {
			trailing()
		}
	})
}

func sidebarHint(c *ui.Context, label string, p palette) {
	ui.Text(c, label).FontSize(11).TextColor(p.faint).Padding(5, 6)
}

func virtualChildren(nodes []library.VirtualNode) map[int64]bool {
	result := map[int64]bool{}
	for _, node := range nodes {
		if node.ParentID != 0 {
			result[node.ParentID] = true
		}
	}
	return result
}

func (a *App) visibleNodes() []library.VirtualNode {
	children := map[int64][]library.VirtualNode{}
	for _, node := range a.nodes {
		children[node.ParentID] = append(children[node.ParentID], node)
	}
	var rows []library.VirtualNode
	var walk func(parent int64)
	walk = func(parent int64) {
		for _, node := range children[parent] {
			rows = append(rows, node)
			if !a.collapsedNodes[node.ID] {
				walk(node.ID)
			}
		}
	}
	walk(0)
	return rows
}

func hasVirtualNode(nodes []library.VirtualNode, id int64) bool {
	for _, node := range nodes {
		if node.ID == id {
			return true
		}
	}
	return false
}

func (a *App) virtualNodeRow(c *ui.Context, p palette, node library.VirtualNode, hasChildren bool) {
	active := a.nodeFilter == node.ID
	ui.Row(c).Height(32).AlignItems(ui.Center).Padding(0, 2, 0, 4+float32(node.Depth)*14).
		Background(conditionalColor(active, p.selected, ui.Hex("#00000000"))).Children(func() {
		if hasChildren {
			toggle := ui.ButtonBase(c).Label("展开目录").Height(26).Width(20).Radius(3).
				Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Children(func() {
				icon := lucide.ChevronRight()
				if !a.collapsedNodes[node.ID] {
					icon = lucide.ChevronDown()
				}
				ui.Icon(c, icon).FontSize(14).TextColor(p.faint)
			})
			if toggle.Clicked() {
				a.collapsedNodes[node.ID] = !a.collapsedNodes[node.ID]
			}
		}
		row := ui.ButtonBase(c).Label(node.Name).Grow(1).Basis(0).MinWidth(0).Height(32).Padding(0).
			Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
				icon := lucide.Folder()
				if active {
					icon = lucide.FolderOpen()
				}
				ui.Icon(c, icon).FontSize(15).TextColor(conditionalColor(active, p.accent, p.muted))
				ui.Text(c, node.Name).FontSize(12).FontWeight(boolInt(active, 600, 450)).
					TextColor(conditionalColor(active, p.accent, p.text)).SingleLine().
					Grow(1).Basis(0).MinWidth(0).Tooltip(node.Name)
				subtreeLabel := fmt.Sprintf("%d", node.SubtreeCount)
				ui.Text(c, subtreeLabel).FontSize(11).TextColor(p.faint).
					Width(26).TextAlign(ui.End).
					Tooltip(fmt.Sprintf("直接 %d 项，含子目录 %d 项", node.DirectCount, node.SubtreeCount))
			})
		})
		nodeMenu := func(m *ui.Menu) {
			if m.Item("新建子目录…").Chosen() {
				a.openCreateNode(node.ID)
			}
			if m.Item("重命名…").Chosen() {
				a.openRenameNode(node)
			}
			m.Separator()
			if m.Item("删除目录…").Chosen() {
				a.openDeleteNode(node.ID)
			}
		}
		row.ContextMenu(nodeMenu)
		if row.Clicked() {
			if active {
				a.nodeFilter = 0
			} else {
				a.nodeFilter = node.ID
				a.unorganized = false
			}
			a.resultIndex = -1
			a.reload()
		}
		more := ui.ButtonBase(c).Label("目录操作").Height(26).Width(24).Shrink(0).Radius(3).
			Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Tooltip("目录操作")
		more.Children(func() {
			ui.Icon(c, lucide.Ellipsis()).FontSize(14).TextColor(p.muted)
		})
		more.PopoverMenuButton(nodeMenu)
	})
}

func (a *App) searchCenter(c *ui.Context, p palette) {
	c.OnWindowShortcut(ui.Cmd, ui.KeyF, func() {
		a.focusSearch = true
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	pane(c, p).Grow(1).Basis(0).MinWidth(0).Children(func() {
		ui.Column(c).Shrink(0).Padding(10, 14, 8, 14).Gap(8).Children(func() {
			ui.Row(c).Height(28).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "资料库").FontSize(15).FontWeight(650).TextColor(p.text).Shrink(0)
				ui.Text(c, fmt.Sprintf("%d 项", a.total)).FontSize(11).TextColor(p.faint).Shrink(0)
				ui.Box(c).Grow(1).Basis(0)
				if a.hasActiveFilters() {
					clear := quietButton(c, "清除筛选", p)
					if clear.Clicked() {
						a.query = ""
						a.status = ""
						a.missing = nil
						a.kind = ""
						a.tagFilter = ""
						a.nodeFilter = 0
						a.unorganized = false
						a.resetDateFilterState()
						a.resultIndex = -1
						a.reload()
					}
				}
			})
			search := ui.Row(c).Height(34).AlignItems(ui.Center).PaddingX(10).Gap(8).
				Background(p.panel).Border(1, p.border).Radius(4)
			var input ui.Element
			var clearSearch ui.Element
			hasClearSearch := false
			search.Children(func() {
				ui.Icon(c, lucide.Search()).FontSize(16).TextColor(p.faint)
				input = ui.TextInputBase(c, &a.query).Grow(1).Basis(0).MinWidth(0).FontSize(13).
					TextColor(p.text).PlaceholderColor(p.faint).FocusRing(false).
					Placeholder("搜索文件名、邮件主题、发件人、正文或 OCR 文字")
				if a.query != "" {
					clearSearch = ui.ButtonBase(c).Label("清除搜索词").Size(26, 26).Padding(0).Radius(3).
						Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Tooltip("清除搜索词")
					clearSearch.Children(func() {
						ui.Icon(c, lucide.X()).FontSize(14).TextColor(p.muted)
					})
					hasClearSearch = true
				}
			})
			if hasClearSearch && clearSearch.Clicked() {
				a.query = ""
				a.queryReadyAt = time.Time{}
				a.resultIndex = -1
				a.reload()
			}
			if a.focusSearch {
				input.Focus()
				a.focusSearch = false
			}
			if input.Focused() {
				search.Border(1, p.accent)
			}
			if input.Changed() {
				a.queryReadyAt = time.Now().Add(queryReloadDelay)
			}
			if input.Submitted() {
				a.reload()
			}
			ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
				for _, option := range []struct {
					value string
					label string
				}{{"", "全部类型"}, {library.KindMSG, "邮件"}, {library.KindImage, "截图"}} {
					value := option
					button := commandButton(c, value.label, a.kind == value.value, p)
					if button.Clicked() {
						a.kind = value.value
						a.reload()
					}
				}
				a.dateRangeControl(c, p)
				if a.dateFilterActive() {
					filter := removableFilter(c, p, a.dateRangeChipLabel())
					if filter.Clicked() {
						a.clearDateFilter()
					}
				}
				if a.tagFilter != "" {
					filter := removableFilter(c, p, "标签："+a.tagFilter)
					if filter.Clicked() {
						a.tagFilter = ""
						a.reload()
					}
				}
				if a.unorganized {
					filter := removableFilter(c, p, "待整理：无标签、无虚拟位置")
					if filter.Clicked() {
						a.unorganized = false
						a.reload()
					}
				}
				if a.nodeFilter > 0 {
					for _, node := range a.nodes {
						if node.ID == a.nodeFilter {
							filter := removableFilter(c, p, "目录："+node.Name+"（含子目录）")
							if filter.Clicked() {
								a.nodeFilter = 0
								a.reload()
							}
						}
					}
				}
				if a.sortColumn != "" {
					filter := removableFilter(c, p, sortChipLabel(a.sortColumn, a.sortDescending))
					if filter.Clicked() {
						a.setSort("", false)
					}
				}
			})
		})
		horizontalRule(c, p)
		if len(a.results) == 0 {
			empty := a.emptySearchState()
			ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, empty.icon).FontSize(28).TextColor(p.faint)
				ui.Text(c, empty.title).FontSize(14).FontWeight(600).TextColor(p.text)
				ui.Text(c, empty.description).FontSize(12).TextColor(p.faint)
			})
		} else {
			a.resultsTable(c, p)
			if a.total > len(a.results) {
				horizontalRule(c, p)
				ui.Row(c).Height(38).Shrink(0).PaddingX(14).AlignItems(ui.Center).Gap(10).
					Background(p.chrome).Children(func() {
					ui.Text(c, fmt.Sprintf("已显示 %d / %d 项", len(a.results), a.total)).
						FontSize(11).TextColor(p.muted).Grow(1).Basis(0)
					loadMore := secondaryButton(c, "加载更多", p)
					loadMore.Height(28)
					if loadMore.Clicked() {
						a.loadMoreResults()
					}
				})
			}
		}
	})
}

type searchEmptyState struct {
	icon        *ui.SVG
	title       string
	description string
}

func (a *App) emptySearchState() searchEmptyState {
	if a.query != "" {
		return searchEmptyState{
			icon: lucide.Search(), title: "没有找到匹配的资料",
			description: "可以缩短关键词，或清除搜索与其他筛选后重试。",
		}
	}
	if a.dateFilterActive() {
		return searchEmptyState{
			icon: lucide.Calendar(), title: "这个时间范围内没有资料",
			description: "可以扩大日期范围，或清除日期筛选后重试。",
		}
	}
	switch {
	case a.unorganized:
		return searchEmptyState{
			icon: lucide.CircleCheck(), title: "所有可用资料都已整理",
			description: "处理完成且没有标签或虚拟位置的资料会出现在这里。",
		}
	case a.nodeFilter > 0:
		return searchEmptyState{
			icon: lucide.Folder(), title: "这个虚拟目录还没有资料",
			description: "可以把资料直接加入此目录；子目录中的资料也会显示在这里。",
		}
	case a.missing != nil && *a.missing:
		return searchEmptyState{
			icon: lucide.FileX(), title: "没有缺失文件",
			description: "资料库中的受支持文件目前都能在磁盘上找到。",
		}
	case a.status == library.StatusFailed:
		return searchEmptyState{
			icon: lucide.CircleAlert(), title: "没有处理失败的资料",
			description: "新加入的文件如果处理失败，会出现在这里供你重试。",
		}
	case a.tagFilter != "":
		return searchEmptyState{
			icon: lucide.Inbox(), title: "这个标签下没有资料",
			description: "可以在详情或批量整理时为资料添加这个标签，或切换到其他标签。",
		}
	case a.kind != "":
		return searchEmptyState{
			icon: lucide.Search(), title: "这个类型下没有资料",
			description: "切换到“全部类型”，或把对应文件加入资料库。",
		}
	default:
		return searchEmptyState{
			icon: lucide.Search(), title: "资料库中还没有资料",
			description: "把 Outlook .msg 邮件或截图放入资料库目录，Casebook 会自动发现它们。",
		}
	}
}

func (a *App) hasActiveFilters() bool {
	return a.query != "" || a.status != "" || a.missing != nil || a.kind != "" ||
		a.tagFilter != "" || a.nodeFilter > 0 || a.unorganized || a.dateFilterActive()
}

func removableFilter(c *ui.Context, p palette, label string) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(28).PaddingX(8).Radius(3).
		Background(p.accentSoft).Cursor(ui.CursorPointer).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.accent).SingleLine()
			ui.Icon(c, lucide.X()).FontSize(12).TextColor(p.accent)
		})
	})
}

func (a *App) resultsTable(c *ui.Context, p palette) {
	width, _ := c.Size()
	reserved := navigationWidth + 2
	if a.batchMode {
		reserved += bulkWidth
	} else if a.detailOpen {
		reserved += detailWidth
	}
	showSource := width-reserved >= 610

	columns := make([]ui.TableColumn, 0, 6)
	if a.batchMode {
		columns = append(columns, ui.TableColumn{Title: "选", ID: "select", Width: 40, Align: ui.Center, Fixed: true})
	}
	columns = append(columns,
		ui.TableColumn{Title: "类型", ID: library.SortColumnType, Width: 72, Fixed: true, Sortable: true},
		ui.TableColumn{Title: "标题 / 主题", ID: library.SortColumnTitle, MinWidth: 150, Fixed: true, Sortable: true},
	)
	if showSource {
		columns = append(columns, ui.TableColumn{Title: "来源", ID: library.SortColumnSource, Width: 132, Fixed: true, Sortable: true})
	}
	columns = append(columns,
		ui.TableColumn{Title: "日期", ID: library.SortColumnDate, Width: 94, Align: ui.End, Fixed: true, Sortable: true},
		ui.TableColumn{Title: "状态", ID: library.SortColumnStatus, Width: 88, Fixed: true, Sortable: true},
	)

	a.resultList.Key = func(row int) any { return a.results[row].ID }
	a.resultList.Selected = &a.resultIndex
	a.resultList.Label = func(row int) string { return a.results[row].Title }
	a.resultList.RowHeight = tableRowHeight
	a.resultList.Selection = nil
	tableSort := ui.SortOrder{Column: a.sortColumn, Descending: a.sortDescending}
	a.resultList.Sort = &tableSort
	a.resultList.HeaderMenu = func(menu *ui.Menu, col int) {
		if col < 0 || col >= len(columns) {
			return
		}
		column := columns[col].ID
		if !sortableResultColumn(column) {
			return
		}
		if menu.Item("默认顺序").Checked(a.sortColumn == "").Chosen() {
			a.setSort("", false)
		}
		if menu.Item("升序").Checked(a.sortColumn == column && !a.sortDescending).Chosen() {
			a.setSort(column, false)
		}
		if menu.Item("降序").Checked(a.sortColumn == column && a.sortDescending).Chosen() {
			a.setSort(column, true)
		}
	}
	a.resultList.CellMenu = a.resultCellMenu
	table := ui.Table(c, &a.resultList, columns, len(a.results), func(row, col int) {
		item := a.results[row]
		index := 0
		if a.batchMode {
			if col == index {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					selected := a.bulkSelection.Has(item.ID)
					toggle := ui.ButtonBase(c).Label("选择资料").Size(32, 32).Padding(0).
						Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Children(func() {
						selectionMark(c, selected, p)
					})
					if toggle.Clicked() {
						if selected {
							a.unselectBulkItem(item.ID)
						} else {
							a.selectBulkItem(item)
						}
					}
				})
				return
			}
			index++
		}
		switch col - index {
		case 0:
			resultTypeCell(c, p, item)
		case 1:
			a.resultTitleCell(c, p, item)
		case 2:
			if showSource {
				a.resultSourceCell(c, p, item)
				return
			}
			resultDateCell(c, p, item)
		case 3:
			if showSource {
				resultDateCell(c, p, item)
				return
			}
			resultStatusCell(c, p, item)
		case 4:
			resultStatusCell(c, p, item)
		}
	}).Grow(1).Basis(0).MinHeight(0).Background(p.panel)
	if tableSort.Column != a.sortColumn || tableSort.Descending != a.sortDescending {
		column, descending := resolveHeaderSort(a.sortColumn, a.sortDescending, tableSort)
		a.setSort(column, descending)
	}
	if table.Changed() && a.resultIndex >= 0 && a.resultIndex < len(a.results) {
		a.selectItem(a.results[a.resultIndex].ID)
	}
	if table.Submitted() {
		a.openSelectedFromList()
	}
}

func (a *App) openSelectedFromList() {
	if a.batchMode || a.resultIndex < 0 || a.resultIndex >= len(a.results) {
		return
	}
	a.openItem(a.results[a.resultIndex])
}

func (a *App) resultCellMenu(menu *ui.Menu, row, col int) {
	if row < 0 || row >= len(a.results) {
		return
	}
	item := a.results[row]
	if a.batchMode {
		selected := a.bulkSelection.Has(item.ID)
		label := "选中此项"
		if selected {
			label = "取消选中此项"
		}
		if menu.Item(label).Chosen() {
			if selected {
				a.unselectBulkItem(item.ID)
			} else {
				a.selectBulkItem(item)
			}
		}
	} else {
		if menu.Item("查看详情").Chosen() {
			a.resultIndex = row
			a.selectItem(item.ID)
		}
		if menu.Item("批量整理并勾选此项").Chosen() {
			a.enterBatchMode()
			a.selectBulkItem(item)
		}
		menu.Separator()
	}
	if menu.Item("打开原文件").Disabled(item.Missing).Chosen() {
		a.openItem(item)
	}
	menu.Separator()

	actionItems := a.contextActionItems(item)
	menu.Submenu("虚拟目录", func(submenu *ui.Menu) {
		if len(a.nodes) == 0 {
			submenu.Item("还没有虚拟目录").Disabled(true)
			return
		}
		for _, node := range a.nodes {
			value := node
			checked := itemsAllInNode(actionItems, value.ID)
			if submenu.Item(value.Name).Checked(checked).Chosen() {
				targets := a.contextActionItems(item)
				a.toggleNodeForItems(targets, value, checked)
			}
		}
	})
	menu.Submenu("常用标签", func(submenu *ui.Menu) {
		if len(a.tags) == 0 {
			submenu.Item("还没有标签").Disabled(true)
			return
		}
		for _, tag := range a.tags {
			value := tag
			checked := itemsAllHaveTag(actionItems, value.Name)
			if submenu.Item(value.Name).Checked(checked).Chosen() {
				targets := a.contextActionItems(item)
				if checked {
					a.removeTagsFromItems(targets, []string{value.Name})
				} else {
					a.addTagsToItems(targets, []string{value.Name})
				}
			}
		}
	})
}

func (a *App) contextActionItems(item library.Item) []library.Item {
	if a.batchMode && a.bulkSelection.Has(item.ID) {
		return a.selectedBulkItems()
	}
	return []library.Item{item}
}

func resultTypeCell(c *ui.Context, p palette, item library.Item) {
	icon := lucide.Mail()
	label := "邮件"
	if item.Kind == library.KindImage {
		icon = lucide.Image()
		label = "截图"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Icon(c, icon).FontSize(16).TextColor(p.muted)
		ui.Text(c, label).FontSize(12).TextColor(p.muted).SingleLine()
	})
}

func (a *App) resultTitleCell(c *ui.Context, p palette, item library.Item) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
		ui.RichText(c, searchHighlightSpans(item.Title, a.query, p, 600)...).
			FontSize(13).FontWeight(600).TextColor(p.text).SingleLine().Tooltip(item.Title)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			secondary := item.Snippet
			if secondary == "" {
				secondary = item.RelPath
			}
			ui.RichText(c, searchHighlightSpans(secondary, a.query, p, 450)...).
				FontSize(11).TextColor(p.muted).SingleLine().Grow(1).Basis(0).MinWidth(0)
			for index, tag := range item.Tags {
				if index >= 2 {
					break
				}
				ui.Text(c, "#"+tag).FontSize(11).TextColor(p.accent).SingleLine().Shrink(0)
			}
		})
	})
}

func (a *App) resultSourceCell(c *ui.Context, p palette, item library.Item) {
	source := item.Sender
	if item.Kind != library.KindMSG || source == "" {
		source = baseName(item.RelPath)
	}
	ui.RichText(c, searchHighlightSpans(source, a.query, p, 450)...).
		FontSize(12).TextColor(p.muted).SingleLine().Tooltip(source)
}

func searchHighlightSpans(text, query string, p palette, weight int) []ui.Span {
	if text == "" {
		return []ui.Span{{Text: ""}}
	}
	ranges := searchMatchRanges(text, query)
	if len(ranges) == 0 {
		return []ui.Span{{Text: text, Weight: weight}}
	}
	spans := make([]ui.Span, 0, len(ranges)*2+1)
	cursor := 0
	for _, match := range ranges {
		if match[0] > cursor {
			spans = append(spans, ui.Span{Text: text[cursor:match[0]], Weight: weight})
		}
		spans = append(spans, ui.Span{
			Text: text[match[0]:match[1]], Weight: max(weight, 650),
			Color: p.accent, Background: p.accentSoft, Radius: 2,
		})
		cursor = match[1]
	}
	if cursor < len(text) {
		spans = append(spans, ui.Span{Text: text[cursor:], Weight: weight})
	}
	return spans
}

func searchMatchRanges(text, query string) [][2]int {
	lowered := strings.ToLower(text)
	terms := strings.Fields(strings.ToLower(query))
	var ranges [][2]int
	for _, term := range terms {
		for offset := 0; offset < len(lowered); {
			index := strings.Index(lowered[offset:], term)
			if index < 0 {
				break
			}
			start := offset + index
			end := start + len(term)
			ranges = append(ranges, [2]int{start, end})
			offset = end
		}
	}
	if len(ranges) == 0 {
		return nil
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i][0] == ranges[j][0] {
			return ranges[i][1] > ranges[j][1]
		}
		return ranges[i][0] < ranges[j][0]
	})
	merged := ranges[:1]
	for _, current := range ranges[1:] {
		last := &merged[len(merged)-1]
		if current[0] <= last[1] {
			if current[1] > last[1] {
				last[1] = current[1]
			}
			continue
		}
		merged = append(merged, current)
	}
	return merged
}

func resultDateCell(c *ui.Context, p palette, item library.Item) {
	ui.Text(c, itemDisplayDate(item)).FontSize(11).TextColor(p.muted).SingleLine()
}

func resultStatusCell(c *ui.Context, p palette, item library.Item) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Icon(c, statusIcon(item)).FontSize(14).TextColor(statusColor(item, p))
		ui.Text(c, statusLabel(item)).FontSize(11).FontWeight(500).
			TextColor(statusColor(item, p)).SingleLine()
	})
}

func itemDisplayDate(item library.Item) string {
	value := item.MailDate
	if value.IsZero() {
		value = item.ModTime
	}
	if value.IsZero() {
		return "—"
	}
	return value.Local().Format("2006-01-02")
}

func statusLabel(item library.Item) string {
	if item.Missing {
		return "缺失"
	}
	switch item.RefreshStatus {
	case library.StatusQueued:
		return "等待重新识别"
	case library.StatusProcessing:
		return "重新识别中"
	case library.StatusFailed:
		return "重新识别失败"
	}
	switch item.Status {
	case library.StatusReady:
		return "已完成"
	case library.StatusProcessing:
		return "处理中"
	case library.StatusQueued:
		return "排队中"
	case library.StatusFailed:
		return "失败"
	default:
		return item.Status
	}
}

func statusColor(item library.Item, p palette) ui.Color {
	if item.Missing || item.Status == library.StatusFailed || item.RefreshStatus == library.StatusFailed {
		return p.danger
	}
	if item.RefreshStatus == library.StatusProcessing {
		return p.accent
	}
	switch item.Status {
	case library.StatusReady:
		return p.success
	case library.StatusProcessing:
		return p.accent
	default:
		return p.warning
	}
}

func statusIcon(item library.Item) *ui.SVG {
	if item.Missing {
		return lucide.FileX()
	}
	switch item.RefreshStatus {
	case library.StatusQueued:
		return lucide.Clock3()
	case library.StatusProcessing:
		return lucide.Clock()
	case library.StatusFailed:
		return lucide.CircleAlert()
	}
	switch item.Status {
	case library.StatusReady:
		return lucide.CircleCheck()
	case library.StatusProcessing:
		return lucide.Clock()
	case library.StatusFailed:
		return lucide.CircleAlert()
	default:
		return lucide.Clock3()
	}
}

func conditionalColor(condition bool, yes, no ui.Color) ui.Color {
	if condition {
		return yes
	}
	return no
}

func baseName(value string) string {
	return filepath.Base(filepath.FromSlash(value))
}
