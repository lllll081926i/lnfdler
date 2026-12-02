package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func sampleBook() *Book {
	cover := &Item{MediaType: "image/jpeg", Data: []byte("\xff\xd8\xff\xd9"), Width: 400, Height: 560, Alt: "封面"}
	img := &Item{MediaType: "image/jpeg", Data: []byte("\xff\xd8\xff\xe0"), Width: 900, Height: 1300}
	vcover := &Item{MediaType: "image/jpeg", Data: []byte("\xff\xd8\xff\xdb"), Width: 300, Height: 420, Alt: "卷封面"}
	return &Book{
		Title:    "测试书 & <特殊> 字符",
		Author:   "作者 & Co",
		Language: "zh-CN",
		Cover:    cover,
		Volumes: []Volume{{
			Title: "第一卷",
			Cover: vcover,
			Chapters: []Chapter{
				{Title: "序章", Blocks: []Block{
					{Kind: "p", Text: "正文一段。"},
					{Kind: "img", Image: img, Alt: "插图"},
					{Kind: "p", HTML: "<ruby>漢<rt>kan</rt></ruby>字"},
					{Kind: "p", Text: "含 <script> 与 & 符号"},
					{Kind: "blank"},
				}},
				{Title: "第一章", Blocks: []Block{{Kind: "p", Text: "第二章正文。"}}},
			},
		}},
	}
}

func TestWriteStructure(t *testing.T) {
	data, stats, err := Write(sampleBook())
	if err != nil {
		t.Fatal(err)
	}
	if stats.Chapters != 2 || stats.Images != 3 {
		t.Fatalf("stats %+v", stats)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]*zip.File{}
	for _, f := range zr.File {
		names[f.Name] = f
	}
	if zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Fatal("mimetype 必须是第一个且不压缩")
	}
	for _, want := range []string{
		"META-INF/container.xml", "OEBPS/content.opf", "OEBPS/nav.xhtml",
		"OEBPS/Cover.xhtml", "OEBPS/Text/Ch001.xhtml",
	} {
		if names[want] == nil {
			t.Fatalf("缺少 %s", want)
		}
	}
	// 所有 XML 必须可解析
	for name, f := range names {
		if !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".opf") &&
			!strings.HasSuffix(name, ".xhtml") && !strings.HasSuffix(name, ".ncx") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			if _, err := dec.Token(); err != nil {
				if err == io.EOF {
					break
				}
				t.Fatalf("%s 不是合法 XML: %v", name, err)
			}
		}
	}
	// EPUB 3 只产 nav，不产 ncx / guide / 旧式 cover meta
	for _, bad := range []string{"OEBPS/toc.ncx"} {
		if names[bad] != nil {
			t.Errorf("不应生成 %s", bad)
		}
	}
	opfFile := names["OEBPS/content.opf"]
	rc2, _ := opfFile.Open()
	opfBytes, _ := io.ReadAll(rc2)
	rc2.Close()
	if strings.Contains(string(opfBytes), `name="cover"`) {
		t.Error(`不应写旧式 <meta name="cover">`)
	}
	if !strings.Contains(string(opfBytes), `properties="cover-image"`) {
		t.Error(`有封面时必须写 properties="cover-image"`)
	}
	if !strings.Contains(string(opfBytes), "dcterms:modified") {
		t.Error("缺少 dcterms:modified")
	}

	// 转义检查
	rc, _ := names["OEBPS/Text/Ch001.xhtml"].Open()
	b, _ := io.ReadAll(rc)
	rc.Close()
	s := string(b)
	if strings.Contains(s, "<script>") {
		t.Error("内联 HTML 未转义")
	}
	if !strings.Contains(s, "&amp;") {
		t.Error("& 未转义")
	}
	if !strings.Contains(s, "<ruby>漢<rt>kan</rt></ruby>") {
		t.Error("合法的 ruby 标记应保留")
	}
	if !strings.Contains(s, `class="first"`) {
		t.Error(`首段应带 class="first"`)
	}
	if !strings.Contains(s, `class="illustration"`) {
		t.Error(`插图应包 div.illustration`)
	}
	if strings.Contains(s, "\u3000") {
		t.Error("不应残留全角空格缩进")
	}
}

func TestFileName(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"正常书名", "正常书名"},
		{"a/b:c*d?", "a_b_c_d_"},
		{"", "book"},
	} {
		if got := FileName(c.in); got != c.want {
			t.Errorf("FileName(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestGuessLanguage(t *testing.T) {
	if GuessLanguage("這是我們的書，來說說這個故事吧") != "zh-Hant" {
		t.Error("应判为繁体")
	}
	if GuessLanguage("这是我们的书，来说说这个故事吧") != "zh-CN" {
		t.Error("应判为简体")
	}
}
