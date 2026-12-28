package gui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"casebook/internal/library"
)

const (
	datePresetToday      = "today"
	datePresetLast7Days  = "7d"
	datePresetLast30Days = "30d"
	datePresetThisYear   = "year"
	datePresetCustom     = "custom"
)

func dateStartOfDay(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.Local)
}

func datePresetRange(preset string, now time.Time) (time.Time, time.Time, bool) {
	today := dateStartOfDay(now.In(time.Local))
	switch preset {
	case datePresetToday:
		return today, today.AddDate(0, 0, 1), true
	case datePresetLast7Days:
		return today.AddDate(0, 0, -6), today.AddDate(0, 0, 1), true
	case datePresetLast30Days:
		return today.AddDate(0, 0, -29), today.AddDate(0, 0, 1), true
	case datePresetThisYear:
		start := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
		return start, start.AddDate(1, 0, 0), true
	default:
		return time.Time{}, time.Time{}, false
	}
}

func (a *App) dateFilterActive() bool {
	return !a.dateFrom.IsZero() || !a.dateTo.IsZero()
}

func (a *App) dateFilterButtonLabel() string {
	switch a.datePreset {
	case datePresetToday:
		return "今天"
	case datePresetLast7Days:
		return "最近 7 天"
	case datePresetLast30Days:
		return "最近 30 天"
	case datePresetThisYear:
		return "今年"
	}
	if a.dateFilterActive() {
		return "已选日期范围"
	}
	return "日期范围"
}

func dateRangeLabel(from, to time.Time) string {
	switch {
	case !from.IsZero() && !to.IsZero():
		return from.Format("2006-01-02") + " 至 " + to.AddDate(0, 0, -1).Format("2006-01-02")
	case !from.IsZero():
		return from.Format("2006-01-02") + " 起"
	case !to.IsZero():
		return "截至 " + to.AddDate(0, 0, -1).Format("2006-01-02")
	default:
		return ""
	}
}

func (a *App) dateRangeChipLabel() string {
	return "日期：" + dateRangeLabel(a.dateFrom, a.dateTo)
}

func (a *App) resetDateFilterState() {
	a.dateFrom = time.Time{}
	a.dateTo = time.Time{}
	a.datePreset = ""
	a.dateOpen = false
	a.dateDraftFrom = time.Time{}
	a.dateDraftTo = time.Time{}
}

func (a *App) clearDateFilter() {
	a.resetDateFilterState()
	a.resultIndex = -1
	a.reload()
}

func (a *App) applyDatePreset(preset string, now time.Time) {
	from, to, ok := datePresetRange(preset, now)
	if !ok {
		return
	}
	a.dateFrom = from
	a.dateTo = to
	a.datePreset = preset
	a.dateDraftFrom = from
	a.dateDraftTo = to.AddDate(0, 0, -1)
	a.dateOpen = false
	a.resultIndex = -1
	a.reload()
}

func (a *App) applyDateDraft() {
	if a.dateDraftInvalid() {
		return
	}
	from := dateStartOfDay(a.dateDraftFrom)
	var to time.Time
	if a.dateDraftTo.IsZero() {
		to = time.Time{}
	} else {
		to = dateStartOfDay(a.dateDraftTo).AddDate(0, 0, 1)
	}
	changed := !from.Equal(a.dateFrom) || !to.Equal(a.dateTo)
	a.dateFrom = from
	a.dateTo = to
	if a.dateFilterActive() {
		if a.datePreset == "" || changed {
			a.datePreset = datePresetCustom
		}
	} else {
		a.datePreset = ""
	}
	a.dateOpen = false
	a.resultIndex = -1
	a.reload()
}

func (a *App) dateDraftInvalid() bool {
	return !a.dateDraftFrom.IsZero() && !a.dateDraftTo.IsZero() && a.dateDraftFrom.After(a.dateDraftTo)
}

func (a *App) dateDraftMatchesApplied() bool {
	appliedTo := time.Time{}
	if !a.dateTo.IsZero() {
		appliedTo = a.dateTo.AddDate(0, 0, -1)
	}
	return a.dateDraftFrom.Equal(a.dateFrom) && a.dateDraftTo.Equal(appliedTo)
}

