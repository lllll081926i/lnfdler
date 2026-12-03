package gui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/form"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/store"
)

// settingsView 偏好设置页（基于 Lobe UI form.View / form.Group / form.Field）。
func (a *App) settingsView(c *ui.Context, p pal) {
	f := *ui.Local(c.Root(), "settingsForm", func() *form.Form[store.Settings] {
		return form.New(a.set)
	})
	f.Values = a.set

	ui.Column(c).Fill().Children(func() {
		a.pageHeader(c, p, "偏好设置", "外观、下载与阅读设置", func() {
			if iconButton(c, lucide.RotateCcw(), "恢复默认", action.ButtonProps{
				Variant: action.Text, Size: theme.Small,
			}).Clicked() {
				def := store.Defaults()
				a.set = def
				store.PutSettings(def)
				a.notify("已恢复默认设置", 1)
			}
		})

		ui.Scroll(c).Grow(1).Basis(0).Padding(sp5, gutter, gutter, gutter).Children(func() {
			ui.Column(c).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Column(c).Width(860).MaxWidthPercent(100).Children(func() {
					form.View(c, f, form.Props[store.Settings]{
						Variant:             form.Filled,
						ItemMinWidth:        240,
						ItemMinWidthPercent: 38,
						Gap:                 sp5,
					}, func() {
						// ── 外观 ──
						form.Group(c, f, form.GroupProps{
							Title: "外观", Icon: lucide.Palette(), Fixed: true,
						}, func() {
							form.Field(c, f, form.FieldProps{
								Name: "themeMode", Label: "应用主题", Desc: "选择浅色、深色或跟随操作系统外观",
								Value: a.set.ThemeMode,
							}, func() {
								modes := []string{"system", "light", "dark"}
								labels := []string{"跟随系统", "浅色", "深色"}
								prev := a.themeModeIdx
								action.Segmented(c, &a.themeModeIdx, labels, action.SegmentedProps{Size: theme.Middle})
								if a.themeModeIdx != prev && a.themeModeIdx >= 0 && a.themeModeIdx < len(modes) {
									a.set.ThemeMode = modes[a.themeModeIdx]
									store.PutSettings(a.set)
								}
							})
						})

						// ── 导出与下载 ──
						form.Group(c, f, form.GroupProps{
							Title: "导出与下载", Icon: lucide.Download(), Fixed: true,
						}, func() {
							form.Field(c, f, form.FieldProps{
								Name: "downloadDir", Label: "导出目录", Desc: "生成的 EPUB 文件保存位置",
								Value: a.set.DownloadDir,
							}, func() {
								ui.Row(c).FillWidth().Gap(sp2).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Grow(1).Children(func() {
										prev := a.set.DownloadDir
										field.Input(c, &a.set.DownloadDir, field.InputProps{
											Placeholder: "选择导出目录", Size: theme.Middle,
										})
										if a.set.DownloadDir != prev {
											store.PutSettings(a.set)
										}
									})
									if action.Button(c, "浏览…", action.ButtonProps{
										Variant: action.Default, Size: theme.Middle,
									}).Clicked() {
										go a.pickDir()
									}
								})
							})

							form.Field(c, f, form.FieldProps{
								Name: "splitByVolume", Label: "按卷拆分导出", Desc: "全书下载时按卷拆分成多个独立 EPUB 文件",
								Value: a.set.SplitByVolume,
							}, func() {
								prev := a.set.SplitByVolume
								choiceSwitch(c, &a.set.SplitByVolume)
								if a.set.SplitByVolume != prev {
									store.PutSettings(a.set)
								}
							})

							form.Field(c, f, form.FieldProps{
								Name: "skipImages", Label: "跳过插图", Desc: "仅导出纯文字章节，大幅减小 EPUB 体积",
								Value: a.set.SkipImages,
							}, func() {
								prev := a.set.SkipImages
								choiceSwitch(c, &a.set.SkipImages)
								if a.set.SkipImages != prev {
									store.PutSettings(a.set)
								}
							})

							form.Field(c, f, form.FieldProps{
								Name: "compress", Label: "压缩插图", Desc: "自动缩小超大插图以减小文件体积",
								Value: a.set.Compress,
							}, func() {
								prev := a.set.Compress
								choiceSwitch(c, &a.set.Compress)
								if a.set.Compress != prev {
									store.PutSettings(a.set)
								}
							})

							form.Field(c, f, form.FieldProps{
								Name: "concurrency", Label: "并发下载/导出数", Desc: "章节、插图与分卷导出并发线程数（默认 6）",
								Value: a.set.Concurrency,
							}, func() {
								v := float64(a.set.Concurrency)
								ui.Box(c).Width(120).Children(func() {
									field.InputNumber(c, &v, field.InputNumberProps{
										Min: 1, Max: 12, Step: 1, Size: theme.Middle,
									})
								})
								if int(v) != a.set.Concurrency && v >= 1 && v <= 12 {
									a.set.Concurrency = int(v)
									store.PutSettings(a.set)
								}
							})
						})

						// ── 网络与代理 ──
						form.Group(c, f, form.GroupProps{
							Title: "网络与代理", Icon: lucide.Wifi(), Fixed: true,
						}, func() {
							a.networkForm(c, f, p)
						})

						// ── 阅读排版 ──
						form.Group(c, f, form.GroupProps{
							Title: "阅读排版", Icon: lucide.BookOpen(), Fixed: true,
						}, func() {
							form.Field(c, f, form.FieldProps{
								Name: "fontSize", Label: "正文字号", Desc: "阅读器正文大小（12 – 32 px）",
								Value: a.set.FontSize,
							}, func() {
								ui.Row(c).FillWidth().Gap(sp3).AlignItems(ui.Center).Children(func() {
									v := float64(a.set.FontSize)
									ui.Box(c).Grow(1).Children(func() {
										choice.Slider(c, &v, choice.SliderProps{Min: 12, Max: 32, Step: 1})
									})
									if float32(v) != a.set.FontSize {
										a.set.FontSize = float32(v)
										store.PutSettings(a.set)
									}
									t := ui.Text(c, fmt.Sprintf("%.0f px", a.set.FontSize)).FontSize(12.5).
										TextColor(p.dim()).FontFeatures("tnum").Width(52).TextAlign(ui.End)
									numeric(t, false)
								})
							})

							form.Field(c, f, form.FieldProps{
								Name: "lineHeight", Label: "行高倍数", Desc: "自由调节正文行高比例（1.3 – 2.6 ×）",
								Value: a.set.LineHeight,
							}, func() {
								ui.Row(c).FillWidth().Gap(sp3).AlignItems(ui.Center).Children(func() {
									cur := float64(a.set.LineHeight)
									v := cur
									ui.Box(c).Grow(1).Children(func() {
										choice.Slider(c, &v, choice.SliderProps{Min: 1.3, Max: 2.6, Step: 0.1})
									})
									if math.Abs(v-cur) > 0.001 {
										a.set.LineHeight = float32(math.Round(v*10) / 10)
										store.PutSettings(a.set)
									}
									t := ui.Text(c, fmt.Sprintf("%.1f ×", a.set.LineHeight)).FontSize(12.5).
										TextColor(p.dim()).FontFeatures("tnum").Width(52).TextAlign(ui.End)
									numeric(t, false)
								})
							})

							form.Field(c, f, form.FieldProps{
								Name: "paraGap", Label: "段落间距", Desc: "段落之间的呼吸留白（0.25 – 1.60 em）",
								Value: a.set.ParaGap,
							}, func() {
								ui.Row(c).FillWidth().Gap(sp3).AlignItems(ui.Center).Children(func() {
									cur := float64(a.set.ParaGap)
									v := cur
									ui.Box(c).Grow(1).Children(func() {
										choice.Slider(c, &v, choice.SliderProps{Min: 0.25, Max: 1.60, Step: 0.05})
									})
									if math.Abs(v-cur) > 0.001 {
										a.set.ParaGap = float32(math.Round(v*20) / 20)
										store.PutSettings(a.set)
									}
									t := ui.Text(c, fmt.Sprintf("%.2f em", a.set.ParaGap)).FontSize(12.5).
										TextColor(p.dim()).FontFeatures("tnum").Width(58).TextAlign(ui.End)
									numeric(t, false)
								})
							})

							form.Field(c, f, form.FieldProps{
								Name: "readerWidth", Label: "正文列宽", Desc: "阅读区域居中排版的宽度（520 – 1040 px）",
								Value: a.set.ReaderWidth,
							}, func() {
								ui.Row(c).FillWidth().Gap(sp3).AlignItems(ui.Center).Children(func() {
									v := float64(a.set.ReaderWidth)
									ui.Box(c).Grow(1).Children(func() {
										choice.Slider(c, &v, choice.SliderProps{Min: 520, Max: 1040, Step: 20})
									})
									if float32(v) != a.set.ReaderWidth {
										a.set.ReaderWidth = float32(v)
										store.PutSettings(a.set)
									}
									t := ui.Text(c, fmt.Sprintf("%.0f px", a.set.ReaderWidth)).FontSize(12.5).
										TextColor(p.dim()).FontFeatures("tnum").Width(58).TextAlign(ui.End)
									numeric(t, false)
								})
							})

							form.Field(c, f, form.FieldProps{
								Name: "sidePadding", Label: "左右留白", Desc: "正文栏两侧内边距（12 – 96 px）",
								Value: a.set.SidePadding,
							}, func() {
								ui.Row(c).FillWidth().Gap(sp3).AlignItems(ui.Center).Children(func() {
									v := float64(a.set.SidePadding)
									ui.Box(c).Grow(1).Children(func() {
										choice.Slider(c, &v, choice.SliderProps{Min: 12, Max: 96, Step: 4})
									})
									if float32(v) != a.set.SidePadding {
										a.set.SidePadding = float32(v)
										store.PutSettings(a.set)
									}
									t := ui.Text(c, fmt.Sprintf("%.0f px", a.set.SidePadding)).FontSize(12.5).
										TextColor(p.dim()).FontFeatures("tnum").Width(52).TextAlign(ui.End)
									numeric(t, false)
								})
							})

							form.Field(c, f, form.FieldProps{
								Name: "firstIndent", Label: "段首缩进", Desc: "轻小说标准段首两字符缩进",
								Value: !a.set.NoIndent,
							}, func() {
								on := !a.set.NoIndent
								choiceSwitch(c, &on)
								if on != !a.set.NoIndent {
									a.set.NoIndent = !on
									store.PutSettings(a.set)
								}
							})

							form.Field(c, f, form.FieldProps{
								Name: "readerTheme", Label: "阅读护眼主题", Desc: "5 种独立护眼阅读配色方案",
								Value: a.set.ReaderTheme,
							}, func() {
								themes := []string{"light", "warm", "sepia", "green", "dark"}
								labels := []string{"纸白", "暖黄", "羊皮纸", "豆沙绿", "深邃夜"}
								prev := a.readerThemeIdx
								action.Segmented(c, &a.readerThemeIdx, labels, action.SegmentedProps{Size: theme.Middle})
								if a.readerThemeIdx != prev && a.readerThemeIdx >= 0 && a.readerThemeIdx < len(themes) {
									a.set.ReaderTheme = themes[a.readerThemeIdx]
									store.PutSettings(a.set)
								}
							})
						})

						// ── 存储与缓存 ──
						bookCnt, bookBytes := store.DirStats(store.CacheDir())
						covCnt, covBytes := store.DirStats(store.CoversDir())
						form.Group(c, f, form.GroupProps{
							Title: "存储与缓存", Icon: lucide.HardDrive(), Fixed: true,
						}, func() {
							form.Field(c, f, form.FieldProps{
								Name: "dataDir", Label: "数据目录", Desc: store.Dir(), Value: store.Dir(),
							}, func() {
								if iconButton(c, lucide.FolderOpen(), "打开目录", action.ButtonProps{
									Variant: action.Default, Size: theme.Middle,
								}).Clicked() {
									_ = mygo.Shell.OpenExternal(store.Dir())
								}
							})

							form.Field(c, f, form.FieldProps{
								Name: "bookCache", Label: "正文缓存",
								Desc:  fmt.Sprintf("已缓存 %d 本书籍内容（%s）", bookCnt, formatBytes(bookBytes)),
								Value: bookCnt,
							}, func() {
								if iconButton(c, lucide.Trash2(), "清理正文缓存", action.ButtonProps{
									Variant: action.Default, Size: theme.Middle,
								}).Clicked() {
									if a.svc != nil {
										_ = a.svc.Cache.Clear()
									} else {
										_ = store.ClearDirFiles(store.CacheDir())
									}
									a.notify("已清理正文缓存", 1)
								}
							})

							form.Field(c, f, form.FieldProps{
								Name: "coverCache", Label: "封面与插图缓存",
								Desc:  fmt.Sprintf("已缓存 %d 张图片（%s）", covCnt, formatBytes(covBytes)),
								Value: covCnt,
							}, func() {
								if iconButton(c, lucide.Trash2(), "清理图片缓存", action.ButtonProps{
									Variant: action.Default, Size: theme.Middle,
								}).Clicked() {
									_ = store.ClearDirFiles(store.CoversDir())
									a.notify("已清理图片缓存", 1)
								}
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) pickDir() {
	dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Title: "选择导出目录"})
	if err == nil && len(dirs) > 0 {
		a.post(func() {
			a.set.DownloadDir = dirs[0]
			store.PutSettings(a.set)
		})
	}
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
