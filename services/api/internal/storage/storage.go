package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Store interface {
	Save(ctx context.Context, workspaceID, kind, name string, data []byte) (string, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Health(ctx context.Context) error
	CleanupOrphans(ctx context.Context, referenced map[string]bool, olderThan time.Time) (int, error)
}

type Local struct {
	Root string
}

func New(backend, root string) (Store, error) {
	switch strings.ToLower(strings.TrimSpace(backend)) {
	case "", "local":
		if strings.TrimSpace(root) == "" {
			return nil, errors.New("HP_STORAGE_DIR is required for local storage")
		}
		return &Local{Root: root}, nil
	case "s3":
		return nil, errors.New("HP_STORAGE=s3 is not implemented in this build; use local")
	default:
		return nil, fmt.Errorf("unknown HP_STORAGE backend %q", backend)
	}
}

func (l *Local) Save(
	_ context.Context, workspaceID, kind, name string, data []byte,
) (string, error) {
	token := make([]byte, 12)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	safeName := sanitize(name)
	key := filepath.ToSlash(filepath.Join(
		"workspace", workspaceID, kind,
		hex.EncodeToString(token)+"-"+safeName,
	))
	path := filepath.Join(l.Root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return key, nil
}

func (l *Local) Open(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := l.resolve(key)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (l *Local) Delete(_ context.Context, key string) error {
	path, err := l.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (l *Local) Health(_ context.Context) error {
	info, err := os.Stat(l.Root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("storage root is not a directory")
	}
	return nil
}

func (l *Local) CleanupOrphans(
	_ context.Context, referenced map[string]bool, olderThan time.Time,
) (int, error) {
	root, err := filepath.Abs(l.Root)
	if err != nil {
		return 0, err
	}
	removed := 0
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		key := filepath.ToSlash(rel)
		if referenced[key] {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(olderThan) {
			return nil
		}
		if err := os.Remove(path); err == nil {
			removed++
		}
		return nil
	})
	return removed, err
}

func (l *Local) resolve(key string) (string, error) {
	root, err := filepath.Abs(l.Root)
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(key)))
	if err != nil {
		return "", err
	}
	if path != root && !strings.HasPrefix(path, root+string(os.PathSeparator)) {
		return "", errors.New("storage key escapes root")
	}
	return path, nil
}

func sanitize(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	replacer := strings.NewReplacer("\\", "-", "/", "-", ":", "-", "\x00", "")
	name = replacer.Replace(name)
	if len(name) > 120 {
		name = name[:120]
	}
	return name
}
