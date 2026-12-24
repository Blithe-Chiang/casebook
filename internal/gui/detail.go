package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobeTheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"casebook/internal/library"
)

func (a *App) detailPanel(c *ui.Context, p palette) {
	panel(c, p).Width(340).Shrink(0).Children(func() {
		if a.selected == nil {
			ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Size(52, 52).Radius(14).Background(p.accentSoft).Center().Children(func() {
					ui.Text(c, "C").FontSize(20).FontWeight(750).TextColor(p.accent)
				})
				ui.Text(c, "选择一项资料查看详情").FontSize(14).FontWeight(600).TextColor(p.text)
				ui.Text(c, "截图会在这里显示原图与 OCR 文本；邮件显示安全提取的字段和正文。").FontSize(12).
					TextColor(p.faint).AlignSelf(ui.Center)
			})
			return
		}
		item := a.selected
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, item.Title).FontSize(16).FontWeight(700).TextColor(p.text).SingleLine().Grow(1).Basis(0)
			badge(c, statusLabel(*item), statusBackground(*item, p), statusForeground(*item, p))
		})
		meta := fmt.Sprintf("%s · %s", kindLabel(item.Kind), humanSize(item.Size))
		if !item.MailDate.IsZero() {
			meta += " · " + item.MailDate.Format("2006-01-02")
		}
		ui.Text(c, meta).FontSize(11).TextColor(p.faint).Margin(2, 0, 8, 0)

		if item.Kind == library.KindImage && a.preview != nil && a.previewID == item.ID {
			ui.Image(c, a.preview).AlignSelf(ui.Stretch).Height(210).Fit(ui.Contain).Radius(10).
				Background(p.panelSoft).Border(1, p.border)
		} else if item.Kind == library.KindImage {
			box := ui.Box(c).AlignSelf(ui.Stretch).Height(130).Radius(10).Background(p.panelSoft).Center()
			box.Children(func() {
				ui.Text(c, conditionalText(item.Missing, "原文件已缺失", "正在读取图片预览…")).FontSize(12).TextColor(p.faint)
			})
		}

		ui.Scroll(c).Grow(1).Basis(0).MinHeight(120).Margin(8, 0).Children(func() {
			if item.Sender != "" {
				ui.Text(c, "发件人").FontSize(11).FontWeight(600).TextColor(p.faint)
				ui.Text(c, item.Sender).FontSize(12).TextColor(p.text)
			}
			if item.Recipients != "" {
				ui.Text(c, "收件人").FontSize(11).FontWeight(600).TextColor(p.faint).Margin(8, 0, 0, 0)
				ui.Text(c, item.Recipients).FontSize(12).TextColor(p.text)
			}
			if item.Body != "" {
				ui.Text(c, "邮件正文").FontSize(11).FontWeight(600).TextColor(p.faint).Margin(10, 0, 4, 0)
				ui.Text(c, item.Body).FontSize(12).TextColor(p.text)
			}
			if item.OCRText != "" {
				ui.Text(c, "OCR 文本").FontSize(11).FontWeight(600).TextColor(p.faint).Margin(10, 0, 4, 0)
				ui.Text(c, item.OCRText).FontSize(12).TextColor(p.text)
			}
			if item.Attachments != "" {
				ui.Text(c, "附件文件名").FontSize(11).FontWeight(600).TextColor(p.faint).Margin(10, 0, 4, 0)
				ui.Text(c, item.Attachments).FontSize(12).TextColor(p.text)
			}
			if item.ErrorDetail != "" {
				ui.Box(c).AlignSelf(ui.Stretch).Padding(8, 10).Radius(8).
					Background(p.panelSoft.Mix(p.danger, 0.15)).Margin(10, 0, 0, 0).Children(func() {
					ui.Text(c, item.ErrorDetail).FontSize(12).TextColor(p.danger)
				})
			}
		})

		ui.Box(c).Height(1).Background(p.border).Margin(8, 0)
		ui.Text(c, "人工标签").FontSize(11).FontWeight(600).TextColor(p.faint)
		ui.Row(c).Gap(5).Wrap().Padding(6, 0, 4, 0).Children(func() {
			if len(item.Tags) == 0 {
				ui.Text(c, "暂无标签").FontSize(11).TextColor(p.faint)
			}
			for _, tag := range item.Tags {
				value := tag
				chip := ui.ButtonBase(c).Label(value).Padding(4, 7).Radius(999).Background(p.accentSoft).
					TextColor(p.accent).Cursor(ui.CursorPointer)
				chip.Children(func() {
					ui.Text(c, "# "+value+"  ×").FontSize(11).TextColor(p.accent)
				})
				if chip.Clicked() {
					a.actionError(a.backend.RemoveTag([]string{item.ID}, value))
					a.selectItem(item.ID)
				}
			}
		})
		tagInput := field.Input(c, &a.detailTagInput, field.InputProps{Size: lobeTheme.Middle, Placeholder: "添加标签，逗号分隔"})
		tagInput.Height(32)
		addTag := secondaryButton(c, "添加", p)
		addTag.AlignSelf(ui.End)
		if addTag.Clicked() {
			err := a.backend.AddTags([]string{item.ID}, splitTagInput(a.detailTagInput))
			if err == nil {
				a.detailTagInput = ""
			}
			a.actionError(err)
			a.selectItem(item.ID)
		}

		ui.Box(c).Height(1).Background(p.border).Margin(8, 0)
		ui.Text(c, "位于虚拟目录").FontSize(11).FontWeight(600).TextColor(p.faint)
		if len(item.Locations) == 0 {
			ui.Text(c, "尚未放入虚拟目录").FontSize(12).TextColor(p.faint).Margin(5, 0)
		}
		for _, location := range item.Locations {
			ui.Text(c, "▸ "+location).FontSize(12).TextColor(p.text).Margin(5, 0)
		}
		if a.nodeFilter > 0 {
			add := secondaryButton(c, "加入当前虚拟目录", p)
			if add.Clicked() {
				a.actionError(a.backend.AddToNode([]string{item.ID}, a.nodeFilter))
				a.selectItem(item.ID)
			}
		}

		ui.Box(c).Height(1).Background(p.border).Margin(8, 0)
		ui.Text(c, filepath.FromSlash(item.RelPath)).FontSize(10).TextColor(p.faint).SingleLine()
		ui.Row(c).Gap(8).Margin(6, 0, 0, 0).Children(func() {
			if item.Status == library.StatusFailed {
				retry := secondaryButton(c, "重试处理", p)
				if retry.Clicked() {
					a.actionError(a.backend.Retry(item.ID))
				}
			}
			ui.Box(c).Grow(1).Basis(0)
			open := primaryButton(c, "打开原文件", p)
			open.Disabled(item.Missing)
			if open.Clicked() {
				path := filepath.Join(a.backend.CurrentRoot(), filepath.FromSlash(item.RelPath))
				if err := mygo.Shell.OpenPath(path); err != nil {
					a.notify("无法交给系统程序打开原文件", feedback.ToastError)
				}
			}
		})
	})
}

func kindLabel(kind string) string {
	if kind == library.KindMSG {
		return "Outlook 邮件"
	}
	return "截图"
}

func humanSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/float64(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(size)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func conditionalText(condition bool, yes, no string) string {
	if condition {
		return yes
	}
	return no
}

var _ = strings.TrimSpace
