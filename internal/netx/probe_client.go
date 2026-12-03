package netx

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"time"
)

// httpClient 自检专用客户端：短超时、不跟随重定向、不复用连接。
type httpClient struct{}

// head 发一次 GET，只关心状态码。GET 而非 HEAD，因为站点对 HEAD 支持不稳定。
func (httpClient) head(ctx context.Context, target string) (int, error) {
	u, err := url.Parse(target)
	if err != nil {
		return 0, err
	}
	resolved := ProxyFor(u)

	dialer := &net.Dialer{Timeout: 8 * time.Second}
	tr := &http.Transport{
		Proxy:               func(*http.Request) (*url.URL, error) { return resolved.Proxy, nil },
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: 8 * time.Second,
		DisableKeepAlives:   true,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "lnfdler/netcheck")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
