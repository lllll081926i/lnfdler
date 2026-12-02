// Package epub 按《轻小说 / EPUB 3 制作与返修 · 规则总集》生成可重排 EPUB 3。
//
// 遵守的硬性规则（见 rules §2/§3/§4/§9）：
//   - mimetype 是 ZIP 首条、内容精确、ZIP_STORED
//   - 只产出 EPUB 3：不生成 toc.ncx、不写 guide、不写旧式 <meta name="cover">
//   - nav.xhtml 恰好一个 nav[epub:type=toc]，链接相对 nav 自身
//   - OPF 里 dcterms:modified 每次构建重新生成
//   - 有封面才写 properties="cover-image"，没有就不虚构
//   - 正文段落用 CSS 缩进，只有首段 class="first"
//   - 插图 div.illustration，封面页 Cover.xhtml，目录 nav.xhtml
//   - 文件名：Text/ChNNN.xhtml、Images/Fig-NN.jpg、Styles/style.css
package epub

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Item 图片资源。
type Item struct {
	// ID manifest 里的唯一 id（img001）
	ID string
	// Href 相对 OEBPS 的路径（Images/Fig-01.jpg）
	Href string
	// MediaType 如 image/jpeg
	MediaType string
	Data      []byte
	Width     int
	Height    int
	// IsCover 全书封面
	IsCover bool
	// Alt 替代文本
	Alt string
}

// Block 正文块。
type Block struct {
	// Kind: "p" 段落 / "img" 插图 / "h" 小节标题 / "blank"
	Kind  string
	Text  string
	HTML  string
	Image *Item
	Alt   string
}

// Chapter 一章 = 一个 XHTML 文件。
type Chapter struct {
	Title  string
	Blocks []Block
}

// Volume 一卷，含若干章与可选卷封面。
type Volume struct {
	Title    string
	Cover    *Item
	Chapters []Chapter
}

// Book 待写出的书。
type Book struct {
	Title       string
	Author      string
	Language    string
	Publisher   string
	Description string
	Subject     []string
	Source      string
	Identifier  string
	Cover       *Item
	Volumes     []Volume
	Modified    time.Time
}

// Stats 生成统计。
type Stats struct {
	Chapters int
	Images   int
	Bytes    int
	Files    int
}

// 目录布局（相对 OEBPS/）。
const (
	dirText   = "Text"
	dirImages = "Images"
	dirStyles = "Styles"
)

