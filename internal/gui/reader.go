package gui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// readerView 阅读页（含主题隔离、目录抽屉、阅读设置浮层、错误重试）。
func (a *App) readerView(c *ui.Context, p pal) {
	b := a.book
	if b == nil || len(b.Volumes) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon: lucide.BookOpen(), Title: "没有可阅读的内容",
			Description: "请先在目录中选择一本书籍。", Page: true,
		})
		return
	}
	flat := b.Flat()
	if len(flat) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon: lucide.BookOpen(), Title: "本书暂无章节",
			Description: "站点目录为空，请返回查看。", Page: true,
			Action: func() {
				if action.Button(c, "返回详情", action.ButtonProps{Variant: action.Primary}).Clicked() {
					a.go_(RouteDetail, -1)
				}
			},
		})
		return
	}
	cur := a.flatIndex()
	if cur < 0 || cur >= len(flat) {
		cur = 0
	}
	fe := flat[cur]
	ch := fe.Chapter

	// 按阅读主题隔离局部主题（保证深色阅读在浅色系统下控件依然清晰，反之亦然）
	isDarkReader := a.set.ReaderTheme == "dark"
	ui.Themed(c, theme.Default().Theme(isDarkReader)).Fill().Children(func() {
		rp := newPal(c)
		bg := a.readerBg(rp)
		ink := a.readerInk(rp)
		subInk := a.readerSubInk(rp)

		ui.Column(c).Fill().Background(bg).Children(func() {
			// ── 阅读顶栏 ──
			ui.Row(c).MinHeight(50).Padding(sp2, gutter, sp2, sp3).Gap(sp1).
				AlignItems(ui.Center).Shrink(0).Children(func() {
				if action.ActionIcon(c, lucide.ChevronLeft(), action.ActionIconProps{
					Size: theme.Small, GlyphSize: 16, Title: "返回详情 (Esc)",
				}).Width(26).Height(28).Clicked() {
					a.go_(RouteDetail, -1)
				}
				if action.ActionIcon(c, lucide.List(), action.ActionIconProps{
					Size: theme.Small, GlyphSize: 16, Title: "打开目录", Active: a.tocOpen,
				}).Clicked() {
					a.tocOpen = !a.tocOpen
				}

				chWords := chapterRuneCount(ch)
				subMeta := fmt.Sprintf("%s · 第 %d / %d 章", fe.VolTitle, cur+1, len(flat))
				if chWords > 0 {
					subMeta += fmt.Sprintf(" · 约 %d 字", chWords)
				}
				ui.Column(c).Gap(1).Grow(1).MinWidth(0).Padding(0, 0, 0, sp1).Children(func() {
					t := ui.Text(c, ch.Title).FontSize(14.5).FontWeight(620).
						TextColor(ink).SingleLine()
					morphText(t)
					ui.Text(c, subMeta).FontSize(11).TextColor(subInk).SingleLine()
				})

				// 字号微调
				if action.ActionIcon(c, lucide.Minus(), action.ActionIconProps{
					Size: theme.Small, GlyphSize: 14, Title: "缩小字号 (Ctrl+-)",
				}).Clicked() {
					a.set.FontSize = clampF(a.set.FontSize-1, 12, 30)
					store.PutSettings(a.set)
				}
				fs := ui.Text(c, fmt.Sprintf("%.0f", a.set.FontSize)).FontSize(11.5).
					TextColor(subInk).FontFeatures("tnum").Width(24).Center()
				numeric(fs, false)
				if action.ActionIcon(c, lucide.Plus(), action.ActionIconProps{
					Size: theme.Small, GlyphSize: 14, Title: "放大字号 (Ctrl+=)",
				}).Clicked() {
					a.set.FontSize = clampF(a.set.FontSize+1, 12, 30)
					store.PutSettings(a.set)
				}

				// 书签
				bmarked := ch.ID != "" && store.HasBookmark(b.ID, ch.ID)
				bicon := lucide.Bookmark()
				if bmarked {
					bicon = lucide.BookmarkCheck()
				}
				if action.ActionIcon(c, bicon, action.ActionIconProps{
					Size: theme.Small, GlyphSize: 15, Active: bmarked,
					Title: chose(bmarked, "取消书签 (Ctrl+M)", "加书签 (Ctrl+M)"),
				}).Clicked() {
					a.toggleBookmark()
				}

				// 排版设置浮层
				a.readerSettingsPopover(c, rp)
			})

			// ── 章节进度条 ──
			ui.Box(c).PaddingX(gutter).Shrink(0).Children(func() {
				ratio := float32(cur+1) / float32(len(flat))
				feedback.Progress(c, ratio*100, feedback.ProgressProps{
					Variant: feedback.ProgressBar, Status: feedback.ProgressActive, Size: theme.Small,
				})
			})

			// ── 正文 / 错误 / 锁定 / 骨架 ──
			switch {
			case ch.Locked && !a.readerBusy:
				ui.Box(c).Grow(1).Center().Children(func() {
					loggedIn := a.svc != nil && a.svc.HTTP.LoggedIn()
					sub := "该章节暂未开放或需登录账号后读取。"
					if loggedIn {
						sub = "站点当前未向该账号开放此章节，可在原站确认权限后重试。"
					}
					feedback.Result(c, feedback.ResultProps{
						Status:   feedback.ResultWarning,
						Title:    "无法读取本章节",
						SubTitle: sub,
						Extra: func() {
							ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
								if !loggedIn {
									if iconButton(c, lucide.LogIn(), "登录账号", action.ButtonProps{Variant: action.Primary}).Clicked() {
										a.openLogin()
									}
								} else if iconButton(c, lucide.RefreshCw(), "重新尝试", action.ButtonProps{Variant: action.Default}).Clicked() {
									chPtr := &b.Volumes[a.readVol].Chapters[a.readCh]
									chPtr.Locked = false
									a.readerErr = ""
									a.loadReaderChapter()
								}
								if cur < len(flat)-1 {
									if action.Button(c, "下一章", action.ButtonProps{Variant: chose(loggedIn, action.Primary, action.Default)}).Clicked() {
										a.readerNext()
									}
								}
							})
						},
					})
				})
			case a.readerErr != "" && !ch.Loaded:
				ui.Box(c).Grow(1).Center().Children(func() {
					feedback.Result(c, feedback.ResultProps{
						Status:   feedback.ResultError,
						Title:    "章节加载失败",
						SubTitle: a.readerErr,
						Extra: func() {
							if iconButton(c, lucide.RefreshCw(), "重试", action.ButtonProps{
								Variant: action.Primary,
							}).Clicked() {
								a.readerErr = ""
								a.loadReaderChapter()
							}
						},
					})
				})
			case a.readerBusy || !ch.Loaded:
				ui.Row(c).Grow(1).Center().Children(func() {
					ui.Column(c).Width(clampF(a.set.ReaderWidth, 560, 960)).Padding(sp6, gutter).Gap(sp3).Children(func() {
						display.Skeleton(c, display.SkeletonProps{Width: 260, Height: 24, Animation: display.SkeletonSweep})
						for range 10 {
							display.Skeleton(c, display.SkeletonProps{Height: 16, Animation: display.SkeletonSweep})
						}
					})
				})
			default:
				tr := chapterFade()
				scroll := ui.Scroll(c).Grow(1).Basis(0).Key("rc:" + ch.ID).Transition(tr)
				a.readerMenu(c, scroll)
				scroll.Children(func() {
					colW := clampF(a.set.ReaderWidth, 520, 1040)
					line := clampF(a.set.LineHeight, 1.3, 2.8)
					paraGapMul := clampF(a.set.ParaGap, 0.2, 2.0)
					sidePad := clampF(a.set.SidePadding, 12, 100)
					paras := reader.TrimLeadingTitle(ch.Paras, ch.Title)
					indentPrefix := "\u3000\u3000"
					if a.set.NoIndent {
						indentPrefix = ""
					}

					ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
						ui.Column(c).Width(colW).MaxWidthPercent(100).Padding(sp6, sidePad, sp7, sidePad).
							Gap(a.set.FontSize * paraGapMul).Children(func() {
							ui.Text(c, ch.Title).FontSize(a.set.FontSize+5).FontWeight(700).
								TextColor(ink).Center().Margin(0, 0, sp3, 0)

							if len(paras) == 0 {
								display.Empty(c, display.EmptyProps{
									Icon: lucide.FileText(), Title: "本章节暂无正文内容",
								})
							}
							for i, para := range paras {
								switch para.Kind {
								case "img":
									if para.Img == nil {
										continue
									}
									box := ui.Box(c).FillWidth().Radius(radius).Clip().Center()
									box.Transition(gridEnter(i % 6))
									box.Children(func() {
										if bm := a.cov.bitmap(para.Img.URL, b.URL); bm != nil {
											ui.Image(c, bm).Fit(ui.Contain).MaxWidth(max(120, colW-sidePad*2))
										} else {
											ui.Box(c).Height(200).FillWidth().Background(rp.surface2()).Center().Children(func() {
												ui.Icon(c, lucide.Image()).FontSize(22).TextColor(subInk)
											})
										}
									})
								default:
									ui.Text(c, indentPrefix+para.Text).FontSize(a.set.FontSize).
										TextColor(ink).LineHeight(line)
								}
							}

							// 章末导航
							ui.Row(c).Gap(sp3).Padding(sp6, 0, sp6, 0).AlignItems(ui.Center).Children(func() {
								if cur > 0 {
									if iconButton(c, lucide.ChevronLeft(), "上一章", action.ButtonProps{
										Variant: action.Default, Size: theme.Middle,
									}).Clicked() {
										a.readerPrev()
									}
								}
								ui.Box(c).Grow(1)
								if iconButton(c, lucide.List(), "目录", action.ButtonProps{
									Variant: action.Text, Size: theme.Middle,
								}).Clicked() {
									a.tocOpen = true
								}
								ui.Box(c).Grow(1)
								if cur < len(flat)-1 {
									if iconButton(c, lucide.ChevronRight(), "下一章", action.ButtonProps{
										Variant: action.Primary, Size: theme.Middle,
									}).Clicked() {
										a.readerNext()
									}
								}
							})
						})
					})
				})
			}
		})

		// ── 目录抽屉 ──
		a.readerTOCDrawer(c, rp, b)
	})
}

