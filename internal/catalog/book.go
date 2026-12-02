package catalog

// Book 目录里的一条书。
type Book struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Author       string   `json:"author"`
	Illustrator  string   `json:"illustrator,omitempty"`
	Translator   string   `json:"translator,omitempty"`
	Poster       string   `json:"poster,omitempty"`
	Cover        string   `json:"cover"`
	Summary      string   `json:"summary"`
	Tags         []string `json:"tags"`
	Status       string   `json:"status"` // 连载中 / 已完结
	Work         WorkType `json:"work"`
	Words        int      `json:"words"`
	Chapters     int      `json:"chapters"`
	Volumes      int      `json:"volumes"`
	Score        float64  `json:"score"`
	RatingCount  int      `json:"ratingCount"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
	EPUBReady    bool     `json:"epubReady"`
	RankPosition int      `json:"rankPosition,omitempty"`
	URL          string   `json:"url"`
}
