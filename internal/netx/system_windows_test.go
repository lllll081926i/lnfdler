//go:build windows

package netx

import "testing"

// TestParseWinProxyList 验证 Internet 选项 ProxyServer 字段的两种写法。
// 该函数只在 Windows 构建中存在，因此测试也带同样的平台约束。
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
