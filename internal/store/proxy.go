package store

import "lnfdler/internal/netx"

// applyProxy 把设置里的代理模式应用到全局传输层。
//
// 放在 store 而不是 netx 里，是为了让「保存设置」这一个动作同时完成两件事：
// 落盘，并让下一个 HTTP 请求立即生效——netx 的 Transport 用函数解析代理，
// 所以不需要重建任何客户端。
func applyProxy(s Settings) {
	cfg := netx.Config{Mode: netx.Mode(s.ProxyMode), URL: s.ProxyURL}
	if cfg.Mode == "" {
		cfg.Mode = netx.ModeAuto
	}
	netx.Configure(cfg)
}

// ApplyProxy 启动时把已保存的代理设置装载进传输层。
func ApplyProxy() { applyProxy(GetSettings()) }
