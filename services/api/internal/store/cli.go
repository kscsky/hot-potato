package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type DeviceCode struct {
	ID           string
	DeviceHash   string
	UserCode     string
	ClientName   string
	Status       string
	UserID       *string
	WorkspaceID  *string
	TokenID      *string
	IntervalSecs int
	ExpiresAt    time.Time
	ApprovedAt   *time.Time
	CreatedAt    time.Time
}

const deviceColumns = `
	d.id::text, d.device_hash, d.user_code, d.client_name, d.status,
	COALESCE(d.user_id::text, ''), COALESCE(d.workspace_id::text, ''),
	COALESCE(d.token_id::text, ''),
	d.interval_seconds, d.expires_at, d.approved_at, d.created_at
`

func scanDevice(row interface {
	Scan(dest ...any) error
}, device *DeviceCode) error {
	var userID, workspaceID, tokenID string
	if err := row.Scan(
		&device.ID, &device.DeviceHash, &device.UserCode, &device.ClientName,
		&device.Status, &userID, &workspaceID, &tokenID,
		&device.IntervalSecs, &device.ExpiresAt, &device.ApprovedAt, &device.CreatedAt,
	); err != nil {
		return err
	}
	if userID != "" {
		device.UserID = &userID
	}
	if workspaceID != "" {
		device.WorkspaceID = &workspaceID
	}
	if tokenID != "" {
		device.TokenID = &tokenID
	}
	return nil
}

func (s *Store) CreateDeviceCode(
	ctx context.Context, db DB,
	deviceHash, userCode, clientName string, interval int, expiresAt time.Time,
) (DeviceCode, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO cli_device_codes (device_hash, user_code, client_name, interval_seconds, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text
	`, deviceHash, userCode, clientName, interval, expiresAt).Scan(&id)
	if err != nil {
		return DeviceCode{}, err
	}
	return s.DeviceCodeByID(ctx, db, id)
}

func (s *Store) DeviceCodeByID(ctx context.Context, db DB, id string) (DeviceCode, error) {
	var device DeviceCode
	err := scanDevice(db.QueryRow(ctx, `
		SELECT `+deviceColumns+` FROM cli_device_codes d WHERE d.id = $1::uuid
	`, id), &device)
	return device, err
}

func (s *Store) DeviceCodeByHash(ctx context.Context, db DB, hash string) (DeviceCode, error) {
	var device DeviceCode
	err := scanDevice(db.QueryRow(ctx, `
		SELECT `+deviceColumns+` FROM cli_device_codes d WHERE d.device_hash = $1
	`, hash), &device)
	return device, err
}

func (s *Store) ApproveDeviceCode(
	ctx context.Context, db DB, userCode, userID, workspaceID string,
) (DeviceCode, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE cli_device_codes
		SET status = 'approved', user_id = $2::uuid, workspace_id = $3::uuid,
		    approved_at = now()
		WHERE user_code = $1 AND status = 'pending' AND expires_at > now()
		RETURNING id::text
	`, userCode, userID, workspaceID).Scan(&id)
	if err != nil {
		return DeviceCode{}, err
	}
	return s.DeviceCodeByID(ctx, db, id)
}

func (s *Store) DenyDeviceCode(ctx context.Context, db DB, userCode string) error {
	_, err := db.Exec(ctx, `
		UPDATE cli_device_codes SET status = 'denied'
		WHERE user_code = $1 AND status = 'pending' AND expires_at > now()
	`, userCode)
	return err
}

func (s *Store) ConsumeDeviceCode(
	ctx context.Context, db DB, deviceHash string,
) (DeviceCode, error) {
	var device DeviceCode
	err := scanDevice(db.QueryRow(ctx, `
		UPDATE cli_device_codes d
		SET status = 'consumed'
		WHERE device_hash = $1 AND status = 'approved' AND expires_at > now()
		RETURNING `+deviceColumns+`
	`, deviceHash), &device)
	if err == pgx.ErrNoRows {
		var current DeviceCode
		if loadErr := scanDevice(db.QueryRow(ctx, `
			SELECT `+deviceColumns+` FROM cli_device_codes d WHERE d.device_hash = $1
		`, deviceHash), &current); loadErr == nil {
			return current, nil
		}
	}
	return device, err
}

func (s *Store) AttachDeviceToken(
	ctx context.Context, db DB, deviceID, tokenID string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE cli_device_codes SET token_id = $2::uuid WHERE id = $1::uuid
	`, deviceID, tokenID)
	return err
}
