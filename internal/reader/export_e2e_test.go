package reader

import (
	"context"
	"os"
	"testing"
	"time"

	"lnfdler/internal/lnfun"
	"lnfdler/internal/store"
)

// TestExportEndToEnd 真实抓一本书、导出、检查结构（不校验 EPUB 规范，那是外部工具的事）。
func TestExportEndToEnd(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE=1")
	}
	store.SetDir(t.TempDir())
	c := lnfun.New()
	f := NewFetcher(c)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	b, err := f.BuildStructure(ctx, "1010", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title == "" || len(b.Volumes) == 0 {
		t.Fatalf("结构为空: %+v", b)
	}
	// 只下第一卷，够验证链路
	if err := f.LoadAll(ctx, b, 3, nil); err != nil {
		t.Logf("部分下载失败（可继续）: %v", err)
	}
	ex := NewExporter(c)
	res, err := ex.Export(ctx, b, ExportOptions{VolumeIdx: 1, Compress: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := res[0]
	if r.Stats.Chapters == 0 {
		t.Fatal("0 章")
	}
	if r.Stats.Images == 0 {
		t.Error("0 图（插图章没抓到？）")
	}
	out := t.TempDir() + "/" + r.FileName + ".epub"
	if err := os.WriteFile(out, r.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s：%d 章 %d 图 %.2f MB → %s", r.FileName, r.Stats.Chapters,
		r.Stats.Images, float64(r.Stats.Bytes)/1024/1024, out)
}
