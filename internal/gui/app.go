package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"casebook/internal/library"
)

type appView int

type previewState int

const (
	previewNone previewState = iota
	previewLoading
	previewReady
	previewFailed
)

const (
	defaultResultLimit = 500
	resultPageSize     = 500
	queryReloadDelay   = 180 * time.Millisecond
	changeReloadDelay  = 80 * time.Millisecond
)

const (
	viewSearch appView = iota
	viewQueue
)

type App struct {
	backend *library.Manager
	win     *mygo.Window

	view      int
	batchMode bool

	query          string
	status         string
	missing        *bool
	kind           string
	tagFilter      string
	nodeFilter     int64
	unorganized    bool
	dateFrom       time.Time
	dateTo         time.Time
	datePreset     string
	dateOpen       bool
	dateDraftFrom  time.Time
	dateDraftTo    time.Time
	sortColumn     string
	sortDescending bool
	results        []library.Item
	total          int
	resultLimit    int
	queueItems     []library.Item
	stats          library.Stats
	scanHealth     library.ScanHealth
	scanning       bool
	focusSearch    bool
	tags           []library.Tag
	nodes          []library.VirtualNode
	selectedID     string
	selected       *library.Item
	previewID      string
	preview        ui.ImageSource
	previewState   previewState
	previewError   string
	detailOpen     bool

	resultList     ui.ListState
	resultIndex    int
	bulkSelection  ui.Selection[string]
	bulkItems      map[string]library.Item
	queueList      ui.ListState
	collapsedNodes map[int64]bool

	bulkTagInput   string
	nodeNameInput  string
	renameNodeName string
	detailTagInput string

	tagsModal         bool
	managedTag        string
	renameTagInput    string
	mergeTagInput     string
	mergeTagModal     bool
	mergeTagSource    string
	mergeTagTarget    string
	initModal         bool
	pendingRoot       string
	pendingCount      int
	createNodeModal   bool
	createParentID    int64
	renameNodeModal   bool
	renameNodeID      int64
	deleteNode        bool
	deleteNodeID      int64
	deleteImpact      library.NodeDeletionImpact
	locationModal     bool
	locationNodeQuery string
	deleteTag         bool
	deleteTagName     string
	settingsModal     bool
	settingsMode      string
	settingsWeChat    string
	settingsPreview   library.OCRInfo
	ocrInfo           library.OCRInfo
	reidentifyModal   bool
	reidentifyImpact  library.OCRReidentifyImpact
	toastTitle        string
	toastDescription  string
	toastAction       string
	toastOnAction     func()
	toastTimeout      time.Duration
	toastKind         feedback.ToastType

	resultFilterKey string
	queryReadyAt    time.Time
	reloadAt        time.Time
	changeVersion   atomic.Uint64
	seenVersion     uint64
}

func New(backend *library.Manager) *App {
	app := &App{
		backend:        backend,
		detailOpen:     true,
		resultIndex:    -1,
		resultLimit:    defaultResultLimit,
		collapsedNodes: map[int64]bool{},
		bulkItems:      map[string]library.Item{},
	}
	recent := backend.Recent()
	if len(recent) > 0 {
		candidate := recent[0]
		if info, err := os.Stat(filepath.Join(candidate, ".casebook", "library.json")); err == nil && !info.IsDir() {
			if backend.Open(candidate) == nil {
				app.reload()
				app.refreshOCRInfo()
			}
		}
	}
	return app
}

func (a *App) Attach(win *mygo.Window) {
	a.win = win
	a.backend.SetOnChange(func() {
		a.changeVersion.Add(1)
		if win != nil {
			win.Invalidate()
		}
	})
	a.changeVersion.Add(1)
}

func (a *App) noteBackendChanges() {
	current := a.changeVersion.Load()
	if current == a.seenVersion {
		return
	}
	a.seenVersion = current
	if a.reloadAt.IsZero() {
		a.reloadAt = time.Now().Add(changeReloadDelay)
	}
}

