package gui

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/catalog"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// pageHeader 内容区统一页头（左对齐返回按钮 + morph 标题 + 副标题 + 右侧操作区）。
func (a *App) pageHeader(c *ui.Context, p pal, title, subtitle string, extra ...func()) {
	hasBack := a.route == RouteDetail || a.route == RouteReader
	leftPad := gutter
	gap := sp3
	if hasBack {
		leftPad = sp3
		gap = sp1
	}
	ui.Row(c).MinHeight(54).Padding(sp3, gutter, sp3, leftPad).Gap(gap).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.line()).Shrink(0).Children(func() {
		if hasBack {
			if b := action.ActionIcon(c, lucide.ChevronLeft(), action.ActionIconProps{
				Size: theme.Small, GlyphSize: 16, Title: "返回 (Esc)",
			}).Width(26).Height(28); b.Clicked() {
				a.back()
			}
		}
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			t := ui.Text(c, title).FontSize(17).FontWeight(650).TextColor(p.text()).SingleLine()
			morphText(t)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11.5).TextColor(p.faint()).SingleLine()
			}
		})
		if len(extra) > 0 && extra[0] != nil {
			ui.Row(c).Gap(sp2).AlignItems(ui.Center).Shrink(0).Children(extra[0])
		}
	})
}

// choiceSwitch 统一开关。
func choiceSwitch(c *ui.Context, v *bool) ui.Element {
	return choice.Switch(c, v, choice.SwitchProps{Size: theme.Middle})
}

// bookCardProps 统一书卡属性（浏览 / 书库 / 账号共用同一卡片样式与交互）。
type bookCardProps struct {
	Key        string
	Book       *reader.Book
	Status     string
	Words      int
	SubText    string  // 替代作者行的文本（如历史记录时间）
	Downloaded bool    // 显示「已缓存」角标
	Progress   float64 // 0..1 阅读进度条
	OnOpen     func()
}

// bookCardView 统一书卡组件：固定 2:3 封面、完整卡片可点击、右键菜单、悬停上浮阴影。
func (a *App) bookCardView(c *ui.Context, p pal, pr bookCardProps, idx int) {
	b := pr.Book
	card := ui.Column(c).Key(pr.Key).Gap(sp2).Cursor(ui.CursorPointer).
		Transition(gridEnter(idx))
	cardLift(card, card.Hovered(), card.Pressed())
	a.bookMenu(c, card, b)

	card.Children(func() {
		// 封面容器（严格 2:3 比例）
		cv := ui.Box(c).Radius(radius).Clip().FillWidth().
			AspectRatio(2.0 / 3.0).Background(p.surface2())
		cardShadow(cv, p, card.Hovered())
		cv.Children(func() {
			if bm := a.cov.bitmap(b.Cover, b.URL); bm != nil {
				ui.Image(c, bm).Fit(ui.Cover).Fill()
			} else {
				coverPlaceholder(c, b.Title)
			}
			// 左上角状态标签（小巧半透明徽标）
			if pr.Status != "" {
				badgeBg := ui.RGBA(22, 119, 255, 0.86)
				if pr.Status == "已完结" {
					badgeBg = ui.RGBA(22, 163, 74, 0.86)
				}
				ui.Box(c).Absolute().Top(6).Left(6).Padding(2, 6).Radius(5).
					Background(badgeBg).IgnoreInput(true).Children(func() {
					ui.Text(c, pr.Status).FontSize(10).FontWeight(550).
						TextColor(ui.RGB(255, 255, 255)).SingleLine()
				})
			}
			// 右上角「已缓存」标识
			if pr.Downloaded {
				ui.Box(c).Absolute().Top(6).Right(6).Size(20, 20).Radius(10).Center().
					Background(ui.RGBA(22, 163, 74, 0.90)).IgnoreInput(true).Children(func() {
					ui.Icon(c, lucide.Check()).FontSize(11).TextColor(ui.RGB(255, 255, 255))
				})
			}
			// 底部阅读进度条（百分比宽度，自适应列宽）
			if pr.Progress > 0 && pr.Progress < 1 {
				pct := float32(pr.Progress * 100)
				if pct < 2 {
					pct = 2
				}
				ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(3).
					Background(ui.RGBA(0, 0, 0, 0.28)).IgnoreInput(true).Children(func() {
					ui.Box(c).Height(3).WidthPercent(pct).Background(p.tk.Info)
				})
			}
		})

		// 标题（固定两行高度，避免高矮不齐）
		ui.Text(c, b.Title).FontSize(12.5).FontWeight(550).TextColor(p.text()).
			Lines(2, 2).LineHeight(1.38)

		// 底行：作者 / 副文本 + 字数
		sub := pr.SubText
		if sub == "" {
			sub = firstNonEmptyStr(b.Author, "未知作者")
		}
		ui.Row(c).Gap(sp1).AlignItems(ui.Center).Children(func() {
			ui.Text(c, sub).FontSize(11).TextColor(p.faint()).SingleLine().Grow(1)
			if pr.Words > 0 {
				ui.Text(c, formatWords(pr.Words)).FontSize(10.5).TextColor(p.faint()).Shrink(0)
			}
		})
	})

	if card.Clicked() && pr.OnOpen != nil {
		pr.OnOpen()
	}
}

