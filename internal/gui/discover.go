package gui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/catalog"
)

// discoverView 站点「榜单与推荐」页面（好书推荐 / 综合热度榜 / 新书榜 / 全站热门 / 最近更新）。
func (a *App) discoverView(c *ui.Context, p pal) {
	tab := a.discTab
	if tab < 0 || tab > 3 {
		tab = 0
		a.discTab = 0
	}
	if !a.discLoaded[tab] && !a.discBusy[tab] && a.svc != nil {
		pg := a.discPage[tab]
		if pg < 1 {
			pg = 1
		}
		a.loadDiscover(tab, pg)
	}

	ui.Column(c).Fill().Children(func() {
		// ── 顶部切换栏 ──
		ui.Row(c).Gap(sp3).Padding(sp3, gutter, sp3, gutter).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.line()).Shrink(0).Children(func() {
			tabLabels := []string{"综合热度榜", "新书榜", "全站热门", "最近更新"}
			prev := a.discTab
			action.Segmented(c, &a.discTab, tabLabels, action.SegmentedProps{Size: theme.Middle})
			if a.discTab != prev {
				nt := a.discTab
				if !a.discLoaded[nt] && !a.discBusy[nt] && a.svc != nil {
					pg := a.discPage[nt]
					if pg < 1 {
						pg = 1
					}
					a.loadDiscover(nt, pg)
				}
			}

			ui.Box(c).Grow(1)

			// 「全站热门 / 最近更新」支持按连载状态与阅读进度筛选
			if tab == 2 || tab == 3 {
				a.discStatusSelect(c)
				a.discReadSelect(c)
			}

			if iconButton(c, lucide.RefreshCw(), "刷新", action.ButtonProps{
				Variant: action.Default, Size: theme.Middle,
			}).Disabled(a.discBusy[tab]).Clicked() {
				pg := a.discPage[tab]
				if pg < 1 {
					pg = 1
				}
				a.loadDiscover(tab, pg)
			}
		})

		// ── 主体内容 ──
		items := a.discItems[tab]
		busy := a.discBusy[tab]
		errMsg := a.discErr[tab]

		ui.Scroll(c).Grow(1).Basis(0).Padding(sp4, gutter, gutter, gutter).Children(func() {
			switch {
			case busy && len(items) == 0:
				a.gridSkeleton(c, p)
			case errMsg != "" && len(items) == 0:
				feedback.Result(c, feedback.ResultProps{
					Status:   feedback.ResultError,
					Title:    "榜单加载失败",
					SubTitle: errMsg,
					Extra: func() {
						if iconButton(c, lucide.RefreshCw(), "重试", action.ButtonProps{Variant: action.Primary}).Clicked() {
							a.loadDiscover(tab, max(1, a.discPage[tab]))
						}
					},
				})
			case len(items) == 0:
				display.Empty(c, display.EmptyProps{
					Icon: lucide.Flame(), Title: "暂无作品数据", Page: true,
				})
			default:
				ui.Column(c).Gap(sp5).Children(func() {
					// 综合热度榜页顶部展示网站「好书推荐」
					if tab == 0 && len(a.discPromo) > 0 {
						ui.Column(c).Gap(sp2).Children(func() {
							ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, lucide.Sparkles()).FontSize(14).TextColor(p.accent())
								ui.Text(c, "好书推荐").FontSize(14).FontWeight(650).TextColor(p.text())
							})
							layout.Grid(c, layout.GridProps{MaxItemWidth: 340, MaxColumns: 3, Gap: sp3}).Children(func() {
								for i, b := range a.discPromo {
									if i >= 6 {
										break
									}
									a.promoCard(c, p, b, i)
								}
							})
						})
					}

					// 榜单 0 / 1 采用带名次角标与简介的排行卡片，其余采用统一书卡网格
					if tab == 0 || tab == 1 {
						ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
							title := "综合热度榜 · Top 30"
							if tab == 1 {
								title = "新书榜 · Top 30"
							}
							ui.Text(c, title).FontSize(14).FontWeight(650).TextColor(p.text())
						})
						layout.Grid(c, layout.GridProps{MaxItemWidth: 380, MaxColumns: 3, Gap: sp3}).
							Padding(0, 0, sp6, 0).Children(func() {
							for i, b := range items {
								a.rankCard(c, p, b, i)
							}
						})
					} else {
						bookGrid(c, len(items), func(i int) {
							a.bookCard(c, p, items[i], i)
						})
					}
				})
			}
		})

		// ── 分页底栏（全站热门 / 最近更新）──
		if (tab == 2 || tab == 3) && a.discTotal[tab] > 30 {
			a.discPager(c, p, tab)
		}
	})
}

