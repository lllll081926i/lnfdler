package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// loadJobs 启动时从磁盘恢复任务队列。
func (a *App) loadJobs() {
	store.ResetRunningJobs()
	persisted := store.Jobs()
	for _, pj := range persisted {
		a.jobs = append(a.jobs, &Job{
			ID: pj.ID, BookID: pj.BookID, Title: pj.Title, Cover: pj.Cover,
			Mode: pj.Mode, Volume: pj.Volume, Stage: pj.Stage,
			Done: pj.Done, Total: pj.Total, State: pj.State,
			Err: pj.Err, Path: pj.Path, Started: pj.Started, Finished: pj.Updated,
		})
	}
	if a.svc != nil {
		for _, j := range a.jobs {
			if j.State == "queued" {
				j.State = "running"
				j.Stage = "structure"
				go a.runJobByID(j)
			}
		}
	}
}

// persistJobs 把当前队列写回磁盘。
func (a *App) persistJobs() {
	list := make([]store.Job, 0, len(a.jobs))
	for _, j := range a.jobs {
		list = append(list, store.Job{
			ID: j.ID, BookID: j.BookID, Title: j.Title, Cover: j.Cover,
			Mode: j.Mode, Volume: j.Volume, Stage: j.Stage,
			Done: j.Done, Total: j.Total, State: j.State,
			Err: j.Err, Path: j.Path, Started: j.Started, Updated: time.Now(),
		})
	}
	store.SaveJobs(list)
}

// startJob 开始一个下载/导出任务（volume == 0 → 全书；否则只导这一卷）。
func (a *App) startJob(b *reader.Book, volume int) {
	if b == nil || a.svc == nil {
		return
	}
	mode := "full"
	title := b.Title
	var vols []int
	if volume > 0 {
		mode = "volume"
		title = fmt.Sprintf("%s · 第%d卷", b.Title, volume)
		vols = []int{volume - 1}
	}
	j := &Job{
		ID:      fmt.Sprintf("%s:%d:%d", b.ID, volume, time.Now().UnixNano()),
		BookID:  b.ID,
		Title:   title,
		Cover:   b.Cover,
		Mode:    mode,
		Volume:  volume,
		Volumes: vols,
		Stage:   "structure",
		State:   "running",
		Started: time.Now(),
	}
	a.jobs = append([]*Job{j}, a.jobs...)
	a.persistJobs()
	a.go_(RouteDownloads, 1)
	a.notify("已加入下载队列："+title, 1)
	go a.runJob(j, b, volume)
}

// startVolumesJob 按所选多个分卷启动下载/导出任务（merge=true 合并成一本，false 按每卷单独导出）。
func (a *App) startVolumesJob(b *reader.Book, volIndices []int, merge bool) {
	if b == nil || a.svc == nil || len(volIndices) == 0 {
		return
	}
	sorted := append([]int(nil), volIndices...)
	sort.Ints(sorted)
	if len(sorted) == 1 {
		a.startJob(b, sorted[0]+1)
		return
	}
	if len(sorted) == len(b.Volumes) && merge {
		a.startJob(b, 0)
		return
	}
	suffix := "分别导出"
	if merge {
		suffix = "合并 EPUB"
	}
	title := fmt.Sprintf("%s · 已选%d卷（%s）", b.Title, len(sorted), suffix)
	j := &Job{
		ID:          fmt.Sprintf("%s:sel:%d", b.ID, time.Now().UnixNano()),
		BookID:      b.ID,
		Title:       title,
		Cover:       b.Cover,
		Mode:        "volumes",
		Volumes:     sorted,
		SplitExport: !merge,
		Stage:       "structure",
		State:       "running",
		Started:     time.Now(),
	}
	a.jobs = append([]*Job{j}, a.jobs...)
	a.persistJobs()
	a.go_(RouteDownloads, 1)
	a.notify("已加入下载队列："+title, 1)
	go a.runJob(j, b, 0)
}

