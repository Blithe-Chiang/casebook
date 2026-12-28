package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"casebook/internal/library"
)

func (a *App) initConfirmModal(c *ui.Context, p palette) {
	ui.Modal(c, &a.initModal, func() {
		ui.Column(c).Width(520).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Text(c, "创建 Casebook 资料库").FontSize(20).FontWeight(700).TextColor(p.text)
			ui.Text(c, a.pendingRoot).FontSize(12).TextColor(p.muted)
			ui.Box(c).AlignSelf(ui.Stretch).Padding(12).Radius(4).Background(p.chrome).Children(func() {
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
			ui.Text(c, "重命名保留关联；合并只选择已有标签并先确认；删除只解除标签关系。").
				FontSize(12).TextColor(p.muted)
			ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
				ui.Scroll(c).Width(210).Height(300).Shrink(0).Children(func() {
					for _, tag := range a.tags {
						value := tag
						active := a.managedTag == value.Name
						row := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).Height(32).Padding(0, 9).Radius(0).
							Background(conditionalColor(active, p.selected, ui.Hex("#00000000"))).
							Cursor(ui.CursorPointer).Children(func() {
							ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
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
						rename := textInput(c, &a.renameTagInput, "新标签名称", p, 34)
						renameButton := secondaryButton(c, "保存新名称", p)
						renameButton.AlignSelf(ui.End)
						if renameButton.Clicked() || rename.Submitted() {
							err := a.backend.RenameTag(a.managedTag, a.renameTagInput)
							if err == nil {
								a.managedTag = a.renameTagInput
							}
							a.actionError(err)
						}
						ui.Box(c).Height(1).Background(p.border)
						ui.Text(c, "合并到已有标签").FontSize(11).FontWeight(600).TextColor(p.faint)
						targets := mergeTagTargets(a.tags, a.managedTag)
						if len(targets) == 0 {
							ui.Text(c, "没有其他标签可作为合并目标").FontSize(12).TextColor(p.faint)
						} else {
							if !hasMergeTagTarget(targets, a.mergeTagInput) {
								a.mergeTagInput = ""
							}
							merge := ui.SelectBase(c, &a.mergeTagInput)
							display := a.mergeTagInput
							if display == "" {
								display = "选择现有目标标签"
							}
							merge.Trigger.Height(34).PaddingX(10).Radius(4).Border(1, p.border).
								Background(p.panel).Cursor(ui.CursorPointer).Children(func() {
								ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Text(c, display).FontSize(12).
										TextColor(conditionalColor(a.mergeTagInput == "", p.faint, p.text)).
										Grow(1).Basis(0)
									ui.Icon(c, lucide.ChevronDown()).FontSize(13).TextColor(p.faint)
								})
							})
							merge.Popup(func(panel ui.Element) {
								panel.Padding(4).Radius(4).Background(p.panel).Border(1, p.border)
								for _, tag := range targets {
									value := tag
									item := merge.Item(value.Name).Gap(6).Padding(7, 9).Radius(3).
										Cursor(ui.CursorPointer)
									if item.Highlighted() {
										item.Background(p.selected)
									}
									item.Children(func() {
										ui.Text(c, value.Name).FontSize(12).TextColor(p.text).
											Grow(1).Basis(0).SingleLine()
										ui.Text(c, fmt.Sprintf("%d 项", value.Count)).FontSize(11).
											TextColor(p.faint)
									})
								}
							})
							mergeButton := secondaryButton(c, "合并并保留关系…", p)
							mergeButton.AlignSelf(ui.End)
							mergeButton.Disabled(a.mergeTagInput == "")
							if mergeButton.Clicked() && a.mergeTagInput != "" {
								a.mergeTagSource = a.managedTag
								a.mergeTagTarget = a.mergeTagInput
								a.mergeTagModal = true
								a.tagsModal = false
							}
						}
						ui.Box(c).Height(1).Background(p.border)
						remove := dangerButton(c, "删除标签（不删除资料）", p)
						if remove.Clicked() {
							a.deleteTagName = a.managedTag
							a.deleteTag = true
							a.tagsModal = false
						}
					}
				})
			})
		})
	})
}

func mergeTagTargets(tags []library.Tag, source string) []library.Tag {
	sourceKey := tagNameKey(source)
	targets := make([]library.Tag, 0, len(tags))
	for _, tag := range tags {
		if tagNameKey(tag.Name) != sourceKey {
			targets = append(targets, tag)
		}
	}
	return targets
}

func hasMergeTagTarget(targets []library.Tag, name string) bool {
	key := tagNameKey(name)
	if key == "" {
		return false
	}
	for _, tag := range targets {
		if tagNameKey(tag.Name) == key {
			return true
		}
	}
	return false
}