func (a *App) runScheduledReloads(c *ui.Context) {
	if a.backend.CurrentRoot() == "" {
		return
	}
	now := time.Now()
	changeDue := !a.reloadAt.IsZero() && !now.Before(a.reloadAt)
	queryDue := !a.queryReadyAt.IsZero() && !now.Before(a.queryReadyAt)
	if changeDue || queryDue {
		a.reload()
		return
	}
	var next time.Time
	for _, deadline := range []time.Time{a.reloadAt, a.queryReadyAt} {
		if deadline.IsZero() {
			continue
		}
		if next.IsZero() || deadline.Before(next) {
			next = deadline
		}
	}
	if !next.IsZero() {
		c.After(max(time.Duration(0), time.Until(next)))
	}
}

func (a *App) View(c *ui.Context) {
	theme.Apply(c)
	p := colors(c.Theme().Dark)
	c.SetTheme(themeFromPalette(p))
	a.noteBackendChanges()
	a.runScheduledReloads(c)
	root := ui.Column(c).Fill().Background(p.bg)
	root.Children(func() {
		a.titleBar(c, p)
		if a.backend.CurrentRoot() == "" {
			a.welcome(c, p)
		} else {
			ui.Box(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				switch appView(a.view) {
				case viewQueue:
					a.queueView(c, p)
				default:
					a.searchView(c, p)
				}
			})
			a.statusBar(c, p)
		}
		if a.initModal {
			a.initConfirmModal(c, p)
		}
		if a.tagsModal {
			a.tagsManageModal(c, p)
		}
		if a.deleteTag {
			a.deleteTagConfirm(c, p)
		}
		if a.mergeTagModal {
			a.mergeTagConfirm(c, p)
		}
		if a.createNodeModal {
			a.createNodeDialog(c, p)
		}
		if a.renameNodeModal {
			a.renameNodeDialog(c, p)
		}
		if a.deleteNode {
			a.deleteNodeConfirm(c, p)
		}
		if a.locationModal && a.selected != nil {
			a.locationDialog(c, p)
		}
		if a.settingsModal {
			a.settingsDialog(c, p)
		}
		if a.reidentifyModal {
			a.reidentifyDialog(c, p)
		}
		a.flushToast(c)
	})
}

