package worker

import "time"

const CommandName = "__casebook-worker"

type Job struct {
	Kind   string `json:"kind"`
	Input  string `json:"input"`
	Output string `json:"output"`
}

type Result struct {
	OK          bool      `json:"ok"`
	ErrorCode   string    `json:"error_code,omitempty"`
	ErrorDetail string    `json:"error_detail,omitempty"`
	Title       string    `json:"title,omitempty"`
	Sender      string    `json:"sender,omitempty"`
	Recipients  string    `json:"recipients,omitempty"`
	Body        string    `json:"body,omitempty"`
	OCRText     string    `json:"ocr_text,omitempty"`
	Attachments string    `json:"attachments,omitempty"`
	MailDate    time.Time `json:"mail_date,omitempty"`
}
