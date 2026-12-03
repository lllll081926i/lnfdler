package gui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/catalog"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

var workChannels = []catalog.WorkType{
	catalog.WorkLightNovel,
	catalog.WorkOriginal,
	catalog.WorkFanfic,
	catalog.WorkEPUB,
}

// browseView 浏览与筛选页（独立搜索已移至顶栏下方的全局搜索栏）。
func (a *App) browseView(c *ui.Context, p pal) {
	ui.Column(c).Fill().Children(func() {
		// ── 顶部频道与标签筛选区 ──
		ui.Column(c).Gap(sp2).Padding(sp3, gutter, sp3, gutter).BorderWidth(0, 0, 1, 0).
			BorderColor(p.line()).Shrink(0).Children(func() {
			ui.Row(c).Gap(sp3).AlignItems(ui.Center).Children(func() {
				workLabels := make([]string, len(workChannels))
				for i, w := range workChannels {
					workLabels[i] = w.DisplayName()
				}
				prevIdx := a.workIdx
				action.Segmented(c, &a.workIdx, workLabels, action.SegmentedProps{
					Size: theme.Middle,
				})
				if a.workIdx != prevIdx && a.workIdx >= 0 && a.workIdx < len(workChannels) {
					a.q.Work = workChannels[a.workIdx]
					a.search(1)
				}

				ui.Box(c).Grow(1)

				if a.q.Tag != "" {
					display.Tag(c, a.q.Tag, display.TagProps{
						Color:    display.TagBlue,
						Variant:  display.TagFilled,
						Size:     theme.Small,
						Round:    true,
						Closable: true,
						OnClose: func() {
							a.q.Tag = ""
							a.search(1)
						},
					})
				}

				a.statusSelect(c)
				a.readFilterSelect(c)
				a.sortDropdown(c, p)
			})

			if len(a.tags) > 0 {
				a.tagFilterBar(c, p)
			}
		})

		// ── 内容网格 ──
		ui.Scroll(c).Grow(1).Basis(0).Padding(sp4, gutter, 0, gutter).Children(func() {
			switch {
			case a.loading && len(a.results) == 0:
				a.gridSkeleton(c, p)
			case a.errMsg != "":
				feedback.Result(c, feedback.ResultProps{
					Status:   feedback.ResultError,
					Title:    "目录加载失败",
					SubTitle: a.errMsg,
					Extra: func() {
						ui.Column(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
							ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
								if iconButton(c, lucide.RefreshCw(), "重试", action.ButtonProps{
									Variant: action.Primary,
								}).Clicked() {
									a.search(a.page)
								}
								if iconButton(c, lucide.Wifi(), "网络设置", action.ButtonProps{
									Variant: action.Default,
								}).Clicked() {
									a.navTo(RouteSettings)
									a.probeNet()
								}
							})
							ui.Text(c, "站点直连会被 Cloudflare 重置，请确认代理软件的系统代理已开启。").
								FontSize(11.5).TextColor(p.faint()).Center()
						})
					},
				})
			case len(a.results) == 0 && a.searched:
				display.Empty(c, display.EmptyProps{
					Icon:        lucide.SearchX(),
					Title:       "没有找到相关作品",
					Description: "尝试更换关键词，或清除标签与状态筛选条件。",
					Page:        true,
					Action: func() {
						if action.Button(c, "清除筛选", action.ButtonProps{Variant: action.Filled}).Clicked() {
							a.q.Keyword = ""
							a.q.Tag = ""
							a.q.Status = catalog.StatusAll
							a.q.ReadFilter = catalog.ReadAll
							a.search(1)
						}
					},
				})
			case len(a.results) == 0:
				display.Empty(c, display.EmptyProps{
					Icon:        lucide.Library(),
					Title:       "轻之国度 · 全站目录",
					Description: "收录万余部轻小说，输入关键词或直接切换频道与标签浏览。",
					Page:        true,
				})
			default:
				bookGrid(c, len(a.results), func(i int) { a.bookCard(c, p, a.results[i], i) })
			}
		})

		// ── 底栏分页 ──
		if len(a.results) > 0 && a.total > 0 {
			a.pager(c, p)
		}
	})
}

func (a *App) statusSelect(c *ui.Context) {
	val := string(a.q.Status)
	if val == "" {
		val = string(catalog.StatusAll)
	}
	prev := val
	ui.Box(c).Width(112).Shrink(0).Children(func() {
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
		a.q.Status = catalog.Status(val)
		a.animSeq++
		a.search(1)
	}
}

func (a *App) readFilterSelect(c *ui.Context) {
	val := string(a.q.ReadFilter)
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
		a.q.ReadFilter = catalog.ReadFilter(val)
		a.animSeq++
		a.search(1)
	}
}

