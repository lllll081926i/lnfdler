package gui

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
)

// shortcutsHelp 快捷键一览弹窗（基于 Lobe UI feedback.Modal + display.Hotkey）。
func (a *App) shortcutsHelp(c *ui.Context, p pal) {
	groups := []struct {
		title string
		items [][2]string
	}{
		{"全局导航", [][2]string{
			{"mod+1", "浏览发现"},
			{"mod+2", "榜单推荐"},
			{"mod+3", "我的书库"},
			{"mod+4", "下载与导出"},
			{"mod+5", "偏好设置"},
			{"mod+b", "折叠 / 展开侧栏"},
			{"esc", "关闭弹窗 / 返回上一页"},
			{"f1", "打开 / 关闭此快捷键表"},
		}},
		{"浏览与书籍", [][2]string{
			{"enter", "执行搜索"},
			{"mod+r", "重新加载当前页"},
			{"mod+enter", "开始阅读当前书籍"},
			{"mod+d", "选择分卷下载 EPUB"},
			{"mod+l", "收藏 / 取消收藏"},
			{"mod+s", "保存当前设置"},
		}},
		{"阅读器", [][2]string{
			{"left", "上一章"},
			{"right", "下一章"},
			{"space", "下一章"},
			{"mod+=", "放大正文字号"},
			{"mod+-", "缩小正文字号"},
			{"mod+0", "重置正文字号"},
			{"mod+m", "添加 / 取消本章书签"},
		}},
	}

	feedback.Modal(c, &a.helpOpen, feedback.ModalProps{
		Title:    "键盘快捷键",
		Width:    680,
		NoFooter: true,
	}, func() {
		ui.Row(c).Gap(sp6).AlignItems(ui.Start).Children(func() {
			// 左列：全局导航
			ui.Column(c).Grow(1).Basis(0).Gap(sp2).Children(func() {
				shortcutGroupView(c, p, groups[0].title, groups[0].items)
			})
			// 右列：浏览与书籍 + 阅读器
			ui.Column(c).Grow(1).Basis(0).Gap(sp4).Children(func() {
				shortcutGroupView(c, p, groups[1].title, groups[1].items)
				shortcutGroupView(c, p, groups[2].title, groups[2].items)
			})
		})
	})
}

func shortcutGroupView(c *ui.Context, p pal, title string, items [][2]string) {
	ui.Column(c).Gap(sp1).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(650).TextColor(p.faint()).Margin(0, 0, sp1, 0)
		for _, it := range items {
			it := it
			ui.Row(c).MinHeight(26).AlignItems(ui.Center).Justify(ui.SpaceBetween).
				Gap(sp2).Padding(2, 0).Children(func() {
				ui.Text(c, it[1]).FontSize(12.5).TextColor(p.text())
				display.Hotkey(c, it[0], display.HotkeyProps{
					Variant: display.HotkeyFilled,
					Compact: false,
				})
			})
		}
	})
}
