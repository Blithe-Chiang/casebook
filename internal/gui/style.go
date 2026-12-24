package gui

import (
	"github.com/egoist/mygo/ui"
)

type palette struct {
	bg          ui.Color
	panel       ui.Color
	panelSoft   ui.Color
	accent      ui.Color
	accentHover ui.Color
	accentSoft  ui.Color
	text        ui.Color
	muted       ui.Color
	faint       ui.Color
	border      ui.Color
	danger      ui.Color
	success     ui.Color
}

func colors(dark bool) palette {
	if dark {
		return palette{
			bg:          ui.Hex("#151716"),
			panel:       ui.Hex("#1d201f"),
			panelSoft:   ui.Hex("#252927"),
			accent:      ui.Hex("#36757a"),
			accentHover: ui.Hex("#42898f"),
			accentSoft:  ui.Hex("#203739"),
			text:        ui.Hex("#f4f1ea"),
			muted:       ui.Hex("#b6b5ae"),
			faint:       ui.Hex("#858982"),
			border:      ui.Hex("#343936"),
			danger:      ui.Hex("#db7b6f"),
			success:     ui.Hex("#76b59b"),
		}
	}
	return palette{
		bg:          ui.Hex("#f4f2ec"),
		panel:       ui.Hex("#fffdf9"),
		panelSoft:   ui.Hex("#f0eee8"),
		accent:      ui.Hex("#315f63"),
		accentHover: ui.Hex("#274f53"),
		accentSoft:  ui.Hex("#e0eeee"),
		text:        ui.Hex("#202826"),
		muted:       ui.Hex("#66716f"),
		faint:       ui.Hex("#8a9390"),
		border:      ui.Hex("#dedbd2"),
		danger:      ui.Hex("#a34d44"),
		success:     ui.Hex("#4b8871"),
	}
}

func panel(c *ui.Context, p palette) ui.Element {
	return ui.Column(c).Padding(14).Radius(14).Background(p.panel).Border(1, p.border)
}

func primaryButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(34).PaddingX(14).Radius(8).
		Background(p.accent).TextColor(ui.Hex("#ffffff")).FontWeight(600).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600)
	})
}

func secondaryButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(32).PaddingX(11).Radius(8).
		Background(p.panelSoft).TextColor(p.text).Border(1, p.border).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500)
	})
}

func quietButton(c *ui.Context, label string, p palette) ui.Element {
	return ui.ButtonBase(c).Label(label).Height(30).PaddingX(9).Radius(7).
		TextColor(p.muted).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12)
	})
}

func sectionLabel(c *ui.Context, label string, p palette) {
	ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(p.faint).Margin(10, 0, 4, 0)
}

func badge(c *ui.Context, label string, background, foreground ui.Color) ui.Element {
	return ui.Box(c).Padding(4, 8).Radius(999).Background(background).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(550).TextColor(foreground)
	})
}