func (a *App) sortDropdown(c *ui.Context, p pal) {
	holder := ui.Box(c).Shrink(0)
	open := ui.Local(holder, "sortOpen", func() bool { return false })

	items := []overlay.MenuItem{
		{Key: string(catalog.SortRelevance), Label: "综合排序", Extra: "全站", Icon: sortCheckIcon(a.q.Sort == catalog.SortRelevance)},
		{Key: string(catalog.SortFeedHot), Label: "全站热度", Extra: "全站", Icon: sortCheckIcon(a.q.Sort == catalog.SortFeedHot)},
		{Key: string(catalog.SortFeedUpd), Label: "最近更新", Extra: "全站", Icon: sortCheckIcon(a.q.Sort == catalog.SortFeedUpd)},
		{Key: string(catalog.SortScore), Label: "评分最高", Extra: "全站", Icon: sortCheckIcon(a.q.Sort == catalog.SortScore)},
		{Key: string(catalog.SortWords), Label: "字数最多", Extra: "全站", Icon: sortCheckIcon(a.q.Sort == catalog.SortWords)},
		{Divider: true},
		{Key: string(catalog.SortCreatedDesc), Label: "最新发布", Extra: "本页", Icon: sortCheckIcon(a.q.Sort == catalog.SortCreatedDesc)},
		{Key: string(catalog.SortCreatedAsc), Label: "最早发布", Extra: "本页", Icon: sortCheckIcon(a.q.Sort == catalog.SortCreatedAsc)},
		{Key: string(catalog.SortChaptersDesc), Label: "章节最多", Extra: "本页", Icon: sortCheckIcon(a.q.Sort == catalog.SortChaptersDesc)},
		{Key: string(catalog.SortTitleAsc), Label: "标题拼音", Extra: "本页", Icon: sortCheckIcon(a.q.Sort == catalog.SortTitleAsc)},
	}

	chosen := overlay.DropdownMenu(c, open, overlay.DropdownMenuProps{Items: items}, func(tr ui.Element) {
		label := a.q.Sort.DisplayName()
		if a.q.Sort.IsLocal() {
			label += " · 本页"
		}
		action.StyleButton(c, tr, "", action.ButtonProps{
			Variant: action.Default,
			Size:    theme.Middle,
		}).Children(func() {
			ui.Icon(c, lucide.ArrowUpDown()).FontSize(14).Shrink(0)
			ui.Text(c, label).SingleLine()
			ui.Icon(c, lucide.ChevronDown()).FontSize(13).TextColor(p.faint()).Shrink(0)
		})
	})
	if chosen != "" {
		a.q.Sort = catalog.Sort(chosen)
		a.animSeq++
		a.search(1)
	}
	_ = p
}

func sortCheckIcon(active bool) *ui.SVG {
	if active {
		return lucide.Check()
	}
	return nil
}

// tagFilterBar 标签栏（自然换行排列热门标签，去掉横向滚动条错位问题，支持一键展开全部分组）。
func (a *App) tagFilterBar(c *ui.Context, p pal) {
	quickTags := topQuickTags(a.tags, a.q.Tag, 12)

	ui.Column(c).Gap(sp2).Children(func() {
		ui.Row(c).Gap(sp2).AlignItems(ui.Start).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				a.pill(c, p, "全部", a.q.Tag == "", true, func() {
					a.q.Tag = ""
					a.search(1)
				})
				for _, tg := range quickTags {
					tg := tg
					active := a.q.Tag == tg.Name
					a.pill(c, p, tg.Name, active, false, func() {
						if active {
							a.q.Tag = ""
						} else {
							a.q.Tag = tg.Name
						}
						a.search(1)
					})
				}
			})

			expLabel := "全部标签"
			expIcon := lucide.ChevronDown()
			if a.tagsExpanded {
				expLabel = "收起"
				expIcon = lucide.ChevronUp()
			}
			if iconButton(c, expIcon, expLabel, action.ButtonProps{
				Variant: action.Text, Size: theme.Small,
			}).Clicked() {
				a.tagsExpanded = !a.tagsExpanded
			}
		})

		if a.tagsExpanded {
			groups := groupTagsList(a.tags)
			panel := ui.Column(c).Gap(sp2).Padding(sp3).Radius(radius).
				Background(p.surface2()).Border(1, p.line()).Transition(expandTransition())
			panel.Children(func() {
				for _, g := range groups {
					ui.Row(c).Gap(sp2).AlignItems(ui.Start).Children(func() {
						ui.Text(c, g.Title).FontSize(11.5).FontWeight(600).
							TextColor(p.faint()).Width(44).PaddingY(3).Shrink(0)
						ui.Row(c).Grow(1).Gap(6).Wrap().Children(func() {
							for _, tg := range g.Tags {
								tg := tg
								active := a.q.Tag == tg.Name
								a.pill(c, p, tg.Name, active, false, func() {
									if active {
										a.q.Tag = ""
									} else {
										a.q.Tag = tg.Name
									}
									a.search(1)
								})
							}
						})
					})
				}
			})
		}
	})
}

