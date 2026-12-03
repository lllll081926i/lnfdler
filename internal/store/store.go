// Package store 便携式本地存储：所有数据都在可执行文件旁的 data/ 目录。
//
//	<exe>/data/settings.json   设置
//	<exe>/data/library.json    书库（收藏 + 书架同步）
//	<exe>/data/progress.json   阅读进度（书籍 → 章节 + 章节内比例）
//	<exe>/data/history.json    最近打开
//	<exe>/data/cache/<id>/     已下载的书籍内容（JSON）
//	<exe>/data/covers/         封面缓存
//	<exe>/data/epub/           导出的 EPUB
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	dirOnce sync.Once
	dirVal  string
)

// Dir 数据目录（可执行文件旁 data/，不可写则回退 ~/.lnfdler）。
func Dir() string {
	dirOnce.Do(func() {
		dirVal = portableDir()
		_ = os.MkdirAll(dirVal, 0o755)
		if err := probeWritable(dirVal); err != nil {
			dirVal = fallbackDir()
			_ = os.MkdirAll(dirVal, 0o755)
		}
		for _, sub := range []string{"covers", "cache", "epub"} {
			_ = os.MkdirAll(filepath.Join(dirVal, sub), 0o755)
		}
	})
	return dirVal
}

// SetDir 覆盖目录（测试用）。
func SetDir(d string) {
	dirVal = d
	dirOnce.Do(func() {})
	_ = os.MkdirAll(d, 0o755)
	for _, sub := range []string{"covers", "cache", "epub"} {
		_ = os.MkdirAll(filepath.Join(d, sub), 0o755)
	}
}

func portableDir() string {
	exe, err := os.Executable()
	if err == nil {
		if real, e2 := filepath.EvalSymlinks(exe); e2 == nil {
			exe = real
		}
		return filepath.Join(filepath.Dir(exe), "data")
	}
	wd, _ := os.Getwd()
	return filepath.Join(wd, "data")
}

func fallbackDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, ".lnfdler")
}

func probeWritable(d string) error {
	p := filepath.Join(d, ".write-test")
	if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
		return err
	}
	return os.Remove(p)
}

// CoversDir 封面缓存。
func CoversDir() string { return filepath.Join(Dir(), "covers") }

// CacheDir 书籍内容缓存。
func CacheDir() string { return filepath.Join(Dir(), "cache") }

// EpubDir 默认导出目录。
func EpubDir() string { return filepath.Join(Dir(), "epub") }

var saveMu sync.Mutex

