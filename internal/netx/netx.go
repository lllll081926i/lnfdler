// Package netx 统一出站网络：代理解析、传输层与连通性诊断。
//
// 为什么需要这一层（实测结论，2026-12）：
//
//	www.lightnovel.fun 挂在 Cloudflare 后面，直连其 IP 时 TLS 握手中途即被
//	RST（curl 与 Go 表现一致：Recv failure / wsarecv 连接被强制关闭）。
//	本机唯一可用路径是本地代理（Clash Verge，127.0.0.1:7890）。
//
// 原实现只取 http.ProxyFromEnvironment。该函数在 HTTPS_PROXY 未设置时一律
// 返回 nil（直连），NO_PROXY 只负责"排除"，不会帮忙找代理。于是：
//
//	NO_PROXY 已设（Tailscale 写入）、HTTPS_PROXY 未设 → 恒直连 → 必然 RST。
//
// 打开 Clash 的 TUN 虚拟网卡后，直连流量在网卡层被接管，才"看起来能用"。
// 这与用户观察到的现象完全一致。
//
// 本包的解析顺序（显式 > 环境变量 > 系统设置）：
//
//  1. 用户在应用内显式指定（自定义代理 / 强制直连）；
//  2. HTTPS_PROXY / ALL_PROXY 环境变量，NO_PROXY 为排除表；
//  3. Windows 系统代理（Internet 选项：ProxyEnable + ProxyServer + ProxyOverride，
//     即浏览器实际使用的那份配置）；
//  4. 以上皆无 → 直连。
//
// 因此 Clash 打开"系统代理"时，不依赖任何环境变量与虚拟网卡也能连通。
package netx

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// Mode 代理模式。
type Mode string

const (
	// ModeAuto 环境变量优先，其次系统代理。默认值。
	ModeAuto Mode = "auto"
	// ModeDirect 强制直连。
	ModeDirect Mode = "direct"
	// ModeCustom 使用 URL 指定的代理。
	ModeCustom Mode = "custom"
)

// Config 代理配置。
type Config struct {
	Mode Mode   `json:"mode"`
	URL  string `json:"url"`
}

// Source 各代理来源的说明文案，界面与错误提示共用。
const (
	SourceDirect   = "直连"
	SourceLoopback = "回环地址直连"
	SourceApp      = "应用内代理设置"
	SourceAppDir   = "应用内设置为直连"
	SourceEnv      = "环境变量"
	SourceSystem   = "系统代理设置"
	SourceFallback = "代理设置无效，已回退直连"
)

// Resolved 一次代理解析结果。
type Resolved struct {
	// Proxy 代理地址；nil 表示直连。
	Proxy *url.URL
	// Source 来源说明，用于界面展示与排错。
	Source string
}

var (
	config atomic.Value

	// ErrBadProxy 自定义代理地址无法解析。
	ErrBadProxy = errors.New("代理地址无效")
)

func init() { config.Store(Config{Mode: ModeAuto}) }

// Configure 设置全局代理配置。空 Mode 视为 ModeAuto。
func Configure(c Config) {
	if c.Mode == "" {
		c.Mode = ModeAuto
	}
	c.URL = strings.TrimSpace(c.URL)
	config.Store(c)
}

// Current 读取当前代理配置。
func Current() Config {
	if v, ok := config.Load().(Config); ok {
		return v
	}
	return Config{Mode: ModeAuto}
}

