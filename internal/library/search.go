package library

import (
	"database/sql"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func (l *Library) Search(filter SearchFilter) (SearchResult, error) {
	query := strings.TrimSpace(filter.Query)
	where, args := l.catalogWhere(filter)
	rows, err := l.catalog.Query(`
		SELECT i.id, i.rel_path, i.kind, i.status, i.refresh_status, i.missing, i.mtime_ns
		FROM items i
		WHERE `+where+`
		ORDER BY i.updated_at DESC, i.rel_path COLLATE NOCASE ASC`, args...)
	if err != nil {
		return SearchResult{}, err
	}
	defer rows.Close()

	candidates := []searchCandidate{}
	for rows.Next() {
		var candidate searchCandidate
		var missing int
		var mtimeNs int64
		if err := rows.Scan(&candidate.id, &candidate.relPath, &candidate.kind, &candidate.status,
			&candidate.refreshStatus, &missing, &mtimeNs); err != nil {
			return SearchResult{}, err
		}
		candidate.missing = missing != 0
		if mtimeNs > 0 {
			candidate.modTime = time.Unix(0, mtimeNs).UTC()
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return SearchResult{}, err
	}

	if query != "" {
		hits, err := l.textHits(query)
		if err != nil {
			return SearchResult{}, err
		}
		filtered := candidates[:0]
		for _, candidate := range candidates {
			if score, ok := hits[candidate.id]; ok {
				candidate.relevance = score
				filtered = append(filtered, candidate)
			}
		}
		candidates = filtered
	}

	needsDocuments := !filter.DateFrom.IsZero() || !filter.DateTo.IsZero() ||
		filter.SortColumn == SortColumnTitle || filter.SortColumn == SortColumnSource ||
		filter.SortColumn == SortColumnDate
	if needsDocuments && len(candidates) > 0 {
		ids := make([]string, len(candidates))
		for index := range candidates {
			ids[index] = candidates[index].id
		}
		documents, err := l.loadCandidateDocuments(ids)
		if err != nil {
			return SearchResult{}, err
		}
		for index := range candidates {
			if document, ok := documents[candidates[index].id]; ok {
				candidates[index].title = document.title
				candidates[index].sender = document.sender
				candidates[index].mailDate = document.mailDate
			}
		}
	}

	if !filter.DateFrom.IsZero() || !filter.DateTo.IsZero() {
		filtered := candidates[:0]
		for _, candidate := range candidates {
			date := candidate.displayDate()
			if date.IsZero() {
				continue
			}
			if !filter.DateFrom.IsZero() && date.Before(filter.DateFrom) {
				continue
			}
			if !filter.DateTo.IsZero() && !date.Before(filter.DateTo) {
				continue
			}
			filtered = append(filtered, candidate)
		}
		candidates = filtered
	}

	if filter.SortColumn != "" {
		sortSearchCandidates(candidates, filter.SortColumn, filter.SortDescending)
	} else if query != "" {
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].relevance > candidates[j].relevance
		})
	}

	total := len(candidates)
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > len(candidates) {
		offset = len(candidates)
	}
	candidates = candidates[offset:]
	limit := filter.Limit
	if limit <= 0 {
		limit = 500
	}
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	ids := make([]string, len(candidates))
	for index := range candidates {
		ids[index] = candidates[index].id
	}
	items, err := l.loadItems(ids, query, false)
	if err != nil {
		return SearchResult{}, err
	}
	return SearchResult{Items: items, Total: total}, nil
}

type searchCandidate struct {
	id            string
	relPath       string
	kind          string
	status        string
	refreshStatus string
	missing       bool
	modTime       time.Time
	title         string
	sender        string
	mailDate      time.Time
	relevance     int
}

func (candidate searchCandidate) displayDate() time.Time {
	if !candidate.mailDate.IsZero() {
		return candidate.mailDate
	}
	return candidate.modTime
}

func (candidate searchCandidate) sortTitle() string {
	if candidate.title != "" {
		return candidate.title
	}
	return filepath.Base(filepath.FromSlash(candidate.relPath))
}

func (candidate searchCandidate) sortSource() string {
	if candidate.kind == KindMSG && candidate.sender != "" {
		return candidate.sender
	}
	return filepath.Base(filepath.FromSlash(candidate.relPath))
}