// Write 生成 EPUB 字节流。
func Write(b *Book) ([]byte, Stats, error) {
	if b.Identifier == "" {
		b.Identifier = "urn:uuid:" + newUUID()
	}
	if b.Modified.IsZero() {
		b.Modified = time.Now()
	}
	if b.Language == "" {
		b.Language = "zh-CN"
	}

	// ---- 收集图片并统一命名 ----
	type imgEntry struct {
		it  *Item
		ext string
	}
	var images []*Item
	// 用指针身份去重：同一个 *Item 只入包一次（卷封面与全书封面常指向同一对象）
	seenPtr := map[*Item]*Item{}
	seenKey := map[string]*Item{}
	addImg := func(it *Item, hint string) *Item {
		if it == nil || len(it.Data) == 0 {
			return nil
		}
		if prev, ok := seenPtr[it]; ok {
			return prev
		}
		key := it.Href
		if key == "" {
			key = fmt.Sprintf("%x", sha1sum(hint))
		}
		if prev, ok := seenKey[key]; ok && key != "" {
			seenPtr[it] = prev
			return prev
		}
		seenPtr[it] = it
		if key != "" {
			seenKey[key] = it
		}
		images = append(images, it)
		return it
	}

	var chapters []*chapterFile
	for vi := range b.Volumes {
		v := &b.Volumes[vi]
		if v.Cover != nil {
			v.Cover = addImg(v.Cover, "volcover:"+v.Title)
		}
		for ci := range v.Chapters {
			ch := &v.Chapters[ci]
			for bi := range ch.Blocks {
				if ch.Blocks[bi].Image != nil {
					ch.Blocks[bi].Image = addImg(ch.Blocks[bi].Image, ch.Title+"#"+fmt.Sprint(bi))
				}
			}
			chapters = append(chapters, &chapterFile{Vol: vi, Ch: ci, V: v, C: ch})
		}
	}
	if b.Cover != nil {
		b.Cover = addImg(b.Cover, "cover")
		if b.Cover != nil {
			b.Cover.IsCover = true
		}
	}

	// 命名：Images/Fig-NN.ext、Text/ChNNN.xhtml
	sort.SliceStable(images, func(i, j int) bool {
		// 封面放最前，其余保持插入顺序
		if images[i].IsCover != images[j].IsCover {
			return images[i].IsCover
		}
		return false
	})
	for i, it := range images {
		it.ID = fmt.Sprintf("img%03d", i+1)
		if it.Href == "" || !strings.HasPrefix(it.Href, dirImages+"/") {
			it.Href = fmt.Sprintf("%s/Fig-%02d%s", dirImages, i+1, extOf(it.MediaType))
		}
	}
	for i, cf := range chapters {
		cf.Href = fmt.Sprintf("%s/Ch%03d.xhtml", dirText, i+1)
	}

	if len(chapters) == 0 {
		return nil, Stats{}, fmt.Errorf("没有可写入的章节")
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// [1] mimetype：必须首条、STORED、无 extra field
	mw, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		return nil, Stats{}, err
	}
	if _, err := mw.Write([]byte("application/epub+zip")); err != nil {
		return nil, Stats{}, err
	}

	files := 1
	writeEntry := func(name string, data []byte, method uint16) error {
		h := &zip.FileHeader{Name: name, Method: method}
		h.Modified = b.Modified
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		files++
		return nil
	}
	writeDeflated := func(name string, data []byte) error {
		return writeEntry(name, data, zip.Deflate)
	}

	// [2] META-INF/container.xml
	if err := writeDeflated("META-INF/container.xml", []byte(containerXML)); err != nil {
		return nil, Stats{}, err
	}
	// [3] 样式
	if err := writeDeflated("OEBPS/"+dirStyles+"/style.css", []byte(styleCSS)); err != nil {
		return nil, Stats{}, err
	}
	// [4] 封面页
	if b.Cover != nil {
		if err := writeDeflated("OEBPS/Cover.xhtml", []byte(coverXHTML(b))); err != nil {
			return nil, Stats{}, err
		}
	}
	// [5] 章节
	stats := Stats{}
	for _, cf := range chapters {
		xhtml := chapterXHTML(b, cf)
		if err := writeDeflated("OEBPS/"+cf.Href, []byte(xhtml)); err != nil {
			return nil, Stats{}, err
		}
		stats.Chapters++
	}
	// [6] nav.xhtml（恰好一个 toc）
	if err := writeDeflated("OEBPS/nav.xhtml", []byte(navXHTML(b, chapters))); err != nil {
		return nil, Stats{}, err
	}
	// [7] content.opf
	if err := writeDeflated("OEBPS/content.opf", []byte(opfXML(b, chapters, images))); err != nil {
		return nil, Stats{}, err
	}
	// [8] 图片：JPG/PNG/GIF/WebP 自身已压缩，用 STORE 避免无意义的 Deflate 占满 CPU；SVG 仍走 Deflate
	for _, it := range images {
		method := zip.Store
		if strings.EqualFold(it.MediaType, "image/svg+xml") {
			method = zip.Deflate
		}
		if err := writeEntry("OEBPS/"+it.Href, it.Data, method); err != nil {
			return nil, Stats{}, err
		}
		stats.Images++
	}

	if err := zw.Close(); err != nil {
		return nil, Stats{}, err
	}
	out := buf.Bytes()
	stats.Bytes = len(out)
	stats.Files = files
	return out, stats, nil
}

// chapterFile 章节在书里的位置。
type chapterFile struct {
	Vol, Ch int
	V       *Volume
	C       *Chapter
	Href    string
}

