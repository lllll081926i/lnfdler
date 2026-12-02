package lnfun

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 结构化目录与正文接口。
//
//	get-book-volumes      {book_id, page, pageSize}     → 卷列表
//	get-volume-chapters   {volume_id, page, pageSize}   → 章列表（顺序即 chapter_no）
//	get-chapter-detail    {chapter_id}                  → 正文（paragraphs + body_html）
//	get-book-detail       {book_id}                     → 元数据
//	get-book-library-state{security_key, book_id}       → 是否在书架
//
// pageSize 上限 50。

const pageSizeMax = 50

// Volume 卷。
type Volume struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	OriginTitle  string `json:"originTitle"`
	SortIndex    int    `json:"sortIndex"`
	ChapterCount int    `json:"chapterCount"`
}

// Chapter 章。
type Chapter struct {
	ID       string `json:"id"`
	VolumeID string `json:"volumeId"`
	No       int    `json:"no"`
	Title    string `json:"title"`
	Words    int    `json:"words"`
	Locked   bool   `json:"locked"`
	IsIllust bool   `json:"isIllust"`
}

// Paragraph 正文段落（结构化）。
type Paragraph struct {
	No     int    `json:"no"`
	Kind   string `json:"kind"` // paragraph / image
	Text   string `json:"text"`
	Indent int    `json:"indent"`
}

// ChapterBody 章节正文。
type ChapterBody struct {
	ChapterID  string      `json:"chapterId"`
	Title      string      `json:"title"`
	Volume     string      `json:"volumeTitle"`
	BookID     string      `json:"bookId"`
	Paragraphs []Paragraph `json:"paragraphs"`
	HTML       string      `json:"html"`
	Plain      string      `json:"plain"`
	Prev       string      `json:"prevChapterId"`
	Next       string      `json:"nextChapterId"`
	Locked     bool        `json:"locked"`
}

// BookMeta 书籍元数据。
type BookMeta struct {
	ID          string
	Title       string
	Author      string
	Illustrator string
	Translator  string
	Summary     string
	Cover       string
	Status      string
	Words       int
	Chapters    int
	Volumes     int
	Score       float64
	CreatedAt   string
	UpdatedAt   string
	Tags        []string
}

type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" {
		*f = ""
		return nil
	}
	*f = flexID(s)
	return nil
}
func (f flexID) String() string { return string(f) }

// flexBool 兼容 bool / 0-1 / "0"-"1"。
type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	switch s {
	case "true", "1", "yes":
		*f = true
	default:
		*f = false
	}
	return nil
}

type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" {
		*f = 0
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		*f = 0
		return nil
	}
	*f = flexInt(n)
	return nil
}

func (c *Client) withAuth(body map[string]any) map[string]any {
	if sk := c.SecurityKey(); sk != "" {
		body["security_key"] = sk
	}
	return body
}