func (a *App) promoCard(c *ui.Context, p pal, b catalog.Book, idx int) {
	rb := bookFromCatalog(b)
	card := ui.Row(c).Key("promo:"+b.ID).Gap(sp3).Padding(sp3).Radius(radiusL).
		Background(p.surface2()).Border(1, p.line()).Cursor(ui.CursorPointer).
		AlignItems(ui.Center).Transition(gridEnter(idx))
	card.Children(func() {
		ui.Box(c).Size(52, 74).Radius(6).Clip().Shrink(0).Background(p.surface()).
			Border(1, p.line()).Children(func() {
			if bm := a.cov.bitmap(b.Cover, b.URL); bm != nil {
				ui.Image(c, bm).Fit(ui.Cover).Fill()
			} else {
				coverPlaceholder(c, b.Title)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, b.Title).FontSize(13).FontWeight(600).TextColor(p.text()).Lines(1, 2)
			if b.Summary != "" {
				ui.Text(c, b.Summary).FontSize(11.5).TextColor(p.dim()).Lines(2, 2).LineHeight(1.4)
			}
			ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, firstNonEmptyStr(b.Author, "未知作者")).FontSize(11).TextColor(p.faint()).SingleLine().Grow(1)
				if b.Status != "" {
					display.Tag(c, b.Status, display.TagProps{
						Color:   chose(b.Status == "已完结", display.TagSuccess, display.TagBlue),
						Variant: display.TagFilled,
						Size:    theme.Small,
					})
				}
			})
		})
	})
	if card.Clicked() {
		_ = rb
		a.openBook(b)
	}
}

func (a *App) rankCard(c *ui.Context, p pal, b catalog.Book, idx int) {
	pos := b.RankPosition
	if pos <= 0 {
		pos = idx + 1
	}
	rb := bookFromCatalog(b)
	card := ui.Row(c).Key(fmt.Sprintf("rk:%d:%s", a.discTab, b.ID)).Gap(sp3).Padding(sp3).
		Radius(radiusL).Background(p.surface()).Border(1, p.line()).
		Cursor(ui.CursorPointer).AlignItems(ui.Start).Transition(gridEnter(idx))
	a.bookMenu(c, card, rb)

	card.Children(func() {
		// 名次数字徽章
		rankBg := p.fill()
		rankFg := p.dim()
		switch pos {
		case 1:
			rankBg = ui.RGBA(245, 158, 11, 0.16)
			rankFg = ui.RGB(217, 119, 6)
		case 2:
			rankBg = ui.RGBA(100, 116, 139, 0.16)
			rankFg = ui.RGB(71, 85, 105)
		case 3:
			rankBg = ui.RGBA(180, 83, 9, 0.14)
			rankFg = ui.RGB(180, 83, 9)
		}
		ui.Box(c).Size(28, 28).Radius(7).Center().Shrink(0).Background(rankBg).Children(func() {
			ui.Text(c, fmt.Sprint(pos)).FontSize(12.5).FontWeight(700).
				TextColor(rankFg).FontFeatures("tnum")
		})

		// 封面
		ui.Box(c).Size(56, 80).Radius(6).Clip().Shrink(0).Background(p.surface2()).
			Border(1, p.line()).Children(func() {
			if bm := a.cov.bitmap(b.Cover, b.URL); bm != nil {
				ui.Image(c, bm).Fit(ui.Cover).Fill()
			} else {
				coverPlaceholder(c, b.Title)
			}
		})

		// 信息
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, b.Title).FontSize(13).FontWeight(620).TextColor(p.text()).Lines(1, 2)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, firstNonEmptyStr(b.Author, "未知作者")).FontSize(11).TextColor(p.dim()).SingleLine().Grow(1)
				if b.Words > 0 {
					ui.Text(c, formatWords(b.Words)).FontSize(10.5).TextColor(p.faint()).Shrink(0)
				}
			})
			if b.Summary != "" {
				ui.Text(c, b.Summary).FontSize(11).TextColor(p.faint()).Lines(2, 2).LineHeight(1.4)
			}
		})
	})
	if card.Clicked() {
		a.openBook(b)
	}
}

