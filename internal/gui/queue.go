package gui

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"casebook/internal/library"
)

func (a *App) queueView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Gap(12).Padding(16, 22, 18, 22).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, "处理队列").FontSize(22).FontWeight(720).TextColor(p.text)
				ui.Text(c, "后台任务不会阻塞已有索引；退出后可从未完成位置恢复。").FontSize(12).TextColor(p.faint)
			})
			pauseLabel := "暂停后台处理"
			if a.backend.Paused() {
				pauseLabel = "继续后台处理"
			}
			pause := secondaryButton(c, pauseLabel, p)
			if pause.Clicked() {
				a.backend.SetPaused(!a.backend.Paused())
			}
		})

		ui.Row(c).Gap(12).Children(func() {
			statCard(c, p, "已索引可用", fmt.Sprintf("%d", a.stats.Ready), fmt.Sprintf("共 %d 项", a.stats.Total), p.success)
			statCard(c, p, "正在处理", fmt.Sprintf("%d", a.stats.Processing), "独立 worker 进程", p.accent)
			statCard(c, p, "等待处理", fmt.Sprintf("%d", a.stats.Queued), "可暂停并恢复", p.accent)
			statCard(c, p, "需要处理", fmt.Sprintf("%d", a.stats.Failed+a.stats.Missing), "失败或缺失", p.danger)
		})

		panel(c, p).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "处理明细").FontSize(16).FontWeight(680).TextColor(p.text)
				ui.Box(c).Grow(1).Basis(0)
				ui.Text(c, fmt.Sprintf("邮件 %d · 截图 %d", a.stats.MSG, a.stats.Image)).FontSize(12).TextColor(p.faint)
			})
			ui.Box(c).Height(1).Background(p.border).Margin(10, 0)
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				if len(a.queueItems) == 0 && a.stats.Missing == 0 {
					ui.Column(c).AlignSelf(ui.Stretch).Padding(60, 20).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, "后台队列是空的").FontSize(15).FontWeight(650).TextColor(p.text)
						ui.Text(c, "把 .msg 或截图放进资料库，Casebook 会自动发现并处理。").FontSize(12).TextColor(p.faint)
					})
				}
				for _, item := range a.queueItems {
					a.queueRow(c, p, item)
				}
				if a.stats.Missing > 0 {
					missing := true
					result, err := a.backend.Search(library.SearchFilter{Missing: &missing, Limit: 100})
					if err == nil {
						for _, item := range result.Items {
							a.queueRow(c, p, item)
						}
					}
				}
			})
		})
	})
}

func statCard(c *ui.Context, p palette, label, value, hint string, accent ui.Color) {
	panel(c, p).Grow(1).Basis(0).Padding(13).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.muted).Grow(1).Basis(0)
			ui.Box(c).Size(8, 8).Radius(4).Background(accent)
		})
		ui.Text(c, value).FontSize(26).FontWeight(730).TextColor(p.text).Margin(3, 0, 0, 0)
		ui.Text(c, hint).FontSize(10).TextColor(p.faint)
	})
}

func (a *App) queueRow(c *ui.Context, p palette, item library.Item) {
	panel(c, p).AlignSelf(ui.Stretch).Padding(11).Margin(0, 0, 6, 0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(36, 36).Radius(9).Background(p.panelSoft).Center().Children(func() {
				label := "MSG"
				if item.Kind == library.KindImage {
					label = "IMG"
				}
				ui.Text(c, label).FontSize(10).FontWeight(700).TextColor(p.muted)
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, item.Title).FontSize(13).FontWeight(650).TextColor(p.text).SingleLine()
				detail := item.RelPath
				if item.ErrorDetail != "" {
					detail = item.ErrorDetail
				}
				ui.Text(c, detail).FontSize(11).TextColor(p.faint).SingleLine()
			})
			badge(c, statusLabel(item), statusBackground(item, p), statusForeground(item, p))
			if item.Status == library.StatusFailed {
				retry := quietButton(c, "重试", p)
				if retry.Clicked() {
					a.actionError(a.backend.Retry(item.ID))
				}
			}
			open := quietButton(c, "查看", p)
			if open.Clicked() {
				a.selectItem(item.ID)
				a.view = int(viewSearch)
			}
		})
	})
}

var _ = fmt.Sprintf
