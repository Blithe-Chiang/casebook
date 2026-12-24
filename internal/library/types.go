package library

import "time"

const FormatVersion = 1

const (
	StatusQueued     = "queued"
	StatusProcessing = "processing"
	StatusReady      = "ready"
	StatusFailed     = "failed"
)

const (
	KindMSG   = "msg"
	KindImage = "image"
)

type Manifest struct {
	FormatVersion int       `json:"format_version"`
	ID            string    `json:"id"`
	CreatedAt     time.Time `json:"created_at"`
}

type Item struct {
	ID            string    `json:"id"`
	RelPath       string    `json:"rel_path"`
	Kind          string    `json:"kind"`
	Status        string    `json:"status"`
	Error         string    `json:"error,omitempty"`
	ErrorDetail   string    `json:"error_detail,omitempty"`
	ContentHash   string    `json:"content_hash,omitempty"`
	ProcessedHash string    `json:"processed_hash,omitempty"`
	Size          int64     `json:"size"`
	ModTime       time.Time `json:"mod_time"`
	Missing       bool      `json:"missing"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Title         string    `json:"title,omitempty"`
	Sender        string    `json:"sender,omitempty"`
	Recipients    string    `json:"recipients,omitempty"`
	Body          string    `json:"body,omitempty"`
	OCRText       string    `json:"ocr_text,omitempty"`
	Attachments   string    `json:"attachments,omitempty"`
	MailDate      time.Time `json:"mail_date,omitempty"`
	Tags          []string  `json:"tags"`
	Locations     []string  `json:"locations"`
	Snippet       string    `json:"snippet,omitempty"`
}

type SearchFilter struct {
	Query   string
	Tags    []string
	NodeID  int64
	Kind    string
	Status  string
	Missing *bool
	Limit   int
	Offset  int
}

type SearchResult struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}

type Stats struct {
	Total      int `json:"total"`
	Ready      int `json:"ready"`
	Queued     int `json:"queued"`
	Processing int `json:"processing"`
	Failed     int `json:"failed"`
	Missing    int `json:"missing"`
	MSG        int `json:"msg"`
	Image      int `json:"image"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type VirtualNode struct {
	ID       int64  `json:"id"`
	ParentID int64  `json:"parent_id"`
	TreeID   int64  `json:"tree_id"`
	Name     string `json:"name"`
	Depth    int    `json:"depth"`
	ItemIDs  []string
}

type Document struct {
	ItemID      string
	ContentHash string
	Kind        string
	Title       string
	Sender      string
	Recipients  string
	Body        string
	OCRText     string
	Attachments string
	MailDate    time.Time
}