func (a *App) readerSettingsPopover(c *ui.Context, p pal) {
	trigger := action.ActionIcon(c, lucide.SlidersHorizontal(), action.ActionIconProps{
		Size: theme.Small, GlyphSize: 15, Title: "阅读排版设置", Active: a.readerOptsOpen,
	})
	overlay.Popover(c, trigger, &a.readerOptsOpen, overlay.PopoverProps{
		Placement: overlay.Bottom,
	}, func() {
		ui.Column(c).Width(320).Gap(sp3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "专业阅读排版").FontSize(13).FontWeight(650).TextColor(p.text())
				if action.Button(c, "恢复默认", action.ButtonProps{
					Variant: action.Text, Size: theme.Small,
				}).Clicked() {
					def := store.Defaults()
					a.set.FontSize = def.FontSize
					a.set.LineHeight = def.LineHeight
					a.set.ReaderWidth = def.ReaderWidth
					a.set.ReaderTheme = def.ReaderTheme
					a.set.ParaGap = def.ParaGap
					a.set.SidePadding = def.SidePadding
					a.set.NoIndent = def.NoIndent
					a.syncSegmentedIndices()
					store.PutSettings(a.set)
				}
			})

			// 5 档护眼阅读背景色卡
			ui.Column(c).Gap(sp1).Children(func() {
				ui.Text(c, "护眼背景").FontSize(11.5).TextColor(p.faint())
				swatches := []struct {
					key, label string
					bg, ink    ui.Color
				}{
					{"light", "纸白", ui.RGB(0xFF, 0xFF, 0xFF), ui.RGB(0x22, 0x22, 0x22)},
					{"warm", "暖黄", ui.RGB(0xFB, 0xF7, 0xED), ui.RGB(0x33, 0x2B, 0x21)},
					{"sepia", "羊皮纸", ui.RGB(0xF5, 0xEC, 0xD8), ui.RGB(0x3A, 0x2F, 0x22)},
					{"green", "豆沙绿", ui.RGB(0xE3, 0xED, 0xCD), ui.RGB(0x24, 0x33, 0x26)},
					{"dark", "深邃夜", ui.RGB(0x16, 0x17, 0x1A), ui.RGB(0xD8, 0xDA, 0xE0)},
				}
				ui.Row(c).Gap(6).FillWidth().Children(func() {
					for _, sw := range swatches {
						sw := sw
						active := a.set.ReaderTheme == sw.key
						btn := ui.Column(c).Grow(1).Basis(0).Height(44).Radius(radius).
							Center().Gap(2).Cursor(ui.CursorPointer).
							Background(sw.bg).Border(chose(active, float32(2), float32(1)), chose(active, p.accent(), p.line2()))
						btn.Children(func() {
							ui.Text(c, "文").FontSize(12.5).FontWeight(650).TextColor(sw.ink)
							ui.Text(c, sw.label).FontSize(10).TextColor(sw.ink).SingleLine()
						})
						if btn.Clicked() {
							a.set.ReaderTheme = sw.key
							a.syncSegmentedIndices()
							store.PutSettings(a.set)
						}
					}
				})
			})

			// 字号调节
			readerSliderField(c, p, "字号大小", fmt.Sprintf("%.0f px", a.set.FontSize),
				float64(a.set.FontSize), 12, 32, 1, func(nv float64) {
					a.set.FontSize = float32(nv)
					store.PutSettings(a.set)
				})

			// 行距调节（连续可调，步长 0.1）
			readerSliderField(c, p, "行高倍数", fmt.Sprintf("%.1f ×", a.set.LineHeight),
				float64(a.set.LineHeight), 1.3, 2.6, 0.1, func(nv float64) {
					a.set.LineHeight = float32(math.Round(nv*10) / 10)
					store.PutSettings(a.set)
				})

			// 段间距调节
			readerSliderField(c, p, "段落间距", fmt.Sprintf("%.2f em", a.set.ParaGap),
				float64(a.set.ParaGap), 0.25, 1.60, 0.05, func(nv float64) {
					a.set.ParaGap = float32(math.Round(nv*20) / 20)
					store.PutSettings(a.set)
				})

			// 正文列宽调节（520 - 1040 px）
			readerSliderField(c, p, "正文列宽", fmt.Sprintf("%.0f px", a.set.ReaderWidth),
				float64(a.set.ReaderWidth), 520, 1040, 20, func(nv float64) {
					a.set.ReaderWidth = float32(nv)
					store.PutSettings(a.set)
				})

			// 左右内边距调节
			readerSliderField(c, p, "左右留白", fmt.Sprintf("%.0f px", a.set.SidePadding),
				float64(a.set.SidePadding), 12, 96, 4, func(nv float64) {
					a.set.SidePadding = float32(nv)
					store.PutSettings(a.set)
				})

			// 段首缩进开关
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "段首两字符缩进").FontSize(12).TextColor(p.text())
				indentOn := !a.set.NoIndent
				choice.Switch(c, &indentOn, choice.SwitchProps{Size: theme.Small})
				if indentOn != !a.set.NoIndent {
					a.set.NoIndent = !indentOn
					store.PutSettings(a.set)
				}
			})
		})
	})
}