func (c *chapterFile) Anchor() string {
	base := path.Base(c.Href)
	return strings.TrimSuffix(base, ".xhtml")
}

// ---- XML 片段 ----

const containerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>
`

// styleCSS 按规则 §9.2（轻小说正文）+ §9.3（标题居中）编写。
const styleCSS = `@charset "UTF-8";
html, body { margin: 0; padding: 0; }
body { line-height: 1.8; }
h1 { font-size: 1.5em; font-weight: bold; text-align: center; text-indent: 0;
     margin: 2em 0 1em; line-height: 1.4em; }
h2 { font-size: 1.2em; font-weight: bold; text-align: center; text-indent: 0;
     margin: 1.5em 0 .8em; line-height: 1.4em; }
h3 { font-size: 1.1em; font-weight: bold; text-align: center; text-indent: 0;
     margin: 1.2em 0 .6em; }
p { margin: .5em 0; text-indent: 2em; text-align: justify;
    text-justify: inter-ideograph; line-height: 1.8em;
    overflow-wrap: break-word; hanging-punctuation: allow-end;
    orphans: 2; widows: 2; }
p.first { text-indent: 0; }
p.info { font-size: .9em; color: #666; text-indent: 0; text-align: center; margin: .3em 0; }
p.separator { text-align: center; margin: 2em 0; color: #999; text-indent: 0; }
div.illustration { text-align: center; margin: 1em 0; break-inside: avoid; }
div.illustration img { max-width: 100%; height: auto; }
div.volume-title { text-align: center; margin: 3em 0; break-after: page; }
div.volume-title img { max-width: 100%; height: auto; }
div.cover { margin: 0; padding: 0; text-align: center; }
div.cover img { max-width: 100%; max-height: 100%; height: auto; }
ruby { ruby-align: center; }
rt { font-size: 0.5em; }
rp { display: none; }
`

func coverXHTML(b *Book) string {
	alt := esc(firstNonEmpty(b.Cover.Alt, b.Title+" 封面"))
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="%s" xml:lang="%s">
<head>
  <meta charset="utf-8"/>
  <title>封面</title>
  <link href="%s/style.css" type="text/css" rel="stylesheet"/>
</head>
<body>
  <div class="cover"><img src="%s" alt="%s"/></div>
</body>
</html>
`, b.Language, b.Language, dirStyles, esc(b.Cover.Href), alt)
}

func chapterXHTML(b *Book, cf *chapterFile) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	sb.WriteString(`<!DOCTYPE html>` + "\n")
	sb.WriteString(fmt.Sprintf(
		`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="%s" xml:lang="%s">`+"\n",
		b.Language, b.Language))
	sb.WriteString("<head>\n  <meta charset=\"utf-8\"/>\n")
	sb.WriteString("  <title>" + esc(validXML(cf.C.Title)) + "</title>\n")
	sb.WriteString("  <link href=\"../" + dirStyles + "/style.css\" type=\"text/css\" rel=\"stylesheet\"/>\n")
	sb.WriteString("</head>\n<body")
	if cf.Ch == 0 {
		sb.WriteString(fmt.Sprintf(` id="%s"`, cf.Anchor()))
	}
	sb.WriteString(">\n")

	// 卷首：卷标题 + 卷封面
	if cf.Ch == 0 {
		sb.WriteString(`  <div class="volume-title">` + "\n")
		if cf.V.Cover != nil {
			sb.WriteString(fmt.Sprintf(`    <img src="../%s" alt="%s"/>`+"\n", esc(cf.V.Cover.Href), esc(validXML(cf.V.Title))))
		} else {
			sb.WriteString("    <h1>" + esc(validXML(cf.V.Title)) + "</h1>\n")
		}
		sb.WriteString("  </div>\n")
	}

	if cf.C.Title != "" {
		sb.WriteString("  <h2>" + esc(validXML(cf.C.Title)) + "</h2>\n")
	}

	firstPara := true
	for _, blk := range cf.C.Blocks {
		switch blk.Kind {
		case "img":
			if blk.Image == nil {
				continue
			}
			alt := firstNonEmpty(blk.Alt, blk.Image.Alt, cf.C.Title, "插图")
			sb.WriteString(fmt.Sprintf("  <div class=\"illustration\"><img src=\"../%s\" alt=\"%s\"/></div>\n",
				esc(blk.Image.Href), esc(validXML(alt))))
		case "h":
			if t := strings.TrimSpace(blk.Text); t != "" {
				sb.WriteString("  <h3>" + esc(validXML(t)) + "</h3>\n")
			}
		case "blank":
			sb.WriteString("  <p class=\"separator\">&#160;</p>\n")
		default:
			cls := ""
			if firstPara {
				cls = ` class="first"`
				firstPara = false
			}
			if blk.HTML != "" {
				sb.WriteString("  <p" + cls + ">" + sanitizeXMLInline(blk.HTML) + "</p>\n")
				continue
			}
			t := strings.TrimSpace(validXML(blk.Text))
			if t == "" {
				sb.WriteString("  <p class=\"separator\">&#160;</p>\n")
				continue
			}
			sb.WriteString("  <p" + cls + ">" + esc(t) + "</p>\n")
		}
	}
	sb.WriteString("</body>\n</html>\n")
	return sb.String()
}

