// Package gui 轻之国度客户端：搜索浏览 / 下载 / 阅读 / 导出 / 账号同步。
package gui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/catalog"
	"lnfdler/internal/lnfun"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// Route 页面路由。
type Route int

const (
	RouteBrowse    Route = iota // 搜索/浏览
	RouteDiscover               // 榜单推荐（排行/好书/热门/最近更新）
	RouteDetail                 // 书籍详情 + 目录
	RouteReader                 // 阅读
	RouteLibrary                // 书库
	RouteDownloads              // 下载
	RouteSettings               // 设置
	RouteAccount                // 账号（书架/历史/站内信）
)

func (r Route) key() string {
	switch r {
	case RouteDiscover:
		return "discover"
	case RouteDetail:
		return "detail"
	case RouteReader:
		return "reader"
	case RouteLibrary:
		return "library"
	case RouteDownloads:
		return "downloads"
	case RouteSettings:
		return "settings"
	case RouteAccount:
		return "account"
	}
	return "browse"
}

func (r Route) label() string {
	switch r {
	case RouteDiscover:
		return "榜单"
	case RouteDetail:
		return "书籍详情"
	case RouteReader:
		return "阅读"
	case RouteLibrary:
		return "书库"
	case RouteDownloads:
		return "下载"
	case RouteSettings:
		return "设置"
	case RouteAccount:
		return "账号"
	}
	return "浏览"
}

type toastNotice struct {
	msg  string
	kind int // 1=success, 2=error, 0=info
}

// App 应用状态。
type App struct {
	win *mygo.Window
	svc *Service
	cov *coverCache
	set store.Settings
	inv func()

	route      Route
	prevRoute  Route
	detailFrom Route // 记录从哪个一级页面进入详情，返回时回到原处
	dir        int32

	navCollapsed bool

	// ---- 浏览 ----
	q            catalog.Query
	workIdx      int // 持久索引，保证 Segmented 滑块动画不断裂
	results      []catalog.Book
	total        int
	page         int
	hasNext      bool
	tags         []catalog.Tag
	tagsExpanded bool
	loading      bool
	errMsg       string
	searched     bool
	animSeq      int

	// ---- 分段选择器持久索引（确保 l-mygo Segmented 平滑滑动）----
	themeModeIdx   int
	lineHeightIdx  int
	readerWidthIdx int
	readerThemeIdx int

	// ---- 榜单推荐 ----
	discTab    int // 0 综合热度榜 1 新书榜 2 全站热门 3 最近更新
	discItems  [4][]catalog.Book
	discTotal  [4]int
	discPage   [4]int
	discLoaded [4]bool
	discBusy   [4]bool
	discErr    [4]string
	discPromo  []catalog.Book
	discStatus catalog.Status
	discRead   catalog.ReadFilter

	// ---- 详情 ----
	book            *reader.Book
	bookErr         string
	bookBusy        bool
	openVols        map[string]bool
	activeVol       int
	summaryExpanded bool

	// ---- 阅读 ----
	readVol        int
	readCh         int
	readerScroll   int
	readerBusy     bool
	readerErr      string
	tocOpen        bool
	readerOptsOpen bool

	// ---- 书库 ----
	shelfTab int // 0 全部 1 已缓存 2 收藏 3 书签 4 最近打开

	// ---- 下载 ----
	jobs []*Job

	// ---- 待执行的阅读跳转（书结构还在拉时用）----
	pendingRead bool
	pendingVol  int
	pendingCh   int

	// 快捷键浮层 & 下载选卷弹窗
	helpOpen      bool
	dlPickerOpen  bool
	dlPickerBusy  bool
	dlPickerErr   string
	dlPickerBook  *reader.Book
	dlPickerSel   map[int]bool
	dlPickerMerge bool

	// ---- 账号 ----
	loginOpen   bool
	loginUser   string
	loginPass   string
	loginBusy   bool
	loginErr    string
	me          *accountView
	syncing     bool
	shelfRemote []store.ShelfBook
	histRemote  []store.ShelfBook
	unread      unreadView
	accTab      int
	msgKind     string
	msgPage     int
	msgTotal    int
	msgs        []lnfun.Message
	msgBusy     bool

	// ---- 全局提示 ----
	toast         string
	toastAt       time.Time
	toastKind     int
	pendingToasts []toastNotice

	// ---- 网络与代理 ----
	proxyModeIdx int    // Segmented 持久下标
	netStatus    string // 当前链路与自检结果
	netProbing   bool
}

