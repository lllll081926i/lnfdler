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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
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
func New() *Client {
	return &Client{
		hc: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawurl, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", Host)
	req.Header.Set("Referer", Host+"/")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Referer", Host+"/")
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return string(b), nil
}

// GetBinary 取图片。
func (c *Client) GetBinary(ctx context.Context, rawurl, referer string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Accept", "image/avif,image/webp,image/*,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return b, resp.Header.Get("Content-Type"), nil
}

// QueryEscape URL 编码。
func QueryEscape(s string) string { return url.QueryEscape(s) }

// BffURL PC 代理的 bff 接口地址。
func BffURL(path string) string { return bffURL(path) }

// NcrURL PC 代理的 new-content-read 接口地址。
func NcrURL(path string) string { return ncrURL(path) }

// LoggedIn 是否持有会话密钥。
func (c *Client) LoggedIn() bool { return c.SecurityKey() != "" }