func tagAssociationCount(tags []library.Tag, name string) int {
	key := tagNameKey(name)
	for _, tag := range tags {
		if tagNameKey(tag.Name) == key {
			return tag.Count
		}
	}
	return 0
}

func (a *App) mergeTagConfirm(c *ui.Context, p palette) {
	source, target := a.mergeTagSource, a.mergeTagTarget
	sourceCount := tagAssociationCount(a.tags, source)
	targetCount := tagAssociationCount(a.tags, target)
	ui.Modal(c, &a.mergeTagModal, func() {
		ui.Column(c).Width(500).MaxWidthPercent(100).Gap(13).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				iconBox := ui.Box(c).Size(30, 30).Radius(4).
					Background(p.accentSoft).Center()
				iconBox.Children(func() {
					ui.Icon(c, lucide.GitMerge()).FontSize(16).TextColor(p.accent)
				})
				ui.Text(c, "将标签「"+source+"」合并到「"+target+"」？").
					FontSize(18).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
			})
			ui.Box(c).AlignSelf(ui.Stretch).Padding(12).Radius(4).Background(p.chrome).
				Border(1, p.border).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					mergeTagCountRow(c, p, "源标签", source, sourceCount)
					ui.Box(c).Height(1).Background(p.divider)
					mergeTagCountRow(c, p, "保留的目标标签", target, targetCount)
				})
			})
			ui.Text(c, "合并会把源标签的资料关系并入目标标签，重复关系只保留一次；"+
				"随后删除源标签。资料条目、虚拟位置和原文件都不会被删除。").
				FontSize(12).TextColor(p.muted)
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.mergeTagModal = false
					a.mergeTagSource = ""
					a.mergeTagTarget = ""
					a.tagsModal = true
				}
				confirm := primaryButton(c, "确认合并", p)
				if confirm.Clicked() {
					err := a.backend.MergeTags(source, target)
					if err != nil {
						a.mergeTagModal = false
						a.tagsModal = true
						a.notify(err.Error(), feedback.ToastError)
						return
					}
					a.mergeTagModal = false
					a.mergeTagSource = ""
					a.mergeTagTarget = ""
					a.managedTag = target
					a.renameTagInput = target
					a.mergeTagInput = ""
					a.tagsModal = true
					a.reload()
					a.notify("已合并标签；资料和原文件保持不变", feedback.ToastSuccess)
				}
			})
		})
	})
}

func mergeTagCountRow(c *ui.Context, p palette, label, name string, count int) {
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(p.muted).Width(104).Shrink(0)
		ui.Text(c, "# "+name).FontSize(12).FontWeight(600).TextColor(p.text).
			Grow(1).Basis(0).SingleLine()
		ui.Text(c, fmt.Sprintf("%d 项资料", count)).FontSize(11).TextColor(p.faint).Shrink(0)
	})
}

func (a *App) deleteTagConfirm(c *ui.Context, p palette) {
	name := a.deleteTagName
	count := 0
	for _, tag := range a.tags {
		if tag.Name == name {
			count = tag.Count
			break
		}
	}
	ui.Modal(c, &a.deleteTag, func() {
		ui.Column(c).Width(480).MaxWidthPercent(100).Gap(13).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				iconBox := ui.Box(c).Size(30, 30).Radius(4).
					Background(p.danger.Mix(p.panel, 0.86)).Center()
				iconBox.Children(func() {
					ui.Icon(c, lucide.Trash2()).FontSize(16).TextColor(p.danger)
				})
				ui.Text(c, "删除标签「"+name+"」？").FontSize(19).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
			})
			ui.Box(c).AlignSelf(ui.Stretch).Padding(12).Radius(4).Background(p.chrome).
				Border(1, p.border).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "当前关联资料").FontSize(12).TextColor(p.muted).Grow(1).Basis(0)
					ui.Text(c, fmt.Sprintf("%d 项", count)).FontSize(12).FontWeight(650).TextColor(p.text)
				})
			})
			ui.Text(c, "删除后会解除该标签与所有资料的关联。资料本身、原文件和其他标签都不会被删除。").
				FontSize(12).TextColor(p.muted)
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.deleteTag = false
					a.deleteTagName = ""
					a.tagsModal = true
				}
				remove := dangerButton(c, "删除标签", p)
				if remove.Clicked() {
					err := a.backend.DeleteTag(name)
					a.deleteTag = false
					a.deleteTagName = ""
					if err != nil {
						a.tagsModal = true
						a.notify(err.Error(), feedback.ToastError)
						return
					}
					a.managedTag = ""
					a.renameTagInput = ""
					a.mergeTagInput = ""
					a.reload()
					a.notify("已删除标签；资料本身保持不变", feedback.ToastSuccess)
				}
			})
		})
	})
}

