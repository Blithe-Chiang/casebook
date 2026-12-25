package library

import (
	"database/sql"
	"fmt"

	"casebook/internal/ocr"
)

func migrateCatalog(db *sql.DB) error {
	columns := []struct {
		name string
		ddl  string
	}{
		{name: "ocr_engine", ddl: `ALTER TABLE items ADD COLUMN ocr_engine TEXT NOT NULL DEFAULT ''`},
		{name: "ocr_engine_version", ddl: `ALTER TABLE items ADD COLUMN ocr_engine_version TEXT NOT NULL DEFAULT ''`},
		{name: "ocr_signature", ddl: `ALTER TABLE items ADD COLUMN ocr_signature TEXT NOT NULL DEFAULT ''`},
		{name: "refresh_status", ddl: `ALTER TABLE items ADD COLUMN refresh_status TEXT NOT NULL DEFAULT ''`},
		{name: "refresh_error_code", ddl: `ALTER TABLE items ADD COLUMN refresh_error_code TEXT NOT NULL DEFAULT ''`},
		{name: "refresh_error_detail", ddl: `ALTER TABLE items ADD COLUMN refresh_error_detail TEXT NOT NULL DEFAULT ''`},
	}
	existing, err := itemColumns(db)
	if err != nil {
		return err
	}
	for _, column := range columns {
		if existing[column.name] {
			continue
		}
		if _, err := db.Exec(column.ddl); err != nil {
			return fmt.Errorf("升级资料库 OCR 字段失败：%w", err)
		}
	}
	system := ocr.SystemEngine()
	if system.ID == "" {
		return nil
	}
	_, err = db.Exec(`
		UPDATE items
		SET ocr_engine = ?, ocr_engine_version = ?, ocr_signature = ?
		WHERE kind = ? AND status = ? AND ocr_engine = ''`,
		system.ID, system.Version, system.Signature, KindImage, StatusReady)
	return err
}

func itemColumns(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query(`PRAGMA table_info(items)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]bool{}
	for rows.Next() {
		var id, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&id, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		result[name] = true
	}
	return result, rows.Err()
}