func readerSliderField(c *ui.Context, p pal, label, valText string, cur, minV, maxV, step float64, onChange func(float64)) {
	ui.Column(c).Gap(2).Children(func() {
		ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(p.faint())
			ui.Text(c, valText).FontSize(11.5).TextColor(p.dim()).FontFeatures("tnum")
		})
		v := cur
		choice.Slider(c, &v, choice.SliderProps{Min: minV, Max: maxV, Step: step})
		if math.Abs(v-cur) > 0.001 {
			onChange(v)
		}
	})
}

func chapterRuneCount(ch reader.Chapter) int {
	n := 0
	for _, p := range ch.Paras {
		if p.Kind != "img" {
			n += utf8.RuneCountInString(p.Text)
		}
	}
	return n
}

func (a *App) readerTOCDrawer(c *ui.Context, p pal, b *reader.Book) {
	feedback.Drawer(c, &a.tocOpen, feedback.DrawerProps{
		Placement: feedback.Left,
		Size:      340,
		Title:     "目录 · " + b.Title,
	}, func() {
		ui.Column(c).Gap(sp3).Children(func() {
			for vi, v := range b.Volumes {
				ui.Column(c).Gap(sp1).Children(func() {
					ui.Text(c, v.Title).FontSize(12).FontWeight(650).TextColor(p.faint()).
						Padding(sp1, sp2, sp1, sp2)
					for ci, ch := range v.Chapters {
						vi, ci, ch := vi, ci, ch
						active := vi == a.readVol && ci == a.readCh
						row := ui.Row(c).Height(32).PaddingX(sp2).Gap(sp2).
							AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
						switch {
						case active:
							row.Background(p.tk.PrimaryFillTertiary)
						case row.Hovered():
							row.Background(p.fill())
						}
						row.Children(func() {
							ui.Text(c, ch.Title).FontSize(12.5).
								TextColor(chose(active, p.accent(), p.text())).
								FontWeight(chose(active, 600, 400)).SingleLine().Grow(1)
							if ch.Locked {
								ui.Icon(c, lucide.Lock()).FontSize(11).TextColor(p.danger())
							} else if ch.Loaded {
								ui.Icon(c, lucide.Check()).FontSize(11).TextColor(p.ok())
							}
						})
						if row.Clicked() {
							a.tocOpen = false
							a.gotoChapter(vi, ci)
						}
					}
				})
			}
		})
	})
}

