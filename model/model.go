package model

type Post struct {
	Id        string `json:"id"`
	User      string `json:"user"`
	Message   string `json:"message"`
	Url       string `json:"url"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"` // RFC3339, e.g. "2025-04-27T10:00:00Z"  ← 新增
}

type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Age      int64  `json:"age"`
	Gender   string `json:"gender"`
}
