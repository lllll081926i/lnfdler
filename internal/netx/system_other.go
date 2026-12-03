//go:build !windows

package netx

import "net/url"

// systemProxy 在非 Windows 平台上没有统一的系统代理读取通道：
// macOS 与 Linux 桌面各自用 CFNetwork / GIO，直接调用需要 cgo 或额外依赖。
// 这些平台按环境变量（HTTPS_PROXY / ALL_PROXY）配置代理即可。
func systemProxy() (*url.URL, string) { return nil, "" }