// runJob 执行任务（仅加载目标卷，并发抓正文与插图，多卷并发打包与落盘）。
func (a *App) runJob(j *Job, b *reader.Book, volume int) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	a.post(func() { j.cancel = cancel })

	update := func(fn func(*Job)) {
		a.post(func() { fn(j) })
	}
	stage := func(s string, done, total int) {
		a.post(func() {
			j.Stage = s
			j.Done = done
			j.Total = total
			a.persistJobs()
		})
	}

	// 1) 结构
	if len(b.Volumes) == 0 {
		stage("structure", 0, 0)
		nb, err := a.svc.Fetcher.BuildStructure(ctx, b.ID, func(done, total int) {
			update(func(j *Job) { j.Done, j.Total = done, total })
		})
		if err != nil {
			a.post(func() {
				if ctx.Err() != nil {
					j.State = "canceled"
				} else {
					j.State, j.Err = "failed", err.Error()
				}
				a.persistJobs()
			})
			return
		}
		nb.Title = firstNonEmpty(nb.Title, b.Title)
		nb.Author = firstNonEmpty(nb.Author, b.Author)
		nb.Cover = firstNonEmpty(nb.Cover, b.Cover)
		a.post(func() {
			if a.book != nil && a.book.ID == nb.ID {
				a.book = nb
			}
		})
		b = nb
	}

	// 解析本次需要拉取与导出的目标卷
	var volIndices []int
	if volume > 0 {
		volIndices = []int{volume - 1}
	} else if len(j.Volumes) > 0 {
		volIndices = j.Volumes
	}

	workers := a.set.Concurrency
	if workers < 1 {
		workers = 6
	}

	// 2) 仅加载目标卷正文（避免选中单卷/少数卷时还全书抓章节）
	targetTotal := 0
	targetLoaded := 0
	if len(volIndices) > 0 {
		for _, vi := range volIndices {
			if vi >= 0 && vi < len(b.Volumes) {
				for _, ch := range b.Volumes[vi].Chapters {
					targetTotal++
					if ch.Loaded {
						targetLoaded++
					}
				}
			}
		}
	} else {
		targetTotal = b.ChapterCount()
		targetLoaded = b.LoadedCount()
	}
	stage("content", targetLoaded, targetTotal)
	if err := a.svc.Fetcher.LoadVolumes(ctx, b, volIndices, workers, func(done, _ int) {
		update(func(j *Job) { j.Done, j.Total = targetLoaded+done, targetTotal })
	}); err != nil {
		a.post(func() {
			if ctx.Err() != nil {
				j.State = "canceled"
			} else {
				j.State, j.Err = "failed", "拉取正文失败："+err.Error()
			}
			a.persistJobs()
		})
		return
	}
	_ = a.svc.Cache.Save(b)

	// 3) 并发导出 EPUB
	splitByVol := volume == 0 && a.set.SplitByVolume
	if len(j.Volumes) > 0 && volume == 0 {
		splitByVol = j.SplitExport
	}
	stage("build", 0, max(1, targetTotal))
	res, err := a.svc.Exporter.Export(ctx, b, reader.ExportOptions{
		VolumeIdx:     volume,
		VolumeIndices: j.Volumes,
		SkipImages:    a.set.SkipImages,
		Compress:      a.set.Compress,
		SplitByVolume: splitByVol,
		Concurrency:   workers,
	}, func(st string, done, t int) {
		update(func(j *Job) { j.Stage = st; j.Done = done; j.Total = t })
	})
	if err != nil {
		a.post(func() {
			if ctx.Err() != nil {
				j.State = "canceled"
			} else {
				j.State, j.Err = "failed", err.Error()
			}
			a.persistJobs()
		})
		return
	}

	// 4) 并发落盘
	stage("write", 0, len(res))
	dir := a.set.DownloadDir
	if dir == "" {
		dir = store.EpubDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.post(func() {
			j.State, j.Err = "failed", "创建目录失败："+err.Error()
			a.persistJobs()
		})
		return
	}
	var writeMu sync.Mutex
	var writeWG sync.WaitGroup
	var writeErr error
	var lastPath string
	written := 0
	for _, r := range res {
		r := r
		writeWG.Add(1)
		go func() {
			defer writeWG.Done()
			path := filepath.Join(dir, r.FileName+".epub")
			err := os.WriteFile(path, r.Data, 0o644)
			writeMu.Lock()
			if err != nil && writeErr == nil {
				writeErr = err
			}
			if err == nil {
				lastPath = path
			}
			written++
			d := written
			writeMu.Unlock()
			update(func(j *Job) { j.Done = d })
		}()
	}
	writeWG.Wait()
	if writeErr != nil {
		a.post(func() {
			j.State, j.Err = "failed", "写入失败："+writeErr.Error()
			a.persistJobs()
		})
		return
	}

	a.post(func() {
		j.State = "done"
		j.Stage = "done"
		j.Done = j.Total
		j.Path = lastPath
		j.Finished = time.Now()
		a.persistJobs()
		a.notify("导出完成："+filepath.Base(lastPath), 1)
	})
	store.MarkDownloaded(store.ShelfBook{
		ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover, Status: b.Status,
		Words: b.Words, Chapters: b.ChapterCount(), UpdatedAt: b.UpdatedAt, Downloaded: true,
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// downloadsView 下载与导出任务页。
func (a *App) downloadsView(c *ui.Context, p pal) {
	running, done, failed := 0, 0, 0
	for _, j := range a.jobs {
		switch j.State {
		case "running", "queued":
			running++
		case "done":
			done++
		case "failed":
			failed++
		}
	}

	ui.Column(c).Fill().Children(func() {
		a.pageHeader(c, p, "下载与导出", fmt.Sprintf("进行中 %d · 已完成 %d · 失败 %d", running, done, failed), func() {
			if done > 0 {
				if iconButton(c, lucide.CheckCheck(), "清除已完成", action.ButtonProps{
					Variant: action.Text, Size: theme.Small,
				}).Clicked() {
					kept := make([]*Job, 0, len(a.jobs))
					for _, j := range a.jobs {
						if j.State != "done" {
							kept = append(kept, j)
						}
					}
					a.jobs = kept
					a.persistJobs()
				}
			}
			if iconButton(c, lucide.FolderOpen(), "打开导出目录", action.ButtonProps{
				Variant: action.Default, Size: theme.Small,
			}).Clicked() {
				dir := a.set.DownloadDir
				if dir == "" {
					dir = store.EpubDir()
				}
				_ = os.MkdirAll(dir, 0o755)
				_ = mygo.Shell.OpenExternal(dir)
			}
		})

		// 汇总进度条
		if running > 0 {
			var sum, total float32
			for _, j := range a.jobs {
				if j.State == "running" && j.Total > 0 {
					sum += float32(j.Done)
					total += float32(j.Total)
				}
			}
			if total > 0 {
				ui.Box(c).Padding(sp3, gutter, 0, gutter).Shrink(0).Children(func() {
					feedback.Progress(c, sum/total*100, feedback.ProgressProps{
						Variant: feedback.ProgressBar, Status: feedback.ProgressActive, Size: theme.Small,
					})
				})
			}
		}

		ui.Scroll(c).Grow(1).Basis(0).Padding(sp4, gutter, gutter, gutter).Children(func() {
			if len(a.jobs) == 0 {
				display.Empty(c, display.EmptyProps{
					Icon: lucide.Download(), Title: "没有下载任务",
					Description: "在书籍详情页点击「下载 EPUB」选择分卷或整本导出，也可在分卷旁直接点击「下载本卷」。", Page: true,
				})
				return
			}
			var removeID string
			ui.Column(c).Gap(sp3).Children(func() {
				for i, j := range a.jobs {
					if a.jobRow(c, p, j, i) {
						removeID = j.ID
					}
				}
			})
			if removeID != "" {
				kept := make([]*Job, 0, len(a.jobs))
				for _, x := range a.jobs {
					if x.ID != removeID {
						kept = append(kept, x)
					}
				}
				a.jobs = kept
				a.persistJobs()
			}
		})
	})
}

// jobRow 一条任务卡片，返回是否请求删除该任务。
func (a *App) jobRow(c *ui.Context, p pal, j *Job, idx int) bool {
	removed := false
	card := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).
		Key("job:"+j.ID).Padding(sp3, sp4).Radius(radiusL).Transition(rowEnter(idx))
	card.Children(func() {
		ui.Column(c).Gap(sp2).Children(func() {
			ui.Row(c).Gap(sp3).AlignItems(ui.Center).Children(func() {
				// 小封面或状态图标
				if j.Cover != "" {
					if bm := a.cov.bitmap(j.Cover, ""); bm != nil {
						ui.Box(c).Size(36, 52).Radius(4).Clip().Shrink(0).Children(func() {
							ui.Image(c, bm).Fit(ui.Cover).Fill()
						})
					}
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, j.Title).FontSize(13.5).FontWeight(600).TextColor(p.text()).SingleLine()
						tagColor, tagLabel := jobStatusTag(j.State)
						display.Tag(c, tagLabel, display.TagProps{
							Color: tagColor, Variant: display.TagFilled, Size: theme.Small,
						})
					})
					ui.Text(c, stageLabel(j)).FontSize(11.5).TextColor(p.faint()).SingleLine()
				})

				ui.Row(c).Gap(sp1).AlignItems(ui.Center).Shrink(0).Children(func() {
					if j.State == "done" && j.Path != "" {
						if iconButton(c, lucide.FolderOpen(), "打开所在目录", action.ButtonProps{
							Variant: action.Filled, Size: theme.Small,
						}).Clicked() {
							_ = mygo.Shell.OpenExternal(filepath.Dir(j.Path))
						}
					}
					if j.State == "running" {
						if iconButton(c, lucide.Square(), "取消", action.ButtonProps{
							Variant: action.Default, Size: theme.Small,
						}).Clicked() {
							if j.cancel != nil {
								j.cancel()
							}
							j.State = "canceled"
							j.Finished = time.Now()
							a.persistJobs()
						}
					}
					if j.State == "failed" || j.State == "canceled" {
						if iconButton(c, lucide.RotateCw(), "重试", action.ButtonProps{
							Variant: action.Primary, Size: theme.Small,
						}).Clicked() {
							j.State = "running"
							j.Stage = "structure"
							j.Done, j.Total, j.Err, j.Path = 0, 0, "", ""
							a.persistJobs()
							go a.runJobByID(j)
						}
					}
					if action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{
						Size: theme.Small, GlyphSize: 14, Danger: true, Title: "移除记录",
					}).Clicked() {
						if j.cancel != nil {
							j.cancel()
						}
						removed = true
					}
				})
			})

			// 4 阶段圆点进度指示器（点、文字与连接线严格垂直居中对齐）+ 细进度条
			if j.State == "running" {
				jobSteps(c, p, j.Stage)
				feedback.Progress(c, j.Ratio()*100, feedback.ProgressProps{
					Variant: feedback.ProgressBar, Status: feedback.ProgressActive, Size: theme.Small,
				})
			} else if j.State == "done" {
				feedback.Progress(c, 100, feedback.ProgressProps{
					Variant: feedback.ProgressBar, Status: feedback.ProgressSuccess, Size: theme.Small,
				})
			}

			if j.State == "failed" && j.Err != "" {
				feedback.Alert(c, j.Err, feedback.AlertProps{Type: feedback.Error, Variant: feedback.Soft})
			}
		})
	})
	return removed
}

