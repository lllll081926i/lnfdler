package netx

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// Probe 一次连通性自检结果。
type Probe struct {
	// Host 目标站点。
	Host string
	// Proxy 本次使用的代理地址（空表示直连）。
	Proxy string
	// Source 代理来源说明。
	Source string
	// Latency 完成请求的耗时。
	Latency time.Duration
	// Status HTTP 状态码（失败为 0）。
	Status int
	// Err 失败原因。
	Err error
}

// OK 是否连通。
func (p Probe) OK() bool { return p.Err == nil && p.Status >= 200 && p.Status < 400 }

// Summary 一行结论，直接给界面与 CLI 用。
func (p Probe) Summary() string {
	via := p.Source
	if p.Proxy != "" {
		via = fmt.Sprintf("%s（%s）", p.Source, p.Proxy)
	}
	if p.OK() {
		return fmt.Sprintf("连通 · %s · HTTP %d · %d ms", via, p.Status, p.Latency.Milliseconds())
	}
	if p.Err != nil {
		return fmt.Sprintf("失败 · %s · %v", via, p.Err)
	}
	return fmt.Sprintf("失败 · %s · HTTP %d", via, p.Status)
}

// Check 用一个轻量请求验证站点是否可达。
//
// 它刻意不做重试：自检要暴露真实的连接路径，而不是被重试掩盖。
func Check(ctx context.Context, target string) Probe {
	if target == "" {
		target = "https://www.lightnovel.fun/api/pc-proxy/api/bff/apk-search-taxonomy-v1"
	}
	p := Probe{Host: target}
	u, err := url.Parse(target)
	if err != nil {
		p.Err = err
		return p
	}
	resolved := ProxyFor(u)
	p.Source = resolved.Source
	if resolved.Proxy != nil {
		p.Proxy = resolved.Proxy.Redacted()
	}

	start := time.Now()
	status, err := httpClient{}.head(ctx, target)
	p.Latency = time.Since(start)
	p.Status, p.Err = status, err
	return p
}

// ProbeWith 用给定代理配置临时自检，不改动全局配置。
//
// 用于设置页的「测试」按钮：用户填完地址可以先验证再保存。
func ProbeWith(ctx context.Context, cfg Config, target string) Probe {
	if target == "" {
		target = "https://www.lightnovel.fun/api/pc-proxy/api/bff/apk-search-taxonomy-v1"
	}
	prev := Current()
	Configure(cfg)
	defer Configure(prev)
	return Check(ctx, target)
}