func (a *App) discStatusSelect(c *ui.Context) {
	val := string(a.discStatus)
	if val == "" {
		val = string(catalog.StatusAll)
	}
	prev := val
	ui.Box(c).Width(104).Shrink(0).Children(func() {
		field.Select(c, &val, field.SelectProps{
			Size: theme.Middle,
			Options: []field.SelectOption{
				{Value: string(catalog.StatusAll), Label: "全部状态"},
				{Value: string(catalog.StatusSerializing), Label: "连载中"},
				{Value: string(catalog.StatusCompleted), Label: "已完结"},
			},
		})
	})
	if val != prev {
		a.discStatus = catalog.Status(val)
		a.loadDiscover(a.discTab, 1)
	}
}

func (a *App) discReadSelect(c *ui.Context) {
	val := string(a.discRead)
	if val == "" {
		val = string(catalog.ReadAll)
	}
	prev := val
	ui.Box(c).Width(116).Shrink(0).Children(func() {
		field.Select(c, &val, field.SelectProps{
			Size: theme.Middle,
			Options: []field.SelectOption{
				{Value: string(catalog.ReadAll), Label: "全部进度"},
				{Value: string(catalog.ReadUnread), Label: "未读过"},
				{Value: string(catalog.ReadUnread50), Label: "未读 50 章+"},
				{Value: string(catalog.ReadUnread100), Label: "未读 100 章+"},
			},
		})
	})
	if val != prev {
		a.discRead = catalog.ReadFilter(val)
		a.loadDiscover(a.discTab, 1)
	}
}

func (a *App) discPager(c *ui.Context, p pal, tab int) {
	cur := a.discPage[tab]
	if cur < 1 {
		cur = 1
	}
	ui.Row(c).Padding(sp3, gutter, sp3, gutter).AlignItems(ui.Center).Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(p.line()).Children(func() {
		nav.Pagination(c, &cur, nav.PaginationProps{
			Total:    a.discTotal[tab],
			PageSize: 30,
			Size:     theme.Middle,
			Align:    nav.AlignCenter,
			ShowTotal: func(total, from, to int) string {
				return fmt.Sprintf("第 %d-%d 部 / 共 %d 部", from, to, total)
			},
		})
	})
	if cur != a.discPage[tab] {
		a.loadDiscover(tab, cur)
	}
}

func (a *App) loadDiscover(tab, page int) {
	if a.svc == nil {
		return
	}
	if page < 1 {
		page = 1
	}
	a.discBusy[tab] = true
	a.discErr[tab] = ""
	status := a.discStatus
	readF := a.discRead
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		var res *catalog.Result
		var promo []catalog.Book
		var err error
		switch tab {
		case 0:
			if len(a.discPromo) == 0 {
				promo, _ = a.svc.Catalog.Promo(ctx, 6)
			}
			res, err = a.svc.Catalog.Rank(ctx, catalog.RankHot, 1, 30)
		case 1:
			res, err = a.svc.Catalog.Rank(ctx, catalog.RankFresh, 1, 30)
		case 2:
			res, err = a.svc.Catalog.Feed(ctx, catalog.FeedQuery{
				Channel: catalog.FeedHot, Sort: "hot", Status: status, ReadFilter: readF, Page: page, PageSize: 30,
			})
		case 3:
			res, err = a.svc.Catalog.Feed(ctx, catalog.FeedQuery{
				Channel: catalog.FeedUpdated, Sort: "updated", Status: status, ReadFilter: readF, Page: page, PageSize: 30,
			})
		}
		a.post(func() {
			a.discBusy[tab] = false
			a.discLoaded[tab] = true
			if err != nil {
				a.discErr[tab] = err.Error()
				return
			}
			if len(promo) > 0 {
				a.discPromo = promo
			}
			if res != nil {
				a.discItems[tab] = res.Items
				a.discTotal[tab] = res.Total
				a.discPage[tab] = page
			}
		})
	}()
}
