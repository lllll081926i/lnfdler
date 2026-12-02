package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestAnimationVocabulary 动效语汇表的自检：
// 每个过渡都必须真的会动（有 Enter 或 Animation），时长合理。
func TestAnimationVocabulary(t *testing.T) {
	cases := []struct {
		name string
		tr   ui.ElementTransition
	}{
		{"page+1", pageTransition(1, nil)},
		{"page-1", pageTransition(-1, "x")},
		{"rowEnter", rowEnter(3)},
		{"gridEnter", gridEnter(5)},
		{"expand", expandTransition()},
		{"tab", tabTransition()},
		{"toast", toastTransition()},
		{"modal", modalTransition()},
		{"backdrop", backdropTransition()},
		{"popup", popupTransition()},
		{"accordion", accordionTransition()},
		{"chapterFade", chapterFade()},
	}
	for _, c := range cases {
		tr := c.tr
		if tr.Enter == nil {
			t.Errorf("%s 缺 Enter", c.name)
		}
		if tr.Duration <= 0 && tr.Animation == nil {
			t.Errorf("%s 既没 Duration 也没 Animation", c.name)
		}
		if tr.Duration > time.Second {
			t.Errorf("%s 时长过长: %v", c.name, tr.Duration)
		}
	}
}

// TestPageTransitionDirection 前进和后退方向相反。
func TestPageTransitionDirection(t *testing.T) {
	fwd := pageTransition(1, nil)
	back := pageTransition(-1, nil)
	if fwd.Enter.X <= 0 {
		t.Errorf("前进应从右侧进入，实际 X=%v", fwd.Enter.X)
	}
	if back.Enter.X >= 0 {
		t.Errorf("后退应从左侧进入，实际 X=%v", back.Enter.X)
	}
	if fwd.Enter.Opacity != 0 || fwd.Enter.Scale >= 1 {
		t.Errorf("入场应淡入并轻微放大: %+v", fwd.Enter)
	}
}

// TestStaggerGrowsWithIndex 列表逐个入场的延迟应递增。
func TestStaggerGrowsWithIndex(t *testing.T) {
	a := rowEnter(0)
	b := rowEnter(6)
	if a.Animation == nil || b.Animation == nil {
		t.Fatal("缺 Animation")
	}
	if b.Animation.Delay <= a.Animation.Delay {
		t.Errorf("延迟未递增: %v → %v", a.Animation.Delay, b.Animation.Delay)
	}
	// 上限检查：50 行也不应等太久
	if rowEnter(50).Animation.Delay > 1500*time.Millisecond {
		t.Errorf("延迟过长: %v", rowEnter(50).Animation.Delay)
	}
}

// TestMatchOnlyWithBook id 为空时不做一镜到底匹配。
func TestPageTransitionMatch(t *testing.T) {
	if pageTransition(1, nil).Match != nil {
		t.Error("无 id 时不应设置 Match")
	}
	tr := pageTransition(1, "book:1")
	if tr.Match != "book:1" || !tr.Fly {
		t.Error("有 id 时应 Match + Fly")
	}
}

// TestBoolF boolF / choseF 转换。
func TestBoolF(t *testing.T) {
	if boolF(true) != 1 || boolF(false) != 0 {
		t.Error("boolF")
	}
	if choseF(true) != 1 || choseF(false) != 0 {
		t.Error("choseF")
	}
}
