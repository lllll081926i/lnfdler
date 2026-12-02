package reader

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"lnfdler/internal/epub"
	"lnfdler/internal/lnfun"
)

// ExportOptions 导出选项。
type ExportOptions struct {
	// VolumeIdx 只导出某一卷（1-based，0 = 按 VolumeIndices 或全书）
	VolumeIdx int
	// VolumeIndices 导出指定的若干卷（0-based，空且 VolumeIdx==0 时导出全书）
	VolumeIndices []int
	// SkipImages 跳过插图
	SkipImages bool
	// Compress 压缩图片
	Compress bool
	// SplitByVolume 按卷拆成多个 EPUB（否则合成一本）
	SplitByVolume bool
	// Concurrency 章节与插图并发线程数（默认 6）
	Concurrency int
}

// Exporter 导出 EPUB。
type Exporter struct {
	C *lnfun.Client
}

// NewExporter 创建导出器。
func NewExporter(c *lnfun.Client) *Exporter { return &Exporter{C: c} }

// Result 一本导出结果。
type Result struct {
	FileName string
	Data     []byte
	Stats    epub.Stats
	Volume   string
}

func resolveTargetVolumes(b *Book, opt ExportOptions) ([]int, error) {
	if opt.VolumeIdx > 0 {
		if opt.VolumeIdx > len(b.Volumes) {
			return nil, fmt.Errorf("卷号超出范围")
		}
		return []int{opt.VolumeIdx - 1}, nil
	}
	if len(opt.VolumeIndices) > 0 {
		seen := make(map[int]bool, len(opt.VolumeIndices))
		var out []int
		for _, vi := range opt.VolumeIndices {
			if vi < 0 || vi >= len(b.Volumes) {
				return nil, fmt.Errorf("卷索引 %d 超出范围", vi+1)
			}
			if !seen[vi] {
				seen[vi] = true
				out = append(out, vi)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("未选择任何卷")
		}
		return out, nil
	}
	out := make([]int, len(b.Volumes))
	for i := range b.Volumes {
		out[i] = i
	}
	return out, nil
}

// Export 导出书籍（支持并发拉取正文、并发抓图与多卷并发打包）。
func (e *Exporter) Export(ctx context.Context, b *Book, opt ExportOptions, onProgress func(stage string, done, total int)) ([]Result, error) {
	volIndices, err := resolveTargetVolumes(b, opt)
	if err != nil {
		return nil, err
	}
	workers := opt.Concurrency
	if workers < 1 {
		workers = 6
	}
	if workers > 16 {
		workers = 16
	}

	// 1) 仅确保目标卷正文已缓存
	targetTotal := 0
	targetLoaded := 0
	for _, vi := range volIndices {
		for _, ch := range b.Volumes[vi].Chapters {
			targetTotal++
			if ch.Loaded {
				targetLoaded++
			}
		}
	}
	if onProgress != nil {
		onProgress("content", targetLoaded, targetTotal)
	}
	f := NewFetcher(e.C)
	if err := f.LoadVolumes(ctx, b, volIndices, workers, func(done, _ int) {
		if onProgress != nil {
			onProgress("content", targetLoaded+done, targetTotal)
		}
	}); err != nil {
		return nil, fmt.Errorf("拉取正文失败: %w", err)
	}

	// 2) 旧书「整本一章」自动分章
	ApplySplits(b)

	// 3) 预并发抓取全部插图与封面，消除逐图串行网络等待
	vols := make([]*Volume, len(volIndices))
	for i, vi := range volIndices {
		vols[i] = &b.Volumes[vi]
	}
	imgReg := newImgRegistry(e.C, b.URL)
	if !opt.SkipImages {
		e.prefetchImages(ctx, b, vols, imgReg, workers, onProgress)
	}

	// 4) 组装 EPUB（按卷拆分时多卷并发生成，避免单线程阻塞）
	if opt.SplitByVolume && len(volIndices) > 1 {
		results := make([]*Result, len(volIndices))
		sem := make(chan struct{}, workers)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var firstErr error
		built := 0
		for idx, vi := range volIndices {
			wg.Add(1)
			go func(slot, volIdx int) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if err := ctx.Err(); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				r, err := e.buildOne(ctx, b, volIdx, opt, imgReg, nil)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
				} else {
					results[slot] = r
				}
				built++
				d := built
				mu.Unlock()
				if onProgress != nil {
					onProgress("build", d, len(volIndices))
				}
			}(idx, vi)
		}
		wg.Wait()
		if firstErr != nil {
			return nil, firstErr
		}
		out := make([]Result, 0, len(results))
		for _, r := range results {
			if r != nil {
				out = append(out, *r)
			}
		}
		return out, nil
	}

	if len(volIndices) == 1 && (opt.VolumeIdx > 0 || opt.SplitByVolume) {
		r, err := e.buildOne(ctx, b, volIndices[0], opt, imgReg, onProgress)
		if err != nil {
			return nil, err
		}
		return []Result{*r}, nil
	}

	r, err := e.buildEPUB(ctx, b, b.Title, vols, opt, imgReg, onProgress)
	if err != nil {
		return nil, err
	}
	return []Result{*r}, nil
}

