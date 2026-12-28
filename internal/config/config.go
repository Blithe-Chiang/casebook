package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Data struct {
	RecentLibraries []string `json:"recent_libraries"`
	LastLibrary     string   `json:"last_library,omitempty"`
	OCR             OCR      `json:"ocr"`
}

const (
	OCRModeSystem = "system"
	OCRModeAuto   = "auto"
	OCRModeWeChat = "wechat"
)

type OCR struct {
	Mode       string `json:"mode"`
	WeChatPath string `json:"wechat_path,omitempty"`
}

func NormalizeOCRMode(mode string) (string, error) {
	switch mode {
	case "", OCRModeSystem:
		return OCRModeSystem, nil
	case OCRModeAuto:
		return OCRModeAuto, nil
	case OCRModeWeChat:
		return OCRModeWeChat, nil
	default:
		return "", errors.New("不支持的 OCR 引擎模式")
	}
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
	value := s.loadLocked()
	value.OCR.Mode, _ = NormalizeOCRMode(value.OCR.Mode)
	return value
}

func (s *Store) Remember(root string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("无法确定应用配置目录")
	}
	value := s.loadLocked()
	next := []string{root}
	for _, existing := range value.RecentLibraries {
		if existing != root && len(next) < 8 {
			next = append(next, existing)
		}
	}
	value.RecentLibraries = next
	value.LastLibrary = root
	return s.saveLocked(value)
}

func (s *Store) SaveOCR(mode string) error {
	normalized, err := NormalizeOCRMode(mode)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("无法确定应用配置目录")
	}
	value := s.loadLocked()
	value.OCR.Mode = normalized
	return s.saveLocked(value)
}

func (s *Store) SaveOCRSettings(mode, wechatPath string) error {
	normalized, err := NormalizeOCRMode(mode)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("无法确定应用配置目录")
	}
	value := s.loadLocked()
	value.OCR.Mode = normalized
	value.OCR.WeChatPath = strings.TrimSpace(wechatPath)
	return s.saveLocked(value)
}

func (s *Store) loadLocked() Data {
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

func (s *Store) saveLocked(value Data) error {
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
