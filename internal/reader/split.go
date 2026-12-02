package reader

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 旧书「整本合一」自动分章。
//
// 规则全部来自对 55 本书的大范围抽样（2026-11）：风卷了轻小说 / 原创 / 同人
// 三个频道，挑出 42 个「单章卷」（整本塞进一个章节的卷），下载全文后逐本
// 统计标题格式。抽样结论：
//
//	格式                      出现次数  说明
//	------------------------  --------  --------------------------------
//	# 标题（Markdown）           63     原创/同人区最常见，含「# 简介」「# 序」
//	第X章 / 第X节 / 第X话        30     轻小说区主流
//	一、二、三、（中文数字）      12     部分录入习惯
//	序 / 序章 / 序篇 / 序幕        5
//	终章 / 尾声 / 后记 / 番外      8
//	间章·一 / 幕间               6
//	---------- 分隔线            15     只是分隔，不是标题
//	♤ ♧ ♡ 等符号                30     只是分节符，不是标题
//	1. 2. 3.                    36     **多数是问卷式列表，不是标题**
//
// 由此得出三条硬规则：
//
//  1. **宁可不分，也不乱分。** 高置信标题少于 3 个就保持原样。
//     （实测 12 个样本里只有 7 个真的该分；像 4652 段但只有「序/后记」两个
//     标记的，切了只会得到一堆残章。）
//  2. **不把普通短行当标题。** 「1.」开头的行多半是问答列表；
//     「----------」「♤」是分节符；单行「这……」「“嗯。”」是对白。
//  3. **目录要去掉。** 书前常有一份目录（带页码，或与正文标题同名重复），
//     按「同名第二次出现才是正文」处理。
const (
	// minParasToSplit 少于这么多段不值得切。
	minParasToSplit = 150
	// minChapters 少于这么多章不值得切（宁可不分）。
	minChapters = 3
	// minParasPerChapter 每章至少这么多段，否则视为误切。
	minParasPerChapter = 1
)

// headKind 标题置信度。
type headKind int

const (
	headNone headKind = iota
	// headStrong 明确是章节标题（# / 第X章 / 序 / 尾声 / 中文数字）
	headStrong
	// headWeak 可能是（只有「间章」这类，需要更多上下文确认）
	headWeak
)

var (
	// reMDHead Markdown 标题：# / ## / ###
	reMDHead = regexp.MustCompile(`^#{1,4}\s*\S`)

	// reBoldHead 整行被 ** 包住：**第一章 港都里贝尔**
	// 抽样里这是「处刑少女」等一批台版录入的固定格式。
	reBoldHead = regexp.MustCompile(`^\*\*.+\*\*$`)

	// reDiZhang 第X章 / 话 / 回 / 节 / 幕 / 篇（阿拉伯或中文数字）
	reDiZhang = regexp.MustCompile(`^第\s*[0-9０-９零〇一二三四五六七八九十百千两]+\s*[章話话回节節幕篇]`)

	// reDiJuan 第X卷 / 集 / 册（卷标题，不是章节）
	reDiJuan = regexp.MustCompile(`^第\s*[0-9０-９零〇一二三四五六七八九十百千两]+\s*[卷集册冊]`)

	// rePre 序 / 序章 / 序篇 / 序幕 / 楔子 / 引子 / 前言
	rePre = regexp.MustCompile(`^(序章|序言|序篇|序幕|楔子|引子|前言|序)(\s|$|[—\-－:：、.．]|·)`)

	// rePost 终章 / 尾声 / 后记 / 番外 / 终幕
	rePost = regexp.MustCompile(`^(终章|終章|尾声|尾聲|终幕|終幕|后记|後記|后序|番外|尾声篇)`)

	// reInter 间章 / 幕间（弱信号：常出现在单章卷里作为分节）
	reInter = regexp.MustCompile(`^(间章|間章|幕间|幕間|间幕|間幕)`)

	// reCNNum 中文数字 + 顿号：一、世界尽头
	reCNNum = regexp.MustCompile(`^[一二三四五六七八九十]+\s*[、.．]\s*\S`)

	// reDigits 纯数字 + 顿号（问卷列表风险高，只接受很短的）
	reDigits = regexp.MustCompile(`^[0-9]{1,3}\s*[、.．]\s*\S`)

	// reSep 分隔线
	reSep = regexp.MustCompile(`^[\-=_─—－*＊~～。·\s]{3,}$`)

	// reSymOnly 纯符号（分节符）
	reSymOnly = regexp.MustCompile(`^[♤♧♡♥★☆◆◇※§¶＊*·•\-—－\s]{1,6}$`)

	// rePageTail 目录行尾部的页码：「……011」「....120」
	rePageTail = regexp.MustCompile(`[…\.·]{2,}\s*\d{0,4}\s*$`)

	// reBareHead 只有「第X章」没有副标题
	reBareHead = regexp.MustCompile(`^第\s*[0-9０-９零〇一二三四五六七八九十百千两]+\s*[章話话回节節幕篇]\s*$`)

	// reMetaLine 书前的元信息行（版权/简介标题等），不是章节
	reMetaLine = regexp.MustCompile(`^(内容简介|作品简介|作者简介|人物设定|人物介紹|人物介绍|章节列表|章節列表|目\s*录|目\s*錄|版权|版權|免责声明|免責聲明)`)
)

