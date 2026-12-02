// Package catalog 轻之国度作品目录：搜索、浏览、排序、筛选。
//
// 数据来源是 **apk-search-result-v1**（PC 端搜索页实际调用的接口）。
// 这是站点唯一同时提供 total / 分页 / 筛选 / 多字段排序的入口，
// 比解析 SSR 的 `/search` 页面强很多：
//
//   - SSR 页面每页只给 6 条，且没有 total 之外的元数据；
//   - 这个接口 pageSize 可到 50，total 精确，且每条带 word_count / updated_at /
//     created_at / status / tags / score。
//
// 参数实测（全部来自 C5SabZBp.js 与逐个试探）：
//
//	q             关键词，空字符串表示按频道浏览
//	work_type     lightnovel / original / fanfic / epub
//	primary_tag   标签名（恋爱 / 校园 / 异世界 …），53 个可用标签由接口回传
//	status_bucket all / serializing / completed
//	word_count_bucket all（其余取值站点不接受）
//	sort          relevance / score / words
//	page          0 基！
//	pageSize      1..50
package catalog

// WorkType 作品类型。
type WorkType string

const (
	WorkAll        WorkType = ""
	WorkLightNovel WorkType = "lightnovel"
	WorkOriginal   WorkType = "original"
	WorkFanfic     WorkType = "fanfic"
	WorkEPUB       WorkType = "epub"
)

// DisplayName 中文名。
func (w WorkType) DisplayName() string {
	switch w {
	case WorkLightNovel:
		return "轻小说"
	case WorkOriginal:
		return "原创"
	case WorkFanfic:
		return "同人"
	case WorkEPUB:
		return "EPUB"
	}
	return "全部"
}

// Status 完结状态。
type Status string

const (
	StatusAll         Status = "all"
	StatusSerializing Status = "serializing"
	StatusCompleted   Status = "completed"
)

// DisplayName 中文名。
func (s Status) DisplayName() string {
	switch s {
	case StatusSerializing:
		return "连载中"
	case StatusCompleted:
		return "已完结"
	}
	return "全部"
}

// Sort 排序方式。
//
// 站点只接受 relevance / score / words 三个值（其余会被校验拒绝）。
// 「更新时间、发布时间」站点不提供，由客户端在**已拉取的页内**本地排序，
// 并在界面上注明这是「本页内排序」。
type Sort string

const (
	SortRelevance Sort = "relevance" // 综合（站点默认）
	SortScore     Sort = "score"     // 评分
	SortWords     Sort = "words"     // 字数
	SortFeedHot   Sort = "feed:hot"  // 全站按热度（home-*-feed-v1）
	SortFeedUpd   Sort = "feed:upd"  // 全站按更新时间（home-*-feed-v1）

	// 以下为客户端本地排序（仅在带关键词/标签检索时页内辅排）
	SortUpdatedDesc  Sort = "local:updated_desc"
	SortCreatedDesc  Sort = "local:created_desc"
	SortCreatedAsc   Sort = "local:created_asc"
	SortTitleAsc     Sort = "local:title_asc"
	SortChaptersDesc Sort = "local:chapters_desc"
)

// IsLocal 是否客户端本地排序。
func (s Sort) IsLocal() bool {
	return len(s) > 6 && s[:6] == "local:"
}

// IsFeed 是否走频道实时榜流（支持按全站更新/热度/未读筛选）。
func (s Sort) IsFeed() bool {
	return s == SortFeedHot || s == SortFeedUpd
}

// ReadFilter 未读/阅读进度筛选（对应站点分类页筛选）。
type ReadFilter string

const (
	ReadAll       ReadFilter = "all"
	ReadUnread    ReadFilter = "unread"
	ReadUnread50  ReadFilter = "unread_50"
	ReadUnread100 ReadFilter = "unread_100"
)

// DisplayName 中文名。
func (r ReadFilter) DisplayName() string {
	switch r {
	case ReadUnread:
		return "未读过"
	case ReadUnread50:
		return "未读 50 章+"
	case ReadUnread100:
		return "未读 100 章+"
	}
	return "全部进度"
}

// DisplayName 中文名。
func (s Sort) DisplayName() string {
	switch s {
	case SortRelevance:
		return "综合"
	case SortScore:
		return "评分"
	case SortWords:
		return "字数"
	case SortFeedHot:
		return "全站热度"
	case SortFeedUpd:
		return "最近更新"
	case SortUpdatedDesc:
		return "本页更新"
	case SortCreatedDesc:
		return "最新发布"
	case SortCreatedAsc:
		return "最早发布"
	case SortTitleAsc:
		return "标题"
	case SortChaptersDesc:
		return "章节数"
	}
	return string(s)
}

// Query 查询条件。
type Query struct {
	Keyword    string     `json:"q"`
	Work       WorkType   `json:"work"`
	Tag        string     `json:"tag"`
	Status     Status     `json:"status"`
	Sort       Sort       `json:"sort"`
	ReadFilter ReadFilter `json:"readFilter"`
	Page       int        `json:"page"` // 1 基（对外）
	PageSize   int        `json:"pageSize"`
}

// DefaultQuery 默认查询。
func DefaultQuery() Query {
	return Query{
		Work:       WorkLightNovel,
		Status:     StatusAll,
		Sort:       SortRelevance,
		ReadFilter: ReadAll,
		Page:       1,
		PageSize:   30,
	}
}

// Tag 标签。
type Tag struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}

// TagGroup 一组标签。
type TagGroup struct {
	Title string `json:"title"`
	Tags  []Tag  `json:"tags"`
}

// Channel 频道（作品类型）。
type Channel struct {
	Code  WorkType `json:"code"`
	Label string   `json:"label"`
	Total int      `json:"total"`
}

// Result 一页结果。
type Result struct {
	Items    []Book `json:"items"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	HasNext  bool   `json:"hasNext"`
	Tags     []Tag  `json:"tags"`
	// LocalSorted 是否用了客户端本地排序
	LocalSorted bool `json:"localSorted"`
}
