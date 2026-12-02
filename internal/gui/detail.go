package gui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// detailView 书籍详情页：封面 Hero + 元信息 + 智能分章提示 + 分卷目录。
func (a *App) detailView(c *ui.Context, p pal) {
	if a.book == nil && a.bookBusy {
		ui.Column(c).Fill().Children(func() {
			a.pageHeader(c, p, "正在加载书籍…", "")
			ui.Column(c).Padding(gutter).Gap(sp4).Children(func() {
				ui.Row(c).Gap(sp6).Children(func() {
					ui.Box(c).Width(176).Height(256).Radius(radiusL).Clip().Children(func() {
						display.Skeleton(c, display.SkeletonProps{Height: 256, Animation: display.SkeletonSweep})
					})
					ui.Column(c).Grow(1).Gap(sp3).Children(func() {
						display.Skeleton(c, display.SkeletonProps{Width: 360, Height: 22, Animation: display.SkeletonSweep})
						display.Skeleton(c, display.SkeletonProps{Width: 240, Height: 14, Animation: display.SkeletonSweep})
						display.Skeleton(c, display.SkeletonProps{Height: 84, Animation: display.SkeletonSweep})
					})
				})
				display.Skeleton(c, display.SkeletonProps{Height: 52, Animation: display.SkeletonSweep})
				display.Skeleton(c, display.SkeletonProps{Height: 52, Animation: display.SkeletonSweep})
			})
		})
		return
	}
	if a.book == nil {
		ui.Column(c).Fill().Children(func() {
			a.pageHeader(c, p, "无法加载书籍", "")
			feedback.Result(c, feedback.ResultProps{
				Status:   feedback.ResultError,
				Title:    "加载书籍详情失败",
				SubTitle: a.bookErr,
				Extra: func() {
					if action.Button(c, "返回", action.ButtonProps{Variant: action.Primary}).Clicked() {
						a.back()
					}
				},
			})
		})
		return
	}

	b := a.book
	pg, hasProg := store.GetProgress(b.ID)

	ui.Column(c).Fill().Children(func() {
		a.pageHeader(c, p, b.Title, metaLine(b), func() {
			if b.URL != "" {
				if action.ActionIcon(c, lucide.ExternalLink(), action.ActionIconProps{
					Size: theme.Small, GlyphSize: 15, Title: "在原站打开",
				}).Clicked() {
					_ = mygo.Shell.OpenExternal(b.URL)
				}
			}
		})

		ui.Scroll(c).Grow(1).Basis(0).Padding(sp5, gutter, gutter, gutter).Children(func() {
			ui.Column(c).Gap(sectionGap).Children(func() {
				// ── Hero 信息卡 ──
				hero := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).
					Padding(sp5).Radius(radiusL)
				hero.Children(func() {
					ui.Row(c).Gap(sp6).AlignItems(ui.Start).Children(func() {
						cv := ui.Box(c).Width(172).Height(252).Radius(radius).Clip().Shrink(0).
							Background(p.surface2()).Border(1, p.line())
						p.tk.Elevate(cv, theme.BoxShadowSecondary)
						cv.Children(func() {
							if bm := a.cov.bitmap(b.Cover, b.URL); bm != nil {
								ui.Image(c, bm).Fit(ui.Cover).Fill()
							} else {
								coverPlaceholder(c, b.Title)
							}
						})

						ui.Column(c).Grow(1).MinWidth(0).Gap(sp3).Children(func() {
							// 标题与状态
							ui.Row(c).Gap(sp2).AlignItems(ui.Center).Wrap().Children(func() {
								if b.Status != "" {
									display.Tag(c, b.Status, display.TagProps{
										Color:   chose(b.Status == "已完结", display.TagSuccess, display.TagBlue),
										Variant: display.TagSolid,
										Size:    theme.Small,
									})
								}
								if b.Author != "" {
									ui.Text(c, b.Author).FontSize(13).FontWeight(550).TextColor(p.text())
								}
								if b.Illustrator != "" {
									ui.Text(c, "插画 "+b.Illustrator).FontSize(12).TextColor(p.faint())
								}
								if b.Translator != "" {
									ui.Text(c, "译 "+b.Translator).FontSize(12).TextColor(p.faint())
								}
							})

							// 数据指标条
							ui.Row(c).Gap(sp5).AlignItems(ui.Center).Children(func() {
								if b.Words > 0 {
									a.stat(c, p, "总字数", formatWords(b.Words))
								}
								a.stat(c, p, "卷数", fmt.Sprint(len(b.Volumes)))
								a.stat(c, p, "章节", fmt.Sprint(b.ChapterCount()))
								if b.Score > 0 {
									a.stat(c, p, "评分", fmt.Sprintf("%.1f", b.Score))
								}
								if loaded := b.LoadedCount(); loaded > 0 {
									a.stat(c, p, "已缓存", fmt.Sprintf("%d/%d", loaded, b.ChapterCount()))
								}
							})

							// 简介（支持展开收起）
							if b.Summary != "" {
								ui.Column(c).Gap(sp1).Children(func() {
									sum := ui.Text(c, b.Summary).FontSize(12.5).TextColor(p.dim()).
										LineHeight(1.75).FillWidth().MaxWidth(760)
									if !a.summaryExpanded {
										sum.Lines(3, 4)
									}
									if len([]rune(b.Summary)) > 90 {
										lbl := chose(a.summaryExpanded, "收起简介", "展开全文")
										if action.Button(c, lbl, action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
											a.summaryExpanded = !a.summaryExpanded
										}
									}
								})
							}

							// 标签（点击直接按该标签筛选）
							if len(b.Tags) > 0 {
								ui.Row(c).Gap(sp1).Wrap().Children(func() {
									for i, tg := range b.Tags {
										if i >= 10 {
											break
										}
										tg := tg
										btn := ui.ButtonBase(c).Label(tg).Height(22).PaddingX(8).Radius(11).
											Background(p.fill()).Cursor(ui.CursorPointer)
										if btn.Hovered() {
											btn.Background(p.fillHover())
										}
										btn.Children(func() {
											ui.Text(c, tg).FontSize(11).TextColor(p.dim()).SingleLine()
										})
										if btn.Clicked() {
											a.q.Tag = tg
											a.q.Keyword = ""
											a.go_(RouteBrowse, -1)
											a.search(1)
										}
									}
								})
							}

							// 主操作按钮组
							ui.Row(c).Gap(sp2).Wrap().AlignItems(ui.Center).Children(func() {
								readLabel := "开始阅读"
								if hasProg && pg.Done > 0 {
									readLabel = fmt.Sprintf("继续阅读 · 第 %d 章", pg.Done)
								}
								if iconButton(c, lucide.BookOpen(), readLabel, action.ButtonProps{
									Variant: action.Primary, Size: theme.Middle,
								}).Clicked() {
									a.startReading()
								}

								if iconButton(c, lucide.Download(), "下载 EPUB", action.ButtonProps{
									Variant: action.Filled, Size: theme.Middle,
								}).Clicked() {
									a.openDownloadPicker(b)
								}

								fav := store.IsFavorited(b.ID)
								favLabel := "收藏到书架"
								favIcon := lucide.Heart()
								if fav {
									favLabel = "已收藏"
									favIcon = lucide.HeartHandshake()
								}
								if iconButton(c, favIcon, favLabel, action.ButtonProps{
									Variant: chose(fav, action.Filled, action.Default),
									Size:    theme.Middle,
								}).Clicked() {
									a.toggleSiteFavorite(b)
								}

								if iconButton(c, lucide.Link(), "复制链接", action.ButtonProps{
									Variant: action.Text, Size: theme.Middle,
								}).Clicked() && b.URL != "" {
									mygo.Clipboard.WriteText(b.URL)
									a.notify("链接已复制", 1)
								}
							})
						})
					})
				})

				// ── 分卷目录 ──
				ui.Column(c).Gap(sp3).Children(func() {
					ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "分卷目录").FontSize(14).FontWeight(600).TextColor(p.text())
						display.Tag(c, fmt.Sprintf("%d 卷 · %d 章", len(b.Volumes), b.ChapterCount()), display.TagProps{
							Variant: display.TagFilled, Size: theme.Small,
						})
						ui.Box(c).Grow(1)
						if action.Button(c, "全部展开", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
							for _, v := range b.Volumes {
								a.openVols[v.ID] = true
							}
						}
						if action.Button(c, "全部收起", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
							a.openVols = map[string]bool{}
						}
					})
					for vi, v := range b.Volumes {
						a.volumePanel(c, p, vi, v, pg, hasProg)
					}
				})
			})
		})
	})
}