// navXHTML 生成 Navigation Document：卷为一级、章为二级。
func navXHTML(b *Book, chapters []*chapterFile) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	sb.WriteString(`<!DOCTYPE html>` + "\n")
	sb.WriteString(fmt.Sprintf(
		`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="%s" xml:lang="%s">`+"\n",
		b.Language, b.Language))
	sb.WriteString("<head>\n  <meta charset=\"utf-8\"/>\n  <title>目录</title>\n")
	sb.WriteString("  <link href=\"" + dirStyles + "/style.css\" type=\"text/css\" rel=\"stylesheet\"/>\n")
	sb.WriteString("</head>\n<body>\n")
	sb.WriteString("  <nav epub:type=\"toc\" id=\"toc\">\n    <h1>目录</h1>\n    <ol>\n")

	// 按卷分组（保持网站顺序）
	type grp struct {
		vol   int
		title string
		items []*chapterFile
	}
	var groups []*grp
	byVol := map[int]*grp{}
	for _, cf := range chapters {
		g := byVol[cf.Vol]
		if g == nil {
			g = &grp{vol: cf.Vol, title: cf.V.Title}
			byVol[cf.Vol] = g
			groups = append(groups, g)
		}
		g.items = append(g.items, cf)
	}
	multiVol := len(groups) > 1
	for _, g := range groups {
		if multiVol {
			// 卷作为一级条目，指向该卷首章
			sb.WriteString(fmt.Sprintf("      <li><a href=\"%s\">%s</a>\n        <ol>\n",
				esc(g.items[0].Href), esc(validXML(g.title))))
			for _, cf := range g.items {
				sb.WriteString(fmt.Sprintf("          <li><a href=\"%s\">%s</a></li>\n",
					esc(cf.Href), esc(validXML(firstNonEmpty(cf.C.Title, g.title)))))
			}
			sb.WriteString("        </ol>\n      </li>\n")
			continue
		}
		for _, cf := range g.items {
			sb.WriteString(fmt.Sprintf("      <li><a href=\"%s\">%s</a></li>\n",
				esc(cf.Href), esc(validXML(firstNonEmpty(cf.C.Title, g.title)))))
		}
	}
	sb.WriteString("    </ol>\n  </nav>\n")

	// landmarks：只标真实存在的地标
	sb.WriteString("  <nav epub:type=\"landmarks\" hidden=\"hidden\">\n    <h2>地标</h2>\n    <ol>\n")
	if b.Cover != nil {
		sb.WriteString("      <li><a epub:type=\"cover\" href=\"Cover.xhtml\">封面</a></li>\n")
	}
	// nav.xhtml 不在 spine 中，landmarks 不能指向它（RSC-011）

	sb.WriteString(fmt.Sprintf("      <li><a epub:type=\"bodymatter\" href=\"%s\">正文</a></li>\n", esc(chapters[0].Href)))
	sb.WriteString("    </ol>\n  </nav>\n")
	sb.WriteString("</body>\n</html>\n")
	return sb.String()
}