func jobSteps(c *ui.Context, p pal, stage string) {
	labels := []string{"目录", "正文", "打包", "写入"}
	cur := jobStageStep(stage)
	ui.Row(c).Height(22).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		for i, lbl := range labels {
			finished := i < cur
			active := i == cur
			dotCol := p.faint()
			txtCol := p.faint()
			fw := 400
			if finished || active {
				dotCol = p.accent()
				txtCol = p.text()
			}
			if active {
				fw = 600
			}
			ui.Row(c).Height(22).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(7, 7).Radius(4).Background(dotCol).Shrink(0)
				ui.Text(c, lbl).FontSize(12).FontWeight(fw).TextColor(txtCol).SingleLine()
			})
			if i < len(labels)-1 {
				lineCol := p.line()
				if finished {
					lineCol = p.accent()
				}
				ui.Box(c).Height(1).Grow(1).MinWidth(16).Background(lineCol)
			}
		}
	})
}

// openDownloadPicker 打开下载分卷选择弹窗（点击「下载 EPUB」时先选卷而不是直接下全书）。
func (a *App) openDownloadPicker(b *reader.Book) {
	if b == nil {
		return
	}
	a.dlPickerBook = b
	a.dlPickerOpen = true
	a.dlPickerBusy = false
	a.dlPickerErr = ""
	a.dlPickerSel = map[int]bool{}
	a.dlPickerMerge = !a.set.SplitByVolume
	if len(b.Volumes) == 1 {
		a.dlPickerSel[0] = true
		return
	}
	if len(b.Volumes) > 0 || a.svc == nil {
		return
	}
	if cached, err := a.svc.Cache.Load(b.ID); err == nil && len(cached.Volumes) > 0 {
		a.dlPickerBook = cached
		if len(cached.Volumes) == 1 {
			a.dlPickerSel[0] = true
		}
		return
	}
	a.dlPickerBusy = true
	bookID := b.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		nb, err := a.svc.Fetcher.BuildStructure(ctx, bookID, nil)
		a.post(func() {
			a.dlPickerBusy = false
			if err != nil {
				a.dlPickerErr = err.Error()
				return
			}
			if a.dlPickerBook != nil && a.dlPickerBook.ID == bookID {
				nb.Title = firstNonEmpty(nb.Title, a.dlPickerBook.Title)
				nb.Author = firstNonEmpty(nb.Author, a.dlPickerBook.Author)
				nb.Cover = firstNonEmpty(nb.Cover, a.dlPickerBook.Cover)
				a.dlPickerBook = nb
				if len(nb.Volumes) == 1 {
					a.dlPickerSel[0] = true
				}
			}
		})
	}()
}

