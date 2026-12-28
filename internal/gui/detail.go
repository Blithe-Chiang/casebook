package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"casebook/internal/library"
	"casebook/internal/ocr"
)

func (a *App) detailPanel(c *ui.Context, p palette) {
	ui.Column(c).Width(detailWidth).Shrink(0).AlignSelf(ui.Stretch).Background(p.panel).Children(func() {
		ui.Row(c).Height(40).Shrink(0).PaddingX(14).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "详情").FontSize(12).FontWeight(650).TextColor(p.muted).Grow(1).Basis(0)
			close := ui.ButtonBase(c).Label("隐藏详情").Height(28).Width(28).Radius(3).
				Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Tooltip("隐藏详情")
			close.Children(func() {
				ui.Icon(c, lucide.X()).FontSize(15).TextColor(p.muted)
			})
			if close.Clicked() {
				a.detailOpen = false
			}
		})
		horizontalRule(c, p)
		if a.selected == nil {
			ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.Center).PaddingX(36).Gap(8).Children(func() {
				ui.Icon(c, lucide.PanelRightOpen()).FontSize(30).TextColor(p.faint)
				ui.Text(c, "选择一项资料查看详情").FontSize(14).FontWeight(600).TextColor(p.text)
				ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, "邮件显示发件人、正文和附件；").FontSize(12).TextColor(p.faint)
					ui.Text(c, "截图显示预览与 OCR 文本。").FontSize(12).TextColor(p.faint)
				})
			})
			return
		}

		item := a.selected
		ui.Row(c).Height(44).Shrink(0).PaddingX(14).AlignItems(ui.Center).Gap(8).Children(func() {
			open := primaryButton(c, "打开原文件", p)
			open.Disabled(item.Missing)
			if open.Clicked() {
				a.openItem(*item)
			}
			canReidentify := item.Kind == library.KindImage &&
				item.Status == library.StatusReady &&
				!item.Missing &&
				item.RefreshStatus != library.StatusQueued &&
				item.RefreshStatus != library.StatusProcessing
			if canReidentify {
				label := "重新识别"
				if item.RefreshStatus == library.StatusFailed {
					label = "重试重新识别"
				}
				reidentify := secondaryButton(c, label, p)
				reidentify.Tooltip("使用当前首选 OCR 引擎重新识别这张图片；成功后才替换现有文本")
				if reidentify.Clicked() {
					err := a.backend.ReidentifyImage(item.ID)
					if err == nil {
						a.notify("已加入重新识别队列", feedback.ToastSuccess)
						a.refreshOCRInfo()
					}
					a.actionError(err)
				}
			}
			if item.Status == library.StatusFailed {
				retry := secondaryButton(c, "重试处理", p)
				if retry.Clicked() {
					a.actionError(a.backend.Retry(item.ID))
				}
			}
			ui.Box(c).Grow(1).Basis(0)
			ui.Icon(c, statusIcon(*item)).FontSize(15).TextColor(statusColor(*item, p))
			ui.Text(c, statusLabel(*item)).FontSize(11).TextColor(statusColor(*item, p))
		})
		horizontalRule(c, p)

		ui.Column(c).Shrink(0).AlignSelf(ui.Stretch).Padding(16, 16, 12, 16).Gap(10).Children(func() {
			ui.Text(c, item.Title).FontSize(18).FontWeight(650).TextColor(p.text)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				kindIcon := lucide.Mail()
				if item.Kind == library.KindImage {
					kindIcon = lucide.Image()
				}
				ui.Icon(c, kindIcon).FontSize(14).TextColor(p.faint)
				ui.Text(c, detailMeta(*item)).FontSize(11).TextColor(p.faint)
			})
			if item.Kind == library.KindImage && item.OCREngine != "" {
				detailInfoRow(c, p, "OCR 引擎", ocrSourceLabel(*item))
			}
		})
		horizontalRule(c, p)

		ui.Scroll(c).AlignSelf(ui.Stretch).Shrink(0).MaxHeight(260).Children(func() {
			ui.Column(c).AlignSelf(ui.Stretch).Padding(10, 16, 10, 16).Gap(8).Children(func() {
				sectionLabel(c, "整理信息", p)
				ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
					ui.Text(c, "人工标签").FontSize(11).FontWeight(600).TextColor(p.muted).
						Width(78).Shrink(0)
					ui.Row(c).Grow(1).Basis(0).Gap(5).Wrap().Children(func() {
						if len(item.Tags) == 0 {
							ui.Text(c, "暂无标签").FontSize(12).TextColor(p.faint)
						}
						for _, tag := range item.Tags {
							value := tag
							var remove ui.Element
							ui.Row(c).Height(26).AlignItems(ui.Center).Radius(3).
								Background(p.accentSoft).Children(func() {
								ui.Text(c, "# "+value).FontSize(11).TextColor(p.accent).
									Padding(0, 4, 0, 8)
								remove = ui.ButtonBase(c).Label("移除标签 " + value).Height(26).Width(24).
									Padding(0).Radius(3).Background(ui.Hex("#00000000")).
									Cursor(ui.CursorPointer).Tooltip("移除标签")
								remove.Children(func() {
									ui.Icon(c, lucide.X()).FontSize(12).TextColor(p.accent)
								})
							})
							if remove.Clicked() {
								a.removeTagsFromItems([]library.Item{*item}, []string{value})
							}
						}
					})
				})
				ui.Row(c).Gap(6).Children(func() {
					input := textInput(c, &a.detailTagInput, "添加标签，逗号分隔", p, 32)
					input.Grow(1).Basis(0)
					addTag := secondaryButton(c, "添加", p)
					if addTag.Clicked() || input.Submitted() {
						err := a.backend.AddTags([]string{item.ID}, splitTagInput(a.detailTagInput))
						if err == nil {
							a.detailTagInput = ""
						}
						a.actionError(err)
					}
				})

				detailDivider(c, p)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, fmt.Sprintf("虚拟位置（%d）", len(item.Locations))).FontSize(11).
						FontWeight(600).TextColor(p.muted).Width(78).Shrink(0)
					if len(item.Locations) == 0 {
						ui.Text(c, "尚未放入虚拟目录").FontSize(12).TextColor(p.faint).
							Grow(1).Basis(0)
					} else {
						ui.Box(c).Grow(1).Basis(0)
					}
					add := secondaryButton(c, "添加…", p)
					add.Tooltip("添加虚拟位置")
					if add.Clicked() {
						a.locationNodeQuery = ""
						a.locationModal = true
					}
				})
				for _, location := range item.Locations {
					value := location
					ui.Row(c).AlignItems(ui.Center).Gap(7).Padding(0, 0, 0, 86).Children(func() {
						ui.Icon(c, lucide.Folder()).FontSize(14).TextColor(p.muted)
						ui.Text(c, value.Path).FontSize(12).TextColor(p.text).SingleLine().
							Grow(1).Basis(0).MinWidth(0).Tooltip(value.Path)
						remove := quietButton(c, "移除", p)
						remove.Tooltip("仅从此虚拟位置移除")
						if remove.Clicked() {
							a.toggleNodeForItems([]library.Item{*item}, library.VirtualNode{
								ID: value.NodeID, Name: value.Path,
							}, true)
						}
					})
				}

				detailDivider(c, p)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "资料库内路径").FontSize(11).FontWeight(600).TextColor(p.muted).
						Width(78).Shrink(0)
					ui.Text(c, filepath.FromSlash(item.RelPath)).FontSize(11).TextColor(p.faint).
						SingleLine().Grow(1).Basis(0).MinWidth(0).
						Tooltip(filepath.FromSlash(item.RelPath))
				})
			})
		})
		horizontalRule(c, p)

		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).AlignSelf(ui.Stretch).Padding(16, 16, 20, 16).Gap(12).Children(func() {
				if item.ErrorDetail != "" {
					ui.Box(c).AlignSelf(ui.Stretch).Padding(10, 12).Radius(3).
						Background(p.danger.Mix(p.panel, 0.86)).Children(func() {
						ui.Text(c, item.ErrorDetail).FontSize(12).TextColor(p.danger)
					})
				}
				if item.RefreshDetail != "" {
					ui.Box(c).AlignSelf(ui.Stretch).Padding(10, 12).Radius(3).
						Background(p.warning.Mix(p.panel, 0.88)).Children(func() {
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "重新识别失败").FontSize(11).FontWeight(650).TextColor(p.warning)
							ui.Text(c, item.RefreshDetail+"；当前仍保留上一次成功的 OCR 文本。").
								FontSize(12).TextColor(p.text)
						})
					})
				}

				if item.Sender != "" || item.Recipients != "" {
					detailDivider(c, p)
					ui.Column(c).Gap(7).Children(func() {
						if item.Sender != "" {
							detailInfoRow(c, p, "发件人", item.Sender)
						}
						if item.Recipients != "" {
							detailInfoRow(c, p, "收件人", item.Recipients)
						}
					})
				}

				if item.Kind == library.KindImage && a.previewState == previewReady &&
					a.preview != nil && a.previewID == item.ID {
					ui.Box(c).AlignSelf(ui.Stretch).Height(220).Padding(8).Radius(3).
						Background(p.bg).Border(1, p.divider).Children(func() {
						ui.Image(c, a.preview).Fill().Fit(ui.Contain)
					})
				} else if item.Kind == library.KindImage && a.previewState == previewFailed {
					message := a.previewError
					if message == "" {
						message = "无法生成图片预览"
					}
					ui.Column(c).AlignSelf(ui.Stretch).Height(154).AlignItems(ui.Center).
						Justify(ui.Center).Gap(8).Padding(14).Radius(3).Background(p.bg).
						Border(1, p.divider).Children(func() {
						ui.Icon(c, lucide.ImageOff()).FontSize(24).TextColor(p.faint)
						ui.Text(c, message).FontSize(12).TextColor(p.muted).
							AlignSelf(ui.Center).TextAlign(ui.Center)
						if !item.Missing {
							open := secondaryButton(c, "用系统程序打开", p)
							open.Height(28)
							open.Tooltip("交给系统默认程序打开原文件")
							if open.Clicked() {
								a.openItem(*item)
							}
						}
					})
				} else if item.Kind == library.KindImage {
					ui.Box(c).AlignSelf(ui.Stretch).Height(130).Radius(3).Background(p.bg).
						Border(1, p.divider).Center().Children(func() {
						ui.Text(c, conditionalText(item.Missing, "原文件已缺失", "正在读取图片预览…")).
							FontSize(12).TextColor(p.faint)
					})
				}

				if item.Body != "" || item.OCRText != "" || item.Attachments != "" {
					detailDivider(c, p)
					if item.Body != "" {
						detailTextSection(c, p, "邮件正文", item.Body)
					}
					if item.OCRText != "" {
						detailTextSection(c, p, "OCR 文本", item.OCRText)
					}
					if item.Attachments != "" {
						detailTextSection(c, p, "附件文件名", item.Attachments)
					}
				}
			})
		})
	})
}

