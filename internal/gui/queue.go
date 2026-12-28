package gui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"casebook/internal/library"
)

func (a *App) queueView(c *ui.Context, p palette) {
	paused := a.backend.Paused()
	scanLabel, scanColor, scanTip := scanHealthPresentation(a.scanHealth, a.scanning, p, time.Now())
	ui.Column(c).Fill().Background(p.panel).Children(func() {
		ui.Row(c).Shrink(0).Padding(16, 18, 14, 16).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, "处理队列").FontSize(18).FontWeight(680).TextColor(p.text)
				ui.Text(c, "后台任务不会阻塞已有索引；退出后可从未完成位置恢复。").
					FontSize(11).TextColor(p.faint)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(scanColor)
					ui.Text(c, scanLabel).FontSize(11).TextColor(scanColor).Tooltip(scanTip)
				})
			})
			rescan := secondaryButton(c, "立即重新扫描", p)
			rescan.Disabled(a.scanning)
			if rescan.Clicked() {
				a.rescanLibrary()
			}
			pauseLabel := "暂停后台处理"
			if paused {
				pauseLabel = "继续后台处理"
			}
			hasWork := a.stats.Processing > 0 || a.stats.Queued > 0
			pause := secondaryButton(c, pauseLabel, p)
			pause.Disabled(!paused && !hasWork)
			if !paused && !hasWork {
				pause.Tooltip("当前没有需要自动处理的任务")
			} else if paused {
				pause.Tooltip("恢复后将继续处理等待中的文件")
			} else {
				pause.Tooltip("正在处理的任务会完成，其余任务将保留到恢复后")
			}
			if pause.Clicked() {
				a.backend.SetPaused(!a.backend.Paused())
				a.reload()
			}
		})
		horizontalRule(c, p)
		ui.Row(c).Height(58).Shrink(0).Background(p.chrome).Children(func() {
			queueSummary(c, p, "已索引", a.stats.Ready, p.success)
			verticalRule(c, p)
			queueSummary(c, p, "正在处理", a.stats.Processing, p.accent)
			verticalRule(c, p)
			queueSummary(c, p, "等待处理", a.stats.Queued, p.warning)
			verticalRule(c, p)
			queueSummary(c, p, "需要处理", a.stats.Failed+a.stats.RefreshFailed+a.stats.Missing, p.danger)
		})
		horizontalRule(c, p)
		if len(a.queueItems) == 0 {
			title, description := queueEmptyCopy(paused)
			icon := lucide.CircleCheck()
			if paused {
				icon = lucide.PauseCircle()
			}
			ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, icon).FontSize(28).TextColor(p.faint)
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.text)
				ui.Text(c, description).FontSize(12).TextColor(p.faint)
			})
		} else {
			a.queueTable(c, p)
		}
	})
}

func queueEmptyCopy(paused bool) (string, string) {
	if paused {
		return "自动处理已暂停",
			"新发现的 .msg 和截图会留在等待状态；点击“继续后台处理”即可恢复。"
	}
	return "后台队列是空的",
		"把 .msg 或截图放进资料库，Casebook 会自动发现并处理。"
}

func queueSummary(c *ui.Context, p palette, label string, value int, color ui.Color) {
	ui.Column(c).Grow(1).Basis(0).Justify(ui.Center).PaddingX(16).Gap(1).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(color)
			ui.Text(c, fmt.Sprintf("%d", value)).FontSize(18).FontWeight(650).TextColor(p.text)
		})
		ui.Text(c, label).FontSize(11).TextColor(p.muted)
	})
}

func (a *App) queueTable(c *ui.Context, p palette) {
	columns := []ui.TableColumn{
		{Title: "类型", ID: "type", Width: 86, Fixed: true},
		{Title: "名称 / 状态信息", ID: "title", MinWidth: 220, Fixed: true},
		{Title: "状态", ID: "status", Width: 100, Fixed: true},
		{Title: "操作", ID: "actions", Width: 116, Fixed: true},
	}
	a.queueList.Key = func(row int) any { return a.queueItems[row].ID }
	a.queueList.Label = func(row int) string { return a.queueItems[row].Title }
	a.queueList.Selected = nil
	a.queueList.Selection = nil
	a.queueList.RowHeight = 46
	ui.Table(c, &a.queueList, columns, len(a.queueItems), func(row, col int) {
		item := a.queueItems[row]
		switch col {
		case 0:
			resultTypeCell(c, p, item)
		case 1:
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, item.Title).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine()
				detail := item.RelPath
				if item.ErrorDetail != "" {
					detail = item.ErrorDetail
				} else if item.RefreshDetail != "" {
					detail = item.RefreshDetail
				}
				ui.Text(c, detail).FontSize(11).TextColor(p.faint).SingleLine().Tooltip(detail)
			})
		case 2:
			resultStatusCell(c, p, item)
		case 3:
			ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
				if item.Status == library.StatusFailed {
					retry := quietButton(c, "重试", p)
					if retry.Clicked() {
						a.actionError(a.backend.Retry(item.ID))
					}
				} else if item.RefreshStatus == library.StatusFailed {
					retry := quietButton(c, "重试", p)
					if retry.Clicked() {
						a.actionError(a.backend.ReidentifyImage(item.ID))
					}
				}
				view := quietButton(c, "查看", p)
				if view.Clicked() {
					a.showItemFromQueue(item.ID)
				}
			})
		}
	}).Grow(1).Basis(0).MinHeight(0).Background(p.panel)
}

func (a *App) showItemFromQueue(id string) {
	a.view = int(viewSearch)
	a.batchMode = false
	a.query = ""
	a.status = ""
	a.missing = nil
	a.kind = ""
	a.tagFilter = ""
	a.nodeFilter = 0
	a.unorganized = false
	a.dateFrom = time.Time{}
	a.dateTo = time.Time{}
	a.datePreset = ""
	a.dateOpen = false
	a.dateDraftFrom = time.Time{}
	a.dateDraftTo = time.Time{}
	a.resultIndex = -1
	a.clearBulkSelection()
	a.selectedID = id
	a.reload()
	a.selectItem(id)
}