func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// flatIndex 当前全局章索引。
func (a *App) flatIndex() int {
	if a.book == nil {
		return -1
	}
	idx := 0
	for vi := 0; vi < len(a.book.Volumes); vi++ {
		if vi < a.readVol {
			idx += len(a.book.Volumes[vi].Chapters)
			continue
		}
		if vi == a.readVol {
			idx += a.readCh
			return idx
		}
	}
	return idx
}

func (a *App) readerBg(p pal) ui.Color {
	switch a.set.ReaderTheme {
	case "warm":
		return ui.RGB(0xFB, 0xF7, 0xED)
	case "sepia":
		return ui.RGB(0xF5, 0xEC, 0xD8)
	case "green":
		return ui.RGB(0xE3, 0xED, 0xCD)
	case "dark":
		return ui.RGB(0x16, 0x17, 0x1A)
	}
	return p.surface()
}

func (a *App) readerInk(p pal) ui.Color {
	switch a.set.ReaderTheme {
	case "warm":
		return ui.RGB(0x33, 0x2B, 0x21)
	case "sepia":
		return ui.RGB(0x3A, 0x2F, 0x22)
	case "green":
		return ui.RGB(0x24, 0x33, 0x26)
	case "dark":
		return ui.RGB(0xD8, 0xDA, 0xE0)
	}
	return p.text()
}

