package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"casebook/internal/library"
)

func (a *App) refreshOCRInfo() {
	_ = a.loadOCRInfo()
}

func (a *App) loadOCRInfo() error {
	if a.backend.CurrentRoot() == "" {
		a.ocrInfo = library.OCRInfo{}
		return nil
	}
	info, err := a.backend.OCRInfo()
	if err != nil {
		return err
	}
	a.ocrInfo = info
	return nil
}

func (a *App) openSettings() {
	if err := a.loadOCRInfo(); err != nil {
		a.notify("无法读取 OCR 设置："+err.Error(), feedback.ToastError)
		return
	}
	a.settingsMode = a.ocrInfo.Mode
	a.settingsModal = true
}

func (a *App) settingsDialog(c *ui.Context, p palette) {
	ui.Modal(c, &a.settingsModal, func() {
		ui.Column(c).Width(660).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				ui.Icon(c, lucide.Settings()).FontSize(19).TextColor(p.accent)
				ui.Text(c, "设置").FontSize(20).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
				close := quietButton(c, "关闭", p)
				if close.Clicked() {
					a.settingsModal = false
				}
			})

			sectionLabel(c, "OCR 引擎", p)
			ui.Text(c, "影响之后处理的图片。切换引擎不会自动覆盖已有 OCR 文本，可在应用后选择立即重新识别。").
				FontSize(12).TextColor(p.muted)

			for _, choice := range a.ocrInfo.Choices {
				value := choice
				selected := a.settingsMode == value.Mode
				foreground := conditionalColor(selected, p.accent, p.text)
				if !value.Available {
					foreground = p.faint
				}
				option := ui.ButtonBase(c).Label(value.Title).AlignSelf(ui.Stretch).
					Height(62).Padding(9, 12).Radius(4).
					Background(conditionalColor(selected, p.selected, p.panel)).
					Border(1, conditionalColor(selected, p.accent, p.border)).
					Cursor(ui.CursorPointer)
				option.Disabled(!value.Available)
				if !value.Available {
					option.Tooltip("当前不可用")
				}
				option.Children(func() {
					ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(10).Children(func() {
						selectionMark(c, selected, p)
						ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
								ui.Text(c, value.Title).FontSize(13).FontWeight(600).TextColor(foreground)
								if !value.Available {
									ui.Text(c, "不可用").FontSize(10).FontWeight(600).TextColor(p.faint).
										PaddingX(5).PaddingY(1).Radius(3).Background(p.chrome)
								}
							})
							ui.Text(c, value.Description).FontSize(11).TextColor(p.faint)
						})
					})
				})
				if option.Clicked() && value.Available {
					a.settingsMode = value.Mode
				}
			}

			if len(a.ocrInfo.Choices) > 1 {
				ui.Box(c).AlignSelf(ui.Stretch).Padding(10, 12).Radius(4).
					Background(p.chrome).Border(1, p.divider).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						icon := lucide.CircleCheck()
						color := p.success
						if !a.ocrInfo.BridgeAvailable {
							icon = lucide.CircleAlert()
							color = p.warning
						}
						ui.Icon(c, icon).FontSize(15).TextColor(color)
						ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
							ui.Text(c, "桥接组件").FontSize(11).FontWeight(600).TextColor(p.text)
							ui.Text(c, a.ocrInfo.BridgeDetail).FontSize(11).TextColor(p.muted)
						})
					})
				})
			}

			if a.ocrInfo.ReidentifyCount > 0 {
				ui.Box(c).AlignSelf(ui.Stretch).Height(1).Background(p.divider)
				sectionLabel(c, "已有图片", p)
				from := strings.Join(a.ocrInfo.DifferentEngines, "、")
				if from == "" {
					from = "其他 OCR 引擎"
				}
				ui.Text(c, fmt.Sprintf(
					"%d 张图片当前由 %s 识别；当前首选引擎是 %s。",
					a.ocrInfo.ReidentifyCount, from, a.ocrInfo.PreferredEngineName,
				)).FontSize(12).TextColor(p.text)
				ui.Text(c, "切换设置不会自动重跑；需要时可手动把已有图片交给当前首选引擎重新识别。").
					FontSize(11).TextColor(p.faint)
				differentDraft := a.settingsMode != a.ocrInfo.Mode
				reidentify := secondaryButton(c, "重新识别这些图片", p)
				reidentify.AlignSelf(ui.Start)
				reidentify.Disabled(differentDraft)
				if differentDraft {
					reidentify.Tooltip("请先应用当前 OCR 设置")
				}
				if reidentify.Clicked() {
					a.applyOCRSettings(false)
				}
			}

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				redetect := quietButton(c, "重新检测", p)
				if redetect.Clicked() {
					if err := a.loadOCRInfo(); err != nil {
						a.notify("重新检测失败："+err.Error(), feedback.ToastError)
					} else {
						a.settingsMode = a.ocrInfo.Mode
					}
				}
				ui.Box(c).Grow(1).Basis(0)
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.settingsModal = false
				}
				apply := primaryButton(c, "应用", p)
				apply.Disabled(a.settingsMode == a.ocrInfo.Mode)
				if apply.Clicked() {
					a.applyOCRSettings(true)
				}
			})
		})
	})
}