func (a *App) createNodeDialog(c *ui.Context, p palette) {
	ui.Modal(c, &a.createNodeModal, func() {
		title := "新建虚拟目录树"
		description := "新建一棵独立的虚拟目录树。它只保存资料的虚拟位置，不移动原文件。"
		if parentName := a.virtualNodeName(a.createParentID); parentName != "" {
			title = "在「" + parentName + "」下新建子目录"
			description = "新目录会出现在该目录下。加入子目录的资料也会包含在父目录的筛选结果中。"
		}
		ui.Column(c).Width(460).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Text(c, title).FontSize(19).FontWeight(700).TextColor(p.text)
			ui.Text(c, description).FontSize(12).TextColor(p.muted)
			input := textInput(c, &a.nodeNameInput, "目录名称", p, 36)
			submit := func() {
				id, err := a.backend.CreateNode(a.createParentID, a.nodeNameInput)
				if err != nil {
					a.actionError(err)
					return
				}
				if a.createParentID > 0 {
					delete(a.collapsedNodes, a.createParentID)
				}
				a.createNodeModal = false
				a.nodeNameInput = ""
				a.reload()
				if id > 0 {
					a.notify("已创建虚拟目录", feedback.ToastSuccess)
				}
			}
			if input.Submitted() {
				submit()
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.createNodeModal = false
					a.nodeNameInput = ""
				}
				create := primaryButton(c, "创建目录", p)
				if create.Clicked() {
					submit()
				}
			})
		})
	})
}

func (a *App) renameNodeDialog(c *ui.Context, p palette) {
	ui.Modal(c, &a.renameNodeModal, func() {
		ui.Column(c).Width(430).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Text(c, "重命名目录").FontSize(19).FontWeight(700).TextColor(p.text)
			ui.Text(c, "只修改虚拟目录名称，不改变资料位置或原文件。").FontSize(12).TextColor(p.muted)
			input := textInput(c, &a.renameNodeName, "目录名称", p, 36)
			submit := func() {
				if err := a.backend.RenameNode(a.renameNodeID, a.renameNodeName); err != nil {
					a.actionError(err)
					return
				}
				a.renameNodeModal = false
				a.renameNodeID = 0
				a.renameNodeName = ""
				a.reload()
			}
			if input.Submitted() {
				submit()
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.renameNodeModal = false
					a.renameNodeID = 0
					a.renameNodeName = ""
				}
				save := primaryButton(c, "保存名称", p)
				if save.Clicked() {
					submit()
				}
			})
		})
	})
}

func (a *App) locationDialog(c *ui.Context, p palette) {
	item := a.selected
	if item == nil {
		a.locationModal = false
		return
	}
	ui.Modal(c, &a.locationModal, func() {
		ui.Column(c).Width(520).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, lucide.FolderPlus()).FontSize(18).TextColor(p.accent)
				ui.Text(c, "添加虚拟位置").FontSize(19).FontWeight(700).TextColor(p.text)
			})
			ui.Text(c, item.Title).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine().
				Tooltip(item.Title)
			ui.Text(c, "勾选表示直接放入该目录。父目录不会因子目录中的资料而自动勾选，原文件始终留在原位。").
				FontSize(12).TextColor(p.muted)
			if len(a.nodes) == 0 {
				ui.Box(c).AlignSelf(ui.Stretch).Padding(18).Radius(4).Background(p.chrome).
					Border(1, p.border).Center().Children(func() {
					ui.Text(c, "还没有虚拟目录，请先在左侧新建目录。").FontSize(12).TextColor(p.faint)
				})
			} else {
				textInput(c, &a.locationNodeQuery, "搜索虚拟目录", p, 34)
				visibleNodes := filterLocationNodes(a.nodes, a.locationNodeQuery)
				ui.Box(c).AlignSelf(ui.Stretch).Border(1, p.border).Radius(4).
					Background(p.panel).Children(func() {
					ui.Scroll(c).Height(320).Children(func() {
						ui.Column(c).AlignSelf(ui.Stretch).Padding(4).Gap(1).Children(func() {
							if len(visibleNodes) == 0 {
								ui.Text(c, "没有匹配的虚拟目录").FontSize(12).TextColor(p.faint).
									AlignSelf(ui.Center).Padding(18, 0)
							}
							for _, node := range visibleNodes {
								value := node
								checked := itemInNode(*item, value.ID)
								row := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).Height(34).
									Padding(0, 10, 0, 8+float32(value.Depth)*16).Radius(3).
									Background(conditionalColor(checked, p.selected, ui.Hex("#00000000"))).
									Cursor(ui.CursorPointer).Children(func() {
									ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(8).Children(func() {
										selectionMark(c, checked, p)
										ui.Icon(c, lucide.Folder()).FontSize(15).
											TextColor(conditionalColor(checked, p.accent, p.muted))
										ui.Text(c, value.Name).FontSize(12).
											FontWeight(boolInt(checked, 600, 450)).
											TextColor(conditionalColor(checked, p.accent, p.text)).
											SingleLine().Grow(1).Basis(0).MinWidth(0)
									})
								})
								if row.Clicked() {
									var err error
									if checked {
										err = a.backend.RemoveFromNode([]string{item.ID}, value.ID)
									} else {
										err = a.backend.AddToNode([]string{item.ID}, value.ID)
									}
									if err != nil {
										a.actionError(err)
										return
									}
									a.selectItem(item.ID)
									a.reload()
								}
							}
						})
					})
				})
			}
			ui.Row(c).Justify(ui.End).Children(func() {
				done := primaryButton(c, "完成", p)
				if done.Clicked() {
					a.locationModal = false
					a.locationNodeQuery = ""
				}
			})
		})
	})
}

