package store

import (
	"testing"
)

func TestJobsPersist(t *testing.T) {
	fresh(t)
	list := []Job{
		{ID: "a", BookID: "1", Title: "A", State: "running"},
		{ID: "b", BookID: "2", Title: "B", State: "done", Path: "/tmp/x.epub"},
	}
	SaveJobs(list)
	got := Jobs()
	if len(got) != 2 {
		t.Fatalf("队列 %d 条", len(got))
	}
	if got[1].Path != "/tmp/x.epub" {
		t.Errorf("产物路径丢失: %+v", got[1])
	}
	if n := ResetRunningJobs(); n != 1 {
		t.Errorf("应重置 1 条，实际 %d", n)
	}
	for _, j := range Jobs() {
		if j.State == "running" {
			t.Error("仍有 running")
		}
	}
}

func TestJobsCap(t *testing.T) {
	fresh(t)
	var list []Job
	for i := 0; i < 100; i++ {
		list = append(list, Job{ID: string(rune('a' + i%26))})
	}
	SaveJobs(list)
	if n := len(Jobs()); n > 60 {
		t.Errorf("上限失效: %d", n)
	}
}