// Volumes 拉取全部卷。
func (c *Client) Volumes(ctx context.Context, bookID string) ([]Volume, error) {
	var out []Volume
	for page := 1; page <= 10; page++ {
		r, err := c.Post(ctx, ncrURL("get-book-volumes"), c.withAuth(map[string]any{
			"book_id": bookID, "page": page, "pageSize": pageSizeMax,
		}))
		if err != nil {
			return nil, err
		}
		if r.Code != 0 {
			return nil, &APIError{Path: "get-book-volumes", Code: r.Code}
		}
		var d struct {
			List []struct {
				VolumeID     flexID  `json:"volume_id"`
				Title        string  `json:"title"`
				OriginTitle  string  `json:"origin_title"`
				SortIndex    flexInt `json:"sort_index"`
				ChapterCount flexInt `json:"chapter_count"`
			} `json:"list"`
			Pagination struct {
				Total int `json:"total"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(r.Data, &d); err != nil {
			return nil, fmt.Errorf("卷列表无法解析")
		}
		for _, v := range d.List {
			out = append(out, Volume{
				ID: v.VolumeID.String(), Title: v.Title, OriginTitle: v.OriginTitle,
				SortIndex: int(v.SortIndex), ChapterCount: int(v.ChapterCount),
			})
		}
		if len(d.List) < pageSizeMax || len(out) >= d.Pagination.Total {
			break
		}
	}
	return out, nil
}

// Chapters 拉取某卷全部章节。
func (c *Client) Chapters(ctx context.Context, volumeID string) ([]Chapter, error) {
	var out []Chapter
	for page := 1; page <= 20; page++ {
		r, err := c.Post(ctx, ncrURL("get-volume-chapters"), c.withAuth(map[string]any{
			"volume_id": volumeID, "page": page, "pageSize": pageSizeMax,
		}))
		if err != nil {
			return nil, err
		}
		if r.Code != 0 {
			return nil, &APIError{Path: "get-volume-chapters", Code: r.Code}
		}
		var d struct {
			List []struct {
				ChapterID flexID   `json:"chapter_id"`
				VolumeID  flexID   `json:"volume_id"`
				ChapterNo flexInt  `json:"chapter_no"`
				Title     string   `json:"title"`
				WordCount flexInt  `json:"word_count"`
				Locked    flexBool `json:"locked"`
			} `json:"list"`
			Pagination struct {
				Total int `json:"total"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(r.Data, &d); err != nil {
			return nil, fmt.Errorf("章列表无法解析")
		}
		for _, ch := range d.List {
			t := strings.TrimSpace(ch.Title)
			out = append(out, Chapter{
				ID: ch.ChapterID.String(), VolumeID: ch.VolumeID.String(),
				No: int(ch.ChapterNo), Title: t, Words: int(ch.WordCount),
				Locked: bool(ch.Locked), IsIllust: isIllust(t),
			})
		}
		if len(d.List) < pageSizeMax || len(out) >= d.Pagination.Total {
			break
		}
	}
	return out, nil
}

var (
	reResTag   = regexp.MustCompile(`\[res\](\d+),(\d+)\[/res\]`)
	reImgSrc   = regexp.MustCompile(`<img[^>]*src="([^"]+)"[^>]*>`)
	reImgSize  = regexp.MustCompile(`img-width="(\d+)"\s+img-height="(\d+)"`)
	rePBlock   = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	reTagStrip = regexp.MustCompile(`<[^>]+>`)
)

// ChapterDetail 拉取正文（已登录时携带 security_key 解锁会员/登录可读章节）。
func (c *Client) ChapterDetail(ctx context.Context, chapterID string) (*ChapterBody, error) {
	r, err := c.Post(ctx, ncrURL("get-chapter-detail"), c.withAuth(map[string]any{"chapter_id": chapterID}))
	if err != nil {
		return nil, err
	}
	if r.Code != 0 {
		return nil, &APIError{Path: "get-chapter-detail", Code: r.Code}
	}
	var d struct {
		ChapterID   flexID   `json:"chapter_id"`
		Title       string   `json:"title"`
		VolumeTitle string   `json:"volume_title"`
		BookID      flexID   `json:"book_id"`
		Locked      flexBool `json:"locked"`
		Navigation  struct {
			Prev navRef `json:"prev_chapter"`
			Next navRef `json:"next_chapter"`
		} `json:"navigation"`
		Body struct {
			Paragraphs []struct {
				No          flexInt `json:"paragraph_no"`
				BlockType   string  `json:"block_type"`
				Text        string  `json:"text"`
				FirstIndent flexInt `json:"first_line_indent"`
			} `json:"paragraphs"`
			BodyHTML string `json:"body_html"`
			BodyText string `json:"body_text"`
		} `json:"body_snapshot"`
	}
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return nil, fmt.Errorf("章节数据无法解析")
	}
	out := &ChapterBody{
		ChapterID: d.ChapterID.String(),
		Title:     d.Title,
		Volume:    d.VolumeTitle,
		BookID:    d.BookID.String(),
		HTML:      d.Body.BodyHTML,
		Plain:     d.Body.BodyText,
		Locked:    bool(d.Locked),
	}
	for _, p := range d.Body.Paragraphs {
		kind := "p"
		if p.BlockType == "image" {
			kind = "img"
		}
		out.Paragraphs = append(out.Paragraphs, Paragraph{
			No: int(p.No), Kind: kind, Text: p.Text, Indent: int(p.FirstIndent),
		})
	}
	out.Prev = d.Navigation.Prev.ID()
	out.Next = d.Navigation.Next.ID()
	return out, nil
}

// isIllust 判断插图章。
func isIllust(t string) bool {
	for _, kw := range []string{"插图", "插畫", "插画", "彩页", "彩圖", "彩图", "扉页", "扉頁", "图集"} {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

// navRef 导航引用：空时站点给 []，非空时给对象。
type navRef struct {
	ChapterID flexID `json:"chapter_id"`
	Title     string `json:"title"`
}

// UnmarshalJSON 容忍 [] 与 {} 两种形态。
func (n *navRef) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "[]" || s == "null" {
		return nil
	}
	type raw navRef
	var r raw
	if err := json.Unmarshal(b, &r); err != nil {
		return nil // 结构不符时按空处理，不阻断整章解析
	}
	*n = navRef(r)
	return nil
}

// ID 章节 id（空表示没有）。
func (n navRef) ID() string { return n.ChapterID.String() }

// BookDetail 拉取书籍元数据。
func (c *Client) BookDetail(ctx context.Context, bookID string) (*BookMeta, error) {
	r, err := c.Post(ctx, ncrURL("get-book-detail"), c.withAuth(map[string]any{"book_id": bookID}))
	if err != nil {
		return nil, err
	}
	if r.Code != 0 {
		return nil, &APIError{Path: "get-book-detail", Code: r.Code}
	}
	var d struct {
		BookID       flexID   `json:"book_id"`
		Title        string   `json:"title"`
		AuthorName   string   `json:"author_name"`
		Illustrator  string   `json:"illustrator_name"`
		Translator   string   `json:"translator_name"`
		Summary      string   `json:"summary"`
		CoverURL     string   `json:"cover_url"`
		Status       flexInt  `json:"status"`
		WordCount    flexInt  `json:"word_count"`
		ChapterCount flexInt  `json:"chapter_count"`
		VolumeCount  flexInt  `json:"volume_count"`
		RatingScore  float64  `json:"rating_score"`
		CreatedAt    string   `json:"created_at"`
		UpdatedAt    string   `json:"updated_at"`
		Tags         []string `json:"tags"`
		CreditLines  []struct {
			Code string `json:"code"`
			Name string `json:"name"`
		} `json:"credit_lines"`
	}
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return nil, fmt.Errorf("书籍元数据无法解析")
	}
	m := &BookMeta{
		ID: d.BookID.String(), Title: d.Title, Author: d.AuthorName,
		Illustrator: d.Illustrator, Translator: d.Translator,
		Summary: d.Summary, Cover: d.CoverURL,
		Words: int(d.WordCount), Chapters: int(d.ChapterCount), Volumes: int(d.VolumeCount),
		Score: d.RatingScore, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		Tags: d.Tags,
	}
	if m.Translator == "" {
		for _, cl := range d.CreditLines {
			if cl.Code == "translator" && cl.Name != "" {
				m.Translator = cl.Name
				break
			}
		}
	}
	switch int(d.Status) {
	case 1:
		m.Status = "连载中"
	case 2:
		m.Status = "已完结"
	}
	return m, nil
}
