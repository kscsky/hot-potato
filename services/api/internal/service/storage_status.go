package service

import (
	"context"
	"io"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/storage"
	"hotpotato/api/internal/store"
)

type StorageStatus struct {
	Backend     string
	Healthy     bool
	ObjectCount int64
	TotalBytes  int64
}

type StorageService struct {
	Store   *store.Store
	Remote  storage.Store
	Backend string
}

func NewStorageService(st *store.Store, backend string, remote storage.Store) *StorageService {
	return &StorageService{Store: st, Backend: backend, Remote: remote}
}

func (s *StorageService) Status(
	ctx context.Context, workspaceID string,
) (StorageStatus, error) {
	stats, err := s.Store.WorkspaceStorageStats(ctx, s.Store.Pool, workspaceID)
	if err != nil {
		return StorageStatus{}, apperr.Cause(err)
	}
	healthy := s.Remote == nil || s.Remote.Health(ctx) == nil
	return StorageStatus{
		Backend: s.Backend, Healthy: healthy,
		ObjectCount: stats.ObjectCount, TotalBytes: stats.TotalBytes,
	}, nil
}

func (s *StorageService) Verify(ctx context.Context, workspaceID string) error {
	if s.Remote == nil {
		return apperr.Internal()
	}
	payload := []byte("hotpotato-storage-verify")
	key, err := s.Remote.Save(ctx, workspaceID, "health", "verify.txt", payload)
	if err != nil {
		return apperr.New(503, "storage_unavailable", "对象存储写入失败。")
	}
	reader, err := s.Remote.Open(ctx, key)
	if err != nil {
		_ = s.Remote.Delete(ctx, key)
		return apperr.New(503, "storage_unavailable", "对象存储读取失败。")
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, 1024))
	_ = reader.Close()
	deleteErr := s.Remote.Delete(ctx, key)
	if readErr != nil || string(data) != string(payload) || deleteErr != nil {
		return apperr.New(503, "storage_unavailable", "对象存储校验失败。")
	}
	return nil
}