type candidateDocument struct {
	title    string
	sender   string
	mailDate time.Time
}

func (l *Library) loadCandidateDocuments(ids []string) (map[string]candidateDocument, error) {
	result := map[string]candidateDocument{}
	for start := 0; start < len(ids); start += 400 {
		end := min(start+400, len(ids))
		placeholders, args := idArgs(ids[start:end])
		rows, err := l.derived.Query(`
			SELECT item_id, title, sender, mail_date
			FROM documents WHERE item_id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var itemID string
			var document candidateDocument
			var mailDate int64
			if err := rows.Scan(&itemID, &document.title, &document.sender, &mailDate); err != nil {
				rows.Close()
				return nil, err
			}
			if mailDate > 0 {
				document.mailDate = time.Unix(mailDate, 0).UTC()
			}
			result[itemID] = document
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func sortSearchCandidates(candidates []searchCandidate, column string, descending bool) {
	if column == "" || len(candidates) < 2 {
		return
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return searchCandidateBefore(candidates[i], candidates[j], column, descending)
	})
}

func searchCandidateBefore(a, b searchCandidate, column string, descending bool) bool {
	if column == SortColumnDate {
		aDate, bDate := a.displayDate(), b.displayDate()
		aHasDate, bHasDate := !aDate.IsZero(), !bDate.IsZero()
		if aHasDate != bHasDate {
			return aHasDate
		}
		if !aHasDate || aDate.Equal(bDate) {
			return false
		}
		if descending {
			return aDate.After(bDate)
		}
		return aDate.Before(bDate)
	}

	var comparison int
	switch column {
	case SortColumnType:
		comparison = compareInt(candidateTypeRank(a.kind), candidateTypeRank(b.kind))
	case SortColumnTitle:
		comparison = compareFoldedText(a.sortTitle(), b.sortTitle())
	case SortColumnSource:
		comparison = compareFoldedText(a.sortSource(), b.sortSource())
	case SortColumnStatus:
		comparison = compareInt(candidateStatusRank(a), candidateStatusRank(b))
	default:
		return false
	}
	if descending {
		comparison = -comparison
	}
	return comparison < 0
}

func candidateTypeRank(kind string) int {
	switch kind {
	case KindMSG:
		return 0
	case KindImage:
		return 1
	default:
		return 2
	}
}

func candidateStatusRank(candidate searchCandidate) int {
	if candidate.missing || candidate.status == StatusFailed || candidate.refreshStatus == StatusFailed {
		return 0
	}
	if candidate.status == StatusQueued || candidate.status == StatusProcessing ||
		candidate.refreshStatus == StatusQueued || candidate.refreshStatus == StatusProcessing {
		return 1
	}
	if candidate.status == StatusReady {
		return 2
	}
	return 3
}

func compareFoldedText(a, b string) int {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func (l *Library) catalogWhere(filter SearchFilter) (string, []any) {
	clauses := []string{"1 = 1"}
	var args []any
	if filter.Kind != "" {
		clauses = append(clauses, "i.kind = ?")
		args = append(args, filter.Kind)
	}
	if filter.Status != "" {
		clauses = append(clauses, "i.status = ?")
		args = append(args, filter.Status)
	}
	if filter.RefreshStatus != "" {
		clauses = append(clauses, "i.refresh_status = ?")
		args = append(args, filter.RefreshStatus)
	}
	if filter.Missing != nil {
		if *filter.Missing {
			clauses = append(clauses, "i.missing = 1")
		} else {
			clauses = append(clauses, "i.missing = 0")
		}
	}
	if filter.Unorganized {
		clauses = append(clauses, `i.status = 'ready' AND i.missing = 0
			AND NOT EXISTS (SELECT 1 FROM item_tags item_tag WHERE item_tag.item_id = i.id)
			AND NOT EXISTS (SELECT 1 FROM item_nodes item_node WHERE item_node.item_id = i.id)`)
	}
	if filter.NodeID > 0 {
		clauses = append(clauses, `EXISTS (
			WITH RECURSIVE descendants(id) AS (
				SELECT id FROM virtual_nodes WHERE id = ?
				UNION ALL
				SELECT child.id FROM virtual_nodes child
				JOIN descendants parent ON child.parent_id = parent.id
			)
			SELECT 1 FROM item_nodes link
			JOIN descendants node ON node.id = link.node_id
			WHERE link.item_id = i.id
		)`)
		args = append(args, filter.NodeID)
	}
	for _, tag := range filter.Tags {
		clauses = append(clauses, `EXISTS (
			SELECT 1 FROM item_tags item_tag
			JOIN tags tag ON tag.id = item_tag.tag_id
			WHERE item_tag.item_id = i.id AND tag.normalized = ?
		)`)
		args = append(args, normalizeTag(tag))
	}
	return strings.Join(clauses, " AND "), args
}

func (l *Library) textHits(query string) (map[string]int, error) {
	terms := strings.Fields(query)
	rankExpression, rankArgs := searchScoreExpression(query, terms)
	canUseFTS := len(terms) > 0
	for _, term := range terms {
		if utf8.RuneCountInString(term) < 3 {
			canUseFTS = false
			break
		}
	}
	if canUseFTS {
		parts := make([]string, 0, len(terms))
		for _, term := range terms {
			parts = append(parts, `"`+strings.ReplaceAll(term, `"`, `""`)+`"`)
		}
		args := append([]any{strings.Join(parts, " AND ")}, rankArgs...)
		rows, err := l.derived.Query(`
			WITH matched(item_id) AS (
				SELECT item_id FROM documents_fts WHERE documents_fts MATCH ?
			)
			SELECT document.item_id, `+rankExpression+`
			FROM documents document
			JOIN matched ON matched.item_id = document.item_id`, args...)
		if err == nil {
			hits := map[string]int{}
			for rows.Next() {
				var id string
				var score int
				if rows.Scan(&id, &score) == nil {
					hits[id] = score
				}
			}
			rowErr := rows.Err()
			rows.Close()
			if rowErr == nil && len(hits) > 0 {
				return hits, nil
			}
		} else if rows != nil {
			rows.Close()
		}
	}

	var whereParts []string
	var args []any
	for _, term := range terms {
		pattern := "%" + escapeLike(strings.ToLower(term)) + "%"
		whereParts = append(whereParts, `(
			lower(title) LIKE ? ESCAPE '\' OR lower(sender) LIKE ? ESCAPE '\'
			OR lower(recipients) LIKE ? ESCAPE '\' OR lower(body) LIKE ? ESCAPE '\'
			OR lower(ocr_text) LIKE ? ESCAPE '\' OR lower(attachments) LIKE ? ESCAPE '\'
		)`)
		for range 6 {
			args = append(args, pattern)
		}
	}
	args = append(append([]any{}, rankArgs...), args...)
	rows, err := l.derived.Query(`
		SELECT item_id, `+rankExpression+`
		FROM documents WHERE `+strings.Join(whereParts, " AND "), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := map[string]int{}
	for rows.Next() {
		var id string
		var score int
		if err := rows.Scan(&id, &score); err == nil {
			hits[id] = score
		}
	}
	return hits, rows.Err()
}

func searchScoreExpression(query string, terms []string) (string, []any) {
	parts := []string{
		`CASE WHEN lower(trim(title)) = lower(?) THEN 220 WHEN instr(lower(title), lower(?)) > 0 THEN 80 ELSE 0 END`,
		`CASE WHEN instr(lower(sender), lower(?)) > 0 THEN 35 ELSE 0 END`,
		`CASE WHEN instr(lower(recipients), lower(?)) > 0 THEN 25 ELSE 0 END`,
		`CASE WHEN instr(lower(body), lower(?)) > 0 THEN 12 ELSE 0 END`,
		`CASE WHEN instr(lower(ocr_text), lower(?)) > 0 THEN 10 ELSE 0 END`,
		`CASE WHEN instr(lower(attachments), lower(?)) > 0 THEN 6 ELSE 0 END`,
	}
	args := []any{query, query, query, query, query, query, query}
	for _, term := range terms {
		parts = append(parts,
			`CASE WHEN instr(lower(title), lower(?)) > 0 THEN 18 ELSE 0 END`,
			`CASE WHEN instr(lower(sender), lower(?)) > 0 THEN 8 ELSE 0 END`,
			`CASE WHEN instr(lower(recipients), lower(?)) > 0 THEN 6 ELSE 0 END`,
			`CASE WHEN instr(lower(body), lower(?)) > 0 THEN 4 ELSE 0 END`,
			`CASE WHEN instr(lower(ocr_text), lower(?)) > 0 THEN 3 ELSE 0 END`,
			`CASE WHEN instr(lower(attachments), lower(?)) > 0 THEN 2 ELSE 0 END`,
		)
		args = append(args, term, term, term, term, term, term)
	}
	return strings.Join(parts, " + "), args
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

func (l *Library) loadItems(ids []string, query string, full bool) ([]Item, error) {
	if len(ids) == 0 {
		return []Item{}, nil
	}
	var documents map[string]Document
	var summaries map[string]documentSummary
	var err error
	if full {
		documents, err = l.loadDocuments(ids)
	} else {
		summaries, err = l.loadDocumentSummaries(ids, query)
	}
	if err != nil {
		return nil, err
	}
	placeholders, args := idArgs(ids)
	rows, err := l.catalog.Query(`
		SELECT id, rel_path, kind, status, error_code, error_detail,
			content_hash, processed_hash, ocr_engine, ocr_engine_version, ocr_signature,
			refresh_status, refresh_error_code, refresh_error_detail,
			size, mtime_ns, missing, created_at, updated_at
		FROM items WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]*Item{}
	for rows.Next() {
		var item Item
		var errorCode string
		var mtimeNs, createdUnix, updatedUnix int64
		var missing int
		if err := rows.Scan(&item.ID, &item.RelPath, &item.Kind, &item.Status, &errorCode,
			&item.ErrorDetail, &item.ContentHash, &item.ProcessedHash, &item.OCREngine,
			&item.OCRVersion, &item.OCRSignature, &item.RefreshStatus,
			&item.RefreshError, &item.RefreshDetail, &item.Size,
			&mtimeNs, &missing, &createdUnix, &updatedUnix); err != nil {
			return nil, err
		}
		item.Error = errorCode
		item.Missing = missing != 0
		item.ModTime = time.Unix(0, mtimeNs).UTC()
		item.CreatedAt = time.Unix(createdUnix, 0).UTC()
		item.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
		item.Tags = []string{}
		item.Locations = []VirtualLocation{}
		if full {
			if document, ok := documents[item.ID]; ok {
				item.Title = document.Title
				item.Sender = document.Sender
				item.Recipients = document.Recipients
				item.Body = document.Body
				item.OCRText = document.OCRText
				item.Attachments = document.Attachments
				item.MailDate = document.MailDate
				item.Snippet = snippet(document, query)
			}
		} else if summary, ok := summaries[item.ID]; ok {
			item.Title = summary.Title
			item.Sender = summary.Sender
			item.Recipients = summary.Recipients
			item.MailDate = summary.MailDate
			item.Snippet = summary.Snippet
		}
		if item.Title == "" {
			item.Title = filepath.Base(filepath.FromSlash(item.RelPath))
		}
		pointer := item
		byID[item.ID] = &pointer
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	tags, err := l.tagsForItems(ids)
	if err != nil {
		return nil, err
	}
	locations, err := l.locationsForItems(ids)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(ids))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			item.Tags = tags[id]
			if item.Tags == nil {
				item.Tags = []string{}
			}
			item.Locations = locations[id]
			if item.Locations == nil {
				item.Locations = []VirtualLocation{}
			}
			items = append(items, *item)
		}
	}
	return items, nil
}

func (l *Library) loadDocuments(ids []string) (map[string]Document, error) {
	result := map[string]Document{}
	for start := 0; start < len(ids); start += 400 {
		end := min(start+400, len(ids))
		placeholders, args := idArgs(ids[start:end])
		rows, err := l.derived.Query(`
			SELECT item_id, content_hash, kind, title, sender, recipients,
				body, ocr_text, attachments, mail_date
			FROM documents WHERE item_id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var document Document
			var mailDate int64
			if err := rows.Scan(&document.ItemID, &document.ContentHash, &document.Kind,
				&document.Title, &document.Sender, &document.Recipients, &document.Body,
				&document.OCRText, &document.Attachments, &mailDate); err != nil {
				rows.Close()
				return nil, err
			}
			if mailDate > 0 {
				document.MailDate = time.Unix(mailDate, 0).UTC()
			}
			result[document.ItemID] = document
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

type documentSummary struct {
	Title      string
	Sender     string
	Recipients string
	Snippet    string
	MailDate   time.Time
}

func (l *Library) loadDocumentSummaries(ids []string, query string) (map[string]documentSummary, error) {
	result := map[string]documentSummary{}
	expression, expressionArgs := summarySnippetExpression(strings.TrimSpace(query))
	for start := 0; start < len(ids); start += 400 {
		end := min(start+400, len(ids))
		placeholders, idValues := idArgs(ids[start:end])
		args := append(append([]any{}, expressionArgs...), idValues...)
		rows, err := l.derived.Query(`
			SELECT item_id, title, sender, recipients, mail_date, `+expression+`
			FROM documents WHERE item_id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var summary documentSummary
			var itemID string
			var mailDate int64
			var rawSnippet string
			if err := rows.Scan(&itemID, &summary.Title, &summary.Sender, &summary.Recipients,
				&mailDate, &rawSnippet); err != nil {
				rows.Close()
				return nil, err
			}
			if mailDate > 0 {
				summary.MailDate = time.Unix(mailDate, 0).UTC()
			}
			summary.Snippet = compactSpace(rawSnippet)
			result[itemID] = summary
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func summarySnippetExpression(query string) (string, []any) {
	const (
		prefixChars   = 48
		tailChars     = 96
		fallbackChars = 160
		maxQueryChars = 512
	)
	fallbackFields := []string{"body", "ocr_text", "sender", "attachments"}
	if query == "" {
		var expression strings.Builder
		expression.WriteString("CASE")
		args := make([]any, 0, len(fallbackFields))
		for _, field := range fallbackFields {
			expression.WriteString(" WHEN trim(" + field + ") != '' THEN substr(" + field + ", 1, ?)")
			args = append(args, fallbackChars)
		}
		expression.WriteString(" ELSE '' END")
		return expression.String(), args
	}

	limit := utf8.RuneCountInString(query) + prefixChars + tailChars
	if limit < fallbackChars {
		limit = fallbackChars
	}
	if limit > maxQueryChars {
		limit = maxQueryChars
	}
	searchFields := []string{"body", "ocr_text", "title", "sender", "recipients", "attachments"}
	var expression strings.Builder
	terms := strings.Fields(query)
	expression.WriteString("CASE")
	args := make([]any, 0, len(searchFields)*len(terms)*3+len(fallbackFields))
	for _, field := range searchFields {
		for _, term := range terms {
			expression.WriteString(" WHEN instr(lower(" + field + "), lower(?)) > 0 THEN substr(" +
				field + ", max(1, instr(lower(" + field + "), lower(?)) - 48), ?)")
			args = append(args, term, term, limit)
		}
	}
	expression.WriteString(" ELSE CASE")
	for _, field := range fallbackFields {
		expression.WriteString(" WHEN trim(" + field + ") != '' THEN substr(" + field + ", 1, ?)")
		args = append(args, fallbackChars)
	}
	expression.WriteString(" ELSE '' END END")
	return expression.String(), args
}

func (l *Library) tagsForItems(ids []string) (map[string][]string, error) {
	result := map[string][]string{}
	for start := 0; start < len(ids); start += 400 {
		end := min(start+400, len(ids))
		placeholders, args := idArgs(ids[start:end])
		rows, err := l.catalog.Query(`
			SELECT item_tag.item_id, tag.name
			FROM item_tags item_tag JOIN tags tag ON tag.id = item_tag.tag_id
			WHERE item_tag.item_id IN (`+placeholders+`)
			ORDER BY tag.normalized`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
			}
			result[id] = append(result[id], name)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (l *Library) locationsForItems(ids []string) (map[string][]VirtualLocation, error) {
	paths, err := l.nodePaths()
	if err != nil {
		return nil, err
	}
	result := map[string][]VirtualLocation{}
	for start := 0; start < len(ids); start += 400 {
		end := min(start+400, len(ids))
		placeholders, args := idArgs(ids[start:end])
		rows, err := l.catalog.Query(`
			SELECT item_id, node_id FROM item_nodes
			WHERE item_id IN (`+placeholders+`) ORDER BY node_id`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var nodeID int64
			if err := rows.Scan(&id, &nodeID); err != nil {
				rows.Close()
				return nil, err
			}
			if path := paths[nodeID]; path != "" {
				result[id] = append(result[id], VirtualLocation{NodeID: nodeID, Path: path})
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (l *Library) nodePaths() (map[int64]string, error) {
	rows, err := l.catalog.Query(`SELECT id, parent_id, name FROM virtual_nodes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	parent := map[int64]int64{}
	name := map[int64]string{}
	for rows.Next() {
		var id, parentID int64
		var value string
		if err := rows.Scan(&id, &parentID, &value); err != nil {
			return nil, err
		}
		parent[id] = parentID
		name[id] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	paths := map[int64]string{}
	var resolve func(int64) string
	resolve = func(id int64) string {
		if value, ok := paths[id]; ok {
			return value
		}
		value := name[id]
		if parentID := parent[id]; parentID > 0 {
			value = resolve(parentID) + " / " + value
		}
		paths[id] = value
		return value
	}
	for id := range name {
		resolve(id)
	}
	return paths, nil
}

func (l *Library) GetItem(id string) (Item, error) {
	items, err := l.loadItems([]string{id}, "", true)
	if err != nil {
		return Item{}, err
	}
	if len(items) == 0 {
		return Item{}, sql.ErrNoRows
	}
	return items[0], nil
}

func (l *Library) Stats() (Stats, error) {
	var stats Stats
	err := l.catalog.QueryRow(`
		SELECT
			COUNT(*),
			COALESCE(SUM(status = 'ready'), 0),
			COALESCE(SUM(CASE
				WHEN status = 'ready' AND missing = 0
					AND NOT EXISTS (SELECT 1 FROM item_tags item_tag WHERE item_tag.item_id = items.id)
					AND NOT EXISTS (SELECT 1 FROM item_nodes item_node WHERE item_node.item_id = items.id)
				THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(status = 'queued' OR refresh_status = 'queued'), 0),
			COALESCE(SUM(status = 'processing' OR refresh_status = 'processing'), 0),
			COALESCE(SUM(status = 'failed'), 0),
			COALESCE(SUM(refresh_status = 'failed'), 0),
			COALESCE(SUM(missing = 1), 0),
			COALESCE(SUM(kind = 'msg'), 0),
			COALESCE(SUM(kind = 'image'), 0)
		FROM items`).Scan(
		&stats.Total, &stats.Ready, &stats.Unorganized, &stats.Queued, &stats.Processing,
		&stats.Failed, &stats.RefreshFailed, &stats.Missing, &stats.MSG, &stats.Image,
	)
	return stats, err
}

func normalizeTag(value string) string {
	value = norm.NFKC.String(value)
	value = strings.Join(strings.Fields(value), " ")
	return strings.ToLower(value)
}

func idArgs(ids []string) (string, []any) {
	args := make([]any, len(ids))
	for index, id := range ids {
		args[index] = id
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	return placeholders, args
}

func snippet(document Document, query string) string {
	values := []string{document.Body, document.OCRText, document.Title, document.Sender, document.Recipients, document.Attachments}
	terms := strings.Fields(query)
	if len(terms) > 0 {
		for _, value := range values {
			if value == "" {
				continue
			}
			lowered := strings.ToLower(value)
			bestIndex, bestLength := -1, 0
			for _, term := range terms {
				loweredTerm := strings.ToLower(term)
				index := strings.Index(lowered, loweredTerm)
				if index < 0 {
					continue
				}
				if bestIndex < 0 || index < bestIndex || (index == bestIndex && len(loweredTerm) > bestLength) {
					bestIndex, bestLength = index, len(loweredTerm)
				}
			}
			if bestIndex < 0 {
				continue
			}
			runes := []rune(value)
			prefixRunes := utf8.RuneCountInString(value[:bestIndex])
			start := max(0, prefixRunes-48)
			end := min(len(runes), prefixRunes+utf8.RuneCountInString(value[bestIndex:bestIndex+bestLength])+96)
			return compactSpace(string(runes[start:end]))
		}
	}
	value := firstNonEmpty(document.Body, document.OCRText, document.Sender, document.Attachments)
	runes := []rune(compactSpace(value))
	if len(runes) > 160 {
		runes = append(runes[:157], []rune("...")...)
	}
	return string(runes)
}

func compactSpace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
