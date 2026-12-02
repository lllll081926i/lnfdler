package lnfun

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestAccountLive(t *testing.T) {
	if os.Getenv("LIVE_ACCOUNT") == "" {
		t.Skip("set LIVE_ACCOUNT=1")
	}
	user, pass := os.Getenv("LK_USER"), os.Getenv("LK_PASS")
	if user == "" || pass == "" {
		t.Skip("set LK_USER / LK_PASS")
	}
	c := New()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	res, err := c.Login(ctx, user, pass)
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	t.Logf("登录成功 uid=%d 昵称=%s", res.UID, res.Nickname)

	sess, err := c.FetchSession(ctx)
	if err != nil || !sess.LoggedIn {
		t.Fatalf("会话无效: %v %+v", err, sess)
	}

	p, err := c.FetchProfile(ctx)
	if err != nil {
		t.Fatalf("资料失败: %v", err)
	}
	t.Logf("资料: %s Lv.%d %s 关注 %d 粉丝 %d",
		p.Nickname, p.Level, p.LevelName, p.Following, p.Followers)

	u, err := c.FetchUnread(ctx)
	if err != nil {
		t.Fatalf("未读失败: %v", err)
	}
	t.Logf("未读: 总 %d（系统 %d / 私信 %d / 回复 %d）", u.All, u.System, u.DM, u.Reply)

	// 收藏 → 书架 → 取消
	if err := c.SetShelf(ctx, "1010", true); err != nil {
		t.Fatalf("收藏失败: %v", err)
	}
	shelf, err := c.FetchShelf(ctx)
	if err != nil {
		t.Fatalf("书架失败: %v", err)
	}
	found := false
	for _, e := range shelf {
		if e.BookID == "1010" {
			found = true
			t.Logf("书架里有: %s / %s", e.BookID, e.Title)
		}
	}
	if !found {
		t.Fatalf("收藏后书架里没有该书（共 %d 本）", len(shelf))
	}
	if err := c.SetShelf(ctx, "1010", false); err != nil {
		t.Fatalf("取消收藏失败: %v", err)
	}
	shelf2, _ := c.FetchShelf(ctx)
	if len(shelf2) != len(shelf)-1 {
		t.Logf("取消后书架 %d 本（原 %d）", len(shelf2), len(shelf))
	}

	// 历史
	hist, err := c.FetchHistory(ctx)
	if err != nil {
		t.Fatalf("历史失败: %v", err)
	}
	t.Logf("历史 %d 本", len(hist))
	for i, e := range hist {
		if i < 3 {
			t.Logf("  %s 读到 %q", e.Title, e.LastReadChapterTitle)
		}
	}

	// 系统消息
	msgs, total, err := c.FetchMessages(ctx, "system", 1)
	if err != nil {
		t.Fatalf("消息失败: %v", err)
	}
	t.Logf("系统消息 %d 条（共 %d）", len(msgs), total)
	for i, m := range msgs {
		if i < 2 {
			t.Logf("  [%s] %s", m.At, m.Title)
		}
	}
}
