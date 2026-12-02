package store

import (
	"testing"
	"time"
)

func resetAccount() {
	accMu.Lock()
	accVal, accOK = nil, false
	accMu.Unlock()
	acMu.Lock()
	acV, acOK = AccountCache{}, false
	acMu.Unlock()
}

func TestAccountRoundTrip(t *testing.T) {
	fresh(t)
	resetAccount()
	if GetAccount() != nil {
		t.Fatal("初始应未登录")
	}
	PutAccount(Account{UID: 123, Nickname: "测试", SecurityKey: "hash:123:0"})
	a := GetAccount()
	if a == nil || a.Nickname != "测试" || a.SecurityKey != "hash:123:0" {
		t.Fatalf("账号错误: %+v", a)
	}
	if SecurityKey() != "hash:123:0" {
		t.Error("SecurityKey 不一致")
	}
	resetAccount()
	if GetAccount() == nil {
		t.Error("未从磁盘恢复")
	}
	ClearAccount()
	if GetAccount() != nil {
		t.Error("退出登录失败")
	}
}

func TestAccountCache(t *testing.T) {
	fresh(t)
	resetAccount()
	PutAccountCache(AccountCache{
		Shelf:   []ShelfBook{{ID: "1", Title: "A"}},
		History: []ShelfBook{{ID: "2", Title: "B"}},
	})
	c := GetAccountCache()
	if len(c.Shelf) != 1 || len(c.History) != 1 {
		t.Fatalf("缓存错误: %+v", c)
	}
	if c.SyncedAt.IsZero() {
		t.Error("同步时间未写入")
	}
	resetAccount()
	if len(GetAccountCache().Shelf) != 1 {
		t.Error("未从磁盘恢复")
	}
}

func TestUnreadCache(t *testing.T) {
	fresh(t)
	if GetUnread().All != 0 {
		t.Fatal("初始应为 0")
	}
	PutUnread(UnreadCache{All: 6, DM: 6})
	u := GetUnread()
	if u.All != 6 || u.DM != 6 {
		t.Errorf("未读缓存错误: %+v", u)
	}
	if u.At.IsZero() {
		t.Error("时间未写入")
	}
	_ = time.Now
}
