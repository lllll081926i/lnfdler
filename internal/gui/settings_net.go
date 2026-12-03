package gui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/form"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/netx"
	"lnfdler/internal/store"
)

// 代理模式的可选值与文案。索引即 Segmented 的持久下标。
var proxyModes = []struct {
	key, label string
}{
	{"auto", "自动"},
	{"custom", "自定义"},
	{"direct", "直连"},
}

// networkForm 设置页的「网络与代理」分组。
//
// 站点直连会被 Cloudflare 重置，几乎所有网络问题都出在「系统代理开着但
// 程序没走代理」。这里把当前实际生效的链路直接显示出来，用户一眼就能判断
// 是代理没开、被 NO_PROXY 排除，还是地址填错。
func (a *App) networkForm(c *ui.Context, f *form.Form[store.Settings], p pal) {
	form.Field(c, f, form.FieldProps{
		Name:  "proxyMode",
		Label: "代理模式",
		Desc:  "自动：依次尝试环境变量与系统代理；自定义：手动指定地址；直连：不使用代理",
		Value: a.set.ProxyMode,
	}, func() {
		prev := a.proxyModeIdx
		labels := make([]string, len(proxyModes))
		for i, m := range proxyModes {
			labels[i] = m.label
		}
		action.Segmented(c, &a.proxyModeIdx, labels, action.SegmentedProps{Size: theme.Middle})
		if a.proxyModeIdx != prev && a.proxyModeIdx >= 0 && a.proxyModeIdx < len(proxyModes) {
			a.set.ProxyMode = proxyModes[a.proxyModeIdx].key
			store.PutSettings(a.set)
			a.probeNet()
		}
	})

	// 自定义模式才显示地址输入；其它模式显示当前解析到的链路。
	if a.set.ProxyMode == "custom" {
		form.Field(c, f, form.FieldProps{
			Name:  "proxyURL",
			Label: "代理地址",
			Desc:  "支持 http / https / socks5，例如 http://127.0.0.1:7890",
			Value: a.set.ProxyURL,
		}, func() {
			ui.Box(c).FillWidth().Children(func() {
				prev := a.set.ProxyURL
				field.Input(c, &a.set.ProxyURL, field.InputProps{
					Placeholder: "http://127.0.0.1:7890",
					Prefix:      lucide.Globe(),
					Size:        theme.Middle,
				})
				if a.set.ProxyURL != prev {
					store.PutSettings(a.set)
				}
			})
		})
	}

	form.Field(c, f, form.FieldProps{
		Name:  "proxyStatus",
		Label: "当前链路",
		Desc:  "程序本次请求实际使用的代理，以及站点连通性自检结果",
		Value: a.netStatus,
	}, func() {
		ui.Row(c).FillWidth().Gap(sp2).AlignItems(ui.Center).Children(func() {
			t := ui.Text(c, a.netStatus).FontSize(12).TextColor(p.dim()).SingleLine().Grow(1).MinWidth(0)
			if a.netProbing {
				t.TextColor(p.faint())
			}
			btnLabel := "测试连接"
			if a.netProbing {
				btnLabel = "测试中…"
			}
			if iconButton(c, lucide.Zap(), btnLabel, action.ButtonProps{
				Variant: action.Default, Size: theme.Small,
			}).Disabled(a.netProbing).Clicked() {
				a.probeNet()
			}
		})
	})
}

// probeNet 在后台做一次连通性自检，结果写回 a.netStatus。
func (a *App) probeNet() {
	if a.netProbing {
		return
	}
	a.netProbing = true
	a.netStatus = "正在测试…"
	cfg := netx.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		p := netx.ProbeWith(ctx, cfg, "")
		a.post(func() {
			a.netProbing = false
			summary := p.Summary()
			if p.OK() {
				a.netStatus = summary
				return
			}
			// 失败时补一句「该怎么改」，避免只给出英文错误。
			hint := "请打开代理软件的「系统代理」开关，或把代理模式改为「自定义」并填写地址"
			if p.Proxy != "" {
				hint = "代理已配置但连接失败，请确认代理软件正在运行、端口正确"
			}
			a.netStatus = fmt.Sprintf("%s · %s", summary, hint)
		})
	}()
}
