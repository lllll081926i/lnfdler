package gui

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
)

//go:embed assets/logo.png
var logoPNG []byte

// logoBitmap 懒解码的应用图标（标题栏、任务栏、启动画面共用）。
var logoBitmap *ui.Bitmap

func brandLogo() *ui.Bitmap {
	if logoBitmap != nil {
		return logoBitmap
	}
	if bm, err := ui.DecodeBitmapScaled(logoPNG, 512); err == nil {
		logoBitmap = bm
	}
	return logoBitmap
}

// brandMark 标题栏左侧的品牌标记：有图标用图标，没有则退回单色方块。
func brandMark(c *ui.Context, size float32) ui.Element {
	box := ui.Box(c).Size(size, size).Shrink(0).Clip().Radius(size * 0.28)
	box.Children(func() {
		if bm := brandLogo(); bm != nil {
			ui.Image(c, bm).Fit(ui.Cover).Fill()
		} else {
			ui.Icon(c, lucide.BookOpen()).FontSize(size * 0.6)
		}
	})
	return box
}
