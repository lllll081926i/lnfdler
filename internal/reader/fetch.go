package reader

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"lnfdler/internal/catalog"
	"lnfdler/internal/lnfun"
)

// Fetcher 从站点抓取书籍结构。
type Fetcher struct {
	C *lnfun.Client
}

// NewFetcher 创建抓取器。
func NewFetcher(c *lnfun.Client) *Fetcher { return &Fetcher{C: c} }

// BuildStructure 拉取元数据 + 全部卷 + 每卷章节（不含正文）。
//
// onProgress 的 done/total 是「卷」的进度。
func (f *Fetcher) BuildStructure(ctx context.Context, bookID string, onProgress func(done, total int)) (*Book, error) {
	vols, err := f.C.Volumes(ctx, bookID)
	if err != nil {
		return nil, fmt.Errorf("获取卷失败: %w", err)
	}
	b := &Book{
		ID:      bookID,
		URL:     fmt.Sprintf("%s/book/%s", lnfun.Host, bookID),
		Volumes: make([]Volume, len(vols)),
	}
	for i, v := range vols {
		b.Volumes[i] = Volume{ID: v.ID, Title: v.Title, Order: i + 1}
	}

	// 章列表并发拉取（站点 pageSize 50，通常一卷一次就够）
	workers := 4
	if len(vols) < workers {
		workers = len(vols)
	}
	if workers < 1 {
		workers = 1
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	var firstErr error
	for i, v := range vols {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, vid string) {
			defer wg.Done()
			defer func() { <-sem }()
			chs, err := f.C.Chapters(ctx, vid)
			mu.Lock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			if err == nil {
				list := make([]Chapter, len(chs))
				for k, ch := range chs {
					list[k] = Chapter{
						ID: ch.ID, Title: ch.Title, No: ch.No,
						Words: ch.Words, Illust: ch.IsIllust, Locked: ch.Locked,
					}
				}
				b.Volumes[i].Chapters = list
			}
			done++
			d := done
			mu.Unlock()
			if onProgress != nil {
				onProgress(d, len(vols))
			}
		}(i, v.ID)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	// 元数据走 get-book-detail（比搜索列表更全）
	if meta, err := f.C.BookDetail(ctx, bookID); err == nil {
		applyMeta(b, meta)
	}
	return b, nil
}

func applyMeta(b *Book, m *lnfun.BookMeta) {
	if m.Title != "" {
		b.Title = m.Title
	}
	if m.Author != "" {
		b.Author = m.Author
	}
	b.Illustrator = m.Illustrator
	b.Translator = m.Translator
	if m.Cover != "" {
		b.Cover = m.Cover
	}
	if m.Summary != "" {
		if cleaned := catalog.CleanSummary(m.Summary); cleaned != "" {
			b.Summary = cleaned
		}
	}
	if m.Status != "" {
		b.Status = m.Status
	}
	if m.Words > 0 {
		b.Words = m.Words
	}
	b.Score = m.Score
	b.CreatedAt = m.CreatedAt
	b.UpdatedAt = m.UpdatedAt
	if len(m.Tags) > 0 {
		b.Tags = cleanTagList(m.Tags, b.Title)
	}
}

// LoadChapter 拉取并填充某一章的正文。
func (f *Fetcher) LoadChapter(ctx context.Context, b *Book, volIdx, chIdx int) error {
	if volIdx < 0 || volIdx >= len(b.Volumes) {
		return fmt.Errorf("卷索引越界")
	}
	v := &b.Volumes[volIdx]
	if chIdx < 0 || chIdx >= len(v.Chapters) {
		return fmt.Errorf("章索引越界")
	}
	ch := &v.Chapters[chIdx]
	if ch.Loaded {
		return nil
	}
	body, err := f.C.ChapterDetail(ctx, ch.ID)
	if err != nil {
		return err
	}
	if body.Title != "" {
		ch.Title = body.Title
	}
	paras := TrimLeadingTitle(convertParas(body), ch.Title)
	if body.Locked && len(paras) == 0 && strings.TrimSpace(body.Plain) == "" && strings.TrimSpace(body.HTML) == "" {
		ch.Locked = true
		return fmt.Errorf("章节需要站点权限或暂未开放")
	}
	ch.Locked = false
	ch.Paras = paras
	ch.Loaded = true
	return nil
}

// LoadAll 拉取全书正文（并发受限），用于导出或离线阅读。
func (f *Fetcher) LoadAll(ctx context.Context, b *Book, workers int, onProgress func(done, total int)) error {
	return f.LoadVolumes(ctx, b, nil, workers, onProgress)
}

// LoadVolumes 仅拉取指定卷索引的正文（volIndices 为空时拉取全书）。
func (f *Fetcher) LoadVolumes(ctx context.Context, b *Book, volIndices []int, workers int, onProgress func(done, total int)) error {
	if workers < 1 {
		workers = 4
	}
	var allowed map[int]bool
	if len(volIndices) > 0 {
		allowed = make(map[int]bool, len(volIndices))
		for _, vi := range volIndices {
			allowed[vi] = true
		}
	}
	type job struct{ v, c int }
	var jobs []job
	for vi := range b.Volumes {
		if allowed != nil && !allowed[vi] {
			continue
		}
		for ci := range b.Volumes[vi].Chapters {
			ch := &b.Volumes[vi].Chapters[ci]
			if !ch.Loaded && !ch.Locked {
				jobs = append(jobs, job{vi, ci})
			}
		}
	}
	total := len(jobs)
	if total == 0 {
		return nil
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	var firstErr error
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			err := f.LoadChapter(ctx, b, j.v, j.c)
			mu.Lock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			done++
			d := done
			mu.Unlock()
			if onProgress != nil {
				onProgress(d, total)
			}
		}(j)
	}
	wg.Wait()
	return firstErr
}

