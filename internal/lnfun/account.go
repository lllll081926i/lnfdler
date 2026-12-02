package lnfun

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// 账号相关接口（全部需要 security_key，且**放在 JSON body 里**）。
//
//	登录      POST bff/auth-password-login-v1   {username, password}
//	会话      POST bff/auth-session-v1          {security_key}
//	资料      POST bff/my-profile-v1            {security_key}
//	书架      POST bff/bookshelf-v1             {security_key, page, pageSize}
//	历史      POST bff/history-v1               {security_key, page, pageSize}
//	收藏切换  POST new-content-read/toggle-book-shelf {security_key, book_id, action: add|remove, source: pc_web}
//	书架状态  POST new-content-read/get-book-library-state {security_key, book_id}
//	未读      POST bff/message-unread-v1        {security_key}
//	站内信    POST bff/message-system-v1        {security_key, page(0基), page_size}
//	回复/提及 POST bff/message-replies-v1       {security_key, page, page_size, filter?}
//	点赞      POST bff/message-likes-v1         {security_key, page, page_size}
//	新粉丝    POST bff/message-fans-v1          {security_key, page, page_size}
//	私信会话  POST bff/dm-conversations-v1      {security_key, page, page_size}
//	私信消息  POST bff/dm-messages-v1           {security_key, conversation_id, page, page_size}
//	标记已读  POST bff/message-mark-read-v1     {security_key, scope, ts, nonce}
//
// 注意 toggle-book-shelf 的 action 是显式 add/remove，不是「切换」——
// 服务端在缺省 action 时会自己翻转，容易和本地状态打架。

// LoginError 登录失败。
type LoginError struct {
	Code int
	Msg  string
}

func (e *LoginError) Error() string { return e.Msg }

// ErrNoSession 未登录。
var ErrNoSession = fmt.Errorf("未登录轻之国度账号")

// LoginResult 登录结果。
type LoginResult struct {
	SecurityKey string
	UID         int64
	Nickname    string
	Avatar      string
}

// Login 登录。
func (c *Client) Login(ctx context.Context, username, password string) (*LoginResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, &LoginError{3, "账号和密码都不能为空"}
	}
	r, err := c.Post(ctx, bffURL("auth-password-login-v1"), map[string]any{
		"username": username, "password": password,
	})
	if err != nil {
		return nil, err
	}
	switch r.Code {
	case 0:
	case 2:
		return nil, &LoginError{2, "密码错误"}
	case 1001:
		return nil, &LoginError{1001, "账号不存在"}
	case 3:
		if msg := firstFieldError(r.Data); msg != "" {
			return nil, &LoginError{3, msg}
		}
		return nil, &LoginError{3, "账号或密码格式不正确"}
	default:
		msg := r.Message
		if msg == "" {
			msg = fmt.Sprintf("登录失败（code %d）", r.Code)
		}
		return nil, &LoginError{r.Code, msg}
	}
	var data struct {
		Auth struct {
			SecurityKey string `json:"security_key"`
			UID         int64  `json:"uid"`
		} `json:"auth"`
		User struct {
			UID      int64  `json:"uid"`
			Nickname string `json:"nickname"`
			Avatar   string `json:"avatar"`
		} `json:"user"`
	}
	if err := json.Unmarshal(r.Data, &data); err != nil {
		return nil, &LoginError{0, "登录成功但返回格式异常"}
	}
	sk := strings.TrimSpace(data.Auth.SecurityKey)
	if sk == "" {
		return nil, &LoginError{0, "登录成功但没有拿到会话密钥"}
	}
	c.SetSecurityKey(sk)
	out := &LoginResult{
		SecurityKey: sk, UID: data.Auth.UID,
		Nickname: data.User.Nickname, Avatar: data.User.Avatar,
	}
	if out.UID == 0 {
		out.UID = data.User.UID
	}
	return out, nil
}

func firstFieldError(raw json.RawMessage) string {
	var m map[string][]string
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, msgs := range m {
		if len(msgs) > 0 {
			return msgs[0]
		}
	}
	return ""
}