func (a *App) readerSubInk(p pal) ui.Color {
	switch a.set.ReaderTheme {
	case "warm":
		return ui.RGB(0x7A, 0x6F, 0x5D)
	case "sepia":
		return ui.RGB(0x7A, 0x6A, 0x55)
	case "green":
		return ui.RGB(0x55, 0x6D, 0x58)
	}
	return p.faint()
}

// loadReaderChapter 加载当前章正文。
func (a *App) loadReaderChapter() {
	b := a.book
	if b == nil || a.svc == nil {
		return
	}
	if a.readVol < 0 || a.readVol >= len(b.Volumes) {
		return
	}
	if a.readCh < 0 || a.readCh >= len(b.Volumes[a.readVol].Chapters) {
		return
	}
	ch := b.Volumes[a.readVol].Chapters[a.readCh]
	a.readerErr = ""
	if ch.Locked && (a.svc == nil || !a.svc.HTTP.LoggedIn()) {
		return
	}
	if ch.Loaded {
		a.saveProgress()
		go a.prefetchNextChapter(b, a.readVol, a.readCh)
		return
	}
	a.readerBusy = true
	vi, ci := a.readVol, a.readCh
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		err := a.svc.Fetcher.LoadChapter(ctx, b, vi, ci)
		if err == nil {
			if n := reader.ApplySplits(b); n > 0 {
				a.post(func() {
					a.notify(fmt.Sprintf("已按标题自动拆分为 %d 章", len(b.Volumes[vi].Chapters)), 1)
					_ = a.svc.Cache.Save(b)
				})
			} else {
				_ = a.svc.Cache.Save(b)
			}
		}
		a.post(func() {
			a.readerBusy = false
			if err != nil {
				a.readerErr = err.Error()
				return
			}
			a.saveProgress()
		})
		if err == nil {
			a.prefetchNextChapter(b, vi, ci)
		}
	}()
}

