package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobeTheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"casebook/internal/library"
)

func (a *App) searchView(c *ui.Context, p palette) {
	ui.Row(c).Fill().Gap(12).Padding(12, 14, 14, 14).AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c, p, false)
		a.searchCenter(c, p, false)
		a.detailPanel(c, p)
	})
}

func (a *App) sidebar(c *ui.Context, p palette, organize bool) {
	panelElement := panel(c, p).Width(228).Shrink(0).Gap(4).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Basis(0)
			if organize {
				ui.Text(c, "整理视图").FontSize(13).FontWeight(650).TextColor(p.text)
			} else {
				ui.Text(c, "资料库").FontSize(13).FontWeight(650).TextColor(p.text)
			}
		})
		navRow(c, p, "全部资料", a.stats.Total, !organize && a.status == "" && a.missing == nil, func() {
			a.status = ""
			a.missing = nil
			a.reload()
		})
		navRow(c, p, "待整理", a.stats.Ready, organize && a.status == "" && a.missing == nil, func() {
			a.view = int(viewOrganize)
			a.status = ""
			a.missing = nil
			a.reload()
		})
		navRow(c, p, "处理失败", a.stats.Failed, a.status == library.StatusFailed, func() {
			a.status = library.StatusFailed
			a.missing = nil
			a.reload()
		})
		missing := true
		navRow(c, p, "缺失文件", a.stats.Missing, a.missing != nil && *a.missing, func() {
			a.missing = &missing
			a.status = ""
			a.reload()
		})

		ui.Box(c).Height(1).Background(p.border).Margin(8, 0)
		sectionLabel(c, "标签", p)
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(80).Children(func() {
			if len(a.tags) == 0 {
				ui.Text(c, "还没有标签").FontSize(12).TextColor(p.faint).Margin(6, 4)
			}
			for _, tag := range a.tags {
				value := tag.Name
				active := a.tagFilter == tag.Name
				row := ui.ButtonBase(c).Label(value).AlignSelf(ui.Stretch).Padding(6, 9).Radius(7).
					Background(conditionalColor(active, p.accentSoft, ui.Hex("#00000000"))).
					Cursor(ui.CursorPointer).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, value).FontSize(12).FontWeight(boolInt(active, 600, 450)).
							TextColor(conditionalColor(active, p.accent, p.muted)).SingleLine().Grow(1).Basis(0)
						ui.Text(c, fmt.Sprintf("%d", tag.Count)).FontSize(11).TextColor(p.faint)
					})
				})
				if row.Clicked() {
					if active {
						a.tagFilter = ""
					} else {
						a.tagFilter = tag.Name
					}
					a.reload()
				}
			}
		})
		manage := quietButton(c, "管理标签…", p)
		if manage.Clicked() {
			a.tagsModal = true
			a.managedTag = ""
		}

		ui.Box(c).Height(1).Background(p.border).Margin(6, 0)
		sectionLabel(c, "虚拟目录", p)
		ui.Scroll(c).Height(180).Shrink(0).Children(func() {
			if len(a.nodes) == 0 {
				ui.Text(c, "创建第一棵目录树").FontSize(12).TextColor(p.faint).Margin(6, 4)
			}
			for _, node := range a.nodes {
				value := node
				active := a.nodeFilter == node.ID
				row := ui.ButtonBase(c).Label(value.Name).AlignSelf(ui.Stretch).
					Padding(7, 8, 7, 10+float32(value.Depth)*15).Radius(7).
					Background(conditionalColor(active, p.accentSoft, ui.Hex("#00000000"))).
					Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, value.Name).FontSize(12).FontWeight(boolInt(active, 600, 450)).
						TextColor(conditionalColor(active, p.accent, p.text)).SingleLine()
				})
				if row.Clicked() {
					if active {
						a.nodeFilter = 0
						a.renameNodeName = ""
					} else {
						a.nodeFilter = node.ID
						a.renameNodeName = node.Name
					}
					a.reload()
				}
			}
		})
		ui.Box(c).Grow(1).Basis(0)
		if a.nodeFilter > 0 {
			ui.Row(c).Gap(4).Children(func() {
				input := field.Input(c, &a.renameNodeName, field.InputProps{Size: lobeTheme.Middle, Placeholder: "重命名目录"})
				input.Grow(1).Basis(0).Height(30)
				rename := quietButton(c, "改名", p)
				if rename.Clicked() {
					a.actionError(a.backend.RenameNode(a.nodeFilter, a.renameNodeName))
				}
				remove := quietButton(c, "删除", p)
				remove.TextColor(p.danger)
				if remove.Clicked() {
					a.deleteNode = true
				}
			})
		}
		input := field.Input(c, &a.nodeNameInput, field.InputProps{
			Size:        lobeTheme.Middle,
			Placeholder: virtualPlaceholder(a.nodeFilter),
		})
		input.Height(32)
		add := ui.ButtonBase(c).Label("新建虚拟目录").AlignSelf(ui.Stretch).Height(32).Radius(8).
			Background(p.panelSoft).Border(1, p.border).TextColor(p.text).Cursor(ui.CursorPointer)
		add.Children(func() {
			ui.Text(c, "＋ 新建虚拟目录").FontSize(12).FontWeight(550).TextColor(p.text)
		})
		if add.Clicked() {
			name := a.nodeNameInput
			id, err := a.backend.CreateNode(a.nodeFilter, name)
			if err == nil {
				a.nodeFilter = id
				a.nodeNameInput = ""
			}
			a.actionError(err)
		}
		ui.Text(c, "按住 ⌘ / Ctrl 可多选整理").FontSize(10).TextColor(p.faint).Margin(4, 2, 0, 2)
	})
	_ = panelElement
}

