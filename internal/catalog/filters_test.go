package catalog

import "testing"

func TestFiltersGroups(t *testing.T) {
	f := NewFilters()
	f.tags = []Tag{
		{Name: "恋爱", Group: "hot"},
		{Name: "校园", Group: "hot"},
		{Name: "学园", Group: "theme"},
		{Name: "义妹", Group: "role"},
		{Name: "复仇", Group: "plot"},
		{Name: "奇怪", Group: "misc"},
	}
	f.loaded = true
	g := f.Groups()
	if len(g) < 4 {
		t.Fatalf("分组 %d 个", len(g))
	}
	if g[0].Title != "热门" || len(g[0].Tags) != 2 {
		t.Errorf("首组应为热门 2 个: %+v", g[0])
	}
	// 未知组应追加在末尾
	found := false
	for _, x := range g {
		if x.Title == "misc" {
			found = true
		}
	}
	if !found {
		t.Error("未知分组丢失")
	}
}

func TestFiltersOrder(t *testing.T) {
	f := NewFilters()
	f.tags = []Tag{{Name: "a", Group: "plot"}, {Name: "b", Group: "hot"}}
	f.loaded = true
	g := f.Groups()
	if g[0].Title != "热门" {
		t.Errorf("热门应在前: %+v", g)
	}
}