// Profile 用户资料。
type Profile struct {
	UID       int64  `json:"uid"`
	Nickname  string `json:"nickname"`
	Avatar    string `json:"avatar"`
	Sign      string `json:"sign"`
	Level     int    `json:"level"`
	LevelName string `json:"levelName"`
	Exp       int    `json:"exp"`
	NextExp   int    `json:"nextExp"`
	Coin      int    `json:"coin"`
	Balance   int    `json:"balance"`
	Followers int    `json:"followers"`
	Following int    `json:"following"`
	PostCount int    `json:"postCount"`
	Articles  int    `json:"articles"`
}

// FetchProfile 拉资料。
func (c *Client) FetchProfile(ctx context.Context) (*Profile, error) {
	if !c.LoggedIn() {
		return nil, ErrNoSession
	}
	r, err := c.Post(ctx, bffURL("my-profile-v1"), map[string]any{"security_key": c.SecurityKey()})
	if err != nil {
		return nil, err
	}
	if r.Code == 8 {
		return nil, ErrNoSession
	}
	if r.Code != 0 {
		return nil, &APIError{Path: "my-profile-v1", Code: r.Code}
	}
	var d struct {
		Profile struct {
			UID       int64  `json:"uid"`
			Nickname  string `json:"nickname"`
			Avatar    string `json:"avatar"`
			Sign      string `json:"sign"`
			Level     int    `json:"level"`
			LevelName string `json:"level_name"`
			Exp       int    `json:"exp"`
			NextExp   int    `json:"next_exp"`
			Coin      int    `json:"coin"`
			Balance   int    `json:"balance"`
			Followers int    `json:"followers"`
			Following int    `json:"following"`
			PostCount int    `json:"post_count"`
			Articles  int    `json:"publish_articles"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return nil, fmt.Errorf("资料无法解析")
	}
	p := d.Profile
	return &Profile{
		UID: p.UID, Nickname: p.Nickname, Avatar: p.Avatar, Sign: p.Sign,
		Level: p.Level, LevelName: p.LevelName, Exp: p.Exp, NextExp: p.NextExp,
		Coin: p.Coin, Balance: p.Balance,
		Followers: p.Followers, Following: p.Following,
		PostCount: p.PostCount, Articles: p.Articles,
	}, nil
}

// SessionInfo 会话。
type SessionInfo struct {
	LoggedIn bool
	UID      int64
	Nickname string
}

// FetchSession 校验会话。
func (c *Client) FetchSession(ctx context.Context) (SessionInfo, error) {
	if !c.LoggedIn() {
		return SessionInfo{}, nil
	}
	r, err := c.Post(ctx, bffURL("auth-session-v1"), map[string]any{"security_key": c.SecurityKey()})
	if err != nil {
		return SessionInfo{}, err
	}
	var out SessionInfo
	if r.Code != 0 {
		return out, nil
	}
	var d struct {
		LoggedIn int `json:"logged_in"`
		Auth     struct {
			UID int64 `json:"uid"`
		} `json:"auth"`
		User *struct {
			Nickname string `json:"nickname"`
		} `json:"user"`
	}
	if json.Unmarshal(r.Data, &d) == nil && d.LoggedIn == 1 {
		out.LoggedIn = true
		out.UID = d.Auth.UID
		if d.User != nil {
			out.Nickname = d.User.Nickname
		}
	}
	return out, nil
}

// Logout 退出（只清本地密钥）。
func (c *Client) Logout(ctx context.Context) error {
	c.SetSecurityKey("")
	return nil
}

// ---- 书架 ----

// ShelfEntry 书架/历史条目。
type ShelfEntry struct {
	BookID    string
	Title     string
	Author    string
	Cover     string
	Status    string
	Words     int
	Chapters  int
	UpdatedAt string
	// 历史专用
	LastReadChapterID    string
	LastReadChapterTitle string
	UnreadCount          int
}

type shelfListResp struct {
	List []struct {
		BookID            flexID  `json:"book_id"`
		Title             string  `json:"title"`
		AuthorName        string  `json:"author_name"`
		CoverURL          string  `json:"cover_url"`
		Status            flexInt `json:"status"`
		WordCount         flexInt `json:"word_count"`
		ChapterCount      flexInt `json:"chapter_count"`
		UpdatedAt         string  `json:"updated_at"`
		LastReadChapterID flexID  `json:"last_read_chapter_id"`
		LastReadChTitle   string  `json:"last_read_chapter_title"`
		UnreadCount       flexInt `json:"unread_chapter_count"`
	} `json:"list"`
	Pagination struct {
		Total int `json:"total"`
	} `json:"pagination"`
}

func entriesFrom(d shelfListResp) []ShelfEntry {
	out := make([]ShelfEntry, 0, len(d.List))
	for _, x := range d.List {
		id := x.BookID.String()
		if id == "" || x.Title == "" {
			continue
		}
		status := ""
		switch int(x.Status) {
		case 1:
			status = "连载中"
		case 2:
			status = "已完结"
		}
		out = append(out, ShelfEntry{
			BookID: id, Title: x.Title, Author: x.AuthorName,
			Cover: x.CoverURL, Status: status,
			Words: int(x.WordCount), Chapters: int(x.ChapterCount),
			UpdatedAt:            x.UpdatedAt,
			LastReadChapterID:    x.LastReadChapterID.String(),
			LastReadChapterTitle: x.LastReadChTitle,
			UnreadCount:          int(x.UnreadCount),
		})
	}
	return out
}

// FetchShelf 拉书架（分页到底）。
func (c *Client) FetchShelf(ctx context.Context) ([]ShelfEntry, error) {
	return c.fetchList(ctx, "bookshelf-v1")
}

// FetchHistory 拉阅读历史。
func (c *Client) FetchHistory(ctx context.Context) ([]ShelfEntry, error) {
	return c.fetchList(ctx, "history-v1")
}

func (c *Client) fetchList(ctx context.Context, path string) ([]ShelfEntry, error) {
	if !c.LoggedIn() {
		return nil, ErrNoSession
	}
	var out []ShelfEntry
	for page := 1; page <= 40; page++ {
		r, err := c.Post(ctx, bffURL(path), map[string]any{
			"security_key": c.SecurityKey(), "page": page, "pageSize": 50,
		})
		if err != nil {
			return nil, err
		}
		if r.Code == 8 {
			return nil, ErrNoSession
		}
		if r.Code != 0 {
			return nil, &APIError{Path: path, Code: r.Code}
		}
		var d shelfListResp
		if err := json.Unmarshal(r.Data, &d); err != nil {
			return nil, fmt.Errorf("%s 数据无法解析", path)
		}
		out = append(out, entriesFrom(d)...)
		if len(d.List) < 50 || len(out) >= d.Pagination.Total {
			break
		}
	}
	return out, nil
}

// SetShelf 收藏 / 取消收藏（显式 action）。
func (c *Client) SetShelf(ctx context.Context, bookID string, want bool) error {
	if !c.LoggedIn() {
		return ErrNoSession
	}
	action := "remove"
	if want {
		action = "add"
	}
	r, err := c.Post(ctx, ncrURL("toggle-book-shelf"), map[string]any{
		"security_key": c.SecurityKey(),
		"book_id":      bookID,
		"action":       action,
		"source":       "pc_web",
	})
	if err != nil {
		return err
	}
	if r.Code != 0 {
		return &APIError{Path: "toggle-book-shelf", Code: r.Code}
	}
	return nil
}

// InShelf 查询是否已收藏。
func (c *Client) InShelf(ctx context.Context, bookID string) (bool, error) {
	if !c.LoggedIn() {
		return false, ErrNoSession
	}
	r, err := c.Post(ctx, ncrURL("get-book-library-state"), map[string]any{
		"security_key": c.SecurityKey(), "book_id": bookID,
	})
	if err != nil {
		return false, err
	}
	if r.Code != 0 {
		return false, &APIError{Path: "get-book-library-state", Code: r.Code}
	}
	var d struct {
		InShelf flexInt `json:"in_shelf"`
	}
	_ = json.Unmarshal(r.Data, &d)
	return int(d.InShelf) == 1, nil
}

// ---- 消息 ----

// Unread 未读数。
type Unread struct {
	All     int `json:"all"`
	Reply   int `json:"reply"`
	Mention int `json:"mention"`
	Like    int `json:"like"`
	System  int `json:"system"`
	DM      int `json:"dm"`
	Fan     int `json:"fan"`
}

// FetchUnread 拉未读数。
func (c *Client) FetchUnread(ctx context.Context) (Unread, error) {
	var out Unread
	if !c.LoggedIn() {
		return out, nil
	}
	r, err := c.Post(ctx, bffURL("message-unread-v1"), map[string]any{"security_key": c.SecurityKey()})
	if err != nil {
		return out, err
	}
	if r.Code != 0 {
		return out, nil
	}
	var d struct {
		UnreadCount  flexInt `json:"unread_count"`
		ReplyCount   flexInt `json:"reply_count"`
		MentionCount flexInt `json:"mention_count"`
		LikeCount    flexInt `json:"like_count"`
		SystemCount  flexInt `json:"system_count"`
		DMCount      flexInt `json:"dm_count"`
		FanCount     flexInt `json:"fan_count"`
	}
	_ = json.Unmarshal(r.Data, &d)
	out = Unread{
		All: int(d.UnreadCount), Reply: int(d.ReplyCount), Mention: int(d.MentionCount),
		Like: int(d.LikeCount), System: int(d.SystemCount), DM: int(d.DMCount), Fan: int(d.FanCount),
	}
	return out, nil
}

// Message 一条消息。
type Message struct {
	ID      string
	Kind    string // system / reply / like / fan / dm
	Title   string
	Content string
	From    string
	At      string
	Unread  bool
}

// FetchMessages 拉某类消息。
func (c *Client) FetchMessages(ctx context.Context, kind string, page int) ([]Message, int, error) {
	if !c.LoggedIn() {
		return nil, 0, ErrNoSession
	}
	if page < 1 {
		page = 1
	}
	path := "message-system-v1"
	switch kind {
	case "reply", "mention":
		path = "message-replies-v1"
	case "like":
		path = "message-likes-v1"
	case "fan":
		path = "message-fans-v1"
	}
	body := map[string]any{
		"security_key": c.SecurityKey(),
		"page":         page - 1,
		"page_size":    20,
	}
	if kind == "mention" {
		body["filter"] = "mention"
	}
	r, err := c.Post(ctx, bffURL(path), body)
	if err != nil {
		return nil, 0, err
	}
	if r.Code != 0 {
		return nil, 0, &APIError{Path: path, Code: r.Code}
	}
	var d struct {
		List []struct {
			MessageID flexID  `json:"message_id"`
			Type      string  `json:"type"`
			Title     string  `json:"title"`
			Content   string  `json:"content"`
			Summary   string  `json:"summary"`
			Body      string  `json:"body"`
			Unread    flexInt `json:"unread"`
			CreatedAt string  `json:"created_at"`
			Time      string  `json:"time"`
			Sender    optUser `json:"sender"`
			User      optUser `json:"user"`
		} `json:"list"`
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return nil, 0, fmt.Errorf("消息无法解析")
	}
	var out []Message
	for _, m := range d.List {
		from := m.Sender.Nickname
		if from == "" {
			from = m.User.Nickname
		}
		body := m.Content
		if body == "" {
			body = m.Summary
		}
		if body == "" {
			body = m.Body
		}
		at := m.CreatedAt
		if at == "" {
			at = m.Time
		}
		out = append(out, Message{
			ID: m.MessageID.String(), Kind: kind, Title: m.Title,
			Content: body, From: from, At: at,
			Unread: int(m.Unread) != 0,
		})
	}
	return out, d.Pagination.Total, nil
}

// MarkAllRead 全部标记已读。
func (c *Client) MarkAllRead(ctx context.Context) error {
	if !c.LoggedIn() {
		return ErrNoSession
	}
	body := map[string]any{
		"security_key": c.SecurityKey(),
		"scope":        "all",
		"ts":           time.Now().Unix(),
		"nonce":        fmt.Sprintf("%d", time.Now().UnixNano()),
	}
	r, err := c.Post(ctx, bffURL("message-mark-read-v1"), body)
	if err != nil {
		return err
	}
	if r.Code != 0 {
		return &APIError{Path: "message-mark-read-v1", Code: r.Code}
	}
	return nil
}

// optUser 容忍站点把 sender/user 给成 [] 或 {} 或对象的多种形态。
type optUser struct {
	Nickname string `json:"nickname"`
	UID      flexID `json:"uid"`
}

// UnmarshalJSON 空数组 / null 一律当空处理，不让整条消息解析失败。
func (o *optUser) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "[]" || s == "null" || s == "{}" {
		return nil
	}
	type raw optUser
	var r raw
	if err := json.Unmarshal(b, &r); err != nil {
		return nil // 结构不符按空处理
	}
	*o = optUser(r)
	return nil
}