func navRow(c *ui.Context, p palette, label string, count int, active bool, action func()) {
	row := ui.ButtonBase(c).Label(label).AlignSelf(ui.Stretch).Padding(8, 10).Radius(8).
		Background(conditionalColor(active, p.accentSoft, ui.Hex("#00000000"))).Cursor(ui.CursorPointer).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(boolInt(active, 600, 450)).
					TextColor(conditionalColor(active, p.accent, p.text)).Grow(1).Basis(0)
				ui.Text(c, fmt.Sprintf("%d", count)).FontSize(11).TextColor(p.faint)
			})
		})
	if row.Clicked() {
		action()
	}
}

func (a *App) searchCenter(c *ui.Context, p palette, organize bool) {
	panel(c, p).Grow(1).Basis(0).MinWidth(320).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			title := "搜索资料"
			if organize {
				title = "整理资料"
			}
			ui.Text(c, title).FontSize(20).FontWeight(700).TextColor(p.text)
			ui.Box(c).Grow(1).Basis(0)
			ui.Text(c, fmt.Sprintf("找到 %d 项", a.total)).FontSize(12).TextColor(p.faint)
			clear := quietButton(c, "清除筛选", p)
			if clear.Clicked() {
				a.query = ""
				a.status = ""
				a.missing = nil
				a.kind = ""
				a.tagFilter = ""
				a.reload()
			}
		})
		input := field.Input(c, &a.query, field.InputProps{
			Size:        lobeTheme.Large,
			Placeholder: "搜索文件名、邮件主题、发件人、正文或 OCR 文字",
		})
		input.Margin(10, 0, 0, 0)
		if input.Changed() {
			a.reload()
		}
		if input.Submitted() {
			a.reload()
		}
		ui.Row(c).Gap(6).Wrap().Padding(8, 0, 10, 0).Children(func() {
			for _, option := range []struct {
				value string
				label string
			}{{"", "全部类型"}, {library.KindMSG, "邮件 .msg"}, {library.KindImage, "截图"}} {
				value := option
				active := a.kind == value.value
				button := badge(c, value.label, conditionalColor(active, p.accentSoft, p.panelSoft),
					conditionalColor(active, p.accent, p.muted))
				button.Cursor(ui.CursorPointer)
				if button.Clicked() {
					a.kind = value.value
					a.reload()
				}
			}
			if a.tagFilter != "" {
				badge(c, "标签："+a.tagFilter, p.accentSoft, p.accent)
			}
			for _, node := range a.nodes {
				if node.ID == a.nodeFilter {
					badge(c, "目录："+node.Name, p.accentSoft, p.accent)
				}
			}
		})
		ui.Box(c).Height(1).Background(p.border)
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			if len(a.results) == 0 {
				ui.Column(c).AlignSelf(ui.Stretch).Padding(50, 20).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "没有符合条件的资料").FontSize(15).FontWeight(600).TextColor(p.text)
					ui.Text(c, "可以调整关键词、标签、目录或文件类型。").FontSize(12).TextColor(p.faint)
				})
			}
			for _, item := range a.results {
				value := item
				a.resultRow(c, p, value, organize)
			}
		})
	})
}

