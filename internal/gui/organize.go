package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"casebook/internal/library"
)

func (a *App) bulkPanel(c *ui.Context, p palette) {
	ui.Column(c).Width(bulkWidth).Shrink(0).AlignSelf(ui.Stretch).Background(p.panel).Children(func() {
		ui.Column(c).Padding(16, 16, 12, 16).Gap(3).Children(func() {
			ui.Text(c, "批量整理").FontSize(15).FontWeight(650).TextColor(p.text)
			ui.Text(c, fmt.Sprintf("%d 项已选择 · 原文件保持不变", a.bulkSelection.Len())).
				FontSize(11).TextColor(p.faint)
			if outside := a.selectionOutsideVisible(); outside > 0 {
				ui.Text(c, fmt.Sprintf("其中 %d 项不在当前结果中，操作仍会保留", outside)).
					FontSize(11).TextColor(p.accent)
			}
		})
		if len(a.results) > 0 {
			ui.Row(c).Padding(10, 16, 4, 16).Children(func() {
				label := "全选当前结果"
				if a.allVisibleSelected() {
					label = "取消全选当前结果"
				}
				selectAll := secondaryButton(c, label, p)
				selectAll.Height(28)
				selectAll.Grow(1).Basis(0)
				if selectAll.Clicked() {
					a.toggleAllVisibleSelection()
				}
			})
		}
		horizontalRule(c, p)
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).AlignSelf(ui.Stretch).Padding(14, 16, 18, 16).Gap(12).Children(func() {
				sectionLabel(c, "添加标签", p)
				input := textInput(c, &a.bulkTagInput, "例如 项目:甲, 状态:待复核", p, 34)
				ui.Row(c).Gap(6).Children(func() {
					add := secondaryButton(c, "添加到所选", p)
					if add.Clicked() || input.Submitted() {
						a.bulkAddTags(a.selectedBulkItems(), splitTagInput(a.bulkTagInput))
					}
					remove := dangerQuietButton(c, "移除同名标签", p)
					if remove.Clicked() {
						a.bulkRemoveTags(a.selectedBulkItems(), splitTagInput(a.bulkTagInput))
					}
				})
				if len(a.tags) > 0 {
					ui.Row(c).Gap(5).Wrap().Children(func() {
						for _, tag := range a.tags {
							value := tag
							chip := ui.ButtonBase(c).Label(value.Name).Height(26).PaddingX(8).Radius(3).
								Background(p.chrome).Cursor(ui.CursorPointer).Children(func() {
								ui.Text(c, "# "+value.Name).FontSize(11).TextColor(p.muted).SingleLine()
							})
							if chip.Clicked() {
								a.bulkTagInput = value.Name
							}
						}
					})
				}

				horizontalRule(c, p)
				sectionLabel(c, "虚拟位置", p)
				ui.Text(c, "勾选表示直接加入该目录；横线表示所选资料只有部分位于这里。子目录中的资料不会让父目录自动变成全选。").
					FontSize(11).TextColor(p.faint)
				if len(a.nodes) == 0 {
					ui.Text(c, "请先在左侧新建虚拟目录").FontSize(12).TextColor(p.faint).Margin(4, 0)
				}
				for _, node := range a.nodes {
					value := node
					selectedInNode, totalSelected := a.nodePlacement(value.ID)
					checked := totalSelected > 0 && selectedInNode == totalSelected
					partial := totalSelected > 0 && selectedInNode > 0 && selectedInNode < totalSelected
					background := ui.Hex("#00000000")
					if checked {
						background = p.selected
					} else if partial {
						background = p.accentSoft
					}
					countLabel := fmt.Sprintf("%d 项", value.SubtreeCount)
					if totalSelected > 0 {
						countLabel = fmt.Sprintf("%d/%d", selectedInNode, totalSelected)
					}
					row := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).Height(32).
						Padding(0, 8, 0, 6+float32(value.Depth)*14).Radius(3).
						Background(background).Cursor(ui.CursorPointer).Children(func() {
						ui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(7).Children(func() {
							triStateMark(c, checked, partial, p)
							ui.Icon(c, lucide.Folder()).FontSize(15).
								TextColor(conditionalColor(selectedInNode > 0, p.accent, p.muted))
							ui.Text(c, value.Name).FontSize(12).
								FontWeight(boolInt(checked || partial, 600, 450)).
								TextColor(conditionalColor(checked || partial, p.accent, p.text)).
								SingleLine().Grow(1).Basis(0).MinWidth(0)
							ui.Text(c, countLabel).FontSize(10).
								TextColor(conditionalColor(selectedInNode > 0, p.accent, p.faint)).
								Shrink(0).TextAlign(ui.End)
						})
					})
					row.Tooltip(fmt.Sprintf("目录含 %d 项（含子目录）；当前所选直接位于此目录 %d/%d 项",
						value.SubtreeCount, selectedInNode, totalSelected))
					if row.Clicked() {
						items := a.selectedBulkItems()
						if len(items) == 0 {
							a.notify("请先勾选需要整理的资料", feedback.ToastInfo)
						} else {
							a.toggleNodeForItems(items, value, checked)
						}
					}
				}
			})
		})
		horizontalRule(c, p)
		ui.Column(c).Padding(10, 14, 12, 14).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				summary := fmt.Sprintf("已选 %d 项", a.bulkSelection.Len())
				if outside := a.selectionOutsideVisible(); outside > 0 {
					summary += fmt.Sprintf(" · %d 项在筛选外", outside)
				}
				ui.Text(c, summary).FontSize(11).
					TextColor(p.muted).Grow(1).Basis(0)
				clear := quietButton(c, "清空选择", p)
				if clear.Clicked() {
					a.clearBulkSelection()
				}
			})
		})
	})
}

