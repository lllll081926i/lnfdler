package gui

import (
	"hash/fnv"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
)

// coverColors 由书名派生稳定的渐变色（无封面时占位），同一本书颜色不变。
func coverColors(title string) (ui.Color, ui.Color) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(title))
	seed := h.Sum32()
	// 低饱和莫兰迪色：占位不应比真封面更抢眼。
	// 6 组色相分开，保证相邻卡片不撞色；明度统一在 92%~80% 之间。
	palette := [][2][3]uint8{
		{{242, 232, 236}, {228, 209, 218}}, // 藕
		{{232, 238, 246}, {211, 224, 238}}, // 雾蓝
		{{234, 241, 233}, {214, 228, 213}}, // 苔绿
		{{244, 240, 230}, {230, 222, 204}}, // 米
		{{237, 234, 245}, {219, 213, 233}}, // 藤紫
		{{245, 236, 230}, {232, 217, 206}}, // 陶
	}
	p := palette[int(seed)%len(palette)]
	return ui.RGB(p[0][0], p[0][1], p[0][2]), ui.RGB(p[1][0], p[1][1], p[1][2])
}

// coverPlaceholder 渐变底 + 首字 + 短标题，撑满父容器。
func coverPlaceholder(c *ui.Context, title string) {
	from, to := coverColors(title)
	box := ui.Box(c).Fill().LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 160, Oklab: true})
	box.Children(func() {
		ui.Column(c).Fill().Center().Gap(6).Padding(10).Children(func() {
			ui.Icon(c, lucide.BookOpen()).FontSize(18).TextColor(ui.RGBA(255, 255, 255, 0.75))
			if g := firstRunes(title, 1); g != "" {
				ui.Text(c, g).FontSize(30).FontWeight(700).TextColor(ui.RGBA(255, 255, 255, 0.94))
			}
			if t := clampRunes(title, 12); t != "" {
				ui.Text(c, t).FontSize(10).TextColor(ui.RGBA(255, 255, 255, 0.85)).Lines(2, 2).Center()
			}
		})
	})
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	if len(r) < n {
		n = len(r)
	}
	return string(r[:n])
}

func clampRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
