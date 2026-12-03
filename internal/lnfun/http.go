// Package lnfun 轻之国度（lightnovel.fun）的 HTTP 与接口封装。
//
// 站点是 Nuxt 3 + Cloudflare，PC 端走同源代理 `/api/pc-proxy/api/...`，
// 代理本身不加签名（签名只在服务端 → 后端的内部调用上）。
//
// 关键结论（实测）：
//   - 不需要 TLS 伪装，也不需要 cf_clearance；
//   - 需要 `Accept-Language`（缺了会拿到英文/空内容）；
//   - `/api/pc-proxy/api/*` 全部 GET/POST 直连可用；
//   - 只有 `/api/bff/*`（不带 pc-proxy）会 404，所以要带前缀。
package lnfun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"lnfdler/internal/netx"
)

// Host 站点根。
const Host = "https://www.lightnovel.fun"

// UA 固定 UA。
const UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Client HTTP 客户端。
type Client struct {
	hc          *http.Client
	mu          sync.RWMutex
	securityKey string
}

// New 创建客户端。
//
// 传输层由 internal/netx 提供：代理按「应用设置 > 环境变量 > Windows 系统代理」
// 解析，因此用户只要在 Clash 里打开系统代理，无论设没设 HTTPS_PROXY、
// 开没开 TUN 虚拟网卡都能连通。
func New() *Client {
	return &Client{hc: netx.NewClient(60 * time.Second)}
}

// SetSecurityKey 设置登录密钥（"hash:uid:0"）。
func (c *Client) SetSecurityKey(sk string) {
	c.mu.Lock()
	c.securityKey = strings.TrimSpace(sk)
	c.mu.Unlock()
}

// SecurityKey 当前密钥。
func (c *Client) SecurityKey() string {
	c.mu.RLock()
	sk := c.securityKey
	c.mu.RUnlock()
	return sk
}

// Resp 统一响应。
type Resp struct {
	Code    int             `json:"code"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}

// APIError 接口错误。
type APIError struct {
	Path string
	Code int
	Msg  string
}

func (e *APIError) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf("%s: %s (code %d)", e.Path, e.Msg, e.Code)
	}
	return fmt.Sprintf("%s 返回 code %d", e.Path, e.Code)
}

// bffURL 拼 PC 代理路径。
func bffURL(path string) string { return Host + "/api/pc-proxy/api/bff/" + path }

// ncrURL 拼 new-content-read 路径。
func ncrURL(path string) string { return Host + "/api/pc-proxy/api/new-content-read/" + path }

// Post 发 JSON 请求。
func (c *Client) Post(ctx context.Context, rawurl string, body map[string]any) (*Resp, error) {
	if body == nil {
		body = map[string]any{}
	}
	raw, _ := json.Marshal(body)
	resp, data, err := c.do(ctx, http.MethodPost, rawurl, bytes.NewReader(raw), map[string]string{
		"Accept":       "application/json",
		"Content-Type": "application/json",
		"Origin":       Host,
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var r Resp
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("响应不是 JSON")
	}
	return &r, nil
}

// GetHTML 取页面。
func (c *Client) GetHTML(ctx context.Context, rawurl string) (string, error) {
	resp, b, err := c.do(ctx, http.MethodGet, rawurl, nil, map[string]string{
		"Accept": "text/html,application/xhtml+xml",
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return string(b), nil
}

// GetBinary 取图片。
func (c *Client) GetBinary(ctx context.Context, rawurl, referer string) ([]byte, string, error) {
	head := map[string]string{"Accept": "image/avif,image/webp,image/*,*/*;q=0.8"}
	if referer != "" {
		head["Referer"] = referer
	}
	resp, b, err := c.do(ctx, http.MethodGet, rawurl, nil, head)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return b, resp.Header.Get("Content-Type"), nil
}

// do 执行一次请求，并对可恢复的连接故障重试。
//
// 站点在 Cloudflare 后面，直连时 TLS 握手中途会被 RST（wsarecv 10054 / EOF）。
// 这类错误与“服务端确实拒绝”无法在传输层区分，所以统一给两次重试：
// 代理层短暂失败（启动瞬间、节点切换）是常见情形，重试能自愈。
func (c *Client) do(ctx context.Context, method, rawurl string, body io.Reader, header map[string]string) (*http.Response, []byte, error) {
	var seek io.Seeker
	if s, ok := body.(io.Seeker); ok {
		seek = s
	}

	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 {
			if seek != nil {
				if _, err := seek.Seek(0, io.SeekStart); err != nil {
					return nil, nil, err
				}
			}
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-time.After(time.Duration(attempt-1) * 600 * time.Millisecond):
			}
		}

		req, err := http.NewRequestWithContext(ctx, method, rawurl, body)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("User-Agent", UA)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		if _, ok := header["Referer"]; !ok {
			req.Header.Set("Referer", Host+"/")
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}

		resp, err := c.hc.Do(req)
		if err != nil {
			lastErr = err
			if !isTransient(err) {
				return nil, nil, wrapNetErr(err)
			}
			continue
		}
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			resp.Body.Close()
			lastErr = err
			if !isTransient(err) {
				return nil, nil, wrapNetErr(err)
			}
			continue
		}
		return resp, data, nil
	}
	return nil, nil, wrapNetErr(lastErr)
}

// isTransient 连接被重置、对端提前关闭、超时都属于可重试故障。
func isTransient(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE) || errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := err.Error()
	for _, kw := range []string{
		"wsarecv", "wsasend", "forcibly closed", "connection reset",
		"unexpected EOF", "broken pipe", "i/o timeout", "TLS handshake timeout",
	} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}

// wrapNetErr 把底层错误翻译成用户能直接照做的提示。
func wrapNetErr(err error) error {
	if err == nil {
		return nil
	}
	if !isTransient(err) {
		return err
	}
	target, _ := url.Parse(Host)
	resolved := netx.ProxyFor(target)
	if resolved.Proxy == nil {
		return fmt.Errorf("无法连接轻之国度（当前%s，直连被 Cloudflare 重置）：请打开代理软件的「系统代理」开关，或设置环境变量 HTTPS_PROXY=http://127.0.0.1:7890。原始错误：%v", resolved.Source, err)
	}
	return fmt.Errorf("无法连接轻之国度（经%s %s）：请确认代理软件正在运行。原始错误：%v", resolved.Source, resolved.Proxy.Redacted(), err)
}

// QueryEscape URL 编码。
func QueryEscape(s string) string { return url.QueryEscape(s) }

// BffURL PC 代理的 bff 接口地址。
func BffURL(path string) string { return bffURL(path) }

// NcrURL PC 代理的 new-content-read 接口地址。
func NcrURL(path string) string { return ncrURL(path) }

// LoggedIn 是否持有会话密钥。
func (c *Client) LoggedIn() bool { return c.SecurityKey() != "" }