func (a *App) bulkAddTags(items []library.Item, names []string) {
	if len(items) == 0 {
		a.notify("请先勾选需要整理的资料", feedback.ToastInfo)
		return
	}
	names = cleanBulkTagNames(names)
	if len(names) == 0 {
		a.notify("请输入要添加的标签", feedback.ToastInfo)
		return
	}
	a.addTagsToItems(items, names)
	a.bulkTagInput = ""
}

func (a *App) addTagsToItems(items []library.Item, names []string) {
	names = cleanBulkTagNames(names)
	if len(items) == 0 || len(names) == 0 {
		return
	}
	type tagUndo struct {
		name    string
		ids     []string
		created bool
	}
	existingTags := map[string]bool{}
	for _, tag := range a.tags {
		existingTags[tagNameKey(tag.Name)] = true
	}
	var changes []tagUndo
	for _, name := range names {
		var changed []string
		for _, item := range items {
			if !itemHasTag(item, name) {
				changed = append(changed, item.ID)
			}
		}
		if len(changed) > 0 {
			changes = append(changes, tagUndo{
				name: name, ids: changed, created: !existingTags[tagNameKey(name)],
			})
		}
	}
	if err := a.backend.AddTags(itemIDs(items), names); err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	a.reload()
	if len(changes) == 0 {
		a.notify("所选资料已经带有这些标签", feedback.ToastInfo)
		return
	}
	message := "已为所选资料添加标签"
	if len(items) == 1 {
		message = "已添加标签"
	}
	a.notifyUndo(message, func() error {
		for _, change := range changes {
			if err := a.backend.RemoveTag(change.ids, change.name); err != nil {
				return err
			}
			if change.created {
				if err := a.backend.DeleteTag(change.name); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (a *App) bulkRemoveTags(items []library.Item, names []string) {
	if len(items) == 0 {
		a.notify("请先勾选需要整理的资料", feedback.ToastInfo)
		return
	}
	names = cleanBulkTagNames(names)
	if len(names) == 0 {
		a.notify("请输入要移除的标签", feedback.ToastInfo)
		return
	}
	a.removeTagsFromItems(items, names)
}

func (a *App) removeTagsFromItems(items []library.Item, names []string) {
	names = cleanBulkTagNames(names)
	if len(items) == 0 || len(names) == 0 {
		return
	}
	type tagUndo struct {
		name string
		ids  []string
	}
	var changes []tagUndo
	for _, name := range names {
		var changed []string
		for _, item := range items {
			if itemHasTag(item, name) {
				changed = append(changed, item.ID)
			}
		}
		if len(changed) > 0 {
			changes = append(changes, tagUndo{name: name, ids: changed})
		}
	}
	for _, change := range changes {
		if err := a.backend.RemoveTag(change.ids, change.name); err != nil {
			a.notify(err.Error(), feedback.ToastError)
			a.reload()
			return
		}
	}
	a.reload()
	if len(changes) == 0 {
		a.notify("所选资料没有这些标签", feedback.ToastInfo)
		return
	}
	message := "已从所选资料移除标签"
	if len(items) == 1 {
		message = "已移除标签"
	}
	a.notifyUndo(message, func() error {
		for _, change := range changes {
			if err := a.backend.AddTags(change.ids, []string{change.name}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *App) toggleNodeForItems(items []library.Item, node library.VirtualNode, remove bool) {
	var existing, missing []string
	for _, item := range items {
		if itemInNode(item, node.ID) {
			existing = append(existing, item.ID)
		} else {
			missing = append(missing, item.ID)
		}
	}
	if remove {
		if len(existing) == 0 {
			return
		}
		if err := a.backend.RemoveFromNode(existing, node.ID); err != nil {
			a.notify(err.Error(), feedback.ToastError)
			return
		}
		a.reload()
		a.notifyUndo(fmt.Sprintf("已从「%s」移除 %d 项资料", node.Name, len(existing)), func() error {
			return a.backend.AddToNode(existing, node.ID)
		})
		return
	}
	if len(missing) == 0 {
		return
	}
	if err := a.backend.AddToNode(missing, node.ID); err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	a.reload()
	a.notifyUndo(fmt.Sprintf("已将 %d 项资料加入「%s」", len(missing), node.Name), func() error {
		return a.backend.RemoveFromNode(missing, node.ID)
	})
}

func itemIDs(items []library.Item) []string {
	ids := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.ID == "" || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		ids = append(ids, item.ID)
	}
	return ids
}

func itemsAllInNode(items []library.Item, nodeID int64) bool {
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		if !itemInNode(item, nodeID) {
			return false
		}
	}
	return true
}

func itemsAllHaveTag(items []library.Item, name string) bool {
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		if !itemHasTag(item, name) {
			return false
		}
	}
	return true
}

func (a *App) nodePlacement(nodeID int64) (selected, total int) {
	total = a.bulkSelection.Len()
	if total == 0 {
		return 0, 0
	}
	for _, item := range a.selectedBulkItems() {
		if itemInNode(item, nodeID) {
			selected++
		}
	}
	return selected, total
}

func itemInNode(item library.Item, nodeID int64) bool {
	for _, location := range item.Locations {
		if location.NodeID == nodeID {
			return true
		}
	}
	return false
}

func itemHasTag(item library.Item, name string) bool {
	key := tagNameKey(name)
	for _, tag := range item.Tags {
		if tagNameKey(tag) == key {
			return true
		}
	}
	return false
}

func tagNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

func cleanBulkTagNames(names []string) []string {
	var result []string
	seen := map[string]bool{}
	for _, name := range names {
		name = strings.Join(strings.Fields(name), " ")
		key := tagNameKey(name)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, name)
	}
	return result
}
