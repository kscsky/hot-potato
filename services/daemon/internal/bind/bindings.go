package bind

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Store 持久化「仓库 ID → 本地路径」绑定关系，是 --repo-map 的可写版本。
type Store struct {
	path string
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Path() string { return s.path }

// Load 读取绑定文件；文件不存在时返回空映射。
func (s *Store) Load() (map[string]string, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("读取仓库绑定文件失败: %w", err)
	}
	mapping := map[string]string{}
	if err := json.Unmarshal(data, &mapping); err != nil {
		return nil, fmt.Errorf("仓库绑定文件不是合法 JSON: %w", err)
	}
	return mapping, nil
}

// Save 原子写入绑定文件，避免中途崩溃留下半截 JSON。
func (s *Store) Save(mapping map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(mapping, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入仓库绑定文件失败: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("保存仓库绑定文件失败: %w", err)
	}
	return nil
}
