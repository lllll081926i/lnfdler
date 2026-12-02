package reader

import (
	"strings"
	"testing"
)

func TestConvertParasKeepsImageOrder(t *testing.T) {
	// paragraphs 里 [res] 占位，body_html 里是真实 <img>，两者顺序一致
	body := &ChapterBodyStub{
		paras: []struct {
			kind string
			text string
		}{
			{"p", "第一段"},
			{"img", "[res]0,111[/res]"},
			{"p", "第二段"},
			{"img", "[res]0,222[/res]"},
			{"p", "第三段"},
		},
		html: `<p>第一段</p><p><img src="https://a/1.jpg" img-width="800" img-height="1200"/></p>` +
			`<p>第二段</p><p><img src="https://a/2.jpg"/></p><p>第三段</p>`,
	}
	paras := convertStub(body)
	if len(paras) != 5 {
		t.Fatalf("块数 %d", len(paras))
	}
	if paras[0].Kind != "p" || paras[1].Kind != "img" || paras[2].Kind != "p" {
		t.Fatalf("顺序错误: %+v", paras)
	}
	if paras[1].Img == nil || !strings.HasSuffix(paras[1].Img.URL, "/1.jpg") {
		t.Errorf("图1 URL: %+v", paras[1].Img)
	}
	if paras[3].Img == nil || !strings.HasSuffix(paras[3].Img.URL, "/2.jpg") {
		t.Errorf("图2 URL: %+v", paras[3].Img)
	}
	if paras[1].Img.Width != 800 || paras[1].Img.Height != 1200 {
		t.Errorf("尺寸未解析: %+v", paras[1].Img)
	}
}

func TestTrimLeadingTitle(t *testing.T) {
	paras := []Para{
		{Kind: "p", Text: "第一章 标题"},
		{Kind: "p", Text: "正文"},
	}
	got := TrimLeadingTitle(paras, "第一章 标题")
	if len(got) != 1 || got[0].Text != "正文" {
		t.Errorf("未去重: %+v", got)
	}
	// 带装饰符/波浪号/括号的重复标题同样应去掉
	parasDec := []Para{
		{Kind: "p", Text: "~4败目~ 当你窥视败犬女主时，败犬女主也在窥视着你"},
		{Kind: "p", Text: "正式正文开始。"},
	}
	gotDec := TrimLeadingTitle(parasDec, "4败目 当你窥视败犬女主时，败犬女主也在窥视着你")
	if len(gotDec) != 1 || gotDec[0].Text != "正式正文开始。" {
		t.Errorf("装饰符号标题未去重: %+v", gotDec)
	}
	// 首块是图片时不误删
	paras2 := []Para{
		{Kind: "img", Img: &Pic{URL: "x"}},
		{Kind: "p", Text: "标题"},
	}
	got2 := TrimLeadingTitle(paras2, "标题")
	if len(got2) != 2 {
		t.Errorf("图片被误删: %+v", got2)
	}
}

func TestCleanTagList(t *testing.T) {
	got := cleanTagList([]string{
		"恋爱", "/search?keyword=xx", "https://x/y", "书名", " 恋爱 ", "", "校园",
	}, "书名")
	if len(got) != 2 {
		t.Fatalf("清洗失败: %v", got)
	}
	if got[0] != "恋爱" || got[1] != "校园" {
		t.Errorf("结果 %v", got)
	}
}

func TestBookCounts(t *testing.T) {
	b := &Book{Volumes: []Volume{
		{Chapters: []Chapter{{Loaded: true}, {Loaded: false}}},
		{Chapters: []Chapter{{Loaded: true}}},
	}}
	if b.ChapterCount() != 3 {
		t.Errorf("总章数 %d", b.ChapterCount())
	}
	if b.LoadedCount() != 2 {
		t.Errorf("已缓存 %d", b.LoadedCount())
	}
	flat := b.Flat()
	if len(flat) != 3 || flat[0].Vol != 0 || flat[2].Vol != 1 {
		t.Errorf("Flat 错误: %+v", flat)
	}
}

func TestVolumeSuffix(t *testing.T) {
	cases := map[string]string{
		"第1卷": "1",
		"帅气美少女…。2[全书翻译完成]": "2",
		"无数字卷名": "3",
	}
	for title, want := range cases {
		if got := volumeSuffix(title, 3); got != want {
			t.Errorf("volumeSuffix(%q)=%q，期望 %q", title, got, want)
		}
	}
}
