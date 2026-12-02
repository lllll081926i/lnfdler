package catalog

import (
	"testing"
)

func TestSortLocal(t *testing.T) {
	items := []Book{
		{ID: "a", Title: "B书", UpdatedAt: "2026-01-01", CreatedAt: "2020-01-01", Chapters: 10},
		{ID: "b", Title: "A书", UpdatedAt: "2026-03-01", CreatedAt: "2022-01-01", Chapters: 30},
		{ID: "c", Title: "C书", UpdatedAt: "2026-02-01", CreatedAt: "2021-01-01", Chapters: 20},
	}
	cases := []struct {
		sort Sort
		want []string
	}{
		{SortUpdatedDesc, []string{"b", "c", "a"}},
		{SortCreatedDesc, []string{"b", "c", "a"}},
		{SortCreatedAsc, []string{"a", "c", "b"}},
		{SortTitleAsc, []string{"b", "a", "c"}},
		{SortChaptersDesc, []string{"b", "c", "a"}},
	}
	for _, c := range cases {
		cp := make([]Book, len(items))
		copy(cp, items)
		sortLocal(cp, c.sort)
		for i := range c.want {
			if cp[i].ID != c.want[i] {
				t.Errorf("%v 排序 %v，期望 %v", c.sort, ids(cp), c.want)
				break
			}
		}
	}
}

func ids(bs []Book) []string {
	var out []string
	for _, b := range bs {
		out = append(out, b.ID)
	}
	return out
}

func TestSortIsLocal(t *testing.T) {
	for _, s := range []Sort{SortUpdatedDesc, SortCreatedDesc, SortCreatedAsc, SortTitleAsc, SortChaptersDesc} {
		if !s.IsLocal() {
			t.Errorf("%v 应为本地排序", s)
		}
		if s.DisplayName() == "" {
			t.Errorf("%v 缺显示名", s)
		}
	}
	for _, s := range []Sort{SortRelevance, SortScore, SortWords} {
		if s.IsLocal() {
			t.Errorf("%v 不应为本地排序", s)
		}
	}
}

func TestCleanSummary(t *testing.T) {
	in := "[input_pos]17391362,4,879557,1[/input_pos] [i=s] 本帖最后由 someone 于 2016-11-6 16:00 编辑 [/i] 简介正文。"
	got := cleanSummary(in)
	if got == "" {
		t.Fatal("清洗后为空")
	}
	for _, bad := range []string{"input_pos", "本帖最后由", "17391362"} {
		if contains(got, bad) {
			t.Errorf("残留 %q: %s", bad, got)
		}
	}
	if !contains(got, "简介正文") {
		t.Errorf("正文被删: %s", got)
	}
}

func TestCleanTags(t *testing.T) {
	got := cleanTags([]string{"恋爱", " 恋爱 ", "", "校园"})
	if len(got) != 2 {
		t.Errorf("去重失败: %v", got)
	}
}

func TestQueryDefaults(t *testing.T) {
	q := DefaultQuery()
	if q.Work != WorkLightNovel || q.Page != 1 || q.PageSize != 30 {
		t.Errorf("默认值异常: %+v", q)
	}
	if q.Sort != SortRelevance {
		t.Errorf("默认排序 %v", q.Sort)
	}
	if WorkLightNovel.DisplayName() != "轻小说" {
		t.Error("频道名")
	}
	if StatusCompleted.DisplayName() != "已完结" {
		t.Error("状态名")
	}
	if ReadUnread50.DisplayName() != "未读 50 章+" {
		t.Error("未读筛选名")
	}
	if !SortFeedUpd.IsFeed() || !SortFeedHot.IsFeed() || SortScore.IsFeed() {
		t.Error("IsFeed 判定错误")
	}
}

func TestChannelEndpointAndParseResult(t *testing.T) {
	if p, z := channelEndpoint(FeedLightNovel); p != "home-lightnovel-feed-v1" || !z {
		t.Errorf("轻小说 Feed 映射异常: %s %v", p, z)
	}
	if p, z := channelEndpoint(FeedUpdated); p != "home-recent-updates-feed-v1" || !z {
		t.Errorf("最近更新 Feed 映射异常: %s %v", p, z)
	}
	if p, z := channelEndpoint(FeedHot); p != "home-feed-v1" || z {
		t.Errorf("热门 Feed 映射异常: %s %v", p, z)
	}

	var resp apiListResp
	resp.Pagination.Total = 1660
	resp.Pagination.PageCount = 56
	resp.List = []apiBookItem{{
		BookID:       1338,
		Title:        "败犬女主太多了！",
		RankPosition: 1,
		Status:       1,
		WordCount:    193000,
	}}
	res := parseResult(resp, 1, 30, false)
	if res.Total != 1660 || !res.HasNext {
		t.Fatalf("分页解析错误: total=%d hasNext=%v", res.Total, res.HasNext)
	}
	if len(res.Items) != 1 || res.Items[0].RankPosition != 1 || res.Items[0].Status != "连载中" {
		t.Fatalf("条目解析错误: %+v", res.Items)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