// Save 原子写 JSON。
func Save(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	path := filepath.Join(Dir(), name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// DirStats 统计目录内直接子文件数与总字节数。
func DirStats(dir string) (int, int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	var count int
	var bytes int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil {
			count++
			bytes += info.Size()
		}
	}
	return count, bytes
}

// ClearDirFiles 删除目录内全部文件（保留目录本身）。
func ClearDirFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

// Load 读 JSON；文件不存在返回 false。
func Load(name string, v any) bool {
	data, err := os.ReadFile(filepath.Join(Dir(), name))
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

// ---- 设置 ----

// Settings 应用设置。
type Settings struct {
	DownloadDir   string `json:"downloadDir"`
	SkipImages    bool   `json:"skipImages"`
	Compress      bool   `json:"compress"`
	SplitByVolume bool   `json:"splitByVolume"`
	Concurrency   int    `json:"concurrency"`
	// ThemeMode 外观主题：system / light / dark
	ThemeMode string `json:"themeMode"`
	// FontSize 阅读字号
	FontSize float32 `json:"fontSize"`
	// LineHeight 行距倍数
	LineHeight float32 `json:"lineHeight"`
	// ReaderWidth 正文列宽（520..1040）
	ReaderWidth float32 `json:"readerWidth"`
	// ReaderTheme 阅读主题：light / warm / sepia / green / dark
	ReaderTheme string `json:"readerTheme"`
	// ParaGap 段落间距倍数（字号倍数，0.2..2.0）
	ParaGap float32 `json:"paraGap"`
	// SidePadding 正文左右留白（12..100）
	SidePadding float32 `json:"sidePadding"`
	// NoIndent 禁用段首两字符缩进
	NoIndent bool `json:"noIndent"`
	// LastQuery 上次搜索词
	LastQuery string `json:"lastQuery"`
	// LastWork 上次频道
	LastWork string `json:"lastWork"`
	// LastSort 上次排序
	LastSort string `json:"lastSort"`
	// ProxyMode 代理模式：auto（环境变量/系统代理）/ direct（强制直连）/ custom（自定义）
	ProxyMode string `json:"proxyMode"`
	// ProxyURL 自定义代理地址，形如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080
	ProxyURL string `json:"proxyURL"`
}

const settingsFile = "settings.json"

var (
	setMu  sync.Mutex
	setVal *Settings
)

// Defaults 默认设置。
func Defaults() Settings {
	return Settings{
		DownloadDir: EpubDir(),
		Compress:    true,
		Concurrency: 6,
		ThemeMode:   "system",
		FontSize:    17,
		LineHeight:  1.9,
		ReaderWidth: 720,
		ReaderTheme: "light",
		ParaGap:     0.65,
		SidePadding: 28,
		NoIndent:    false,
		LastWork:    "lightnovel",
		LastSort:    "relevance",
		ProxyMode:   "auto",
	}
}

// GetSettings 读设置。
func GetSettings() Settings {
	setMu.Lock()
	defer setMu.Unlock()
	if setVal != nil {
		return *setVal
	}
	s := Defaults()
	_ = Load(settingsFile, &s)
	if s.DownloadDir == "" {
		s.DownloadDir = EpubDir()
	}
	if s.Concurrency < 1 {
		s.Concurrency = 1
	}
	if s.Concurrency > 12 {
		s.Concurrency = 12
	}
	if s.ThemeMode == "" {
		s.ThemeMode = "system"
	}
	if s.FontSize < 12 || s.FontSize > 32 {
		s.FontSize = 17
	}
	if s.LineHeight < 1.2 || s.LineHeight > 2.8 {
		s.LineHeight = 1.9
	}
	if s.ReaderWidth < 520 || s.ReaderWidth > 1040 {
		s.ReaderWidth = 720
	}
	if s.ReaderTheme == "" {
		s.ReaderTheme = "light"
	}
	if s.ParaGap < 0.2 || s.ParaGap > 2.0 {
		s.ParaGap = 0.65
	}
	if s.SidePadding < 12 || s.SidePadding > 100 {
		s.SidePadding = 28
	}
	switch s.ProxyMode {
	case "direct", "custom":
	default:
		s.ProxyMode = "auto"
	}
	setVal = &s
	// 启动时要把已保存的代理设置装载进传输层，否则首次请求可能走错路径。
	applyProxy(s)
	return s
}

// PutSettings 保存设置，并把代理配置同步给传输层。
func PutSettings(s Settings) {
	setMu.Lock()
	defer setMu.Unlock()
	setVal = &s
	_ = Save(settingsFile, s)
	applyProxy(s)
}

// UpdateSettings 就地改。
func UpdateSettings(fn func(*Settings)) Settings {
	s := GetSettings()
	fn(&s)
	PutSettings(s)
	return s
}

// ---- 书库 ----

// ShelfBook 书库条目。
type ShelfBook struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Author    string   `json:"author"`
	Cover     string   `json:"cover"`
	Status    string   `json:"status"`
	Words     int      `json:"words"`
	Chapters  int      `json:"chapters"`
	UpdatedAt string   `json:"updatedAt"`
	Tags      []string `json:"tags,omitempty"`
	// From sync（站点书架）/ local（本地收藏）
	From    string    `json:"from"`
	AddedAt time.Time `json:"addedAt"`
	Synced  time.Time `json:"synced,omitempty"`
	// Downloaded 已缓存到本地
	Downloaded bool `json:"downloaded,omitempty"`
	// Favorited 已收藏（站点书架或本地收藏）
	Favorited bool `json:"favorited,omitempty"`
	// ReadChapter 上次读到第几章（索引）
	ReadChapter int `json:"readChapter,omitempty"`
	// Progress 0..1
	Progress float64 `json:"progress,omitempty"`
}

const libraryFile = "library.json"

var (
	libMu sync.Mutex
	lib   []ShelfBook
	libOK bool
)

func loadLibrary() {
	if libOK {
		return
	}
	_ = Load(libraryFile, &lib)
	libOK = true
}

// Library 书库快照（最近加入在前）。
func Library() []ShelfBook {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	out := make([]ShelfBook, len(lib))
	copy(out, lib)
	return out
}

// MergeLibrary 合并一批书；replace 只替换同来源。
func MergeLibrary(items []ShelfBook, from string, replace bool) int {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	now := time.Now()
	idx := map[string]int{}
	for i, b := range lib {
		idx[b.ID] = i
	}
	added := 0
	if replace {
		local := map[string]bool{}
		prevMeta := map[string]ShelfBook{}
		var kept []ShelfBook
		for _, b := range lib {
			if b.From == from {
				prevMeta[b.ID] = b
				if b.Downloaded {
					b.From = "cache"
					b.Favorited = false
					kept = append(kept, b)
				}
				continue
			}
			kept = append(kept, b)
			if b.From == "local" {
				local[b.ID] = true
			}
		}
		lib = kept
		idx = map[string]int{}
		for i, b := range lib {
			idx[b.ID] = i
		}
		for i := range items {
			if local[items[i].ID] {
				items[i].From = "local"
			}
			if prev, ok := prevMeta[items[i].ID]; ok {
				items[i].Downloaded = prev.Downloaded
				items[i].ReadChapter = prev.ReadChapter
				items[i].Progress = prev.Progress
			}
		}
	}
	for _, it := range items {
		if i, ok := idx[it.ID]; ok {
			if it.Title != "" {
				lib[i].Title = it.Title
			}
			if it.Author != "" {
				lib[i].Author = it.Author
			}
			if it.Cover != "" {
				lib[i].Cover = it.Cover
			}
			if it.Status != "" {
				lib[i].Status = it.Status
			}
			if it.UpdatedAt != "" {
				lib[i].UpdatedAt = it.UpdatedAt
			}
			if from == "local" || from == "sync" {
				lib[i].From = from
				lib[i].Favorited = true
			}
			continue
		}
		it.From = from
		if from == "local" || from == "sync" {
			it.Favorited = true
		}
		it.AddedAt = now
		lib = append(lib, it)
		idx[it.ID] = len(lib) - 1
		added++
	}
	_ = Save(libraryFile, lib)
	return added
}

// InLibrary 是否已收藏。
func InLibrary(id string) bool {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	for _, b := range lib {
		if b.ID == id {
			return true
		}
	}
	return false
}

// RemoveFromLibrary 移除。
func RemoveFromLibrary(id string) bool {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	out := lib[:0]
	found := false
	for _, b := range lib {
		if b.ID == id {
			found = true
			continue
		}
		out = append(out, b)
	}
	lib = out
	if found {
		_ = Save(libraryFile, lib)
	}
	return found
}

// IsFavorited 是否已收藏（兼容旧数据：sync 来源或未仅标记下载的 local 条目视为已收藏）。
func IsFavorited(id string) bool {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	for _, b := range lib {
		if b.ID == id {
			return b.Favorited || b.From == "sync" || (b.From == "local" && !b.Downloaded)
		}
	}
	return false
}

// UnfavoriteFromLibrary 取消收藏；若本地已缓存则保留缓存条目，否则删除。
func UnfavoriteFromLibrary(id string) bool {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	out := make([]ShelfBook, 0, len(lib))
	found := false
	for _, b := range lib {
		if b.ID == id {
			found = true
			if b.Downloaded {
				b.Favorited = false
				b.From = "cache"
				out = append(out, b)
			}
			continue
		}
		out = append(out, b)
	}
	lib = out
	if found {
		_ = Save(libraryFile, lib)
	}
	return found
}

// MarkDownloaded 标记一本书已下载缓存，不覆盖其收藏标记。
func MarkDownloaded(sb ShelfBook) {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	for i := range lib {
		if lib[i].ID == sb.ID {
			lib[i].Downloaded = true
			if sb.Title != "" {
				lib[i].Title = sb.Title
			}
			if sb.Author != "" {
				lib[i].Author = sb.Author
			}
			if sb.Cover != "" {
				lib[i].Cover = sb.Cover
			}
			_ = Save(libraryFile, lib)
			return
		}
	}
	sb.From = "cache"
	sb.Downloaded = true
	sb.AddedAt = time.Now()
	lib = append(lib, sb)
	_ = Save(libraryFile, lib)
}

// ClearBookmarks 清空所有书签。
func ClearBookmarks() {
	bmMu.Lock()
	defer bmMu.Unlock()
	bm = nil
	bmOK = true
	_ = Save(bookmarkFile, []Bookmark{})
}

// UpdateShelf 修改某条。
func UpdateShelf(id string, fn func(*ShelfBook)) {
	libMu.Lock()
	defer libMu.Unlock()
	loadLibrary()
	for i := range lib {
		if lib[i].ID == id {
			fn(&lib[i])
			_ = Save(libraryFile, lib)
			return
		}
	}
}

// ---- 阅读进度 ----

// Progress 一本书的阅读进度。
type Progress struct {
	BookID     string `json:"bookId"`
	VolumeIdx  int    `json:"volumeIdx"`
	ChapterIdx int    `json:"chapterIdx"`
	ChapterID  string `json:"chapterId"`
	// Scroll 章节内比例 0..1
	Scroll float64 `json:"scroll"`
	// Total 总章数（用于总进度条）
	Done  int       `json:"done"`
	Total int       `json:"total"`
	At    time.Time `json:"at"`
}

const progressFile = "progress.json"

var (
	progMu sync.Mutex
	prog   map[string]Progress
	progOK bool
)

func loadProgress() {
	if progOK {
		return
	}
	if !Load(progressFile, &prog) || prog == nil {
		prog = map[string]Progress{}
	}
	progOK = true
}

// GetProgress 取进度。
func GetProgress(bookID string) (Progress, bool) {
	progMu.Lock()
	defer progMu.Unlock()
	loadProgress()
	p, ok := prog[bookID]
	return p, ok
}

// SaveProgress 存进度。
func SaveProgress(p Progress) {
	progMu.Lock()
	defer progMu.Unlock()
	loadProgress()
	p.At = time.Now()
	prog[p.BookID] = p
	_ = Save(progressFile, prog)
}

// ---- 最近打开 ----

// HistoryEntry 最近打开。
type HistoryEntry struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Author string    `json:"author"`
	Cover  string    `json:"cover"`
	At     time.Time `json:"at"`
}