func topQuickTags(tags []catalog.Tag, activeTag string, limit int) []catalog.Tag {
	if len(tags) <= limit {
		return tags
	}
	out := make([]catalog.Tag, 0, limit)
	hasActive := activeTag == ""
	for _, t := range tags {
		if len(out) >= limit {
			break
		}
		if t.Name == activeTag {
			hasActive = true
		}
		out = append(out, t)
	}
	if !hasActive {
		for _, t := range tags {
			if t.Name == activeTag {
				out[len(out)-1] = t
				break
			}
		}
	}
	return out
}

func groupTagsList(tags []catalog.Tag) []catalog.TagGroup {
	order := []string{"hot", "theme", "role", "plot"}
	titles := map[string]string{"hot": "热门", "theme": "主题", "role": "角色", "plot": "情节"}
	byGroup := map[string][]catalog.Tag{}
	for _, t := range tags {
		byGroup[t.Group] = append(byGroup[t.Group], t)
	}
	var out []catalog.TagGroup
	seen := map[string]bool{}
	for _, g := range order {
		if ts := byGroup[g]; len(ts) > 0 {
			out = append(out, catalog.TagGroup{Title: titles[g], Tags: ts})
			seen[g] = true
		}
	}
	for g, ts := range byGroup {
		if !seen[g] && len(ts) > 0 {
			title := g
			if title == "" {
				title = "其他"
			}
			out = append(out, catalog.TagGroup{Title: title, Tags: ts})
		}
	}
	return out
}

// pill 胶囊标签按钮（统一轻盈高度、柔和边框，激活态不可点除非可取消）。
func (a *App) pill(c *ui.Context, p pal, label string, active, keepActive bool, onClick func()) {
	bg := p.fill()
	border := p.line()
	if active {
		bg = p.tk.PrimaryFillTertiary
		border = p.accent()
	}
	b := ui.Row(c).Height(25).PaddingX(10).Radius(13).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Shrink(0).Background(bg).Border(1, border)
	if !active && b.Hovered() {
		b.Background(p.fillHover())
	}
	b.Children(func() {
		t := ui.Text(c, label).FontSize(11.5).FontWeight(chose(active, 550, 400)).SingleLine()
		t.TextColor(t.AnimateColor("c", chose(active, p.accent(), p.dim()),
			ui.Animation{Duration: durFast, Ease: curveFast, Oklab: true}))
	})
	if b.Clicked() && (!active || !keepActive) {
		onClick()
	}
}

// bookCard 浏览页书卡（复用统一 bookCardView）。
func (a *App) bookCard(c *ui.Context, p pal, b catalog.Book, idx int) {
	var progress float64
	if pg, ok := store.GetProgress(b.ID); ok && pg.Total > 0 {
		progress = float64(pg.Done) / float64(pg.Total)
	}
	cached := a.svc != nil && a.svc.Cache.Exists(b.ID)
	a.bookCardView(c, p, bookCardProps{
		Key:        fmt.Sprintf("bc:%d:%s", a.animSeq, b.ID),
		Book:       bookFromCatalog(b),
		Status:     b.Status,
		Words:      b.Words,
		Downloaded: cached,
		Progress:   progress,
		OnOpen:     func() { a.openBook(b) },
	}, idx)
}

func (a *App) gridSkeleton(c *ui.Context, p pal) {
	bookGrid(c, 18, func(int) {
		ui.Column(c).Gap(sp2).Children(func() {
			ui.Box(c).FillWidth().AspectRatio(2.0 / 3.0).Radius(radius).
				Background(p.surface2()).Clip().Children(func() {
				display.Skeleton(c, display.SkeletonProps{Height: 240, Animation: display.SkeletonSweep})
			})
			display.Skeleton(c, display.SkeletonProps{Height: 14, Animation: display.SkeletonSweep})
			display.Skeleton(c, display.SkeletonProps{Width: 84, Height: 11, Animation: display.SkeletonSweep})
		})
	})
}

