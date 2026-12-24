package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"casebook/internal/library"
)

type appView int

const (
	viewSearch appView = iota
	viewOrganize
	viewQueue
)

type App struct {
	backend *library.Manager
	win     *mygo.Window

	view int

	query      string
	status     string
	missing    *bool
	kind       string
	tagFilter  string
	nodeFilter int64
	results    []library.Item
	total      int
	queueItems []library.Item
	stats      library.Stats
	tags       []library.Tag
	nodes      []library.VirtualNode
	selectedID string
	selected   *library.Item
	previewID  string
	preview    ui.ImageSource
	bulk       map[string]*bool

	tagInput       string
	bulkTagInput   string
	nodeNameInput  string
	renameNodeName string
	detailTagInput string

	tagsModal      bool
	managedTag     string
	renameTagInput string
	mergeTagInput  string
	initModal      bool
	pendingRoot    string
	pendingCount   int
	deleteNode     bool
	toastTitle     string
	toastKind      feedback.ToastType

	lastReload time.Time
}

func New(backend *library.Manager) *App {
	app := &App{
		backend: backend,
		bulk:    map[string]*bool{},
	}
	recent := backend.Recent()
	if len(recent) > 0 {
		candidate := recent[0]
		if info, err := os.Stat(filepath.Join(candidate, ".casebook", "library.json")); err == nil && !info.IsDir() {
			if backend.Open(candidate) == nil {
				app.reload()
			}
		}
	}
	return app
}

func (a *App) Attach(win *mygo.Window) {
	a.win = win
}

func (a *App) View(c *ui.Context) {
	theme.Apply(c)
	tk := theme.TokensOf(c)
	p := colors(tk.Dark)
	root := ui.Column(c).Fill().Background(p.bg)
	root.Children(func() {
		a.titleBar(c, p)
		if a.backend.CurrentRoot() == "" {
			a.welcome(c, p)
		} else {
			if time.Since(a.lastReload) > 700*time.Millisecond {
				a.reload()
			}
			c.After(900 * time.Millisecond)
			ui.Box(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				switch appView(a.view) {
				case viewOrganize:
					a.organizeView(c, p)
				case viewQueue:
					a.queueView(c, p)
				default:
					a.searchView(c, p)
				}
			})
		}
		if a.initModal {
			a.initConfirmModal(c, p)
		}
		if a.tagsModal {
			a.tagsManageModal(c, p)
		}
		if a.deleteNode {
			a.deleteNodeConfirm(c, p)
		}
		a.flushToast(c)
	})
}

func (a *App) titleBar(c *ui.Context, p palette) {
	bar := c.TitleBar()
	height := float32(58)
	if bar.Height > height {
		height = bar.Height
	}
	left := float32(16)
	if bar.Left > 0 {
		left = bar.Left + 12
	}
	right := float32(16)
	if bar.Right > 0 {
		right = bar.Right + 12
	}
	ui.Row(c).Height(height).Shrink(0).Padding(0, right, 0, left).Gap(12).
		AlignItems(ui.Center).Border(0, p.border).DragWindow().Children(func() {
		mark := ui.Box(c).Size(30, 30).Radius(9).Background(p.accent).Center()
		mark.Children(func() {
			ui.Text(c, "C").FontSize(14).FontWeight(750).TextColor(ui.Hex("#ffffff"))
		})
		ui.Text(c, "Casebook").FontSize(15).FontWeight(700).TextColor(p.text)
		if a.backend.CurrentRoot() != "" {
			ui.Box(c).Width(12)
			labels := []string{"资料库", "整理", "处理队列"}
			for index, label := range labels {
				active := a.view == index
				button := ui.ButtonBase(c).Label(label).Height(32).PaddingX(14).Radius(8).
					Cursor(ui.CursorPointer)
				background := ui.Hex("#00000000")
				if active {
					background = p.panel
				}
				button.Background(background).TextColor(p.text)
				button.Children(func() {
					ui.Text(c, label).FontSize(13).FontWeight(boolInt(active, 650, 450)).TextColor(p.text)
				})
				if button.Clicked() {
					a.view = index
					a.selectedID = ""
					a.selected = nil
					a.preview = nil
					a.reload()
				}
			}
		}
		ui.Box(c).Grow(1).Basis(0)
		if a.backend.CurrentRoot() != "" {
			badge(c, "完全离线 · 本机索引", p.accentSoft, p.accent)
			close := quietButton(c, "切换资料库", p)
			if close.Clicked() {
				a.backend.Close()
				a.resetLibraryState()
			}
		}
	})
}

func (a *App) welcome(c *ui.Context, p palette) {
	ui.Box(c).Grow(1).Basis(0).Padding(30).Children(func() {
		ui.Column(c).Width(760).MaxWidthPercent(100).AlignSelf(ui.Center).Gap(18).Padding(32).
			Radius(18).Background(p.panel).Border(1, p.border).Children(func() {
			badge(c, "OFFLINE ARCHIVE", p.accentSoft, p.accent)
			ui.Text(c, "把重要资料，变成可找回的知识。").FontSize(30).FontWeight(720).TextColor(p.text)
			ui.Text(c, "以现有目录为资料库，自动识别 Outlook .msg 邮件和截图。原文件保持原位，Casebook 只写入隐藏的 .casebook 元数据。").
				FontSize(14).TextColor(p.muted.Alpha(1))
			ui.Row(c).Gap(10).Wrap().Children(func() {
				for _, feature := range []string{"不移动原文件", "系统原生 OCR", "标签与虚拟目录", "全文检索"} {
					badge(c, feature, p.panelSoft, p.muted)
				}
			})
			ui.Row(c).Gap(10).Children(func() {
				choose := primaryButton(c, "选择资料库目录", p)
				if choose.Clicked() {
					a.chooseLibrary()
				}
				ui.Text(c, "Windows / macOS · 无账号 · 无网络请求").FontSize(12).TextColor(p.faint).AlignSelf(ui.Center)
			})
			recent := a.backend.Recent()
			if len(recent) > 0 {
				ui.Box(c).Height(1).Background(p.border)
				sectionLabel(c, "最近打开", p)
				for _, root := range recent {
					value := root
					row := ui.ButtonBase(c).Label(value).AlignSelf(ui.Stretch).Padding(10, 12).Radius(9).
						Background(p.panelSoft).Cursor(ui.CursorPointer).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Text(c, filepath.Base(value)).FontSize(13).FontWeight(600).TextColor(p.text)
							ui.Text(c, value).FontSize(11).TextColor(p.faint).SingleLine()
						})
					})
					if row.Clicked() {
						a.openLibrary(value, false)
					}
				}
			}
		})
	})
}

