package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"casebook/internal/library"
	"casebook/internal/testfixture"
)

type report struct {
	OK                bool   `json:"ok"`
	Library           string `json:"library"`
	Ready             int    `json:"ready"`
	MailHits          int    `json:"mail_hits"`
	OCRHits           int    `json:"ocr_hits"`
	AttachmentHits    int    `json:"attachment_hits"`
	OriginalUnchanged bool   `json:"original_unchanged"`
	Tagged            bool   `json:"tagged"`
	MultiLocated      bool   `json:"multi_located"`
	Elapsed           string `json:"elapsed"`
}

func main() {
	binary := flag.String("binary", "", "packaged Casebook executable")
	flag.Parse()
	if *binary == "" {
		fatal("必须通过 -binary 指定待验收的 Casebook 可执行文件")
	}
	started := time.Now()
	root, err := os.MkdirTemp("", "casebook-acceptance-")
	if err != nil {
		fatal(err.Error())
	}
	defer os.RemoveAll(root)
	msgPath := filepath.Join(root, "messages", "project-alpha.msg")
	imagePath := filepath.Join(root, "screenshots", "contract.png")
	if err := testfixture.WriteMSG(msgPath); err != nil {
		fatal(err.Error())
	}
	if err := testfixture.WritePNG(imagePath); err != nil {
		fatal(err.Error())
	}
	beforeMSG := hash(msgPath)
	beforeImage := hash(imagePath)

	lib, err := library.Init(root, *binary, "acceptance")
	if err != nil {
		fatal(err.Error())
	}
	defer lib.Close()
	waitFor(45*time.Second, func() bool {
		stats, _ := lib.Stats()
		return stats.Total == 2 && stats.Ready == 2
	})
	stats, _ := lib.Stats()
	mailHits, _ := lib.Search(library.SearchFilter{Query: "CASEBOOK_MAIL_TOKEN_2026"})
	ocrHits, _ := lib.Search(library.SearchFilter{Query: "CASEBOOK OCR"})
	attachmentHits, _ := lib.Search(library.SearchFilter{Query: "ATTACHMENT_ONLY_SECRET"})
	unchanged := beforeMSG == hash(msgPath) && beforeImage == hash(imagePath)
	if mailHits.Total != 1 || ocrHits.Total != 1 || attachmentHits.Total != 0 || !unchanged {
		fatal("基础处理或隔离验收失败")
	}

	itemID := mailHits.Items[0].ID
	if err := lib.AddTags([]string{itemID}, []string{"项目:甲", "状态:待复核"}); err != nil {
		fatal(err.Error())
	}
	project, err := lib.CreateNode(0, "项目")
	if err != nil {
		fatal(err.Error())
	}
	evidence, err := lib.CreateNode(project, "证据")
	if err != nil {
		fatal(err.Error())
	}
	annual, err := lib.CreateNode(0, "年度归档")
	if err != nil {
		fatal(err.Error())
	}
	if err := lib.AddToNode([]string{itemID}, evidence); err != nil {
		fatal(err.Error())
	}
	if err := lib.AddToNode([]string{itemID}, annual); err != nil {
		fatal(err.Error())
	}
	item, _ := lib.GetItem(itemID)
	tagged := len(item.Tags) == 2
	multiLocated := len(item.Locations) == 2
	if !tagged || !multiLocated {
		fatal("标签或多归属虚拟目录验收失败")
	}

	result := report{
		OK:                true,
		Library:           root,
		Ready:             stats.Ready,
		MailHits:          mailHits.Total,
		OCRHits:           ocrHits.Total,
		AttachmentHits:    attachmentHits.Total,
		OriginalUnchanged: unchanged,
		Tagged:            tagged,
		MultiLocated:      multiLocated,
		Elapsed:           time.Since(started).Round(time.Millisecond).String(),
	}
	encoded, _ := json.MarshalIndent(result, "", "  ")
	fmt.Println(string(encoded))
}

func hash(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		fatal(err.Error())
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func waitFor(timeout time.Duration, condition func() bool) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	fatal("验收处理超时")
}

func fatal(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
