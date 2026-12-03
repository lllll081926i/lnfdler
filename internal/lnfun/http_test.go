package lnfun

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestPostRetriesOnReset 连接被重置时会重试，第三次成功即返回成功。
func TestPostRetriesOnReset(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&hits, 1)
		if n < 3 {
			// 模拟对端强制断开：直接关掉底层连接。
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("不支持 Hijack")
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			conn.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
	}))
	defer srv.Close()

	c := New()
	// 本地测试服务器走直连，避免受宿主代理设置影响。
	c.hc.Transport = &http.Transport{Proxy: nil}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := c.Post(ctx, srv.URL, map[string]any{"a": 1})
	if err != nil {
		t.Fatalf("应当重试后成功: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("code = %d", resp.Code)
	}
	if hits != 3 {
		t.Fatalf("请求次数 = %d，期望 3", hits)
	}
}

// TestPostBodyReplayedOnRetry 重试时必须重发同一份请求体。
func TestPostBodyReplayedOnRetry(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 256)
		n, _ := r.Body.Read(buf)
		bodies = append(bodies, string(buf[:n]))
		if len(bodies) == 1 {
			hj := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			conn.Close()
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{}}`))
	}))
	defer srv.Close()

	c := New()
	c.hc.Transport = &http.Transport{Proxy: nil}
	if _, err := c.Post(context.Background(), srv.URL, map[string]any{"k": "v"}); err != nil {
		t.Fatalf("重试失败: %v", err)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] {
		t.Fatalf("请求体未重放: %q", bodies)
	}
}

// TestIsTransient 判定口径。
func TestIsTransient(t *testing.T) {
	yes := []string{
		"read tcp 1.2.3.4:1->5.6.7.8:443: wsarecv: An existing connection was forcibly closed by the remote host.",
		"unexpected EOF",
		"connection reset by peer",
	}
	for _, s := range yes {
		if !isTransient(errStr(s)) {
			t.Errorf("%q 应判定为可重试", s)
		}
	}
	if isTransient(errStr("响应不是 JSON")) {
		t.Error("非网络错误不应重试")
	}
	if isTransient(nil) {
		t.Error("nil 不应重试")
	}
}

type errStr string

func (e errStr) Error() string { return string(e) }

// TestWrapNetErrMentionsProxy 直连失败时提示要打开系统代理。
func TestWrapNetErrMentionsProxy(t *testing.T) {
	err := wrapNetErr(errStr("read tcp 1:2->3:4: wsarecv: An existing connection was forcibly closed by the remote host."))
	if !strings.Contains(err.Error(), "无法连接轻之国度") {
		t.Fatalf("缺少引导文案: %s", err)
	}
}
