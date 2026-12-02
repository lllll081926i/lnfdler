package gui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/catalog"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// libraryView 书库页：全部 / 已缓存 / 收藏 / 书签 / 最近打开。
func (a *App) libraryView(c *ui.Context, p pal) {
	all := store.Library()
	hist := store.History()
	bms := store.Bookmarks()

	var cachedList, favList []store.ShelfBook
	for _, b := range all {
		if b.Downloaded {
			cachedList = append(cachedList, b)
		}
		if b.Favorited || b.From == "sync" || (b.From == "local" && !b.Downloaded) {
			favList = append(favList, b)
		}
	}

	ui.Column(c).Fill().Children(func() {
		a.pageHeader(c, p, "我的书库", fmt.Sprintf("藏书 %d · 书签 %d · 最近打开 %d", len(all), len(bms), len(hist)), func() {
			switch a.shelfTab {
			case 3:
				if len(bms) > 0 {
					if iconButton(c, lucide.Trash2(), "清空书签", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
						store.ClearBookmarks()
						a.notify("已清空书签", 1)
					}
				}
			case 4:
				if len(hist) > 0 {
					if iconButton(c, lucide.Trash2(), "清空最近", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
						store.ClearHistory()
						a.notify("已清空最近打开", 1)
					}
				}
			}
		})

		// 分栏 Tabs
		prevTab := a.shelfTab
		ui.Box(c).Padding(sp3, gutter, sp2, gutter).Shrink(0).Children(func() {
			nav.Tabs(c, &a.shelfTab, nav.TabsProps{
				Variant: nav.TabsRounded,
				Size:    theme.Middle,
				Items: []nav.TabItem{
					{Label: fmt.Sprintf("全部 (%d)", len(all)), Icon: lucide.Library()},
					{Label: fmt.Sprintf("已缓存 (%d)", len(cachedList)), Icon: lucide.HardDrive()},
					{Label: fmt.Sprintf("收藏 (%d)", len(favList)), Icon: lucide.Heart()},
					{Label: fmt.Sprintf("书签 (%d)", len(bms)), Icon: lucide.Bookmark()},
					{Label: fmt.Sprintf("最近打开 (%d)", len(hist)), Icon: lucide.History()},
				},
			}, nil)
		})
		if a.shelfTab != prevTab {
			a.animSeq++
		}

		ui.Scroll(c).Grow(1).Basis(0).Padding(sp2, gutter, gutter, gutter).Children(func() {
			switch a.shelfTab {
			case 0:
				a.shelfBookGrid(c, p, all, "书库为空", "在浏览页打开书籍并点「收藏到书架」或下载 EPUB，会自动收录到这里。")
			case 1:
				a.shelfBookGrid(c, p, cachedList, "暂无已缓存书籍", "下载全书或阅读加载过的书籍会显示在这里，支持离线阅读。")
			case 2:
				a.shelfBookGrid(c, p, favList, "暂无收藏", "登录后可自动同步轻之国度站点书架，也可右键书卡加入收藏。")
			case 3:
				a.bookmarkList(c, p, bms)
			case 4:
				a.historyGrid(c, p, hist)
			}
		})
	})
}

func (a *App) shelfBookGrid(c *ui.Context, p pal, list []store.ShelfBook, emptyTitle, emptyDesc string) {
	if len(list) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon: lucide.Library(), Title: emptyTitle, Description: emptyDesc, Page: true,
		})
		return
	}
	bookGrid(c, len(list), func(i int) {
		b := list[i]
		prog := b.Progress
		if pg, ok := store.GetProgress(b.ID); ok && pg.Total > 0 {
			prog = float64(pg.Done) / float64(pg.Total)
		}
		a.bookCardView(c, p, bookCardProps{
			Key:        fmt.Sprintf("sc:%d:%s", a.animSeq, b.ID),
			Book:       bookFromShelf(b),
			Status:     b.Status,
			Words:      b.Words,
			Downloaded: b.Downloaded,
			Progress:   prog,
			OnOpen:     func() { a.openShelfBook(b) },
		}, i)
	})
}

