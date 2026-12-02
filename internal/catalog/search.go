package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"lnfdler/internal/lnfun"
)

// Searcher 搜索器。
type Searcher struct {
	C *lnfun.Client
}

// New 创建搜索器。
func New(c *lnfun.Client) *Searcher { return &Searcher{C: c} }

// maxPageSize 站点上限。
const maxPageSize = 50

type apiBookItem struct {
	BookID       int      `json:"book_id"`
	Title        string   `json:"title"`
	AuthorName   string   `json:"author_name"`
	Illustrator  string   `json:"illustrator_name"`
	Summary      string   `json:"summary"`
	CoverURL     string   `json:"cover_url"`
	Status       int      `json:"status"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
	WordCount    int      `json:"word_count"`
	ChapterCount int      `json:"chapter_count"`
	VolumeCount  int      `json:"volume_count"`
	RatingScore  float64  `json:"rating_score"`
	RatingCount  int      `json:"rating_count"`
	EpubReady    int      `json:"epub_ready"`
	RankPosition int      `json:"rank_position"`
	Tags         []string `json:"tags"`
	WorkType     *struct {
		Code string `json:"code"`
	} `json:"work_type"`
	CreditLines []struct {
		Code  string `json:"code"`
		Label string `json:"label"`
		Name  string `json:"name"`
	} `json:"credit_lines"`
}

type apiListResp struct {
	List       []apiBookItem `json:"list"`
	Total      int           `json:"total"`
	HasNext    int           `json:"has_next"`
	Pagination struct {
		Page      int `json:"page"`
		PageSize  int `json:"page_size"`
		Total     int `json:"total"`
		PageCount int `json:"page_count"`
	} `json:"pagination"`
	AvailablePrimaryTags []struct {
		TagName      string `json:"tag_name"`
		DisplayGroup string `json:"display_group"`
	} `json:"available_primary_tags"`
}

// Search 执行一次查询。
func (s *Searcher) Search(ctx context.Context, q Query) (*Result, error) {
	if q.PageSize <= 0 {
		q.PageSize = 30
	}
	if q.PageSize > maxPageSize {
		q.PageSize = maxPageSize
	}
	if q.Page < 1 {
		q.Page = 1
	}

	// 无关键词/标签且启用全站更新/热度排序或未读筛选时，走网站真实的频道 Feed 接口（支持全站最近更新、全站热度与未读筛选）
	useFeed := strings.TrimSpace(q.Keyword) == "" && strings.TrimSpace(q.Tag) == "" &&
		(q.Sort.IsFeed() || (q.ReadFilter != "" && q.ReadFilter != ReadAll))
	if useFeed {
		ch := channelFromWork(q.Work)
		sortBy := "hot"
		if q.Sort == SortFeedUpd {
			sortBy = "updated"
		}
		return s.Feed(ctx, FeedQuery{
			Channel:    ch,
			Sort:       sortBy,
			Status:     q.Status,
			ReadFilter: q.ReadFilter,
			Page:       q.Page,
			PageSize:   q.PageSize,
		})
	}

	// 本地排序（或带关键词/标签时的按更新辅排）：站点侧用 relevance 拉取再在页内排序
	siteSort := q.Sort
	local := q.Sort.IsLocal()
	if q.Sort == SortFeedUpd {
		local = true
		q.Sort = SortUpdatedDesc
		siteSort = SortRelevance
	} else if q.Sort == SortFeedHot {
		siteSort = SortRelevance
	} else if local {
		siteSort = SortRelevance
	}

	body := map[string]any{
		"q":             strings.TrimSpace(q.Keyword),
		"work_type":     string(q.Work),
		"status_bucket": string(q.Status),
		"page":          q.Page - 1, // 站点是 0 基
		"pageSize":      q.PageSize,
		"sort":          string(siteSort),
	}
	if q.Tag != "" {
		body["primary_tag"] = q.Tag
	}

	resp, err := s.C.Post(ctx, lnfun.BffURL("apk-search-result-v1"), body)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, &lnfun.APIError{Path: "apk-search-result-v1", Code: resp.Code}
	}
	var data apiListResp
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("搜索结果无法解析: %w", err)
	}

	out := parseResult(data, q.Page, q.PageSize, local)
	if local {
		sortLocal(out.Items, q.Sort)
	}
	return out, nil
}

func parseResult(data apiListResp, page, pageSize int, local bool) *Result {
	total := data.Total
	if total <= 0 {
		total = data.Pagination.Total
	}
	hasNext := data.HasNext != 0
	if !hasNext && data.Pagination.PageCount > 0 {
		hasNext = page < data.Pagination.PageCount
	}
	out := &Result{
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		HasNext:     hasNext,
		LocalSorted: local,
	}
	for _, it := range data.List {
		b := Book{
			ID:           fmt.Sprint(it.BookID),
			Title:        it.Title,
			Author:       it.AuthorName,
			Illustrator:  it.Illustrator,
			Cover:        it.CoverURL,
			Summary:      cleanSummary(it.Summary),
			Tags:         cleanTags(it.Tags),
			Words:        it.WordCount,
			Chapters:     it.ChapterCount,
			Volumes:      it.VolumeCount,
			Score:        it.RatingScore,
			RatingCount:  it.RatingCount,
			CreatedAt:    it.CreatedAt,
			UpdatedAt:    it.UpdatedAt,
			EPUBReady:    it.EpubReady == 1,
			RankPosition: it.RankPosition,
			URL:          fmt.Sprintf("%s/book/%d", lnfun.Host, it.BookID),
		}
		switch it.Status {
		case 1:
			b.Status = "连载中"
		case 2:
			b.Status = "已完结"
		}
		if it.WorkType != nil {
			b.Work = WorkType(it.WorkType.Code)
		}
		for _, cl := range it.CreditLines {
			switch cl.Code {
			case "translator":
				b.Translator = cl.Name
			case "poster":
				b.Poster = cl.Name
			}
		}
		out.Items = append(out.Items, b)
	}
	for _, t := range data.AvailablePrimaryTags {
		out.Tags = append(out.Tags, Tag{Name: t.TagName, Group: t.DisplayGroup})
	}
	return out
}

// sortLocal 客户端本地排序。
func sortLocal(items []Book, s Sort) {
	switch s {
	case SortUpdatedDesc:
		sort.SliceStable(items, func(i, j int) bool { return items[i].UpdatedAt > items[j].UpdatedAt })
	case SortCreatedDesc:
		sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	case SortCreatedAsc:
		sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt < items[j].CreatedAt })
	case SortTitleAsc:
		sort.SliceStable(items, func(i, j int) bool { return items[i].Title < items[j].Title })
	case SortChaptersDesc:
		sort.SliceStable(items, func(i, j int) bool { return items[i].Chapters > items[j].Chapters })
	}
}

// cleanTags 去重去空。
func cleanTags(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// CleanSummary 清掉 BBCode / 编辑记录 / 坐标串。
func CleanSummary(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// [input_pos]123,4,879557,1[/input_pos]
	s = reInputPos.ReplaceAllString(s, "")
	// [i=s] 本帖最后由 xxx 于 ... 编辑 [/i]
	s = reEditNote.ReplaceAllString(s, "")
	// 其它 BBCode
	s = reBBCode.ReplaceAllString(s, "")
	// 长坐标串
	s = reCoords.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}

func cleanSummary(s string) string { return CleanSummary(s) }
