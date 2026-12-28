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
	a.settingsWeChat = a.ocrInfo.WeChat.ConfiguredPath
	a.settingsPreview = a.ocrInfo
	a.settingsModal = true
}

func (a *App) settingsDialog(c *ui.Context, p palette) {
	ui.Modal(c, &a.settingsModal, func() {
		info := a.settingsPreview
		if len(info.Choices) == 0 {
			info = a.ocrInfo
		}
		ui.Column(c).Width(680).MaxWidthPercent(100).Gap(10).Padding(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
				ui.Icon(c, lucide.Settings()).FontSize(19).TextColor(p.accent)
				ui.Text(c, "设置").FontSize(20).FontWeight(700).TextColor(p.text).Grow(1).Basis(0)
				close := quietButton(c, "关闭", p)
				if close.Clicked() {
					a.settingsModal = false
				}
			})

			ui.Scroll(c).AlignSelf(ui.Stretch).MaxHeight(560).MinHeight(0).Shrink(1).Children(func() {
				ui.Column(c).AlignSelf(ui.Stretch).Gap(12).Padding(0, 4, 0, 0).Children(func() {
					sectionLabel(c, "OCR 引擎", p)
					ui.Text(c, "影响之后处理的图片。切换引擎不会自动覆盖已有 OCR 文本，可在应用后选择立即重新识别。").
						FontSize(12).TextColor(p.muted)

					for _, choice := range info.Choices {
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

					if info.WeChat.Supported {
						a.wechatLocationSection(c, p, info)
					}

					if len(info.Choices) > 1 {
						ui.Box(c).AlignSelf(ui.Stretch).Padding(10, 12).Radius(4).
							Background(p.chrome).Border(1, p.divider).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								icon := lucide.CircleCheck()
								color := p.success
								if !info.BridgeAvailable {
									icon = lucide.CircleAlert()
									color = p.warning
								}
								ui.Icon(c, icon).FontSize(15).TextColor(color)
								ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
									ui.Text(c, "桥接组件").FontSize(11).FontWeight(600).TextColor(p.text)
									ui.Text(c, info.BridgeDetail).FontSize(11).TextColor(p.muted)
								})
							})
						})
					}

					if info.ReidentifyCount > 0 {
						ui.Box(c).AlignSelf(ui.Stretch).Height(1).Background(p.divider)
						sectionLabel(c, "已有图片", p)
						from := strings.Join(info.DifferentEngines, "、")
						if from == "" {
							from = "其他 OCR 引擎"
						}
						ui.Text(c, fmt.Sprintf(
							"%d 张图片当前由 %s 识别；当前首选引擎是 %s。",
							info.ReidentifyCount, from, info.PreferredEngineName,
						)).FontSize(12).TextColor(p.text)
						ui.Text(c, "切换设置不会自动重跑；需要时可手动把已有图片交给当前首选引擎重新识别。").
							FontSize(11).TextColor(p.faint)
						differentDraft := a.settingsChanged()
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

				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				redetect := quietButton(c, "重新检测", p)
				if redetect.Clicked() {
					a.refreshSettingsPreview(true)
				}
				ui.Box(c).Grow(1).Basis(0)
				cancel := secondaryButton(c, "取消", p)
				if cancel.Clicked() {
					a.settingsModal = false
				}
				apply := primaryButton(c, "应用", p)
				canApply := a.settingsChanged()
				apply.Disabled(!canApply)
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
	nextWeChat := strings.TrimSpace(a.settingsWeChat)
	if err := a.backend.SetOCRSettings(nextMode, nextWeChat); err != nil {
		a.notify("无法保存 OCR 设置："+err.Error(), feedback.ToastError)
		return
	}
	if err := a.loadOCRInfo(); err != nil {
		a.notify("设置已保存，但无法读取 OCR 状态："+err.Error(), feedback.ToastError)
		a.settingsModal = false
		return
	}
	a.settingsMode = a.ocrInfo.Mode
	a.settingsWeChat = a.ocrInfo.WeChat.ConfiguredPath
	a.settingsPreview = a.ocrInfo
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
	a.notify("OCR 设置已保存", feedback.ToastSuccess)
}

func (a *App) settingsChanged() bool {
	return a.settingsMode != a.ocrInfo.Mode ||
		strings.TrimSpace(a.settingsWeChat) != strings.TrimSpace(a.ocrInfo.WeChat.ConfiguredPath)
}

func (a *App) refreshSettingsPreview(reportError bool) {
	info, err := a.backend.PreviewOCRSettings(a.settingsMode, a.settingsWeChat)
	if err != nil {
		if reportError {
			a.notify("重新检测失败："+err.Error(), feedback.ToastError)
		}
		return
	}
	a.settingsPreview = info
}

func (a *App) setSettingsWeChatPath(path string) {
	a.settingsWeChat = strings.TrimSpace(path)
	a.refreshSettingsPreview(true)
}

func (a *App) chooseWeChatSource(directory bool) {
	options := mygo.OpenDialogOptions{
		Parent: a.win,
		Title:  "选择微信快捷方式、程序或 WeChatOCR",
	}
	if directory {
		options.Title = "选择微信安装目录或自定义 OCR 运行包"
		options.ButtonLabel = "选择目录"
		options.Directory = true
	} else {
		options.ButtonLabel = "选择"
		options.Filters = []mygo.FileFilter{{
			Name:       "微信、WeChatOCR 或快捷方式",
			Extensions: []string{"lnk", "exe"},
		}}
	}
	paths, err := mygo.Dialog.Open(options)
	if err != nil {
		a.notify("无法打开选择窗口："+err.Error(), feedback.ToastError)
		return
	}
	if len(paths) > 0 {
		a.setSettingsWeChatPath(paths[0])
	}
}

func (a *App) wechatLocationSection(c *ui.Context, p palette, info library.OCRInfo) {
	status := info.WeChat
	sectionLabel(c, "微信 OCR 位置", p)
	ui.Text(c, "可以使用本机微信的 OCR 组件，也可以指定包含 WeChatOCR.exe、Model 和 mmmojo_64.dll 的自定义兼容运行包。").
		FontSize(11).TextColor(p.muted)
	ui.Text(c, "自定义目录可复用本机微信 3.x 的 mmmojo_64.dll；运行包不会随 Casebook 发布。").
		FontSize(10).TextColor(p.faint)

	statusBackground := p.warning.Mix(p.panel, 0.9)
	statusBorder := p.warning
	statusIcon := lucide.CircleAlert()
	statusColor := p.warning
	statusTitle := "未自动检测到微信 OCR"
	if status.Manual {
		statusTitle = "指定的 OCR 位置暂不可用"
	}
	if status.Available {
		statusBackground = p.success.Mix(p.panel, 0.9)
		statusBorder = p.success
		statusIcon = lucide.CircleCheck()
		statusColor = p.success
		statusTitle = "已检测到微信 OCR"
		if status.Custom {
			statusTitle = "已检测到自定义微信 OCR"
		}
	}
	ui.Box(c).AlignSelf(ui.Stretch).Padding(10, 12).Radius(4).
		Background(statusBackground).Border(1, statusBorder).Children(func() {
		ui.Row(c).AlignItems(ui.Start).Gap(9).Children(func() {
			ui.Icon(c, statusIcon).FontSize(16).TextColor(statusColor).Margin(1, 0, 0, 0)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, statusTitle).FontSize(12).FontWeight(650).TextColor(p.text)
				if status.Available {
					ui.Text(c, status.Version).FontSize(11).TextColor(p.text)
					if status.Custom {
						location := customWeChatLocation(status)
						if location != "" {
							ui.Text(c, "运行包："+location).FontSize(11).TextColor(p.muted).SingleLine().
								Tooltip(location)
						}
						if status.RuntimeDir != "" && !sameDisplayPath(status.RuntimeDir, location) {
							ui.Text(c, "运行组件："+status.RuntimeDir).FontSize(11).TextColor(p.muted).SingleLine().
								Tooltip(status.RuntimeDir)
						}
					} else {
						ui.Text(c, "运行目录："+status.RuntimeDir).FontSize(11).TextColor(p.muted).SingleLine().
							Tooltip(status.RuntimeDir)
					}
					source := status.Source
					if source != "" {
						ui.Text(c, "来源："+source).FontSize(10).TextColor(p.faint)
					}
				} else {
					detail := status.Detail
					if detail == "" {
						detail = "请拖入微信快捷方式，或选择 WeChatOCR.exe / 自定义 OCR 运行包目录。"
					}
					ui.Text(c, detail).FontSize(11).TextColor(p.muted)
				}
				configuredPath := status.ConfiguredPath
				if status.Available && status.Custom &&
					sameDisplayPath(configuredPath, customWeChatLocation(status)) {
					configuredPath = ""
				}
				if configuredPath != "" {
					ui.Text(c, "当前指定："+configuredPath).FontSize(10).TextColor(p.faint).
						SingleLine().Tooltip(configuredPath)
				}
			})
		})
	})

	drop := ui.ButtonBase(c).Label("微信 OCR 位置拖放区").AlignSelf(ui.Stretch).MinHeight(70).
		Padding(10, 12).Radius(4).Cursor(ui.CursorPointer)
	dragOver := drop.FileDragOver()
	dropped := drop.DroppedFiles()
	dropBackground := p.chrome
	dropBorder := p.border
	if dragOver {
		dropBackground = p.accentSoft
		dropBorder = p.accent
	}
	drop.Background(dropBackground).Border(1, dropBorder)
	drop.Children(func() {
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(10).Children(func() {
			iconBackground := conditionalColor(dragOver, p.accent, p.panel)
			iconColor := conditionalColor(dragOver, p.onAccent, p.accent)
			ui.Box(c).Size(32, 32).Shrink(0).Radius(4).Background(iconBackground).Center().Children(func() {
				ui.Icon(c, lucide.Upload()).FontSize(16).TextColor(iconColor)
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				dropTitle := "拖入微信快捷方式、WeChatOCR.exe 或运行包目录"
				dropHint := "自定义目录需包含 WeChatOCR.exe、Model 和 mmmojo_64.dll"
				if dragOver {
					dropTitle = "松开即可识别 OCR 位置"
					dropHint = "快捷方式只读取目标路径，不会运行它"
				}
				ui.Text(c, dropTitle).FontSize(12).FontWeight(600).TextColor(p.text)
				ui.Text(c, dropHint).FontSize(11).TextColor(p.muted)
			})
		})
	})
	if len(dropped) > 0 {
		a.setSettingsWeChatPath(dropped[0])
	}
	if drop.Clicked() {
		a.chooseWeChatSource(false)
	}

	ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
		chooseFile := secondaryButton(c, "选择快捷方式或程序…", p)
		if chooseFile.Clicked() {
			a.chooseWeChatSource(false)
		}
		chooseDirectory := secondaryButton(c, "选择目录或运行包…", p)
		if chooseDirectory.Clicked() {
			a.chooseWeChatSource(true)
		}
		if strings.TrimSpace(a.settingsWeChat) != "" {
			resetAutomatic := quietButton(c, "恢复自动检测", p)
			if resetAutomatic.Clicked() {
				a.setSettingsWeChatPath("")
			}
		}
	})
}

func customWeChatLocation(status ocr.WeChatStatus) string {
	if status.ModelDir != "" {
		return displayParentDir(status.ModelDir)
	}
	if status.OCRPath != "" {
		return displayParentDir(status.OCRPath)
	}
	return status.RuntimeDir
}

func displayParentDir(path string) string {
	index := strings.LastIndexAny(path, `/\`)
	if index <= 0 {
		return path
	}
	return path[:index]
}

func sameDisplayPath(left, right string) bool {
	left = strings.TrimRight(strings.TrimSpace(left), `/\`)
	right = strings.TrimRight(strings.TrimSpace(right), `/\`)
	return left != "" && strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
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
