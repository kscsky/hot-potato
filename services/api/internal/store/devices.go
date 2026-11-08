package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

func (s *Store) SetSessionDeviceByHash(
	ctx context.Context, db DB, tokenHash, deviceName, platform, appVersion, ip string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE sessions
		SET device_name = $2, platform = $3, app_version = $4, last_ip = $5
		WHERE token_hash = $1
	`, tokenHash, deviceName, platform, appVersion, ip)
	return err
}

func (s *Store) SessionIDByHash(ctx context.Context, db DB, tokenHash string) (string, error) {
	var id string
	err := db.QueryRow(ctx, `SELECT id::text FROM sessions WHERE token_hash = $1`, tokenHash).Scan(&id)
	return id, err
}

func (s *Store) ListDevicesForUser(
	ctx context.Context, db DB, userID string,
) ([]domain.DeviceSession, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, device_name, platform, app_version, last_ip, last_seen_at, created_at
		FROM sessions
		WHERE user_id = $1::uuid AND expires_at > now()
		ORDER BY last_seen_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.DeviceSession{}
	for rows.Next() {
		var item domain.DeviceSession
		if err := rows.Scan(
			&item.ID, &item.DeviceName, &item.Platform, &item.AppVersion,
			&item.LastIP, &item.LastSeenAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) RevokeDeviceSession(
	ctx context.Context, db DB, userID, sessionID string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM sessions WHERE id = $1::uuid AND user_id = $2::uuid
	`, sessionID, userID)
	return err
}

func (s *Store) CreatePushToken(
	ctx context.Context, db DB,
	userID, workspaceID, provider, token, platform, appVersion string,
) (domain.PushToken, error) {
	var id string
	var workspace *string
	if workspaceID == "" {
		workspace = nil
	} else {
		workspace = &workspaceID
	}
	err := db.QueryRow(ctx, `
		INSERT INTO push_tokens (user_id, workspace_id, provider, token, platform, app_version)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		ON CONFLICT (user_id, provider, token) DO UPDATE
		SET workspace_id = EXCLUDED.workspace_id, platform = EXCLUDED.platform,
		    app_version = EXCLUDED.app_version, updated_at = now()
		RETURNING id::text
	`, userID, workspace, provider, token, platform, appVersion).Scan(&id)
	if err != nil {
		return domain.PushToken{}, err
	}
	return s.PushTokenByID(ctx, db, userID, id)
}

func (s *Store) PushTokenByID(
	ctx context.Context, db DB, userID, tokenID string,
) (domain.PushToken, error) {
	var token domain.PushToken
	var workspaceID string
	err := db.QueryRow(ctx, `
		SELECT id::text, user_id::text, workspace_id::text, provider, token,
		       platform, app_version, created_at
		FROM push_tokens WHERE id = $1::uuid AND user_id = $2::uuid
	`, tokenID, userID).Scan(
		&token.ID, &token.UserID, &workspaceID, &token.Provider,
		&token.Token, &token.Platform, &token.AppVersion, &token.CreatedAt,
	)
	if err != nil {
		return domain.PushToken{}, err
	}
	if workspaceID != "" {
		token.WorkspaceID = &workspaceID
	}
	return token, nil
}

func (s *Store) ListPushTokens(
	ctx context.Context, db DB, userID string,
) ([]domain.PushToken, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, user_id::text, workspace_id::text, provider, token,
		       platform, app_version, created_at
		FROM push_tokens WHERE user_id = $1::uuid ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.PushToken{}
	for rows.Next() {
		var token domain.PushToken
		var workspaceID string
		if err := rows.Scan(
			&token.ID, &token.UserID, &workspaceID, &token.Provider,
			&token.Token, &token.Platform, &token.AppVersion, &token.CreatedAt,
		); err != nil {
			return nil, err
		}
		if workspaceID != "" {
			token.WorkspaceID = &workspaceID
		}
		items = append(items, token)
	}
	return items, rows.Err()
}

func (s *Store) DeletePushToken(ctx context.Context, db DB, userID, tokenID string) error {
	tag, err := db.Exec(ctx, `
		DELETE FROM push_tokens WHERE id = $1::uuid AND user_id = $2::uuid
	`, tokenID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