// prefetchNextChapter 静默预加载下一章（仅在后台抓网络，通过 post 在 UI 线程安全写回），实现翻章零等待。
func (a *App) prefetchNextChapter(b *reader.Book, vi, ci int) {
	if b == nil || a.svc == nil {
		return
	}
	nvi, nci := vi, ci+1
	if nvi < len(b.Volumes) && nci >= len(b.Volumes[nvi].Chapters) {
		nvi++
		nci = 0
	}
	for nvi < len(b.Volumes) && len(b.Volumes[nvi].Chapters) == 0 {
		nvi++
	}
	if nvi >= len(b.Volumes) {
		return
	}
	ch := b.Volumes[nvi].Chapters[nci]
	if ch.Loaded || ch.Locked || ch.ID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	body, err := a.svc.HTTP.ChapterDetail(ctx, ch.ID)
	if err != nil {
		return
	}
	title := ch.Title
	if body.Title != "" {
		title = body.Title
	}
	paras := reader.TrimLeadingTitle(reader.ConvertChapterBody(body), title)
	if body.Locked && len(paras) == 0 && strings.TrimSpace(body.Plain) == "" && strings.TrimSpace(body.HTML) == "" {
		return
	}
	chID := ch.ID
	a.post(func() {
		if a.book == nil || a.book.ID != b.ID || nvi >= len(a.book.Volumes) || nci >= len(a.book.Volumes[nvi].Chapters) {
			return
		}
		target := &a.book.Volumes[nvi].Chapters[nci]
		if target.ID != chID || target.Loaded {
			return
		}
		target.Title = title
		target.Paras = paras
		target.Locked = false
		target.Loaded = true
		go func(snapshot *reader.Book) {
			_ = a.svc.Cache.Save(snapshot)
		}(a.book)
	})
}

// saveProgress 保存阅读进度。
func (a *App) saveProgress() {
	b := a.book
	if b == nil {
		return
	}
	flat := b.Flat()
	idx := a.flatIndex()
	total := len(flat)
	prog := 0.0
	if total > 0 {
		prog = float64(idx+1) / float64(total)
	}
	id := ""
	if a.readVol >= 0 && a.readVol < len(b.Volumes) && a.readCh >= 0 && a.readCh < len(b.Volumes[a.readVol].Chapters) {
		id = b.Volumes[a.readVol].Chapters[a.readCh].ID
	}
	store.SaveProgress(store.Progress{
		BookID: b.ID, VolumeIdx: a.readVol, ChapterIdx: a.readCh,
		ChapterID: id, Done: idx + 1, Total: total,
	})
	store.UpdateShelf(b.ID, func(s *store.ShelfBook) {
		s.ReadChapter = idx
		s.Progress = prog
	})
}

// readerNext 下一章。
func (a *App) readerNext() {
	b := a.book
	if b == nil || len(b.Volumes) == 0 {
		return
	}
	vi, ci := a.readVol, a.readCh
	ci++
	if vi < len(b.Volumes) && ci >= len(b.Volumes[vi].Chapters) {
		vi++
		ci = 0
	}
	for vi < len(b.Volumes) && len(b.Volumes[vi].Chapters) == 0 {
		vi++
	}
	if vi >= len(b.Volumes) {
		a.notify("已经是最后一章", 0)
		return
	}
	a.readVol, a.readCh = vi, ci
	a.loadReaderChapter()
}

// readerPrev 上一章。
func (a *App) readerPrev() {
	b := a.book
	if b == nil || len(b.Volumes) == 0 {
		return
	}
	vi, ci := a.readVol, a.readCh
	ci--
	if ci < 0 {
		vi--
		for vi >= 0 && len(b.Volumes[vi].Chapters) == 0 {
			vi--
		}
		if vi < 0 {
			a.notify("已经是第一章", 0)
			return
		}
		ci = len(b.Volumes[vi].Chapters) - 1
	}
	a.readVol, a.readCh = vi, ci
	a.loadReaderChapter()
}

