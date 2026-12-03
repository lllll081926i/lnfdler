package netx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// TestProbeWithCustomProxy 自检走的代理与配置一致，且不改动全局配置。
func TestProbeWithCustomProxy(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Path
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	// 用测试服务器地址作为目标，同时把代理指向它自己（HTTP 代理会收到绝对 URL）。
	proxyURL, _ := url.Parse(srv.URL)
	Configure(Config{Mode: ModeCustom, URL: proxyURL.String()})
	before := Current()
	defer Configure(Config{})

	p := ProbeWith(context.Background(), Config{Mode: ModeCustom, URL: proxyURL.String()}, "http://example.invalid/api")
	if !p.OK() {
		t.Fatalf("自检应当成功: %+v", p)
	}
	if p.Proxy == "" {
		t.Error("未记录代理地址")
	}
	if seen != "/api" {
		t.Errorf("代理未转发，实际路径 %q", seen)
	}
	if Current().Mode != before.Mode || Current().URL != before.URL {
		t.Error("自检不应修改全局代理配置")
	}
}

// TestProbeDirect 强制直连时自检不带代理。
func TestProbeDirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	Configure(Config{Mode: ModeDirect})
	defer Configure(Config{})
	p := ProbeWith(context.Background(), Config{Mode: ModeDirect}, srv.URL)
	if !p.OK() {
		t.Fatalf("直连自检应当成功: %+v", p)
	}
	if p.Proxy != "" {
		t.Errorf("直连不应有代理地址: %s", p.Proxy)
	}
	if p.Latency <= 0 {
		t.Error("未记录耗时")
	}
}

// TestProbeFailure 不可达时给出失败结论而非 panic。
func TestProbeFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	// 保留端口，必然连不上。
	p := ProbeWith(ctx, Config{Mode: ModeDirect}, "http://127.0.0.1:1/api")
	if p.OK() {
		t.Fatal("不应判为连通")
	}
	if p.Summary() == "" {
		t.Error("缺少结论文案")
	}
}
