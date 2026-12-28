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

const (
	SortColumnType   = "type"
	SortColumnTitle  = "title"
	SortColumnSource = "source"
	SortColumnDate   = "date"
	SortColumnStatus = "status"
)

type Manifest struct {
	FormatVersion int       `json:"format_version"`
	ID            string    `json:"id"`
	CreatedAt     time.Time `json:"created_at"`
}

type Item struct {
	ID            string            `json:"id"`
	RelPath       string            `json:"rel_path"`
	Kind          string            `json:"kind"`
	Status        string            `json:"status"`
	Error         string            `json:"error,omitempty"`
	ErrorDetail   string            `json:"error_detail,omitempty"`
	ContentHash   string            `json:"content_hash,omitempty"`
	ProcessedHash string            `json:"processed_hash,omitempty"`
	OCREngine     string            `json:"ocr_engine,omitempty"`
	OCRVersion    string            `json:"ocr_engine_version,omitempty"`
	OCRSignature  string            `json:"ocr_signature,omitempty"`
	RefreshStatus string            `json:"refresh_status,omitempty"`
	RefreshError  string            `json:"refresh_error,omitempty"`
	RefreshDetail string            `json:"refresh_error_detail,omitempty"`
	Size          int64             `json:"size"`
	ModTime       time.Time         `json:"mod_time"`
	Missing       bool              `json:"missing"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
	Title         string            `json:"title,omitempty"`
	Sender        string            `json:"sender,omitempty"`
	Recipients    string            `json:"recipients,omitempty"`
	Body          string            `json:"body,omitempty"`
	OCRText       string            `json:"ocr_text,omitempty"`
	Attachments   string            `json:"attachments,omitempty"`
	MailDate      time.Time         `json:"mail_date,omitempty"`
	Tags          []string          `json:"tags"`
	Locations     []VirtualLocation `json:"locations"`
	Snippet       string            `json:"snippet,omitempty"`
}

type VirtualLocation struct {
	NodeID int64  `json:"node_id"`
	Path   string `json:"path"`
}

type SearchFilter struct {
	Query          string
	Tags           []string
	NodeID         int64
	Kind           string
	Status         string
	RefreshStatus  string
	Missing        *bool
	Unorganized    bool
	DateFrom       time.Time
	DateTo         time.Time
	SortColumn     string
	SortDescending bool
	Limit          int
	Offset         int
}

type SearchResult struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}

type ScanHealth struct {
	LastAttempt  time.Time
	LastSuccess  time.Time
	LastError    string
	WatcherError string
}

type Stats struct {
	Total         int `json:"total"`
	Ready         int `json:"ready"`
	Unorganized   int `json:"unorganized"`
	Queued        int `json:"queued"`
	Processing    int `json:"processing"`
	Failed        int `json:"failed"`
	RefreshFailed int `json:"refresh_failed"`
	Missing       int `json:"missing"`
	MSG           int `json:"msg"`
	Image         int `json:"image"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type VirtualNode struct {
	ID           int64  `json:"id"`
	ParentID     int64  `json:"parent_id"`
	TreeID       int64  `json:"tree_id"`
	Name         string `json:"name"`
	Depth        int    `json:"depth"`
	DirectCount  int    `json:"direct_count"`
	SubtreeCount int    `json:"subtree_count"`
}

type NodeDeletionImpact struct {
	NodeCount         int
	LinkCount         int
	ItemCount         int
	RetainedItemCount int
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