var (
	reImgTag = regexp.MustCompile(`<img[^>]*src="([^"]+)"[^>]*>`)
	reImgW   = regexp.MustCompile(`img-width="(\d+)"`)
	reImgH   = regexp.MustCompile(`img-height="(\d+)"`)
	reResRef = regexp.MustCompile(`^\[res\]\d+,\d+\[/res\]$`)
	reInline = regexp.MustCompile(`<(ruby|rt|rp|sup|sub|em|strong|i|b|span)\b`)
)

// convertParas 把结构化段落转成正文块。
//
// 重点是**保留 `[res]0,336474[/res]` 对应的真实图片**：
// 站点 SSR 的 body_html 里已经把 [res] 解析成 <img>，但 paragraphs 里仍是占位符。
// 因此这里以 paragraphs 的顺序为准，遇到 image 块时按顺序从 body_html 的
// <img> 队列里取一张（两者顺序一致，见实测）。
// ConvertChapterBody 把站点章节响应结构转换为本地段落列表。
func ConvertChapterBody(body *lnfun.ChapterBody) []Para {
	return convertParas(body)
}

func convertParas(body *lnfun.ChapterBody) []Para {
	imgs := extractImages(body.HTML)
	imgIdx := 0
	var out []Para
	for _, p := range body.Paragraphs {
		if p.Kind == "img" {
			if imgIdx < len(imgs) {
				pic := imgs[imgIdx]
				imgIdx++
				out = append(out, Para{Kind: "img", Img: &pic})
			}
			continue
		}
		t := strings.TrimSpace(p.Text)
		if t == "" {
			continue
		}
		out = append(out, Para{Kind: "p", Text: cleanText(t)})
	}
	// paragraphs 里没给图但 body_html 有图：追加到末尾，避免丢图
	for ; imgIdx < len(imgs); imgIdx++ {
		pic := imgs[imgIdx]
		out = append(out, Para{Kind: "img", Img: &pic})
	}
	return out
}

func extractImages(htmlSrc string) []Pic {
	var out []Pic
	for _, m := range reImgTag.FindAllStringSubmatch(htmlSrc, -1) {
		p := Pic{URL: html.UnescapeString(m[1])}
		tag := m[0]
		if wm := reImgW.FindStringSubmatch(tag); wm != nil {
			fmt.Sscanf(wm[1], "%d", &p.Width)
		}
		if hm := reImgH.FindStringSubmatch(tag); hm != nil {
			fmt.Sscanf(hm[1], "%d", &p.Height)
		}
		out = append(out, p)
	}
	return out
}

// cleanText 去掉首行缩进（全角空格），保留其它空白。
func cleanText(s string) string {
	s = strings.TrimPrefix(s, "\u3000\u3000")
	s = strings.TrimPrefix(s, "\u3000")
	return strings.TrimRight(s, " \t")
}

// LoadChapterByID 按全局章 id 定位并加载。
func (f *Fetcher) LoadChapterByID(ctx context.Context, b *Book, chapterID string) (int, int, error) {
	for vi := range b.Volumes {
		for ci := range b.Volumes[vi].Chapters {
			if b.Volumes[vi].Chapters[ci].ID == chapterID {
				return vi, ci, f.LoadChapter(ctx, b, vi, ci)
			}
		}
	}
	return 0, 0, fmt.Errorf("找不到章节 %s", chapterID)
}

// warm 预热一个上下文超时（辅助）。
var _ = time.Second

// cleanTagList 去掉标签里的噪音：站点偶尔把当前 URL 塞进 tags 字段。
func cleanTagList(in []string, bookTitle string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		// 形如 "/search?keyword=..." 或完整 URL 的脏数据
		if strings.HasPrefix(t, "/") || strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") {
			continue
		}
		// 与书名完全相同（或含在书名里且长度接近）的「标签」是站点脏数据
		if t == bookTitle {
			continue
		}
		if len([]rune(t)) > 6 && strings.Contains(bookTitle, t) {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// TrimLeadingTitle 若正文**第一块**就是与章节标题重复的段落，去掉它。
//
// 兼容装饰符号差异（如标题为「4败目 当你窥视…」而首段写作「~4败目~ 当你窥视…」或带【】/—/全角标点）；
// 只在第一块是段落时判断：若开篇是插图，后面那段就不可能是章标题，不能误删。
func TrimLeadingTitle(paras []Para, title string) []Para {
	canon := func(s string) string {
		var b strings.Builder
		b.Grow(len(s))
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				b.WriteRune(unicode.ToLower(r))
			}
		}
		return b.String()
	}
	t := canon(title)
	if t == "" || len(paras) == 0 {
		return paras
	}
	first := paras[0]
	if first.Kind != "p" {
		return paras
	}
	if canon(first.Text) != t {
		return paras
	}
	return paras[1:]
}