func (a *App) bookmarkList(c *ui.Context, p pal, bms []store.Bookmark) {
	if len(bms) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon: lucide.Bookmark(), Title: "暂无书签",
			Description: "在阅读页面按 Ctrl+M 或点击顶栏书签图标即可添加。", Page: true,
		})
		return
	}
	ui.Column(c).Gap(sp2).Children(func() {
		for i, bm := range bms {
			bm := bm
			row := ui.Row(c).Key("bm:"+bm.BookID+":"+bm.ChapterID).MinHeight(46).Padding(sp2, sp3).
				Gap(sp3).AlignItems(ui.Center).Radius(radius).
				Background(p.surface()).Border(1, p.line()).Transition(rowEnter(i))
			if row.Hovered() {
				row.Background(p.fill())
			}
			row.Children(func() {
				jump := ui.ButtonBase(c).Label(bm.Title + " " + bm.ChTitle).Row().Grow(1).MinWidth(0).
					Gap(sp3).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				jump.Children(func() {
					ui.Icon(c, lucide.Bookmark()).FontSize(15).TextColor(p.accent()).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, bm.ChTitle).FontSize(13).FontWeight(550).TextColor(p.text()).SingleLine()
						ui.Text(c, bm.Title).FontSize(11.5).TextColor(p.faint()).SingleLine()
					})
					ui.Text(c, humanTime(bm.At)).FontSize(11).TextColor(p.faint()).Shrink(0)
				})
				if jump.Clicked() {
					a.openAndReadAt(&reader.Book{ID: bm.BookID, Title: bm.Title}, bm.Volume, bm.Chapter)
				}
				if action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{
					Size: theme.Small, GlyphSize: 14, Danger: true, Title: "删除书签",
				}).Clicked() {
					store.RemoveBookmark(bm.BookID, bm.ChapterID)
					a.notify("已删除书签", 1)
				}
			})
		}
	})
}

func (a *App) historyGrid(c *ui.Context, p pal, hist []store.HistoryEntry) {
	if len(hist) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon: lucide.History(), Title: "暂无最近打开记录",
			Description: "打开任意书籍详情后，会在这里留下浏览足迹。", Page: true,
		})
		return
	}
	bookGrid(c, len(hist), func(i int) {
		h := hist[i]
		var prog float64
		if pg, ok := store.GetProgress(h.ID); ok && pg.Total > 0 {
			prog = float64(pg.Done) / float64(pg.Total)
		}
		cached := a.svc != nil && a.svc.Cache.Exists(h.ID)
		a.bookCardView(c, p, bookCardProps{
			Key: fmt.Sprintf("hc:%d:%s", a.animSeq, h.ID),
			Book: &reader.Book{
				ID: h.ID, Title: h.Title, Author: h.Author, Cover: h.Cover,
			},
			SubText:    firstNonEmptyStr(humanTime(h.At), h.Author),
			Downloaded: cached,
			Progress:   prog,
			OnOpen: func() {
				a.openShelfBook(store.ShelfBook{ID: h.ID, Title: h.Title, Author: h.Author, Cover: h.Cover})
			},
		}, i)
	})
}

func bookFromShelf(b store.ShelfBook) *reader.Book {
	return &reader.Book{
		ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover,
		Status: b.Status, Words: b.Words, UpdatedAt: b.UpdatedAt, Tags: b.Tags,
		URL: fmt.Sprintf("https://www.lightnovel.fun/book/%s", b.ID),
	}
}

// openShelfBook 打开书库里的书：优先本地缓存。
func (a *App) openShelfBook(sb store.ShelfBook) {
	a.book = nil
	a.bookErr = ""
	a.bookBusy = true
	a.summaryExpanded = false
	a.openVols = map[string]bool{}
	a.go_(RouteDetail, 1)
	if a.svc != nil {
		if cached, err := a.svc.Cache.Load(sb.ID); err == nil {
			a.book = cached
			a.bookBusy = false
			reader.ApplySplits(cached)
			if len(cached.Volumes) > 0 {
				a.openVols[cached.Volumes[0].ID] = true
			}
			store.TouchHistory(store.HistoryEntry{
				ID: sb.ID, Title: sb.Title, Author: sb.Author, Cover: sb.Cover,
			})
			return
		}
	}
	a.openBook(catalog.Book{
		ID: sb.ID, Title: sb.Title, Author: sb.Author, Cover: sb.Cover, Status: sb.Status,
		Words: sb.Words, Tags: sb.Tags,
	})
}

func humanTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	}
	return t.Format("2006-01-02")
}