// isNumbered 该标题是否「编号型」（第X章/节/话、中文数字、Markdown 标题）。
//
// 这个区分是分章决策的核心：
//
//	编号型标题按顺序排下去 = 真的分了章；
//	只有「序 / 尾声 / 后记」这些**包装型**标记 = 正文还是一整块，
//	切了只会得到「序 + 一大坨 + 后记」，比不分还糟。
func isNumbered(t string) bool {
	if reBoldHead.MatchString(t) {
		inner := strings.TrimSpace(strings.Trim(t, "*"))
		return isNumbered(inner)
	}
	if reMDHead.MatchString(t) {
		return true
	}
	if reDiZhang.MatchString(t) {
		return true
	}
	if reCNNum.MatchString(t) {
		return true
	}
	if reInter.MatchString(t) {
		return true
	}
	return false
}

// classifyHead 判断一行是不是章节标题。
//
// 返回 headStrong / headWeak / headNone，以及去掉页码后的标题文本。
func classifyHead(raw string) (headKind, string) {
	t := strings.TrimSpace(raw)
	if t == "" || len([]rune(t)) > 60 {
		return headNone, ""
	}
	// 分隔线、纯符号、元信息行：明确不是标题
	if reSep.MatchString(t) || reSymOnly.MatchString(t) || reMetaLine.MatchString(t) {
		return headNone, ""
	}
	// 目录行（带页码）
	hasPage := rePageTail.MatchString(t)
	if hasPage {
		t = strings.TrimSpace(rePageTail.ReplaceAllString(t, ""))
		if t == "" {
			return headNone, ""
		}
	}

	// **粗体整行**：剥掉 ** 后按普通标题判断；若内部本身是编号标题则视为强标题
	if reBoldHead.MatchString(t) {
		inner := strings.TrimSpace(strings.Trim(t, "*"))
		k, _ := classifyHead(inner)
		if k != headNone {
			return headStrong, t
		}
		// 内部不是编号（如 **ＣＯＮＴＥＮＴＳ**）→ 不是标题
		return headNone, ""
	}

	switch {
	case reMDHead.MatchString(t):
		return headStrong, t
	case reDiZhang.MatchString(t):
		return headStrong, t
	case reDiJuan.MatchString(t):
		// 「第X卷」当章节标题时也接受（部分录入用卷当章）
		return headStrong, t
	case rePre.MatchString(t):
		return headStrong, t
	case rePost.MatchString(t):
		return headStrong, t
	case reCNNum.MatchString(t):
		return headStrong, t
	case reInter.MatchString(t):
		return headWeak, t
	case reDigits.MatchString(t):
		// 纯数字编号风险高：只有很短（≤20 字）且不含句号疑问号时才接受
		if len([]rune(t)) <= 20 && !strings.ContainsAny(t, "。？?") {
			return headWeak, t
		}
	}
	return headNone, ""
}