func (a *App) resultRow(c *ui.Context, p palette, item library.Item, organize bool) {
	selected := a.selectedID == item.ID
	row := ui.ButtonBase(c).Label(item.Title).AlignSelf(ui.Stretch).Padding(11, 12).Radius(10).
		Background(conditionalColor(selected, p.accentSoft, p.panel)).Border(1, conditionalColor(selected, p.accent, p.border)).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Row(c).AlignItems(ui.Start).Gap(10).Children(func() {
			if organize {
				checked := checkboxPointer(a, item.ID)
				box := choice.Checkbox(c, checked, "", choice.CheckboxProps{})
				if box.Changed() {
					a.reload()
				}
			}
			glyph := "MSG"
			glyphColor := ui.Hex("#f2e5d2")
			if item.Kind == library.KindImage {
				glyph = "IMG"
				glyphColor = ui.Hex("#d9e9e6")
			}
			ui.Box(c).Size(38, 38).Radius(9).Background(conditionalColor(item.Kind == library.KindImage, p.accentSoft, p.panelSoft)).Center().Children(func() {
				ui.Text(c, glyph).FontSize(10).FontWeight(700).TextColor(conditionalColor(item.Kind == library.KindImage, p.accent, p.muted))
			})
			_ = glyphColor
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, item.Title).FontSize(13).FontWeight(650).TextColor(p.text).SingleLine().Grow(1).Basis(0)
					badge(c, statusLabel(item), statusBackground(item, p), statusForeground(item, p))
				})
				line := item.Snippet
				if line == "" {
					line = item.RelPath
				}
				ui.Text(c, line).FontSize(12).TextColor(p.muted).SingleLine()
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, item.RelPath).FontSize(10).TextColor(p.faint).SingleLine().Grow(1).Basis(0)
					for index, tag := range item.Tags {
						if index >= 2 {
							break
						}
						ui.Text(c, "#"+tag).FontSize(10).TextColor(p.accent)
					}
				})
			})
		})
	})
	if row.Clicked() {
		a.selectItem(item.ID)
	}
}

func statusLabel(item library.Item) string {
	if item.Missing {
		return "缺失"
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

func statusBackground(item library.Item, p palette) ui.Color {
	switch {
	case item.Missing || item.Status == library.StatusFailed:
		return p.panelSoft.Mix(p.danger, 0.18)
	case item.Status == library.StatusReady:
		return p.panelSoft.Mix(p.success, 0.18)
	default:
		return p.accentSoft
	}
}

func statusForeground(item library.Item, p palette) ui.Color {
	switch {
	case item.Missing || item.Status == library.StatusFailed:
		return p.danger
	case item.Status == library.StatusReady:
		return p.success
	default:
		return p.accent
	}
}

func conditionalColor(condition bool, yes, no ui.Color) ui.Color {
	if condition {
		return yes
	}
	return no
}

func virtualPlaceholder(parent int64) string {
	if parent > 0 {
		return "在所选目录下新建子目录"
	}
	return "新建一棵虚拟目录树"
}

func baseName(value string) string {
	return filepath.Base(filepath.FromSlash(value))
}

var _ = mygo.Shell.OpenPath
var _ = strings.TrimSpace
