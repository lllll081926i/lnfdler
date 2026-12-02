package gui

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"lnfdler/internal/lnfun"
	"lnfdler/internal/store"
)

// coverCache 下载并缓存书封，解码为 ui.Bitmap 供 GPU 直接绘制。
//
// 优化策略：
//   - 磁盘缓存放在 store.CoversDir()，同一 URL 只下一次；
//   - 限流信号量（最多 6 路并发拉取与解码），避免切页时瞬时爆开 30 个解码线程；
//   - 内存中最多保留 180 张缩略图（480px，已满足高分屏），释放原始字节切片并做淘汰；
//   - 合并短时间内的就绪通知（~24ms），避免每张封面落成触发整页重绘风暴。
type coverCache struct {
	mu      sync.Mutex
	items   map[string]*coverEntry
	order   []string
	hc      *lnfun.Client
	sem     chan struct{}
	onReady func()
	pending bool
}

type coverEntry struct {
	bitmap  *ui.Bitmap
	loading bool
	failed  bool
}

const (
	coverMaxMemory = 180
	coverDecodePx  = 480
)

func newCoverCache(onReady func()) *coverCache {
	return &coverCache{
		items:   map[string]*coverEntry{},
		hc:      lnfun.New(),
		sem:     make(chan struct{}, 6),
		onReady: onReady,
	}
}

// bitmap 立即返回（可能为 nil），并在后台限流拉取。
func (cc *coverCache) bitmap(url, referer string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	cc.mu.Lock()
	e, ok := cc.items[url]
	if !ok {
		e = &coverEntry{}
		cc.items[url] = e
		cc.order = append(cc.order, url)
	}
	if e.bitmap != nil || e.failed {
		bm := e.bitmap
		cc.mu.Unlock()
		return bm
	}
	if e.loading {
		cc.mu.Unlock()
		return nil
	}
	e.loading = true
	cc.mu.Unlock()

	go cc.load(url, referer, e)
	return nil
}

func (cc *coverCache) load(url, referer string, e *coverEntry) {
	cc.sem <- struct{}{}
	defer func() { <-cc.sem }()

	data, _, err := cc.fetchCached(url, referer)
	if err != nil || len(data) == 0 {
		cc.mu.Lock()
		e.loading = false
		e.failed = true
		cc.mu.Unlock()
		return
	}
	bm, err := ui.DecodeBitmapScaled(data, coverDecodePx)
	cc.mu.Lock()
	e.loading = false
	if err != nil {
		e.failed = true
		cc.mu.Unlock()
		return
	}
	e.bitmap = bm
	cc.evictLocked()
	needSchedule := cc.onReady != nil && !cc.pending
	if needSchedule {
		cc.pending = true
	}
	cc.mu.Unlock()

	if needSchedule {
		time.AfterFunc(24*time.Millisecond, func() {
			cc.mu.Lock()
			cc.pending = false
			fn := cc.onReady
			cc.mu.Unlock()
			if fn != nil {
				fn()
			}
		})
	}
}

func (cc *coverCache) evictLocked() {
	for len(cc.order) > coverMaxMemory {
		old := cc.order[0]
		cc.order = cc.order[1:]
		if ent, ok := cc.items[old]; ok && !ent.loading {
			delete(cc.items, old)
		}
	}
}

// fetchCached 先查磁盘缓存，没有再下载。
func (cc *coverCache) fetchCached(url, referer string) ([]byte, string, error) {
	h := sha1.Sum([]byte(url))
	name := hex.EncodeToString(h[:]) + ".img"
	path := filepath.Join(store.CoversDir(), name)
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		return b, "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	b, ctype, err := cc.hc.GetBinary(ctx, url, referer)
	if err != nil {
		return nil, "", err
	}
	_ = os.WriteFile(path, b, 0o644)
	return b, ctype, nil
}
