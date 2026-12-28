package library

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

func (l *Library) ListTags() ([]Tag, error) {
	rows, err := l.catalog.Query(`
		SELECT tag.id, tag.name, COUNT(item_tag.item_id)
		FROM tags tag
		LEFT JOIN item_tags item_tag ON item_tag.tag_id = tag.id
		GROUP BY tag.id, tag.name, tag.normalized
		ORDER BY tag.normalized`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []Tag
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.Count); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (l *Library) AddTags(ids, names []string) error {
	cleaned := cleanTagNames(names)
	if len(ids) == 0 || len(cleaned) == 0 {
		return nil
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	now := time.Now().Unix()
	for _, name := range cleaned {
		tagID, err := ensureTag(transaction, name, now)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := transaction.Exec(`INSERT OR IGNORE INTO item_tags (item_id, tag_id) VALUES (?, ?)`, id, tagID); err != nil {
				return err
			}
		}
	}
	return transaction.Commit()
}

func (l *Library) RemoveTag(ids []string, name string) error {
	normalized := normalizeTag(name)
	if normalized == "" || len(ids) == 0 {
		return nil
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	for _, id := range ids {
		if _, err := transaction.Exec(`
			DELETE FROM item_tags
			WHERE item_id = ? AND tag_id IN (SELECT id FROM tags WHERE normalized = ?)`,
			id, normalized); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

func (l *Library) RenameTag(oldName, newName string) error {
	oldNormalized := normalizeTag(oldName)
	newName = displayTagName(newName)
	if oldNormalized == "" || newName == "" {
		return errors.New("标签名称不能为空")
	}
	newNormalized := normalizeTag(newName)
	if oldNormalized == newNormalized {
		return nil
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	var oldID int64
	if err := transaction.QueryRow(`SELECT id FROM tags WHERE normalized = ?`, oldNormalized).Scan(&oldID); err != nil {
		return errors.New("标签不存在")
	}
	var existing int
	if err := transaction.QueryRow(`SELECT COUNT(*) FROM tags WHERE normalized = ?`, newNormalized).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return errors.New("已存在同名标签；如需合并请使用显式合并")
	}
	if _, err := transaction.Exec(`UPDATE tags SET name = ?, normalized = ? WHERE id = ?`, newName, newNormalized, oldID); err != nil {
		return err
	}
	return transaction.Commit()
}

func (l *Library) MergeTags(sourceName, targetName string) error {
	sourceNormalized := normalizeTag(sourceName)
	targetName = displayTagName(targetName)
	targetNormalized := normalizeTag(targetName)
	if sourceNormalized == "" || targetNormalized == "" {
		return errors.New("源标签和目标标签不能为空")
	}
	if sourceNormalized == targetNormalized {
		return nil
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	var sourceID int64
	if err := transaction.QueryRow(`SELECT id FROM tags WHERE normalized = ?`, sourceNormalized).Scan(&sourceID); err != nil {
		return errors.New("源标签不存在")
	}
	var targetID int64
	if err := transaction.QueryRow(`SELECT id FROM tags WHERE normalized = ?`, targetNormalized).Scan(&targetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("目标标签不存在")
		}
		return err
	}
	if _, err := transaction.Exec(`
		INSERT OR IGNORE INTO item_tags (item_id, tag_id)
		SELECT item_id, ? FROM item_tags WHERE tag_id = ?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := transaction.Exec(`DELETE FROM item_tags WHERE tag_id = ?`, sourceID); err != nil {
		return err
	}
	if _, err := transaction.Exec(`DELETE FROM tags WHERE id = ?`, sourceID); err != nil {
		return err
	}
	return transaction.Commit()
}

func (l *Library) DeleteTag(name string) error {
	normalized := normalizeTag(name)
	if normalized == "" {
		return nil
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	if _, err := transaction.Exec(`DELETE FROM tags WHERE normalized = ?`, normalized); err != nil {
		return err
	}
	return transaction.Commit()
}

func ensureTag(transaction *sql.Tx, name string, now int64) (int64, error) {
	normalized := normalizeTag(name)
	var id int64
	err := transaction.QueryRow(`SELECT id FROM tags WHERE normalized = ?`, normalized).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	result, err := transaction.Exec(`INSERT INTO tags (name, normalized, created_at) VALUES (?, ?, ?)`, name, normalized, now)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func cleanTagNames(values []string) []string {
	var result []string
	seen := map[string]bool{}
	for _, value := range values {
		value = displayTagName(value)
		normalized := normalizeTag(value)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		result = append(result, value)
	}
	return result
}

func displayTagName(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func (l *Library) ListNodes() ([]VirtualNode, error) {
	rows, err := l.catalog.Query(`
		WITH RECURSIVE descendants(root_id, node_id) AS (
			SELECT id, id FROM virtual_nodes
			UNION ALL
			SELECT descendants.root_id, child.id
			FROM descendants
			JOIN virtual_nodes child ON child.parent_id = descendants.node_id
		)
		SELECT node.id, node.parent_id, node.tree_id, node.name,
			(SELECT COUNT(*) FROM item_nodes direct_link WHERE direct_link.node_id = node.id),
			(SELECT COUNT(DISTINCT subtree_link.item_id)
			 FROM descendants
			 JOIN item_nodes subtree_link ON subtree_link.node_id = descendants.node_id
			 WHERE descendants.root_id = node.id)
		FROM virtual_nodes node
		ORDER BY node.tree_id, node.sort_order, node.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nodes []VirtualNode
	for rows.Next() {
		var node VirtualNode
		if err := rows.Scan(&node.ID, &node.ParentID, &node.TreeID, &node.Name,
			&node.DirectCount, &node.SubtreeCount); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	parents := map[int64]int64{}
	for _, node := range nodes {
		parents[node.ID] = node.ParentID
	}
	for index := range nodes {
		depth := 0
		for parent := nodes[index].ParentID; parent > 0; parent = parents[parent] {
			depth++
		}
		nodes[index].Depth = depth
	}
	return nodes, nil
}

func (l *Library) NodeDeletionImpact(id int64) (NodeDeletionImpact, error) {
	if id <= 0 {
		return NodeDeletionImpact{}, errors.New("虚拟目录无效")
	}
	var impact NodeDeletionImpact
	err := l.catalog.QueryRow(`
		WITH RECURSIVE subtree(id) AS (
			SELECT id FROM virtual_nodes WHERE id = ?
			UNION ALL
			SELECT child.id FROM virtual_nodes child
			JOIN subtree parent ON child.parent_id = parent.id
		)
		SELECT
			(SELECT COUNT(*) FROM subtree),
			(SELECT COUNT(*) FROM item_nodes WHERE node_id IN subtree),
			(SELECT COUNT(DISTINCT item_id) FROM item_nodes WHERE node_id IN subtree),
			(SELECT COUNT(DISTINCT inside.item_id)
			 FROM item_nodes inside
			 WHERE inside.node_id IN subtree
			   AND EXISTS (
				SELECT 1 FROM item_nodes outside
				WHERE outside.item_id = inside.item_id
				  AND outside.node_id NOT IN subtree
			   ))`, id).Scan(
		&impact.NodeCount, &impact.LinkCount, &impact.ItemCount, &impact.RetainedItemCount,
	)
	if err != nil {
		return NodeDeletionImpact{}, err
	}
	if impact.NodeCount == 0 {
		return NodeDeletionImpact{}, errors.New("虚拟目录不存在")
	}
	return impact, nil
}

func (l *Library) CreateNode(parentID int64, name string) (int64, error) {
	name = displayTagName(name)
	if name == "" {
		return 0, errors.New("目录名称不能为空")
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return 0, err
	}
	defer transaction.Rollback()
	treeID := parentID
	if parentID > 0 {
		var storedParent, storedTree int64
		if err := transaction.QueryRow(`SELECT id, tree_id FROM virtual_nodes WHERE id = ?`, parentID).Scan(&storedParent, &storedTree); err != nil {
			return 0, errors.New("父目录不存在")
		}
		treeID = storedTree
	}
	duplicate, err := siblingNodeNameExists(transaction, parentID, normalizeTag(name), 0)
	if err != nil {
		return 0, err
	}
	if duplicate {
		return 0, errors.New("同一级已存在同名虚拟目录")
	}
	result, err := transaction.Exec(`
		INSERT INTO virtual_nodes (parent_id, tree_id, name, sort_order, created_at)
		VALUES (?, ?, ?, (SELECT COALESCE(MAX(sort_order), -1) + 1 FROM virtual_nodes WHERE parent_id = ?), ?)`,
		parentID, treeID, name, parentID, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if parentID == 0 {
		if _, err := transaction.Exec(`UPDATE virtual_nodes SET tree_id = ? WHERE id = ?`, id, id); err != nil {
			return 0, err
		}
	}
	if err := transaction.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (l *Library) RenameNode(id int64, name string) error {
	name = displayTagName(name)
	if name == "" {
		return errors.New("目录名称不能为空")
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	var parentID int64
	if err := transaction.QueryRow(`SELECT parent_id FROM virtual_nodes WHERE id = ?`, id).Scan(&parentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("虚拟目录不存在")
		}
		return err
	}
	duplicate, err := siblingNodeNameExists(transaction, parentID, normalizeTag(name), id)
	if err != nil {
		return err
	}
	if duplicate {
		return errors.New("同一级已存在同名虚拟目录")
	}
	result, err := transaction.Exec(`UPDATE virtual_nodes SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return errors.New("虚拟目录不存在")
	}
	return transaction.Commit()
}

func siblingNodeNameExists(transaction *sql.Tx, parentID int64, normalized string, excludeID int64) (bool, error) {
	rows, err := transaction.Query(`SELECT id, name FROM virtual_nodes WHERE parent_id = ?`, parentID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return false, err
		}
		if id != excludeID && normalizeTag(name) == normalized {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (l *Library) DeleteNode(id int64) error {
	if id <= 0 {
		return errors.New("虚拟目录无效")
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	result, err := transaction.Exec(`
		DELETE FROM virtual_nodes
		WHERE id IN (
			WITH RECURSIVE descendants(id) AS (
				SELECT id FROM virtual_nodes WHERE id = ?
				UNION ALL
				SELECT child.id FROM virtual_nodes child
				JOIN descendants parent ON child.parent_id = parent.id
			)
			SELECT id FROM descendants
		)`, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return errors.New("虚拟目录不存在")
	}
	return transaction.Commit()
}

func (l *Library) AddToNode(itemIDs []string, nodeID int64) error {
	if nodeID <= 0 || len(itemIDs) == 0 {
		return errors.New("请选择条目和虚拟目录")
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	var count int
	if err := transaction.QueryRow(`SELECT COUNT(*) FROM virtual_nodes WHERE id = ?`, nodeID).Scan(&count); err != nil || count == 0 {
		return errors.New("虚拟目录不存在")
	}
	for _, id := range itemIDs {
		if _, err := transaction.Exec(`INSERT OR IGNORE INTO item_nodes (item_id, node_id) VALUES (?, ?)`, id, nodeID); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

func (l *Library) RemoveFromNode(ids []string, nodeID int64) error {
	if nodeID <= 0 || len(ids) == 0 {
		return nil
	}
	transaction, err := l.catalog.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	for _, id := range ids {
		if _, err := transaction.Exec(`DELETE FROM item_nodes WHERE item_id = ? AND node_id = ?`, id, nodeID); err != nil {
			return err
		}
	}
	return transaction.Commit()
}