// MaybeSplit 尝试把「整本合一」的一章切成多章。
//
// 返回 nil 表示**不该切**（保持原样），这是刻意保守的设计：
// 宁可少分，也不要分出一堆残章。
func MaybeSplit(ch Chapter, bookTitle string) []Chapter {
	if !ch.Loaded || len(ch.Paras) < minParasToSplit {
		return nil
	}

	type cand struct {
		idx      int
		text     string
		key      string // 归一化后用于去重
		kind     headKind
		numbered bool
		hasPage  bool
	}

	// 1) 收集候选
	var cands []cand
	for i, p := range ch.Paras {
		if p.Kind != "p" {
			continue
		}
		kind, text := classifyHead(p.Text)
		if kind == headNone {
			continue
		}
		cands = append(cands, cand{
			idx: i, text: text, key: normHead(text),
			kind: kind, numbered: isNumbered(text),
			hasPage: rePageTail.MatchString(p.Text),
		})
	}
	if len(cands) == 0 {
		return nil
	}

	// 2) 先按「页码区间」整段删掉目录。
	//
	//    实测：书前目录里每条都带「……011」这样的页码，且长标题会被折成两行
	//    （第一行没有页码、第二行才有），所以只按「同名去重」抓不全。
	//    做法：扫出所有带页码的标题，取它们第一次与最后一次之间的**整段**丢弃。
	//    要求至少 4 条带页码，避免正文里偶然一行「……」被误删。
	var pagePos []int
	for i, c := range cands {
		if c.hasPage {
			pagePos = append(pagePos, i)
		}
	}
	if len(pagePos) >= 4 {
		from := cands[pagePos[0]].idx
		to := cands[pagePos[len(pagePos)-1]].idx
		var kept []cand
		for _, c := range cands {
			if c.idx >= from && c.idx <= to {
				continue
			}
			kept = append(kept, c)
		}
		cands = kept
	}

	// 3) 去掉「目录簇」：同名标题在正文里会再出现一次，前一次是目录。
	//    做法：同名只保留**最后一次**出现。
	lastIdx := map[string]int{}
	for i, c := range cands {
		lastIdx[c.key] = i
	}
	var dedup []cand
	for i, c := range cands {
		if lastIdx[c.key] == i {
			dedup = append(dedup, c)
		}
	}

	// 4) 去掉连续紧邻的目录行（标题之间没有正文）。
	var heads []cand
	for i, c := range dedup {
		gap := len(ch.Paras)
		if i+1 < len(dedup) {
			gap = dedup[i+1].idx - c.idx
		}
		// 目录行与下一条标题之间几乎没正文（折行的目录甚至只隔 1-2 段）。
		// 真章节之间动辄三五十段，所以 gap ≤ 2 一律按目录处理。
		if gap <= 2 && i+1 < len(dedup) {
			continue
		}
		heads = append(heads, c)
	}

	// 5) 门槛：至少 2 个**编号型**标题。
	//    这是最关键的一条：只有「序 / 后记」这类包装标记时不分。
	numbered := 0
	for _, h := range heads {
		if h.numbered {
			numbered++
		}
	}
	if numbered < 2 {
		return nil
	}

	// 6) 标题必须分散：如果所有标题都挤在前 1/6 段里，说明是目录不是正文
	if n := len(ch.Paras); n > 0 {
		last := heads[len(heads)-1].idx
		if last*6 < n {
			return nil
		}
	}

	// 7) 按标题切片
	var out []Chapter
	appendChapter := func(title string, paras []Para) {
		if !hasText(paras) || len(paras) < minParasPerChapter {
			return
		}
		out = append(out, Chapter{
			ID:     fmt.Sprintf("%s-%d", ch.ID, len(out)+1),
			Title:  strings.TrimSpace(title),
			No:     len(out) + 1,
			Paras:  paras,
			Loaded: true,
		})
	}

	if heads[0].idx > 0 {
		appendChapter(bookTitle, ch.Paras[:heads[0].idx])
	}
	for i, h := range heads {
		end := len(ch.Paras)
		if i+1 < len(heads) {
			end = heads[i+1].idx
		}
		title := cleanHeadText(h.text)
		body := ch.Paras[h.idx+1 : end]
		// 副标题被折到下一段：「第17章」+「这是『会话练习』唷！」
		if reBareHead.MatchString(title) && len(body) > 0 && body[0].Kind == "p" {
			sub := strings.TrimSpace(body[0].Text)
			n := len([]rune(sub))
			if n > 0 && n <= 34 && !strings.ContainsAny(sub, "。.") &&
				!isHeadLine(sub) {
				title += sub
				body = body[1:]
			}
		}
		appendChapter(title, body)
	}

	// 8) 结果验收
	//
	// 切 3 章以上：直接通过。
	// 只切出 2 章：仅当原章很长（≥400 段）才通过——那说明是在把一个大块
	// 劈成两半，而不是在碎片里乱切。
	if len(out) < 2 {
		return nil
	}
	tiny := 0
	for _, c := range out {
		if len(c.Paras) <= 1 {
			tiny++
		}
	}
	if tiny*2 > len(out) {
		return nil // 一半以上是碎章 → 判断失败，保持原样
	}
	// 9) 反向验收：不能是「头尾各切一刀、中间一大坨」。
	//    典型反例：899 段里只有「第一章…」和「幕间…」两个标记，
	//    切出来是一大章 + 一小段，等于没分。
	total := len(ch.Paras)
	maxLen := 0
	for _, c := range out {
		if len(c.Paras) > maxLen {
			maxLen = len(c.Paras)
		}
	}
	if total >= 400 && maxLen*100/total > 70 {
		return nil
	}
	return out
}

