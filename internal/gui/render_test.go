package gui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lnfdler/internal/catalog"
	"lnfdler/internal/lnfun"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// shot 渲染当前页面截图。
func shot(t *testing.T, app *App, tt **ui.Tester, name string) {
	t.Helper()
	if *tt == nil {
		*tt = ui.NewTester(app.view, 1440, 900)
	}
	for range 30 {
		(*tt).Advance(40 * time.Millisecond)
		(*tt).Frame()
	}
	dir := os.Getenv("GUI_SHOT_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.Create(filepath.Join(dir, "p_"+name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, (*tt).Image()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderPages(t *testing.T) {
	if os.Getenv("GUI_SHOT") == "" {
		t.Skip("set GUI_SHOT=1")
	}
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	var tt *ui.Tester

	app.results = sampleBooks(18)
	app.total = 10633
	app.page = 1
	app.hasNext = true
	app.searched = true
	app.tags = sampleTags()
	app.route = RouteBrowse
	shot(t, app, &tt, "browse")

	app.discPromo = sampleBooks(3)
	app.discItems[0] = sampleBooks(12)
	for i := range app.discItems[0] {
		app.discItems[0][i].RankPosition = i + 1
	}
	app.discLoaded[0] = true
	app.route = RouteDiscover
	shot(t, app, &tt, "discover")

	app.book = sampleBook()
	app.openVols[app.book.Volumes[0].ID] = true
	app.route = RouteDetail
	shot(t, app, &tt, "detail")

	app.route = RouteReader
	app.readVol, app.readCh = 0, 0
	shot(t, app, &tt, "reader")

	app.jobs = sampleJobs()
	app.route = RouteDownloads
	shot(t, app, &tt, "downloads")

	store.MergeLibrary([]store.ShelfBook{
		{ID: "1010", Title: "帅气美少女抢走了我的女朋友", Author: "福田周人", From: "local", Downloaded: true, Progress: 0.42, Status: "连载中"},
		{ID: "2363", Title: "关于我被绑架到大小姐学校当庶民样本这件事", Author: "七月隆文", From: "local"},
	}, "local", false)
	store.TouchHistory(store.HistoryEntry{ID: "1010", Title: "帅气美少女抢走了我的女朋友", Author: "福田周人"})
	app.route = RouteLibrary
	app.shelfTab = 0
	shot(t, app, &tt, "library")

	// 账号页（假数据）
	app.me = &accountView{UID: 1, Nickname: "lllll08", Level: 1, LevelName: "平民", Sign: "TA什么都没留下"}
	app.shelfRemote = []store.ShelfBook{
		{ID: "1", Title: "书一", Author: "作者", Status: "连载中", Words: 210000},
	}
	app.histRemote = []store.ShelfBook{{ID: "2", Title: "书二", Author: "作者", Status: "已完结"}}
	app.unread = unreadView{All: 6, DM: 6, System: 12}
	app.route = RouteAccount
	app.accTab = 0
	shot(t, app, &tt, "account-shelf")
	app.accTab = 2
	app.msgs = []lnfun.Message{
		{ID: "1", Title: "轻厉活动", Content: "《这本轻小说真厉害！2027》发帖活动现已开启…", At: "2026-11-25 20:55:07", Unread: true},
		{ID: "2", Title: "关于发布", Content: "请注意，现在起将不再禁止AI翻译的发布…", At: "2026-11-14 23:53:56"},
	}
	shot(t, app, &tt, "account-msg")

	app.route = RouteSettings
	shot(t, app, &tt, "settings")

	app.helpOpen = true
	app.route = RouteBrowse
	shot(t, app, &tt, "help")
	app.helpOpen = false

	app.loginOpen = true
	shot(t, app, &tt, "login")
}

func sampleBooks(n int) []catalog.Book {
	titles := []string{
		"和班上第二可愛的女孩子成為了朋友", "败犬女主太多了！", "[灯台]被卷入了勇者召唤事件却发现异世界很和平",
		"高岭之花与放学", "恋人·交换", "乙女游戏世界对路人角色很不友好",
		"Re:从零开始的异世界生活", "魔法科高校的劣等生", "緋彈的亞莉亞",
	}
	authors := []string{"mhmakelvin", "雨森たきび", "灯台", "罰印ペケ", "冷涼富貴"}
	out := make([]catalog.Book, n)
	for i := range out {
		out[i] = catalog.Book{
			ID: fmt.Sprint(1000 + i), Title: titles[i%len(titles)],
			Author:    authors[i%len(authors)],
			Status:    []string{"连载中", "已完结"}[i%2],
			Words:     150000 + i*43000,
			Chapters:  60 + i*4,
			Tags:      []string{"校园", "恋爱"},
			UpdatedAt: "2026-11-2" + fmt.Sprint(i%9) + " 12:00:00",
		}
	}
	return out
}

func sampleTags() []catalog.Tag {
	names := []string{"loli", "义妹", "公主", "冒险", "前女友", "勇者", "反派千金",
		"召唤", "同居", "后宫", "后宫展开", "圣女", "地下城", "复仇", "奇幻", "女装",
		"妹妹", "学园", "学姐", "异世界", "怪谈"}
	var out []catalog.Tag
	for _, n := range names {
		out = append(out, catalog.Tag{Name: n, Group: "hot"})
	}
	return out
}

func sampleBook() *reader.Book {
	b := &reader.Book{
		ID: "907", Title: "和班上第二可愛的女孩子成為了朋友",
		Author: "mhmakelvin", Status: "连载中", Words: 306187, Score: 1.0,
		Summary:   "和班上第二可爱的女孩子成为了朋友 第九章开始",
		Tags:      []string{"校园", "WEB", "恋爱"},
		UpdatedAt: "2026-07-20 15:56:00",
	}
	for vi := 0; vi < 2; vi++ {
		v := reader.Volume{ID: fmt.Sprintf("v%d", vi+1), Title: fmt.Sprintf("第%d卷", vi+1), Order: vi + 1}
		for i := 0; i < 12; i++ {
			ch := reader.Chapter{
				ID: fmt.Sprintf("c%d-%d", vi, i), No: i + 1,
				Title:  fmt.Sprintf("第%d話 示例章节标题", i+9),
				Loaded: true,
				Paras: []reader.Para{
					{Kind: "p", Text: "这是第一段正文，用来演示阅读页排版。"},
					{Kind: "p", Text: "第二段继续。轻小说正文每段首行缩进两字，行距偏大。"},
					{Kind: "p", Text: "“对话用引号包起来。”她说。"},
				},
			}
			v.Chapters = append(v.Chapters, ch)
		}
		b.Volumes = append(b.Volumes, v)
	}
	return b
}

func sampleJobs() []*Job {
	now := time.Now()
	return []*Job{
		{ID: "j1", Title: "帅气美少女… 第1卷", Stage: "content", Done: 7, Total: 12, State: "running", Started: now},
		{ID: "j2", Title: "败犬女主太多了！", Stage: "build", Done: 20, Total: 40, State: "running", Started: now},
		{ID: "j3", Title: "关于我被绑架到大小姐学校", Stage: "done", State: "done", Path: "/tmp/x/书.epub", Started: now},
		{ID: "j4", Title: "魔法科高校的劣等生", Stage: "content", Done: 3, Total: 90, State: "failed", Err: "拉取正文失败：HTTP 429", Started: now},
	}
}