// prefetchImages 并发抓取去重后的全书/目标卷图片，彻底取代串行逐图等待。
func (e *Exporter) prefetchImages(ctx context.Context, b *Book, vols []*Volume, imgReg *imgRegistry, workers int, onProgress func(string, int, int)) {
	seen := map[string]bool{}
	var urls []string
	addURL := func(u string) {
		u = strings.TrimSpace(u)
		if u != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	addURL(b.Cover)
	for _, v := range vols {
		for ci := range v.Chapters {
			for _, p := range v.Chapters[ci].Paras {
				if p.Kind == "img" && p.Img != nil {
					addURL(p.Img.URL)
				}
			}
		}
	}
	if len(urls) == 0 {
		return
	}
	if workers < 4 {
		workers = 4
	}
	if len(urls) < workers {
		workers = len(urls)
	}
	if onProgress != nil {
		onProgress("build", 0, len(urls))
	}
	ch := make(chan string, len(urls))
	for _, u := range urls {
		ch <- u
	}
	close(ch)

	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for u := range ch {
				if ctx.Err() != nil {
					return
				}
				_, _ = imgReg.fetch(ctx, u)
				mu.Lock()
				done++
				d := done
				mu.Unlock()
				if onProgress != nil {
					onProgress("build", d, len(urls))
				}
			}
		}()
	}
	wg.Wait()
}

// buildOne 导出一卷。
func (e *Exporter) buildOne(ctx context.Context, b *Book, vi int, opt ExportOptions, imgReg *imgRegistry, onProgress func(string, int, int)) (*Result, error) {
	v := &b.Volumes[vi]
	title := fmt.Sprintf("%s%s", b.Title, volumeSuffix(v.Title, vi+1))
	r, err := e.buildEPUB(ctx, b, title, []*Volume{v}, opt, imgReg, onProgress)
	if err != nil {
		if len(v.Chapters) == 0 || err.Error() == "没有可导出的章节" {
			return nil, fmt.Errorf("第 %d 卷没有可导出的章节", vi+1)
		}
		return nil, err
	}
	r.Volume = v.Title
	return r, nil
}