// downloadPickerModal 分卷下载选择弹窗。
func (a *App) downloadPickerModal(c *ui.Context, p pal) {
	b := a.dlPickerBook
	title := "选择下载分卷"
	if b != nil && b.Title != "" {
		title = "选择下载分卷 · " + clampRunes(b.Title, 20)
	}
	var selIndices []int
	if b != nil {
		for vi := range b.Volumes {
			if a.dlPickerSel[vi] {
				selIndices = append(selIndices, vi)
			}
		}
	}
	okText := "请先选择分卷"
	if len(selIndices) > 0 {
		okText = fmt.Sprintf("开始下载 (%d 卷)", len(selIndices))
	}

	okClicked := false
	feedback.Modal(c, &a.dlPickerOpen, feedback.ModalProps{
		Title:    title,
		Width:    500,
		NoFooter: true,
	}, func() {
		if b == nil {
			return
		}
		if a.dlPickerBusy {
			ui.Box(c).Height(120).Center().Children(func() {
				feedback.Spin(c, feedback.SpinProps{Tip: "正在获取分卷目录…"}, nil)
			})
			return
		}
		if a.dlPickerErr != "" {
			feedback.Alert(c, "获取分卷列表失败："+a.dlPickerErr, feedback.AlertProps{
				Type: feedback.Error, Variant: feedback.Soft,
			})
			return
		}
		if len(b.Volumes) == 0 {
			display.Empty(c, display.EmptyProps{
				Icon: lucide.BookOpen(), Title: "暂无可下载分卷",
			})
			return
		}

		ui.Column(c).Gap(sp3).Children(func() {
			allSel := len(selIndices) == len(b.Volumes)
			ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
				toggleLabel := fmt.Sprintf("全选 (%d 卷)", len(b.Volumes))
				if allSel {
					toggleLabel = "取消全选"
				}
				if action.Button(c, toggleLabel, action.ButtonProps{
					Variant: action.Filled, Size: theme.Small,
				}).Clicked() {
					if allSel {
						a.dlPickerSel = map[int]bool{}
					} else {
						for vi := range b.Volumes {
							a.dlPickerSel[vi] = true
						}
					}
				}
				ui.Box(c).Grow(1)
				if len(selIndices) > 1 {
					choice.Checkbox(c, &a.dlPickerMerge, "合并为一个 EPUB", choice.CheckboxProps{})
				}
			})

			ui.Scroll(c).MaxHeight(320).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					for vi, v := range b.Volumes {
						vi, v := vi, v
						checked := a.dlPickerSel[vi]
						row := ui.Row(c).Key(fmt.Sprintf("dlv:%d", vi)).
							Padding(8, 12).Gap(sp2).AlignItems(ui.Center).
							Radius(radius).Cursor(ui.CursorPointer).
							Border(1, chose(checked, p.accent(), p.line()))
						if checked {
							row.Background(p.tk.PrimaryFillTertiary)
						} else if row.Hovered() {
							row.Background(p.fill())
						}
						row.Children(func() {
							boxVal := checked
							choice.Checkbox(c, &boxVal, "", choice.CheckboxProps{})
							if boxVal != checked {
								a.dlPickerSel[vi] = boxVal
							}
							vTitle := v.Title
							if vTitle == "" {
								vTitle = fmt.Sprintf("第 %d 卷", vi+1)
							}
							ui.Text(c, vTitle).FontSize(13).FontWeight(chose(checked, 550, 450)).
								TextColor(p.text()).SingleLine().Grow(1).MinWidth(0)
							cached := 0
							for _, ch := range v.Chapters {
								if ch.Loaded {
									cached++
								}
							}
							meta := fmt.Sprintf("%d 章", len(v.Chapters))
							if cached > 0 {
								meta += fmt.Sprintf(" · 已缓存 %d", cached)
							}
							ui.Text(c, meta).FontSize(11.5).TextColor(p.faint()).Shrink(0)
						})
						if row.Clicked() {
							a.dlPickerSel[vi] = !a.dlPickerSel[vi]
						}
					}
				})
			})

			ui.Row(c).Gap(sp2).Justify(ui.End).AlignItems(ui.Center).Padding(sp2, 0, 0, 0).Children(func() {
				if action.Button(c, "取消", action.ButtonProps{Variant: action.Default, Size: theme.Middle}).Clicked() {
					a.dlPickerOpen = false
				}
				if action.Button(c, okText, action.ButtonProps{
					Variant: action.Primary, Size: theme.Middle,
				}).Disabled(len(selIndices) == 0 || a.dlPickerBusy).Clicked() {
					okClicked = true
				}
			})
		})
	})
	if okClicked && b != nil && len(selIndices) > 0 {
		a.dlPickerOpen = false
		a.startVolumesJob(b, selIndices, a.dlPickerMerge)
	}
}

