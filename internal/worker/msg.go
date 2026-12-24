package worker

import (
	"errors"
	"os"
	"strings"
	"unicode"

	"github.com/nlink-jp/mailparse"
	nethtml "golang.org/x/net/html"
)

const (
	maxMSGBytes       = 100 << 20
	maxExtractedRunes = 4 << 20
)

func processMSG(path string) Result {
	info, err := os.Stat(path)
	if err != nil {
		return Result{OK: false, ErrorCode: "file-missing", ErrorDetail: "无法读取原文件"}
	}
	if info.Size() > maxMSGBytes {
		return Result{OK: false, ErrorCode: "file-too-large", ErrorDetail: "邮件文件超过 100 MiB 安全上限"}
	}
	file, err := os.Open(path)
	if err != nil {
		return Result{OK: false, ErrorCode: "file-unreadable", ErrorDetail: "无法读取原文件"}
	}
	defer file.Close()

	message, err := mailparse.ParseMSG(file, mailparse.Options{
		MaxSize:         maxMSGBytes,
		MaxMessageDepth: 2,
		MaxMIMEDepth:    16,
		MaxParts:        500,
		MaxDecoded:      128 << 20,
		MaxHeaders:      1000,
		MaxHeaderBytes:  512 << 10,
	})
	if err != nil {
		code := "msg-invalid"
		detail := "无法解析 Outlook 邮件"
		switch {
		case errors.Is(err, mailparse.ErrTooLarge):
			code = "file-too-large"
			detail = "邮件内容超过安全上限"
		case errors.Is(err, mailparse.ErrNotMessage):
			code = "msg-not-recognized"
			detail = "文件内容不是可识别的 Outlook 邮件"
		}
		return Result{OK: false, ErrorCode: code, ErrorDetail: detail}
	}

	body := extractMailBody(message)
	sender := formatAddressLists(message.From)
	if sender == "" {
		sender = formatAddressLists(message.Sender)
	}
	recipients := joinParts(
		formatAddressLists(message.To),
		formatAddressLists(message.Cc),
		formatAddressLists(message.Bcc),
	)
	attachments := make([]string, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		name := strings.TrimSpace(attachment.Filename)
		if name != "" {
			attachments = append(attachments, name)
		}
	}

	title := cleanText(message.Subject)
	if title == "" {
		title = filepathBase(path)
	}
	return Result{
		OK:          true,
		Title:       limitText(title, 1000),
		Sender:      limitText(sender, 64<<10),
		Recipients:  limitText(recipients, 128<<10),
		Body:        limitText(body, maxExtractedRunes),
		Attachments: limitText(strings.Join(attachments, "\n"), 256<<10),
		MailDate:    message.Date,
	}
}

func extractMailBody(message *mailparse.Message) string {
	var plain []string
	var renderedHTML []string
	seen := map[string]bool{}
	for _, body := range message.Bodies {
		content := strings.TrimSpace(body.Content)
		if content == "" {
			continue
		}
		switch strings.ToLower(body.MediaType) {
		case "text/plain":
			content = cleanText(content)
			if content != "" && !seen["plain:"+content] {
				seen["plain:"+content] = true
				plain = append(plain, content)
			}
		case "text/html":
			content = htmlText(content)
			if content != "" && !seen["html:"+content] {
				seen["html:"+content] = true
				renderedHTML = append(renderedHTML, content)
			}
		}
	}
	if len(plain) > 0 {
		return strings.Join(plain, "\n\n")
	}
	return strings.Join(renderedHTML, "\n\n")
}

func htmlText(source string) string {
	root, err := nethtml.Parse(strings.NewReader(source))
	if err != nil {
		return cleanText(source)
	}
	var output strings.Builder
	var walk func(*nethtml.Node)
	block := map[string]bool{
		"address": true, "article": true, "aside": true, "blockquote": true,
		"br": true, "div": true, "footer": true, "h1": true, "h2": true,
		"h3": true, "h4": true, "h5": true, "h6": true, "header": true,
		"li": true, "main": true, "nav": true, "p": true, "section": true,
		"table": true, "tr": true,
	}
	skip := map[string]bool{
		"script": true, "style": true, "noscript": true, "template": true,
		"svg": true, "canvas": true, "object": true, "iframe": true,
	}
	walk = func(node *nethtml.Node) {
		if node.Type == nethtml.ElementNode && skip[strings.ToLower(node.Data)] {
			return
		}
		if node.Type == nethtml.TextNode {
			output.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
		if node.Type == nethtml.ElementNode && block[strings.ToLower(node.Data)] {
			output.WriteByte('\n')
		}
	}
	walk(root)
	return cleanText(output.String())
}

func formatAddressLists(lists []mailparse.AddressList) string {
	var values []string
	for _, list := range lists {
		for _, mailbox := range list.Mailboxes {
			value := strings.TrimSpace(mailbox.String())
			if value != "" {
				values = append(values, value)
			}
		}
	}
	return strings.Join(values, "; ")
}

func joinParts(parts ...string) string {
	var values []string
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			values = append(values, value)
		}
	}
	return strings.Join(values, "; ")
}

func cleanText(value string) string {
	value = strings.ReplaceAll(value, "\x00", "")
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	lines := strings.Split(value, "\n")
	cleaned := lines[:0]
	blank := false
	for _, line := range lines {
		line = strings.Map(func(r rune) rune {
			if r == '\t' || unicode.IsPrint(r) {
				return r
			}
			return -1
		}, line)
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			if len(cleaned) > 0 && !blank {
				cleaned = append(cleaned, "")
			}
			blank = true
			continue
		}
		cleaned = append(cleaned, line)
		blank = false
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

func limitText(value string, maxRunes int) string {
	if len([]rune(value)) <= maxRunes {
		return value
	}
	return string([]rune(value)[:maxRunes])
}

func filepathBase(path string) string {
	index := strings.LastIndexAny(path, `/\`)
	if index >= 0 && index+1 < len(path) {
		return path[index+1:]
	}
	return path
}
