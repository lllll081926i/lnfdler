package reader

import (
	"fmt"
	"testing"
)

func mkBook(paras []string) Chapter {
	var ps []Para
	for _, p := range paras {
		ps = append(ps, Para{Kind: "p", Text: p})
	}
	return Chapter{ID: "1", Title: "全书", Loaded: true, Paras: ps}
}

func TestMaybeSplit(t *testing.T) {
	var paras []string
	paras = append(paras, "轻之国度录入组录入", "书名", "作者：某")
	// 书前目录（带页码）
	for i := 1; i <= 20; i++ {
		paras = append(paras, fmt.Sprintf("第%d章 标题%d……0%02d", i, i, i))
	}
	add := func(head string, n int) {
		paras = append(paras, head)
		for i := 0; i < n; i++ {
			paras = append(paras, "这是正文段落，用来模拟真实长度。")
		}
	}
	add("序章 欢迎", 60)
	add("第1章 开始", 80)
	add("第2章 继续", 70)
	add("尾声", 20)

	out := MaybeSplit(mkBook(paras), "测试书")
	if len(out) < 4 {
		t.Fatalf("切分出 %d 章，期望 >=4: %v", len(out), titles(out))
	}
	want := []string{"序章 欢迎", "第1章 开始", "第2章 继续", "尾声"}
	var got []string
	for _, c := range out {
		for _, w := range want {
			if c.Title == w {
				got = append(got, w)
			}
		}
	}
	if len(got) != len(want) {
		t.Fatalf("章节不匹配: %v", titles(out))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("顺序错误: %v", got)
		}
	}
	t.Logf("切出 %v", titles(out))
}

func TestMaybeSplitShort(t *testing.T) {
	c := mkBook([]string{"第1章 a", "正文", "第2章 b", "正文"})
	if out := MaybeSplit(c, "t"); out != nil {
		t.Error("短正文不应切分")
	}
}

func TestApplySplits(t *testing.T) {
	b := &Book{Title: "书", Volumes: []Volume{
		{ID: "v1", Title: "正文", Chapters: []Chapter{
			{ID: "c1", Title: "全卷", Loaded: true, Paras: nil},
		}},
	}}
	if n := ApplySplits(b); n != 0 {
		t.Errorf("空正文不应切分，实际 %d", n)
	}
}

func titles(cs []Chapter) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Title)
	}
	return out
}