// readerMenu 阅读页右键菜单。
func (a *App) readerMenu(c *ui.Context, el ui.Element) {
	items := []overlay.MenuItem{
		{Key: "toc", Label: "打开目录", Icon: lucide.List()},
		{Divider: true},
		{Key: "zoomIn", Label: "放大字号", Icon: lucide.Plus(), Hotkey: "mod+="},
		{Key: "zoomOut", Label: "缩小字号", Icon: lucide.Minus(), Hotkey: "mod+-"},
		{Key: "zoomReset", Label: "重置字号", Icon: lucide.RotateCcw(), Hotkey: "mod+0"},
		{Divider: true},
		{Key: "themeLight", Label: "纸白背景", Icon: chose(a.set.ReaderTheme == "light", lucide.Check(), nil)},
		{Key: "themeWarm", Label: "暖黄护眼", Icon: chose(a.set.ReaderTheme == "warm", lucide.Check(), nil)},
		{Key: "themeSepia", Label: "羊皮纸背景", Icon: chose(a.set.ReaderTheme == "sepia", lucide.Check(), nil)},
		{Key: "themeGreen", Label: "豆沙绿护眼", Icon: chose(a.set.ReaderTheme == "green", lucide.Check(), nil)},
		{Key: "themeDark", Label: "深邃夜读", Icon: chose(a.set.ReaderTheme == "dark", lucide.Check(), nil)},
		{Divider: true},
	}
	if a.book != nil && len(a.book.Volumes) > 0 {
		items = append(items, overlay.MenuItem{Key: "exportVol", Label: "导出本卷 EPUB", Icon: lucide.Download()})
	}
	items = append(items, overlay.MenuItem{Key: "copyTitle", Label: "复制章节名", Icon: lucide.Copy()})

	switch overlay.ContextMenu(c, el, overlay.DropdownMenuProps{Items: items}) {
	case "toc":
		a.tocOpen = true
	case "zoomIn":
		a.set.FontSize = clampF(a.set.FontSize+1, 12, 32)
		store.PutSettings(a.set)
	case "zoomOut":
		a.set.FontSize = clampF(a.set.FontSize-1, 12, 32)
		store.PutSettings(a.set)
	case "zoomReset":
		a.set.FontSize = 17
		store.PutSettings(a.set)
	case "themeLight":
		a.set.ReaderTheme = "light"
		a.syncSegmentedIndices()
		store.PutSettings(a.set)
	case "themeWarm":
		a.set.ReaderTheme = "warm"
		a.syncSegmentedIndices()
		store.PutSettings(a.set)
	case "themeSepia":
		a.set.ReaderTheme = "sepia"
		a.syncSegmentedIndices()
		store.PutSettings(a.set)
	case "themeGreen":
		a.set.ReaderTheme = "green"
		a.syncSegmentedIndices()
		store.PutSettings(a.set)
	case "themeDark":
		a.set.ReaderTheme = "dark"
		a.syncSegmentedIndices()
		store.PutSettings(a.set)
	case "exportVol":
		if a.book != nil {
			a.startJob(a.book, a.readVol+1)
		}
	case "copyTitle":
		if a.book != nil && a.readVol < len(a.book.Volumes) && a.readCh < len(a.book.Volumes[a.readVol].Chapters) {
			mygo.Clipboard.WriteText(a.book.Volumes[a.readVol].Chapters[a.readCh].Title)
			a.notify("章节名已复制", 1)
		}
	}
}

// toggleBookmark 给当前章加/取消书签。
func (a *App) toggleBookmark() {
	b := a.book
	if b == nil || a.readVol < 0 || a.readVol >= len(b.Volumes) || a.readCh < 0 || a.readCh >= len(b.Volumes[a.readVol].Chapters) {
		return
	}
	ch := b.Volumes[a.readVol].Chapters[a.readCh]
	if store.HasBookmark(b.ID, ch.ID) {
		store.RemoveBookmark(b.ID, ch.ID)
		a.notify("已取消书签", 1)
		return
	}
	store.AddBookmark(store.Bookmark{
		BookID: b.ID, Title: b.Title,
		Volume: a.readVol, Chapter: a.readCh,
		ChapterID: ch.ID, ChTitle: ch.Title,
	})
	a.notify("已加书签", 1)
}
