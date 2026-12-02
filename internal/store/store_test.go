package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fresh(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	SetDir(d)
	resetForTest()
	return d
}

func resetForTest() {
	libMu.Lock()
	lib = nil
	libOK = false
	libMu.Unlock()
	progMu.Lock()
	prog = nil
	progOK = false
	progMu.Unlock()
	histMu.Lock()
	hist = nil
	histOK = false
	histMu.Unlock()
	setMu.Lock()
	setVal = nil
	setMu.Unlock()
}

func TestDirAndSettings(t *testing.T) {
	d := fresh(t)
	if Dir() != d {
		t.Fatalf("Dir()=%q want %q", Dir(), d)
	}
	for _, sub := range []string{"covers", "cache", "epub"} {
		if fi, err := os.Stat(filepath.Join(d, sub)); err != nil || !fi.IsDir() {
			t.Errorf("缺子目录 %s", sub)
		}
	}
	s := GetSettings()
	if s.FontSize < 12 || s.LineHeight < 1.2 {
		t.Fatalf("默认值异常: %+v", s)
	}
	s.FontSize = 22
	s.ReaderTheme = "sepia"
	PutSettings(s)
	resetForTest()
	if got := GetSettings(); got.FontSize != 22 || got.ReaderTheme != "sepia" {
		t.Errorf("设置未持久化: %+v", got)
	}
}

func TestLibrary(t *testing.T) {
	fresh(t)
	n := MergeLibrary([]ShelfBook{
		{ID: "1", Title: "A"},
		{ID: "2", Title: "B"},
	}, "local", false)
	if n != 2 {
		t.Fatalf("新增 %d", n)
	}
	if !InLibrary("1") {
		t.Error("InLibrary 失败")
	}
	// 同 ID 更新不重复
	MergeLibrary([]ShelfBook{{ID: "1", Title: "A2"}}, "local", false)
	if len(Library()) != 2 {
		t.Errorf("重复加入: %d", len(Library()))
	}
	for _, b := range Library() {
		if b.ID == "1" && b.Title != "A2" {
			t.Errorf("更新失败: %+v", b)
		}
	}
	UpdateShelf("1", func(s *ShelfBook) { s.Downloaded = true; s.Progress = 0.5 })
	for _, b := range Library() {
		if b.ID == "1" && (!b.Downloaded || b.Progress != 0.5) {
			t.Errorf("UpdateShelf 失败: %+v", b)
		}
	}
	RemoveFromLibrary("1")
	if InLibrary("1") {
		t.Error("移除失败")
	}
}

func TestLibraryReplaceKeepsLocal(t *testing.T) {
	fresh(t)
	MergeLibrary([]ShelfBook{{ID: "1", Title: "A"}}, "local", false)
	MergeLibrary([]ShelfBook{{ID: "2", Title: "B"}}, "sync", false)
	// sync replace 不应清掉 local
	MergeLibrary([]ShelfBook{{ID: "3", Title: "C"}}, "sync", true)
	if !InLibrary("1") {
		t.Error("本地收藏被 sync 清掉")
	}
	if !InLibrary("3") {
		t.Error("sync 新数据没进去")
	}
}

func TestProgress(t *testing.T) {
	fresh(t)
	if _, ok := GetProgress("b1"); ok {
		t.Error("初始不应有进度")
	}
	SaveProgress(Progress{BookID: "b1", VolumeIdx: 1, ChapterIdx: 5, Done: 6, Total: 20})
	pg, ok := GetProgress("b1")
	if !ok || pg.ChapterIdx != 5 || pg.Total != 20 {
		t.Fatalf("进度错误: %+v", pg)
	}
	if pg.At.IsZero() {
		t.Error("时间未写入")
	}
}

func TestHistory(t *testing.T) {
	fresh(t)
	TouchHistory(HistoryEntry{ID: "a", Title: "A"})
	TouchHistory(HistoryEntry{ID: "b", Title: "B"})
	TouchHistory(HistoryEntry{ID: "a", Title: "A"})
	h := History()
	if len(h) != 2 {
		t.Fatalf("历史 %d 条", len(h))
	}
	if h[0].ID != "a" {
		t.Errorf("最新应在前: %+v", h[0])
	}
	ClearHistory()
	if len(History()) != 0 {
		t.Error("清空失败")
	}
}

func TestHistoryCap(t *testing.T) {
	fresh(t)
	for i := 0; i < 100; i++ {
		TouchHistory(HistoryEntry{ID: string(rune('a'+i%26)) + string(rune('0'+i%10)), Title: "x"})
	}
	if n := len(History()); n > 80 {
		t.Errorf("历史上限失效: %d", n)
	}
	_ = time.Now
}

func TestBookmarks(t *testing.T) {
	fresh(t)
	if n := len(Bookmarks()); n != 0 {
		t.Fatalf("初始 %d 条", n)
	}
	if !AddBookmark(Bookmark{BookID: "b1", ChapterID: "c1", ChTitle: "第一章"}) {
		t.Fatal("添加失败")
	}
	// 重复添加同章应被拒
	if AddBookmark(Bookmark{BookID: "b1", ChapterID: "c1"}) {
		t.Error("重复添加应被拒")
	}
	if !HasBookmark("b1", "c1") {
		t.Error("HasBookmark 失败")
	}
	AddBookmark(Bookmark{BookID: "b1", ChapterID: "c2"})
	if n := len(Bookmarks()); n != 2 {
		t.Errorf("书签 %d 条", n)
	}
	if !RemoveBookmark("b1", "c1") {
		t.Error("删除失败")
	}
	if HasBookmark("b1", "c1") {
		t.Error("删除后仍在")
	}
	ClearBookmarks()
	if len(Bookmarks()) != 0 {
		t.Error("ClearBookmarks 失败")
	}
}

func TestMarkDownloadedDoesNotFavorite(t *testing.T) {
	fresh(t)
	MarkDownloaded(ShelfBook{ID: "d1", Title: "仅下载书", Downloaded: true})
	if !InLibrary("d1") {
		t.Fatal("MarkDownloaded 应写入书库")
	}
	if IsFavorited("d1") {
		t.Error("仅下载的书不应被标记为已收藏")
	}
	MergeLibrary([]ShelfBook{{ID: "d1", Title: "仅下载书"}}, "sync", false)
	if !IsFavorited("d1") {
		t.Error("同步收藏后应标记为已收藏")
	}
	UnfavoriteFromLibrary("d1")
	if IsFavorited("d1") {
		t.Error("取消收藏后不应仍为已收藏")
	}
	if !InLibrary("d1") {
		t.Error("取消收藏后已缓存书籍仍应保留在书库")
	}
}
