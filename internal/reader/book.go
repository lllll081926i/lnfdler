// Package reader 书籍内容模型、下载缓存与 EPUB 导出。
package reader

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"lnfdler/internal/store"
)

// Para 正文段落。
type Para struct {
	// Kind: p 段落 / img 插图
	Kind string `json:"k"`
	Text string `json:"t,omitempty"`
	// HTML 保留行内标记（ruby/heimu 等）
	HTML string `json:"h,omitempty"`
	// Img 图片引用（Kind=img）
	Img *Pic `json:"img,omitempty"`
}

// Pic 图片。
type Pic struct {
	URL    string `json:"url"`
	Width  int    `json:"w,omitempty"`
	Height int    `json:"h,omitempty"`
	Alt    string `json:"alt,omitempty"`
}

// Chapter 章。
type Chapter struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	No     int    `json:"no"`
	Words  int    `json:"words"`
	Illust bool   `json:"illust,omitempty"`
	Locked bool   `json:"locked,omitempty"`
	// Paras 正文（未下载时为空）
	Paras []Para `json:"paras,omitempty"`
	// Loaded 正文已缓存
	Loaded bool `json:"loaded,omitempty"`
}

// Volume 卷。
type Volume struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Order    int       `json:"order"`
	Chapters []Chapter `json:"chapters"`
}

// Book 一份完整的书（元数据 + 卷 + 已缓存的正文）。
type Book struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Author      string   `json:"author"`
	Illustrator string   `json:"illustrator,omitempty"`
	Translator  string   `json:"translator,omitempty"`
	Cover       string   `json:"cover"`
	Summary     string   `json:"summary"`
	Tags        []string `json:"tags,omitempty"`
	Status      string   `json:"status"`
	Words       int      `json:"words,omitempty"`
	Score       float64  `json:"score,omitempty"`
	CreatedAt   string   `json:"createdAt,omitempty"`
	UpdatedAt   string   `json:"updatedAt,omitempty"`
	URL         string   `json:"url,omitempty"`

	Volumes []Volume `json:"volumes"`

	// SavedAt 缓存时间
	SavedAt time.Time `json:"savedAt,omitempty"`
}

// ChapterCount 总章数。
func (b *Book) ChapterCount() int {
	n := 0
	for _, v := range b.Volumes {
		n += len(v.Chapters)
	}
	return n
}

// LoadedCount 已缓存正文的章数。
func (b *Book) LoadedCount() int {
	n := 0
	for _, v := range b.Volumes {
		for _, ch := range v.Chapters {
			if ch.Loaded {
				n++
			}
		}
	}
	return n
}

// Flat 把卷拉平成章序列，返回 (卷索引, 章索引) → 全局索引。
type FlatEntry struct {
	Vol, Ch  int
	Chapter  Chapter
	VolTitle string
}

// Flat 拉平章节。
func (b *Book) Flat() []FlatEntry {
	var out []FlatEntry
	for vi, v := range b.Volumes {
		for ci, ch := range v.Chapters {
			out = append(out, FlatEntry{Vol: vi, Ch: ci, Chapter: ch, VolTitle: v.Title})
		}
	}
	return out
}

// Cache 书籍缓存（按 id 分文件，含内存存在表避免 UI 逐帧 Stat）。
type Cache struct {
	mu     sync.Mutex
	exists map[string]bool
	probed bool
}

// NewCache 创建缓存。
func NewCache() *Cache { return &Cache{} }

func cachePath(bookID string) string {
	return filepath.Join(store.CacheDir(), "book-"+bookID+".json")
}

func (c *Cache) ensureExistsLocked() {
	if c.probed {
		return
	}
	c.probed = true
	c.exists = map[string]bool{}
	entries, err := os.ReadDir(store.CacheDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if len(name) > 10 && name[:5] == "book-" && name[len(name)-5:] == ".json" {
			c.exists[name[5:len(name)-5]] = true
		}
	}
}

// Load 读缓存。
func (c *Cache) Load(bookID string) (*Book, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, err := os.ReadFile(cachePath(bookID))
	if err != nil {
		return nil, err
	}
	var b Book
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, err
	}
	if c.exists == nil {
		c.exists = map[string]bool{}
	}
	c.exists[bookID] = true
	return &b, nil
}

// Save 写缓存。
func (c *Cache) Save(b *Book) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	b.SavedAt = time.Now()
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(store.CacheDir(), 0o755); err != nil {
		return err
	}
	tmp := cachePath(b.ID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, cachePath(b.ID)); err != nil {
		return err
	}
	c.ensureExistsLocked()
	c.exists[b.ID] = true
	return nil
}

// Exists 是否已缓存（O(1) 内存查找，避免 UI 每帧执行磁盘 os.Stat）。
func (c *Cache) Exists(bookID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureExistsLocked()
	return c.exists[bookID]
}

// Delete 删缓存。
func (c *Cache) Delete(bookID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.exists != nil {
		delete(c.exists, bookID)
	}
	return os.Remove(cachePath(bookID))
}

// CachedBooks 列出已缓存的书籍 id。
func (c *Cache) CachedBooks() []string {
	entries, err := os.ReadDir(store.CacheDir())
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if len(name) > 10 && name[:5] == "book-" && name[len(name)-5:] == ".json" {
			out = append(out, name[5:len(name)-5])
		}
	}
	return out
}

// Summary2 一句话描述。
func (b *Book) Summary2() string {
	return fmt.Sprintf("%d 卷 / %d 章（已缓存 %d 章）", len(b.Volumes), b.ChapterCount(), b.LoadedCount())
}

// Clear 清空所有缓存书籍。
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range c.CachedBooks() {
		_ = os.Remove(cachePath(id))
	}
	c.exists = map[string]bool{}
	c.probed = true
	return nil
}
