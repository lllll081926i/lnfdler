// lnfdler：轻之国度命令行客户端。
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"lnfdler/internal/catalog"
	"lnfdler/internal/lnfun"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	// 子命令 --help：打印该命令用法
	for _, a := range os.Args[2:] {
		if a == "-h" || a == "--help" {
			cmdUsage(os.Args[1])
			return
		}
	}
	var err error
	switch os.Args[1] {
	case "search", "s":
		err = runSearch(os.Args[2:])
	case "tags":
		err = runTags()
	case "info":
		err = runInfo(os.Args[2:])
	case "read":
		err = runRead(os.Args[2:])
	case "export", "dl":
		err = runExport(os.Args[2:])
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "未知命令 %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`lnfdler — 轻之国度命令行

  lnfdler search  [关键词]            搜索（无关键词 = 浏览全站）
      --work lightnovel|original|fanfic|epub
      --tag  恋爱                      标签筛选
      --status all|serializing|completed
      --sort  relevance|score|words|updated|created|created_asc|chapters|title
      --page N --size N
  lnfdler tags                       列出全部标签
  lnfdler info    <bookId>           查看目录（卷/章）
  lnfdler read    <bookId> [章号]     在终端读一章
  lnfdler export  <bookId> [卷…]      导出 EPUB（默认全书）
      -o <dir>       输出目录
      --volume-split 按卷拆成多个文件
      --skip-images  跳过插图
`)
}

// cmdUsage 子命令用法。
func cmdUsage(cmd string) {
	switch cmd {
	case "search", "s":
		fmt.Print(`lnfdler search [关键词]

  不填关键词 = 按频道浏览全站。

  --work   lightnovel | original | fanfic | epub   作品类型
  --tag    恋爱                                     标签（见 lnfdler tags）
  --status all | serializing | completed            状态
  --sort   relevance | score | words                站点排序（全量）
           updated | created | created_asc          本地排序（本页内）
           chapters | title
  --page N                                          页码
  --size N                                          每页条数（≤50）
`)
	case "tags":
		fmt.Print("lnfdler tags\n\n列出全部可用标签（按 热门/主题/角色/情节 分组）。\n")
	case "info":
		fmt.Print("lnfdler info <bookId>\n\n显示卷与章目录。\n")
	case "read":
		fmt.Print("lnfdler read <bookId> [章号]\n\n在终端读一章（默认第 1 章）。\n")
	case "export", "dl":
		fmt.Print(`lnfdler export <bookId> [卷…]

  -o <dir>         输出目录
  --volume-split   按卷拆成多个 EPUB
  --skip-images    跳过插图
`)
	default:
		usage()
	}
}

func client() *lnfun.Client { return lnfun.New() }

func ctxT(d time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		<-ch
		cancel()
	}()
	return ctx, cancel
}

func parseFlags(args []string) (map[string]string, []string) {
	kv := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") {
			name := strings.TrimPrefix(a, "--")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				kv[name[:eq]] = name[eq+1:]
				continue
			}
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				kv[name] = args[i+1]
				i++
				continue
			}
			kv[name] = "true"
			continue
		}
		if a == "-o" && i+1 < len(args) {
			kv["o"] = args[i+1]
			i++
			continue
		}
		pos = append(pos, a)
	}
	return kv, pos
}

func sortFromName(s string) catalog.Sort {
	switch s {
	case "score":
		return catalog.SortScore
	case "words":
		return catalog.SortWords
	case "updated":
		return catalog.SortUpdatedDesc
	case "created":
		return catalog.SortCreatedDesc
	case "created_asc":
		return catalog.SortCreatedAsc
	case "chapters":
		return catalog.SortChaptersDesc
	case "title":
		return catalog.SortTitleAsc
	}
	return catalog.SortRelevance
}

func runSearch(args []string) error {
	kv, pos := parseFlags(args)
	q := catalog.DefaultQuery()
	q.Keyword = strings.Join(pos, " ")
	if w := kv["work"]; w != "" {
		q.Work = catalog.WorkType(w)
	}
	q.Tag = kv["tag"]
	if s := kv["status"]; s != "" {
		q.Status = catalog.Status(s)
	}
	if s := kv["sort"]; s != "" {
		q.Sort = sortFromName(s)
	}
	fmt.Sscanf(kv["page"], "%d", &q.Page)
	fmt.Sscanf(kv["size"], "%d", &q.PageSize)
	if q.PageSize == 0 {
		q.PageSize = 30
	}

	ctx, cancel := ctxT(60 * time.Second)
	defer cancel()
	s := catalog.New(client())
	r, err := s.Search(ctx, q)
	if err != nil {
		return err
	}
	fmt.Printf("共 %d 部 · 第 %d 页", r.Total, r.Page)
	if r.LocalSorted {
		fmt.Print("（本页内排序）")
	}
	fmt.Println()
	fmt.Printf("%-8s %-40s %-14s %-8s %-7s %-6s %s\n", "ID", "标题", "作者", "状态", "字数", "章节", "更新")
	for _, b := range r.Items {
		fmt.Printf("%-8s %-40s %-14s %-8s %-7s %-6d %s\n",
			b.ID, trunc(b.Title, 38), trunc(b.Author, 12), b.Status,
			fmt.Sprintf("%.0f万", float64(b.Words)/10000), b.Chapters, short(b.UpdatedAt))
	}
	return nil
}

func runTags() error {
	ctx, cancel := ctxT(40 * time.Second)
	defer cancel()
	s := catalog.New(client())
	q := catalog.DefaultQuery()
	q.PageSize = 1
	r, err := s.Search(ctx, q)
	if err != nil {
		return err
	}
	groups := map[string][]string{}
	for _, t := range r.Tags {
		groups[t.Group] = append(groups[t.Group], t.Name)
	}
	for _, g := range []string{"hot", "theme", "role", "plot"} {
		if ts, ok := groups[g]; ok {
			fmt.Printf("%-8s %s\n", g, strings.Join(ts, " "))
		}
	}
	return nil
}

func runInfo(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: info <bookId>")
	}
	ctx, cancel := ctxT(120 * time.Second)
	defer cancel()
	c := client()
	b, err := reader.NewFetcher(c).BuildStructure(ctx, args[0], func(done, total int) {
		fmt.Fprintf(os.Stderr, "\r获取目录 %d/%d 卷", done, total)
	})
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	fmt.Printf("%s\n作者: %s  状态: %s  字数: %.0f 万\n标签: %s\n\n",
		b.Title, b.Author, b.Status, float64(b.Words)/10000, strings.Join(b.Tags, " "))
	idx := 1
	for _, v := range b.Volumes {
		fmt.Printf("── %s（%d 章）\n", v.Title, len(v.Chapters))
		for _, ch := range v.Chapters {
			mark := " "
			if ch.Illust {
				mark = "图"
			}
			fmt.Printf("  %4d %s %s\n", idx, mark, ch.Title)
			idx++
		}
	}
	return nil
}

func runRead(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: read <bookId> [章号]")
	}
	n := 1
	if len(args) > 1 {
		fmt.Sscanf(args[1], "%d", &n)
	}
	ctx, cancel := ctxT(180 * time.Second)
	defer cancel()
	c := client()
	f := reader.NewFetcher(c)
	b, err := f.BuildStructure(ctx, args[0], nil)
	if err != nil {
		return err
	}
	flat := b.Flat()
	if n < 1 || n > len(flat) {
		return fmt.Errorf("章号超出范围（1..%d）", len(flat))
	}
	fe := flat[n-1]
	if err := f.LoadChapter(ctx, b, fe.Vol, fe.Ch); err != nil {
		return err
	}
	reader.ApplySplits(b)
	ch := b.Volumes[fe.Vol].Chapters[fe.Ch]
	fmt.Printf("\n【%s】\n%s\n\n", fe.VolTitle, ch.Title)
	for _, p := range ch.Paras {
		switch p.Kind {
		case "img":
			if p.Img != nil {
				fmt.Printf("[插图] %s\n\n", p.Img.URL)
			}
		default:
			fmt.Printf("　　%s\n", p.Text)
		}
	}
	fmt.Printf("\n—— 第 %d / %d 章 ——\n", n, len(flat))
	return nil
}

func runExport(args []string) error {
	kv, pos := parseFlags(args)
	if len(pos) < 1 {
		return fmt.Errorf("用法: export <bookId> [卷…]")
	}
	bookID := pos[0]
	var vols []int
	for _, s := range pos[1:] {
		var n int
		if _, e := fmt.Sscanf(s, "%d", &n); e == nil && n > 0 {
			vols = append(vols, n)
		}
	}
	dir := kv["o"]
	if dir == "" {
		dir = store.GetSettings().DownloadDir
	}
	skip := kv["skip-images"] == "true"
	split := kv["volume-split"] == "true"

	ctx, cancel := ctxT(40 * time.Minute)
	defer cancel()
	c := client()
	f := reader.NewFetcher(c)
	b, err := f.BuildStructure(ctx, bookID, func(done, total int) {
		fmt.Fprintf(os.Stderr, "\r获取目录 %d/%d 卷", done, total)
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "\r%s  %d 卷 %d 章\n", b.Title, len(b.Volumes), b.ChapterCount())

	set := store.GetSettings()
	if err := f.LoadAll(ctx, b, set.Concurrency, func(done, total int) {
		fmt.Fprintf(os.Stderr, "\r下载正文 %d/%d 章", done, total)
	}); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr)
	ex := reader.NewExporter(c)
	list := vols
	if len(list) == 0 && !split {
		list = []int{0}
	}
	if split {
		list = nil
		for i := 1; i <= len(b.Volumes); i++ {
			list = append(list, i)
		}
	}
	var out []reader.Result
	for _, vi := range list {
		res, err := ex.Export(ctx, b, reader.ExportOptions{
			VolumeIdx: vi, SkipImages: skip, Compress: true,
		}, nil)
		if err != nil {
			return err
		}
		out = append(out, res...)
	}
	_ = os.MkdirAll(dir, 0o755)
	for _, r := range out {
		path := filepath.Join(dir, r.FileName+".epub")
		if err := os.WriteFile(path, r.Data, 0o644); err != nil {
			return err
		}
		fmt.Printf("✔ %s  (%d 章 %d 图 %.2f MB)\n", path, r.Stats.Chapters, r.Stats.Images,
			float64(r.Stats.Bytes)/1024/1024)
	}
	return nil
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func short(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}
