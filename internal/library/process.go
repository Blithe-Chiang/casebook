package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"casebook/internal/ocr"
	"casebook/internal/worker"
)

const processingTimeout = 5 * time.Minute

func (l *Library) processingLoop() {
	defer l.wg.Done()
	for {
		if l.ctx.Err() != nil {
			return
		}
		if l.paused.Load() {
			select {
			case <-l.ctx.Done():
				return
			case <-l.kick:
			}
			continue
		}
		itemID, refresh, ok := l.nextQueued()
		if !ok {
			select {
			case <-l.ctx.Done():
				return
			case <-l.kick:
			}
			continue
		}
		l.processItem(itemID, refresh)
		l.signalKick()
	}
}

func (l *Library) nextQueued() (string, bool, bool) {
	var id string
	err := l.catalog.QueryRow(`
		SELECT id FROM items
		WHERE status = ? AND missing = 0
		ORDER BY updated_at ASC, id ASC LIMIT 1`, StatusQueued).Scan(&id)
	if err == nil {
		return id, false, true
	}
	err = l.catalog.QueryRow(`
		SELECT id FROM items
		WHERE status = ? AND refresh_status = ? AND missing = 0
		ORDER BY updated_at ASC, id ASC LIMIT 1`, StatusReady, StatusQueued).Scan(&id)
	return id, true, err == nil
}

type workItem struct {
	id            string
	relPath       string
	kind          string
	contentHash   string
	processedHash string
	status        string
	refreshStatus string
}

