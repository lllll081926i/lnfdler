package reader

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 语料回归：12 个真实单章卷（来自 55 本书的抽样），
// 每个都用人工核对过的期望值（是否该分、至少几章）。
//
// 这份语料是分章算法的唯一验收标准：改算法必须让这张表全绿。
type corpusCase struct {
	file  string
	split bool // 是否应该分章
	min   int  // 至少几章
	note  string
}

// 每个样本都用 ExplainSplit 的人工核对结论固定下来：
//
//	样本                        段数   该分  章节数  格式
//	1卷_谎言_如影随形           3120   是    30     # 日期·人物
//	2卷_过去_接踵而至           3942   是    31     # 日期·人物
//	6月9号更新_完结             1074   是    10     第X章 + 间章
//	正文（30595）                401   是     7     第一节..第六节（含目录）
//	正文（33740）                297   是     5     第1节..第4节
//	正文（36426）               3157   是     7     第X话
//	9_29校对完成                1365   是    11     一、二、三、
//	第二至第三卷间章             266   是     2     间章·XXX
//	3卷_我们_绝不妥协           4652   否     -     只有序/后记
//	正文（31968）                675   否     -     头尾两刀
//	正文（32418）                389   否     -     无标题
//	第一卷至第二卷的间章         206   否     -     无标题
var corpus = []corpusCase{
	// 该分：Markdown 标题（# 日期·人物，共 31/32 个）
	{"1卷_谎言_如影随形__22597.json", true, 20, "# 标题格式（日期·人物）"},
	{"2卷_过去_接踵而至__22598.json", true, 20, "# 标题格式（日期·人物）"},
	// 该分：第X章 + 间章
	{"6月9号更新_完结__22330.json", true, 8, "第X章 + 间章·一"},
	// 该分：第X节（目录重复一次）
	{"正文__30595.json", true, 3, "第一节..第六节，带重复目录"},
	// 该分：第X节
	{"正文__33740.json", true, 3, "第1节..第4节"},
	// 该分：序 + 第一话..第五话
	{"正文__36426.json", true, 5, "第X话"},
	// 不该分：序 + 第一章 + 结尾一个空的「第二章」，
	// 切出来是一大章，等于没分（这正是「头尾切刀」的典型）。
	{"正文__31968.json", false, 0, "头尾各一刀，中间一整块"},
	// 该分：中文数字（一、世界尽头 / 二、樱之海 …）
	{"9_29校对完成__15020.json", true, 3, "一、二、三、格式"},
	// 该分：真实线上书 9225（3738 段 + 书前带页码的目录，长标题折行）
	{"同是庶民不同命__9225.json", true, 20, "目录带页码 + 折行标题"},
	// 不该分：只有「序」和「后记」两个标记，中间 4600 段是连续正文
	{"3卷_我们_绝不妥协__22602.json", false, 0, "4652 段但只有序/后记 → 不分"},
	// 该分：卷内就是两个「间章·XXX」，各自是独立章
	{"第二至第三卷间章__22599.json", true, 2, "两个间章"},
	{"第一卷至第二卷的间章__22600.json", false, 0, "206 段无标题"},
	{"正文__32418.json", false, 0, "389 段无标题"},
}

func TestSplitCorpus(t *testing.T) {
	dir := filepath.Join("testdata", "corpus")
	for _, c := range corpus {
		c := c
		t.Run(c.file, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(dir, c.file))
			if err != nil {
				t.Skipf("语料缺失: %v", err)
			}
			var d struct {
				VolTitle string   `json:"volTitle"`
				Paras    []string `json:"paras"`
			}
			if err := json.Unmarshal(b, &d); err != nil {
				t.Fatal(err)
			}
			ch := Chapter{ID: "c1", Title: d.VolTitle, Loaded: true}
			for _, p := range d.Paras {
				if p == "\x00IMG\x00" {
					ch.Paras = append(ch.Paras, Para{Kind: "img", Img: &Pic{URL: "x"}})
					continue
				}
				ch.Paras = append(ch.Paras, Para{Kind: "p", Text: p})
			}
			out := MaybeSplit(ch, d.VolTitle)
			if c.split {
				if out == nil {
					t.Fatalf("应分章却未分（%s，%d 段）", c.note, len(ch.Paras))
				}
				if len(out) < c.min {
					t.Errorf("章数不足: %d < %d（%s）", len(out), c.min, c.note)
				}
				// 标题不该带页码
				for _, x := range out {
					if strings.Contains(x.Title, "……") {
						t.Errorf("标题残留页码: %q", x.Title)
					}
				}
				// 不该出现碎章过多
				tiny := 0
				for _, x := range out {
					if len(x.Paras) <= 1 {
						tiny++
					}
				}
				if tiny*2 > len(out) {
					t.Errorf("碎章过多: %d/%d", tiny, len(out))
				}
				t.Logf("%s → %d 章（%d 段）", c.note, len(out), len(ch.Paras))
			} else {
				if out != nil {
					t.Errorf("不应分章却分了 %d 章（%s）", len(out), c.note)
				}
			}
		})
	}
}