// ProxyFor 解析目标 URL 应使用的代理。
func ProxyFor(u *url.URL) Resolved {
	if u == nil {
		return Resolved{Source: SourceDirect}
	}
	if isLoopback(u.Hostname()) {
		return Resolved{Source: SourceLoopback}
	}

	switch cfg := Current(); cfg.Mode {
	case ModeDirect:
		return Resolved{Source: SourceAppDir}
	case ModeCustom:
		p, err := parseProxy(cfg.URL)
		if err != nil {
			return Resolved{Source: SourceFallback}
		}
		return Resolved{Proxy: p, Source: SourceApp}
	}

	host := u.Hostname()

	// 环境变量：协议专属优先，其次 ALL_PROXY。
	//
	// 与 curl 一致：显式设置了代理变量时，NO_PROXY 命中即直连，不再回退到
	// 系统代理——否则用户为某些域名排除代理的意图会被系统设置推翻。
	if raw, name := envProxy(u.Scheme); raw != "" {
		if bypassed(os.Getenv("NO_PROXY"), host) || bypassed(os.Getenv("no_proxy"), host) {
			return Resolved{Source: "环境变量 NO_PROXY 排除"}
		}
		if p, err := parseProxy(raw); err == nil {
			return Resolved{Proxy: p, Source: SourceEnv + " " + name}
		}
	}

	// 系统代理：Windows 为 Internet 选项，其它平台无内置通道。
	if p, override := systemProxy(); p != nil && !bypassed(override, host) {
		return Resolved{Proxy: p, Source: SourceSystem}
	}

	return Resolved{Source: SourceDirect}
}

// envProxy 按 curl / Go 的惯例挑选环境变量。
func envProxy(scheme string) (value, name string) {
	names := make([]string, 0, 4)
	switch strings.ToLower(scheme) {
	case "https":
		names = append(names, "HTTPS_PROXY", "https_proxy")
	case "http":
		names = append(names, "HTTP_PROXY", "http_proxy")
	}
	names = append(names, "ALL_PROXY", "all_proxy")
	for _, n := range names {
		if v := strings.TrimSpace(os.Getenv(n)); v != "" {
			return v, n
		}
	}
	return "", ""
}

func parseProxy(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrBadProxy
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, ErrBadProxy
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return u, nil
	}
	// 其它协议（socks4、ftp…）Go 的传输层不支持。
	return nil, ErrBadProxy
}

// bypassed 判断 host 是否命中代理排除表。
//
// 条目以 ; , 空格 分隔，支持 * 通配、.example.com 后缀、CIDR、<local>。
func bypassed(list, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" || strings.TrimSpace(list) == "" {
		return false
	}
	ip := net.ParseIP(host)
	for _, raw := range strings.FieldsFunc(strings.ToLower(list), func(r rune) bool {
		return r == ';' || r == ',' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}) {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		// 去掉 scheme 前缀（形如 http://127.0.0.1）。
		if _, rest, ok := strings.Cut(e, "://"); ok {
			e = rest
		}
		switch {
		case e == "<local>":
			// 无点的主机名视为局域网主机。
			if ip == nil && !strings.Contains(host, ".") {
				return true
			}
		case strings.HasPrefix(e, "<"):
			// <loopback> 等其它占位符由回环判断处理。
			continue
		case strings.Contains(e, "/"):
			if _, n, err := net.ParseCIDR(e); err == nil && ip != nil && n.Contains(ip) {
				return true
			}
		default:
			if h, _, err := net.SplitHostPort(e); err == nil {
				e = h
			}
			e = strings.Trim(e, "[]")
			if strings.HasPrefix(e, ".") {
				e = "*" + e
			}
			if matchGlob(e, host) {
				return true
			}
		}
	}
	return false
}

// matchGlob 通配匹配，* 代表任意字符（含点）。
func matchGlob(pattern, s string) bool {
	before, after, ok := strings.Cut(pattern, "*")
	if !ok {
		return pattern == s
	}
	if !strings.HasPrefix(s, before) {
		return false
	}
	rest := s[len(before):]
	for i := 0; i <= len(rest); i++ {
		if matchGlob(after, rest[i:]) {
			return true
		}
	}
	return false
}

func isLoopback(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// Transport 构造统一传输层：固定 UA 之外的超时、连接池与 HTTP/2 均在此收敛。
//
// Proxy 是函数而非快照，所以用户在设置里切换代理后，下一个请求立即生效，
// 且 Go 的连接池按代理地址分桶，不会把旧代理的空闲连接误用给新代理。
func Transport() *http.Transport {
	return &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			return ProxyFor(req.URL).Proxy, nil
		},
		DialContext: (&net.Dialer{
			Timeout:   12 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   12 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}
}

// NewClient 构造带统一传输层的客户端。
func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: Transport()}
}