// Job 一个下载/导出任务。
type Job struct {
	ID          string
	BookID      string
	Title       string
	Cover       string
	Mode        string // full / volume / volumes
	Volume      int
	Volumes     []int
	SplitExport bool
	Stage       string // structure / content / build / write
	Done        int
	Total       int
	State       string // running / done / failed / canceled / queued
	Err         string
	Path        string
	Started     time.Time
	Finished    time.Time
	cancel      context.CancelFunc
}

// Ratio 进度 0..1。
func (j *Job) Ratio() float32 {
	if j.Total <= 0 {
		return 0
	}
	r := float32(j.Done) / float32(j.Total)
	if r > 1 {
		r = 1
	}
	return r
}

// New 创建应用。
func New() *App {
	s := store.GetSettings()
	q := catalog.DefaultQuery()
	if s.LastQuery != "" {
		q.Keyword = s.LastQuery
	}
	if s.LastWork != "" {
		q.Work = catalog.WorkType(s.LastWork)
	}
	if s.LastSort != "" {
		q.Sort = catalog.Sort(s.LastSort)
	}
	app := &App{
		set:        s,
		q:          q,
		route:      RouteBrowse,
		prevRoute:  RouteBrowse,
		detailFrom: RouteBrowse,
		dir:        1,
		discStatus: catalog.StatusAll,
		discRead:   catalog.ReadAll,
		discPage:   [4]int{1, 1, 1, 1},
		openVols:   map[string]bool{},
		msgKind:    "system",
		msgPage:    1,
	}
	app.syncSegmentedIndices()
	app.netStatus = "点击「测试连接」检查当前代理链路"
	return app
}

// Content 视图。
func (a *App) Content() *ui.Content { return ui.View(a.view) }

// Attach 绑定窗口。
func (a *App) Attach(w *mygo.Window) {
	a.win = w
	if len(logoPNG) > 0 {
		_ = w.SetIcon(logoPNG)
	}
	_ = mygo.App.Dock.SetIcon(logoPNG)
	a.cov = newCoverCache(func() {
		if a.inv != nil {
			a.inv()
		}
	})
	a.svc = NewService()
	a.loadJobs()

	// 恢复登录态
	if acc := store.GetAccount(); acc != nil {
		a.svc.HTTP.SetSecurityKey(acc.SecurityKey)
		a.me = &accountView{UID: acc.UID, Nickname: acc.Nickname, Avatar: acc.Avatar}
		if c := store.GetAccountCache(); len(c.Shelf) > 0 || len(c.History) > 0 {
			a.shelfRemote = c.Shelf
			a.histRemote = c.History
		}
		if u := store.GetUnread(); u.All > 0 {
			a.unread = unreadView{
				All: u.All, Reply: u.Reply, Mention: u.Mention,
				Like: u.Like, System: u.System, DM: u.DM, Fan: u.Fan,
			}
		}
		go a.syncAccount()
	}

	// 首屏自动拉一页并初始化标签表
	go a.search(1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		if tags := a.svc.Filters.Ensure(ctx, a.svc.Catalog); len(tags) > 0 {
			a.post(func() { a.tags = tags })
		}
	}()
}

