package catalog

import "regexp"

var (
	reInputPos = regexp.MustCompile(`\[input_pos\][^\[\]]*\[/input_pos\]`)
	reEditNote = regexp.MustCompile(`\[i=[^\]]*\][^\[]*编辑[^\[]*\[/i\]`)
	reBBCode   = regexp.MustCompile(`\[/?(?:b|i|u|s|size|color|font|align|quote|url|img|code|spoiler|hide)[^\]]*\]`)
	reCoords   = regexp.MustCompile(`\b\d{5,}(?:,\d+){2,}\b`)
)
