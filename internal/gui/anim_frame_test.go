package gui

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lnfdler/internal/store"
)

// TestAnimationsActuallyRun 在无头渲染里检查动效确实在跑：
// 页面切换后连续几帧画面应有变化，动画结束后应稳定。
func TestAnimationsActuallyRun(t *testing.T) {
	if os.Getenv("GUI_ANIM") == "" {
		t.Skip("set GUI_ANIM=1")
	}
	store.SetDir(t.TempDir())
	app := New()
	app.cov = newCoverCache(nil)
	app.results = sampleBooks(8)
	app.total = 8
	app.searched = true
	app.book = sampleBook()
	app.route = RouteBrowse

	tt := ui.NewTester(app.view, 1200, 820)
	// 预热
	for range 6 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}

	// 切页 → 头几帧应有变化
	app.go_(RouteDetail, 1)
	var frames []uint64
	for i := 0; i < 14; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		frames = append(frames, hashFrame(tt))
	}
	changed := 0
	for i := 1; i < len(frames); i++ {
		if frames[i] != frames[i-1] {
			changed++
		}
	}
	if changed < 2 {
		t.Errorf("切页后画面几乎没变（%d 帧变化），动效可能没生效", changed)
	}

	// 稳定后不应再变
	settleFrames(tt, 40)
	last := hashFrame(tt)
	settleFrames(tt, 8)
	if hashFrame(tt) != last {
		t.Error("动画结束后画面仍在变化")
	}
	t.Logf("切页过程 %d/13 帧有变化", changed)
}

func settleFrames(tt *ui.Tester, n int) {
	for i := 0; i < n; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
}

// hashFrame 对渲染结果做快速哈希（采样即可）。
func hashFrame(tt *ui.Tester) uint64 {
	img := tt.Image()
	if img == nil {
		return 0
	}
	b := img.Bounds()
	var h uint64 = 1469598103934665603
	step := 7
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl, _ := img.At(x, y).RGBA()
			h ^= uint64(r>>8) + uint64(g>>8)<<8 + uint64(bl>>8)<<16
			h *= 1099511628211
		}
	}
	return h
}
