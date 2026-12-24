package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Data struct {
	RecentLibraries []string `json:"recent_libraries"`
	LastLibrary     string   `json:"last_library,omitempty"`
}

type Store struct {
	mu   sync.Mutex
	path string
}

func New() *Store {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &Store{}
	}
	return &Store{path: filepath.Join(dir, "Casebook", "settings.json")}
}

func (s *Store) Load() Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return Data{}
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return Data{}
	}
	var value Data
	if json.Unmarshal(data, &value) != nil {
		return Data{}
	}
	return value
}

func (s *Store) Remember(root string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("无法确定应用配置目录")
	}
	value := Data{}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, &value)
	}
	next := []string{root}
	for _, existing := range value.RecentLibraries {
		if existing != root && len(next) < 8 {
			next = append(next, existing)
		}
	}
	value.RecentLibraries = next
	value.LastLibrary = root
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, s.path)
}