func (l *Library) processItem(id string, refresh bool) {
	var item workItem
	err := l.catalog.QueryRow(`
		SELECT id, rel_path, kind, content_hash, processed_hash, status, refresh_status
		FROM items WHERE id = ?`, id).Scan(
		&item.id, &item.relPath, &item.kind, &item.contentHash, &item.processedHash,
		&item.status, &item.refreshStatus,
	)
	if err != nil || item.contentHash == "" {
		return
	}
	if refresh {
		if item.status != StatusReady || item.refreshStatus != StatusQueued {
			return
		}
	} else if item.status != StatusQueued {
		return
	}
	if item.processedHash != item.contentHash && l.copyDerived(item) {
		l.notifyChange()
		return
	}
	var result sql.Result
	if refresh {
		result, err = l.catalog.Exec(`
			UPDATE items
			SET refresh_status = ?, refresh_error_code = '', refresh_error_detail = '', updated_at = ?
			WHERE id = ? AND status = ? AND refresh_status = ? AND content_hash = ?`,
			StatusProcessing, time.Now().Unix(), item.id, StatusReady, StatusQueued, item.contentHash)
	} else {
		result, err = l.catalog.Exec(`
			UPDATE items SET status = ?, error_code = '', error_detail = '', updated_at = ?
			WHERE id = ? AND status = ? AND content_hash = ?`,
			StatusProcessing, time.Now().Unix(), item.id, StatusQueued, item.contentHash)
	}
	if err != nil {
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return
	}
	l.notifyChange()
	defer l.notifyChange()

	inputPath := filepath.Join(l.root, filepath.FromSlash(item.relPath))
	jobDir := filepath.Join(l.hidden, "tmp", "jobs", newID())
	if err := os.MkdirAll(jobDir, 0o700); err != nil {
		l.markFailed(item, refresh, "io-error", "无法创建隔离处理任务")
		return
	}
	defer os.RemoveAll(jobDir)
	jobPath := filepath.Join(jobDir, "job.json")
	outputPath := filepath.Join(jobDir, "result.json")
	jobData, _ := json.Marshal(worker.Job{
		Kind:   item.kind,
		Input:  inputPath,
		Output: outputPath,
		OCR:    l.ocrOptions(),
	})
	if err := os.WriteFile(jobPath, jobData, 0o600); err != nil {
		l.markFailed(item, refresh, "io-error", "无法创建隔离处理任务")
		return
	}

	ctx, cancel := context.WithTimeout(l.ctx, processingTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, l.executable, worker.CommandName, jobPath)
	hideCommandWindow(command)
	command.Stdout = nil
	command.Stderr = nil
	_ = command.Run()
	if l.ctx.Err() != nil {
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		l.markFailed(item, refresh, "timeout", "单个文件处理超过 5 分钟安全上限")
		return
	}

	resultData, readErr := os.ReadFile(outputPath)
	if readErr != nil {
		l.markFailed(item, refresh, "worker-failed", "隔离处理进程异常退出")
		return
	}
	var parsed worker.Result
	if json.Unmarshal(resultData, &parsed) != nil {
		l.markFailed(item, refresh, "worker-failed", "隔离处理结果无效")
		return
	}
	if !parsed.OK {
		code := parsed.ErrorCode
		if code == "" {
			code = "processing-failed"
		}
		detail := parsed.ErrorDetail
		if detail == "" {
			detail = "处理失败"
		}
		l.markFailed(item, refresh, code, detail)
		return
	}

	var currentHash string
	if err := l.catalog.QueryRow(`SELECT content_hash FROM items WHERE id = ?`, item.id).Scan(&currentHash); err != nil || currentHash != item.contentHash {
		if err == nil {
			if refresh {
				_, _ = l.catalog.Exec(`
					UPDATE items SET refresh_status = '' WHERE id = ? AND status = ? AND refresh_status = ?`,
					item.id, StatusReady, StatusProcessing)
			} else {
				_, _ = l.catalog.Exec(`UPDATE items SET status = ? WHERE id = ? AND status = ?`, StatusQueued, item.id, StatusProcessing)
			}
		}
		return
	}
	document := Document{
		ItemID:      item.id,
		ContentHash: item.contentHash,
		Kind:        item.kind,
		Title:       parsed.Title,
		Sender:      parsed.Sender,
		Recipients:  parsed.Recipients,
		Body:        parsed.Body,
		OCRText:     parsed.OCRText,
		Attachments: parsed.Attachments,
		MailDate:    parsed.MailDate,
	}
	if err := l.storeDocument(document); err != nil {
		l.markFailed(item, refresh, "index-failed", "无法写入本地搜索索引")
		return
	}
	ocrEngine := ""
	ocrVersion := ""
	ocrSignature := ""
	if item.kind == KindImage {
		ocrEngine = parsed.OCREngine
		ocrVersion = parsed.OCRVersion
		ocrSignature = parsed.OCRSignature
	}
	if refresh {
		_, _ = l.catalog.Exec(`
			UPDATE items
			SET processed_hash = ?, ocr_engine = ?, ocr_engine_version = ?, ocr_signature = ?,
				refresh_status = '', refresh_error_code = '', refresh_error_detail = '',
				error_code = '', error_detail = '', updated_at = ?
			WHERE id = ? AND content_hash = ? AND status = ? AND refresh_status = ?`,
			item.contentHash, ocrEngine, ocrVersion, ocrSignature, time.Now().Unix(),
			item.id, item.contentHash, StatusReady, StatusProcessing)
	} else {
		_, _ = l.catalog.Exec(`
			UPDATE items
			SET status = ?, processed_hash = ?, ocr_engine = ?, ocr_engine_version = ?,
				ocr_signature = ?, refresh_status = '', refresh_error_code = '',
				refresh_error_detail = '', error_code = '', error_detail = '', updated_at = ?
			WHERE id = ? AND content_hash = ?`,
			StatusReady, item.contentHash, ocrEngine, ocrVersion, ocrSignature,
			time.Now().Unix(), item.id, item.contentHash)
	}
}

