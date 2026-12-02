package reader

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"lnfdler/internal/lnfun"
	"lnfdler/internal/store"
)

// 真实旧书（9225「啧啧！同是庶民，不同命！」）：整本 3738 段塞在一章里，
// 书前有带页码的目录。要求切成 20+ 章、标题不带页码、无假「插图」章。
func TestOldBookSplitLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE=1")
	}
	store.SetDir(t.TempDir())
	f := NewFetcher(lnfun.New())
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	b, err := f.BuildStructure(ctx, "9225", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.LoadChapter(ctx, b, 0, 0); err != nil {
		t.Fatal(err)
	}
	src := len(b.Volumes[0].Chapters[0].Paras)
	if src < 1000 {
		t.Fatalf("样本段数异常: %d", src)
	}
	if n := ApplySplits(b); n != 1 {
		t.Fatalf("应触发 1 次切分，实际 %d", n)
	}
	chs := b.Volumes[0].Chapters
	if len(chs) < 20 {
		t.Fatalf("切分后仅 %d 章", len(chs))
	}
	seenHead := 0
	for _, ch := range chs {
		if strings.Contains(ch.Title, "……") {
			t.Errorf("标题残留页码: %q", ch.Title)
		}
		if ch.Title == "插图" {
			t.Errorf("出现假插图章")
		}
		if strings.HasPrefix(ch.Title, "第") {
			seenHead++
		}
	}
	if seenHead < 18 {
		t.Errorf("正文标题只有 %d 个", seenHead)
	}
	// 段落只搬移不丢：切分消耗掉的只有各章标题行本身
	total := 0
	for _, ch := range chs {
		total += len(ch.Paras)
	}
	lost := src - total
	if lost < 0 || lost > len(chs)+2 {
		t.Errorf("段数不守恒: %d → %d（丢 %d，章数 %d）", src, total, lost, len(chs))
	}
	t.Logf("%d 段 → %d 章 %d 段（标题行消耗 %d）", src, len(chs), total, lost)
	for i, ch := range chs {
		if i < 4 || i == 18 {
			n := 0
			for _, p := range ch.Paras {
				if p.Kind == "p" {
					n++
				}
			}
			t.Logf("  %2d %q (%d 段)", i+1, ch.Title, n)
		}
	}
}