const historyFile = "history.json"

var (
	histMu sync.Mutex
	hist   []HistoryEntry
	histOK bool
)

func loadHistory() {
	if histOK {
		return
	}
	_ = Load(historyFile, &hist)
	histOK = true
}

// History 最近打开（最新在前，最多 80）。
func History() []HistoryEntry {
	histMu.Lock()
	defer histMu.Unlock()
	loadHistory()
	out := make([]HistoryEntry, len(hist))
	copy(out, hist)
	return out
}

// TouchHistory 记录一次打开。
func TouchHistory(e HistoryEntry) {
	histMu.Lock()
	defer histMu.Unlock()
	loadHistory()
	e.At = time.Now()
	out := []HistoryEntry{e}
	for _, old := range hist {
		if old.ID == e.ID {
			if out[0].Cover == "" {
				out[0].Cover = old.Cover
			}
			continue
		}
		out = append(out, old)
	}
	if len(out) > 80 {
		out = out[:80]
	}
	hist = out
	_ = Save(historyFile, hist)
}

// ClearHistory 清空。
func ClearHistory() {
	histMu.Lock()
	defer histMu.Unlock()
	hist = nil
	histOK = true
	_ = Save(historyFile, []HistoryEntry{})
}

// ---- 书签 ----

// Bookmark 一个书签：记住某本书的某章。
type Bookmark struct {
	BookID    string    `json:"bookId"`
	Title     string    `json:"title"`
	Volume    int       `json:"volume"`
	Chapter   int       `json:"chapter"`
	ChapterID string    `json:"chapterId"`
	ChTitle   string    `json:"chTitle"`
	Note      string    `json:"note,omitempty"`
	At        time.Time `json:"at"`
}