func (a *App) applyOCRSettings(promptForExisting bool) {
	previousMode := a.ocrInfo.Mode
	nextMode := a.settingsMode
	if err := a.backend.SetOCRSettings(nextMode); err != nil {
		a.notify("无法保存 OCR 设置："+err.Error(), feedback.ToastError)
		return
	}
	if err := a.loadOCRInfo(); err != nil {
		a.notify("设置已保存，但无法读取 OCR 状态："+err.Error(), feedback.ToastError)
		a.settingsModal = false
		return
	}
	a.settingsMode = a.ocrInfo.Mode
	a.settingsModal = false
	if promptForExisting && previousMode != nextMode && a.ocrInfo.ReidentifyCount > 0 {
		a.reidentifyImpact = library.OCRReidentifyImpact{
			Count:       a.ocrInfo.ReidentifyCount,
			FromEngines: append([]string(nil), a.ocrInfo.DifferentEngines...),
			ToEngine:    a.ocrInfo.PreferredEngineName,
		}
		a.reidentifyModal = true
		return
	}
	if !promptForExisting && a.ocrInfo.ReidentifyCount > 0 {
		a.startReidentify()
		return
	}
	a.notify("OCR 引擎设置已保存", feedback.ToastSuccess)
}

func (a *App) reidentifyDialog(c *ui.Context, p palette) {
	impact := a.reidentifyImpact
	from := strings.Join(impact.FromEngines, "、")
	if from == "" {
		from = "其他 OCR 引擎"
	}
	ui.Modal(c, &a.reidentifyModal, func() {
		ui.Column(c).Width(540).MaxWidthPercent(100).Gap(12).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				iconBox := ui.Box(c).Size(30, 30).Radius(4).
					Background(p.accentSoft).Center()
				iconBox.Children(func() {
					ui.Icon(c, lucide.ScanText()).FontSize(16).TextColor(p.accent)
				})
				ui.Text(c, "重新识别已有图片？").FontSize(19).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
			})
			ui.Text(c, fmt.Sprintf("%d 张图片当前由 %s 识别。", impact.Count, from)).
				FontSize(13).TextColor(p.text)
			ui.Text(c, fmt.Sprintf(
				"新的设置只影响之后处理的图片，现有 OCR 文本不会被自动覆盖。是否立即改用 %s 重新识别？",
				impact.ToEngine,
			)).FontSize(12).TextColor(p.muted)
			ui.Text(c, "仅用于新图片不会重跑现有内容；之后仍可在设置中重新识别。识别期间现有文本仍可搜索，新结果成功后才替换索引。").
				FontSize(11).TextColor(p.faint)
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				later := secondaryButton(c, "仅用于新图片", p)
				if later.Clicked() {
					a.reidentifyModal = false
				}
				runNow := primaryButton(c, "立即重新识别", p)
				if runNow.Clicked() {
					a.startReidentify()
				}
			})
		})
	})
}

func (a *App) startReidentify() {
	a.reidentifyModal = false
	impact, err := a.backend.ReidentifyImages()
	if err != nil {
		a.notify("无法开始重新识别："+err.Error(), feedback.ToastError)
		return
	}
	a.refreshOCRInfo()
	a.reload()
	if impact.Count == 0 {
		a.notify("没有需要重新识别的图片", feedback.ToastSuccess)
		return
	}
	a.notify(fmt.Sprintf("已将 %d 张图片加入重新识别队列", impact.Count), feedback.ToastSuccess)
}
