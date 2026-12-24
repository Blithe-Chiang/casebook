package gui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobeTheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"casebook/internal/library"
)

func (a *App) organizeView(c *ui.Context, p palette) {
	ui.Row(c).Fill().Gap(12).Padding(12, 14, 14, 14).AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c, p, true)
		a.searchCenter(c, p, true)
		a.bulkPanel(c, p)
	})
}

func (a *App) bulkPanel(c *ui.Context, p palette) {
	selected := a.selectedIDs()
	panel(c, p).Width(300).Shrink(0).Children(func() {
		ui.Text(c, "批量整理").FontSize(17).FontWeight(700).TextColor(p.text)
		ui.Text(c, fmt.Sprintf("%d 项已选择 · 原文件保持不变", len(selected))).FontSize(12).TextColor(p.faint).
			Margin(2, 0, 12, 0)

		sectionLabel(c, "添加标签", p)
		input := field.Input(c, &a.bulkTagInput, field.InputProps{Size: lobeTheme.Middle, Placeholder: "例如 项目:甲, 状态:待复核"})
		input.Height(34)
		row := ui.Row(c).Gap(6).Margin(6, 0, 8, 0).Children(func() {
			add := secondaryButton(c, "添加到所选", p)
			if add.Clicked() {
				ids := a.selectedIDs()
				if len(ids) == 0 {
					a.notify("请先勾选需要整理的资料", feedback.ToastInfo)
				} else {
					err := a.backend.AddTags(ids, splitTagInput(a.bulkTagInput))
					if err == nil {
						a.bulkTagInput = ""
					}
					a.actionError(err)
				}
			}
			remove := quietButton(c, "移除同名标签", p)
			if remove.Clicked() {
				ids := a.selectedIDs()
				if len(ids) > 0 {
					for _, name := range splitTagInput(a.bulkTagInput) {
						_ = a.backend.RemoveTag(ids, name)
					}
					a.reload()
				}
			}
		})
		_ = row

		ui.Row(c).Gap(5).Wrap().Padding(0, 0, 10, 0).Children(func() {
			for _, tag := range a.tags {
				value := tag
				chip := badge(c, value.Name, p.panelSoft, p.muted)
				chip.Cursor(ui.CursorPointer)
				if chip.Clicked() {
					a.bulkTagInput = value.Name
				}
			}
		})

		ui.Box(c).Height(1).Background(p.border).Margin(4, 0)
		sectionLabel(c, "加入虚拟目录", p)
		ui.Text(c, "同一个文件可以出现在多棵树或多个分支中。").FontSize(11).TextColor(p.faint).Margin(3, 0, 7, 0)
		ui.Scroll(c).Height(210).Shrink(0).Children(func() {
			if len(a.nodes) == 0 {
				ui.Text(c, "请先在左侧新建虚拟目录").FontSize(12).TextColor(p.faint).Margin(6, 4)
			}
			for _, node := range a.nodes {
				value := node
				button := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).
					Padding(8, 10, 8, 10+float32(value.Depth)*14).Radius(7).
					Background(p.panelSoft).Border(1, p.border).Cursor(ui.CursorPointer)
				button.Children(func() {
					ui.Text(c, value.Name).FontSize(12).TextColor(p.text).SingleLine()
				})
				button.Margin(0, 0, 5, 0)
				if button.Clicked() {
					ids := a.selectedIDs()
					if len(ids) == 0 {
						a.notify("请先勾选需要整理的资料", feedback.ToastInfo)
					} else {
						a.actionError(a.backend.AddToNode(ids, value.ID))
					}
				}
			}
		})

		ui.Box(c).Grow(1).Basis(0)
		if a.nodeFilter > 0 {
			remove := secondaryButton(c, "从当前目录移除所选", p)
			remove.AlignSelf(ui.Stretch)
			if remove.Clicked() {
				ids := a.selectedIDs()
				if len(ids) > 0 {
					a.actionError(a.backend.RemoveFromNode(ids, a.nodeFilter))
				}
			}
		}
		clear := quietButton(c, "清空选择", p)
		clear.AlignSelf(ui.End)
		if clear.Clicked() {
			a.bulk = map[string]*bool{}
		}
	})
}

func checkboxPointer(a *App, id string) *bool {
	if a.bulk == nil {
		a.bulk = map[string]*bool{}
	}
	if value, ok := a.bulk[id]; ok {
		return value
	}
	value := false
	a.bulk[id] = &value
	return &value
}

var _ = choice.Checkbox
var _ = library.KindMSG