func (a *App) post(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// notify 弹出一条 Lobe Toast 提示。
func (a *App) notify(msg string, kind int) {
	a.toast = msg
	a.toastAt = time.Now()
	a.toastKind = kind
	a.pendingToasts = append(a.pendingToasts, toastNotice{msg: msg, kind: kind})
	if a.inv != nil {
		a.inv()
	}
}

func (a *App) flushToasts(c *ui.Context) {
	if len(a.pendingToasts) == 0 {
		return
	}
	list := a.pendingToasts
	a.pendingToasts = nil
	for _, it := range list {
		typ := feedback.ToastInfo
		switch it.kind {
		case 1:
			typ = feedback.ToastSuccess
		case 2:
			typ = feedback.ToastError
		}
		feedback.ShowToast(c, feedback.ToastProps{
			Description: it.msg,
			Type:        typ,
			Timeout:     3200 * time.Millisecond,
		})
	}
}

// go_ 切页。
func (a *App) go_(r Route, dir int32) {
	if a.route == r {
		return
	}
	if r == RouteDetail && a.route != RouteReader && a.route != RouteDetail {
		a.detailFrom = a.route
	}
	a.prevRoute = a.route
	a.dir = dir
	a.route = r
}

func routeTabOrder(r Route) int {
	switch r {
	case RouteBrowse:
		return 0
	case RouteDiscover:
		return 1
	case RouteLibrary:
		return 2
	case RouteDownloads:
		return 3
	case RouteSettings:
		return 4
	case RouteAccount:
		return 5
	}
	return 0
}

// navDir 根据一级侧栏顺序计算左右切换方向（下移从右进 +1，上移从左进 -1）。
func (a *App) navDir(target Route) int32 {
	cur := a.route
	if cur == RouteDetail || cur == RouteReader {
		cur = a.detailFrom
	}
	if routeTabOrder(target) < routeTabOrder(cur) {
		return -1
	}
	return 1
}

// navTo 通过侧栏或顶栏切换一级页面，自动附带左右方向。
func (a *App) navTo(r Route) {
	a.go_(r, a.navDir(r))
}

// back 返回上一级。
func (a *App) back() {
	switch a.route {
	case RouteReader:
		a.tocOpen = false
		a.readerOptsOpen = false
		a.go_(RouteDetail, -1)
	case RouteDetail:
		target := a.detailFrom
		if target == RouteDetail || target == RouteReader {
			target = RouteBrowse
		}
		a.go_(target, -1)
	case RouteLibrary, RouteDownloads, RouteSettings, RouteAccount:
		a.go_(RouteBrowse, -1)
	}
}

// view 整窗桌面外壳。
func (a *App) view(c *ui.Context) {
	applyAppTheme(c, a.set.ThemeMode)
	a.inv = c.Invalidate
	p := newPal(c)

	a.flushToasts(c)

	root := ui.Column(c).Fill()
	if !c.Vibrancy() {
		root.Background(p.bg())
	}
	root.Children(func() {
		a.titlebar(c, p)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.sidebar(c, p)
			a.contentCard(c, p)
		})
	})
	feedback.ToastHost(c, feedback.ToastHostProps{Placement: feedback.ToastBottomRight})
	a.downloadPickerModal(c, p)
	a.shortcutsHelp(c, p)
	a.loginModal(c, p)
	a.shortcuts(c)
}

// contentCard 右侧主工作区圆角卡片（遵循 Lobe Desktop 风格）。
func (a *App) contentCard(c *ui.Context, p pal) {
	edge := p.line2()
	if p.tk.Dark {
		edge = p.line()
	}
	ui.Box(c).Grow(1).Basis(0).MinWidth(0).Margin(0, sp2, sp2, 0).
		Radius(p.tk.BorderRadiusLG).Background(p.surface()).Border(1, edge).Clip().
		Children(func() {
			a.routes(c, p)
		})
}

