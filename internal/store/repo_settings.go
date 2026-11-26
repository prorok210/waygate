package store

import (
	"context"
	"fmt"
	"strings"
)

// GetAppSetting retrieves a runtime application setting by key from app_settings.
func (s *Store) GetAppSetting(ctx context.Context, key string) (*AppSetting, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: app_settings key is required", ErrInvalidInput)
	}
	var (
		out        AppSetting
		updatedRaw string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT key, value_json, secret_enc, updated_at
		FROM app_settings WHERE key = ?`, trimmed,
	).Scan(&out.Key, &out.ValueJSON, &out.SecretEnc, &updatedRaw)
	if err != nil {
		return nil, mapDBError("store: get app setting", err)
	}
	out.UpdatedAt, err = parseTime(updatedRaw)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// UpsertAppSetting inserts or updates an application setting row in app_settings.
func (s *Store) UpsertAppSetting(ctx context.Context, setting *AppSetting) error {
	if setting == nil || strings.TrimSpace(setting.Key) == "" {
		return fmt.Errorf("%w: app_settings key is required", ErrInvalidInput)
	}
	key := strings.TrimSpace(setting.Key)
	valueJSON := setting.ValueJSON
	if valueJSON == "" {
		valueJSON = "{}"
	}
	if setting.UpdatedAt.IsZero() {
		setting.UpdatedAt = nowUTC()
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO app_settings(key, value_json, secret_enc, updated_at)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			value_json = excluded.value_json,
			secret_enc = excluded.secret_enc,
			updated_at = excluded.updated_at`,
		key, valueJSON, setting.SecretEnc, formatTime(setting.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: upsert app setting", err)
	}
	setting.Key = key
	setting.ValueJSON = valueJSON
	return nil
}

// DeleteAppSetting removes a runtime setting override from app_settings by key.
func (s *Store) DeleteAppSetting(ctx context.Context, key string) error {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return fmt.Errorf("%w: app_settings key is required", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM app_settings WHERE key = ?`, trimmed)
	if err != nil {
		return mapDBError("store: delete app setting", err)
	}
	return requireAffected(res)
}
