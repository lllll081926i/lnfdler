package reader

import (
	"lnfdler/internal/lnfun"
)

// ChapterBodyStub 便于在不联网的情况下构造 convertParas 的输入。
type ChapterBodyStub struct {
	paras []struct {
		kind string
		text string
	}
	html string
}

func convertStub(s *ChapterBodyStub) []Para {
	body := &lnfun.ChapterBody{HTML: s.html}
	for i, p := range s.paras {
		body.Paragraphs = append(body.Paragraphs, lnfun.Paragraph{
			No: i + 1, Kind: p.kind, Text: p.text,
		})
	}
	return convertParas(body)
}
