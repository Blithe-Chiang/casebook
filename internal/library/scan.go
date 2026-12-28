package library

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type diskFile struct {
	relPath string
	absPath string
	kind    string
	size    int64
	mtimeNs int64
}

type storedItem struct {
	id            string
	relPath       string
	kind          string
	contentHash   string
	processedHash string
	size          int64
	mtimeNs       int64
	missing       bool
}

func (l *Library) Scan() (err error) {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	if l.ctx.Err() != nil {
		return nil
	}
	attempt := time.Now().UTC()
	before := l.ScanHealth()
	changed := false
	defer func() {
		if err == nil && l.ctx.Err() != nil {
			return
		}
		l.recordScan(attempt, err)
		if changed || err != nil || before.LastSuccess.IsZero() || before.LastError != "" {
			l.notifyChange()
		}
	}()
	files, err := l.walkFiles()
	if err != nil {
		return err
	}
	stored, err := l.loadStoredItems()
	if err != nil {
		return err
	}
	byPath := make(map[string]storedItem, len(stored))
	for _, item := range stored {
		byPath[item.relPath] = item
	}
	remaining := make(map[string]diskFile, len(files))
	for _, file := range files {
		remaining[file.relPath] = file
	}
	now := time.Now().UTC()

	for _, item := range stored {
		if l.ctx.Err() != nil {
			return nil
		}
		file, present := remaining[item.relPath]
		if present {
			delete(remaining, item.relPath)
			if item.size == file.size && item.mtimeNs == file.mtimeNs {
				if item.missing {
					if _, updateErr := l.catalog.Exec(`UPDATE items SET missing = 0, updated_at = ? WHERE id = ?`, now.Unix(), item.id); updateErr == nil {
						changed = true
					}
				}
				continue
			}
			hash, err := hashFile(file.absPath)
			if err != nil || l.ctx.Err() != nil {
				continue
			}
			status := StatusQueued
			if item.processedHash == hash && l.hasDocument(item.id, hash) {
				status = StatusReady
			}
			if _, updateErr := l.catalog.Exec(`
				UPDATE items
				SET size = ?, mtime_ns = ?, content_hash = ?, status = ?, error_code = '',
					error_detail = '', refresh_status = '', refresh_error_code = '',
					refresh_error_detail = '', missing = 0, updated_at = ?
				WHERE id = ?`,
				file.size, file.mtimeNs, hash, status, now.Unix(), item.id); updateErr == nil {
				changed = true
				if status == StatusQueued {
					l.signalKick()
				}
			}
			continue
		}
		if !item.missing {
			if _, updateErr := l.catalog.Exec(`
				UPDATE items
				SET missing = 1, refresh_status = '', refresh_error_code = '',
					refresh_error_detail = '', updated_at = ?
				WHERE id = ?`, now.Unix(), item.id); updateErr == nil {
				changed = true
			}
		}
	}

	if len(remaining) == 0 {
		return nil
	}
	newFiles := make([]diskFile, 0, len(remaining))
	for _, file := range remaining {
		newFiles = append(newFiles, file)
	}
	sort.Slice(newFiles, func(i, j int) bool { return newFiles[i].relPath < newFiles[j].relPath })

	missingRows, err := l.catalog.Query(`
		SELECT id, rel_path, kind, content_hash, processed_hash, size, mtime_ns
		FROM items WHERE missing = 1 AND content_hash != ''`)
	if err != nil {
		return err
	}
	missingByHash := map[string][]storedItem{}
	for missingRows.Next() {
		var item storedItem
		if err := missingRows.Scan(&item.id, &item.relPath, &item.kind, &item.contentHash, &item.processedHash, &item.size, &item.mtimeNs); err == nil {
			item.missing = true
			missingByHash[item.contentHash] = append(missingByHash[item.contentHash], item)
		}
	}
	missingRows.Close()

	type hashedFile struct {
		file diskFile
		hash string
	}
	byHash := map[string][]hashedFile{}
	for _, file := range newFiles {
		if l.ctx.Err() != nil {
			return nil
		}
		hash, err := hashFile(file.absPath)
		if err != nil {
			continue
		}
		byHash[hash] = append(byHash[hash], hashedFile{file: file, hash: hash})
	}
	hashes := make([]string, 0, len(byHash))
	for hash := range byHash {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)

	for _, hash := range hashes {
		batch := byHash[hash]
		missing := missingByHash[hash]
		if len(batch) == 1 && len(missing) == 1 {
			target := batch[0].file
			item := missing[0]
			status := StatusQueued
			if item.processedHash == hash && l.hasDocument(item.id, hash) {
				status = StatusReady
			}
			_, err := l.catalog.Exec(`
				UPDATE items
				SET rel_path = ?, kind = ?, size = ?, mtime_ns = ?, status = ?,
					error_code = '', error_detail = '', missing = 0, updated_at = ?
				WHERE id = ? AND missing = 1`,
				target.relPath, target.kind, target.size, target.mtimeNs, status, now.Unix(), item.id)
			if err == nil {
				changed = true
				if status == StatusQueued {
					l.signalKick()
				}
				continue
			}
		}
		for _, entry := range batch {
			_, err := l.catalog.Exec(`
				INSERT INTO items (
					id, rel_path, kind, status, content_hash, size, mtime_ns,
					missing, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
				newID(), entry.file.relPath, entry.file.kind, StatusQueued, entry.hash,
				entry.file.size, entry.file.mtimeNs, now.Unix(), now.Unix())
			if err != nil {
				return err
			}
			changed = true
		}
	}
	l.signalKick()
	return nil
}

func (l *Library) walkFiles() ([]diskFile, error) {
	var files []diskFile
	err := filepath.WalkDir(l.root, func(path string, entry os.DirEntry, walkErr error) error {
		if l.ctx.Err() != nil {
			return l.ctx.Err()
		}
		if walkErr != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == hiddenDirName && filepath.Clean(path) == filepath.Join(l.root, hiddenDirName) {
				return filepath.SkipDir
			}
			if l.watcher != nil {
				if watchErr := l.watcher.Add(path); watchErr != nil {
					l.recordWatcherError(watchErr)
				}
			}
			return nil
		}
		kind := supportedKind(path)
		if kind == "" {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(l.root, path)
		if err != nil {
			return nil
		}
		relative = filepath.ToSlash(relative)
		if strings.HasPrefix(relative, "../") || relative == ".." {
			return nil
		}
		files = append(files, diskFile{
			relPath: relative,
			absPath: path,
			kind:    kind,
			size:    info.Size(),
			mtimeNs: info.ModTime().UnixNano(),
		})
		return nil
	})
	if l.ctx.Err() != nil {
		return nil, l.ctx.Err()
	}
	return files, err
}

func (l *Library) loadStoredItems() ([]storedItem, error) {
	rows, err := l.catalog.Query(`
		SELECT id, rel_path, kind, content_hash, processed_hash, size, mtime_ns, missing
		FROM items`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []storedItem
	for rows.Next() {
		var item storedItem
		var missing int
		if err := rows.Scan(&item.id, &item.relPath, &item.kind, &item.contentHash, &item.processedHash, &item.size, &item.mtimeNs, &missing); err != nil {
			return nil, err
		}
		item.missing = missing != 0
		items = append(items, item)
	}
	return items, rows.Err()
}

func (l *Library) hasDocument(itemID, hash string) bool {
	var count int
	err := l.derived.QueryRow(`SELECT COUNT(*) FROM documents WHERE item_id = ? AND content_hash = ?`, itemID, hash).Scan(&count)
	return err == nil && count > 0
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func supportedKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".msg":
		return KindMSG
	case ".png", ".jpg", ".jpeg":
		return KindImage
	default:
		return ""
	}
}