func (a *App) titleBar(c *ui.Context, p palette) {
	bar := c.TitleBar()
	height := float32(36)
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
	ui.Column(c).Shrink(0).Children(func() {
		ui.Row(c).Height(height).Shrink(0).Padding(0, right, 0, left).Gap(9).
			AlignItems(ui.Center).Background(p.chrome).DragWindow().Children(func() {
			mark := ui.Box(c).Size(22, 22).Radius(4).Background(p.accent).Center()
			mark.Children(func() {
				ui.Text(c, "C").FontSize(11).FontWeight(750).TextColor(p.onAccent)
			})
			ui.Text(c, "Casebook").FontSize(13).FontWeight(650).TextColor(p.text)
			if root := a.backend.CurrentRoot(); root != "" {
				ui.Box(c).Width(1).Height(14).Background(p.border)
				ui.Text(c, filepath.Base(root)).FontSize(12).TextColor(p.muted).SingleLine().
					MaxWidth(240).Tooltip(root)
			}
			ui.Box(c).Grow(1).Basis(0)
			if a.backend.CurrentRoot() != "" {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(p.success)
					ui.Text(c, "离线 · 本机索引").FontSize(11).TextColor(p.muted)
				})
				settings := quietButton(c, "设置", p)
				if settings.Clicked() {
					a.openSettings()
				}
				close := quietButton(c, "切换资料库", p)
				if close.Clicked() {
					a.backend.Close()
					a.resetLibraryState()
				}
			}
		})
		if a.backend.CurrentRoot() != "" {
			ui.Row(c).Height(44).Shrink(0).Padding(0, right, 0, left).Gap(2).
				AlignItems(ui.Center).Background(p.chrome).Children(func() {
				labels := []string{"资料库", "处理队列"}
				for index, label := range labels {
					active := appView(a.view) == appView(index)
					button := ui.ButtonBase(c).Label(label).Height(44).PaddingX(14).Cursor(ui.CursorPointer)
					button.Background(ui.Hex("#00000000"))
					button.Children(func() {
						ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(5).Children(func() {
							ui.Text(c, label).FontSize(13).FontWeight(boolInt(active, 650, 450)).
								TextColor(conditionalColor(active, p.accent, p.muted))
							ui.Box(c).Width(42).Height(2).Background(conditionalColor(active, p.accent, ui.Hex("#00000000")))
						})
					})
					if button.Clicked() {
						if appView(index) != viewSearch {
							a.batchMode = false
							a.clearBulkSelection()
						}
						a.view = index
						a.selectedID = ""
						a.selected = nil
						a.preview = nil
						a.previewID = ""
						a.previewState = previewNone
						a.previewError = ""
						a.resultIndex = -1
						a.reload()
					}
				}
				ui.Box(c).Grow(1).Basis(0)
				if appView(a.view) == viewSearch {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						batchLabel := "批量整理"
						if a.batchMode {
							batchLabel = "退出批量整理"
						}
						batch := ui.ButtonBase(c).Label(batchLabel).Height(30).PaddingX(9).Radius(4).
							Background(conditionalColor(a.batchMode, p.accentSoft, ui.Hex("#00000000"))).
							Cursor(ui.CursorPointer)
						if batch.Clicked() {
							if a.batchMode {
								a.exitBatchMode()
							} else {
								a.enterBatchMode()
							}
						}
						batch.Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Icon(c, lucide.ListChecks()).FontSize(15).
									TextColor(conditionalColor(a.batchMode, p.accent, p.muted))
								ui.Text(c, batchLabel).FontSize(12).
									FontWeight(boolInt(a.batchMode, 600, 450)).
									TextColor(conditionalColor(a.batchMode, p.accent, p.muted))
							})
						})
						if !a.batchMode {
							toggle := ui.ButtonBase(c).Label(toggleDetailLabel(a.detailOpen)).Height(30).
								PaddingX(9).Radius(4).Cursor(ui.CursorPointer)
							if toggle.Clicked() {
								a.detailOpen = !a.detailOpen
							}
							toggle.Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
									icon := lucide.PanelRightOpen()
									if a.detailOpen {
										icon = lucide.PanelRightClose()
									}
									ui.Icon(c, icon).FontSize(15).TextColor(p.muted)
									ui.Text(c, toggleDetailLabel(a.detailOpen)).FontSize(12).TextColor(p.muted)
								})
							})
						}
					})
				}
			})
			horizontalRule(c, p)
		}
	})
}

func toggleDetailLabel(open bool) string {
	if open {
		return "隐藏详情"
	}
	return "显示详情"
}

func (a *App) enterBatchMode() {
	if appView(a.view) != viewSearch {
		return
	}
	a.batchMode = true
	a.clearBulkSelection()
}

func (a *App) exitBatchMode() {
	a.batchMode = false
	a.clearBulkSelection()
}

