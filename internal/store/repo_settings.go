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
	var out AppSetting
	err := s.pool.QueryRow(ctx, `
		SELECT key, value_json::text, secret_enc, updated_at
		FROM app_settings WHERE key = $1`, trimmed,
	).Scan(&out.Key, &out.ValueJSON, &out.SecretEnc, &out.UpdatedAt)
	if err != nil {
		return nil, mapDBError("store: get app setting", err)
	}
	out.ValueJSON = compactJSON(out.ValueJSON)
	out.UpdatedAt = utcTime(out.UpdatedAt)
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
	} else {
		setting.UpdatedAt = utcTime(setting.UpdatedAt)
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_settings(key, value_json, secret_enc, updated_at)
		VALUES($1, $2::jsonb, $3, $4)
		ON CONFLICT(key) DO UPDATE SET
			value_json = excluded.value_json,
			secret_enc = excluded.secret_enc,
			updated_at = excluded.updated_at`,
		key, valueJSON, setting.SecretEnc, setting.UpdatedAt,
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
	tag, err := s.pool.Exec(ctx, `DELETE FROM app_settings WHERE key = $1`, trimmed)
	if err != nil {
		return mapDBError("store: delete app setting", err)
	}
	return requireAffected(tag)
}
