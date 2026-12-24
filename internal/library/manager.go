package library

import (
	"errors"
	"sync"

	"casebook/internal/config"
)

type Manager struct {
	mu         sync.RWMutex
	executable string
	version    string
	config     *config.Store
	library    *Library
}

func NewManager(executable, version string, cfg *config.Store) *Manager {
	return &Manager{executable: executable, version: version, config: cfg}
}

func (m *Manager) Init(root string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.library != nil {
		return errors.New("请先关闭当前资料库")
	}
	opened, err := Init(root, m.executable, m.version)
	if err != nil {
		return err
	}
	m.library = opened
	_ = m.config.Remember(root)
	return nil
}

func (m *Manager) Open(root string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.library != nil {
		return errors.New("请先关闭当前资料库")
	}
	opened, err := Open(root, m.executable, m.version)
	if err != nil {
		return err
	}
	m.library = opened
	_ = m.config.Remember(root)
	return nil
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.library != nil {
		m.library.Close()
		m.library = nil
	}
}

func (m *Manager) CurrentRoot() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.library == nil {
		return ""
	}
	return m.library.Root()
}

func (m *Manager) Recent() []string {
	return m.config.Load().RecentLibraries
}

func (m *Manager) Paused() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.library != nil && m.library.Paused()
}

func (m *Manager) SetPaused(value bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.library != nil {
		m.library.SetPaused(value)
	}
}

func (m *Manager) Stats() (Stats, error) {
	library, err := m.current()
	if err != nil {
		return Stats{}, err
	}
	return library.Stats()
}

func (m *Manager) Search(filter SearchFilter) (SearchResult, error) {
	library, err := m.current()
	if err != nil {
		return SearchResult{}, err
	}
	return library.Search(filter)
}

func (m *Manager) GetItem(id string) (Item, error) {
	library, err := m.current()
	if err != nil {
		return Item{}, err
	}
	return library.GetItem(id)
}

func (m *Manager) ListTags() ([]Tag, error) {
	library, err := m.current()
	if err != nil {
		return nil, err
	}
	return library.ListTags()
}

func (m *Manager) AddTags(ids, names []string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.AddTags(ids, names)
}

func (m *Manager) RemoveTag(ids []string, name string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.RemoveTag(ids, name)
}

func (m *Manager) RenameTag(oldName, newName string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.RenameTag(oldName, newName)
}

func (m *Manager) MergeTags(sourceName, targetName string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.MergeTags(sourceName, targetName)
}

func (m *Manager) DeleteTag(name string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.DeleteTag(name)
}

func (m *Manager) ListNodes() ([]VirtualNode, error) {
	library, err := m.current()
	if err != nil {
		return nil, err
	}
	return library.ListNodes()
}

func (m *Manager) CreateNode(parentID int64, name string) (int64, error) {
	library, err := m.current()
	if err != nil {
		return 0, err
	}
	return library.CreateNode(parentID, name)
}

func (m *Manager) RenameNode(id int64, name string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.RenameNode(id, name)
}

func (m *Manager) DeleteNode(id int64) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.DeleteNode(id)
}

func (m *Manager) AddToNode(ids []string, nodeID int64) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.AddToNode(ids, nodeID)
}

func (m *Manager) RemoveFromNode(ids []string, nodeID int64) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.RemoveFromNode(ids, nodeID)
}

func (m *Manager) Retry(id string) error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.Retry(id)
}

func (m *Manager) Scan() error {
	library, err := m.current()
	if err != nil {
		return err
	}
	return library.Scan()
}

func (m *Manager) current() (*Library, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.library == nil {
		return nil, errors.New("没有打开的资料库")
	}
	return m.library, nil
}