// routes 页面切换（侧栏左右平切；仅浏览/书库 <-> 详情启用封面 Match 飞行）。
func (a *App) routes(c *ui.Context, p pal) {
	var match any
	if a.book != nil && (a.route == RouteDetail || a.prevRoute == RouteDetail) &&
		a.route != RouteReader && a.prevRoute != RouteReader {
		match = "book:" + a.book.ID
	}
	tr := pageTransition(a.dir, match)
	ui.Box(c).Fill().Key(a.route.key()).Transition(tr).Children(func() {
		switch a.route {
		case RouteBrowse:
			a.browseView(c, p)
		case RouteDiscover:
			a.discoverView(c, p)
		case RouteDetail:
			a.detailView(c, p)
		case RouteReader:
			a.readerView(c, p)
		case RouteLibrary:
			a.libraryView(c, p)
		case RouteDownloads:
			a.downloadsView(c, p)
		case RouteSettings:
			a.settingsView(c, p)
		case RouteAccount:
			a.accountPage(c, p)
		}
	})
}

// shortcuts 全局快捷键。
func (a *App) shortcuts(c *ui.Context) {
	c.OnWindowShortcut(0, ui.KeyF1, func() { a.helpOpen = !a.helpOpen })
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if a.helpOpen {
			a.helpOpen = false
			return
		}
		if a.loginOpen {
			a.loginOpen = false
			return
		}
		if a.tocOpen {
			a.tocOpen = false
			return
		}
		if a.readerOptsOpen {
			a.readerOptsOpen = false
			return
		}
		if a.route != RouteBrowse {
			a.back()
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyB, func() { a.navCollapsed = !a.navCollapsed })
	c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() { a.saveSettings() })

	for i, r := range []Route{RouteBrowse, RouteDiscover, RouteLibrary, RouteDownloads, RouteSettings} {
		r := r
		c.OnWindowShortcut(ui.Cmd, ui.Key(int(ui.Key1)+i), func() { a.navTo(r) })
	}

	// 阅读页翻章（弹窗开启时不触发）
	inReader := func() bool {
		return a.route == RouteReader && !a.helpOpen && !a.loginOpen
	}
	c.OnWindowShortcut(0, ui.KeyLeft, func() {
		if inReader() {
			a.readerPrev()
		}
	})
	c.OnWindowShortcut(0, ui.KeyRight, func() {
		if inReader() {
			a.readerNext()
		}
	})
	c.OnWindowShortcut(0, ui.KeyPageUp, func() {
		if inReader() {
			a.readerPrev()
		}
	})
	c.OnWindowShortcut(0, ui.KeyPageDown, func() {
		if inReader() {
			a.readerNext()
		}
	})
	c.OnWindowShortcut(0, ui.KeySpace, func() {
		if inReader() && !a.tocOpen {
			a.readerNext()
		}
	})

	c.OnWindowShortcut(ui.Cmd, ui.KeyR, func() {
		if a.route == RouteBrowse {
			a.search(a.page)
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyD, func() {
		if a.book != nil && (a.route == RouteDetail || a.route == RouteReader) {
			a.openDownloadPicker(a.book)
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyL, func() {
		if a.book != nil {
			a.toggleSiteFavorite(a.book)
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyEnter, func() {
		if a.book != nil && a.route == RouteDetail {
			a.startReading()
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyEqual, func() {
		a.set.FontSize = clampF(a.set.FontSize+1, 12, 30)
		store.PutSettings(a.set)
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyMinus, func() {
		a.set.FontSize = clampF(a.set.FontSize-1, 12, 30)
		store.PutSettings(a.set)
	})
	c.OnWindowShortcut(ui.Cmd, ui.Key0, func() {
		a.set.FontSize = 17
		store.PutSettings(a.set)
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyM, func() {
		if a.route == RouteReader {
			a.toggleBookmark()
		}
	})
}

func (a *App) saveSettings() {
	a.set.LastQuery = a.q.Keyword
	a.set.LastWork = string(a.q.Work)
	a.set.LastSort = string(a.q.Sort)
	store.PutSettings(a.set)
	a.notify("设置已保存", 1)
}

func (a *App) cycleThemeMode() {
	switch a.set.ThemeMode {
	case "system":
		a.set.ThemeMode = "light"
	case "light":
		a.set.ThemeMode = "dark"
	default:
		a.set.ThemeMode = "system"
	}
	store.PutSettings(a.set)
	a.syncSegmentedIndices()
	label := map[string]string{"system": "跟随系统", "light": "浅色模式", "dark": "深色模式"}[a.set.ThemeMode]
	a.notify("外观已切换："+label, 1)
}

// ---- 标题栏 ----

func (a *App) titlebar(c *ui.Context, p pal) {
	barInfo := c.TitleBar()
	h := titleH
	if barInfo.Height > 0 {
		h = barInfo.Height
	}
	leftPad := sp3
	if barInfo.Left > 0 {
		leftPad = max(barInfo.Left+sp2, 80)
	}
	rightPad := barInfo.Right + sp3

	bar := ui.Row(c).Height(h).Padding(0, rightPad, 0, leftPad).Gap(sp2).
		AlignItems(ui.Center).Shrink(0).DragWindow()
	bar.Children(func() {
		// 左侧品牌标识 + 面包屑（侧栏展开/合并按钮已移至侧栏顶部）
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			brandMark(c, 18)
			ui.Text(c, "轻之国度").FontSize(12.5).FontWeight(650).TextColor(p.text()).SingleLine()
		})

		crumbs := []nav.BreadcrumbItem{{
			Title: a.routeLabelRoot(),
			OnClick: func() {
				if a.route == RouteDetail || a.route == RouteReader {
					a.go_(a.detailFrom, -1)
				}
			},
		}}
		if a.book != nil && (a.route == RouteDetail || a.route == RouteReader) {
			crumbs = append(crumbs, nav.BreadcrumbItem{
				Title: clampRunes(a.book.Title, 20),
				OnClick: func() {
					if a.route == RouteReader {
						a.go_(RouteDetail, -1)
					}
				},
			})
		}
		if a.route == RouteReader && a.book != nil {
			flat := a.book.Flat()
			if idx := a.flatIndex(); idx >= 0 && idx < len(flat) {
				crumbs = append(crumbs, nav.BreadcrumbItem{
					Title: clampRunes(flat[idx].Chapter.Title, 18),
				})
			}
		}
		if len(crumbs) > 1 {
			ui.Box(c).Height(12).Width(1).Background(p.line()).Shrink(0)
			nav.Breadcrumb(c, nav.BreadcrumbProps{Items: crumbs}).FontSize(12)
		}

		// 中央/标题栏内嵌独立搜索框（不单独另起一行，无快捷键劫持）
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.Center).AlignItems(ui.Center).Gap(6).
			Padding(0, sp2, 0, sp2).Children(func() {
			if a.route != RouteReader {
				ui.Box(c).Grow(1).Basis(0).MaxWidth(340).MinWidth(180).Children(func() {
					field.SearchBar(c, &a.q.Keyword, field.SearchBarProps{
						Placeholder: "搜索书名、作者、译者…",
						Loading:     a.loading,
						Size:        theme.Small,
						Variant:     field.InputFilled,
						OnSearch:    func(string) { a.submitTopSearch() },
					})
				})
				if iconButton(c, lucide.Search(), "搜索", action.ButtonProps{
					Variant: action.Filled, Size: theme.Small,
				}).Clicked() {
					a.submitTopSearch()
				}
				if a.q.Keyword != "" || a.q.Tag != "" || a.q.Status != catalog.StatusAll || (a.q.ReadFilter != "" && a.q.ReadFilter != catalog.ReadAll) {
					if action.ActionIcon(c, lucide.RotateCcw(), action.ActionIconProps{
						Size: theme.Small, GlyphSize: 13, Title: "重置筛选",
					}).Clicked() {
						a.q.Keyword = ""
						a.q.Tag = ""
						a.q.Status = catalog.StatusAll
						a.q.ReadFilter = catalog.ReadAll
						a.q.Sort = catalog.SortRelevance
						a.search(1)
					}
				}
			}
		})

		// 右侧数量与工具按钮
		ui.Row(c).Gap(sp1).AlignItems(ui.Center).Shrink(0).Children(func() {
			if a.total > 0 && !a.loading && a.route == RouteBrowse {
				m := ui.Text(c, fmt.Sprintf("共 %d 部", a.total)).
					FontSize(11.5).TextColor(p.faint()).FontFeatures("tnum").Margin(0, sp1, 0, 0).Shrink(0)
				numeric(m, false)
			}
			themeIcon, themeTip := lucide.Monitor(), "外观：跟随系统（点击切换）"
			switch a.set.ThemeMode {
			case "light":
				themeIcon, themeTip = lucide.Sun(), "外观：浅色（点击切换）"
			case "dark":
				themeIcon, themeTip = lucide.Moon(), "外观：深色（点击切换）"
			}
			if b := action.ActionIcon(c, themeIcon, action.ActionIconProps{
				Size: theme.Small, GlyphSize: 14, Title: themeTip,
			}); b.Clicked() {
				a.cycleThemeMode()
			}
			if b := action.ActionIcon(c, lucide.CircleHelp(), action.ActionIconProps{
				Size: theme.Small, GlyphSize: 14, Title: "快捷键 (F1)",
			}); b.Clicked() {
				a.helpOpen = !a.helpOpen
			}
		})
	})
}

func (a *App) submitTopSearch() {
	a.search(1)
	if a.route != RouteBrowse {
		a.navTo(RouteBrowse)
	}
}

func (a *App) routeLabelRoot() string {
	switch a.route {
	case RouteDetail, RouteReader:
		return a.detailFrom.label()
	default:
		return a.route.label()
	}
}

// ---- 侧栏 ----

func (a *App) sidebar(c *ui.Context, p pal) {
	targetW := navW
	if a.navCollapsed {
		targetW = navWMin
	}
	col := ui.Column(c).Shrink(0).AlignSelf(ui.Stretch).Clip()
	// 非过冲平滑曲线驱动宽度；所有图标固定左侧 36px 槽位，展开/折叠零横向跳动
	w := col.AnimateTo("navW", targetW, ui.Animation{Duration: 180 * time.Millisecond, Ease: motion.SoftEase})
	openRatio := clampF((w-navWMin)/max(navW-navWMin, 1), 0, 1)
	col.Width(w)

	runningJobs := 0
	for _, j := range a.jobs {
		if j.State == "running" || j.State == "queued" {
			runningJobs++
		}
	}

	activeKey := a.route.key()
	if a.route == RouteDetail || a.route == RouteReader {
		activeKey = a.detailFrom.key()
	}

	type sideNavItem struct {
		route   Route
		label   string
		icon    *ui.SVG
		extra   string
		divider bool
	}
	navItems := []sideNavItem{
		{route: RouteBrowse, label: "浏览发现", icon: lucide.Compass()},
		{route: RouteDiscover, label: "榜单推荐", icon: lucide.Flame()},
		{route: RouteLibrary, label: "我的书库", icon: lucide.Library(), extra: nonzeroStr(len(store.Library()))},
		{route: RouteDownloads, label: "下载导出", icon: lucide.Download(), extra: nonzeroStr(runningJobs)},
		{divider: true},
		{route: RouteSettings, label: "偏好设置", icon: lucide.Settings()},
	}

	fadeText := func(col ui.Color) ui.Color {
		return ui.RGBA(col.R, col.G, col.B, (float32(col.A)/255.0)*openRatio)
	}

	col.Children(func() {
		// 侧栏最顶部：展开/收起切换按钮（固定 36px 槽位左对齐，与下方导航图标严格同列）
		ui.Box(c).Padding(2, 4, 2, 4).Shrink(0).Children(func() {
			toggleIcon := lucide.PanelLeftClose()
			toggleTip := "收起侧栏 (Ctrl+B)"
			if a.navCollapsed {
				toggleIcon = lucide.PanelLeftOpen()
				toggleTip = "展开侧栏 (Ctrl+B)"
			}
			tbtn := ui.ButtonBase(c).Label(toggleTip).Row().FillWidth().Height(30).
				Radius(radius).Cursor(ui.CursorPointer).AlignItems(ui.Center).Justify(ui.Start)
			hoverFill(tbtn, c, p, false)
			tbtn.Children(func() {
				ui.Box(c).Size(36, 30).Center().Shrink(0).Children(func() {
					ui.Icon(c, toggleIcon).FontSize(15).TextColor(p.dim())
				})
				if openRatio > 0.08 {
					ui.Text(c, "收起").FontSize(12).TextColor(fadeText(p.faint())).
						SingleLine().Grow(1).MinWidth(0)
				}
			})
			if tbtn.Clicked() {
				a.navCollapsed = !a.navCollapsed
			}
		})

		ui.Scroll(c).Grow(1).Basis(0).Padding(2, 4, sp2, 4).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, it := range navItems {
					if it.divider {
						ui.Box(c).Height(1).FillWidth().Margin(sp2, 6).Background(p.line())
						continue
					}
					it := it
					active := activeKey == it.route.key()
					row := ui.ButtonBase(c).Label(it.label).Row().FillWidth().Height(34).
						Radius(radius).Cursor(ui.CursorPointer).AlignItems(ui.Center).Justify(ui.Start)
					hoverFill(row, c, p, active)

					row.Children(func() {
						icColor := p.dim()
						if active {
							icColor = p.accent()
						}
						// 36px 固定槽位：navWMin=44 且左右各 4px 内边距时恰好居正中，展开时纹丝不动
						ui.Box(c).Size(36, 34).Center().Shrink(0).Children(func() {
							ui.Icon(c, it.icon).FontSize(15.5).TextColor(icColor)
						})
						if openRatio > 0.08 {
							lblColor := p.text()
							fw := 450
							if active {
								lblColor = p.accent()
								fw = 600
							}
							ui.Text(c, it.label).FontSize(12.5).FontWeight(fw).
								TextColor(fadeText(lblColor)).SingleLine().Grow(1).MinWidth(0)
							if it.extra != "" {
								ui.Box(c).Padding(1, 5).Radius(7).Margin(0, 6, 0, 2).
									Background(p.fill()).Shrink(0).Children(func() {
									ui.Text(c, it.extra).FontSize(10.5).TextColor(fadeText(p.faint())).
										FontFeatures("tnum").SingleLine()
								})
							}
						}
					})
					if row.Clicked() {
						a.navTo(it.route)
					}
				}
			})
		})

		// 底部账号卡片（同享 44px 对齐槽位）
		ui.Box(c).Padding(2, 4, sp2, 4).Shrink(0).Children(func() {
			a.accountPanel(c, p)
		})
	})
}

// syncSegmentedIndices 让所有 Segmented 持久索引与当前设置/筛选同步。
func (a *App) syncSegmentedIndices() {
	for i, w := range workChannels {
		if a.q.Work == w {
			a.workIdx = i
			break
		}
	}
	for i, m := range []string{"system", "light", "dark"} {
		if a.set.ThemeMode == m {
			a.themeModeIdx = i
			break
		}
	}
	for i, lh := range []float32{1.5, 1.8, 2.0, 2.3} {
		if a.set.LineHeight == lh {
			a.lineHeightIdx = i
			break
		}
	}
	for i, w := range []float32{640, 720, 840} {
		if a.set.ReaderWidth == w {
			a.readerWidthIdx = i
			break
		}
	}
	for i, th := range []string{"light", "warm", "sepia", "green", "dark"} {
		if a.set.ReaderTheme == th {
			a.readerThemeIdx = i
			break
		}
	}
	for i, m := range proxyModes {
		if a.set.ProxyMode == m.key {
			a.proxyModeIdx = i
			break
		}
	}
}

func nonzeroStr(n int) string {
	if n <= 0 {
		return ""
	}
	if n > 99 {
		return "99+"
	}
	return fmt.Sprint(n)
}

func chose[T any](cond bool, x, y T) T {
	if cond {
		return x
	}
	return y
}
