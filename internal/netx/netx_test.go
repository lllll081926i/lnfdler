package netx

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestBypassed(t *testing.T) {
	cases := []struct {
		list, host string
		want       bool
	}{
		{"", "example.com", false},
		{"localhost", "localhost", true},
		{"127.0.0.1", "127.0.0.1", true},
		{"127.*", "127.0.0.1", true},
		{"localhost;127.*;*.local;<local>", "www.lightnovel.fun", false},
		{"*.ts.net,100.*", "100.77.88.78", true},
		{"*.ts.net,100.*", "box.ts.net", true},
		{"*.ts.net,100.*", "www.lightnovel.fun", false},
		{".example.com", "api.example.com", true},
		{".example.com", "example.com", false},
		{"10.0.0.0/8", "10.1.2.3", true},
		{"10.0.0.0/8", "11.1.2.3", false},
		{"localhost:7890", "localhost", true},
		{"<local>", "intranet", true},
		{"<local>", "a.example.com", false},
		{"http://127.0.0.1", "127.0.0.1", true},
	}
	for _, c := range cases {
		if got := bypassed(c.list, c.host); got != c.want {
			t.Errorf("bypassed(%q, %q) = %v，期望 %v", c.list, c.host, got, c.want)
		}
	}
}

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern, s string
		want       bool
	}{
		{"*.example.com", "a.example.com", true},
		{"*.example.com", "a.b.example.com", true},
		{"*.example.com", "example.com", false},
		{"127.*", "127.0.0.1", true},
		{"exact.com", "exact.com", true},
		{"exact.com", "exact.com.cn", false},
	}
	for _, c := range cases {
		if got := matchGlob(c.pattern, c.s); got != c.want {
			t.Errorf("matchGlob(%q, %q) = %v，期望 %v", c.pattern, c.s, got, c.want)
		}
	}
}

func TestParseProxy(t *testing.T) {
	ok := []string{"127.0.0.1:7890", "http://127.0.0.1:7890", "socks5://127.0.0.1:1080", "https://proxy:8443"}
	for _, s := range ok {
		if _, err := parseProxy(s); err != nil {
			t.Errorf("parseProxy(%q) 意外失败: %v", s, err)
		}
	}
	bad := []string{"", "   ", "socks4://127.0.0.1:1080", "not a url"}
	for _, s := range bad {
		if _, err := parseProxy(s); err == nil {
			t.Errorf("parseProxy(%q) 应当失败", s)
		}
	}
}

func TestParseWinProxyList(t *testing.T) {
	if p, err := parseWinProxyList("127.0.0.1:7890", "https"); err != nil || p.Host != "127.0.0.1:7890" {
		t.Fatalf("共用写法解析失败: %v %v", p, err)
	}
	p, err := parseWinProxyList("http=h:1;https=h:2", "https")
	if err != nil || p.Host != "h:2" {
		t.Fatalf("按协议写法解析失败: %v %v", p, err)
	}
	p, err = parseWinProxyList("socks=h:3", "https")
	if err != nil || p.Scheme != "socks5" {
		t.Fatalf("socks 兜底解析失败: %v %v", p, err)
	}
	if _, err := parseWinProxyList("", "https"); err == nil {
		t.Error("空列表应当失败")
	}
}

// TestProxyForModes 代理优先级：应用设置 > 环境变量 > 系统 > 直连。
func TestProxyForModes(t *testing.T) {
	host, _ := url.Parse("https://www.lightnovel.fun/")

	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1111")
	t.Setenv("NO_PROXY", "")
	Configure(Config{})
	if r := ProxyFor(host); r.Proxy == nil || r.Proxy.Host != "127.0.0.1:1111" {
		t.Fatalf("环境变量代理未被采用: %+v", r)
	}

	t.Setenv("NO_PROXY", "www.lightnovel.fun")
	if r := ProxyFor(host); r.Proxy != nil {
		t.Fatalf("NO_PROXY 命中后应直连: %+v", r)
	}

	t.Setenv("NO_PROXY", "")
	Configure(Config{Mode: ModeCustom, URL: "http://127.0.0.1:2222"})
	if r := ProxyFor(host); r.Proxy == nil || r.Proxy.Host != "127.0.0.1:2222" {
		t.Fatalf("应用内代理应当优先: %+v", r)
	}

	Configure(Config{Mode: ModeDirect})
	if r := ProxyFor(host); r.Proxy != nil {
		t.Fatalf("强制直连失效: %+v", r)
	}

	Configure(Config{})
}

// TestProxyForLoopback 回环地址永不走代理。
func TestProxyForLoopback(t *testing.T) {
	Configure(Config{Mode: ModeCustom, URL: "http://127.0.0.1:7890"})
	defer Configure(Config{})
	for _, raw := range []string{"http://localhost:1/", "http://127.0.0.1:8080/", "http://[::1]:9/"} {
		u, _ := url.Parse(raw)
		if r := ProxyFor(u); r.Proxy != nil {
			t.Errorf("%s 不应走代理: %+v", raw, r)
		}
	}
}

// TestTransportProxyIsLive 传输层的 Proxy 是函数，切换配置立刻生效。
func TestTransportProxyIsLive(t *testing.T) {
	defer Configure(Config{})
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("NO_PROXY", "")

	tr := Transport()
	req, _ := http.NewRequest("GET", "https://www.lightnovel.fun/", nil)

	Configure(Config{Mode: ModeCustom, URL: "http://127.0.0.1:3333"})
	if p, _ := tr.Proxy(req); p == nil || p.Host != "127.0.0.1:3333" {
		t.Fatalf("切换后代理未生效: %v", p)
	}
	Configure(Config{Mode: ModeDirect})
	if p, _ := tr.Proxy(req); p != nil {
		t.Fatalf("切换直连未生效: %v", p)
	}
	_ = time.Second
}