func (a *App) chooseLibrary() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            a.win,
		Title:             "选择 Casebook 资料库目录",
		ButtonLabel:       "选择",
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	root := paths[0]
	if _, err := os.Stat(filepath.Join(root, ".casebook", "library.json")); err == nil {
		a.openLibrary(root, false)
		return
	}
	a.pendingRoot = root
	a.pendingCount = library.CountSupported(root)
	a.initModal = true
}

func (a *App) openLibrary(root string, initialize bool) {
	var err error
	if initialize {
		err = a.backend.Init(root)
	} else {
		err = a.backend.Open(root)
	}
	if err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	a.initModal = false
	a.resetFilters()
	a.reload()
	a.notify("资料库已打开，正在后台处理新文件", feedback.ToastSuccess)
}

func (a *App) resetLibraryState() {
	a.view = 0
	a.results = nil
	a.queueItems = nil
	a.stats = library.Stats{}
	a.tags = nil
	a.nodes = nil
	a.selected = nil
	a.selectedID = ""
	a.preview = nil
	a.bulk = map[string]*bool{}
}

func (a *App) resetFilters() {
	a.query = ""
	a.status = ""
	a.missing = nil
	a.kind = ""
	a.tagFilter = ""
	a.nodeFilter = 0
	a.selectedID = ""
	a.selected = nil
	a.preview = nil
	a.bulk = map[string]*bool{}
}

func (a *App) reload() {
	if a.backend.CurrentRoot() == "" {
		return
	}
	stats, statsErr := a.backend.Stats()
	if statsErr == nil {
		a.stats = stats
	}
	tags, tagsErr := a.backend.ListTags()
	if tagsErr == nil {
		a.tags = tags
	}
	nodes, nodesErr := a.backend.ListNodes()
	if nodesErr == nil {
		a.nodes = nodes
	}
	filter := library.SearchFilter{
		Query:   a.query,
		Status:  a.status,
		Missing: a.missing,
		Kind:    a.kind,
		NodeID:  a.nodeFilter,
		Limit:   500,
	}
	if a.tagFilter != "" {
		filter.Tags = []string{a.tagFilter}
	}
	search, searchErr := a.backend.Search(filter)
	if searchErr == nil {
		a.results = search.Items
		a.total = search.Total
	}
	if a.selectedID != "" {
		if selected, err := a.backend.GetItem(a.selectedID); err == nil {
			a.selected = &selected
		}
	}
	if appView(a.view) == viewQueue {
		a.reloadQueue()
	}
	a.lastReload = time.Now()
}

func (a *App) reloadQueue() {
	var items []library.Item
	for _, status := range []string{library.StatusFailed, library.StatusProcessing, library.StatusQueued} {
		result, err := a.backend.Search(library.SearchFilter{Status: status, Limit: 300})
		if err == nil {
			items = append(items, result.Items...)
		}
	}
	a.queueItems = items
}

func (a *App) selectItem(id string) {
	a.selectedID = id
	item, err := a.backend.GetItem(id)
	if err != nil {
		return
	}
	a.selected = &item
	a.preview = nil
	a.previewID = ""
	if item.Kind == library.KindImage && !item.Missing {
		path := filepath.Join(a.backend.CurrentRoot(), filepath.FromSlash(item.RelPath))
		a.loadPreview(id, path)
	}
}

func (a *App) loadPreview(id, path string) {
	go func() {
		info, err := os.Stat(path)
		if err != nil || info.Size() > 24<<20 {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		source, err := ui.DecodeImage(data)
		if err != nil {
			return
		}
		a.update(func() {
			if a.selectedID == id {
				a.preview = source
				a.previewID = id
			}
		})
	}()
}

func (a *App) update(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

func (a *App) run(task func()) {
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				a.update(func() { a.notify(fmt.Sprintf("操作失败：%v", recovered), feedback.ToastError) })
			}
		}()
		task()
	}()
}

func (a *App) notify(message string, kind feedback.ToastType) {
	a.toastTitle = message
	a.toastKind = kind
}

func (a *App) flushToast(c *ui.Context) {
	if a.toastTitle == "" {
		return
	}
	feedback.ShowToast(c, feedback.ToastProps{Title: a.toastTitle, Type: a.toastKind, Timeout: 4 * time.Second})
	a.toastTitle = ""
	feedback.ToastHost(c, feedback.ToastHostProps{})
}

func (a *App) selectedIDs() []string {
	var ids []string
	for id, selected := range a.bulk {
		if selected != nil && *selected {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *App) actionError(err error) {
	if err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	a.reload()
}

func boolInt(value bool, yes, no int) int {
	if value {
		return yes
	}
	return no
}

func splitTagInput(value string) []string {
	value = strings.ReplaceAll(value, "，", ",")
	parts := strings.Split(value, ",")
	var result []string
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
