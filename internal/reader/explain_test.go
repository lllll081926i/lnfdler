package reader

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExplainSplit(t *testing.T) {
	dir := filepath.Join("testdata", "corpus")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Skip("无语料")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var d struct {
			VolTitle string   `json:"volTitle"`
			Paras    []string `json:"paras"`
		}
		_ = json.Unmarshal(b, &d)
		ch := Chapter{ID: "x", Title: d.VolTitle, Loaded: true}
		for _, p := range d.Paras {
			if p == "\x00IMG\x00" {
				continue
			}
			ch.Paras = append(ch.Paras, Para{Kind: "p", Text: p})
		}
		split, n, reason := ExplainSplit(ch, d.VolTitle)
		t.Logf("%-34s %5d段 → %v %2d章  %s",
			filepath.Base(f), len(ch.Paras), split, n, reason)
	}
}