func formatWords(w int) string {
	if w >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(w)/10000)
	}
	return fmt.Sprintf("%d 字", w)
}

// bookGrid 书封网格（统一列宽与间距）。
func bookGrid(c *ui.Context, n int, item func(i int)) {
	layout.Grid(c, layout.GridProps{MaxItemWidth: 164, MaxColumns: 8, Gap: cardGap}).
		Padding(0, 0, sp6, 0).Children(func() {
		for i := 0; i < n; i++ {
			item(i)
		}
	})
}

// bookMenu 书卡右键菜单：阅读 / 下载 / 收藏 / 继续上次 / 打开原站 / 复制链接。
func (a *App) bookMenu(c *ui.Context, card ui.Element, b *reader.Book) {
	if b == nil {
		return
	}
	fav := store.IsFavorited(b.ID)
	favLabel := "收藏到站点书架"
	favIcon := lucide.Heart()
	if fav {
		favLabel = "从站点书架移除"
		favIcon = lucide.HeartOff()
	}

	items := []overlay.MenuItem{
		{Key: "read", Label: "开始阅读", Icon: lucide.BookOpen(), Hotkey: "mod+enter"},
		{Key: "download", Label: "下载 EPUB…", Icon: lucide.Download(), Hotkey: "mod+d"},
	}
	if pg, ok := store.GetProgress(b.ID); ok && pg.ChapterID != "" {
		items = append(items, overlay.MenuItem{
			Key: "resume", Label: fmt.Sprintf("继续阅读（第 %d 章）", pg.Done), Icon: lucide.Play(),
		})
	}
	items = append(items,
		overlay.MenuItem{Divider: true},
		overlay.MenuItem{Key: "fav", Label: favLabel, Icon: favIcon, Hotkey: "mod+l"},
	)
	if b.URL != "" {
		items = append(items,
			overlay.MenuItem{Divider: true},
			overlay.MenuItem{Key: "open", Label: "在原站打开", Icon: lucide.ExternalLink()},
			overlay.MenuItem{Key: "copy", Label: "复制书籍链接", Icon: lucide.Link()},
		)
	}

	switch overlay.ContextMenu(c, card, overlay.DropdownMenuProps{Items: items}) {
	case "read":
		a.openAndRead(b)
	case "download":
		a.openDownloadPicker(b)
	case "resume":
		if pg, ok := store.GetProgress(b.ID); ok {
			a.openAndReadAt(b, pg.VolumeIdx, pg.ChapterIdx)
		}
	case "fav":
		a.toggleSiteFavorite(b)
	case "open":
		if b.URL != "" {
			_ = mygo.Shell.OpenExternal(b.URL)
		}
	case "copy":
		if b.URL != "" {
			mygo.Clipboard.WriteText(b.URL)
			a.notify("链接已复制", 1)
		}
	}
}

// openAndRead 打开书并进入阅读（结构还没拉时先拉）。
func (a *App) openAndRead(b *reader.Book) {
	if len(b.Volumes) > 0 {
		a.book = b
		a.startReading()
		return
	}
	a.pendingRead = true
	a.openBook(catalog.Book{ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover, URL: b.URL})
}

// openAndReadAt 打开书并跳到指定章。
func (a *App) openAndReadAt(b *reader.Book, vol, ch int) {
	a.pendingRead = true
	a.pendingVol, a.pendingCh = vol, ch
	if len(b.Volumes) > 0 {
		a.book = b
		a.gotoChapter(vol, ch)
		return
	}
	a.openBook(catalog.Book{ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover, URL: b.URL})
}

// gotoChapter 跳到指定章并进入阅读。
func (a *App) gotoChapter(vol, ch int) {
	if a.book == nil || vol < 0 || vol >= len(a.book.Volumes) {
		return
	}
	if ch < 0 || ch >= len(a.book.Volumes[vol].Chapters) {
		return
	}
	a.readVol, a.readCh = vol, ch
	a.readerErr = ""
	a.go_(RouteReader, 1)
	a.loadReaderChapter()
}

// iconButton 带图标的 Lobe UI 按钮。
func iconButton(c *ui.Context, icon *ui.SVG, label string, p action.ButtonProps) ui.Element {
	b := action.StyleButton(c, ui.ButtonBase(c).Label(label), "", p)
	glyph := float32(14)
	if p.Size == theme.Small {
		glyph = 12.5
	} else if p.Size == theme.Large {
		glyph = 15.5
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(glyph).Shrink(0)
		}
		if label != "" {
			ui.Text(c, label).SingleLine()
		}
	})
	return b
}

var _ = layout.DividerProps{}