func opfXML(b *Book, chapters []*chapterFile, images []*Item) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sb.WriteString(fmt.Sprintf(
		`<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="BookId" xml:lang="%s">`+"\n",
		b.Language))
	sb.WriteString(`  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + "\n")
	sb.WriteString(`    <dc:identifier id="BookId">` + esc(b.Identifier) + `</dc:identifier>` + "\n")
	sb.WriteString(`    <dc:title>` + esc(validXML(b.Title)) + `</dc:title>` + "\n")
	sb.WriteString(`    <dc:language>` + esc(b.Language) + `</dc:language>` + "\n")
	if b.Author != "" {
		sb.WriteString(`    <dc:creator id="creator">` + esc(validXML(b.Author)) + `</dc:creator>` + "\n")
		sb.WriteString(`    <meta refines="#creator" property="role" scheme="marc:relators">aut</meta>` + "\n")
	}
	if b.Publisher != "" {
		sb.WriteString(`    <dc:publisher>` + esc(validXML(b.Publisher)) + `</dc:publisher>` + "\n")
	}
	if b.Source != "" {
		sb.WriteString(`    <dc:source>` + esc(b.Source) + `</dc:source>` + "\n")
	}
	if b.Description != "" {
		sb.WriteString(`    <dc:description>` + esc(validXML(b.Description)) + `</dc:description>` + "\n")
	}
	for _, s := range b.Subject {
		if strings.TrimSpace(s) == "" {
			continue
		}
		sb.WriteString(`    <dc:subject>` + esc(validXML(s)) + `</dc:subject>` + "\n")
	}
	// 每次构建重新生成
	sb.WriteString(`    <meta property="dcterms:modified">` + b.Modified.UTC().Format("2006-01-02T15:04:05Z") + `</meta>` + "\n")
	sb.WriteString("  </metadata>\n  <manifest>\n")

	sb.WriteString(`    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
	sb.WriteString(`    <item id="style" href="` + dirStyles + `/style.css" media-type="text/css"/>` + "\n")
	if b.Cover != nil {
		sb.WriteString(`    <item id="coverpage" href="Cover.xhtml" media-type="application/xhtml+xml"/>` + "\n")
	}
	for i, cf := range chapters {
		sb.WriteString(fmt.Sprintf(`    <item id="c%03d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i+1, esc(cf.Href)))
	}
	for _, it := range images {
		props := ""
		if it.IsCover {
			props = ` properties="cover-image"`
		}
		sb.WriteString(fmt.Sprintf(`    <item id="%s" href="%s" media-type="%s"%s/>`+"\n",
			esc(it.ID), esc(it.Href), esc(it.MediaType), props))
	}
	sb.WriteString("  </manifest>\n  <spine>\n")
	if b.Cover != nil {
		sb.WriteString(`    <itemref idref="coverpage"/>` + "\n")
	}
	for i := range chapters {
		sb.WriteString(fmt.Sprintf(`    <itemref idref="c%03d"/>`+"\n", i+1))
	}
	sb.WriteString("  </spine>\n</package>\n")
	return sb.String()
}

// ---- 工具 ----

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

func sha1sum(s string) []byte {
	var h [20]byte
	// 简易 FNV 展开，避免引入 crypto/sha1（仅用于命名去重）
	x := uint64(1469598103934665603)
	for i := 0; i < len(s); i++ {
		x ^= uint64(s[i])
		x *= 1099511628211
	}
	for i := 0; i < 8; i++ {
		h[i] = byte(x >> (8 * i))
		h[8+i] = byte(x >> (8 * (7 - i)))
	}
	return h[:]
}

func extOf(mediaType string) string {
	switch strings.ToLower(mediaType) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	}
	return ".jpg"
}

// ImageSize 解码图片尺寸。
func ImageSize(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

var (
	escReplacer = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
)

func esc(s string) string { return escReplacer.Replace(s) }

func validXML(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return strings.ToValidUTF8(s, "")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// sanitizeXMLInline 只放行**配对平衡**的安全行内标签（ruby/rt/rp/sup/sub/em/strong/i/b/span/br）。
func sanitizeXMLInline(s string) string {
	type tok struct {
		raw  string
		name string
		cls  bool
		keep bool
	}
	var toks []tok
	i := 0
	for i < len(s) {
		if s[i] == '<' {
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				toks = append(toks, tok{raw: s[i:]})
				break
			}
			raw := s[i : i+j+1]
			inner := strings.TrimSpace(raw[1 : len(raw)-1])
			closing := strings.HasPrefix(inner, "/")
			inner = strings.TrimPrefix(inner, "/")
			inner = strings.TrimSuffix(inner, "/")
			if f := strings.Fields(inner); len(f) > 0 {
				inner = f[0]
			}
			toks = append(toks, tok{raw: raw, name: inner, cls: closing})
			i += j + 1
			continue
		}
		k := strings.IndexByte(s[i:], '<')
		if k < 0 {
			toks = append(toks, tok{raw: s[i:]})
			break
		}
		toks = append(toks, tok{raw: s[i : i+k]})
		i += k
	}
	allowed := map[string]bool{
		"ruby": true, "rt": true, "rp": true, "sup": true, "sub": true,
		"em": true, "strong": true, "i": true, "b": true, "span": true,
	}
	var stack []int
	for k := range toks {
		t := &toks[k]
		if t.name == "" || !allowed[t.name] {
			continue
		}
		if !t.cls {
			stack = append(stack, k)
			continue
		}
		if len(stack) > 0 && toks[stack[len(stack)-1]].name == t.name {
			toks[stack[len(stack)-1]].keep = true
			t.keep = true
			stack = stack[:len(stack)-1]
		}
	}
	var sb strings.Builder
	for _, t := range toks {
		if t.name == "" {
			sb.WriteString(esc(t.raw))
			continue
		}
		if t.keep {
			sb.WriteString(t.raw)
		} else {
			sb.WriteString(esc(t.raw))
		}
	}
	return sb.String()
}

// FileName 生成安全文件名。
func FileName(s string) string {
	s = strings.TrimSpace(s)
	for _, b := range []string{"/", "\\", ":", "*", "?", `"`, "<", ">", "|", "\n", "\r", "\t"} {
		s = strings.ReplaceAll(s, b, "_")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		s = "book"
	}
	if utf8.RuneCountInString(s) > 90 {
		s = string([]rune(s)[:90])
	}
	return s
}

// 繁简判定：特征字对消。
var (
	tradChars = map[rune]bool{
		'這': true, '個': true, '們': true, '來': true, '說': true, '時': true,
		'會': true, '為': true, '對': true, '麼': true, '樣': true, '裡': true,
		'嗎': true, '後': true, '發': true, '書': true, '學': true, '國': true,
		'語': true, '還': true, '愛': true, '從': true, '沒': true, '現': true,
	}
	simpleChars = map[rune]bool{
		'这': true, '个': true, '们': true, '来': true, '说': true, '时': true,
		'会': true, '为': true, '对': true, '么': true, '样': true, '里': true,
		'吗': true, '后': true, '发': true, '书': true, '学': true, '国': true,
		'语': true, '还': true, '爱': true, '从': true, '没': true, '现': true,
	}
)

// GuessLanguage 按正文猜简/繁。
func GuessLanguage(sample string) string {
	var trad, simp int
	for _, r := range sample {
		if tradChars[r] {
			trad++
		} else if simpleChars[r] {
			simp++
		}
	}
	if trad > simp {
		return "zh-Hant"
	}
	return "zh-CN"
}
