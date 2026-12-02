package catalog

import (
	"context"
	"encoding/json"
	"fmt"

	"lnfdler/internal/lnfun"
)

// FeedChannel 站点首页/频道信息流类型。
type FeedChannel string

const (
	FeedHot        FeedChannel = "hot"        // 全站热门
	FeedNew        FeedChannel = "new"        // 新书速递
	FeedUpdated    FeedChannel = "updated"    // 最近更新
	FeedLightNovel FeedChannel = "lightnovel" // 轻小说流
	FeedOriginal   FeedChannel = "original"   // 原创流
	FeedFanfic     FeedChannel = "doujin"     // 同人流
	FeedEPUB       FeedChannel = "epub"       // EPUB 流
)

// FeedQuery 站点流查询参数。
type FeedQuery struct {
	Channel    FeedChannel
	Sort       string     // "hot" / "updated"
	Status     Status     // all / serializing / completed
	ReadFilter ReadFilter // all / unread / unread_50 / unread_100
	Page       int        // 1-based
	PageSize   int
}

// RankScene 站点排行榜类型。
type RankScene string

const (
	RankHot   RankScene = "weekly_hot"  // 综合热度榜
	RankFresh RankScene = "daily_fresh" // 新书榜
)

func channelEndpoint(ch FeedChannel) (path string, zeroBased bool) {
	switch ch {
	case FeedNew:
		return "home-new-books-feed-v1", false
	case FeedUpdated:
		return "home-recent-updates-feed-v1", true
	case FeedLightNovel:
		return "home-lightnovel-feed-v1", true
	case FeedOriginal:
		return "home-original-feed-v1", false
	case FeedFanfic:
		return "home-fanfic-feed-v1", false
	case FeedEPUB:
		return "home-epub-feed-v1", false
	default:
		return "home-feed-v1", false
	}
}

func channelFromWork(w WorkType) FeedChannel {
	switch w {
	case WorkOriginal:
		return FeedOriginal
	case WorkFanfic:
		return FeedFanfic
	case WorkEPUB:
		return FeedEPUB
	default:
		return FeedLightNovel
	}
}

// Feed 拉取站点首页推荐流（热门 / 新书 / 最近更新 / 各频道按更新或热度）。
func (s *Searcher) Feed(ctx context.Context, fq FeedQuery) (*Result, error) {
	if fq.Page < 1 {
		fq.Page = 1
	}
	if fq.PageSize <= 0 {
		fq.PageSize = 30
	}
	if fq.PageSize > maxPageSize {
		fq.PageSize = maxPageSize
	}
	path, zeroBased := channelEndpoint(fq.Channel)
	reqPage := fq.Page
	if zeroBased {
		reqPage = fq.Page - 1
	}
	sortVal := fq.Sort
	if sortVal == "" {
		if fq.Channel == FeedHot {
			sortVal = "hot"
		} else {
			sortVal = "updated"
		}
	}
	statusVal := string(fq.Status)
	if statusVal == "" {
		statusVal = string(StatusAll)
	}
	readVal := string(fq.ReadFilter)
	if readVal == "" {
		readVal = string(ReadAll)
	}

	body := map[string]any{
		"page":            reqPage,
		"page_size":       fq.PageSize,
		"pageSize":        fq.PageSize,
		"status_filter":   statusVal,
		"read_filter":     readVal,
		"category_filter": "all",
		"sort":            sortVal,
	}
	if sk := s.C.SecurityKey(); sk != "" {
		body["security_key"] = sk
	}

	resp, err := s.C.Post(ctx, lnfun.BffURL(path), body)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, &lnfun.APIError{Path: path, Code: resp.Code}
	}
	var data apiListResp
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("榜单列表无法解析: %w", err)
	}
	return parseResult(data, fq.Page, fq.PageSize, false), nil
}

// Rank 拉取站点排行榜（综合热度榜 weekly_hot / 新书榜 daily_fresh）。
func (s *Searcher) Rank(ctx context.Context, scene RankScene, page, pageSize int) (*Result, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 30
	}
	if scene == "" {
		scene = RankHot
	}
	body := map[string]any{
		"rank_scene": string(scene),
		"page":       page,
		"page_size":  pageSize,
		"pageSize":   pageSize,
	}
	if sk := s.C.SecurityKey(); sk != "" {
		body["security_key"] = sk
	}
	resp, err := s.C.Post(ctx, lnfun.BffURL("book-rank-list-v1"), body)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, &lnfun.APIError{Path: "book-rank-list-v1", Code: resp.Code}
	}
	var data apiListResp
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("排行榜无法解析: %w", err)
	}
	res := parseResult(data, page, pageSize, false)
	for i := range res.Items {
		if res.Items[i].RankPosition == 0 {
			res.Items[i].RankPosition = (page-1)*pageSize + i + 1
		}
	}
	return res, nil
}

// Promo 拉取站点首页「好书推荐」精选栏。
func (s *Searcher) Promo(ctx context.Context, pageSize int) ([]Book, error) {
	if pageSize <= 0 {
		pageSize = 6
	}
	resp, err := s.C.Post(ctx, lnfun.BffURL("home-promo-v1"), map[string]any{
		"page":      1,
		"page_size": pageSize,
		"pageSize":  pageSize,
	})
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, &lnfun.APIError{Path: "home-promo-v1", Code: resp.Code}
	}
	var data apiListResp
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("好书推荐无法解析: %w", err)
	}
	return parseResult(data, 1, pageSize, false).Items, nil
}