func (a *App) openItem(item library.Item) {
	if item.Missing {
		a.notify("原文件已缺失，无法打开", feedback.ToastError)
		return
	}
	path := filepath.Join(a.backend.CurrentRoot(), filepath.FromSlash(item.RelPath))
	if err := mygo.Shell.OpenPath(path); err != nil {
		a.notify("无法交给系统程序打开原文件", feedback.ToastError)
	}
}

func detailDivider(c *ui.Context, p palette) {
	ui.Box(c).AlignSelf(ui.Stretch).Height(1).Background(p.divider)
}

func detailInfoRow(c *ui.Context, p palette, label, value string) {
	ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(p.faint).Width(54).Shrink(0)
		ui.Text(c, value).FontSize(12).TextColor(p.text).Grow(1).Basis(0)
	})
}

func detailTextSection(c *ui.Context, p palette, label, value string) {
	ui.Column(c).Gap(5).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(p.muted)
		ui.Text(c, value).FontSize(13).TextColor(p.text)
	})
}

func detailMeta(item library.Item) string {
	parts := []string{kindLabel(item.Kind), humanSize(item.Size)}
	if !item.MailDate.IsZero() {
		parts = append(parts, item.MailDate.Format("2006-01-02"))
	}
	return strings.Join(parts, " · ")
}

func ocrSourceLabel(item library.Item) string {
	switch item.OCREngine {
	case ocr.EngineWindowsOCR:
		return "Windows 自带 OCR"
	case ocr.EngineWeChatOCR:
		if item.OCRVersion != "" {
			return "微信 OCR · " + item.OCRVersion
		}
		return "微信 OCR"
	case ocr.EngineAppleVision:
		return "macOS 系统文字识别"
	case ocr.EngineUnsupported:
		return "系统 OCR"
	default:
		if item.OCREngine != "" {
			return item.OCREngine
		}
		return "尚未记录"
	}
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