func (a *App) dateRangeControl(c *ui.Context, p palette) {
	active := a.dateFilterActive()
	label := a.dateFilterButtonLabel()
	foreground := conditionalColor(active, p.accent, p.text)
	button := ui.ButtonBase(c).Label(label).Height(30).PaddingX(10).Radius(4).
		Background(conditionalColor(active, p.selected, ui.Hex("#00000000"))).
		TextColor(foreground).Cursor(ui.CursorPointer)
	button.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.Calendar()).FontSize(14).
				TextColor(conditionalColor(active, p.accent, p.muted))
			ui.Text(c, label).FontSize(12).FontWeight(boolInt(active, 600, 450)).TextColor(foreground)
			ui.Icon(c, lucide.ChevronDown()).FontSize(12).
				TextColor(conditionalColor(active, p.accent, p.faint))
		})
	})
	if !a.dateOpen && button.Clicked() {
		a.dateDraftFrom = a.dateFrom
		a.dateDraftTo = time.Time{}
		if !a.dateTo.IsZero() {
			a.dateDraftTo = a.dateTo.AddDate(0, 0, -1)
		}
	}
	overlay.Popover(c, button, &a.dateOpen, overlay.PopoverProps{Placement: overlay.Bottom}, func() {
		a.dateRangePopover(c, p)
	})
}

func (a *App) dateRangePopover(c *ui.Context, p palette) {
	ui.Column(c).Width(360).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "日期范围").FontSize(13).FontWeight(650).TextColor(p.text).Grow(1).Basis(0)
			ui.Text(c, "按列表日期筛选").FontSize(11).TextColor(p.faint)
		})
		draftMatchesApplied := a.dateDraftMatchesApplied()
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, preset := range []struct {
				value string
				label string
			}{
				{datePresetToday, "今天"},
				{datePresetLast7Days, "最近 7 天"},
				{datePresetLast30Days, "最近 30 天"},
				{datePresetThisYear, "今年"},
			} {
				value := preset
				button := commandButton(c, value.label, draftMatchesApplied && a.datePreset == value.value, p)
				if button.Clicked() {
					a.applyDatePreset(value.value, time.Now())
				}
			}
		})
		horizontalRule(c, p)
		ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Text(c, "开始日期").FontSize(11).FontWeight(600).TextColor(p.muted)
				field.DatePicker(c, &a.dateDraftFrom, field.DatePickerProps{
					Placeholder: "不限", Format: "2006-01-02", AllowClear: true,
					Size: theme.Middle, Variant: field.InputOutlined,
				})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Text(c, "结束日期").FontSize(11).FontWeight(600).TextColor(p.muted)
				field.DatePicker(c, &a.dateDraftTo, field.DatePickerProps{
					Placeholder: "不限", Format: "2006-01-02", AllowClear: true,
					Size: theme.Middle, Variant: field.InputOutlined,
				})
			})
		})
		invalid := a.dateDraftInvalid()
		if invalid {
			ui.Text(c, "开始日期不能晚于结束日期").FontSize(11).TextColor(p.danger)
		}
		ui.Text(c, "按列表“日期”列筛选；邮件优先使用邮件日期，否则使用文件修改时间。").
			FontSize(11).TextColor(p.faint)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			clear := quietButton(c, "清除日期", p)
			if clear.Clicked() {
				a.clearDateFilter()
			}
			ui.Box(c).Grow(1).Basis(0)
			apply := primaryButton(c, "应用", p)
			apply.Disabled(invalid)
			if apply.Clicked() && !invalid {
				a.applyDateDraft()
			}
		})
	})
}

func sortableResultColumn(column string) bool {
	switch column {
	case library.SortColumnType, library.SortColumnTitle, library.SortColumnSource,
		library.SortColumnDate, library.SortColumnStatus:
		return true
	default:
		return false
	}
}

func sortColumnLabel(column string) string {
	switch column {
	case library.SortColumnType:
		return "类型"
	case library.SortColumnTitle:
		return "标题 / 主题"
	case library.SortColumnSource:
		return "来源"
	case library.SortColumnDate:
		return "日期"
	case library.SortColumnStatus:
		return "状态"
	default:
		return ""
	}
}

func sortChipLabel(column string, descending bool) string {
	if column == "" {
		return ""
	}
	arrow := "↑"
	if descending {
		arrow = "↓"
	}
	return "排序：" + sortColumnLabel(column) + " " + arrow
}

func resolveHeaderSort(currentColumn string, currentDescending bool, tableSort ui.SortOrder) (string, bool) {
	if currentColumn != "" && tableSort.Column == currentColumn && currentDescending && !tableSort.Descending {
		return "", false
	}
	return tableSort.Column, tableSort.Descending
}

func (a *App) setSort(column string, descending bool) {
	if a.sortColumn == column && a.sortDescending == descending {
		return
	}
	a.sortColumn = column
	a.sortDescending = descending
	a.resultIndex = -1
	a.reload()
	a.syncResultIndexToSelected()
}

func (a *App) syncResultIndexToSelected() {
	if a.selectedID == "" {
		a.resultIndex = -1
		return
	}
	for index, item := range a.results {
		if item.ID == a.selectedID {
			a.resultIndex = index
			return
		}
	}
	a.resultIndex = -1
}
