package gui

import (
	"github.com/egoist/mygo/ui"
)

const (
	navigationWidth = float32(236)
	detailWidth     = float32(380)
	bulkWidth       = float32(292)
	tableRowHeight  = float32(48)
)

type palette struct {
	dark        bool
	bg          ui.Color
	chrome      ui.Color
	sidebar     ui.Color
	panel       ui.Color
	hover       ui.Color
	selected    ui.Color
	accent      ui.Color
	accentHover ui.Color
	accentSoft  ui.Color
	onAccent    ui.Color
	text        ui.Color
	muted       ui.Color
	faint       ui.Color
	border      ui.Color
	divider     ui.Color
	danger      ui.Color
	success     ui.Color
	warning     ui.Color
}

func colors(dark bool) palette {
	if dark {
		return palette{
			dark:        true,
			bg:          ui.Hex("#171A1E"),
			chrome:      ui.Hex("#1C2025"),
			sidebar:     ui.Hex("#1A1E23"),
			panel:       ui.Hex("#20242A"),
			hover:       ui.Hex("#2A3038"),
			selected:    ui.Hex("#234A6B"),
			accent:      ui.Hex("#2F80BE"),
			accentHover: ui.Hex("#3B91D1"),
			accentSoft:  ui.Hex("#203B53"),
			onAccent:    ui.Hex("#ffffff"),
			text:        ui.Hex("#E8EDF3"),
			muted:       ui.Hex("#A9B4C2"),
			faint:       ui.Hex("#7F8A99"),
			border:      ui.Hex("#353C45"),
			divider:     ui.Hex("#2E353D"),
			danger:      ui.Hex("#F07178"),
			success:     ui.Hex("#4DB37D"),
			warning:     ui.Hex("#E7B456"),
		}
	}
	return palette{
		bg:          ui.Hex("#EEF1F5"),
		chrome:      ui.Hex("#F3F5F8"),
		sidebar:     ui.Hex("#F5F7FA"),
		panel:       ui.Hex("#FFFFFF"),
		hover:       ui.Hex("#F2F6FA"),
		selected:    ui.Hex("#D9E8F7"),
		accent:      ui.Hex("#0F6CBD"),
		accentHover: ui.Hex("#115EA3"),
		accentSoft:  ui.Hex("#D9E8F7"),
		onAccent:    ui.Hex("#FFFFFF"),
		text:        ui.Hex("#1F2937"),
		muted:       ui.Hex("#566273"),
		faint:       ui.Hex("#7B8797"),
		border:      ui.Hex("#D5DBE4"),
		divider:     ui.Hex("#E3E7ED"),
		danger:      ui.Hex("#C4314B"),
		success:     ui.Hex("#107C41"),
		warning:     ui.Hex("#9A6700"),
	}
}

func themeFromPalette(p palette) *ui.Theme {
	t := ui.LightTheme()
	if p.dark {
		t = ui.DarkTheme()
	}
	t.Background = p.bg
	t.Surface = p.panel
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.selected
	t.Border = p.border
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.selected
	t.AccentHover = p.selected
	t.AccentPressed = p.selected
	t.InactiveAccent = p.selected
	t.AccentText = p.text
	t.Danger = p.danger
	t.Warning = p.warning
	t.Success = p.success
	t.Selection = p.selected
	t.Focus = p.accent
	t.Scrollbar = p.faint
	t.Radius = 4
	t.Spacing = 4
	t.FontSize = 13
	return t
}

func pane(c *ui.Context, p palette) ui.Element {
	return ui.Column(c).AlignSelf(ui.Stretch).Background(p.panel)
}

func horizontalRule(c *ui.Context, p palette) ui.Element {
	return ui.Box(c).AlignSelf(ui.Stretch).Height(1).Shrink(0).Background(p.divider)
}

func verticalRule(c *ui.Context, p palette) ui.Element {
	return ui.Box(c).Width(1).AlignSelf(ui.Stretch).Shrink(0).Background(p.border)
}

func primaryButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(32).PaddingX(12).Radius(4).
		Background(p.accent).TextColor(p.onAccent).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.onAccent)
	})
}

func secondaryButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(32).PaddingX(11).Radius(4).
		Background(p.panel).TextColor(p.text).Border(1, p.border).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.text)
	})
}

func dangerButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(32).PaddingX(11).Radius(4).
		Background(p.panel).TextColor(p.danger).Border(1, p.border).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.danger)
	})
}

func quietButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(28).PaddingX(8).Radius(4).
		TextColor(p.muted).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(p.muted)
	})
}

func dangerQuietButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(28).PaddingX(8).Radius(4).
		TextColor(p.danger).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(p.danger)
	})
}

func commandButton(c *ui.Context, label string, active bool, p palette) ui.Element {
	background := ui.Hex("#00000000")
	if active {
		background = p.selected
	}
	foreground := conditionalColor(active, p.accent, p.text)
	return ui.ButtonBase(c).Label(label).Height(30).PaddingX(11).Radius(4).
		Background(background).TextColor(foreground).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(boolInt(active, 600, 450)).TextColor(foreground)
	})
}

func sectionLabel(c *ui.Context, label string, p palette) {
	ui.Text(c, label).FontSize(11).FontWeight(650).TextColor(p.muted).Margin(0, 0, 4, 0)
}

func textInput(c *ui.Context, value *string, placeholder string, p palette, height float32) ui.Element {
	input := ui.TextInput(c, value).Height(height).PaddingX(10).Radius(4).
		Background(p.panel).Border(1, p.border).FontSize(13).
		TextColor(p.text).PlaceholderColor(p.faint).Placeholder(placeholder).FocusRing(false)
	if input.Focused() {
		input.Border(1, p.accent)
	}
	return input
}

func selectionMark(c *ui.Context, selected bool, p palette) ui.Element {
	background := p.panel
	foreground := ui.Hex("#00000000")
	if selected {
		background = p.accent
		foreground = p.onAccent
	}
	return ui.Box(c).Size(16, 16).Radius(2).Border(1, conditionalColor(selected, p.accent, p.border)).
		Background(background).Center().Children(func() {
		if selected {
			ui.Text(c, "✓").FontSize(11).FontWeight(700).TextColor(foreground)
		}
	})
}

func triStateMark(c *ui.Context, checked, partial bool, p palette) ui.Element {
	background := p.panel
	border := p.border
	if checked || partial {
		background = p.accent
		border = p.accent
	}
	mark := ui.Box(c).Size(16, 16).Shrink(0).Radius(2).Border(1, border).
		Background(background).Center()
	mark.Children(func() {
		switch {
		case checked:
			ui.Text(c, "✓").FontSize(11).FontWeight(700).TextColor(p.onAccent)
		case partial:
			ui.Box(c).Width(8).Height(2).Radius(1).Background(p.onAccent)
		}
	})
	return mark
}
