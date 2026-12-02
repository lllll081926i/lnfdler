package reader

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/draw"

	"lnfdler/internal/epub"
)

// 导出压缩：只重编码**明显过大**的位图，观感基本不变。
//
// 判据（与 lnovel-dl 的实测参数一致）：
//   - 边长 ≤1600 且文件 ≤400KB：原样保留；
//   - JPEG 质量 88（视觉无损），不放大小图；
//   - 带透明通道的 PNG 不转 JPEG；
//   - 重编码后没变小就保留原图。
const (
	maxKeepSide = 1600
	maxKeepSize = 400 << 10
	jpegQuality = 88
)

// compressBook 多核并发压缩整本书的图片。
func compressBook(b *epub.Book) {
	seen := map[*epub.Item]bool{}
	var items []*epub.Item
	collect := func(it *epub.Item) {
		if it == nil || seen[it] || len(it.Data) == 0 {
			return
		}
		seen[it] = true
		items = append(items, it)
	}
	if b.Cover != nil {
		collect(b.Cover)
	}
	for vi := range b.Volumes {
		v := &b.Volumes[vi]
		if v.Cover != nil {
			collect(v.Cover)
		}
		for ci := range v.Chapters {
			for bi := range v.Chapters[ci].Blocks {
				collect(v.Chapters[ci].Blocks[bi].Image)
			}
		}
	}
	if len(items) == 0 {
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if workers < 2 {
		workers = 2
	}
	if workers > 6 {
		workers = 6
	}
	if len(items) < workers {
		workers = len(items)
	}
	ch := make(chan *epub.Item, len(items))
	for _, it := range items {
		ch <- it
	}
	close(ch)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range ch {
				it.Data = compressImage(it.Data, it.Href)
			}
		}()
	}
	wg.Wait()
}

// compressImage 压缩单张图片。
func compressImage(data []byte, href string) []byte {
	if len(data) <= maxKeepSize {
		if w, h := epub.ImageSize(data); w <= maxKeepSide && h <= maxKeepSide {
			return data
		}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return data
	}
	if w > maxKeepSide || h > maxKeepSide {
		scale := float64(maxKeepSide) / float64(maxInt(w, h))
		nw, nh := int(float64(w)*scale), int(float64(h)*scale)
		if nw > 0 && nh > 0 {
			img = resizeHighQuality(img, nw, nh)
		}
	}
	ext := strings.ToLower(href)
	wantJPEG := isOpaque(img) && (strings.HasSuffix(ext, ".jpg") || strings.HasSuffix(ext, ".jpeg") || len(data) > maxKeepSize)

	var buf bytes.Buffer
	if wantJPEG {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return data
		}
	} else {
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := enc.Encode(&buf, img); err != nil {
			return data
		}
	}
	if buf.Len() >= len(data) {
		return data
	}
	return buf.Bytes()
}

// isOpaque 抽样检查是否完全不透明。
func isOpaque(img image.Image) bool {
	b := img.Bounds()
	stepX := maxInt(1, b.Dx()/64)
	stepY := maxInt(1, b.Dy()/64)
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

// resizeHighQuality 高效双线性重采样，兼顾插图平滑度与多核压缩速度。
func resizeHighQuality(src image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