// pager 底栏分页（使用 Lobe UI nav.Pagination）。
func (a *App) pager(c *ui.Context, p pal) {
	pageSize := a.q.PageSize
	if pageSize <= 0 {
		pageSize = 30
	}
	cur := a.page
	if cur < 1 {
		cur = 1
	}
	ui.Row(c).Padding(sp3, gutter, sp3, gutter).AlignItems(ui.Center).Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(p.line()).Children(func() {
		nav.Pagination(c, &cur, nav.PaginationProps{
			Total:    a.total,
			PageSize: pageSize,
			Size:     theme.Middle,
			Align:    nav.AlignCenter,
			ShowTotal: func(total, from, to int) string {
				return fmt.Sprintf("第 %d-%d 部 / 共 %d 部", from, to, total)
			},
		})
	})
	if cur != a.page {
		a.search(cur)
	}
}

// search 执行查询。
func (a *App) search(page int) {
	if a.svc == nil {
		return
	}
	if page < 1 {
		page = 1
	}
	q := a.q
	q.Page = page
	q.PageSize = 30
	a.loading = true
	a.errMsg = ""
	a.searched = true
	a.animSeq++
	seq := a.animSeq
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		r, err := a.svc.Catalog.Search(ctx, q)
		a.post(func() {
			if seq != a.animSeq {
				return
			}
			a.loading = false
			if err != nil {
				a.errMsg = err.Error()
				return
			}
			a.results = r.Items
			a.total = r.Total
			a.page = r.Page
			a.hasNext = r.HasNext
			if len(r.Tags) > 0 {
				a.tags = r.Tags
			}
		})
	}()
}

// openBook 打开详情。
func (a *App) openBook(b catalog.Book) {
	a.book = nil
	a.bookErr = ""
	a.bookBusy = true
	a.summaryExpanded = false
	a.openVols = map[string]bool{}
	a.activeVol = 0
	a.go_(RouteDetail, 1)
	a.animSeq++

	store.TouchHistory(store.HistoryEntry{
		ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover,
	})

	if a.svc != nil {
		if cached, err := a.svc.Cache.Load(b.ID); err == nil {
			a.book = cached
			a.bookBusy = false
			reader.ApplySplits(cached)
			if len(cached.Volumes) > 0 {
				a.openVols[cached.Volumes[0].ID] = true
			}
			a.afterBookLoaded(cached)
			return
		}
	}

	id := b.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		bk, err := a.svc.Fetcher.BuildStructure(ctx, id, nil)
		a.post(func() {
			a.bookBusy = false
			if err != nil {
				a.bookErr = err.Error()
				return
			}
			if bk.Title == "" {
				bk.Title = b.Title
			}
			if bk.Author == "" {
				bk.Author = b.Author
			}
			if bk.Cover == "" {
				bk.Cover = b.Cover
			}
			if bk.Summary == "" {
				bk.Summary = b.Summary
			}
			if bk.Status == "" {
				bk.Status = b.Status
			}
			if bk.Words == 0 {
				bk.Words = b.Words
			}
			if len(bk.Tags) == 0 {
				bk.Tags = b.Tags
			}
			a.book = bk
			if len(bk.Volumes) > 0 {
				a.openVols[bk.Volumes[0].ID] = true
			}
			a.afterBookLoaded(bk)
		})
		if err == nil && bk != nil && a.svc != nil {
			_ = a.svc.Cache.Save(bk)
		}
	}()
}

// afterBookLoaded 书籍加载完成后的收尾（待执行的跳转）。
func (a *App) afterBookLoaded(bk *reader.Book) {
	if !a.pendingRead {
		return
	}
	a.pendingRead = false
	vol, ch := a.pendingVol, a.pendingCh
	a.pendingVol, a.pendingCh = 0, 0
	if vol != 0 || ch != 0 {
		a.gotoChapter(vol, ch)
	} else {
		a.startReading()
	}
}

// bookFromCatalog 目录条目 → 可操作的 Book。
func bookFromCatalog(b catalog.Book) *reader.Book {
	return &reader.Book{
		ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover,
		Summary: b.Summary, Tags: b.Tags, Status: b.Status, Words: b.Words,
		Score: b.Score, UpdatedAt: b.UpdatedAt, URL: b.URL,
	}
}

var _ = strings.TrimSpace