// buildEPUB 统一构建全书或单卷 EPUB（每个 EPUB 持独立 Item 元信息拷贝，保证多卷并发零竞争）。
func (e *Exporter) buildEPUB(ctx context.Context, b *Book, title string, vols []*Volume, opt ExportOptions, imgReg *imgRegistry, onProgress func(string, int, int)) (*Result, error) {
	if imgReg == nil {
		imgReg = newImgRegistry(e.C, b.URL)
	}
	eb := &epub.Book{
		Title:       title,
		Author:      b.Author,
		Publisher:   "轻之国度",
		Description: b.Summary,
		Subject:     b.Tags,
		Source:      b.URL,
		Language:    epub.GuessLanguage(title + b.Summary),
	}
	localImgs := map[string]*epub.Item{}
	cloneImg := func(url string) (*epub.Item, error) {
		if cp, ok := localImgs[url]; ok {
			return cp, nil
		}
		src, err := imgReg.fetch(ctx, url)
		if err != nil {
			return nil, err
		}
		cp := &epub.Item{
			MediaType: src.MediaType,
			Data:      src.Data,
			Width:     src.Width,
			Height:    src.Height,
		}
		localImgs[url] = cp
		return cp, nil
	}

	total := 0
	for _, v := range vols {
		total += len(v.Chapters)
	}
	done := 0
	for _, v := range vols {
		ev := epub.Volume{Title: v.Title}
		var firstImg *epub.Item
		for ci := range v.Chapters {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			ch := &v.Chapters[ci]
			ec := epub.Chapter{Title: ch.Title}
			for _, p := range ch.Paras {
				switch p.Kind {
				case "img":
					if opt.SkipImages || p.Img == nil {
						continue
					}
					it, err := cloneImg(p.Img.URL)
					if err != nil {
						continue
					}
					if p.Img.Width > 0 {
						it.Width = p.Img.Width
					}
					if p.Img.Height > 0 {
						it.Height = p.Img.Height
					}
					if firstImg == nil {
						firstImg = it
					}
					ec.Blocks = append(ec.Blocks, epub.Block{Kind: "img", Image: it, Alt: ch.Title})
				default:
					t := strings.TrimSpace(p.Text)
					if t == "" {
						continue
					}
					ec.Blocks = append(ec.Blocks, epub.Block{Kind: "p", Text: t})
				}
			}
			done++
			if onProgress != nil {
				onProgress("build", done, total)
			}
			if len(ec.Blocks) > 0 {
				ev.Chapters = append(ev.Chapters, ec)
			}
		}
		if len(ev.Chapters) == 0 {
			continue
		}
		if !opt.SkipImages {
			ev.Cover = firstImg
		}
		eb.Volumes = append(eb.Volumes, ev)
	}
	if len(eb.Volumes) == 0 {
		return nil, fmt.Errorf("没有可导出的章节")
	}
	if !opt.SkipImages && b.Cover != "" {
		if it, err := cloneImg(b.Cover); err == nil {
			eb.Cover = it
			it.IsCover = true
		}
	}
	if eb.Cover == nil {
		for i := range eb.Volumes {
			if eb.Volumes[i].Cover != nil {
				eb.Cover = eb.Volumes[i].Cover
				eb.Cover.IsCover = true
				break
			}
		}
	}
	if opt.Compress {
		compressBook(eb)
	}
	raw, stats, err := epub.Write(eb)
	if err != nil {
		return nil, err
	}
	return &Result{
		FileName: epub.FileName(title),
		Data:     raw,
		Stats:    stats,
	}, nil
}

// volumeSuffix 卷号后缀。
func volumeSuffix(title string, fallback int) string {
	// 优先取标题里的数字
	var num string
	var cur strings.Builder
	for _, r := range title {
		if r >= '0' && r <= '9' {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			num = cur.String()
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		num = cur.String()
	}
	if num != "" && len(num) <= 4 {
		return num
	}
	return fmt.Sprint(fallback)
}

// imgRegistry 图片去重下载。
type imgRegistry struct {
	mu      sync.Mutex
	seen    map[string]*epub.Item
	c       *lnfun.Client
	referer string
}

func newImgRegistry(c *lnfun.Client, referer string) *imgRegistry {
	return &imgRegistry{seen: map[string]*epub.Item{}, c: c, referer: referer}
}

func (r *imgRegistry) fetch(parent context.Context, url string) (*epub.Item, error) {
	r.mu.Lock()
	if it, ok := r.seen[url]; ok {
		r.mu.Unlock()
		return it, nil
	}
	r.mu.Unlock()

	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	data, ctype, err := r.c.GetBinary(ctx, url, r.referer)
	if err != nil {
		return nil, err
	}
	w, h := epub.ImageSize(data)
	it := &epub.Item{MediaType: ctype, Data: data, Width: w, Height: h}
	r.mu.Lock()
	r.seen[url] = it
	r.mu.Unlock()
	return it, nil
}