func metaLine(b *reader.Book) string {
	var parts []string
	if b.Author != "" {
		parts = append(parts, b.Author)
	}
	if b.Status != "" {
		parts = append(parts, b.Status)
	}
	if b.UpdatedAt != "" {
		parts = append(parts, "更新于 "+shortDate(b.UpdatedAt))
	}
	if len(parts) == 0 {
		return "轻之国度"
	}
	return strings.Join(parts, " · ")
}

func shortDate(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

func (a *App) stat(c *ui.Context, p pal, label, value string) {
	ui.Column(c).Gap(2).Children(func() {
		t := ui.Text(c, value).FontSize(14).FontWeight(650).TextColor(p.text()).FontFeatures("tnum")
		numeric(t, false)
		ui.Text(c, label).FontSize(11).TextColor(p.faint())
	})
}

// volumePanel 分卷折叠面板（点击标题栏展开收起，点击「下载本卷」不冲突）。
func (a *App) volumePanel(c *ui.Context, p pal, vi int, v reader.Volume, pg store.Progress, hasProg bool) {
	open := a.openVols[v.ID]
	loaded := 0
	for _, ch := range v.Chapters {
		if ch.Loaded {
			loaded++
		}
	}

	box := ui.Column(c).Key("vol:"+v.ID).Radius(radiusL).Border(1, p.line()).
		Background(p.surface()).Clip()
	box.Children(func() {
		head := ui.Row(c).Height(44).PaddingX(sp3).Gap(sp2).AlignItems(ui.Center)
		if open {
			head.Background(p.surface2())
		}
		head.Children(func() {
			toggle := ui.ButtonBase(c).Label(v.Title).Row().Grow(1).MinWidth(0).Height(44).
				Gap(sp2).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			toggle.Children(func() {
				chev := ui.Box(c).Size(16, 16).Shrink(0).Center()
				rot := chev.AnimateTo("rot", choseF(open)*90, springHover)
				chev.AnimatePose(ui.Pose{Rotate: rot}, springHover)
				chev.Children(func() {
					ui.Icon(c, lucide.ChevronRight()).FontSize(14).TextColor(p.dim())
				})
				ui.Text(c, v.Title).FontSize(13).FontWeight(560).TextColor(p.text()).
					SingleLine().Grow(1)
				if loaded > 0 {
					display.Tag(c, fmt.Sprintf("已缓存 %d/%d", loaded, len(v.Chapters)), display.TagProps{
						Color: display.TagSuccess, Variant: display.TagFilled, Size: theme.Small,
					})
				} else {
					ui.Text(c, fmt.Sprintf("%d 章", len(v.Chapters))).FontSize(11.5).TextColor(p.faint())
				}
			})
			if toggle.Clicked() {
				a.openVols[v.ID] = !open
			}

			if iconButton(c, lucide.Download(), "下载本卷", action.ButtonProps{
				Variant: action.Text, Size: theme.Small,
			}).Clicked() {
				a.startJob(a.book, vi+1)
			}
		})

		if open {
			tr := expandTransition()
			ui.Box(c).Transition(tr).Children(func() {
				layout.Divider(c, layout.DividerProps{})
				ui.Column(c).Padding(sp3).Children(func() {
					layout.Grid(c, layout.GridProps{MaxItemWidth: 230, MaxColumns: 5, Gap: 4}).Children(func() {
						for ci, ch := range v.Chapters {
							ci, ch := ci, ch
							isLastRead := hasProg && (pg.ChapterID == ch.ID || (pg.VolumeIdx == vi && pg.ChapterIdx == ci))
							a.chapterRow(c, p, vi, ci, ch, isLastRead)
						}
					})
				})
			})
		}
	})
}

// chapterRow 一章（支持高亮上次阅读位置）。
func (a *App) chapterRow(c *ui.Context, p pal, vi, ci int, ch reader.Chapter, isLastRead bool) {
	row := ui.Row(c).Key(fmt.Sprintf("ch:%d:%d", vi, ci)).Height(30).PaddingX(sp2).Gap(sp2).
		AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	switch {
	case isLastRead:
		row.Background(p.tk.PrimaryFillTertiary)
	case row.Hovered():
		row.Background(p.fill())
	}
	row.Children(func() {
		ui.Text(c, fmt.Sprint(ci+1)).FontSize(10.5).
			TextColor(chose(isLastRead, p.accent(), p.faint())).Width(20).Shrink(0).FontFeatures("tnum")
		titleColor := p.dim()
		if isLastRead {
			titleColor = p.accent()
		}
		ui.Text(c, ch.Title).FontSize(12).TextColor(titleColor).
			FontWeight(chose(isLastRead, 560, 400)).SingleLine().Grow(1)
		if isLastRead {
			ui.Icon(c, lucide.Play()).FontSize(11).TextColor(p.accent())
		} else if ch.Locked {
			ui.Icon(c, lucide.Lock()).FontSize(11).TextColor(p.danger())
		} else if ch.Illust {
			ui.Icon(c, lucide.Image()).FontSize(11).TextColor(p.tk.Purple)
		} else if ch.Loaded {
			ui.Icon(c, lucide.CircleCheck()).FontSize(11).TextColor(p.ok())
		}
	})
	if row.Clicked() {
		a.gotoChapter(vi, ci)
	}
}

// startReading 从上次进度或第一章开始。
func (a *App) startReading() {
	if a.book == nil || len(a.book.Volumes) == 0 {
		return
	}
	vi, ci := 0, 0
	if pg, ok := store.GetProgress(a.book.ID); ok {
		if pg.VolumeIdx >= 0 && pg.VolumeIdx < len(a.book.Volumes) &&
			pg.ChapterIdx >= 0 && pg.ChapterIdx < len(a.book.Volumes[pg.VolumeIdx].Chapters) {
			vi, ci = pg.VolumeIdx, pg.ChapterIdx
		}
	}
	a.gotoChapter(vi, ci)
}

// toggleLibrary 本地收藏开关（保留兼容测试与离线收藏）。
func (a *App) toggleLibrary(b *reader.Book, in bool) {
	if in {
		store.RemoveFromLibrary(b.ID)
		a.notify("已取消收藏", 1)
		return
	}
	store.MergeLibrary([]store.ShelfBook{{
		ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover, Status: b.Status,
		Words: b.Words, Chapters: b.ChapterCount(), UpdatedAt: b.UpdatedAt, Tags: b.Tags,
		Favorited: true,
	}}, "local", false)
	a.notify("已加入书库", 1)
}

var _ = time.Second
var _ = context.Background