func filterLocationNodes(nodes []library.VirtualNode, query string) []library.VirtualNode {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(terms) == 0 {
		return nodes
	}
	byID := make(map[int64]library.VirtualNode, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	included := map[int64]bool{}
	for _, node := range nodes {
		name := strings.ToLower(node.Name)
		matches := true
		for _, term := range terms {
			if !strings.Contains(name, term) {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		for current := node; current.ID > 0; {
			included[current.ID] = true
			parent, ok := byID[current.ParentID]
			if !ok || parent.ID == current.ID {
				break
			}
			current = parent
		}
	}
	result := make([]library.VirtualNode, 0, len(included))
	for _, node := range nodes {
		if included[node.ID] {
			result = append(result, node)
		}
	}
	return result
}

func (a *App) deleteNodeConfirm(c *ui.Context, p palette) {
	impact := a.deleteImpact
	name := a.virtualNodeName(a.deleteNodeID)
	title := "删除虚拟目录？"
	description := "这会删除该目录及其所有子目录。"
	if name != "" {
		title = "删除「" + name + "」？"
		description = "这会删除「" + name + "」及其全部子目录。"
	}
	ui.Modal(c, &a.deleteNode, func() {
		ui.Column(c).Width(500).MaxWidthPercent(100).Gap(13).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				iconBox := ui.Box(c).Size(30, 30).Radius(4).
					Background(p.danger.Mix(p.panel, 0.86)).Center()
				iconBox.Children(func() {
					ui.Icon(c, lucide.Trash2()).FontSize(16).TextColor(p.danger)
				})
				ui.Text(c, title).FontSize(19).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
			})
			ui.Text(c, description).FontSize(12).TextColor(p.muted)
			ui.Box(c).AlignSelf(ui.Stretch).Padding(12).Radius(4).Background(p.chrome).
				Border(1, p.border).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					impactRow(c, p, "删除目录节点", fmt.Sprintf("%d 个", impact.NodeCount))
					impactRow(c, p, "删除直接引用", fmt.Sprintf("%d 条", impact.LinkCount))
					impactRow(c, p, "涉及资料", fmt.Sprintf("%d 项", impact.ItemCount))
					impactRow(c, p, "仍在其他位置", fmt.Sprintf("%d 项", impact.RetainedItemCount))
				})
			})
			ui.Text(c, "原文件、资料条目和标签不会被删除。没有其他虚拟位置的资料只会从虚拟目录中消失。").
				FontSize(12).TextColor(p.muted)
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.deleteNode = false
					a.deleteNodeID = 0
					a.deleteImpact = library.NodeDeletionImpact{}
				}
				remove := dangerButton(c, fmt.Sprintf("删除 %d 个目录节点", impact.NodeCount), p)
				if remove.Clicked() {
					a.deleteNodeAndReload()
				}
			})
		})
	})
}

func (a *App) virtualNodeName(id int64) string {
	for _, node := range a.nodes {
		if node.ID == id {
			return node.Name
		}
	}
	return ""
}

func impactRow(c *ui.Context, p palette, label, value string) {
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(p.muted).Grow(1).Basis(0)
		ui.Text(c, value).FontSize(12).FontWeight(650).TextColor(p.text)
	})
}