func (a *App) statusBar(c *ui.Context, p palette) {
	horizontalRule(c, p)
	ui.Row(c).Height(28).Shrink(0).PaddingX(14).AlignItems(ui.Center).Gap(12).
		Background(p.chrome).Children(func() {
		var summary string
		switch appView(a.view) {
		case viewQueue:
			summary = fmt.Sprintf("待处理列表 %d 项", len(a.queueItems))
		default:
			if a.batchMode {
				summary = fmt.Sprintf("批量整理 · 已选 %d 项 · 共 %d 项", a.bulkSelection.Len(), a.total)
				if outside := a.selectionOutsideVisible(); outside > 0 {
					summary = fmt.Sprintf("批量整理 · 已选 %d 项（%d 项不在当前结果中）· 共 %d 项",
						a.bulkSelection.Len(), outside, a.total)
				}
			} else {
				summary = fmt.Sprintf("共 %d 项", a.total)
			}
		}
		ui.Text(c, summary).FontSize(11).TextColor(p.muted).Shrink(0)
		ui.Text(c, "资料库："+a.backend.CurrentRoot()).FontSize(11).TextColor(p.faint).
			SingleLine().Grow(1).Basis(0).MinWidth(0).TextAlign(ui.End)
		scanLabel, scanColor, scanTip := scanHealthPresentation(a.scanHealth, a.scanning, p, time.Now())
		ui.Text(c, scanLabel).FontSize(11).TextColor(scanColor).Shrink(0).Tooltip(scanTip)
		rescan := ui.ButtonBase(c).Label("立即重新扫描").Height(24).Width(24).Radius(3).
			Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Tooltip("立即重新扫描资料库")
		rescan.Children(func() {
			ui.Icon(c, lucide.RefreshCw()).FontSize(13).TextColor(p.muted)
		})
		if rescan.Clicked() {
			a.rescanLibrary()
		}
		paused := a.backend.Paused()
		queue := backgroundStatus(a.stats, paused)
		ui.Text(c, queue).FontSize(11).
			TextColor(conditionalColor(paused, p.warning, p.muted)).Shrink(0)
	})
}

func backgroundStatus(stats library.Stats, paused bool) string {
	if paused {
		return "自动处理已暂停"
	}
	if stats.Processing > 0 || stats.Queued > 0 {
		return fmt.Sprintf("后台处理 %d · 等待 %d", stats.Processing, stats.Queued)
	}
	return "后台空闲"
}

func (a *App) welcome(c *ui.Context, p palette) {
	ui.Box(c).Grow(1).Basis(0).Background(p.bg).Padding(32).Children(func() {
		ui.Column(c).Width(640).MaxWidthPercent(100).AlignSelf(ui.Center).Gap(0).
			Background(p.panel).Border(1, p.border).Radius(4).Children(func() {
			ui.Column(c).Padding(28).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					mark := ui.Box(c).Size(38, 38).Radius(5).Background(p.accent).Center()
					mark.Children(func() {
						ui.Text(c, "C").FontSize(17).FontWeight(750).TextColor(p.onAccent)
					})
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "Casebook").FontSize(22).FontWeight(700).TextColor(p.text)
						ui.Text(c, "离线个人归档工具").FontSize(12).TextColor(p.faint)
					})
				})
				ui.Text(c, "选择一个现有目录作为资料库。Casebook 会自动识别其中的 Outlook .msg 邮件和截图，原文件保持原位。").
					FontSize(13).TextColor(p.muted)
				ui.Row(c).Gap(10).Children(func() {
					choose := primaryButton(c, "选择资料库目录", p)
					if choose.Clicked() {
						a.chooseLibrary()
					}
					ui.Text(c, "所有索引保存在本机，无账号、无网络请求。").FontSize(11).TextColor(p.faint).AlignSelf(ui.Center)
				})
			})
			recent := a.backend.Recent()
			if len(recent) > 0 {
				horizontalRule(c, p)
				ui.Column(c).Padding(16, 20, 18, 20).Gap(0).Children(func() {
					sectionLabel(c, "最近打开", p)
					for _, root := range recent {
						value := root
						row := ui.ButtonBase(c).Label(value).AlignSelf(ui.Stretch).Height(44).PaddingX(10).
							Radius(3).Background(ui.Hex("#00000000")).Cursor(ui.CursorPointer).Children(func() {
							ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(10).Children(func() {
								ui.Icon(c, lucide.Folder()).FontSize(16).TextColor(p.accent)
								name := filepath.Base(value)
								ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(p.text).
									SingleLine().Width(170).Tooltip(name)
								ui.Text(c, value).FontSize(11).TextColor(p.faint).SingleLine().Grow(1).Basis(0).TextAlign(ui.End)
							})
						})
						if row.Clicked() {
							a.openLibrary(value, false)
						}
					}
				})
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
	a.refreshOCRInfo()
	a.notify("资料库已打开，正在后台处理新文件", feedback.ToastSuccess)
}

