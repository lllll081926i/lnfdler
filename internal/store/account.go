package store

import (
	"sync"
	"time"
)

// Account 登录态。
//
// security_key 形如 "hash:uid:0"，是所有账号接口的凭证。
// 它必须放在请求 body 里（不是 cookie、不是 Authorization）。
type Account struct {
	UID         int64     `json:"uid"`
	Nickname    string    `json:"nickname"`
	Avatar      string    `json:"avatar"`
	SecurityKey string    `json:"securityKey"`
	LoginAt     time.Time `json:"loginAt"`
}

const accountFile = "account.json"

var (
	accMu  sync.Mutex
	accVal *Account
	accOK  bool
)

// GetAccount 返回已登录账号；未登录返回 nil。
func GetAccount() *Account {
	accMu.Lock()
	defer accMu.Unlock()
	if accOK {
		if accVal == nil {
			return nil
		}
		c := *accVal
		return &c
	}
	var a Account
	accOK = true
	if Load(accountFile, &a) && a.SecurityKey != "" {
		accVal = &a
		c := a
		return &c
	}
	return nil
}

// PutAccount 保存登录态。
func PutAccount(a Account) {
	accMu.Lock()
	defer accMu.Unlock()
	accOK = true
	a.LoginAt = time.Now()
	c := a
	accVal = &c
	_ = Save(accountFile, a)
}

// ClearAccount 退出登录。
func ClearAccount() {
	accMu.Lock()
	defer accMu.Unlock()
	accOK = true
	accVal = nil
	_ = Save(accountFile, Account{})
}

// SecurityKey 当前会话密钥。
func SecurityKey() string {
	if a := GetAccount(); a != nil {
		return a.SecurityKey
	}
	return ""
}

// ---- 账号同步的缓存 ----

// AccountCache 站点侧的书架/历史镜像（离线也能看）。
type AccountCache struct {
	// Shelf 站点书架
	Shelf []ShelfBook `json:"shelf"`
	// History 站点阅读历史
	History []ShelfBook `json:"history"`
	// SyncedAt 上次同步时间
	SyncedAt time.Time `json:"syncedAt"`
}

const accountCacheFile = "account-data.json"

var (
	acMu sync.Mutex
	acOK bool
	acV  AccountCache
)

// GetAccountCache 读缓存。
func GetAccountCache() AccountCache {
	acMu.Lock()
	defer acMu.Unlock()
	if !acOK {
		_ = Load(accountCacheFile, &acV)
		acOK = true
	}
	return acV
}

// PutAccountCache 写缓存。
func PutAccountCache(c AccountCache) {
	acMu.Lock()
	defer acMu.Unlock()
	acOK = true
	c.SyncedAt = time.Now()
	acV = c
	_ = Save(accountCacheFile, c)
}

// ---- 未读数缓存 ----

// UnreadCache 未读数（启动时先显示上次的值）。
type UnreadCache struct {
	All     int       `json:"all"`
	Reply   int       `json:"reply"`
	Mention int       `json:"mention"`
	Like    int       `json:"like"`
	System  int       `json:"system"`
	DM      int       `json:"dm"`
	Fan     int       `json:"fan"`
	At      time.Time `json:"at"`
}

const unreadFile = "unread.json"

var unreadMu sync.Mutex

// GetUnread 读未读缓存。
func GetUnread() UnreadCache {
	unreadMu.Lock()
	defer unreadMu.Unlock()
	var u UnreadCache
	_ = Load(unreadFile, &u)
	return u
}

// PutUnread 写未读缓存。
func PutUnread(u UnreadCache) {
	unreadMu.Lock()
	defer unreadMu.Unlock()
	u.At = time.Now()
	_ = Save(unreadFile, u)
}