const bookmarkFile = "bookmarks.json"

var (
	bmMu sync.Mutex
	bm   []Bookmark
	bmOK bool
)

func loadBookmarks() {
	if bmOK {
		return
	}
	_ = Load(bookmarkFile, &bm)
	bmOK = true
}

// Bookmarks 全部书签（最新在前）。
func Bookmarks() []Bookmark {
	bmMu.Lock()
	defer bmMu.Unlock()
	loadBookmarks()
	out := make([]Bookmark, len(bm))
	copy(out, bm)
	return out
}

// AddBookmark 添加（同书同章去重）。
func AddBookmark(b Bookmark) bool {
	bmMu.Lock()
	defer bmMu.Unlock()
	loadBookmarks()
	for _, x := range bm {
		if x.BookID == b.BookID && x.ChapterID == b.ChapterID {
			return false
		}
	}
	b.At = time.Now()
	bm = append([]Bookmark{b}, bm...)
	if len(bm) > 200 {
		bm = bm[:200]
	}
	_ = Save(bookmarkFile, bm)
	return true
}

// RemoveBookmark 删除一本书某个章节的书签。
func RemoveBookmark(bookID, chapterID string) bool {
	bmMu.Lock()
	defer bmMu.Unlock()
	loadBookmarks()
	out := bm[:0]
	found := false
	for _, x := range bm {
		if x.BookID == bookID && x.ChapterID == chapterID {
			found = true
			continue
		}
		out = append(out, x)
	}
	bm = out
	if found {
		_ = Save(bookmarkFile, bm)
	}
	return found
}

// HasBookmark 是否已加书签。
func HasBookmark(bookID, chapterID string) bool {
	bmMu.Lock()
	defer bmMu.Unlock()
	loadBookmarks()
	for _, x := range bm {
		if x.BookID == bookID && x.ChapterID == chapterID {
			return true
		}
	}
	return false
}