func (a *App) resetLibraryState() {
	a.view = 0
	a.batchMode = false
	a.results = nil
	a.queueItems = nil
	a.stats = library.Stats{}
	a.scanHealth = library.ScanHealth{}
	a.tags = nil
	a.nodes = nil
	a.selected = nil
	a.selectedID = ""
	a.preview = nil
	a.previewID = ""
	a.previewState = previewNone
	a.previewError = ""
	a.resultIndex = -1
	a.resultList = ui.ListState{}
	a.queueList = ui.ListState{}
	a.clearBulkSelection()
	a.collapsedNodes = map[int64]bool{}
	a.locationModal = false
	a.createNodeModal = false
	a.createParentID = 0
	a.renameNodeModal = false
	a.renameNodeID = 0
	a.deleteNode = false
	a.deleteNodeID = 0
	a.deleteImpact = library.NodeDeletionImpact{}
	a.unorganized = false
	a.dateFrom = time.Time{}
	a.dateTo = time.Time{}
	a.datePreset = ""
	a.dateOpen = false
	a.dateDraftFrom = time.Time{}
	a.dateDraftTo = time.Time{}
	a.sortColumn = ""
	a.sortDescending = false
	a.resultLimit = defaultResultLimit
	a.resultFilterKey = ""
	a.queryReadyAt = time.Time{}
	a.reloadAt = time.Time{}
	a.seenVersion = a.changeVersion.Load()
	a.locationNodeQuery = ""
	a.deleteTag = false
	a.deleteTagName = ""
	a.mergeTagModal = false
	a.mergeTagSource = ""
	a.mergeTagTarget = ""
	a.settingsModal = false
	a.settingsMode = ""
	a.settingsWeChat = ""
	a.settingsPreview = library.OCRInfo{}
	a.ocrInfo = library.OCRInfo{}
	a.reidentifyModal = false
	a.reidentifyImpact = library.OCRReidentifyImpact{}
	a.focusSearch = false
}

func (a *App) resetFilters() {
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
	a.sortColumn = ""
	a.sortDescending = false
	a.batchMode = false
	a.selectedID = ""
	a.selected = nil
	a.preview = nil
	a.previewID = ""
	a.previewState = previewNone
	a.previewError = ""
	a.resultIndex = -1
	a.resultList = ui.ListState{}
	a.clearBulkSelection()
	a.collapsedNodes = map[int64]bool{}
	a.resultLimit = defaultResultLimit
	a.resultFilterKey = ""
	a.queryReadyAt = time.Time{}
	a.reloadAt = time.Time{}
}

func (a *App) reload() {
	if a.backend.CurrentRoot() == "" {
		return
	}
	a.queryReadyAt = time.Time{}
	a.reloadAt = time.Time{}
	a.seenVersion = a.changeVersion.Load()
	a.scanHealth = a.backend.ScanHealth()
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
		if a.nodeFilter > 0 && !hasVirtualNode(nodes, a.nodeFilter) {
			a.nodeFilter = 0
			a.resultIndex = -1
		}
	}
	filterKey := a.filterStateKey()
	if filterKey != a.resultFilterKey {
		a.resultFilterKey = filterKey
		a.resultLimit = defaultResultLimit
		a.resultIndex = -1
	}
	if a.resultLimit < defaultResultLimit {
		a.resultLimit = defaultResultLimit
	}
	filter := library.SearchFilter{
		Query:          a.query,
		Status:         a.status,
		Missing:        a.missing,
		Kind:           a.kind,
		NodeID:         a.nodeFilter,
		Unorganized:    a.unorganized,
		DateFrom:       a.dateFrom,
		DateTo:         a.dateTo,
		SortColumn:     a.sortColumn,
		SortDescending: a.sortDescending,
		Limit:          a.resultLimit,
	}
	if a.tagFilter != "" {
		filter.Tags = []string{a.tagFilter}
	}
	search, searchErr := a.backend.Search(filter)
	if searchErr == nil {
		a.results = search.Items
		a.total = search.Total
		a.syncBulkItems()
		if a.selectedID != "" && !resultContains(a.results, a.selectedID) {
			a.clearSelectedItem()
		}
	}
	if a.selectedID != "" {
		if selected, err := a.backend.GetItem(a.selectedID); err == nil {
			a.selected = &selected
		} else {
			a.clearSelectedItem()
		}
	}
	if appView(a.view) == viewQueue {
		a.reloadQueue()
	}
}

