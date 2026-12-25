package library

const catalogSchema = `
CREATE TABLE IF NOT EXISTS items (
	id TEXT PRIMARY KEY,
	rel_path TEXT NOT NULL UNIQUE,
	kind TEXT NOT NULL,
	status TEXT NOT NULL,
	error_code TEXT NOT NULL DEFAULT '',
	error_detail TEXT NOT NULL DEFAULT '',
	content_hash TEXT NOT NULL DEFAULT '',
	processed_hash TEXT NOT NULL DEFAULT '',
	ocr_engine TEXT NOT NULL DEFAULT '',
	ocr_engine_version TEXT NOT NULL DEFAULT '',
	ocr_signature TEXT NOT NULL DEFAULT '',
	refresh_status TEXT NOT NULL DEFAULT '',
	refresh_error_code TEXT NOT NULL DEFAULT '',
	refresh_error_detail TEXT NOT NULL DEFAULT '',
	size INTEGER NOT NULL DEFAULT 0,
	mtime_ns INTEGER NOT NULL DEFAULT 0,
	missing INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS items_status_idx ON items(status);
CREATE INDEX IF NOT EXISTS items_hash_idx ON items(content_hash);

CREATE TABLE IF NOT EXISTS tags (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	normalized TEXT NOT NULL UNIQUE,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS item_tags (
	item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
	tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
	PRIMARY KEY (item_id, tag_id)
);
CREATE INDEX IF NOT EXISTS item_tags_tag_idx ON item_tags(tag_id);

CREATE TABLE IF NOT EXISTS virtual_nodes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	parent_id INTEGER NOT NULL DEFAULT 0,
	tree_id INTEGER NOT NULL,
	name TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS virtual_nodes_parent_idx ON virtual_nodes(parent_id, tree_id);
CREATE TABLE IF NOT EXISTS item_nodes (
	item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
	node_id INTEGER NOT NULL REFERENCES virtual_nodes(id) ON DELETE CASCADE,
	PRIMARY KEY (item_id, node_id)
);
CREATE INDEX IF NOT EXISTS item_nodes_node_idx ON item_nodes(node_id);
`

const derivedSchema = `
CREATE TABLE IF NOT EXISTS documents (
	item_id TEXT PRIMARY KEY,
	content_hash TEXT NOT NULL,
	kind TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	sender TEXT NOT NULL DEFAULT '',
	recipients TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	ocr_text TEXT NOT NULL DEFAULT '',
	attachments TEXT NOT NULL DEFAULT '',
	mail_date INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS documents_hash_idx ON documents(content_hash);
CREATE VIRTUAL TABLE IF NOT EXISTS documents_fts USING fts5(
	item_id UNINDEXED,
	title,
	sender,
	recipients,
	body,
	ocr_text,
	attachments,
	tokenize='trigram'
);
`