func jobStatusTag(state string) (display.TagColor, string) {
	switch state {
	case "running":
		return display.TagProcessing, "进行中"
	case "done":
		return display.TagSuccess, "已完成"
	case "failed":
		return display.TagError, "失败"
	case "canceled":
		return display.TagWarning, "已取消"
	default:
		return display.TagGray, "排队中"
	}
}

func jobStageStep(stage string) int {
	switch stage {
	case "structure":
		return 0
	case "content":
		return 1
	case "build":
		return 2
	case "write":
		return 3
	case "done":
		return 4
	}
	return 0
}

func stageLabel(j *Job) string {
	switch j.Stage {
	case "structure":
		return fmt.Sprintf("获取目录 %d/%d 卷", j.Done, j.Total)
	case "content":
		return fmt.Sprintf("下载正文 %d/%d 章", j.Done, j.Total)
	case "build":
		return fmt.Sprintf("生成 EPUB %d/%d", j.Done, j.Total)
	case "write":
		return "写入文件"
	case "done":
		if j.Path != "" {
			return "完成 · " + filepath.Base(j.Path)
		}
		return "完成"
	}
	return j.Stage
}

// runJobByID 从磁盘恢复的任务：重新拉结构后继续。
func (a *App) runJobByID(j *Job) {
	if a.svc == nil {
		a.post(func() {
			j.State = "queued"
			a.persistJobs()
		})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	nb, err := a.svc.Fetcher.BuildStructure(ctx, j.BookID, nil)
	if err != nil {
		a.post(func() {
			j.State, j.Err = "failed", "恢复任务失败："+err.Error()
			a.persistJobs()
		})
		return
	}
	a.runJob(j, nb, j.Volume)
}