func (a *App) filterStateKey() string {
	missing := ""
	if a.missing != nil {
		missing = fmt.Sprintf("%t", *a.missing)
	}
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%d\x00%t\x00%s\x00%s",
		a.query, a.status, missing, a.kind, a.tagFilter, a.nodeFilter, a.unorganized,
		a.dateFrom.Format(time.RFC3339Nano), a.dateTo.Format(time.RFC3339Nano))
}

func resultContains(items []library.Item, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func (a *App) clearSelectedItem() {
	a.selectedID = ""
	a.selected = nil
	a.preview = nil
	a.previewID = ""
	a.previewState = previewNone
	a.previewError = ""
	a.resultIndex = -1
	a.locationModal = false
}

func (a *App) loadMoreResults() {
	if len(a.results) >= a.total {
		return
	}
	a.resultLimit += resultPageSize
	if a.resultLimit > a.total {
		a.resultLimit = a.total
	}
	a.reload()
}

func (a *App) reloadQueue() {
	var items []library.Item
	seen := map[string]bool{}
	for _, status := range []string{library.StatusFailed, library.StatusProcessing, library.StatusQueued} {
		result, err := a.backend.Search(library.SearchFilter{Status: status, Limit: 300})
		if err == nil {
			for _, item := range result.Items {
				if !seen[item.ID] {
					items = append(items, item)
					seen[item.ID] = true
				}
			}
		}
	}
	for _, refreshStatus := range []string{library.StatusFailed, library.StatusProcessing, library.StatusQueued} {
		result, err := a.backend.Search(library.SearchFilter{RefreshStatus: refreshStatus, Limit: 300})
		if err == nil {
			for _, item := range result.Items {
				if !seen[item.ID] {
					items = append(items, item)
					seen[item.ID] = true
				}
			}
		}
	}
	if a.stats.Missing > 0 {
		missing := true
		if result, err := a.backend.Search(library.SearchFilter{Missing: &missing, Limit: 100}); err == nil {
			for _, item := range result.Items {
				if !seen[item.ID] {
					items = append(items, item)
					seen[item.ID] = true
				}
			}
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
	a.previewState = previewNone
	a.previewError = ""
	if item.Kind == library.KindImage && !item.Missing {
		a.previewState = previewLoading
		path := filepath.Join(a.backend.CurrentRoot(), filepath.FromSlash(item.RelPath))
		a.loadPreview(id, path)
	} else if item.Kind == library.KindImage {
		a.previewState = previewFailed
		a.previewError = "原文件已缺失，无法生成预览"
	}
}

func (a *App) loadPreview(id, path string) {
	go func() {
		info, err := os.Stat(path)
		if err != nil {
			a.setPreviewFailure(id, "无法读取原文件，无法生成预览")
			return
		}
		if info.Size() > 24<<20 {
			a.setPreviewFailure(id, "图片超过 24 MB，暂不生成缩略预览")
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			a.setPreviewFailure(id, "读取图片失败，无法生成预览")
			return
		}
		source, err := ui.DecodeImage(data)
		if err != nil {
			a.setPreviewFailure(id, "无法解码图片，文件可能已损坏或格式不受支持")
			return
		}
		a.update(func() {
			if a.selectedID == id {
				a.preview = source
				a.previewID = id
				a.previewState = previewReady
				a.previewError = ""
			}
		})
	}()
}

func (a *App) setPreviewFailure(id, message string) {
	a.update(func() {
		if a.selectedID == id {
			a.preview = nil
			a.previewID = ""
			a.previewState = previewFailed
			a.previewError = message
		}
	})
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
	a.toastDescription = ""
	a.toastAction = ""
	a.toastOnAction = nil
	a.toastTimeout = 0
	a.toastKind = kind
}

func (a *App) notifyUndo(message string, undo func() error) {
	a.toastTitle = message
	a.toastDescription = ""
	a.toastAction = "撤销"
	a.toastTimeout = 8 * time.Second
	a.toastKind = feedback.ToastSuccess
	a.toastOnAction = func() {
		a.run(func() {
			err := undo()
			a.update(func() {
				if err != nil {
					a.notify("撤销失败："+err.Error(), feedback.ToastError)
					return
				}
				a.notify("已撤销上一步操作", feedback.ToastSuccess)
				a.reload()
			})
		})
	}
}

func (a *App) flushToast(c *ui.Context) {
	if a.toastTitle == "" {
		return
	}
	timeout := a.toastTimeout
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	feedback.ShowToast(c, feedback.ToastProps{
		Title: a.toastTitle, Description: a.toastDescription, Type: a.toastKind,
		Timeout: timeout, Action: a.toastAction, OnAction: a.toastOnAction,
	})
	a.toastTitle = ""
	a.toastDescription = ""
	a.toastAction = ""
	a.toastOnAction = nil
	a.toastTimeout = 0
	feedback.ToastHost(c, feedback.ToastHostProps{})
}

func (a *App) selectedIDs() []string {
	var ids []string
	for id := range a.bulkSelection.All() {
		ids = append(ids, id)
	}
	return ids
}

func (a *App) clearBulkSelection() {
	a.bulkSelection.Clear()
	clear(a.bulkItems)
}

func (a *App) selectBulkItem(item library.Item) {
	if a.bulkItems == nil {
		a.bulkItems = map[string]library.Item{}
	}
	a.bulkSelection.Add(item.ID)
	a.bulkItems[item.ID] = item
}

func (a *App) unselectBulkItem(id string) {
	a.bulkSelection.Remove(id)
	delete(a.bulkItems, id)
}

func (a *App) syncBulkItems() {
	if a.bulkItems == nil {
		a.bulkItems = map[string]library.Item{}
	}
	for _, item := range a.results {
		if a.bulkSelection.Has(item.ID) {
			a.bulkItems[item.ID] = item
		}
	}
}

func (a *App) selectedBulkItems() []library.Item {
	items := make([]library.Item, 0, a.bulkSelection.Len())
	for id := range a.bulkSelection.All() {
		if item, ok := a.bulkItems[id]; ok {
			items = append(items, item)
			continue
		}
		found := false
		for _, item := range a.results {
			if item.ID == id {
				items = append(items, item)
				found = true
				break
			}
		}
		if found || a.backend == nil {
			continue
		}
		if item, err := a.backend.GetItem(id); err == nil {
			items = append(items, item)
		}
	}
	return items
}

func (a *App) allVisibleSelected() bool {
	if len(a.results) == 0 {
		return false
	}
	for _, item := range a.results {
		if !a.bulkSelection.Has(item.ID) {
			return false
		}
	}
	return true
}

func (a *App) toggleAllVisibleSelection() {
	if a.allVisibleSelected() {
		for _, item := range a.results {
			a.unselectBulkItem(item.ID)
		}
		return
	}
	for _, item := range a.results {
		a.selectBulkItem(item)
	}
}

func (a *App) selectionOutsideVisible() int {
	visible := make(map[string]bool, len(a.results))
	for _, item := range a.results {
		visible[item.ID] = true
	}
	outside := 0
	for id := range a.bulkSelection.All() {
		if !visible[id] {
			outside++
		}
	}
	return outside
}

func (a *App) rescanLibrary() {
	if a.scanning {
		return
	}
	a.scanning = true
	a.run(func() {
		err := a.backend.Scan()
		a.update(func() {
			a.scanning = false
			a.scanHealth = a.backend.ScanHealth()
			if err != nil {
				a.notify("扫描失败："+err.Error(), feedback.ToastError)
			} else {
				a.notify("资料库扫描完成", feedback.ToastSuccess)
			}
			a.reload()
		})
	})
}

func scanHealthPresentation(health library.ScanHealth, scanning bool, p palette, now time.Time) (string, ui.Color, string) {
	if scanning {
		return "正在扫描", p.accent, "正在重新扫描资料库"
	}
	if health.LastError != "" {
		tip := "上次扫描失败：" + health.LastError
		if !health.LastSuccess.IsZero() {
			tip += "；上次成功：" + formatScanTime(health.LastSuccess, now)
		}
		return "扫描异常", p.danger, tip
	}
	if health.WatcherError != "" {
		return "监听异常", p.warning, "文件监听异常：" + health.WatcherError + "；Casebook 仍会定期扫描资料库"
	}
	if health.LastSuccess.IsZero() {
		return "尚未完成扫描", p.faint, "资料库还没有完成首次扫描"
	}
	tip := "上次成功扫描：" + health.LastSuccess.Local().Format("2006-01-02 15:04:05")
	if !health.LastAttempt.IsZero() && health.LastAttempt.After(health.LastSuccess) {
		tip += "；最近尝试：" + health.LastAttempt.Local().Format("2006-01-02 15:04:05")
	}
	return "上次扫描 " + formatScanTime(health.LastSuccess, now), p.muted, tip
}

func formatScanTime(value time.Time, now time.Time) string {
	local := value.Local()
	today := now.Local().Format("2006-01-02")
	if local.Format("2006-01-02") == today {
		return local.Format("15:04")
	}
	return local.Format("01-02 15:04")
}

func (a *App) actionError(err error) {
	if err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	a.reload()
}

func (a *App) openCreateNode(parentID int64) {
	a.createParentID = parentID
	a.nodeNameInput = ""
	a.createNodeModal = true
}

func (a *App) openRenameNode(node library.VirtualNode) {
	a.renameNodeID = node.ID
	a.renameNodeName = node.Name
	a.renameNodeModal = true
}

func (a *App) openDeleteNode(id int64) {
	impact, err := a.backend.NodeDeletionImpact(id)
	if err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	a.deleteNodeID = id
	a.deleteImpact = impact
	a.deleteNode = true
}

func (a *App) deleteNodeAndReload() {
	losesFilter := a.nodeFilter > 0 && a.nodeInSubtree(a.nodeFilter, a.deleteNodeID)
	if err := a.backend.DeleteNode(a.deleteNodeID); err != nil {
		a.notify(err.Error(), feedback.ToastError)
		return
	}
	if losesFilter {
		a.nodeFilter = 0
		a.resultIndex = -1
	}
	delete(a.collapsedNodes, a.deleteNodeID)
	a.deleteNode = false
	a.deleteNodeID = 0
	a.deleteImpact = library.NodeDeletionImpact{}
	a.reload()
	a.notify("已删除虚拟目录；原文件和资料条目保持不变", feedback.ToastSuccess)
}

func (a *App) nodeInSubtree(nodeID, rootID int64) bool {
	if nodeID <= 0 || rootID <= 0 {
		return false
	}
	parent := make(map[int64]int64, len(a.nodes))
	for _, node := range a.nodes {
		parent[node.ID] = node.ParentID
	}
	for current := nodeID; current > 0; current = parent[current] {
		if current == rootID {
			return true
		}
	}
	return false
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
