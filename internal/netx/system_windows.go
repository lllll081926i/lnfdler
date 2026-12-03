//go:build windows

package netx

import (
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Windows 的系统代理来自 Internet 选项（浏览器实际使用的那份）：
//
//	HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings
//	  ProxyEnable    0/1
//	  ProxyServer    "host:port" 或 "http=h:p;https=h:p;socks=h:p"
//	  ProxyOverride  排除表
//
// 这里刻意不解析 PAC（AutoConfigURL）：求值 PAC 需要执行脚本，代价与
// 不确定性都远高于收益。只在 ProxyEnable=1 且 ProxyServer 非空时采用。

const (
	hkeyCurrentUser = 0x80000001
	keyRead         = 0x20019
	regSZ           = 1
	regExpandSZ     = 2
	internetKey     = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	// sysTTL 系统代理设置的缓存时长：用户改设置后最多这么久生效，
	// 避免每个请求都读一次注册表。
	sysTTL = 5 * time.Second
)

type systemProxyConfig struct {
	ProxyEnable   bool
	ProxyServer   string
	ProxyOverride string
}

var sysCache struct {
	sync.Mutex
	cfg systemProxyConfig
	at  time.Time
	ok  bool
}

// systemProxy 返回系统代理地址与排除表；无可用代理时返回 nil。
func systemProxy() (*url.URL, string) {
	cfg := loadSystemProxy()
	if !cfg.ProxyEnable || strings.TrimSpace(cfg.ProxyServer) == "" {
		return nil, ""
	}
	p, err := parseWinProxyList(cfg.ProxyServer, "https")
	if err != nil {
		return nil, ""
	}
	return p, cfg.ProxyOverride
}

func loadSystemProxy() systemProxyConfig {
	sysCache.Lock()
	if sysCache.ok && time.Since(sysCache.at) < sysTTL {
		cfg := sysCache.cfg
		sysCache.Unlock()
		return cfg
	}
	sysCache.Unlock()

	cfg := readSystemProxy()
	sysCache.Lock()
	sysCache.cfg, sysCache.at, sysCache.ok = cfg, time.Now(), true
	sysCache.Unlock()
	return cfg
}

func readSystemProxy() systemProxyConfig {
	var cfg systemProxyConfig
	key, err := regOpen(hkeyCurrentUser, internetKey)
	if err != nil {
		return cfg
	}
	defer regClose(key)

	cfg.ProxyEnable = regDWORD(key, "ProxyEnable") != 0
	cfg.ProxyServer = regString(key, "ProxyServer")
	cfg.ProxyOverride = regString(key, "ProxyOverride")
	return cfg
}

// parseWinProxyList 解析 Internet 选项的 ProxyServer 字段。
//
// 两种写法：
//
//	"host:port"                       所有协议共用
//	"http=h:p;https=h:p;socks=h:p"    按协议，socks 兜底
func parseWinProxyList(list, scheme string) (*url.URL, error) {
	var shared, socks *url.URL
	for _, raw := range strings.FieldsFunc(list, func(r rune) bool {
		return r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}) {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			if shared == nil {
				shared = winProxyEntry(entry, "http")
			}
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case scheme:
			if p := winProxyEntry(value, "http"); p != nil {
				return p, nil
			}
		case "socks":
			if socks == nil {
				socks = winProxyEntry(value, "socks5")
			}
		}
	}
	switch {
	case shared != nil:
		return shared, nil
	case socks != nil:
		return socks, nil
	}
	return nil, ErrBadProxy
}

func winProxyEntry(s, scheme string) *url.URL {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if !strings.Contains(s, "://") {
		s = scheme + "://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return u
	}
	return nil
}

// ---- 注册表读取（advapi32，零外部依赖） ----

var (
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKey  = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryVal = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey = advapi32.NewProc("RegCloseKey")
)

func regOpen(root uintptr, path string) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h syscall.Handle
	r, _, _ := procRegOpenKey.Call(root, uintptr(unsafe.Pointer(p)), 0, keyRead, uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return 0, syscall.Errno(r)
	}
	return h, nil
}

func regClose(h syscall.Handle) {
	if h != 0 {
		_, _, _ = procRegCloseKey.Call(uintptr(h))
	}
}

// regQuery 读取一次性数据。返回原始字节与类型。
func regQuery(h syscall.Handle, name string) ([]byte, uint32, error) {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, 0, err
	}
	var typ uint32
	var size uint32
	// 先探长度。
	r, _, _ := procRegQueryVal.Call(uintptr(h), uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return nil, 0, syscall.Errno(r)
	}
	if size == 0 {
		return nil, typ, nil
	}
	buf := make([]byte, size)
	r, _, _ = procRegQueryVal.Call(uintptr(h), uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return nil, 0, syscall.Errno(r)
	}
	return buf[:size], typ, nil
}

func regString(h syscall.Handle, name string) string {
	buf, typ, err := regQuery(h, name)
	if err != nil || (typ != regSZ && typ != regExpandSZ) || len(buf) < 2 {
		return ""
	}
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), len(buf)/2)
	return syscall.UTF16ToString(u16)
}

func regDWORD(h syscall.Handle, name string) uint32 {
	buf, _, err := regQuery(h, name)
	if err != nil || len(buf) < 4 {
		return 0
	}
	return uint32(buf[0]) | uint32(buf[1])<<8 | uint32(buf[2])<<16 | uint32(buf[3])<<24
}
