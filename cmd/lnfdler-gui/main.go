// lnfdler-gui：轻之国度桌面客户端（浏览 / 搜索 / 下载 / 阅读 / 账号同步）。
package main

import (
	"log"

	"github.com/egoist/mygo"

	"lnfdler/internal/gui"
)

func main() {
	app := gui.New()
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "轻之国度",
			Width:                1320,
			Height:               880,
			MinWidth:             960,
			MinHeight:            620,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 10, Y: 12},
			TitleBarHeight:       38,
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#f8f8f8, #000000)",
			StateKey:             "main",
			Content:              app.Content(),
		})
		app.Attach(win)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