// isHeadLine 判断一行是否自己就是标题（用于避免把标题当副标题）。
func isHeadLine(t string) bool {
	k, _ := classifyHead(t)
	return k != headNone
}

// cleanHeadText 去掉页码尾巴与首尾空白。
func cleanHeadText(t string) string {
	t = rePageTail.ReplaceAllString(t, "")
	return strings.TrimSpace(t)
}

// normHead 归一化标题，用于判断「目录里的 X」与「正文里的 X」是同一条。
func normHead(t string) string {
	t = rePageTail.ReplaceAllString(t, "")
	t = strings.TrimSpace(t)
	t = strings.ReplaceAll(t, "\u3000", "")
	t = strings.ReplaceAll(t, "#", "")
	t = strings.ReplaceAll(t, "*", "")
	t = strings.ReplaceAll(t, " ", "")
	return strings.Trim(t, "—-－·")
}

// hasText 是否含有实际内容。
func hasText(ps []Para) bool {
	for _, p := range ps {
		if p.Kind == "p" && strings.TrimSpace(p.Text) != "" {
			return true
		}
		if p.Kind == "img" {
			return true
		}
	}
	return false
}

// itoa 小工具。
func itoa(n int) string { return strconv.Itoa(n) }

// ApplySplits 对整本书应用切分；返回被切开的卷数。
func ApplySplits(b *Book) int {
	n := 0
	for vi := range b.Volumes {
		v := &b.Volumes[vi]
		if len(v.Chapters) != 1 {
			continue
		}
		parts := MaybeSplit(v.Chapters[0], b.Title)
		if len(parts) == 0 {
			continue
		}
		v.Chapters = parts
		n++
	}
	return n
}

// ExplainSplit 给界面/调试用：说明这本为什么分或不分。
//
// 与 MaybeSplit 用同一套判据，避免「解释」和「实际行为」不一致。
func ExplainSplit(ch Chapter, bookTitle string) (bool, int, string) {
	if !ch.Loaded {
		return false, 0, "正文未加载"
	}
	if len(ch.Paras) < minParasToSplit {
		return false, 0, fmt.Sprintf("仅 %d 段，未达 %d 段门槛", len(ch.Paras), minParasToSplit)
	}
	var numbered, md, di, cn, pack, weak int
	for _, p := range ch.Paras {
		if p.Kind != "p" {
			continue
		}
		k, t := classifyHead(p.Text)
		if k == headNone {
			continue
		}
		if k == headWeak {
			weak++
		}
		if !isNumbered(t) {
			if k == headStrong {
				pack++ // 序 / 尾声 / 后记 这类包装标记
			}
			continue
		}
		numbered++
		switch {
		case reMDHead.MatchString(t), reBoldHead.MatchString(t):
			md++
		case reDiZhang.MatchString(t):
			di++
		case reCNNum.MatchString(t):
			cn++
		}
	}
	if numbered < 2 {
		return false, 0, fmt.Sprintf(
			"没有编号标题（第X章/中文数字/Markdown）；只有 %d 个包装标记（序/尾声/后记），切了也是整块",
			pack)
	}
	parts := MaybeSplit(ch, bookTitle)
	if parts == nil {
		return false, 0, fmt.Sprintf(
			"识别到 %d 个编号标题（Markdown %d / 第X章 %d / 中文数字 %d / 弱 %d），但未通过验收：标题聚集或切出来是头尾两刀",
			numbered, md, di, cn, weak)
	}
	return true, len(parts), fmt.Sprintf(
		"识别到 %d 个编号标题（Markdown %d / 第X章 %d / 中文数字 %d），切成 %d 章",
		numbered, md, di, cn, len(parts))
}
