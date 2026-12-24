package gui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobeTheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

func (a *App) initConfirmModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.initModal, func() {
		ui.Column(c).Width(520).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Text(c, "创建 Casebook 资料库").FontSize(20).FontWeight(700).TextColor(p.text)
			ui.Text(c, a.pendingRoot).FontSize(12).TextColor(p.muted)
			ui.Box(c).AlignSelf(ui.Stretch).Padding(10, 12).Radius(9).Background(p.panelSoft).Children(func() {
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, fmt.Sprintf("发现约 %d 个受支持文件（.msg、PNG、JPEG）。", a.pendingCount)).
						FontSize(12).TextColor(p.text)
					ui.Text(c, "确认后会在目录内创建隐藏的 .casebook/ 并自动开始处理。").
						FontSize(12).TextColor(p.muted)
					ui.Text(c, "不会移动或改写任何原文件；索引包含正文与 OCR 明文，V1 不做应用级加密或自动备份。").
						FontSize(11).TextColor(p.faint)
				})
			})
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.initModal = false
				}
				create := primaryButton(c, "创建资料库", p)
				if create.Clicked() {
					a.openLibrary(a.pendingRoot, true)
				}
			})
		})
	})
}

func (a *App) tagsManageModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.tagsModal, func() {
		ui.Column(c).Width(620).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "管理标签").FontSize(20).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
				closeButton := quietButton(c, "关闭", p)
				if closeButton.Clicked() {
					a.tagsModal = false
				}
			})
			ui.Text(c, "标签操作立即保存；重命名保留关联，合并是显式并集，删除只解除标签关系。").
				FontSize(12).TextColor(p.muted)
			ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
				ui.Scroll(c).Width(210).Height(300).Shrink(0).Children(func() {
					for _, tag := range a.tags {
						value := tag
						active := a.managedTag == value.Name
						row := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).Padding(8, 10).Radius(8).
							Background(conditionalColor(active, p.accentSoft, ui.Hex("#00000000"))).
							Cursor(ui.CursorPointer).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Children(func() {
								ui.Text(c, value.Name).FontSize(12).TextColor(conditionalColor(active, p.accent, p.text)).Grow(1).Basis(0)
								ui.Text(c, fmt.Sprintf("%d 项", value.Count)).FontSize(11).TextColor(p.faint)
							})
						})
						if row.Clicked() {
							a.managedTag = value.Name
							a.renameTagInput = value.Name
							a.mergeTagInput = ""
						}
					}
				})
				ui.Column(c).Grow(1).Basis(0).Gap(8).Children(func() {
					if a.managedTag == "" {
						ui.Text(c, "从左侧选择一个标签").FontSize(12).TextColor(p.faint)
					} else {
						ui.Text(c, "当前标签："+a.managedTag).FontSize(13).FontWeight(650).TextColor(p.text)
						ui.Text(c, "重命名").FontSize(11).FontWeight(600).TextColor(p.faint)
						rename := field.Input(c, &a.renameTagInput, field.InputProps{Size: lobeTheme.Middle})
						rename.Height(34)
						renameButton := secondaryButton(c, "保存新名称", p)
						renameButton.AlignSelf(ui.End)
						if renameButton.Clicked() {
							err := a.backend.RenameTag(a.managedTag, a.renameTagInput)
							if err == nil {
								a.managedTag = a.renameTagInput
							}
							a.actionError(err)
						}
						ui.Box(c).Height(1).Background(p.border)
						ui.Text(c, "合并到目标标签（显式操作）").FontSize(11).FontWeight(600).TextColor(p.faint)
						merge := field.Input(c, &a.mergeTagInput, field.InputProps{Size: lobeTheme.Middle, Placeholder: "输入目标标签名称"})
						merge.Height(34)
						mergeButton := secondaryButton(c, "合并并保留关系", p)
						mergeButton.AlignSelf(ui.End)
						if mergeButton.Clicked() {
							err := a.backend.MergeTags(a.managedTag, a.mergeTagInput)
							if err == nil {
								a.managedTag = a.mergeTagInput
								a.renameTagInput = a.managedTag
								a.mergeTagInput = ""
							}
							a.actionError(err)
						}
						ui.Box(c).Height(1).Background(p.border)
						remove := secondaryButton(c, "删除标签（不删除资料）", p)
						remove.TextColor(p.danger)
						if remove.Clicked() {
							err := a.backend.DeleteTag(a.managedTag)
							if err == nil {
								a.managedTag = ""
							}
							a.actionError(err)
						}
					}
				})
			})
		})
	})
}

func (a *App) deleteNodeConfirm(c *ui.Context, p palette) {
	message := "只会删除虚拟目录结构及其中引用；原文件、Item、标签和其他虚拟位置不会改变。"
	switch ui.AlertDialog(c, &a.deleteNode, "删除当前虚拟目录？", message, "取消", "删除目录") {
	case 1:
		err := a.backend.DeleteNode(a.nodeFilter)
		if err == nil {
			a.nodeFilter = 0
			a.renameNodeName = ""
		}
		a.actionError(err)
	}
	_ = p
}
