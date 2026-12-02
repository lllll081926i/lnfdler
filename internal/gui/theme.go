package gui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// 视觉规范（统一 4pt 栅格与 Lobe UI Tokens）。
const (
	sp1 float32 = 4
	sp2 float32 = 8
	sp3 float32 = 12
	sp4 float32 = 16
	sp5 float32 = 20
	sp6 float32 = 24
	sp7 float32 = 32

	// 页面水平统一边距与区块间距
	gutter     float32 = 24
	sectionGap float32 = 20
	cardGap    float32 = 16
	gapS       float32 = 8
	gapM       float32 = 12
	gapL       float32 = 20

	// 圆角（对应 Lobe UI 规范）
	radius   float32 = 8
	radiusL  float32 = 12
	radiusXL float32 = 16

	// 窗口框架尺寸
	titleH  float32 = 38
	navW    float32 = 152
	navWMin float32 = 44

	// 默认阅读列宽
	readingW float32 = 720
)

// applyAppTheme 根据设置应用跟随系统 / 浅色 / 深色主题。
func applyAppTheme(c *ui.Context, mode string) {
	switch mode {
	case "light":
		c.SetTheme(theme.Default().Theme(false))
	case "dark":
		c.SetTheme(theme.Default().Theme(true))
	default:
		theme.Apply(c)
	}
}

// pal Lobe UI 语义色板封装。
type pal struct{ tk *theme.Tokens }

func newPal(c *ui.Context) pal { return pal{tk: theme.TokensOf(c)} }

func (p pal) bg() ui.Color        { return p.tk.BgLayout }
func (p pal) surface() ui.Color   { return p.tk.BgContainer }
func (p pal) surface2() ui.Color  { return p.tk.BgContainerSecondary }
func (p pal) elevated() ui.Color  { return p.tk.BgElevated }
func (p pal) text() ui.Color      { return p.tk.Text }
func (p pal) dim() ui.Color       { return p.tk.TextDescription }
func (p pal) faint() ui.Color     { return p.tk.TextTertiary }
func (p pal) line() ui.Color      { return p.tk.BorderSecondary }
func (p pal) line2() ui.Color     { return p.tk.Border }
func (p pal) accent() ui.Color    { return p.tk.Primary }
func (p pal) fill() ui.Color      { return p.tk.FillQuaternary }
func (p pal) fillHover() ui.Color { return p.tk.FillTertiary }
func (p pal) danger() ui.Color    { return p.tk.Error }
func (p pal) ok() ui.Color        { return p.tk.Success }
func (p pal) warn() ui.Color      { return p.tk.Warning }

// easeOut 兼容旧调用。
func easeOut() ui.Easing { return motion.EaseOut }

// 统一的排版层级。
type typeScale struct{ c *ui.Context }

func (t typeScale) PageTitle(s string) ui.Element {
	return ui.Text(t.c, s).FontSize(18).FontWeight(650)
}
func (t typeScale) Section(s string) ui.Element {
	return ui.Text(t.c, s).FontSize(14).FontWeight(600)
}
func (t typeScale) CardTitle(s string) ui.Element {
	return ui.Text(t.c, s).FontSize(12.5).FontWeight(550)
}
func (t typeScale) Body(s string) ui.Element { return ui.Text(t.c, s).FontSize(13) }
func (t typeScale) Meta(s string) ui.Element { return ui.Text(t.c, s).FontSize(11.5) }
func (t typeScale) Tiny(s string) ui.Element { return ui.Text(t.c, s).FontSize(10.5) }

// cardBox 卡片统一外观：容器底色 + 1px 描边 + 统一圆角。
func cardBox(el ui.Element, p pal) ui.Element {
	return el.Background(p.surface()).Border(1, p.line()).Radius(radiusL)
}

// pagePad 内容区统一留白。
func pagePad(el ui.Element) ui.Element {
	return el.Padding(gutter, sp5, gutter, gutter)
}

var _ = time.Second
