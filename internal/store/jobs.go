package store

import (
	"sync"
	"time"
)

var jobsMu sync.Mutex

// Job 持久化的下载任务。
//
// 队列落盘的意义：关掉应用再打开，还没跑完的导出任务还在，
// 已完成的记录也还在（含产物路径）。
type Job struct {
	ID      string    `json:"id"`
	BookID  string    `json:"bookId"`
	Title   string    `json:"title"`
	Cover   string    `json:"cover"`
	Mode    string    `json:"mode"` // full / volume
	Volume  int       `json:"volume"`
	Stage   string    `json:"stage"`
	Done    int       `json:"done"`
	Total   int       `json:"total"`
	State   string    `json:"state"` // queued / running / done / failed / canceled
	Err     string    `json:"err,omitempty"`
	Path    string    `json:"path,omitempty"`
	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`
}

const jobsFile = "jobs.json"

// Jobs 读任务队列（最多 60 条）。
func Jobs() []Job {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	var list []Job
	_ = Load(jobsFile, &list)
	return list
}

// SaveJobs 写任务队列。
func SaveJobs(list []Job) {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	cp := make([]Job, len(list))
	copy(cp, list)
	if len(cp) > 60 {
		cp = cp[:60]
	}
	_ = Save(jobsFile, cp)
}

// ResetRunningJobs 上次异常退出留下的 running 改回 queued，返回改动条数。
func ResetRunningJobs() int {
	list := Jobs()
	n := 0
	for i := range list {
		if list[i].State == "running" {
			list[i].State = "queued"
			list[i].Updated = time.Now()
			n++
		}
	}
	if n > 0 {
		SaveJobs(list)
	}
	return n
}
