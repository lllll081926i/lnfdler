package catalog

import (
	"context"
	"sync"
)

// Filters 标签清单缓存 + 分组。
//
// 站点每次搜索都会回传 53 个可用标签（hot / theme / role / plot 四组），
// 但每页都拿一次太浪费，这里缓存起来。
type Filters struct {
	mu      sync.Mutex
	tags    []Tag
	loaded  bool
	loading bool
}

// NewFilters 创建。
func NewFilters() *Filters { return &Filters{} }

// Tags 返回缓存的标签；没有则返回空。
func (f *Filters) Tags() []Tag {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Tag, len(f.tags))
	copy(out, f.tags)
	return out
}

// Ensure 确保标签已加载（只拉一次）。
func (f *Filters) Ensure(ctx context.Context, s *Searcher) []Tag {
	f.mu.Lock()
	if f.loaded {
		out := make([]Tag, len(f.tags))
		copy(out, f.tags)
		f.mu.Unlock()
		return out
	}
	if f.loading {
		f.mu.Unlock()
		return nil
	}
	f.loading = true
	f.mu.Unlock()

	q := DefaultQuery()
	q.PageSize = 1
	r, err := s.Search(ctx, q)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loading = false
	if err != nil || len(r.Tags) == 0 {
		return nil
	}
	f.tags = r.Tags
	f.loaded = true
	out := make([]Tag, len(f.tags))
	copy(out, f.tags)
	return out
}

// Groups 按 display_group 分组。
func (f *Filters) Groups() []TagGroup {
	tags := f.Tags()
	order := []string{"hot", "theme", "role", "plot"}
	title := map[string]string{
		"hot":   "热门",
		"theme": "主题",
		"role":  "角色",
		"plot":  "情节",
	}
	byGroup := map[string][]Tag{}
	for _, t := range tags {
		byGroup[t.Group] = append(byGroup[t.Group], t)
	}
	var out []TagGroup
	for _, g := range order {
		if ts, ok := byGroup[g]; ok && len(ts) > 0 {
			out = append(out, TagGroup{Title: title[g], Tags: ts})
		}
	}
	// 未归类的追加到末尾
	for g, ts := range byGroup {
		known := false
		for _, o := range order {
			if o == g {
				known = true
			}
		}
		if !known && len(ts) > 0 {
			t := g
			if t == "" {
				t = "其他"
			}
			out = append(out, TagGroup{Title: t, Tags: ts})
		}
	}
	return out
}
