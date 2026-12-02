package reader

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"lnfdler/internal/epub"
)

func makeJPEG(t *testing.T, w, h int, q int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressLarge(t *testing.T) {
	data := makeJPEG(t, 2400, 3400, 95)
	before := len(data)
	out := compressImage(data, "Images/Fig-01.jpg")
	if len(out) >= before {
		t.Errorf("未压缩: %d → %d", before, len(out))
	}
	if _, _, err := image.Decode(bytes.NewReader(out)); err != nil {
		t.Errorf("压缩后不可解码: %v", err)
	}
	w, h := epub.ImageSize(out)
	if w > maxKeepSide || h > maxKeepSide {
		t.Errorf("未缩放: %dx%d", w, h)
	}
	t.Logf("%d → %d 字节 (%dx%d)", before, len(out), w, h)
}

func TestCompressKeepsSmall(t *testing.T) {
	data := makeJPEG(t, 400, 560, 90)
	out := compressImage(data, "Images/Fig-01.jpg")
	if !bytes.Equal(out, data) {
		t.Error("小图不应重编码")
	}
}

func TestCompressKeepsAlpha(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2000, 2000))
	for y := 0; y < 2000; y++ {
		for x := 0; x < 2000; x++ {
			a := uint8(255)
			if x < 1000 {
				a = 0
			}
			img.Set(x, y, color.RGBA{200, 100, 50, a})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	out := compressImage(buf.Bytes(), "Images/Fig-02.png")
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Errorf("透明图被转成非 PNG: %v", err)
	}
}

func TestCompressBook(t *testing.T) {
	big := makeJPEG(t, 2400, 3200, 95)
	item := &epub.Item{Href: "Images/Fig-01.jpg", Data: big}
	b := &epub.Book{
		Cover: item,
		Volumes: []epub.Volume{{
			Chapters: []epub.Chapter{{
				Blocks: []epub.Block{{Kind: "img", Image: item}},
			}},
		}},
	}
	before := len(item.Data)
	compressBook(b)
	if len(item.Data) >= before {
		t.Errorf("全书压缩无效: %d → %d", before, len(item.Data))
	}
}
