package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lnfdler/internal/catalog"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

func settle(tt *ui.Tester) {
	for range 24 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
}

// TestNavigation 页面切换与返回。
func TestNavigation(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.route = RouteBrowse

	tt := ui.NewTester(app.view, 1200, 820)
	settle(tt)

	if app.route != RouteBrowse {
		t.Fatalf("初始路由 %v", app.route)
	}
	app.go_(RouteDetail, 1)
	settle(tt)
	app.go_(RouteReader, 1)
	settle(tt)
	app.back()
	settle(tt)
	if app.route != RouteDetail {
		t.Errorf("阅读页返回应回到详情，实际 %v", app.route)
	}
	app.back()
	settle(tt)
	if app.route != RouteBrowse {
		t.Errorf("详情返回应回到浏览，实际 %v", app.route)
	}
}

// TestChapterNav 阅读页翻章（含跨卷）。
func TestChapterNav(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.route = RouteReader
	app.readVol, app.readCh = 0, 0
	tt := ui.NewTester(app.view, 1200, 820)
	settle(tt)

	// 下一章
	app.readerNext()
	settle(tt)
	if app.readVol != 0 || app.readCh != 1 {
		t.Errorf("下一章 → %d/%d", app.readVol, app.readCh)
	}
	// 跨卷：跳到第 1 卷最后一章再下一章
	app.readVol = 0
	app.readCh = len(app.book.Volumes[0].Chapters) - 1
	app.readerNext()
	settle(tt)
	if app.readVol != 1 || app.readCh != 0 {
		t.Errorf("跨卷失败 → %d/%d", app.readVol, app.readCh)
	}
	// 回退跨卷
	app.readerPrev()
	settle(tt)
	if app.readVol != 0 {
		t.Errorf("回退跨卷失败 → %d/%d", app.readVol, app.readCh)
	}
}

// TestSortSelection 排序切换会写到 q.Sort。
func TestSortSelection(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	for _, s := range []catalog.Sort{
		catalog.SortScore, catalog.SortWords, catalog.SortUpdatedDesc,
		catalog.SortCreatedDesc, catalog.SortTitleAsc,
	} {
		app.q.Sort = s
		if app.q.Sort.DisplayName() == "" {
			t.Errorf("%v 没有显示名", s)
		}
	}
	if !catalog.SortUpdatedDesc.IsLocal() {
		t.Error("最近更新应是本地排序")
	}
	if catalog.SortScore.IsLocal() {
		t.Error("评分应是站点排序")
	}
}

// TestDetailExpand 目录展开状态。
func TestDetailExpand(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.route = RouteDetail
	tt := ui.NewTester(app.view, 1200, 820)
	settle(tt)

	v := app.book.Volumes[0]
	app.openVols[v.ID] = true
	settle(tt)
	if !app.openVols[v.ID] {
		t.Error("展开失败")
	}
	app.openVols[v.ID] = false
	settle(tt)
	if app.openVols[v.ID] {
		t.Error("收起失败")
	}
}

// TestReaderProgress 阅读进度持久化。
func TestReaderProgress(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.readVol, app.readCh = 1, 3
	app.saveProgress()

	pg, ok := store.GetProgress(app.book.ID)
	if !ok {
		t.Fatal("进度未保存")
	}
	if pg.VolumeIdx != 1 || pg.ChapterIdx != 3 {
		t.Errorf("进度错误: %+v", pg)
	}
}

// TestLibraryToggle 收藏开关。
func TestLibraryToggle(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()

	if store.InLibrary(app.book.ID) {
		t.Fatal("初始不应在书库")
	}
	app.toggleLibrary(app.book, false)
	if !store.InLibrary(app.book.ID) {
		t.Error("收藏失败")
	}
	app.toggleLibrary(app.book, true)
	if store.InLibrary(app.book.ID) {
		t.Error("取消收藏失败")
	}
}

// TestJobStages 任务阶段文案。
func TestJobStages(t *testing.T) {
	cases := map[string]string{
		"structure": "获取目录",
		"content":   "下载正文",
		"build":     "生成 EPUB",
		"write":     "写入文件",
	}
	for stage, want := range cases {
		j := &Job{Stage: stage, Done: 1, Total: 2}
		if got := stageLabel(j); !contains(got, want) {
			t.Errorf("stage %q → %q，期望含 %q", stage, got, want)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

var _ = reader.Book{}

// TestBookmarkToggle 书签加/删。
func TestBookmarkToggle(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.readVol, app.readCh = 0, 2
	ch := app.book.Volumes[0].Chapters[2]

	if store.HasBookmark(app.book.ID, ch.ID) {
		t.Fatal("初始不应有书签")
	}
	app.toggleBookmark()
	if !store.HasBookmark(app.book.ID, ch.ID) {
		t.Fatal("加书签失败")
	}
	bms := store.Bookmarks()
	if len(bms) != 1 || bms[0].ChTitle != ch.Title {
		t.Errorf("书签内容错误: %+v", bms)
	}
	app.toggleBookmark()
	if store.HasBookmark(app.book.ID, ch.ID) {
		t.Error("取消书签失败")
	}
}

// TestGotoChapter 跳章。
func TestGotoChapter(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.route = RouteBrowse

	app.gotoChapter(1, 3)
	if app.route != RouteReader {
		t.Errorf("未进入阅读页: %v", app.route)
	}
	if app.readVol != 1 || app.readCh != 3 {
		t.Errorf("跳章位置错误: %d/%d", app.readVol, app.readCh)
	}
	// 越界不该崩
	app.gotoChapter(99, 0)
	app.gotoChapter(0, 999)
}

// TestJobPersistRoundTrip 任务落盘后能读回。
func TestJobPersistRoundTrip(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.jobs = []*Job{{
		ID: "j1", BookID: "b1", Title: "书", Mode: "full",
		Stage: "content", Done: 5, Total: 10, State: "done",
	}}
	app.persistJobs()
	if got := store.Jobs(); len(got) != 1 || got[0].BookID != "b1" {
		t.Fatalf("落盘失败: %+v", got)
	}
	app.jobs = nil
	app.loadJobs()
	if len(app.jobs) != 1 || app.jobs[0].Title != "书" {
		t.Errorf("恢复失败: %+v", app.jobs)
	}
}

// TestEmptyBookReaderNoPanic 空章节书籍进入阅读页不应崩溃。
func TestEmptyBookReaderNoPanic(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = &reader.Book{
		ID:      "empty",
		Title:   "空目录书",
		Volumes: []reader.Volume{{ID: "v1", Title: "第1卷"}},
	}
	app.route = RouteReader
	tt := ui.NewTester(app.view, 1200, 820)
	settle(tt)
}

// TestDetailBackToSource 从书库进详情，返回应回到书库而非浏览。
func TestDetailBackToSource(t *testing.T) {
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.book = sampleBook()
	app.route = RouteLibrary
	app.go_(RouteDetail, 1)
	app.back()
	if app.route != RouteLibrary {
		t.Errorf("从书库进入详情后返回=%v，期望 RouteLibrary", app.route)
	}
}