func (l *Library) copyDerived(item workItem) bool {
	var sourceID, engine, version, signature string
	var err error
	if item.kind == KindImage {
		preferred := ocr.PreferredEngine(l.ocrOptions())
		err = l.catalog.QueryRow(`
			SELECT id, ocr_engine, ocr_engine_version, ocr_signature
			FROM items
			WHERE content_hash = ? AND kind = ? AND status = ? AND missing = 0
				AND ocr_signature = ? AND id != ?
			LIMIT 1`, item.contentHash, item.kind, StatusReady, preferred.Signature, item.id).
			Scan(&sourceID, &engine, &version, &signature)
	} else {
		err = l.catalog.QueryRow(`
			SELECT id, ocr_engine, ocr_engine_version, ocr_signature
			FROM items
			WHERE content_hash = ? AND kind = ? AND status = ? AND missing = 0 AND id != ?
			LIMIT 1`, item.contentHash, item.kind, StatusReady, item.id).
			Scan(&sourceID, &engine, &version, &signature)
	}
	if err != nil {
		return false
	}
	row := l.derived.QueryRow(`
		SELECT kind, title, sender, recipients, body, ocr_text, attachments, mail_date
		FROM documents WHERE item_id = ?`, sourceID)
	var document Document
	var mailDate int64
	if err := row.Scan(&document.Kind, &document.Title, &document.Sender, &document.Recipients,
		&document.Body, &document.OCRText, &document.Attachments, &mailDate); err != nil {
		return false
	}
	document.ItemID = item.id
	document.ContentHash = item.contentHash
	if mailDate > 0 {
		document.MailDate = time.Unix(mailDate, 0).UTC()
	}
	if err := l.storeDocument(document); err != nil {
		return false
	}
	result, err := l.catalog.Exec(`
		UPDATE items
		SET status = ?, processed_hash = ?, ocr_engine = ?, ocr_engine_version = ?,
			ocr_signature = ?, error_code = '', error_detail = '', updated_at = ?
		WHERE id = ? AND content_hash = ?`,
		StatusReady, item.contentHash, engine, version, signature,
		time.Now().Unix(), item.id, item.contentHash)
	if err != nil {
		return false
	}
	affected, _ := result.RowsAffected()
	return affected > 0
}

func (l *Library) storeDocument(document Document) error {
	transaction, err := l.derived.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	var mailDate int64
	if !document.MailDate.IsZero() {
		mailDate = document.MailDate.Unix()
	}
	if _, err := transaction.Exec(`DELETE FROM documents_fts WHERE item_id = ?`, document.ItemID); err != nil {
		return err
	}
	if _, err := transaction.Exec(`DELETE FROM documents WHERE item_id = ?`, document.ItemID); err != nil {
		return err
	}
	if _, err := transaction.Exec(`
		INSERT INTO documents (
			item_id, content_hash, kind, title, sender, recipients,
			body, ocr_text, attachments, mail_date, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		document.ItemID, document.ContentHash, document.Kind, document.Title,
		document.Sender, document.Recipients, document.Body, document.OCRText,
		document.Attachments, mailDate, time.Now().Unix()); err != nil {
		return err
	}
	if _, err := transaction.Exec(`
		INSERT INTO documents_fts (item_id, title, sender, recipients, body, ocr_text, attachments)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		document.ItemID, document.Title, document.Sender, document.Recipients,
		document.Body, document.OCRText, document.Attachments); err != nil {
		return err
	}
	return transaction.Commit()
}

func (l *Library) markFailed(item workItem, refresh bool, code, detail string) {
	if refresh {
		_, _ = l.catalog.Exec(`
			UPDATE items
			SET refresh_status = ?, refresh_error_code = ?, refresh_error_detail = ?, updated_at = ?
			WHERE id = ? AND content_hash = ? AND status = ? AND refresh_status = ?`,
			StatusFailed, code, detail, time.Now().Unix(),
			item.id, item.contentHash, StatusReady, StatusProcessing)
		return
	}
	_, _ = l.catalog.Exec(`
		UPDATE items SET status = ?, error_code = ?, error_detail = ?, updated_at = ?
		WHERE id = ? AND content_hash = ? AND status = ?`,
		StatusFailed, code, detail, time.Now().Unix(), item.id, item.contentHash, StatusProcessing)
}

func (l *Library) Retry(id string) error {
	result, err := l.catalog.Exec(`
		UPDATE items SET status = ?, error_code = '', error_detail = '', updated_at = ?
		WHERE id = ? AND status = ? AND missing = 0`, StatusQueued, time.Now().Unix(), id, StatusFailed)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return errors.New("该条目当前不需要重试")
	}
	l.signalKick()
	l.notifyChange()
	return nil
}
